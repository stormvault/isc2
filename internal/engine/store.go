package engine

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"isc2prep/internal/model"
)

const (
	progressSchemaVersion = 1
	progressFileName      = "progress.json"
	appDirName            = "isc2"
)

// ExpandHomePath expands a leading "~" or "~/" (or "~\") using the current user's home directory.
func ExpandHomePath(raw string) string {
	return expandHomePath(raw, os.UserHomeDir)
}

func expandHomePath(raw string, userHomeDir func() (string, error)) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if trimmed != "~" && !strings.HasPrefix(trimmed, "~/") && !strings.HasPrefix(trimmed, `~\`) {
		return trimmed
	}
	if userHomeDir == nil {
		return trimmed
	}
	home, err := userHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return trimmed
	}
	if trimmed == "~" {
		return home
	}
	return filepath.Join(home, trimmed[2:])
}

func pathExists(p string) bool {
	if strings.TrimSpace(p) == "" {
		return false
	}
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

// resolveDataDir deterministically selects the local progress directory across
// macOS (Darwin), Linux/WSL, and Windows.
//
// Precedence:
//  1. explicitDir (--data-dir)
//  2. ISC2_DATA_DIR environment variable
//  3. XDG_DATA_HOME environment variable (only when explicitly set)
//  4. OS-native default:
//     - darwin:  ~/Library/Application Support/isc2 (preserves existing legacy
//     ~/.local/share/isc2/progress.json if native progress.json does not yet exist)
//     - windows: %AppData%\isc2
//     - linux (including WSL) & other Unix: ~/.local/share/isc2
func resolveDataDir(
	explicitDir string,
	goos string,
	getenv func(string) string,
	userConfigDir func() (string, error),
	userHomeDir func() (string, error),
	fileExists func(string) bool,
) string {
	if dir := expandHomePath(explicitDir, userHomeDir); dir != "" {
		return dir
	}
	if getenv != nil {
		if envDir := expandHomePath(getenv("ISC2_DATA_DIR"), userHomeDir); envDir != "" {
			return envDir
		}
		if xdg := expandHomePath(getenv("XDG_DATA_HOME"), userHomeDir); xdg != "" {
			return filepath.Join(xdg, appDirName)
		}
	}

	home := ""
	if userHomeDir != nil {
		if h, err := userHomeDir(); err == nil {
			home = strings.TrimSpace(h)
		}
	}

	switch goos {
	case "darwin":
		var nativeDir string
		if userConfigDir != nil {
			if cfg, err := userConfigDir(); err == nil && strings.TrimSpace(cfg) != "" {
				nativeDir = filepath.Join(strings.TrimSpace(cfg), appDirName)
			}
		}
		if nativeDir == "" && home != "" {
			nativeDir = filepath.Join(home, "Library", "Application Support", appDirName)
		}
		// Non-destructive legacy detection for macOS users who previously stored
		// progress under ~/.local/share/isc2/progress.json.
		if home != "" && fileExists != nil {
			legacyDir := filepath.Join(home, ".local", "share", appDirName)
			legacyFile := filepath.Join(legacyDir, progressFileName)
			nativeFile := ""
			if nativeDir != "" {
				nativeFile = filepath.Join(nativeDir, progressFileName)
			}
			if (nativeFile == "" || !fileExists(nativeFile)) && fileExists(legacyFile) {
				return legacyDir
			}
		}
		if nativeDir != "" {
			return nativeDir
		}
	case "windows":
		if userConfigDir != nil {
			if cfg, err := userConfigDir(); err == nil && strings.TrimSpace(cfg) != "" {
				return filepath.Join(strings.TrimSpace(cfg), appDirName)
			}
		}
		if home != "" {
			return filepath.Join(home, "AppData", "Roaming", appDirName)
		}
	default:
		// Linux (including WSL1/WSL2) and BSD/Unix.
		if home != "" {
			return filepath.Join(home, ".local", "share", appDirName)
		}
	}

	return filepath.Join(".", ".isc2")
}

// DefaultDataDir returns the OS-native local data directory for isc2 progress persistence.
func DefaultDataDir() string {
	return resolveDataDir("", runtime.GOOS, os.Getenv, os.UserConfigDir, os.UserHomeDir, pathExists)
}

// Store manages local SM-2 progress and session history with atomic persistence.
type Store struct {
	mu                      sync.RWMutex
	dataDir                 string
	filePath                string
	data                    model.ProgressData
	RecoveredFromCorruption bool
	RecoveryWarning         string
}

// OpenStore loads progress from dataDir/progress.json (using DefaultDataDir when dataDir is empty).
// Missing or empty files initialize clean state; corrupted JSON is backed up and recovered cleanly.
func OpenStore(dataDir string) (*Store, error) {
	resolvedDir := resolveDataDir(dataDir, runtime.GOOS, os.Getenv, os.UserConfigDir, os.UserHomeDir, pathExists)
	filePath := filepath.Join(resolvedDir, progressFileName)

	s := &Store{
		dataDir:  resolvedDir,
		filePath: filePath,
		data:     newEmptyProgress(),
	}

	raw, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, fmt.Errorf("read progress file %s: %w", filePath, err)
	}

	if len(strings.TrimSpace(string(raw))) == 0 {
		// Empty progress file: treat cleanly as fresh state.
		return s, nil
	}

	var parsed model.ProgressData
	if err := json.Unmarshal(raw, &parsed); err != nil {
		// Recover gracefully from corrupted progress file without panicking.
		backupPath := fmt.Sprintf("%s.corrupt.%d", filePath, time.Now().Unix())
		_ = os.WriteFile(backupPath, raw, 0o600)
		s.RecoveredFromCorruption = true
		s.RecoveryWarning = fmt.Sprintf("Corrupted progress file backed up to %s; initialized clean progress.", backupPath)
		s.data = newEmptyProgress()
		return s, nil
	}

	if parsed.Questions == nil {
		parsed.Questions = make(map[string]*model.QuestionProgress)
	}
	if parsed.Version <= 0 {
		parsed.Version = progressSchemaVersion
	}
	s.data = parsed
	return s, nil
}

func newEmptyProgress() model.ProgressData {
	return model.ProgressData{
		Version:   progressSchemaVersion,
		UpdatedAt: time.Now().UTC(),
		Questions: make(map[string]*model.QuestionProgress),
		Sessions:  []model.SessionRecord{},
	}
}

// DataDir returns the directory containing progress.json.
func (s *Store) DataDir() string {
	return s.dataDir
}

// FilePath returns the full path to progress.json.
func (s *Store) FilePath() string {
	return s.filePath
}

// Save atomically persists progress.json to disk using temp-file + fsync + rename.
func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked()
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(s.dataDir, 0o755); err != nil {
		return fmt.Errorf("create data dir %s: %w", s.dataDir, err)
	}
	s.data.UpdatedAt = time.Now().UTC()
	payload, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal progress: %w", err)
	}
	payload = append(payload, '\n')

	tmp, err := os.CreateTemp(s.dataDir, "progress-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp progress file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}

	if _, err := tmp.Write(payload); err != nil {
		cleanup()
		return fmt.Errorf("write temp progress file: %w", err)
	}
	if err := tmp.Sync(); err != nil && !isIgnorableSyncErr(err) {
		cleanup()
		return fmt.Errorf("sync temp progress file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close temp progress file: %w", err)
	}
	if err := replaceFileAtomic(tmpPath, s.filePath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("rename temp progress file: %w", err)
	}
	return nil
}

// replaceFileAtomic atomically replaces dstPath with tmpPath, falling back to a
// backup-and-swap with rollback when os.Rename over an existing file fails on
// filesystems like WSL DrvFs (/mnt/c) or Windows NTFS.
func replaceFileAtomic(tmpPath, dstPath string) error {
	return replaceFileAtomicWith(tmpPath, dstPath, os.Rename, os.Remove, pathExists)
}

func replaceFileAtomicWith(
	tmpPath, dstPath string,
	renameFn func(oldpath, newpath string) error,
	removeFn func(name string) error,
	existsFn func(string) bool,
) error {
	origErr := renameFn(tmpPath, dstPath)
	if origErr == nil {
		return nil
	}
	if !existsFn(dstPath) {
		return origErr
	}

	bakPath := fmt.Sprintf("%s.bak.%d", dstPath, time.Now().UnixNano())
	if err := renameFn(dstPath, bakPath); err != nil {
		return origErr
	}
	if err := renameFn(tmpPath, dstPath); err != nil {
		// Best-effort rollback so existing progress is never lost.
		_ = renameFn(bakPath, dstPath)
		return err
	}
	_ = removeFn(bakPath)
	return nil
}

// Snapshot returns a safe copy of all stored progress data (useful for exports/stats).
func (s *Store) Snapshot() model.ProgressData {
	s.mu.RLock()
	defer s.mu.RUnlock()

	cp := model.ProgressData{
		Version:   s.data.Version,
		UpdatedAt: s.data.UpdatedAt,
		Questions: make(map[string]*model.QuestionProgress, len(s.data.Questions)),
		Sessions:  make([]model.SessionRecord, len(s.data.Sessions)),
	}
	for k, v := range s.data.Questions {
		if v == nil {
			continue
		}
		item := *v
		cp.Questions[k] = &item
	}
	copy(cp.Sessions, s.data.Sessions)
	return cp
}

// QuestionState returns the persisted progress for a single question.
func (s *Store) QuestionState(questionID string) (model.QuestionProgress, bool) {
	if s == nil {
		return model.QuestionProgress{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	qp, ok := s.data.Questions[questionID]
	if !ok || qp == nil {
		return model.QuestionProgress{}, false
	}
	return *qp, true
}

// IsFlagged reports whether questionID is currently flagged for review.
func (s *Store) IsFlagged(questionID string) bool {
	qp, ok := s.QuestionState(questionID)
	return ok && qp.Flagged
}

// SetFlag updates a question's flagged status and persists immediately.
func (s *Store) SetFlag(examID string, q model.Question, flagged bool) error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	qp, ok := s.data.Questions[q.ID]
	if !ok || qp == nil {
		qp = &model.QuestionProgress{
			QuestionID: q.ID,
			ExamID:     examID,
			DomainID:   q.DomainID,
			EaseFactor: defaultEaseFactor,
		}
		s.data.Questions[q.ID] = qp
	}
	qp.Flagged = flagged
	return s.saveLocked()
}

// RecordSession persists SM-2 updates for all answered questions, syncs flags,
// appends the SessionRecord, and writes atomically to disk.
func (s *Store) RecordSession(report model.SessionReport) error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := report.CompletedAt
	if now.IsZero() {
		now = time.Now().UTC()
	}

	for _, ans := range report.Answers {
		qp, ok := s.data.Questions[ans.Question.ID]
		if !ok || qp == nil {
			qp = &model.QuestionProgress{
				QuestionID: ans.Question.ID,
				ExamID:     report.ExamID,
				DomainID:   ans.Question.DomainID,
				EaseFactor: defaultEaseFactor,
			}
			s.data.Questions[ans.Question.ID] = qp
		}
		qp.ExamID = report.ExamID
		qp.DomainID = ans.Question.DomainID
		qp.Flagged = ans.Flagged

		if ans.Answered {
			updated := UpdateSM2(*qp, ans.Correct, ans.Confidence, now)
			*qp = updated
		}
	}

	if report.AnsweredCount > 0 {
		rec := model.SessionRecord{
			ID:             fmt.Sprintf("%s-%d", report.ExamID, now.UnixNano()),
			ExamID:         report.ExamID,
			Mode:           report.Mode,
			DomainFilter:   report.DomainFilter,
			StartedAt:      report.StartedAt,
			CompletedAt:    now,
			TotalQuestions: report.AnsweredCount,
			CorrectCount:   report.CorrectCount,
			RawAccuracy:    report.RawAccuracy,
			ScaledScore:    report.ScaledScore,
			PassingScore:   report.PassingScore,
			Passed:         report.Passed,
			Verdict:        report.Verdict,
			AvgTimeSeconds: report.AvgTimeSeconds,
			CATFinalTheta:  report.CATFinalTheta,
			CATFinalSE:     report.CATFinalSE,
			CATStopReason:  report.CATStopReason,
			Calibration:    report.Calibration,
		}
		s.data.Sessions = append(s.data.Sessions, rec)
	}

	return s.saveLocked()
}

// ResetExam clears all stored question progress and session history for one exam.
func (s *Store) ResetExam(examID string) error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	target := strings.ToLower(strings.TrimSpace(examID))
	for qid, qp := range s.data.Questions {
		if qp != nil && strings.ToLower(qp.ExamID) == target {
			delete(s.data.Questions, qid)
		}
	}
	kept := s.data.Sessions[:0]
	for _, sess := range s.data.Sessions {
		if strings.ToLower(sess.ExamID) != target {
			kept = append(kept, sess)
		}
	}
	s.data.Sessions = kept
	return s.saveLocked()
}

// ResetAll clears all stored progress across all exams.
func (s *Store) ResetAll() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data = newEmptyProgress()
	return s.saveLocked()
}

// SessionsForExam returns historical sessions for one exam, newest first.
func (s *Store) SessionsForExam(examID string) []model.SessionRecord {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	target := strings.ToLower(strings.TrimSpace(examID))
	var out []model.SessionRecord
	for _, sess := range s.data.Sessions {
		if strings.ToLower(sess.ExamID) == target {
			out = append(out, sess)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CompletedAt.After(out[j].CompletedAt)
	})
	return out
}

// AllSessions returns all historical sessions, newest first.
func (s *Store) AllSessions() []model.SessionRecord {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]model.SessionRecord, len(s.data.Sessions))
	copy(out, s.data.Sessions)
	sort.Slice(out, func(i, j int) bool {
		return out[i].CompletedAt.After(out[j].CompletedAt)
	})
	return out
}

// ExamSummary aggregates live readiness, domain mastery, SM-2 due counts, and calibration stats for exam.
func (s *Store) ExamSummary(exam *model.Exam, now time.Time) model.ExamSummary {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	passing := exam.PassingThreshold()
	summary := model.ExamSummary{
		ExamID:             exam.ID,
		ExamName:           exam.Name,
		FullName:           exam.FullName,
		Format:             exam.ExamInfo.Format,
		TotalBankQuestions: len(exam.Questions),
		DomainCount:        len(exam.Domains),
		PassingScore:       passing,
		Verdict:            model.VerdictNotStarted,
	}

	var qMap map[string]*model.QuestionProgress
	var sessions []model.SessionRecord
	if s != nil {
		s.mu.RLock()
		qMap = make(map[string]*model.QuestionProgress, len(s.data.Questions))
		for k, v := range s.data.Questions {
			if v != nil {
				cp := *v
				qMap[k] = &cp
			}
		}
		for _, sess := range s.data.Sessions {
			if sess.ExamID == exam.ID {
				sessions = append(sessions, sess)
			}
		}
		s.mu.RUnlock()
	}

	summary.SessionsCompleted = len(sessions)
	for _, sess := range sessions {
		if summary.LastSessionAt == nil || sess.CompletedAt.After(*summary.LastSessionAt) {
			t := sess.CompletedAt
			summary.LastSessionAt = &t
		}
	}

	type domAgg struct {
		totalInBank     int
		seen            int
		mastered        int
		correctAttempts int
		totalAttempts   int
		due             int
		scoreSum        float64
	}
	domStats := make(map[int]*domAgg, len(exam.Domains))
	for _, d := range exam.Domains {
		domStats[d.ID] = &domAgg{}
	}

	for _, q := range exam.Questions {
		agg, ok := domStats[q.DomainID]
		if !ok {
			agg = &domAgg{}
			domStats[q.DomainID] = agg
		}
		agg.totalInBank++

		qp, seen := qMap[q.ID]
		if !seen || qp == nil {
			continue
		}
		if qp.Flagged {
			summary.FlaggedCount++
		}
		if qp.TimesSeen == 0 {
			continue
		}

		summary.SeenQuestions++
		agg.seen++
		agg.correctAttempts += qp.TimesCorrect
		agg.totalAttempts += qp.TimesSeen

		summary.Calibration.Add(qp.LastOutcome)

		if qp.LastOutcome == model.OutcomeMastered {
			summary.MasteredQuestions++
			agg.mastered++
		}
		if !qp.LastCorrect {
			summary.MissedCount++
		}
		if qp.NeedsReinforcement() {
			summary.ShakyCount++
		}
		if qp.IsDue(now) {
			summary.DueForReview++
			agg.due++
		}

		// Blend historical accuracy with most recent outcome so fixing a missed question visibly improves readiness.
		hist := float64(qp.TimesCorrect) / float64(qp.TimesSeen)
		recent := 0.0
		if qp.LastCorrect {
			recent = 1.0
			if qp.LastOutcome == model.OutcomeLuckyGuess {
				recent = 0.75
			}
		}
		agg.scoreSum += 0.5*hist + 0.5*recent
	}

	if summary.TotalBankQuestions > 0 {
		summary.CoveragePercent = math.Round((float64(summary.SeenQuestions)/float64(summary.TotalBankQuestions))*1000) / 10
		summary.MasteryPercent = math.Round((float64(summary.MasteredQuestions)/float64(summary.TotalBankQuestions))*1000) / 10
	}

	// Build domain mastery list & weighted estimated scaled score.
	var (
		testedWeightSum float64
		weightedSum     float64
		weakestAcc      = 101.0
		weakestID       int
	)

	summary.DomainMastery = make([]model.DomainMastery, 0, len(exam.Domains))
	for _, d := range exam.Domains {
		agg := domStats[d.ID]
		acc := 0.0
		if agg.totalAttempts > 0 {
			acc = (float64(agg.correctAttempts) / float64(agg.totalAttempts)) * 100.0
		}
		status := model.StatusForAccuracy(acc, agg.totalAttempts)

		if agg.seen > 0 {
			domScore := agg.scoreSum / float64(agg.seen)
			testedWeightSum += float64(d.WeightPercent)
			weightedSum += domScore * float64(d.WeightPercent)

			if acc < weakestAcc {
				weakestAcc = acc
				weakestID = d.ID
			}
		}

		summary.DomainMastery = append(summary.DomainMastery, model.DomainMastery{
			DomainID:        d.ID,
			DomainCode:      d.Code,
			DomainName:      d.Name,
			WeightPercent:   d.WeightPercent,
			TotalInBank:     agg.totalInBank,
			Seen:            agg.seen,
			Mastered:        agg.mastered,
			CorrectAttempts: agg.correctAttempts,
			TotalAttempts:   agg.totalAttempts,
			Accuracy:        math.Round(acc*10) / 10,
			DueCount:        agg.due,
			Status:          status,
		})
	}

	if summary.SeenQuestions > 0 && testedWeightSum > 0 {
		est := int(math.Round((weightedSum / testedWeightSum) * float64(exam.MaxScaledScore())))
		if est < 0 {
			est = 0
		}
		if est > exam.MaxScaledScore() {
			est = exam.MaxScaledScore()
		}
		summary.EstimatedScaledScore = est
		summary.Verdict = model.VerdictForScore(est, passing)
		summary.WeakestDomainID = weakestID
	}

	return summary
}

// MissedOrFlaggedQuestionIDs returns IDs of questions that are flagged, last missed,
// or classified as Dangerous Misconceptions / Lucky Guesses, ordered by review urgency.
func (s *Store) MissedOrFlaggedQuestionIDs(exam *model.Exam, domainFilter int) []string {
	if s == nil || exam == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	type scored struct {
		id       string
		priority int
		lastSeen time.Time
	}
	var items []scored

	for _, q := range exam.QuestionsForDomain(domainFilter) {
		qp, ok := s.data.Questions[q.ID]
		if !ok || qp == nil {
			continue
		}
		prio := 0
		if qp.TimesSeen > 0 && qp.LastOutcome == model.OutcomeDangerousMisconception {
			prio += 100
		} else if qp.TimesSeen > 0 && !qp.LastCorrect {
			prio += 80
		} else if qp.TimesSeen > 0 && qp.LastOutcome == model.OutcomeLuckyGuess {
			prio += 60
		}
		if qp.Flagged {
			prio += 40
		}
		if prio > 0 {
			items = append(items, scored{id: q.ID, priority: prio, lastSeen: qp.LastSeen})
		}
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].priority != items[j].priority {
			return items[i].priority > items[j].priority
		}
		return items[i].lastSeen.Before(items[j].lastSeen)
	})

	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.id
	}
	return out
}

// WeakDomainIDs returns domain IDs sorted from weakest accuracy to strongest (among seen domains).
func (s *Store) WeakDomainIDs(exam *model.Exam, now time.Time) []int {
	sum := s.ExamSummary(exam, now)
	var seen []model.DomainMastery
	for _, dm := range sum.DomainMastery {
		if dm.TotalAttempts > 0 {
			seen = append(seen, dm)
		}
	}
	sort.Slice(seen, func(i, j int) bool {
		if seen[i].Accuracy != seen[j].Accuracy {
			return seen[i].Accuracy < seen[j].Accuracy
		}
		return seen[i].WeightPercent > seen[j].WeightPercent
	})
	out := make([]int, len(seen))
	for i, dm := range seen {
		out[i] = dm.DomainID
	}
	return out
}
