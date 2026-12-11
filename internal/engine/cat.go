package engine

import (
	"fmt"
	"math"
	"math/rand"

	"isc2prep/internal/model"
)

const (
	// PassingTheta is the IRT 1PL/Rasch ability threshold corresponding to 700/1000.
	PassingTheta = 0.50

	// catPriorSigma is the standard deviation of the N(0, sigma^2) prior used in MAP estimation.
	catPriorSigma = 1.50

	// catConfidenceZ is the 95% two-sided normal quantile used for pass/fail stopping confidence.
	catConfidenceZ = 1.96

	// catScoreSlope maps theta units to log-odds around the 700/1000 passing bar.
	catScoreSlope = 0.85
)

// CATResponse captures one scored item response for IRT estimation.
type CATResponse struct {
	Difficulty int
	Beta       float64
	Correct    bool
}

// CATStatus summarizes the current adaptive test state for HUD and diagnostics.
type CATStatus struct {
	Theta          float64 `json:"theta"`
	SE             float64 `json:"se"`
	PassingTheta   float64 `json:"passing_theta"`
	EstimatedScore int     `json:"estimated_score"`
	ItemsAnswered  int     `json:"items_answered"`
	MinItems       int     `json:"min_items"`
	MaxItems       int     `json:"max_items"`
	ShouldStop     bool    `json:"should_stop"`
	StopReason     string  `json:"stop_reason,omitempty"`
}

// CATState tracks an active IRT 1PL/Rasch Computerized Adaptive Testing session.
type CATState struct {
	Theta        float64
	SE           float64
	MinItems     int
	MaxItems     int
	Responses    []CATResponse
	ShouldStop   bool
	StopReason   string
	PassingScore int
}

// NewCATState creates a fresh CAT estimator starting at neutral ability (theta = 0).
func NewCATState(minItems, maxItems, passingScore int) *CATState {
	if maxItems < 1 {
		maxItems = 1
	}
	if minItems < 1 {
		minItems = 1
	}
	if minItems > maxItems {
		minItems = maxItems
	}
	if passingScore <= 0 {
		passingScore = 700
	}
	return &CATState{
		Theta:        0.0,
		SE:           catPriorSigma,
		MinItems:     minItems,
		MaxItems:     maxItems,
		PassingScore: passingScore,
	}
}

// DifficultyToBeta maps discrete 1..5 item difficulty levels to Rasch logit difficulty parameters.
func DifficultyToBeta(difficulty int) float64 {
	switch {
	case difficulty <= 1:
		return -1.8
	case difficulty == 2:
		return -0.9
	case difficulty == 3:
		return 0.0
	case difficulty == 4:
		return 0.9
	default:
		return 1.8
	}
}

// RaschProb computes P(correct = 1 | theta, beta) under the 1PL/Rasch IRT model.
func RaschProb(theta, beta float64) float64 {
	z := theta - beta
	if z > 35 {
		return 1.0 - 1e-15
	}
	if z < -35 {
		return 1e-15
	}
	return 1.0 / (1.0 + math.Exp(-z))
}

// FisherInformation returns the 1PL Fisher item information I(theta, beta) = P*(1-P).
func FisherInformation(theta, beta float64) float64 {
	p := RaschProb(theta, beta)
	return p * (1.0 - p)
}

// ScoreFromTheta converts an IRT ability estimate theta into an ISC2 0..1000 scaled score
// calibrated so theta == PassingTheta maps cleanly to passingScore (700).
func ScoreFromTheta(theta float64, passingScore int) int {
	if passingScore <= 0 || passingScore >= 1000 {
		passingScore = 700
	}
	passRatio := float64(passingScore) / 1000.0
	passLogit := math.Log(passRatio / (1.0 - passRatio))
	z := (theta-PassingTheta)*catScoreSlope + passLogit
	p := 1.0 / (1.0 + math.Exp(-z))
	scaled := int(math.Round(p * 1000.0))
	if scaled < 0 {
		return 0
	}
	if scaled > 1000 {
		return 1000
	}
	return scaled
}

// RecordResponse appends a scored item, re-estimates MAP theta and posterior SE via Newton-Raphson,
// and updates CAT stopping criteria.
func (c *CATState) RecordResponse(difficulty int, correct bool) {
	c.Responses = append(c.Responses, CATResponse{
		Difficulty: difficulty,
		Beta:       DifficultyToBeta(difficulty),
		Correct:    correct,
	})
	c.reestimate()
	c.evaluateStopping()
}

