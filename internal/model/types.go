package model

import (
	"fmt"
	"strings"
	"time"
)

// Exam represents a complete ISC2 certification curriculum and question bank.
type Exam struct {
	ID               string     `json:"id"`
	Name             string     `json:"name"`
	FullName         string     `json:"full_name"`
	Tagline          string     `json:"tagline"`
	OutlineEffective string     `json:"outline_effective"`
	OfficialSources  []string   `json:"official_sources"`
	ExamInfo         ExamInfo   `json:"exam_info"`
	CodeOfEthics     []string   `json:"code_of_ethics"`
	ExamMindset      []string   `json:"exam_mindset"`
	Domains          []Domain   `json:"domains"`
	Questions        []Question `json:"questions"`
}

// ExamInfo holds official ISC2 certification exam blueprint metadata.
type ExamInfo struct {
	Format                string `json:"format"`
	MinQuestions          int    `json:"min_questions"`
	MaxQuestions          int    `json:"max_questions"`
	PretestItems          int    `json:"pretest_items"`
	DurationMinutes       int    `json:"duration_minutes"`
	PassingScore          int    `json:"passing_score"`
	MaxScore              int    `json:"max_score"`
	ExperienceRequirement string `json:"experience_requirement"`
}

// Domain represents one official ISC2 exam domain and its study guide.
type Domain struct {
	ID                 int          `json:"id"`
	Code               string       `json:"code"`
	Name               string       `json:"name"`
	WeightPercent      int          `json:"weight_percent"`
	Gist               string       `json:"gist"`
	KeyConcepts        []KeyConcept `json:"key_concepts"`
	OfficialObjectives []string     `json:"official_objectives"`
	Pitfalls           []string     `json:"pitfalls"`
}

// KeyConcept is a high-yield study card inside a domain.
type KeyConcept struct {
	Term        string `json:"term"`
	Gist        string `json:"gist"`
	ExamTip     string `json:"exam_tip"`
	OfficialRef string `json:"official_ref"`
}

// Question represents a single scenario-based ISC2 practice question.
type Question struct {
	ID               string   `json:"id"`
	DomainID         int      `json:"domain_id"`
	ObjectiveRef     string   `json:"objective_ref"`
	Difficulty       int      `json:"difficulty"`
	ScenarioType     string   `json:"scenario_type"`
	Stem             string   `json:"stem"`
	Options          []string `json:"options"`
	Correct          int      `json:"correct"`
	Hint             string   `json:"hint"`
	Gist             string   `json:"gist"`
	Mindset          string   `json:"mindset"`
	Explanation      string   `json:"explanation"`
	OptionRationales []string `json:"option_rationales"`
	SourceRef        string   `json:"source_ref"`
	Tags             []string `json:"tags"`
}

// DomainByID returns the domain matching the given numeric ID.
func (e *Exam) DomainByID(id int) (Domain, bool) {
	if e == nil {
		return Domain{}, false
	}
	for _, d := range e.Domains {
		if d.ID == id {
			return d, true
		}
	}
	return Domain{}, false
}

// QuestionByID returns the question matching the given ID.
func (e *Exam) QuestionByID(id string) (Question, bool) {
	if e == nil {
		return Question{}, false
	}
	for _, q := range e.Questions {
		if q.ID == id {
			return q, true
		}
	}
	return Question{}, false
}

// QuestionsForDomain returns all questions belonging to domainID (or all questions if domainID <= 0).
func (e *Exam) QuestionsForDomain(domainID int) []Question {
	if e == nil {
		return nil
	}
	if domainID <= 0 {
		out := make([]Question, len(e.Questions))
		copy(out, e.Questions)
		return out
	}
	var out []Question
	for _, q := range e.Questions {
		if q.DomainID == domainID {
			out = append(out, q)
		}
	}
	return out
}

// PassingThreshold returns the passing scaled score (defaulting to 700 if unset).
func (e *Exam) PassingThreshold() int {
	if e != nil && e.ExamInfo.PassingScore > 0 {
		return e.ExamInfo.PassingScore
	}
	return 700
}

