package engine

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"isc2prep/internal/model"
)

func fixtureExam() *model.Exam {
	domains := []model.Domain{
		{ID: 1, Code: "D1", Name: "Security and Risk Management", WeightPercent: 40, Gist: "Governance and risk."},
		{ID: 2, Code: "D2", Name: "Asset Security", WeightPercent: 30, Gist: "Data lifecycle."},
		{ID: 3, Code: "D3", Name: "Security Operations", WeightPercent: 30, Gist: "Incident response."},
	}
	var questions []model.Question
	for _, d := range domains {
		for diff := 1; diff <= 5; diff++ {
			for n := 1; n <= 2; n++ {
				id := fmt.Sprintf("test-d%d-diff%d-%d", d.ID, diff, n)
				questions = append(questions, model.Question{
					ID:           id,
					DomainID:     d.ID,
					ObjectiveRef: fmt.Sprintf("%d.%d", d.ID, diff),
					Difficulty:   diff,
					ScenarioType: "decision",
					Stem:         fmt.Sprintf("Scenario stem for %s", id),
					Options:      []string{"Choice A", "Choice B", "Choice C", "Choice D"},
					Correct:      (diff + n) % 4,
					Hint:         "Think like a risk advisor.",
					Gist:         "Core takeaway.",
					Mindset:      "Management over point fixes.",
					Explanation:  "Detailed explanation.",
					OptionRationales: []string{
						"Rationale A",
						"Rationale B",
						"Rationale C",
						"Rationale D",
					},
					SourceRef: fmt.Sprintf("ISC2 Outline %d.%d", d.ID, diff),
					Tags:      []string{"risk"},
				})
			}
		}
	}

	return &model.Exam{
		ID:       "cissp",
		Name:     "CISSP",
		FullName: "Certified Information Systems Security Professional",
		ExamInfo: model.ExamInfo{
			Format:          "CAT",
			MinQuestions:    100,
			MaxQuestions:    150,
			DurationMinutes: 180,
			PassingScore:    700,
			MaxScore:        1000,
		},
		Domains:   domains,
		Questions: questions,
	}
}

func TestExamValidate(t *testing.T) {
	ex := fixtureExam()
	if err := ex.Validate(); err != nil {
		t.Fatalf("fixtureExam should be valid, got: %v", err)
	}

	bad := fixtureExam()
	bad.Domains[0].WeightPercent = 50 // sums to 110
	if err := bad.Validate(); err == nil {
		t.Fatalf("expected error when weights do not sum to 100")
	}

	dup := fixtureExam()
	dup.Questions[1].ID = dup.Questions[0].ID
	if err := dup.Validate(); err == nil {
		t.Fatalf("expected error for duplicate question ID")
	}
}

func TestSM2AndCalibration(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	// 1. Correct + High -> Mastered, interval grows 1 -> 6 -> >6.
	qp := model.QuestionProgress{QuestionID: "q1", ExamID: "cissp", DomainID: 1, EaseFactor: 2.5}
	qp = UpdateSM2(qp, true, model.ConfidenceHigh, now)
	if qp.LastOutcome != model.OutcomeMastered || qp.IntervalDays != 1 || qp.Repetitions != 1 {
		t.Fatalf("unexpected first mastered state: %+v", qp)
	}
	qp = UpdateSM2(qp, true, model.ConfidenceHigh, now.Add(24*time.Hour))
	if qp.IntervalDays != 6 || qp.Repetitions != 2 {
		t.Fatalf("unexpected second mastered state: %+v", qp)
	}
	qp = UpdateSM2(qp, true, model.ConfidenceHigh, now.Add(7*24*time.Hour))
	if qp.IntervalDays <= 6 || qp.Repetitions != 3 {
		t.Fatalf("expected growing interval on 3rd rep: %+v", qp)
	}

	// 2. Correct + Low -> Lucky Guess, interval capped at 1 day even after repetitions.
	qp = UpdateSM2(qp, true, model.ConfidenceLow, now.Add(20*24*time.Hour))
	if qp.LastOutcome != model.OutcomeLuckyGuess || qp.IntervalDays != 1 {
		t.Fatalf("lucky guess should cap interval to 1 day: %+v", qp)
	}

	// 3. Wrong + High -> Dangerous Misconception, resets repetitions and is immediately due.
	beforeEF := qp.EaseFactor
	wrongTime := now.Add(21 * 24 * time.Hour)
	qp = UpdateSM2(qp, false, model.ConfidenceHigh, wrongTime)
	if qp.LastOutcome != model.OutcomeDangerousMisconception {
		t.Fatalf("expected DangerousMisconception, got %s", qp.LastOutcome)
	}
	if qp.Repetitions != 0 || !qp.IsDue(wrongTime) {
		t.Fatalf("wrong answer should reset reps and be immediately due: %+v", qp)
	}
	if qp.EaseFactor >= beforeEF {
		t.Fatalf("dangerous misconception should decrease ease factor: before=%.3f after=%.3f", beforeEF, qp.EaseFactor)
	}
}

