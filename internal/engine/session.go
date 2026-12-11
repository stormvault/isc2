package engine

import (
	"errors"
	"fmt"
	"math"
	"math/rand"
	"sort"
	"time"

	"isc2prep/internal/model"
)

var (
	// ErrNoQuestionsAvailable is returned when no questions match the requested filter.
	ErrNoQuestionsAvailable = errors.New("no questions available for the requested filter")
	// ErrNoReviewItems is returned in review mode when there are no missed, shaky, or flagged items yet.
	ErrNoReviewItems = errors.New("no missed, shaky, or flagged questions to review yet")
	// ErrOptionEliminated is returned if the user tries to submit an option currently struck out.
	ErrOptionEliminated = errors.New("selected option is eliminated; un-eliminate it first")
	// ErrInvalidOption is returned when optionIdx is out of range 0..3.
	ErrInvalidOption = errors.New("invalid option index")
)

// SessionConfig configures a new interactive study, exam, CAT, drill, or review session.
type SessionConfig struct {
	Exam         *model.Exam
	Mode         model.Mode
	DomainFilter int           // 0 = all domains
	Count        int           // 0 = smart default per mode
	Timed        bool          // always forced true in exam and cat modes
	TimeLimit    time.Duration // 0 = auto-calculated proportionally from exam_info
	QuestionIDs  []string      // optional explicit subset (e.g. Drill Weak from SessionReport)
	Store        *Store        // optional persistence store
	Now          func() time.Time
	RandSeed     int64 // 0 = non-deterministic seed
}

// DefaultCountForMode returns the sensible default question count for a mode given the available pool size.
func DefaultCountForMode(mode model.Mode, poolSize int) int {
	if poolSize <= 0 {
		return 0
	}
	var want int
	switch mode {
	case model.ModeStudy, model.ModeDrill:
		want = 15
	case model.ModeExam, model.ModeCAT:
		want = 25
	case model.ModeReview:
		want = 20
	default:
		want = 15
	}
	if want > poolSize {
		return poolSize
	}
	return want
}

// DefaultTimeLimit calculates a realistic exam-paced duration proportional to exam_info.
func DefaultTimeLimit(exam *model.Exam, questionCount int) time.Duration {
	if questionCount <= 0 {
		return 0
	}
	secPerQ := 75.0
	if exam != nil && exam.ExamInfo.DurationMinutes > 0 && exam.ExamInfo.MaxQuestions > 0 {
		official := (float64(exam.ExamInfo.DurationMinutes) * 60.0) / float64(exam.ExamInfo.MaxQuestions)
		if official > secPerQ {
			secPerQ = official
		}
	}
	totalSec := math.Ceil(secPerQ * float64(questionCount))
	return time.Duration(totalSec) * time.Second
}

// Session manages the full runtime state of an active exam or study session.
type Session struct {
	exam         *model.Exam
	mode         model.Mode
	domainFilter int
	timed        bool
	timeLimit    time.Duration
	store        *Store
	nowFn        func() time.Time
	rng          *rand.Rand

	startedAt     time.Time
	questionStart time.Time
	finishedAt    time.Time
	finished      bool
	savedReport   *model.SessionReport

	targetCount int
	currentIdx  int
	records     []model.AnswerRecord

	// CAT-specific dynamic pool state.
	cat            *CATState
	catRemaining   []model.Question
	catAskedDomain map[int]int
}