// MaxScaledScore returns the maximum scaled score (defaulting to 1000 if unset).
func (e *Exam) MaxScaledScore() int {
	if e != nil && e.ExamInfo.MaxScore > 0 {
		return e.ExamInfo.MaxScore
	}
	return 1000
}

// Validate checks structural integrity of an Exam dataset.
func (e *Exam) Validate() error {
	if e == nil {
		return fmt.Errorf("exam is nil")
	}
	if strings.TrimSpace(e.ID) == "" {
		return fmt.Errorf("exam id is empty")
	}
	if strings.TrimSpace(e.Name) == "" {
		return fmt.Errorf("exam %q name is empty", e.ID)
	}
	if len(e.Domains) == 0 {
		return fmt.Errorf("exam %q has no domains", e.ID)
	}

	domainIDs := make(map[int]struct{}, len(e.Domains))
	weightSum := 0
	for _, d := range e.Domains {
		if d.ID <= 0 {
			return fmt.Errorf("exam %q has invalid domain id %d", e.ID, d.ID)
		}
		if _, dup := domainIDs[d.ID]; dup {
			return fmt.Errorf("exam %q has duplicate domain id %d", e.ID, d.ID)
		}
		domainIDs[d.ID] = struct{}{}
		if strings.TrimSpace(d.Name) == "" {
			return fmt.Errorf("exam %q domain %d has empty name", e.ID, d.ID)
		}
		if d.WeightPercent <= 0 {
			return fmt.Errorf("exam %q domain %d has non-positive weight %d", e.ID, d.ID, d.WeightPercent)
		}
		weightSum += d.WeightPercent
	}
	if weightSum != 100 {
		return fmt.Errorf("exam %q domain weights sum to %d, want 100", e.ID, weightSum)
	}

	if len(e.Questions) == 0 {
		return fmt.Errorf("exam %q has no questions", e.ID)
	}
	qIDs := make(map[string]struct{}, len(e.Questions))
	for _, q := range e.Questions {
		if strings.TrimSpace(q.ID) == "" {
			return fmt.Errorf("exam %q contains question with empty id", e.ID)
		}
		if _, dup := qIDs[q.ID]; dup {
			return fmt.Errorf("exam %q has duplicate question id %q", e.ID, q.ID)
		}
		qIDs[q.ID] = struct{}{}
		if _, ok := domainIDs[q.DomainID]; !ok {
			return fmt.Errorf("exam %q question %q references unknown domain_id %d", e.ID, q.ID, q.DomainID)
		}
		if q.Difficulty < 1 || q.Difficulty > 5 {
			return fmt.Errorf("exam %q question %q difficulty %d out of range 1..5", e.ID, q.ID, q.Difficulty)
		}
		if strings.TrimSpace(q.Stem) == "" {
			return fmt.Errorf("exam %q question %q has empty stem", e.ID, q.ID)
		}
		if len(q.Options) != 4 {
			return fmt.Errorf("exam %q question %q has %d options, want 4", e.ID, q.ID, len(q.Options))
		}
		if q.Correct < 0 || q.Correct >= len(q.Options) {
			return fmt.Errorf("exam %q question %q correct index %d out of range 0..3", e.ID, q.ID, q.Correct)
		}
		if len(q.OptionRationales) != 4 {
			return fmt.Errorf("exam %q question %q has %d option_rationales, want 4", e.ID, q.ID, len(q.OptionRationales))
		}
		if strings.TrimSpace(q.Gist) == "" {
			return fmt.Errorf("exam %q question %q has empty gist", e.ID, q.ID)
		}
		if strings.TrimSpace(q.Explanation) == "" {
			return fmt.Errorf("exam %q question %q has empty explanation", e.ID, q.ID)
		}
	}
	return nil
}

// Mode identifies how the user studies or simulates an ISC2 exam.
type Mode string

const (
	ModeStudy  Mode = "study"
	ModeExam   Mode = "exam"
	ModeCAT    Mode = "cat"
	ModeDrill  Mode = "drill"
	ModeGist   Mode = "gist"
	ModeReview Mode = "review"
)

// AllModes lists modes in canonical UI display order.
var AllModes = []Mode{
	ModeStudy,
	ModeExam,
	ModeCAT,
	ModeDrill,
	ModeGist,
	ModeReview,
}