func TestCATAdaptiveAndScoring(t *testing.T) {
	// PassingTheta maps directly to 700.
	if got := ScoreFromTheta(PassingTheta, 700); got != 700 {
		t.Fatalf("ScoreFromTheta(PassingTheta) = %d, want 700", got)
	}
	if ScoreFromTheta(1.5, 700) <= 700 {
		t.Fatalf("theta > PassingTheta must score > 700")
	}
	if ScoreFromTheta(-0.5, 700) >= 700 {
		t.Fatalf("theta < PassingTheta must score < 700")
	}

	// All-correct responses drive theta upward and trigger early PASS stop when confident.
	ex := fixtureExam()
	clock := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	sess, err := NewSession(SessionConfig{
		Exam:     ex,
		Mode:     model.ModeCAT,
		Count:    25,
		RandSeed: 42,
		Now:      func() time.Time { clock = clock.Add(15 * time.Second); return clock },
	})
	if err != nil {
		t.Fatalf("NewSession(CAT) failed: %v", err)
	}

	var thetas []float64
	for {
		q, ok := sess.CurrentQuestion()
		if !ok {
			break
		}
		sess.SetConfidence(model.ConfidenceHigh)
		rec, err := sess.SubmitAnswer(q.Correct)
		if err != nil {
			t.Fatalf("SubmitAnswer failed: %v", err)
		}
		thetas = append(thetas, rec.ThetaAfter)
		if !sess.Next() {
			break
		}
	}

	report, err := sess.Finish()
	if err != nil {
		t.Fatalf("Finish failed: %v", err)
	}
	if !report.Passed || report.ScaledScore < 800 {
		t.Fatalf("all-correct CAT should pass comfortably, got score=%d passed=%v", report.ScaledScore, report.Passed)
	}
	if report.CATFinalTheta <= PassingTheta {
		t.Fatalf("expected theta > PassingTheta, got %.3f", report.CATFinalTheta)
	}
	if report.CATStopReason == "" {
		t.Fatalf("expected non-empty CATStopReason")
	}
	if len(thetas) < 10 || thetas[len(thetas)-1] <= thetas[0] {
		t.Fatalf("expected theta to increase across correct answers: %v", thetas)
	}
	// Verify content balancing touched all 3 domains.
	if len(report.Domains) != 3 {
		t.Fatalf("expected CAT content balancing across all 3 domains, got %d", len(report.Domains))
	}

	// Short explicit CAT session (-n 4) runs exactly 4 items.
	shortSess, err := NewSession(SessionConfig{
		Exam:     ex,
		Mode:     model.ModeCAT,
		Count:    4,
		RandSeed: 7,
	})
	if err != nil {
		t.Fatalf("short CAT failed: %v", err)
	}
	count := 0
	for {
		q, ok := shortSess.CurrentQuestion()
		if !ok {
			break
		}
		if _, err := shortSess.SubmitAnswer(q.Correct); err != nil {
			t.Fatalf("short CAT submit failed: %v", err)
		}
		count++
		if !shortSess.Next() {
			break
		}
	}
	if count != 4 {
		t.Fatalf("short CAT -n 4 ran %d items, want 4", count)
	}
}