// NewSession initializes a session according to cfg.
func NewSession(cfg SessionConfig) (*Session, error) {
	if cfg.Exam == nil {
		return nil, fmt.Errorf("exam is required")
	}
	mode := cfg.Mode
	if mode == "" {
		mode = model.ModeStudy
	}
	if mode == model.ModeGist {
		return nil, fmt.Errorf("gist mode is a concept explorer, not a question session")
	}

	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	now := nowFn()

	var rng *rand.Rand
	if cfg.RandSeed != 0 {
		rng = rand.New(rand.NewSource(cfg.RandSeed))
	} else {
		rng = rand.New(rand.NewSource(now.UnixNano()))
	}

	pool := buildCandidatePool(cfg)
	if len(pool) == 0 {
		if mode == model.ModeReview && len(cfg.QuestionIDs) == 0 {
			return nil, ErrNoReviewItems
		}
		return nil, ErrNoQuestionsAvailable
	}

	target := cfg.Count
	if target <= 0 {
		target = DefaultCountForMode(mode, len(pool))
	}
	if target > len(pool) {
		target = len(pool)
	}

	timed := cfg.Timed || mode.IsTimedByDefault()
	timeLimit := cfg.TimeLimit
	if timed && timeLimit <= 0 {
		timeLimit = DefaultTimeLimit(cfg.Exam, target)
	}

	s := &Session{
		exam:          cfg.Exam,
		mode:          mode,
		domainFilter:  cfg.DomainFilter,
		timed:         timed,
		timeLimit:     timeLimit,
		store:         cfg.Store,
		nowFn:         nowFn,
		rng:           rng,
		startedAt:     now,
		questionStart: now,
		targetCount:   target,
		currentIdx:    0,
	}

	if mode == model.ModeCAT {
		// Set realistic CAT minItems: allow early 95% confidence stopping on longer runs,
		// while respecting short explicit sessions (e.g. -n 4 runs all 4 items).
		minItems := target
		if target >= 15 {
			minItems = int(math.Round(float64(target) * 0.65))
			if minItems < 10 {
				minItems = 10
			}
		}
		s.cat = NewCATState(minItems, target, cfg.Exam.PassingThreshold())
		s.catRemaining = make([]model.Question, len(pool))
		copy(s.catRemaining, pool)
		s.catAskedDomain = make(map[int]int)
		s.appendNextCATQuestion()
	} else {
		var selected []model.Question
		switch {
		case len(cfg.QuestionIDs) > 0:
			selected = pool[:target]
		case mode == model.ModeReview:
			selected = pool[:target]
		case mode == model.ModeDrill:
			selected = selectDrillQuestions(cfg.Exam, pool, target, cfg.Store, now, rng)
		default:
			// study and exam modes select proportionally to official ISC2 domain weights.
			selected = selectWeightedQuestions(cfg.Exam, pool, target, rng)
		}

		s.records = make([]model.AnswerRecord, len(selected))
		for i, q := range selected {
			s.records[i] = s.newAnswerRecord(q)
		}
	}

	return s, nil
}

func buildCandidatePool(cfg SessionConfig) []model.Question {
	if len(cfg.QuestionIDs) > 0 {
		var out []model.Question
		seen := make(map[string]struct{}, len(cfg.QuestionIDs))
		for _, id := range cfg.QuestionIDs {
			if _, dup := seen[id]; dup {
				continue
			}
			if q, ok := cfg.Exam.QuestionByID(id); ok {
				if cfg.DomainFilter <= 0 || q.DomainID == cfg.DomainFilter {
					seen[id] = struct{}{}
					out = append(out, q)
				}
			}
		}
		return out
	}

	if cfg.Mode == model.ModeReview {
		if cfg.Store == nil {
			return nil
		}
		ids := cfg.Store.MissedOrFlaggedQuestionIDs(cfg.Exam, cfg.DomainFilter)
		out := make([]model.Question, 0, len(ids))
		for _, id := range ids {
			if q, ok := cfg.Exam.QuestionByID(id); ok {
				out = append(out, q)
			}
		}
		return out
	}

	return cfg.Exam.QuestionsForDomain(cfg.DomainFilter)
}

func (s *Session) newAnswerRecord(q model.Question) model.AnswerRecord {
	flagged := false
	if s.store != nil {
		flagged = s.store.IsFlagged(q.ID)
	}
	return model.AnswerRecord{
		Question:   q,
		Selected:   -1,
		Confidence: model.ConfidenceMedium,
		Flagged:    flagged,
	}
}