// ParseMode parses a case-insensitive mode name.
func ParseMode(raw string) (Mode, bool) {
	switch Mode(strings.ToLower(strings.TrimSpace(raw))) {
	case ModeStudy:
		return ModeStudy, true
	case ModeExam:
		return ModeExam, true
	case ModeCAT:
		return ModeCAT, true
	case ModeDrill:
		return ModeDrill, true
	case ModeGist:
		return ModeGist, true
	case ModeReview:
		return ModeReview, true
	default:
		return "", false
	}
}

// Label returns a human-friendly display label for the mode.
func (m Mode) Label() string {
	switch m {
	case ModeStudy:
		return "Guided Study"
	case ModeExam:
		return "Exam Sim (Timed)"
	case ModeCAT:
		return "Adaptive CAT Sim"
	case ModeDrill:
		return "Weakness & SR Drill"
	case ModeGist:
		return "Domain & Gist Explorer"
	case ModeReview:
		return "Review Missed/Flagged"
	default:
		return string(m)
	}
}

// Description returns a short one-line description of the mode.
func (m Mode) Description() string {
	switch m {
	case ModeStudy:
		return "Immediate feedback, The Gist, ISC2 Mindset, distractor autopsy, and hints"
	case ModeExam:
		return "Timed simulation weighted to the official ISC2 exam outline; debrief at the end"
	case ModeCAT:
		return "IRT adaptive difficulty targeting your ability (theta) vs the 700 passing bar"
	case ModeDrill:
		return "SM-2 spaced repetition prioritizing overdue, missed, lucky guesses, and misconceptions"
	case ModeGist:
		return "Explore official domains, high-yield concept cards, Code of Ethics, and pitfalls"
	case ModeReview:
		return "Revisit missed and flagged questions from prior sessions with full rationales"
	default:
		return ""
	}
}

// IsTimedByDefault reports whether the mode always enables the exam countdown timer.
func (m Mode) IsTimedByDefault() bool {
	return m == ModeExam || m == ModeCAT
}

// ShowsImmediateFeedback reports whether answers show immediate deep-dive explanations.
func (m Mode) ShowsImmediateFeedback() bool {
	return m == ModeStudy || m == ModeDrill || m == ModeReview
}

// AllowsHints reports whether the user can open a mindset hint before answering.
func (m Mode) AllowsHints() bool {
	return m == ModeStudy || m == ModeDrill || m == ModeReview
}

// AllowsNavigation reports whether the user can freely skip/revisit questions before finishing.
func (m Mode) AllowsNavigation() bool {
	return m == ModeExam
}

// Confidence tracks the learner's self-assessed certainty before submitting an answer.
type Confidence string

const (
	ConfidenceHigh   Confidence = "high"
	ConfidenceMedium Confidence = "medium"
	ConfidenceLow    Confidence = "low"
)

// Cycle advances confidence through Medium -> High -> Low -> Medium.
func (c Confidence) Cycle() Confidence {
	switch c {
	case ConfidenceMedium:
		return ConfidenceHigh
	case ConfidenceHigh:
		return ConfidenceLow
	case ConfidenceLow:
		return ConfidenceMedium
	default:
		return ConfidenceMedium
	}
}

// Label returns a display string for confidence.
func (c Confidence) Label() string {
	switch c {
	case ConfidenceHigh:
		return "High"
	case ConfidenceMedium:
		return "Medium"
	case ConfidenceLow:
		return "Low (Guess)"
	default:
		return "Medium"
	}
}

// CalibrationOutcome classifies an answer by correctness and confidence.
type CalibrationOutcome string

const (
	OutcomeMastered               CalibrationOutcome = "mastered"
	OutcomeLuckyGuess             CalibrationOutcome = "lucky_guess"
	OutcomeDangerousMisconception CalibrationOutcome = "dangerous_misconception"
	OutcomeKnowledgeGap           CalibrationOutcome = "knowledge_gap"
)