func TestWeightedSelectionProportionalToOfficialWeights(t *testing.T) {
	ex := fixtureExam() // 40% D1, 30% D2, 30% D3
	sess, err := NewSession(SessionConfig{
		Exam:     ex,
		Mode:     model.ModeExam,
		Count:    20,
		RandSeed: 99,
	})
	if err != nil {
		t.Fatalf("NewSession(Exam) failed: %v", err)
	}
	counts := map[int]int{}
	for _, rec := range sess.Records() {
		counts[rec.Question.DomainID]++
	}
	// Exact Hamilton quotas for 20 questions at 40/30/30 are 8, 6, 6.
	if counts[1] != 8 || counts[2] != 6 || counts[3] != 6 {
		t.Fatalf("expected 8/6/6 proportional split, got %v", counts)
	}
}

func TestSessionEliminationConfidenceNavigationAndStore(t *testing.T) {
	tmpDir := t.TempDir()
	store, err := OpenStore(tmpDir)
	if err != nil {
		t.Fatalf("OpenStore failed: %v", err)
	}

	ex := fixtureExam()
	now := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	sess, err := NewSession(SessionConfig{
		Exam:     ex,
		Mode:     model.ModeStudy,
		Count:    4,
		Store:    store,
		RandSeed: 123,
		Now:      func() time.Time { now = now.Add(20 * time.Second); return now },
	})
	if err != nil {
		t.Fatalf("NewSession(Study) failed: %v", err)
	}

	// Test strikethrough guard prevents submitting an eliminated option.
	q0, _ := sess.CurrentQuestion()
	if !sess.ToggleEliminate(q0.Correct) {
		t.Fatalf("expected option to become eliminated")
	}
	if _, err := sess.SubmitAnswer(q0.Correct); err != ErrOptionEliminated {
		t.Fatalf("expected ErrOptionEliminated, got %v", err)
	}
	// Un-eliminate and submit with Low confidence -> Lucky Guess.
	if sess.ToggleEliminate(q0.Correct) {
		t.Fatalf("expected option to be un-eliminated")
	}
	sess.SetConfidence(model.ConfidenceLow)
	sess.ToggleFlag()
	rec0, err := sess.SubmitAnswer(q0.Correct)
	if err != nil || rec0.Outcome != model.OutcomeLuckyGuess || !rec0.Flagged {
		t.Fatalf("unexpected rec0: %+v err=%v", rec0, err)
	}

	// Question 1: wrong + high confidence -> Dangerous Misconception.
	if !sess.Next() {
		t.Fatalf("expected next question")
	}
	q1, _ := sess.CurrentQuestion()
	wrongOpt := (q1.Correct + 1) % 4
	sess.SetConfidence(model.ConfidenceHigh)
	rec1, err := sess.SubmitAnswer(wrongOpt)
	if err != nil || rec1.Outcome != model.OutcomeDangerousMisconception {
		t.Fatalf("expected DangerousMisconception, got %+v err=%v", rec1, err)
	}

	// Question 2: correct + high -> Mastered.
	sess.Next()
	q2, _ := sess.CurrentQuestion()
	sess.SetConfidence(model.ConfidenceHigh)
	if _, err := sess.SubmitAnswer(q2.Correct); err != nil {
		t.Fatalf("submit q2 failed: %v", err)
	}

	// Question 3: wrong + medium -> Knowledge Gap.
	sess.Next()
	q3, _ := sess.CurrentQuestion()
	sess.SetConfidence(model.ConfidenceMedium)
	if _, err := sess.SubmitAnswer((q3.Correct + 2) % 4); err != nil {
		t.Fatalf("submit q3 failed: %v", err)
	}

	report, err := sess.Finish()
	if err != nil {
		t.Fatalf("Finish failed: %v", err)
	}
	if report.Calibration.Mastered != 1 ||
		report.Calibration.LuckyGuesses != 1 ||
		report.Calibration.DangerousMisconceptions != 1 ||
		report.Calibration.KnowledgeGaps != 1 {
		t.Fatalf("unexpected calibration matrix: %+v", report.Calibration)
	}
	if math.Abs(report.RawAccuracy-50.0) > 0.1 {
		t.Fatalf("expected 50%% raw accuracy, got %.1f", report.RawAccuracy)
	}
	if len(report.WeakQuestionIDs) != 3 { // lucky guess (also flagged), dangerous misconception, knowledge gap
		t.Fatalf("expected 3 weak questions, got %d (%v)", len(report.WeakQuestionIDs), report.WeakQuestionIDs)
	}

	// Calling Finish twice must be idempotent (only 1 session recorded).
	if _, err := sess.Finish(); err != nil {
		t.Fatalf("second Finish failed: %v", err)
	}

	// Re-open store from disk and confirm atomic persistence.
	reloaded, err := OpenStore(tmpDir)
	if err != nil {
		t.Fatalf("re-OpenStore failed: %v", err)
	}
	sum := reloaded.ExamSummary(ex, now)
	if sum.SessionsCompleted != 1 || sum.SeenQuestions != 4 || sum.FlaggedCount != 1 {
		t.Fatalf("unexpected reloaded ExamSummary: %+v", sum)
	}
	if sum.DueForReview != 2 { // the 2 missed questions are immediately due
		t.Fatalf("expected 2 due questions (the 2 misses), got %d", sum.DueForReview)
	}

	// Drill mode should surface Dangerous Misconception (q1) first!
	drillSess, err := NewSession(SessionConfig{
		Exam:     ex,
		Mode:     model.ModeDrill,
		Count:    5,
		Store:    reloaded,
		RandSeed: 5,
		Now:      func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewSession(Drill) failed: %v", err)
	}
	firstDrillQ, _ := drillSess.CurrentQuestion()
	if firstDrillQ.ID != q1.ID {
		t.Fatalf("expected drill mode to prioritize Dangerous Misconception %s first, got %s", q1.ID, firstDrillQ.ID)
	}

	// DrillWeakConfig helper builds a targeted drill directly from report.
	weakCfg := DrillWeakConfig(ex, report, reloaded)
	weakSess, err := NewSession(weakCfg)
	if err != nil || weakSess.TotalTarget() != 3 {
		t.Fatalf("DrillWeakConfig session failed: count=%d err=%v", weakSess.TotalTarget(), err)
	}

	// Review mode should find the 3 missed/lucky-guess/flagged items.
	revSess, err := NewSession(SessionConfig{
		Exam:  ex,
		Mode:  model.ModeReview,
		Store: reloaded,
	})
	if err != nil || revSess.TotalTarget() != 3 {
		t.Fatalf("Review mode failed: count=%d err=%v", revSess.TotalTarget(), err)
	}

	// ResetExam clears progress cleanly.
	if err := reloaded.ResetExam("cissp"); err != nil {
		t.Fatalf("ResetExam failed: %v", err)
	}
	afterReset := reloaded.ExamSummary(ex, now)
	if afterReset.SeenQuestions != 0 || afterReset.SessionsCompleted != 0 {
		t.Fatalf("expected clean state after ResetExam, got %+v", afterReset)
	}
}

func TestStoreEdgeCasesEmptyAndCorrupt(t *testing.T) {
	// 1. Empty progress file recovers cleanly.
	dir1 := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir1, "progress.json"), []byte(""), 0o600); err != nil {
		t.Fatal(err)
	}
	s1, err := OpenStore(dir1)
	if err != nil || s1.RecoveredFromCorruption {
		t.Fatalf("empty file should open cleanly without corruption warning: err=%v rec=%v", err, s1.RecoveredFromCorruption)
	}

	// 2. Corrupt JSON recovers cleanly and writes a backup file.
	dir2 := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir2, "progress.json"), []byte("{not valid json!!!"), 0o600); err != nil {
		t.Fatal(err)
	}
	s2, err := OpenStore(dir2)
	if err != nil {
		t.Fatalf("corrupt file should recover without returning fatal error, got: %v", err)
	}
	if !s2.RecoveredFromCorruption || s2.RecoveryWarning == "" {
		t.Fatalf("expected RecoveredFromCorruption=true and non-empty warning")
	}
	matches, _ := filepath.Glob(filepath.Join(dir2, "progress.json.corrupt.*"))
	if len(matches) != 1 {
		t.Fatalf("expected 1 backup file for corrupted progress, found %v", matches)
	}

	// 3. DefaultDataDir respects ISC2_DATA_DIR > XDG_DATA_HOME.
	t.Setenv("ISC2_DATA_DIR", "")
	t.Setenv("XDG_DATA_HOME", filepath.Join("/tmp", "custom-xdg"))
	wantXDG := filepath.Join("/tmp", "custom-xdg", "isc2")
	if got := DefaultDataDir(); got != wantXDG {
		t.Fatalf("DefaultDataDir = %q, want %q", got, wantXDG)
	}
	wantISC2 := filepath.Join("/tmp", "custom-isc2-dir")
	t.Setenv("ISC2_DATA_DIR", wantISC2)
	if got := DefaultDataDir(); got != wantISC2 {
		t.Fatalf("DefaultDataDir with ISC2_DATA_DIR = %q, want %q", got, wantISC2)
	}
}