// selectWeightedQuestions selects target questions proportionally to official ISC2 domain weights
// using Hamilton (largest remainder) quota allocation with pool-size capping.
func selectWeightedQuestions(exam *model.Exam, pool []model.Question, target int, rng *rand.Rand) []model.Question {
	if target >= len(pool) {
		out := make([]model.Question, len(pool))
		copy(out, pool)
		rng.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
		return out
	}

	byDomain := make(map[int][]model.Question)
	for _, q := range pool {
		byDomain[q.DomainID] = append(byDomain[q.DomainID], q)
	}
	for domID := range byDomain {
		qs := byDomain[domID]
		rng.Shuffle(len(qs), func(i, j int) { qs[i], qs[j] = qs[j], qs[i] })
		byDomain[domID] = qs
	}

	type quota struct {
		domainID  int
		weight    float64
		allocated int
		remainder float64
		available int
	}

	var quotas []quota
	totalWeight := 0.0
	for _, d := range exam.Domains {
		avail := len(byDomain[d.ID])
		if avail == 0 {
			continue
		}
		w := float64(d.WeightPercent)
		if w <= 0 {
			w = 1
		}
		totalWeight += w
		quotas = append(quotas, quota{
			domainID:  d.ID,
			weight:    w,
			available: avail,
		})
	}

	assigned := 0
	for i := range quotas {
		exact := (quotas[i].weight / totalWeight) * float64(target)
		fl := int(math.Floor(exact))
		if fl > quotas[i].available {
			fl = quotas[i].available
		}
		quotas[i].allocated = fl
		quotas[i].remainder = exact - float64(fl)
		assigned += fl
	}

	// Distribute remaining seats by largest fractional remainder, then by domain weight.
	for assigned < target {
		best := -1
		for i := range quotas {
			if quotas[i].allocated >= quotas[i].available {
				continue
			}
			if best == -1 ||
				quotas[i].remainder > quotas[best].remainder+1e-9 ||
				(math.Abs(quotas[i].remainder-quotas[best].remainder) <= 1e-9 && quotas[i].weight > quotas[best].weight) {
				best = i
			}
		}
		if best == -1 {
			break
		}
		quotas[best].allocated++
		quotas[best].remainder -= 1.0
		assigned++
	}

	out := make([]model.Question, 0, target)
	for _, qt := range quotas {
		out = append(out, byDomain[qt.domainID][:qt.allocated]...)
	}
	rng.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

// selectDrillQuestions prioritizes Dangerous Misconceptions, missed items, overdue SM-2 items,
// Lucky Guesses, flagged items, and weak domains.
func selectDrillQuestions(exam *model.Exam, pool []model.Question, target int, store *Store, now time.Time, rng *rand.Rand) []model.Question {
	if store == nil {
		return selectWeightedQuestions(exam, pool, target, rng)
	}

	domainAcc := make(map[int]float64)
	sum := store.ExamSummary(exam, now)
	for _, dm := range sum.DomainMastery {
		if dm.TotalAttempts > 0 {
			domainAcc[dm.DomainID] = dm.Accuracy
		} else {
			domainAcc[dm.DomainID] = 65.0 // slight preference for unseen over already-strong domains
		}
	}

	type ranked struct {
		q     model.Question
		score float64
	}

	items := make([]ranked, 0, len(pool))
	for _, q := range pool {
		prio := 0.0
		qp, seen := store.QuestionState(q.ID)
		if seen && qp.TimesSeen > 0 {
			switch qp.LastOutcome {
			case model.OutcomeDangerousMisconception:
				prio += 140
			case model.OutcomeKnowledgeGap:
				prio += 110
			case model.OutcomeLuckyGuess:
				prio += 85
			case model.OutcomeMastered:
				prio += 10
			}
			if !qp.LastCorrect {
				prio += 40
			}
			if qp.IsDue(now) {
				overdueDays := now.Sub(qp.NextReview).Hours() / 24.0
				if overdueDays < 0 {
					overdueDays = 0
				}
				prio += 65 + math.Min(overdueDays*5.0, 30.0)
			}
			// Lower ease factor means historically harder for this learner.
			if qp.EaseFactor > 0 {
				prio += math.Max(0, (2.5-qp.EaseFactor)*25.0)
			}
		} else {
			// Unseen items rank above already-mastered not-due items, below missed/due items.
			prio += 45
		}

		if seen && qp.Flagged {
			prio += 35
		}

		// Weak domain boost (0..30 pts).
		acc := domainAcc[q.DomainID]
		prio += math.Max(0, (100.0-acc)*0.3)

		// Small jitter prevents identical ordering every run.
		prio += rng.Float64() * 4.0

		items = append(items, ranked{q: q, score: prio})
	}

	sort.Slice(items, func(i, j int) bool {
		return items[i].score > items[j].score
	})

	if target > len(items) {
		target = len(items)
	}
	out := make([]model.Question, target)
	for i := 0; i < target; i++ {
		out[i] = items[i].q
	}
	return out
}

func (s *Session) appendNextCATQuestion() bool {
	if s.cat == nil || len(s.catRemaining) == 0 || len(s.records) >= s.targetCount {
		return false
	}
	q, ok := SelectNextCATItem(s.exam, s.catRemaining, s.catAskedDomain, len(s.records), s.cat.Theta, s.rng)
	if !ok {
		return false
	}
	// Remove chosen question from catRemaining.
	for i := range s.catRemaining {
		if s.catRemaining[i].ID == q.ID {
			s.catRemaining = append(s.catRemaining[:i], s.catRemaining[i+1:]...)
			break
		}
	}
	s.catAskedDomain[q.DomainID]++
	s.records = append(s.records, s.newAnswerRecord(q))
	return true
}

// Exam returns the session's exam.
func (s *Session) Exam() *model.Exam { return s.exam }

// Mode returns the session's mode.
func (s *Session) Mode() model.Mode { return s.mode }

// DomainFilter returns the filtered domain ID (0 for all domains).
func (s *Session) DomainFilter() int { return s.domainFilter }

// IsTimed reports whether a countdown timer is active.
func (s *Session) IsTimed() bool { return s.timed }

// TimeLimit returns the total countdown duration (0 if untimed).
func (s *Session) TimeLimit() time.Duration { return s.timeLimit }

// ElapsedTime returns how long the session has been running.
func (s *Session) ElapsedTime() time.Duration {
	if s.finished {
		return s.finishedAt.Sub(s.startedAt)
	}
	d := s.nowFn().Sub(s.startedAt)
	if d < 0 {
		return 0
	}
	return d
}

// RemainingTime returns the remaining countdown duration (clamped at 0).
func (s *Session) RemainingTime() time.Duration {
	if !s.timed || s.timeLimit <= 0 {
		return 0
	}
	rem := s.timeLimit - s.ElapsedTime()
	if rem < 0 {
		return 0
	}
	return rem
}

// IsTimeExpired reports whether a timed session's clock has reached zero.
func (s *Session) IsTimeExpired() bool {
	return s.timed && s.timeLimit > 0 && s.RemainingTime() <= 0
}

// CurrentIndex returns the 0-based index of the active question.
func (s *Session) CurrentIndex() int { return s.currentIdx }

// TotalTarget returns the maximum/planned question count for this session.
func (s *Session) TotalTarget() int { return s.targetCount }

// LoadedCount returns how many question slots are currently loaded (equals TotalTarget except in CAT).
func (s *Session) LoadedCount() int { return len(s.records) }

// AnsweredCount returns how many questions have been answered so far.
func (s *Session) AnsweredCount() int {
	n := 0
	for _, r := range s.records {
		if r.Answered {
			n++
		}
	}
	return n
}

// CurrentQuestion returns the active question.
func (s *Session) CurrentQuestion() (model.Question, bool) {
	if s.currentIdx < 0 || s.currentIdx >= len(s.records) {
		return model.Question{}, false
	}
	return s.records[s.currentIdx].Question, true
}

// CurrentRecord returns a pointer to the active AnswerRecord.
func (s *Session) CurrentRecord() (*model.AnswerRecord, bool) {
	if s.currentIdx < 0 || s.currentIdx >= len(s.records) {
		return nil, false
	}
	return &s.records[s.currentIdx], true
}

// RecordAt returns a pointer to the AnswerRecord at idx.
func (s *Session) RecordAt(idx int) (*model.AnswerRecord, bool) {
	if idx < 0 || idx >= len(s.records) {
		return nil, false
	}
	return &s.records[idx], true
}

// Records returns a copy of all session AnswerRecords.
func (s *Session) Records() []model.AnswerRecord {
	out := make([]model.AnswerRecord, len(s.records))
	copy(out, s.records)
	return out
}

// ToggleEliminate toggles Pearson VUE-style strikethrough elimination for optionIdx (0..3).
func (s *Session) ToggleEliminate(optionIdx int) bool {
	rec, ok := s.CurrentRecord()
	if !ok || optionIdx < 0 || optionIdx >= 4 {
		return false
	}
	rec.Eliminated[optionIdx] = !rec.Eliminated[optionIdx]
	return rec.Eliminated[optionIdx]
}

// IsEliminated reports whether optionIdx is struck through on the current question.
func (s *Session) IsEliminated(optionIdx int) bool {
	rec, ok := s.CurrentRecord()
	if !ok || optionIdx < 0 || optionIdx >= 4 {
		return false
	}
	return rec.Eliminated[optionIdx]
}

// SetConfidence sets the learner's confidence level on the current question.
func (s *Session) SetConfidence(conf model.Confidence) {
	rec, ok := s.CurrentRecord()
	if !ok {
		return
	}
	if conf == "" {
		conf = model.ConfidenceMedium
	}
	rec.Confidence = conf
}

// CycleConfidence cycles confidence through Medium -> High -> Low -> Medium.
func (s *Session) CycleConfidence() model.Confidence {
	rec, ok := s.CurrentRecord()
	if !ok {
		return model.ConfidenceMedium
	}
	rec.Confidence = rec.Confidence.Cycle()
	return rec.Confidence
}

// ToggleFlag toggles the review flag on the current question and persists it if Store is configured.
func (s *Session) ToggleFlag() bool {
	rec, ok := s.CurrentRecord()
	if !ok {
		return false
	}
	rec.Flagged = !rec.Flagged
	if s.store != nil {
		_ = s.store.SetFlag(s.exam.ID, rec.Question, rec.Flagged)
	}
	return rec.Flagged
}

// MarkHintUsed records that the learner viewed the ISC2 mindset hint on the current question.
func (s *Session) MarkHintUsed() {
	rec, ok := s.CurrentRecord()
	if !ok {
		return
	}
	rec.HintUsed = true
}

func (s *Session) flushQuestionTimer() {
	rec, ok := s.CurrentRecord()
	if !ok {
		return
	}
	now := s.nowFn()
	delta := now.Sub(s.questionStart)
	if delta > 0 {
		rec.TimeSpent += delta
	}
	s.questionStart = now
}

// SubmitAnswer submits optionIdx (0..3) for the active question.
// Returns ErrOptionEliminated if optionIdx is struck through.
func (s *Session) SubmitAnswer(optionIdx int) (model.AnswerRecord, error) {
	rec, ok := s.CurrentRecord()
	if !ok {
		return model.AnswerRecord{}, fmt.Errorf("no active question")
	}
	if optionIdx < 0 || optionIdx >= len(rec.Question.Options) {
		return model.AnswerRecord{}, ErrInvalidOption
	}
	if rec.Eliminated[optionIdx] {
		return model.AnswerRecord{}, ErrOptionEliminated
	}

	s.flushQuestionTimer()

	alreadyAnswered := rec.Answered
	rec.Selected = optionIdx
	rec.Correct = optionIdx == rec.Question.Correct
	if rec.Confidence == "" {
		rec.Confidence = model.ConfidenceMedium
	}
	rec.Outcome = model.ClassifyOutcome(rec.Correct, rec.Confidence)
	rec.Answered = true

	if s.mode == model.ModeCAT && s.cat != nil && !alreadyAnswered {
		s.cat.RecordResponse(rec.Question.Difficulty, rec.Correct)
		rec.ThetaAfter = s.cat.Theta
		rec.SEAfter = s.cat.SE
	}

	return *rec, nil
}

// Next advances to the next question. In CAT mode, it dynamically selects the next
// optimal adaptive item if the stopping criterion has not been met.
// Returns false when no further question is available (session ready to Finish).
func (s *Session) Next() bool {
	s.flushQuestionTimer()

	if s.mode == model.ModeCAT {
		if s.cat != nil && s.cat.ShouldStop {
			return false
		}
		if s.currentIdx+1 < len(s.records) {
			s.currentIdx++
			s.questionStart = s.nowFn()
			return true
		}
		if s.appendNextCATQuestion() {
			s.currentIdx = len(s.records) - 1
			s.questionStart = s.nowFn()
			return true
		}
		return false
	}

	if s.currentIdx+1 < len(s.records) {
		s.currentIdx++
		s.questionStart = s.nowFn()
		return true
	}
	return false
}

// Prev moves to the previous question if available.
func (s *Session) Prev() bool {
	if s.currentIdx <= 0 {
		return false
	}
	s.flushQuestionTimer()
	s.currentIdx--
	s.questionStart = s.nowFn()
	return true
}

// JumpTo moves directly to question index idx (0-based).
func (s *Session) JumpTo(idx int) bool {
	if idx < 0 || idx >= len(s.records) {
		return false
	}
	s.flushQuestionTimer()
	s.currentIdx = idx
	s.questionStart = s.nowFn()
	return true
}

// IsComplete reports whether the session has finished or reached its natural end.
func (s *Session) IsComplete() bool {
	if s.finished {
		return true
	}
	if s.mode == model.ModeCAT && s.cat != nil {
		return s.cat.ShouldStop || (len(s.catRemaining) == 0 && s.AnsweredCount() >= len(s.records))
	}
	return s.AnsweredCount() >= len(s.records)
}

// CATStatus returns the current IRT adaptive state (zero-valued for non-CAT modes).
func (s *Session) CATStatus() CATStatus {
	if s.cat == nil {
		return CATStatus{}
	}
	return s.cat.Status()
}

// Finish finalizes the session, builds the SessionReport, and persists progress once to Store.
func (s *Session) Finish() (model.SessionReport, error) {
	if s.finished && s.savedReport != nil {
		return *s.savedReport, nil
	}

	s.flushQuestionTimer()
	s.finished = true
	s.finishedAt = s.nowFn()

	report := BuildSessionReport(
		s.exam,
		s.mode,
		s.domainFilter,
		s.startedAt,
		s.finishedAt,
		s.records,
		s.cat,
	)

	var saveErr error
	if s.store != nil {
		saveErr = s.store.RecordSession(report)
	}
	s.savedReport = &report
	return report, saveErr
}

// DrillWeakConfig builds a follow-up ModeDrill SessionConfig targeting the missed,
// dangerous-misconception, lucky-guess, and flagged items from report.
func DrillWeakConfig(exam *model.Exam, report model.SessionReport, store *Store) SessionConfig {
	return SessionConfig{
		Exam:        exam,
		Mode:        model.ModeDrill,
		QuestionIDs: report.WeakQuestionIDs,
		Count:       len(report.WeakQuestionIDs),
		Store:       store,
	}
}