// ClassifyOutcome computes the confidence calibration quadrant for an answer.
func ClassifyOutcome(correct bool, conf Confidence) CalibrationOutcome {
	if conf == "" {
		conf = ConfidenceMedium
	}
	if correct {
		if conf == ConfidenceLow {
			return OutcomeLuckyGuess
		}
		return OutcomeMastered
	}
	if conf == ConfidenceHigh {
		return OutcomeDangerousMisconception
	}
	return OutcomeKnowledgeGap
}

// Label returns a human-readable calibration quadrant label.
func (o CalibrationOutcome) Label() string {
	switch o {
	case OutcomeMastered:
		return "Mastered"
	case OutcomeLuckyGuess:
		return "Lucky Guess"
	case OutcomeDangerousMisconception:
		return "Dangerous Misconception"
	case OutcomeKnowledgeGap:
		return "Knowledge Gap"
	default:
		return string(o)
	}
}

// CalibrationMatrix aggregates counts across the 4 confidence calibration quadrants.
type CalibrationMatrix struct {
	Mastered                int `json:"mastered"`
	LuckyGuesses            int `json:"lucky_guesses"`
	DangerousMisconceptions int `json:"dangerous_misconceptions"`
	KnowledgeGaps           int `json:"knowledge_gaps"`
}

// Add increments the quadrant matching outcome.
func (m *CalibrationMatrix) Add(outcome CalibrationOutcome) {
	switch outcome {
	case OutcomeMastered:
		m.Mastered++
	case OutcomeLuckyGuess:
		m.LuckyGuesses++
	case OutcomeDangerousMisconception:
		m.DangerousMisconceptions++
	case OutcomeKnowledgeGap:
		m.KnowledgeGaps++
	}
}

// Total returns the sum of all recorded outcomes.
func (m CalibrationMatrix) Total() int {
	return m.Mastered + m.LuckyGuesses + m.DangerousMisconceptions + m.KnowledgeGaps
}

// ReadinessVerdict summarizes exam-day readiness relative to the 700/1000 passing bar.
type ReadinessVerdict string

const (
	VerdictReady      ReadinessVerdict = "ready"
	VerdictBorderline ReadinessVerdict = "borderline"
	VerdictNeedsWork  ReadinessVerdict = "needs_work"
	VerdictNotStarted ReadinessVerdict = "not_started"
)

// Label returns a short display label for the readiness verdict.
func (v ReadinessVerdict) Label() string {
	switch v {
	case VerdictReady:
		return "READY"
	case VerdictBorderline:
		return "BORDERLINE"
	case VerdictNeedsWork:
		return "NEEDS WORK"
	case VerdictNotStarted:
		return "NOT STARTED"
	default:
		return string(v)
	}
}

// VerdictForScore returns the readiness verdict for a scaled score against passingScore.
func VerdictForScore(scaledScore, passingScore int) ReadinessVerdict {
	if passingScore <= 0 {
		passingScore = 700
	}
	switch {
	case scaledScore >= passingScore:
		return VerdictReady
	case scaledScore >= passingScore-80:
		return VerdictBorderline
	default:
		return VerdictNeedsWork
	}
}

// DomainStatus classifies domain accuracy into actionable bands.
type DomainStatus string

const (
	DomainStrong     DomainStatus = "strong"
	DomainBorderline DomainStatus = "borderline"
	DomainWeak       DomainStatus = "weak"
	DomainUntested   DomainStatus = "untested"
)

// StatusForAccuracy classifies a percentage accuracy (0..100).
func StatusForAccuracy(accuracy float64, attempts int) DomainStatus {
	if attempts <= 0 {
		return DomainUntested
	}
	switch {
	case accuracy >= 75.0:
		return DomainStrong
	case accuracy >= 60.0:
		return DomainBorderline
	default:
		return DomainWeak
	}
}

// Label returns a human-readable domain status label.
func (s DomainStatus) Label() string {
	switch s {
	case DomainStrong:
		return "Strong"
	case DomainBorderline:
		return "Borderline"
	case DomainWeak:
		return "Weak — Drill First"
	case DomainUntested:
		return "Untested"
	default:
		return string(s)
	}
}