func (c *CATState) reestimate() {
	priorPrec := 1.0 / (catPriorSigma * catPriorSigma)
	theta := c.Theta

	// Newton-Raphson on the strictly concave MAP log-posterior.
	for iter := 0; iter < 25; iter++ {
		grad := -theta * priorPrec
		info := priorPrec
		for _, r := range c.Responses {
			p := RaschProb(theta, r.Beta)
			y := 0.0
			if r.Correct {
				y = 1.0
			}
			grad += y - p
			info += p * (1.0 - p)
		}
		if info <= 1e-12 {
			break
		}
		step := grad / info
		theta += step
		if theta > 4.0 {
			theta = 4.0
		} else if theta < -4.0 {
			theta = -4.0
		}
		if math.Abs(step) < 1e-6 {
			break
		}
	}

	// Compute posterior standard error at the MAP estimate.
	totalInfo := priorPrec
	for _, r := range c.Responses {
		totalInfo += FisherInformation(theta, r.Beta)
	}
	c.Theta = math.Round(theta*1000) / 1000
	c.SE = math.Round((1.0/math.Sqrt(totalInfo))*1000) / 1000
}

func (c *CATState) evaluateStopping() {
	n := len(c.Responses)
	c.ShouldStop = false
	c.StopReason = ""

	if n >= c.MaxItems {
		c.ShouldStop = true
		c.StopReason = fmt.Sprintf("Maximum session length reached (%d items)", c.MaxItems)
		return
	}

	if n >= c.MinItems {
		lower95 := c.Theta - catConfidenceZ*c.SE
		upper95 := c.Theta + catConfidenceZ*c.SE
		if lower95 >= PassingTheta {
			c.ShouldStop = true
			c.StopReason = fmt.Sprintf("95%% confidence above passing standard after %d items (PASS)", n)
			return
		}
		if upper95 < PassingTheta {
			c.ShouldStop = true
			c.StopReason = fmt.Sprintf("95%% confidence below passing standard after %d items (BELOW BAR)", n)
			return
		}
	}
}

// Status returns a read-only snapshot of the CAT estimator state.
func (c *CATState) Status() CATStatus {
	if c == nil {
		return CATStatus{}
	}
	est := 0
	if len(c.Responses) > 0 {
		est = ScoreFromTheta(c.Theta, c.PassingScore)
	}
	return CATStatus{
		Theta:          c.Theta,
		SE:             c.SE,
		PassingTheta:   PassingTheta,
		EstimatedScore: est,
		ItemsAnswered:  len(c.Responses),
		MinItems:       c.MinItems,
		MaxItems:       c.MaxItems,
		ShouldStop:     c.ShouldStop,
		StopReason:     c.StopReason,
	}
}

// SelectNextCATItem picks the unanswered question maximizing Fisher information at current theta
// while enforcing content balancing toward official ISC2 domain weights.
func SelectNextCATItem(
	exam *model.Exam,
	candidates []model.Question,
	askedPerDomain map[int]int,
	totalAsked int,
	theta float64,
	rng *rand.Rand,
) (model.Question, bool) {
	if len(candidates) == 0 {
		return model.Question{}, false
	}

	// Build normalized target weights over domains actually present in the candidate pool.
	domainWeights := make(map[int]float64, len(exam.Domains))
	presentDomains := make(map[int]bool)
	for _, q := range candidates {
		presentDomains[q.DomainID] = true
	}
	weightTotal := 0.0
	for _, d := range exam.Domains {
		if presentDomains[d.ID] {
			w := float64(d.WeightPercent)
			if w <= 0 {
				w = 1
			}
			domainWeights[d.ID] = w
			weightTotal += w
		}
	}
	if weightTotal <= 0 {
		weightTotal = float64(len(presentDomains))
	}

	bestIdx := 0
	bestScore := -1e9
	denom := float64(totalAsked + 1)

	for i, q := range candidates {
		info := FisherInformation(theta, DifficultyToBeta(q.Difficulty)) // 0..0.25

		// Content-balancing factor: prioritize domains underrepresented relative to official weights.
		targetShare := domainWeights[q.DomainID] / weightTotal
		currentShare := float64(askedPerDomain[q.DomainID]) / denom
		deficit := targetShare - currentShare

		balanceBoost := 1.0 + deficit*2.5
		if askedPerDomain[q.DomainID] == 0 && len(presentDomains) > 1 {
			// Encourage broad domain coverage early in the adaptive test.
			balanceBoost += 0.35
		}
		if balanceBoost < 0.25 {
			balanceBoost = 0.25
		}

		// Slight jitter breaks ties among identically informative items cleanly.
		jitter := 0.0
		if rng != nil {
			jitter = rng.Float64() * 0.015
		}

		score := info*balanceBoost + jitter
		if score > bestScore {
			bestScore = score
			bestIdx = i
		}
	}

	return candidates[bestIdx], true
}