func TestResolveDataDirCrossPlatform(t *testing.T) {
	noEnv := func(string) string { return "" }
	noFiles := func(string) bool { return false }
	errDir := func() (string, error) { return "", errors.New("unavailable") }

	macHome := func() (string, error) { return "/Users/alice", nil }
	macCfg := func() (string, error) { return "/Users/alice/Library/Application Support", nil }
	linuxHome := func() (string, error) { return "/home/alice", nil }
	linuxCfg := func() (string, error) { return "/home/alice/.config", nil }
	winHome := func() (string, error) { return "/Users/alice", nil }
	winCfg := func() (string, error) { return "/Users/alice/AppData/Roaming", nil }

	tests := []struct {
		name        string
		explicitDir string
		goos        string
		env         map[string]string
		cfgFn       func() (string, error)
		homeFn      func() (string, error)
		existing    map[string]bool
		want        string
	}{
		{
			name:        "explicit flag beats all env vars and expands tilde",
			explicitDir: "~/custom-isc2",
			goos:        "darwin",
			env:         map[string]string{"ISC2_DATA_DIR": "/env/isc2", "XDG_DATA_HOME": "/env/xdg"},
			cfgFn:       macCfg,
			homeFn:      macHome,
			want:        filepath.Join("/Users/alice", "custom-isc2"),
		},
		{
			name:   "ISC2_DATA_DIR beats XDG_DATA_HOME and expands tilde",
			goos:   "darwin",
			env:    map[string]string{"ISC2_DATA_DIR": "~/my-isc2", "XDG_DATA_HOME": "/env/xdg"},
			cfgFn:  macCfg,
			homeFn: macHome,
			want:   filepath.Join("/Users/alice", "my-isc2"),
		},
		{
			name:   "explicit XDG_DATA_HOME honored on macOS",
			goos:   "darwin",
			env:    map[string]string{"XDG_DATA_HOME": "/Users/alice/.xdg"},
			cfgFn:  macCfg,
			homeFn: macHome,
			want:   filepath.Join("/Users/alice/.xdg", "isc2"),
		},
		{
			name:   "macOS fresh default uses Application Support",
			goos:   "darwin",
			cfgFn:  macCfg,
			homeFn: macHome,
			want:   filepath.Join("/Users/alice/Library/Application Support", "isc2"),
		},
		{
			name:   "macOS preserves legacy ~/.local/share/isc2 when native file absent",
			goos:   "darwin",
			cfgFn:  macCfg,
			homeFn: macHome,
			existing: map[string]bool{
				filepath.Join("/Users/alice", ".local", "share", "isc2", "progress.json"): true,
			},
			want: filepath.Join("/Users/alice", ".local", "share", "isc2"),
		},
		{
			name:   "macOS prefers native Application Support once native progress exists",
			goos:   "darwin",
			cfgFn:  macCfg,
			homeFn: macHome,
			existing: map[string]bool{
				filepath.Join("/Users/alice", ".local", "share", "isc2", "progress.json"):          true,
				filepath.Join("/Users/alice/Library/Application Support", "isc2", "progress.json"): true,
			},
			want: filepath.Join("/Users/alice/Library/Application Support", "isc2"),
		},
		{
			name:   "macOS falls back to home Library/Application Support if UserConfigDir fails",
			goos:   "darwin",
			cfgFn:  errDir,
			homeFn: macHome,
			want:   filepath.Join("/Users/alice", "Library", "Application Support", "isc2"),
		},
		{
			name:   "Linux and WSL default uses ~/.local/share/isc2 (not ~/.config)",
			goos:   "linux",
			cfgFn:  linuxCfg,
			homeFn: linuxHome,
			want:   filepath.Join("/home/alice", ".local", "share", "isc2"),
		},
		{
			name:   "Windows default uses UserConfigDir",
			goos:   "windows",
			cfgFn:  winCfg,
			homeFn: winHome,
			want:   filepath.Join("/Users/alice/AppData/Roaming", "isc2"),
		},
		{
			name:   "Windows fallback uses home AppData/Roaming when UserConfigDir fails",
			goos:   "windows",
			cfgFn:  errDir,
			homeFn: winHome,
			want:   filepath.Join("/Users/alice", "AppData", "Roaming", "isc2"),
		},
		{
			name:   "fallback to ./.isc2 when both UserConfigDir and UserHomeDir fail",
			goos:   "darwin",
			cfgFn:  errDir,
			homeFn: errDir,
			want:   filepath.Join(".", ".isc2"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			getenv := noEnv
			if tc.env != nil {
				getenv = func(k string) string { return tc.env[k] }
			}
			exists := noFiles
			if tc.existing != nil {
				exists = func(p string) bool { return tc.existing[p] }
			}
			got := resolveDataDir(tc.explicitDir, tc.goos, getenv, tc.cfgFn, tc.homeFn, exists)
			if got != tc.want {
				t.Fatalf("resolveDataDir() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestReplaceFileAtomicDrvFsFallback(t *testing.T) {
	// 1. Simulated WSL DrvFs / NTFS failure on direct rename over existing file:
	//    first rename(tmp, dst) fails with EPERM, backup-swap succeeds cleanly.
	dir := t.TempDir()
	dst := filepath.Join(dir, "progress.json")
	tmp := filepath.Join(dir, "progress-new.tmp")
	if err := os.WriteFile(dst, []byte(`{"version":1,"old":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tmp, []byte(`{"version":1,"new":true}`), 0o600); err != nil {
		t.Fatal(err)
	}

	firstCall := true
	fakeDrvFsRename := func(oldpath, newpath string) error {
		if firstCall && oldpath == tmp && newpath == dst {
			firstCall = false
			return &os.LinkError{Op: "rename", Old: oldpath, New: newpath, Err: syscall.EPERM}
		}
		return os.Rename(oldpath, newpath)
	}
	if err := replaceFileAtomicWith(tmp, dst, fakeDrvFsRename, os.Remove, pathExists); err != nil {
		t.Fatalf("replaceFileAtomicWith fallback failed: %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != `{"version":1,"new":true}` {
		t.Fatalf("unexpected dst content after fallback: %q err=%v", string(got), err)
	}
	baks, _ := filepath.Glob(filepath.Join(dir, "progress.json.bak.*"))
	if len(baks) != 0 {
		t.Fatalf("expected backup file cleaned up, found %v", baks)
	}

	// 2. If second rename fails, backup must be rolled back so existing data is preserved.
	dir2 := t.TempDir()
	dst2 := filepath.Join(dir2, "progress.json")
	tmp2 := filepath.Join(dir2, "progress-fail.tmp")
	if err := os.WriteFile(dst2, []byte(`{"safe":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tmp2, []byte(`{"new":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	failingRename := func(oldpath, newpath string) error {
		if oldpath == tmp2 && newpath == dst2 {
			return syscall.EACCES
		}
		return os.Rename(oldpath, newpath)
	}
	if err := replaceFileAtomicWith(tmp2, dst2, failingRename, os.Remove, pathExists); err == nil {
		t.Fatalf("expected error when replacing temp into dst always fails")
	}
	preserved, err := os.ReadFile(dst2)
	if err != nil || string(preserved) != `{"safe":true}` {
		t.Fatalf("expected rollback to preserve original progress.json, got %q err=%v", string(preserved), err)
	}

	// 3. Ignorable fsync error helper tolerates EINVAL and rejects real I/O errors.
	if !isIgnorableSyncErr(syscall.EINVAL) {
		t.Fatalf("expected EINVAL to be ignorable on Sync")
	}
	if isIgnorableSyncErr(syscall.EIO) {
		t.Fatalf("expected EIO NOT to be ignorable on Sync")
	}
}