// QuestionProgress persists SM-2 spaced repetition state and history for one question.
type QuestionProgress struct {
	QuestionID     string             `json:"question_id"`
	ExamID         string             `json:"exam_id"`
	DomainID       int                `json:"domain_id"`
	EaseFactor     float64            `json:"ease_factor"`
	IntervalDays   int                `json:"interval_days"`
	Repetitions    int                `json:"repetitions"`
	NextReview     time.Time          `json:"next_review"`
	LastSeen       time.Time          `json:"last_seen"`
	TimesSeen      int                `json:"times_seen"`
	TimesCorrect   int                `json:"times_correct"`
	LastCorrect    bool               `json:"last_correct"`
	LastOutcome    CalibrationOutcome `json:"last_outcome"`
	LastConfidence Confidence         `json:"last_confidence"`
	Flagged        bool               `json:"flagged"`
}

// IsDue reports whether the question is currently due for SM-2 review.
func (qp QuestionProgress) IsDue(now time.Time) bool {
	if qp.TimesSeen == 0 {
		return false
	}
	if qp.NextReview.IsZero() {
		return true
	}
	return !qp.NextReview.After(now)
}

// NeedsReinforcement reports whether this item was missed, guessed, or is a misconception.
func (qp QuestionProgress) NeedsReinforcement() bool {
	if qp.TimesSeen == 0 {
		return false
	}
	return !qp.LastCorrect ||
		qp.LastOutcome == OutcomeDangerousMisconception ||
		qp.LastOutcome == OutcomeLuckyGuess ||
		qp.LastOutcome == OutcomeKnowledgeGap
}

// SessionRecord stores compact historical summary data for a finished session.
type SessionRecord struct {
	ID             string            `json:"id"`
	ExamID         string            `json:"exam_id"`
	Mode           Mode              `json:"mode"`
	DomainFilter   int               `json:"domain_filter,omitempty"`
	StartedAt      time.Time         `json:"started_at"`
	CompletedAt    time.Time         `json:"completed_at"`
	TotalQuestions int               `json:"total_questions"`
	CorrectCount   int               `json:"correct_count"`
	RawAccuracy    float64           `json:"raw_accuracy"`
	ScaledScore    int               `json:"scaled_score"`
	PassingScore   int               `json:"passing_score"`
	Passed         bool              `json:"passed"`
	Verdict        ReadinessVerdict  `json:"verdict"`
	AvgTimeSeconds float64           `json:"avg_time_seconds"`
	CATFinalTheta  float64           `json:"cat_final_theta,omitempty"`
	CATFinalSE     float64           `json:"cat_final_se,omitempty"`
	CATStopReason  string            `json:"cat_stop_reason,omitempty"`
	Calibration    CalibrationMatrix `json:"calibration"`
}

// ProgressData is the on-disk schema for ~/.local/share/isc2/progress.json.
type ProgressData struct {
	Version   int                          `json:"version"`
	UpdatedAt time.Time                    `json:"updated_at"`
	Questions map[string]*QuestionProgress `json:"questions"`
	Sessions  []SessionRecord              `json:"sessions"`
}

// AnswerRecord represents the learner's interaction with one question in a session.
type AnswerRecord struct {
	Question   Question           `json:"question"`
	Selected   int                `json:"selected"` // -1 if unanswered
	Correct    bool               `json:"correct"`
	Confidence Confidence         `json:"confidence"`
	Outcome    CalibrationOutcome `json:"outcome"`
	TimeSpent  time.Duration      `json:"time_spent"`
	Eliminated [4]bool            `json:"eliminated"`
	Flagged    bool               `json:"flagged"`
	HintUsed   bool               `json:"hint_used"`
	ThetaAfter float64            `json:"theta_after,omitempty"`
	SEAfter    float64            `json:"se_after,omitempty"`
	Answered   bool               `json:"answered"`
}

// DomainScore summarizes performance within a single domain for a completed session.
type DomainScore struct {
	DomainID          int          `json:"domain_id"`
	DomainCode        string       `json:"domain_code"`
	DomainName        string       `json:"domain_name"`
	WeightPercent     int          `json:"weight_percent"`
	Correct           int          `json:"correct"`
	Total             int          `json:"total"`
	Accuracy          float64      `json:"accuracy"`
	WeightedPoints    float64      `json:"weighted_points"`
	MaxWeightedPoints float64      `json:"max_weighted_points"`
	PointImpact       float64      `json:"point_impact"`
	Status            DomainStatus `json:"status"`
}

