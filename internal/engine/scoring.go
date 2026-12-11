package engine

import (
	"fmt"
	"math"
	"sort"
	"time"

	"isc2prep/internal/model"
)

// BuildSessionReport computes full ISC2 scaled scoring, domain breakdown, confidence calibration,
// and prioritized follow-up recommendations for a completed (or partially completed) session.
func BuildSessionReport(
	exam *model.Exam,
	mode model.Mode,
	domainFilter int,
	startedAt, completedAt time.Time,
	records []model.AnswerRecord,
	cat *CATState,
) model.SessionReport {
	passing := exam.PassingThreshold()
	maxScore := exam.MaxScaledScore()

	var (
		answeredCount int
		correctCount  int
		totalTime     time.Duration
		cal           model.CalibrationMatrix
		weakIDs       []string
	)
	weakSet := make(map[string]struct{})

	type domAgg struct {
		correct int
		total   int
	}
	domStats := make(map[int]*domAgg)

	for _, rec := range records {
		if !rec.Answered {
			if rec.Flagged {
				if _, seen := weakSet[rec.Question.ID]; !seen {
					weakSet[rec.Question.ID] = struct{}{}
					weakIDs = append(weakIDs, rec.Question.ID)
				}
			}
			continue
		}
		answeredCount++
		totalTime += rec.TimeSpent
		cal.Add(rec.Outcome)

		agg, ok := domStats[rec.Question.DomainID]
		if !ok {
			agg = &domAgg{}
			domStats[rec.Question.DomainID] = agg
		}
		agg.total++
		if rec.Correct {
			correctCount++
			agg.correct++
		}

		if !rec.Correct || rec.Outcome == model.OutcomeLuckyGuess || rec.Outcome == model.OutcomeDangerousMisconception || rec.Flagged {
			if _, seen := weakSet[rec.Question.ID]; !seen {
				weakSet[rec.Question.ID] = struct{}{}
				weakIDs = append(weakIDs, rec.Question.ID)
			}
		}
	}

	rawAcc := 0.0
	avgSec := 0.0
	if answeredCount > 0 {
		rawAcc = (float64(correctCount) / float64(answeredCount)) * 100.0
		avgSec = totalTime.Seconds() / float64(answeredCount)
	}

	// Build domain breakdown in official domain order and calculate weight-adjusted scaled score.
	var domains []model.DomainScore
	testedWeightSum := 0.0
	for _, d := range exam.Domains {
		if agg, ok := domStats[d.ID]; ok && agg.total > 0 {
			testedWeightSum += float64(d.WeightPercent)
		}
	}

	weightedRatio := 0.0
	for _, d := range exam.Domains {
		agg, ok := domStats[d.ID]
		if !ok || agg.total == 0 {
			continue
		}
		accFrac := float64(agg.correct) / float64(agg.total)
		normWeight := float64(d.WeightPercent) / testedWeightSum
		maxPts := normWeight * float64(maxScore)
		earnedPts := accFrac * maxPts
		impact := maxPts - earnedPts

		weightedRatio += accFrac * normWeight

		domains = append(domains, model.DomainScore{
			DomainID:          d.ID,
			DomainCode:        d.Code,
			DomainName:        d.Name,
			WeightPercent:     d.WeightPercent,
			Correct:           agg.correct,
			Total:             agg.total,
			Accuracy:          math.Round(accFrac*1000) / 10,
			WeightedPoints:    math.Round(earnedPts*10) / 10,
			MaxWeightedPoints: math.Round(maxPts*10) / 10,
			PointImpact:       math.Round(impact*10) / 10,
			Status:            model.StatusForAccuracy(accFrac*100, agg.total),
		})
	}

	scaledScore := 0
	isCAT := mode == model.ModeCAT && cat != nil
	if answeredCount > 0 {
		if isCAT {
			scaledScore = ScoreFromTheta(cat.Theta, passing)
		} else {
			scaledScore = int(math.Round(weightedRatio * float64(maxScore)))
			if scaledScore < 0 {
				scaledScore = 0
			}
			if scaledScore > maxScore {
				scaledScore = maxScore
			}
		}
	}

	verdict := model.VerdictNotStarted
	passed := false
	if answeredCount > 0 {
		verdict = model.VerdictForScore(scaledScore, passing)
		passed = scaledScore >= passing
	}

	dur := completedAt.Sub(startedAt)
	if dur < 0 {
		dur = 0
	}

	answersCopy := make([]model.AnswerRecord, len(records))
	copy(answersCopy, records)

	report := model.SessionReport{
		ExamID:          exam.ID,
		ExamName:        exam.Name,
		Mode:            mode,
		DomainFilter:    domainFilter,
		StartedAt:       startedAt,
		CompletedAt:     completedAt,
		Duration:        dur,
		TotalQuestions:  len(records),
		AnsweredCount:   answeredCount,
		CorrectCount:    correctCount,
		RawAccuracy:     math.Round(rawAcc*10) / 10,
		ScaledScore:     scaledScore,
		PassingScore:    passing,
		MaxScore:        maxScore,
		Passed:          passed,
		Verdict:         verdict,
		AvgTimeSeconds:  math.Round(avgSec*10) / 10,
		IsCAT:           isCAT,
		Calibration:     cal,
		Domains:         domains,
		Answers:         answersCopy,
		WeakQuestionIDs: weakIDs,
	}

	if isCAT {
		st := cat.Status()
		report.CATFinalTheta = st.Theta
		report.CATFinalSE = st.SE
		report.CATStopReason = st.StopReason
		if report.CATStopReason == "" && answeredCount > 0 {
			report.CATStopReason = fmt.Sprintf("Session ended after %d items", answeredCount)
		}
	}

	report.RecommendedNext = recommendNextAction(report)
	return report
}

func recommendNextAction(r model.SessionReport) string {
	if r.AnsweredCount == 0 {
		return "Start a Guided Study session to establish your baseline across official ISC2 domains."
	}
	if r.Calibration.DangerousMisconceptions > 0 {
		return fmt.Sprintf("Priority 1: Review your %d Dangerous Misconception(s) — high-confidence misses cost the most on exam day.", r.Calibration.DangerousMisconceptions)
	}

	// Find domain with largest point impact.
	if len(r.Domains) > 0 {
		sorted := make([]model.DomainScore, len(r.Domains))
		copy(sorted, r.Domains)
		sort.Slice(sorted, func(i, j int) bool {
			if sorted[i].PointImpact != sorted[j].PointImpact {
				return sorted[i].PointImpact > sorted[j].PointImpact
			}
			return sorted[i].Accuracy < sorted[j].Accuracy
		})
		top := sorted[0]
		if top.Status == model.DomainWeak || top.PointImpact >= 40 {
			return fmt.Sprintf("Focus next on %s (%s, %d%% exam weight) — strongest scaled-score gain opportunity (+%.0f pts).", top.DomainCode, top.DomainName, top.WeightPercent, top.PointImpact)
		}
	}

	if r.Calibration.LuckyGuesses > 0 {
		return fmt.Sprintf("Reinforce your %d Lucky Guess(es) with a Weakness & SR Drill so you lock in the ISC2 mindset.", r.Calibration.LuckyGuesses)
	}
	if r.Passed {
		return "Passing readiness achieved! Run a timed Adaptive CAT Sim to stress-test pacing and tough managerial stems."
	}
	return "Run a Weakness & SR Drill to close borderline gaps and push above the 700 scaled threshold."
}
