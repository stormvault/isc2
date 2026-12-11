package engine

import (
	"math"
	"time"

	"isc2prep/internal/model"
)

const (
	defaultEaseFactor = 2.5
	minEaseFactor     = 1.3
)

// QualityFromAnswer maps correctness and self-reported confidence to an SM-2 quality grade (0..5).
//   - Correct + High             -> 5 (Mastered)
//   - Correct + Medium           -> 4 (Mastered)
//   - Correct + Low              -> 3 (Lucky Guess — reinforced quickly)
//   - Wrong   + Low              -> 2 (Knowledge Gap)
//   - Wrong   + Medium           -> 1 (Knowledge Gap)
//   - Wrong   + High             -> 0 (Dangerous Misconception — top priority)
func QualityFromAnswer(correct bool, conf model.Confidence) int {
	if conf == "" {
		conf = model.ConfidenceMedium
	}
	if correct {
		switch conf {
		case model.ConfidenceHigh:
			return 5
		case model.ConfidenceLow:
			return 3
		default:
			return 4
		}
	}
	switch conf {
	case model.ConfidenceHigh:
		return 0
	case model.ConfidenceLow:
		return 2
	default:
		return 1
	}
}

// UpdateSM2 applies an SM-2 spaced repetition update to qp and returns the updated state.
func UpdateSM2(qp model.QuestionProgress, correct bool, conf model.Confidence, now time.Time) model.QuestionProgress {
	if conf == "" {
		conf = model.ConfidenceMedium
	}
	if qp.EaseFactor < minEaseFactor {
		qp.EaseFactor = defaultEaseFactor
	}

	outcome := model.ClassifyOutcome(correct, conf)
	q := QualityFromAnswer(correct, conf)

	// Classic SM-2 ease factor update.
	qf := float64(q)
	ef := qp.EaseFactor + (0.1 - (5.0-qf)*(0.08+(5.0-qf)*0.02))
	if outcome == model.OutcomeLuckyGuess {
		// Gently keep ease lower for lucky guesses so they resurface faster.
		ef -= 0.05
	}
	if ef < minEaseFactor {
		ef = minEaseFactor
	}
	qp.EaseFactor = math.Round(ef*1000) / 1000

	qp.TimesSeen++
	if correct {
		qp.TimesCorrect++
	}
	qp.LastSeen = now
	qp.LastCorrect = correct
	qp.LastConfidence = conf
	qp.LastOutcome = outcome

	if q < 3 {
		// Incorrect answer: reset repetition streak and mark immediately due for drill.
		qp.Repetitions = 0
		qp.IntervalDays = 1
		qp.NextReview = now
	} else {
		switch qp.Repetitions {
		case 0:
			qp.IntervalDays = 1
		case 1:
			qp.IntervalDays = 6
		default:
			next := int(math.Round(float64(qp.IntervalDays) * qp.EaseFactor))
			if next < 1 {
				next = 1
			}
			qp.IntervalDays = next
		}
		qp.Repetitions++

		if outcome == model.OutcomeLuckyGuess {
			// Cap lucky guesses at a 1-day interval so the learner proves genuine mastery.
			qp.IntervalDays = 1
		}
		qp.NextReview = now.Add(time.Duration(qp.IntervalDays) * 24 * time.Hour)
	}

	return qp
}