// SessionReport is the full diagnostic debrief produced at the end of a session.
type SessionReport struct {
	ExamID          string            `json:"exam_id"`
	ExamName        string            `json:"exam_name"`
	Mode            Mode              `json:"mode"`
	DomainFilter    int               `json:"domain_filter,omitempty"`
	StartedAt       time.Time         `json:"started_at"`
	CompletedAt     time.Time         `json:"completed_at"`
	Duration        time.Duration     `json:"duration"`
	TotalQuestions  int               `json:"total_questions"`
	AnsweredCount   int               `json:"answered_count"`
	CorrectCount    int               `json:"correct_count"`
	RawAccuracy     float64           `json:"raw_accuracy"`
	ScaledScore     int               `json:"scaled_score"`
	PassingScore    int               `json:"passing_score"`
	MaxScore        int               `json:"max_score"`
	Passed          bool              `json:"passed"`
	Verdict         ReadinessVerdict  `json:"verdict"`
	AvgTimeSeconds  float64           `json:"avg_time_seconds"`
	IsCAT           bool              `json:"is_cat"`
	CATFinalTheta   float64           `json:"cat_final_theta,omitempty"`
	CATFinalSE      float64           `json:"cat_final_se,omitempty"`
	CATStopReason   string            `json:"cat_stop_reason,omitempty"`
	Calibration     CalibrationMatrix `json:"calibration"`
	Domains         []DomainScore     `json:"domains"`
	Answers         []AnswerRecord    `json:"answers"`
	WeakQuestionIDs []string          `json:"weak_question_ids"`
	RecommendedNext string            `json:"recommended_next"`
}

// DomainMastery summarizes cumulative historical progress for one domain.
type DomainMastery struct {
	DomainID        int          `json:"domain_id"`
	DomainCode      string       `json:"domain_code"`
	DomainName      string       `json:"domain_name"`
	WeightPercent   int          `json:"weight_percent"`
	TotalInBank     int          `json:"total_in_bank"`
	Seen            int          `json:"seen"`
	Mastered        int          `json:"mastered"`
	CorrectAttempts int          `json:"correct_attempts"`
	TotalAttempts   int          `json:"total_attempts"`
	Accuracy        float64      `json:"accuracy"`
	DueCount        int          `json:"due_count"`
	Status          DomainStatus `json:"status"`
}

// ExamSummary aggregates cumulative readiness and progress metrics for an exam.
type ExamSummary struct {
	ExamID               string            `json:"exam_id"`
	ExamName             string            `json:"exam_name"`
	FullName             string            `json:"full_name"`
	Format               string            `json:"format"`
	TotalBankQuestions   int               `json:"total_bank_questions"`
	DomainCount          int               `json:"domain_count"`
	SeenQuestions        int               `json:"seen_questions"`
	MasteredQuestions    int               `json:"mastered_questions"`
	CoveragePercent      float64           `json:"coverage_percent"`
	MasteryPercent       float64           `json:"mastery_percent"`
	EstimatedScaledScore int               `json:"estimated_scaled_score"`
	PassingScore         int               `json:"passing_score"`
	Verdict              ReadinessVerdict  `json:"verdict"`
	DueForReview         int               `json:"due_for_review"`
	FlaggedCount         int               `json:"flagged_count"`
	MissedCount          int               `json:"missed_count"`
	ShakyCount           int               `json:"shaky_count"`
	SessionsCompleted    int               `json:"sessions_completed"`
	LastSessionAt        *time.Time        `json:"last_session_at,omitempty"`
	Calibration          CalibrationMatrix `json:"calibration"`
	DomainMastery        []DomainMastery   `json:"domain_mastery"`
	WeakestDomainID      int               `json:"weakest_domain_id,omitempty"`
}

// OptionLetter returns 'A'..'D' for indices 0..3.
func OptionLetter(idx int) string {
	if idx < 0 || idx > 25 {
		return "?"
	}
	return string(rune('A' + idx))
}
