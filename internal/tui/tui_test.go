package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"isc2prep/internal/data"
	"isc2prep/internal/engine"
	"isc2prep/internal/model"
)

func fixtureExam(id, name, fullName, format string) *model.Exam {
	return &model.Exam{
		ID:               id,
		Name:             name,
		FullName:         fullName,
		Tagline:          "Official ISC2 blueprint practice bank",
		OutlineEffective: "April 15, 2024",
		OfficialSources:  []string{"ISC2 Exam Outline", "NIST SP 800-53 Rev. 5"},
		ExamInfo: model.ExamInfo{
			Format:                format,
			MinQuestions:          100,
			MaxQuestions:          150,
			PretestItems:          25,
			DurationMinutes:       180,
			PassingScore:          700,
			MaxScore:              1000,
			ExperienceRequirement: "5 years cumulative paid work experience in two or more domains.",
		},
		CodeOfEthics: []string{
			"Protect society, the common good, necessary public trust and confidence, and the infrastructure.",
			"Act honorably, honestly, justly, responsibly, and legally.",
			"Provide diligent and competent service to principals.",
			"Advance and protect the profession.",
		},
		ExamMindset: []string{
			"Think like a risk advisor and senior manager, not a hands-on technician.",
			"Human safety and life always override asset protection and business continuity.",
			"Prioritize governance, policy, and risk assessment before point-tool fixes.",
		},
		Domains: []model.Domain{
			{
				ID:            1,
				Code:          "D1",
				Name:          "Security and Risk Management",
				WeightPercent: 60,
				Gist:          "Align security governance, ethics, compliance, and risk management with enterprise business objectives.",
				KeyConcepts: []model.KeyConcept{
					{
						Term:        "ALE = SLE × ARO",
						Gist:        "Annualized Loss Expectancy quantifies expected yearly financial loss from a threat scenario.",
						ExamTip:     "Compare ALE before and after a safeguard against the safeguard's annual cost to justify controls.",
						OfficialRef: "ISC2 Outline 1.5",
					},
					{
						Term:        "ISC2 Code of Ethics Priority",
						Gist:        "The 4 canons are strictly ordered; protecting society overrides employer loyalty.",
						ExamTip:     "When employer demands conflict with public safety, Canon 1 always wins.",
						OfficialRef: "ISC2 Ethics",
					},
				},
				OfficialObjectives: []string{
					"1.1 Understand, adhere to, and promote professional ethics",
					"1.5 Understand and apply risk management concepts",
				},
				Pitfalls: []string{
					"Choosing a technical patch before completing a risk assessment or consulting policy.",
					"Forgetting that risk owner accountability cannot be outsourced to a vendor.",
				},
			},
			{
				ID:            2,
				Code:          "D2",
				Name:          "Security Architecture and Engineering",
				WeightPercent: 40,
				Gist:          "Engineer resilient systems using defense-in-depth, formal security models, and sound cryptography.",
				KeyConcepts: []model.KeyConcept{
					{
						Term:        "Bell-LaPadula Model",
						Gist:        "Confidentiality model enforcing Simple Security (no read up) and Star Property (no write down).",
						ExamTip:     "Remember 'no read up, no write down' for confidentiality; Biba reverses it for integrity.",
						OfficialRef: "ISC2 Outline 3.2",
					},
				},
				OfficialObjectives: []string{
					"3.2 Understand the fundamental concepts of security models",
				},
				Pitfalls: []string{
					"Confusing Bell-LaPadula (confidentiality) with Biba (integrity).",
				},
			},
		},
		Questions: []model.Question{
			{
				ID:           id + "-d1-001",
				DomainID:     1,
				ObjectiveRef: "1.1",
				Difficulty:   3,
				ScenarioType: "ethics",
				Stem:         "A senior engineer discovers a critical vulnerability in an organization's public healthcare portal that exposes patient safety workflows. Management instructs the engineer to stay silent until after next quarter's product launch. Under the ISC2 Code of Ethics, what should the engineer prioritize FIRST?",
				Options: []string{
					"Follow management's directive to maintain diligent service to the employer",
					"Protect society, public safety, and the common good above commercial timelines",
					"Post the full exploit code publicly on social media to force immediate remediation",
					"Resign quietly without documenting or escalating the safety risk",
				},
				Correct:     1,
				Hint:        "Recall the strict canonical priority order of the four ISC2 Code of Ethics canons.",
				Gist:        "Canon 1 (Protect society, the common good, public trust, and infrastructure) takes absolute precedence over Canon 3 (service to principals).",
				Mindset:     "ISC2 always ranks public safety and societal welfare above organizational convenience or commercial pressure.",
				Explanation: "The ISC2 Code of Ethics canons are ordered by priority. Protecting society and public safety (Canon 1) always overrides employer directives (Canon 3), while disclosure must remain responsible and legal (Canon 2).",
				OptionRationales: []string{
					"Wrong: Canon 3 (diligent service to principals) is subordinate to Canon 1 when public safety is at stake.",
					"Correct: Canon 1 explicitly requires protecting society, the common good, public trust, and critical infrastructure first.",
					"Wrong: Dumping exploit code publicly endangers society and violates both Canon 1 and Canon 2 (responsible conduct).",
					"Wrong: Staying silent leaves society exposed to a known safety hazard, violating Canon 1.",
				},
				SourceRef: "ISC2 Code of Ethics; Exam Outline 1.1",
				Tags:      []string{"ethics", "governance", "safety"},
			},
			{
				ID:           id + "-d1-002",
				DomainID:     1,
				ObjectiveRef: "1.5",
				Difficulty:   2,
				ScenarioType: "calculation",
				Stem:         "An enterprise asset is valued at $200,000. A specific ransomware scenario carries an Exposure Factor of 50% and an Annualized Rate of Occurrence of 0.4. What is the Annualized Loss Expectancy (ALE)?",
				Options: []string{
					"$40,000",
					"$80,000",
					"$100,000",
					"$200,000",
				},
				Correct:     0,
				Hint:        "Calculate Single Loss Expectancy (SLE = AV × EF) first, then multiply by ARO.",
				Gist:        "SLE = Asset Value × Exposure Factor; ALE = SLE × ARO.",
				Mindset:     "Quantitative risk analysis translates technical threats into financial terms executives use for budget decisions.",
				Explanation: "SLE = $200,000 × 0.50 = $100,000. Multiplying SLE by ARO (0.4) yields ALE = $40,000 per year.",
				OptionRationales: []string{
					"Correct: SLE ($100,000) × ARO (0.4) = $40,000 ALE.",
					"Wrong: $80,000 omits the 50% exposure factor ($200,000 × 0.4).",
					"Wrong: $100,000 is the Single Loss Expectancy (SLE), not the annualized expectancy.",
					"Wrong: $200,000 is the full Asset Value before applying EF or ARO.",
				},
				SourceRef: "ISC2 Exam Outline 1.5; NIST SP 800-30",
				Tags:      []string{"risk", "quantitative", "ale"},
			},
			{
				ID:           id + "-d2-001",
				DomainID:     2,
				ObjectiveRef: "3.2",
				Difficulty:   4,
				ScenarioType: "concept",
				Stem:         "A defense agency requires a lattice-based mandatory access control model whose primary objective is preventing unauthorized disclosure of classified data to lower clearance levels. Which model and property enforce 'no write down'?",
				Options: []string{
					"Biba model — Simple Integrity Property",
					"Clark-Wilson model — Well-Formed Transactions",
					"Bell-LaPadula model — Star (*) Property",
					"Brewer-Nash model — Conflict of Interest Classes",
				},
				Correct:     2,
				Hint:        "Match 'confidentiality' and 'no write down' to the classic military lattice security model.",
				Gist:        "Bell-LaPadula enforces confidentiality via Simple Security (no read up) and the Star (*) Property (no write down).",
				Mindset:     "Distinguish security models by their primary security goal: confidentiality (Bell-LaPadula) vs integrity (Biba, Clark-Wilson).",
				Explanation: "Bell-LaPadula protects confidentiality in multilevel security environments. Its Star (*) Property prohibits subjects at higher sensitivity levels from writing to lower levels ('no write down'), preventing leakage.",
				OptionRationales: []string{
					"Wrong: Biba focuses on integrity (no read down, no write up), not confidentiality.",
					"Wrong: Clark-Wilson enforces commercial integrity via separation of duties and well-formed transactions.",
					"Correct: Bell-LaPadula's Star (*) Property enforces 'no write down' to preserve confidentiality.",
					"Wrong: Brewer-Nash (Chinese Wall) prevents conflicts of interest across competing datasets.",
				},
				SourceRef: "ISC2 Exam Outline 3.2; ISC2 CBK",
				Tags:      []string{"architecture", "models", "bell-lapadula"},
			},
			{
				ID:           id + "-d2-002",
				DomainID:     2,
				ObjectiveRef: "3.3",
				Difficulty:   5,
				ScenarioType: "decision",
				Stem:         "An architect is reviewing a zero-trust segmentation proposal for a legacy industrial control environment with strict real-time latency constraints. What is the BEST next step before deploying inline inspection appliances?",
				Options: []string{
					"Deploy active inline IPS appliances in blocking mode across all PLC links immediately",
					"Perform a business impact and safety risk assessment with passive monitoring first",
					"Replace all legacy PLCs with cloud-managed IoT controllers over the weekend",
					"Disable network logging on SCADA subnets to minimize CPU overhead",
				},
				Correct:     1,
				Hint:        "In OT/ICS environments, safety and availability come first; never disrupt real-time control loops blindly.",
				Gist:        "In ICS/OT networks, prioritize human safety and operational availability using risk assessment and passive discovery before inline blocking.",
				Mindset:     "Never deploy disruptive inline controls in OT/ICS before assessing safety impact and baseline latency.",
				Explanation: "Active blocking or unvetted hardware swaps in OT/ICS risk physical safety hazards and catastrophic downtime. Conducting a safety/risk assessment paired with passive monitoring establishes visibility safely.",
				OptionRationales: []string{
					"Wrong: Immediate inline blocking on latency-sensitive PLC links can cause physical safety hazards or outages.",
					"Correct: Assessing safety/business impact and starting with passive monitoring aligns with NIST SP 800-82 and ISC2 risk-first mindset.",
					"Wrong: Rip-and-replace over a weekend without engineering validation introduces unacceptable safety and operational risk.",
					"Wrong: Disabling logging removes visibility and weakens incident detection.",
				},
				SourceRef: "ISC2 Exam Outline 3.3; NIST SP 800-82",
				Tags:      []string{"ics", "ot", "zero-trust"},
			},
		},
	}
}

func fixtureExams() []*model.Exam {
	return []*model.Exam{
		fixtureExam("cissp", "CISSP", "Certified Information Systems Security Professional", "CAT"),
		fixtureExam("ccsp", "CCSP", "Certified Cloud Security Professional", "CAT"),
		fixtureExam("csslp", "CSSLP", "Certified Secure Software Lifecycle Professional", "Linear"),
		fixtureExam("sscp", "SSCP", "Systems Security Certified Practitioner", "CAT"),
	}
}

func sendKey(m Model, k string) Model {
	var msg tea.KeyMsg
	switch k {
	case "enter":
		msg = tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		msg = tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		msg = tea.KeyMsg{Type: tea.KeyTab}
	case "shift+tab":
		msg = tea.KeyMsg{Type: tea.KeyShiftTab}
	case "backspace":
		msg = tea.KeyMsg{Type: tea.KeyBackspace}
	case "ctrl+h":
		msg = tea.KeyMsg{Type: tea.KeyCtrlH}
	case "ctrl+b":
		msg = tea.KeyMsg{Type: tea.KeyCtrlB}
	case "ctrl+f":
		msg = tea.KeyMsg{Type: tea.KeyCtrlF}
	case "home":
		msg = tea.KeyMsg{Type: tea.KeyHome}
	case "end":
		msg = tea.KeyMsg{Type: tea.KeyEnd}
	case "up":
		msg = tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		msg = tea.KeyMsg{Type: tea.KeyDown}
	case "left":
		msg = tea.KeyMsg{Type: tea.KeyLeft}
	case "right":
		msg = tea.KeyMsg{Type: tea.KeyRight}
	case " ":
		msg = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	case "pgup":
		msg = tea.KeyMsg{Type: tea.KeyPgUp}
	case "pgdown":
		msg = tea.KeyMsg{Type: tea.KeyPgDown}
	default:
		msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
	}
	next, _ := m.Update(msg)
	return next.(Model)
}

func sendSize(m Model, w, h int) Model {
	next, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return next.(Model)
}

func assertFitsTerminal(t *testing.T, label, view string, maxWidth, maxHeight int) {
	t.Helper()
	lines := strings.Split(view, "\n")
	if len(lines) > maxHeight {
		t.Errorf("%s: rendered %d lines, exceeds terminal height %d", label, len(lines), maxHeight)
	}
	for i, ln := range lines {
		w := lipgloss.Width(ln)
		if w > maxWidth {
			t.Errorf("%s: line %d width %d exceeds terminal width %d\nline=%q", label, i+1, w, maxWidth, ln)
			return
		}
	}
}

func assertNoLineOverflow(t *testing.T, label, view string, maxWidth int) {
	t.Helper()
	lines := strings.Split(view, "\n")
	for i, ln := range lines {
		w := lipgloss.Width(ln)
		if w > maxWidth {
			t.Errorf("%s: line %d width %d exceeds terminal width %d\nline=%q", label, i+1, w, maxWidth, ln)
			return
		}
	}
}

func assertNoANSI(t *testing.T, label, view string) {
	t.Helper()
	if strings.Contains(view, "\x1b[") {
		t.Errorf("%s: expected zero ANSI escape sequences in NO_COLOR mode, found escape sequence", label)
	}
}

func TestPerExamPalettes(t *testing.T) {
	cases := []struct {
		id        string
		primary   string
		secondary string
	}{
		{"cissp", "#5B8DEF", "#F2C94C"},
		{"ccsp", "#38BDF8", "#818CF8"},
		{"csslp", "#34D399", "#2DD4BF"},
		{"sscp", "#FBBF24", "#FB7185"},
	}
	for _, tc := range cases {
		p := PaletteForExam(tc.id)
		if p.PrimaryHex != tc.primary || p.SecondaryHex != tc.secondary {
			t.Errorf("palette %s = (%s, %s), want (%s, %s)", tc.id, p.PrimaryHex, p.SecondaryHex, tc.primary, tc.secondary)
		}
	}
}

func TestHomeScreenAndCSSPTypoBanner(t *testing.T) {
	store, err := engine.OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}

	m := NewModel(Config{
		Exams:          fixtureExams(),
		NoticeBanner:   "ISC2 does not offer a 'CSSP' certification — did you mean CCSP, CSSLP, or SSCP?",
		HighlightExams: []string{"ccsp", "csslp", "sscp"},
		Store:          store,
		Version:        "test",
	})

	for _, sz := range [][2]int{{120, 38}, {80, 24}} {
		m = sendSize(m, sz[0], sz[1])
		v := m.View()
		for _, want := range []string{"CISSP", "CCSP", "CSSLP", "SSCP", "NOTICE"} {
			if !strings.Contains(v, want) {
				t.Errorf("Home %dx%d missing %q", sz[0], sz[1], want)
			}
		}
		assertNoLineOverflow(t, fmt.Sprintf("Home %dx%d", sz[0], sz[1]), v, sz[0])
	}

	// CCSP should be pre-selected because it's first in HighlightExams; pressing Enter launches CCSP immediately.
	if m.home.activeExam().ID != "ccsp" {
		t.Fatalf("expected CCSP pre-selected for HighlightExams, got %s", m.home.activeExam().ID)
	}
	m = sendKey(m, "enter")
	if m.screen != screenRunner || m.runner.session.Exam().ID != "ccsp" {
		t.Fatalf("expected one-keypress Enter to launch CCSP runner, screen=%v", m.screen)
	}
}

func TestRunnerEliminationConfidenceHintAndDeepDive(t *testing.T) {
	store, err := engine.OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}

	m := NewModel(Config{
		Exams:         fixtureExams(),
		InitialExamID: "cissp",
		InitialMode:   model.ModeStudy,
		QuestionCount: 4,
		Store:         store,
	})
	m = sendSize(m, 120, 38)

	if m.screen != screenRunner {
		t.Fatalf("expected screenRunner, got %v", m.screen)
	}

	// Open mindset hint
	m = sendKey(m, "h")
	v := m.View()
	if !strings.Contains(v, "MINDSET HINT") {
		t.Errorf("expected MINDSET HINT callout after pressing 'h'")
	}

	// Cycle confidence: Medium -> High -> Low
	m = sendKey(m, "c")
	if rec, _ := m.runner.session.CurrentRecord(); rec.Confidence != model.ConfidenceHigh {
		t.Fatalf("expected High confidence after 1st 'c', got %v", rec.Confidence)
	}
	m = sendKey(m, "c")
	if rec, _ := m.runner.session.CurrentRecord(); rec.Confidence != model.ConfidenceLow {
		t.Fatalf("expected Low confidence after 2nd 'c', got %v", rec.Confidence)
	}

	// Flag question
	m = sendKey(m, "f")
	if !strings.Contains(m.View(), "FLAGGED") {
		t.Errorf("expected FLAGGED badge after pressing 'f'")
	}

	// Pearson VUE strikethrough elimination on cursor option 0
	m = sendKey(m, "x")
	if !m.runner.session.IsEliminated(0) {
		t.Fatalf("expected option 0 to be eliminated after 'x'")
	}
	if !strings.Contains(m.View(), "[STRUCK]") {
		t.Errorf("expected [STRUCK] marker on eliminated option")
	}

	// Attempting to submit struck-out option must NOT submit and must warn
	m = sendKey(m, "enter")
	if m.runner.showingFeed {
		t.Fatalf("should not submit an eliminated option")
	}
	if !strings.Contains(m.View(), "struck out") {
		t.Errorf("expected warning toast when attempting to submit eliminated option")
	}

	// Un-eliminate option 0 via Shift+A and pick the correct answer for current question
	m = sendKey(m, "A")
	if m.runner.session.IsEliminated(0) {
		t.Fatalf("expected Shift+A to restore option 0")
	}

	q, _ := m.runner.session.CurrentQuestion()
	m = sendKey(m, fmt.Sprintf("%d", q.Correct+1))
	m = sendKey(m, "enter")

	if !m.runner.showingFeed {
		t.Fatalf("expected immediate Deep-Dive feedback view in Study mode")
	}
	feedView := m.View()
	// Low confidence + correct => Lucky Guess!
	for _, want := range []string{"CORRECT", "LUCKY GUESS", "THE GIST", "ISC2 MINDSET", "OPTION-BY-OPTION AUTOPSY"} {
		if !strings.Contains(feedView, want) {
			t.Errorf("Deep-Dive view missing %q", want)
		}
	}
	assertNoLineOverflow(t, "Deep-Dive 120x38", feedView, 120)

	// Verify 80x24 fits with zero overflow too!
	m = sendSize(m, 80, 24)
	assertNoLineOverflow(t, "Deep-Dive 80x24", m.View(), 80)

	// Open & dismiss Help modal
	m = sendKey(m, "?")
	helpView := m.View()
	if !strings.Contains(helpView, "KEYBOARD SHORTCUTS") {
		t.Errorf("expected help overlay after '?'")
	}
	assertNoLineOverflow(t, "Help 80x24", helpView, 80)
	m = sendKey(m, "esc")
	if m.helpOpen {
		t.Fatalf("expected Esc to close help modal")
	}
}

func TestCompleteSessionDiagnosticAndReviewWorkbench(t *testing.T) {
	store, err := engine.OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}

	m := NewModel(Config{
		Exams:         fixtureExams(),
		InitialExamID: "cissp",
		InitialMode:   model.ModeStudy,
		QuestionCount: 4,
		Store:         store,
	})
	m = sendSize(m, 120, 38)

	// Answer all 4 questions:
	// Q1: right with High conf (Mastered)
	// Q2: wrong with High conf (Dangerous Misconception) + Flagged
	// Q3: right with Low conf (Lucky Guess)
	// Q4: wrong with Medium conf (Knowledge Gap)
	for i := 0; i < 4; i++ {
		q, ok := m.runner.session.CurrentQuestion()
		if !ok {
			t.Fatalf("missing question at step %d", i)
		}
		wrongIdx := (q.Correct + 1) % 4
		switch i {
		case 0:
			m = sendKey(m, "c") // High
			m = sendKey(m, fmt.Sprintf("%d", q.Correct+1))
		case 1:
			m = sendKey(m, "c") // High
			m = sendKey(m, "f") // Flagged
			m = sendKey(m, fmt.Sprintf("%d", wrongIdx+1))
		case 2:
			m = sendKey(m, "c") // High
			m = sendKey(m, "c") // Low
			m = sendKey(m, fmt.Sprintf("%d", q.Correct+1))
		case 3:
			m = sendKey(m, fmt.Sprintf("%d", wrongIdx+1)) // Medium (default)
		}
		m = sendKey(m, "enter") // submit -> deep-dive
		m = sendKey(m, "enter") // next / finish
	}

	if m.screen != screenDiagnostic {
		t.Fatalf("expected screenDiagnostic after finishing all 4 questions, got %v", m.screen)
	}

	diagView := m.View()
	for _, want := range []string{
		"ISC2 SCALED SCORE",
		"700 PASS",
		"CONFIDENCE CALIBRATION QUADRANT",
		"MASTERED",
		"LUCKY GUESSES",
		"DANGEROUS MISCONCEPTIONS",
		"KNOWLEDGE GAPS",
		"DOMAIN-BY-DOMAIN PERFORMANCE",
	} {
		if !strings.Contains(diagView, want) {
			t.Errorf("Diagnostic dashboard missing %q", want)
		}
	}
	assertNoLineOverflow(t, "Diagnostic 120x38", diagView, 120)

	// Check 80x24 responsiveness on Diagnostic
	m = sendSize(m, 80, 24)
	assertNoLineOverflow(t, "Diagnostic 80x24", m.View(), 80)

	// Switch to Review Workbench ('r')
	m = sendSize(m, 120, 38)
	m = sendKey(m, "r")
	if !m.diagnostic.reviewMode {
		t.Fatalf("expected reviewMode=true after pressing 'r'")
	}
	revView := m.View()
	for _, want := range []string{"Missed (2)", "Misconceptions & Lucky (2)", "Flagged (1)", "Correct (2)", "All (4)", "THE GIST"} {
		if !strings.Contains(revView, want) {
			t.Errorf("Review workbench missing %q", want)
		}
	}
	assertNoLineOverflow(t, "Review Workbench 120x38", revView, 120)

	// Switch filters 2, 3, 4, 5 and step items
	for _, fk := range []string{"2", "3", "4", "5"} {
		m = sendKey(m, fk)
		assertNoLineOverflow(t, "Review filter "+fk, m.View(), 120)
	}

	// One-keypress Drill Missed & Shaky Concepts ('w')
	m = sendKey(m, "w")
	if m.screen != screenRunner || m.runner.session.Mode() != model.ModeDrill {
		t.Fatalf("expected 'w' to launch Weakness & SR Drill session, screen=%v", m.screen)
	}
	if m.runner.session.TotalTarget() != 3 {
		// 2 missed + 1 lucky guess = 3 weak items
		t.Errorf("expected 3 weak questions in drill session, got %d", m.runner.session.TotalTarget())
	}
}

func TestGistExplorerSplitNarrowEthicsAndDomainLaunch(t *testing.T) {
	store, err := engine.OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}

	m := NewModel(Config{
		Exams:         fixtureExams(),
		InitialExamID: "ccsp",
		InitialMode:   model.ModeGist,
		Store:         store,
	})

	// Wide split pane 120x38
	m = sendSize(m, 120, 38)
	wideView := m.View()
	for _, want := range []string{"OFFICIAL DOMAINS (100%)", "DOMAIN GIST", "HIGH-YIELD KEY CONCEPTS", "ALE = SLE"} {
		if !strings.Contains(wideView, want) {
			t.Errorf("Gist wide view missing %q", want)
		}
	}
	assertNoLineOverflow(t, "Gist 120x38", wideView, 120)

	// Narrow 80x24
	m = sendSize(m, 80, 24)
	narrowView := m.View()
	if !strings.Contains(narrowView, "DOMAIN GIST") {
		t.Errorf("Gist narrow view missing DOMAIN GIST")
	}
	assertNoLineOverflow(t, "Gist 80x24", narrowView, 80)

	// Toggle Ethics & Mindset tab
	m = sendSize(m, 120, 38)
	m = sendKey(m, "tab")
	ethView := m.View()
	for _, want := range []string{"ISC2 CODE OF ETHICS", "CANON #1", "EXAM-DAY MINDSET PLAYBOOK"} {
		if !strings.Contains(ethView, want) {
			t.Errorf("Ethics tab missing %q", want)
		}
	}
	assertNoLineOverflow(t, "Gist Ethics 120x38", ethView, 120)

	// Switch to Domain 2 and launch focused study via 'd'
	m = sendKey(m, "2")
	m = sendKey(m, "d")
	if m.screen != screenRunner || m.runner.session.DomainFilter() != 2 {
		t.Fatalf("expected 'd' on Domain 2 to launch domain-2 study session, screen=%v filter=%d", m.screen, m.runner.session.DomainFilter())
	}
}

func TestExamNavigatorAndCATMode(t *testing.T) {
	store, err := engine.OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}

	// Exam mode: skip, open navigator grid, jump, finish
	m := NewModel(Config{
		Exams:         fixtureExams(),
		InitialExamID: "csslp",
		InitialMode:   model.ModeExam,
		QuestionCount: 4,
		Store:         store,
	})
	m = sendSize(m, 120, 38)
	m = sendKey(m, "n") // skip to Q2
	if m.runner.session.CurrentIndex() != 1 {
		t.Fatalf("expected Q2 after 'n' in Exam mode, got %d", m.runner.session.CurrentIndex())
	}
	m = sendKey(m, "v") // open navigator grid
	navView := m.View()
	if !strings.Contains(navView, "EXAM QUESTION NAVIGATOR") {
		t.Errorf("expected navigator grid view after 'v'")
	}
	assertNoLineOverflow(t, "Exam Navigator 120x38", navView, 120)
	m = sendKey(m, "F") // finish exam
	if m.screen != screenDiagnostic {
		t.Fatalf("expected screenDiagnostic after 'F' in navigator")
	}

	// CAT mode: displays theta/SE and finishes cleanly with stop reason
	catM := NewModel(Config{
		Exams:         fixtureExams(),
		InitialExamID: "sscp",
		InitialMode:   model.ModeCAT,
		QuestionCount: 4,
		Store:         store,
	})
	catM = sendSize(catM, 120, 38)
	if !strings.Contains(catM.View(), "θ") {
		t.Errorf("expected CAT HUD to render theta indicator")
	}
	for i := 0; i < 4 && catM.screen == screenRunner; i++ {
		catM = sendKey(catM, "enter")
	}
	if catM.screen != screenDiagnostic {
		t.Fatalf("expected CAT session to reach screenDiagnostic, got %v", catM.screen)
	}
	if !strings.Contains(catM.View(), "Adaptive CAT Telemetry") {
		t.Errorf("expected CAT telemetry line on diagnostic dashboard")
	}
}

func TestNoColorEmitsZeroANSIAndEmptyReviewFallback(t *testing.T) {
	store, err := engine.OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}

	// 1. Empty review mode gracefully falls back to Home with inline notice (no panic!)
	m := NewModel(Config{
		Exams:         fixtureExams(),
		InitialExamID: "cissp",
		InitialMode:   model.ModeReview,
		NoColor:       true,
		Store:         store,
	})
	m = sendSize(m, 100, 30)
	if m.screen != screenHome {
		t.Fatalf("expected fallback to Home when no review items exist, got %v", m.screen)
	}
	homeView := m.View()
	if !strings.Contains(homeView, "No missed, shaky, or flagged") {
		t.Errorf("expected friendly empty-review notice on Home")
	}
	assertNoANSI(t, "Home NO_COLOR", homeView)

	// 2. Runner + Hint + Strikethrough + Deep-Dive + Diagnostic + Review + Gist + Help in NO_COLOR
	m = sendKey(m, "1") // Launch Study
	m = sendKey(m, "h") // Hint
	m = sendKey(m, "x") // Strike option 0
	assertNoANSI(t, "Runner NO_COLOR", m.View())

	m = sendKey(m, "down")
	m = sendKey(m, "enter") // Submit -> Deep-Dive
	assertNoANSI(t, "Deep-Dive NO_COLOR", m.View())

	m = sendKey(m, "?") // Help modal
	assertNoANSI(t, "Help NO_COLOR", m.View())
	m = sendKey(m, "esc")

	// Finish remaining questions to reach Diagnostic & Review in NO_COLOR
	for m.screen == screenRunner {
		if m.runner.showingFeed {
			m = sendKey(m, "enter")
		} else {
			m = sendKey(m, "enter")
		}
	}
	assertNoANSI(t, "Diagnostic NO_COLOR", m.View())

	m = sendKey(m, "r")
	assertNoANSI(t, "Review NO_COLOR", m.View())

	m = sendKey(m, "g")
	assertNoANSI(t, "Gist NO_COLOR", m.View())

	m = sendKey(m, "tab")
	assertNoANSI(t, "Gist Ethics NO_COLOR", m.View())
}

func fixtureEightDomainExam() *model.Exam {
	ex := fixtureExam("cissp", "CISSP", "Certified Information Systems Security Professional", "CAT")
	weights := []int{16, 10, 13, 13, 13, 12, 13, 10}
	names := []string{
		"Security and Risk Management",
		"Asset Security",
		"Security Architecture and Engineering",
		"Communication and Network Security",
		"Identity and Access Management (IAM)",
		"Security Assessment and Testing",
		"Security Operations",
		"Software Development Security",
	}
	ex.Domains = make([]model.Domain, 8)
	ex.Questions = make([]model.Question, 0, 8)
	for i := 0; i < 8; i++ {
		ex.Domains[i] = model.Domain{
			ID:            i + 1,
			Code:          fmt.Sprintf("D%d", i+1),
			Name:          names[i],
			WeightPercent: weights[i],
			Gist:          fmt.Sprintf("Core exam-day mental model for Domain %d (%s).", i+1, names[i]),
			KeyConcepts: []model.KeyConcept{
				{
					Term:        fmt.Sprintf("Key Principle %d", i+1),
					Gist:        "Distilled high-yield principle grounded in official ISC2 CBK guidance.",
					ExamTip:     "Always anchor decisions in risk management and lifecycle governance.",
					OfficialRef: fmt.Sprintf("ISC2 Outline %d.1", i+1),
				},
			},
			OfficialObjectives: []string{fmt.Sprintf("%d.1 Master %s fundamentals", i+1, names[i])},
			Pitfalls:           []string{"Jumping to a technical control before assessing business risk."},
		}
		ex.Questions = append(ex.Questions, model.Question{
			ID:           fmt.Sprintf("cissp-d%d-001", i+1),
			DomainID:     i + 1,
			ObjectiveRef: fmt.Sprintf("%d.1", i+1),
			Difficulty:   (i % 5) + 1,
			ScenarioType: "decision",
			Stem:         fmt.Sprintf("In %s, a global enterprise faces an urgent compliance finding affecting legacy systems. What should the security leader recommend FIRST?", names[i]),
			Options: []string{
				"Conduct a formal risk assessment aligned with governance policy",
				"Disable all legacy hosts immediately without stakeholder sign-off",
				"Purchase a next-generation appliance to suppress audit alerts",
				"Accept the risk verbally without documenting compensating controls",
			},
			Correct:     0,
			Hint:        "Think like a risk advisor: assess and align with governance before acting.",
			Gist:        "Formal risk assessment and governance alignment always precede disruptive technical actions.",
			Mindset:     "ISC2 rewards management-level, risk-informed decisions over ad-hoc firefighting.",
			Explanation: "Assessing risk and aligning with organizational governance ensures proportional, auditable remediation.",
			OptionRationales: []string{
				"Correct: Formal risk assessment establishes impact, likelihood, and management approval.",
				"Wrong: Unilateral shutdown violates availability and change management governance.",
				"Wrong: Point tools without risk analysis do not resolve root governance gaps.",
				"Wrong: Risk acceptance requires formal documentation and executive sign-off.",
			},
			SourceRef: fmt.Sprintf("ISC2 CISSP Exam Outline %d.1", i+1),
			Tags:      []string{"governance", "risk"},
		})
	}
	return ex
}

func TestEightDomainLayoutFitsEveryTerminalSize(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(prevProfile) })

	store, err := engine.OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	exams := []*model.Exam{
		fixtureEightDomainExam(),
		fixtureExam("ccsp", "CCSP", "Certified Cloud Security Professional", "CAT"),
		fixtureExam("csslp", "CSSLP", "Certified Secure Software Lifecycle Professional", "Linear"),
		fixtureExam("sscp", "SSCP", "Systems Security Certified Practitioner", "CAT"),
	}

	sizes := [][2]int{{80, 24}, {120, 38}, {160, 48}}
	for _, sz := range sizes {
		w, h := sz[0], sz[1]
		tag := fmt.Sprintf("%dx%d", w, h)

		// Home with CSSP notice banner
		m := NewModel(Config{
			Exams:          exams,
			NoticeBanner:   "ISC2 does not offer a 'CSSP' certification — choose CCSP, CSSLP, SSCP, or CISSP below.",
			HighlightExams: []string{"ccsp", "csslp", "sscp"},
			Store:          store,
			Version:        "1.0.0",
		})
		m = sendSize(m, w, h)
		assertFitsTerminal(t, "Home "+tag, m.View(), w, h)

		// Help modal on Home
		m = sendKey(m, "?")
		assertFitsTerminal(t, "Home Help "+tag, m.View(), w, h)
		m = sendKey(m, "esc")

		// Gist Explorer (8 domains!) + Ethics tab
		m = NewModel(Config{
			Exams:         exams,
			InitialExamID: "cissp",
			InitialMode:   model.ModeGist,
			Store:         store,
		})
		m = sendSize(m, w, h)
		assertFitsTerminal(t, "Gist Guide "+tag, m.View(), w, h)
		m = sendKey(m, "tab")
		assertFitsTerminal(t, "Gist Ethics "+tag, m.View(), w, h)

		// Study Runner + Hint + Strikethrough + Deep-Dive + Diagnostic + Review
		m = NewModel(Config{
			Exams:         exams,
			InitialExamID: "cissp",
			InitialMode:   model.ModeStudy,
			QuestionCount: 4,
			Store:         store,
		})
		m = sendSize(m, w, h)
		m = sendKey(m, "h")
		m = sendKey(m, "x")
		m = sendKey(m, "c")
		m = sendKey(m, "f")
		assertFitsTerminal(t, "Runner "+tag, m.View(), w, h)

		m = sendKey(m, "down")
		m = sendKey(m, "enter")
		assertFitsTerminal(t, "Deep-Dive "+tag, m.View(), w, h)

		for m.screen == screenRunner {
			m = sendKey(m, "enter")
		}
		assertFitsTerminal(t, "Diagnostic "+tag, m.View(), w, h)

		m = sendKey(m, "r")
		assertFitsTerminal(t, "Review Workbench "+tag, m.View(), w, h)
	}
}

func TestRealEmbeddedDatasetsRenderCleanly(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(prevProfile) })

	reg, err := data.LoadEmbedded()
	if err != nil {
		t.Fatalf("LoadEmbedded: %v", err)
	}
	exams := reg.All()
	if len(exams) != 4 {
		t.Fatalf("expected 4 embedded exams, got %d", len(exams))
	}

	store, err := engine.OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}

	for _, sz := range [][2]int{{80, 24}, {120, 38}} {
		w, h := sz[0], sz[1]
		tag := fmt.Sprintf("%dx%d", w, h)

		// Home with all 4 real exams
		hm := NewModel(Config{Exams: exams, Store: store, Version: "1.0.0"})
		hm = sendSize(hm, w, h)
		assertFitsTerminal(t, "Real Home "+tag, hm.View(), w, h)

		for _, ex := range exams {
			// Gist Explorer (every domain + Ethics tab)
			gm := NewModel(Config{
				Exams:         exams,
				InitialExamID: ex.ID,
				InitialMode:   model.ModeGist,
				Store:         store,
			})
			gm = sendSize(gm, w, h)
			assertFitsTerminal(t, "Real Gist "+ex.ID+" "+tag, gm.View(), w, h)
			gm = sendKey(gm, "tab")
			assertFitsTerminal(t, "Real Ethics "+ex.ID+" "+tag, gm.View(), w, h)

			// Study Runner -> Deep-Dive -> Diagnostic -> Review Workbench
			rm := NewModel(Config{
				Exams:         exams,
				InitialExamID: ex.ID,
				InitialMode:   model.ModeStudy,
				QuestionCount: 4,
				Store:         store,
			})
			rm = sendSize(rm, w, h)
			rm = sendKey(rm, "h")
			rm = sendKey(rm, "x")
			rm = sendKey(rm, "c")
			assertFitsTerminal(t, "Real Runner "+ex.ID+" "+tag, rm.View(), w, h)

			rm = sendKey(rm, "down")
			rm = sendKey(rm, "enter")
			assertFitsTerminal(t, "Real Deep-Dive "+ex.ID+" "+tag, rm.View(), w, h)

			for rm.screen == screenRunner {
				rm = sendKey(rm, "enter")
			}
			assertFitsTerminal(t, "Real Diagnostic "+ex.ID+" "+tag, rm.View(), w, h)

			rm = sendKey(rm, "r")
			assertFitsTerminal(t, "Real Review "+ex.ID+" "+tag, rm.View(), w, h)
		}
	}
}

func TestVerifierAuditFixes(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(prevProfile) })

	reg, err := data.LoadEmbedded()
	if err != nil {
		t.Fatalf("LoadEmbedded: %v", err)
	}
	exams := reg.All()
	store, err := engine.OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}

	// Fix 1: 80x24 Question Runner auto-scrolls viewport so Option D stays visible on 3x Down.
	longExam := fixtureExam("cissp", "CISSP", "Certified Information Systems Security Professional", "CAT")
	longExam.Questions = longExam.Questions[:1]
	longExam.Questions[0].Stem = strings.Repeat("A global enterprise security architect evaluates multi-region zero-trust architecture controls across regulated workloads. ", 6)
	longExam.Questions[0].Options = []string{
		"Option Alpha first long choice describing governance controls across hybrid enterprise deployments",
		"Option Bravo second long choice describing technical safeguards across hybrid enterprise deployments",
		"Option Charlie third long choice describing operational monitoring across hybrid enterprise deployments",
		"Option Delta UNIQUE_FOURTH_OPTION_MARKER final choice verifying scroll visibility on 80x24",
	}
	rm := NewModel(Config{
		Exams:         []*model.Exam{longExam},
		InitialExamID: "cissp",
		InitialMode:   model.ModeStudy,
		QuestionCount: 1,
		Store:         store,
	})
	rm = sendSize(rm, 80, 24)
	rm = sendKey(rm, "down")
	rm = sendKey(rm, "down")
	rm = sendKey(rm, "down")
	runnerView := rm.View()
	if rm.runner.cursor != 3 {
		t.Fatalf("expected cursor=3 (Option D), got %d", rm.runner.cursor)
	}
	if !strings.Contains(runnerView, "UNIQUE_FOURTH_OPTION_MARKER") {
		t.Errorf("80x24 runner failed to auto-scroll Option D into view (yOffset=%d, optSpan=%d..%d, vpH=%d)",
			rm.runner.vp.YOffset, rm.runner.optStartLine[3], rm.runner.optEndLine[3], rm.runner.vp.Height)
	}
	if !strings.Contains(runnerView, "↕") {
		t.Errorf("expected scroll indicator '↕' in runner HUD when question overflows 80x24 viewport")
	}
	assertFitsTerminal(t, "Runner 80x24 scrolled to Option D", runnerView, 80, 24)

	// Fix 2 & Fix 3: Gist Explorer Ethics subtitle wraps cleanly without clipping, and domain footer hint uses exact domain count.
	for _, tc := range []struct {
		id       string
		wantHint string
	}{
		{"cissp", "1-8/←→"},
		{"ccsp", "1-6/←→"},
		{"csslp", "1-8/←→"},
		{"sscp", "1-7/←→"},
	} {
		gm := NewModel(Config{
			Exams:         exams,
			InitialExamID: tc.id,
			InitialMode:   model.ModeGist,
			Store:         store,
		})
		gm = sendSize(gm, 120, 38)
		guideView := gm.View()
		if !strings.Contains(guideView, tc.wantHint) {
			t.Errorf("Gist %s footer missing exact domain key hint %q", tc.id, tc.wantHint)
		}
		gm = sendKey(gm, "tab")
		ethView := gm.View()
		if !strings.Contains(ethView, "all others).") {
			t.Errorf("Gist %s Ethics subtitle was clipped instead of wrapping cleanly", tc.id)
		}
		assertFitsTerminal(t, "Gist Ethics "+tc.id+" 120x38", ethView, 120, 38)
	}

	// Fix 4: Diagnostic Dashboard bottom CTA bar displays all 3 CTAs untruncated at 120x38.
	dm := NewModel(Config{
		Exams:         exams,
		InitialExamID: "cissp",
		InitialMode:   model.ModeStudy,
		QuestionCount: 4,
		Store:         store,
	})
	dm = sendSize(dm, 120, 38)
	for dm.screen == screenRunner {
		dm = sendKey(dm, "enter")
	}
	// Scroll to bottom of Diagnostic Dashboard to inspect CTA strip.
	dm.diagnostic.vp.GotoBottom()
	diagView := dm.View()
	for _, want := range []string{"[r] Review Workbench", "[g] Domain & Gist Explorer"} {
		if !strings.Contains(diagView, want) {
			t.Errorf("Diagnostic 120x38 bottom CTA missing untruncated %q", want)
		}
	}
	assertFitsTerminal(t, "Diagnostic CTA 120x38", diagView, 120, 38)
}

func assertNoTrueColorANSI(t *testing.T, label, view string) {
	t.Helper()
	if strings.Contains(view, "\x1b[38;2;") || strings.Contains(view, "\x1b[48;2;") {
		t.Errorf("%s: found raw 24-bit TrueColor ANSI escape under 256-color cap", label)
	}
}

func TestAppleTerminalANSI256CapAndTimerGlyph(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	prevDark := lipgloss.HasDarkBackground()
	lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetHasDarkBackground(true)
	t.Cleanup(func() {
		lipgloss.SetColorProfile(prevProfile)
		lipgloss.SetHasDarkBackground(prevDark)
	})

	// Simulate macOS Terminal.app even with inherited COLORTERM=truecolor.
	t.Setenv("NO_COLOR", "")
	t.Setenv("CLICOLOR", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("TERM_PROGRAM", "Apple_Terminal")

	store, err := engine.OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	exams := fixtureExams()

	// Home screen & progress bars must downsample to ANSI256 (0 TrueColor sequences).
	hm := NewModel(Config{Exams: exams, Store: store, Version: "1.0.0"})
	hm = sendSize(hm, 120, 38)
	homeView := hm.View()
	assertNoTrueColorANSI(t, "Apple_Terminal Home", homeView)
	if !strings.Contains(homeView, "\x1b[38;5;") && !strings.Contains(homeView, "\x1b[48;5;") {
		t.Errorf("Apple_Terminal Home expected ANSI256 color sequences, got none")
	}
	assertFitsTerminal(t, "Apple_Terminal Home 120x38", homeView, 120, 38)

	// Gradient bar directly across all 4 exams must emit zero 24-bit escapes.
	for _, ex := range exams {
		th := NewTheme(ex.ID, false)
		bar := th.RenderProgressBar(0.65, 20)
		assertNoTrueColorANSI(t, "Apple_Terminal ProgressBar "+ex.ID, bar)
	}

	// Timed Runner: verify zero TrueColor escapes, ASCII T- timer (no rare U+25F7 glyph), and faint/struck option.
	rm := NewModel(Config{
		Exams:         exams,
		InitialExamID: "cissp",
		InitialMode:   model.ModeStudy,
		QuestionCount: 2,
		Timed:         true,
		Store:         store,
	})
	rm = sendSize(rm, 120, 38)
	rm = sendKey(rm, "h")
	rm = sendKey(rm, "x")
	runView := rm.View()
	assertNoTrueColorANSI(t, "Apple_Terminal Runner", runView)
	if strings.Contains(runView, "◷") {
		t.Errorf("Runner HUD still contains rare U+25F7 glyph '◷'")
	}
	if !strings.Contains(runView, "T-") {
		t.Errorf("Timed Runner HUD missing clean ASCII 'T-' timer prefix")
	}
	assertFitsTerminal(t, "Apple_Terminal Runner 120x38", runView, 120, 38)

	// Deep-Dive, Diagnostic, Review, and Gist Explorer under Apple_Terminal cap.
	rm = sendKey(rm, "down")
	rm = sendKey(rm, "enter")
	assertNoTrueColorANSI(t, "Apple_Terminal Deep-Dive", rm.View())

	for rm.screen == screenRunner {
		rm = sendKey(rm, "enter")
	}
	assertNoTrueColorANSI(t, "Apple_Terminal Diagnostic", rm.View())
	rm = sendKey(rm, "r")
	assertNoTrueColorANSI(t, "Apple_Terminal Review", rm.View())
	rm = sendKey(rm, "g")
	assertNoTrueColorANSI(t, "Apple_Terminal Gist", rm.View())
}

func TestLightBackgroundAdaptiveTheme(t *testing.T) {
	prevProfile := lipgloss.ColorProfile()
	prevDark := lipgloss.HasDarkBackground()
	lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetHasDarkBackground(false) // macOS Terminal.app default Basic white background
	t.Cleanup(func() {
		lipgloss.SetColorProfile(prevProfile)
		lipgloss.SetHasDarkBackground(prevDark)
	})

	t.Setenv("NO_COLOR", "")
	t.Setenv("CLICOLOR", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("TERM_PROGRAM", "")

	// Light mode must render dark ink (#0F172A) instead of near-white (#F1F5F9),
	// and light-theme deep sapphire gradient (#1D4ED8) instead of dark-theme #5B8DEF.
	th := NewTheme("cissp", false)
	bodyRendered := th.Body.Render("Scenario text")
	if !strings.Contains(bodyRendered, "\x1b[38;2;15;23;42m") {
		t.Errorf("light-background Body expected dark ink #0F172A, got %q", bodyRendered)
	}
	if strings.Contains(bodyRendered, "\x1b[38;2;241;245;249m") {
		t.Errorf("light-background Body emitted near-white #F1F5F9 text")
	}
	bar := th.RenderProgressBar(1.0, 10)
	if !strings.Contains(bar, "\x1b[38;2;29;78;216m") {
		t.Errorf("light-background CISSP progress bar expected light primary #1D4ED8, got %q", bar)
	}

	store, err := engine.OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	exams := fixtureExams()
	for _, sz := range [][2]int{{80, 24}, {120, 38}} {
		w, h := sz[0], sz[1]
		m := NewModel(Config{Exams: exams, Store: store, Version: "1.0.0"})
		m = sendSize(m, w, h)
		assertFitsTerminal(t, fmt.Sprintf("Light Home %dx%d", w, h), m.View(), w, h)

		m = sendKey(m, "1") // Study
		assertFitsTerminal(t, fmt.Sprintf("Light Runner %dx%d", w, h), m.View(), w, h)

		m = sendKey(m, "enter") // Deep-Dive
		assertFitsTerminal(t, fmt.Sprintf("Light Deep-Dive %dx%d", w, h), m.View(), w, h)

		for m.screen == screenRunner {
			m = sendKey(m, "enter")
		}
		assertFitsTerminal(t, fmt.Sprintf("Light Diagnostic %dx%d", w, h), m.View(), w, h)

		m = sendKey(m, "g")
		assertFitsTerminal(t, fmt.Sprintf("Light Gist %dx%d", w, h), m.View(), w, h)
	}
}

func TestShouldDisableColorEnvMatrix(t *testing.T) {
	cases := []struct {
		name string
		flag bool
		env  map[string]string
		want bool
	}{
		{"flag overrides", true, nil, true},
		{"NO_COLOR wins over CLICOLOR_FORCE", false, map[string]string{"NO_COLOR": "1", "CLICOLOR_FORCE": "1"}, true},
		{"TERM=dumb", false, map[string]string{"TERM": "dumb"}, true},
		{"TERM=DUMB uppercase", false, map[string]string{"TERM": "DUMB"}, true},
		{"CLICOLOR=0", false, map[string]string{"CLICOLOR": "0"}, true},
		{"CLICOLOR=0 with CLICOLOR_FORCE=0", false, map[string]string{"CLICOLOR": "0", "CLICOLOR_FORCE": "0"}, true},
		{"CLICOLOR=0 overridden by CLICOLOR_FORCE=1", false, map[string]string{"CLICOLOR": "0", "CLICOLOR_FORCE": "1"}, false},
		{"default xterm-256color", false, map[string]string{"TERM": "xterm-256color"}, false},
	}
	for _, tc := range cases {
		getenv := func(k string) string { return tc.env[k] }
		if got := shouldDisableColor(tc.flag, getenv); got != tc.want {
			t.Errorf("%s: shouldDisableColor() = %v, want %v", tc.name, got, tc.want)
		}
	}

	// End-to-end zero-ANSI check under CLICOLOR=0 and TERM=dumb.
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(prevProfile) })

	store, err := engine.OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	for _, envCase := range []struct {
		name string
		key  string
		val  string
	}{
		{"CLICOLOR=0", "CLICOLOR", "0"},
		{"TERM=dumb", "TERM", "dumb"},
	} {
		t.Run(envCase.name, func(t *testing.T) {
			t.Setenv("NO_COLOR", "")
			t.Setenv("CLICOLOR", "")
			t.Setenv("CLICOLOR_FORCE", "")
			t.Setenv("TERM", "xterm-256color")
			t.Setenv(envCase.key, envCase.val)

			m := NewModel(Config{Exams: fixtureExams(), Store: store, Version: "1.0.0"})
			m = sendSize(m, 100, 30)
			assertNoANSI(t, envCase.name+" Home", m.View())

			m = sendKey(m, "1")
			m = sendKey(m, "x")
			assertNoANSI(t, envCase.name+" Runner", m.View())

			m = sendKey(m, "down")
			m = sendKey(m, "enter")
			assertNoANSI(t, envCase.name+" Deep-Dive", m.View())
		})
	}
}

func TestCrossPlatformKeyboardBindingsAndSidebarWidth(t *testing.T) {
	store, err := engine.OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	reg, err := data.LoadEmbedded()
	if err != nil {
		t.Fatalf("LoadEmbedded: %v", err)
	}
	exams := reg.All()

	// 1. Help modal dismissed by backspace and ctrl+h (macOS Delete / WSL Backspace).
	m := NewModel(Config{Exams: exams, Store: store})
	m = sendSize(m, 120, 38)
	m = sendKey(m, "?")
	if !m.helpOpen {
		t.Fatalf("expected helpOpen=true after '?'")
	}
	m = sendKey(m, "backspace")
	if m.helpOpen {
		t.Fatalf("expected backspace to close help modal")
	}
	m = sendKey(m, "?")
	m = sendKey(m, "ctrl+h")
	if m.helpOpen {
		t.Fatalf("expected ctrl+h to close help modal")
	}

	// 2. Gist Explorer: home/end, ctrl+f/ctrl+b, shift+tab, and sidebar display-width parity.
	gm := NewModel(Config{
		Exams:         exams,
		InitialExamID: "cissp",
		InitialMode:   model.ModeGist,
		Store:         store,
	})
	gm = sendSize(gm, 120, 38)
	gm = sendKey(gm, "end")
	if gm.gist.vp.YOffset == 0 {
		t.Errorf("Gist Explorer: 'end' key did not scroll viewport down")
	}
	gm = sendKey(gm, "home")
	if gm.gist.vp.YOffset != 0 {
		t.Errorf("Gist Explorer: 'home' key did not scroll back to top (YOffset=%d)", gm.gist.vp.YOffset)
	}
	gm = sendKey(gm, "ctrl+f")
	if gm.gist.vp.YOffset == 0 {
		t.Errorf("Gist Explorer: 'ctrl+f' did not page down")
	}
	gm = sendKey(gm, "ctrl+b")
	if gm.gist.vp.YOffset != 0 {
		t.Errorf("Gist Explorer: 'ctrl+b' did not page back up (YOffset=%d)", gm.gist.vp.YOffset)
	}
	gm = sendKey(gm, "shift+tab")
	if !gm.gist.showEthics {
		t.Errorf("Gist Explorer: 'shift+tab' did not toggle Ethics & Mindset tab")
	}
	gm = sendKey(gm, "shift+tab")
	if gm.gist.showEthics {
		t.Errorf("Gist Explorer: second 'shift+tab' did not return to Domain Guide")
	}

	// Sidebar display-width check: active domain ("▸ ") must not over-truncate vs inactive ("  ").
	// Construct a domain whose name fits exactly when prefix is measured as 2 cols (not 4 bytes).
	sideExam := fixtureExam("cissp", "CISSP", "CISSP", "CAT")
	sideExam.Domains[0].Code = "D1"
	sideExam.Domains[0].Name = "Abcdefghijklmnopqrstuv" // 22 chars; innerW=32, 32-2-2-3-2=23 fits!
	gs := newGistState(sideExam, store, 0, 120, 38, true)
	sidebar := gs.renderDomainSidebar(NewTheme("cissp", true), 36, 30)
	if !strings.Contains(sidebar, "Abcdefghijklmnopqrstuv") {
		t.Errorf("active domain in Gist sidebar was over-truncated due to byte-length vs display-width:\n%s", sidebar)
	}

	// 3. Active Question Runner (80x24 overflow): home/end, ctrl+f/ctrl+b, shift+tab confidence.
	longExam := fixtureExam("cissp", "CISSP", "CISSP", "CAT")
	longExam.Questions = longExam.Questions[:1]
	longExam.Questions[0].Stem = strings.Repeat("Enterprise risk governance evaluation across cloud and hybrid workloads. ", 7)
	rm := NewModel(Config{
		Exams:         []*model.Exam{longExam},
		InitialExamID: "cissp",
		InitialMode:   model.ModeStudy,
		QuestionCount: 1,
		Store:         store,
	})
	rm = sendSize(rm, 80, 24)
	rm = sendKey(rm, "end")
	if rm.runner.vp.YOffset == 0 {
		t.Errorf("Active Runner 80x24: 'end' key did not scroll down")
	}
	rm = sendKey(rm, "home")
	if rm.runner.vp.YOffset != 0 {
		t.Errorf("Active Runner 80x24: 'home' key did not scroll to top")
	}
	rm = sendKey(rm, "ctrl+f")
	if rm.runner.vp.YOffset == 0 {
		t.Errorf("Active Runner 80x24: 'ctrl+f' did not page down")
	}
	rm = sendKey(rm, "ctrl+b")
	if rm.runner.vp.YOffset != 0 {
		t.Errorf("Active Runner 80x24: 'ctrl+b' did not page up")
	}
	rm = sendKey(rm, "shift+tab")
	if rec, _ := rm.runner.session.CurrentRecord(); rec.Confidence != model.ConfidenceHigh {
		t.Errorf("Active Runner: 'shift+tab' expected High confidence, got %v", rec.Confidence)
	}

	// 4. Deep-Dive Feedback: end/home/ctrl+f/ctrl+b.
	rm = sendKey(rm, "enter")
	if !rm.runner.showingFeed {
		t.Fatalf("expected Deep-Dive view")
	}
	rm = sendKey(rm, "end")
	if rm.runner.vp.YOffset == 0 {
		t.Errorf("Deep-Dive 80x24: 'end' did not scroll down")
	}
	rm = sendKey(rm, "home")
	if rm.runner.vp.YOffset != 0 {
		t.Errorf("Deep-Dive 80x24: 'home' did not scroll to top")
	}

	// 5. Diagnostic Summary & Review Workbench: end/home/ctrl+f/ctrl+b and shift+tab.
	rm = sendKey(rm, "enter") // finish 1-question session -> screenDiagnostic
	if rm.screen != screenDiagnostic {
		t.Fatalf("expected screenDiagnostic, got %v", rm.screen)
	}
	rm = sendKey(rm, "end")
	if rm.diagnostic.vp.YOffset == 0 {
		t.Errorf("Diagnostic 80x24: 'end' did not scroll down")
	}
	rm = sendKey(rm, "home")
	if rm.diagnostic.vp.YOffset != 0 {
		t.Errorf("Diagnostic 80x24: 'home' did not scroll to top")
	}
	rm = sendKey(rm, "ctrl+f")
	if rm.diagnostic.vp.YOffset == 0 {
		t.Errorf("Diagnostic 80x24: 'ctrl+f' did not page down")
	}
	rm = sendKey(rm, "ctrl+b")
	if rm.diagnostic.vp.YOffset != 0 {
		t.Errorf("Diagnostic 80x24: 'ctrl+b' did not page up")
	}
	rm = sendKey(rm, "shift+tab")
	if !rm.diagnostic.reviewMode {
		t.Errorf("Diagnostic: 'shift+tab' did not toggle into Review Workbench")
	}
	rm = sendKey(rm, "shift+tab")
	if rm.diagnostic.reviewMode {
		t.Errorf("Diagnostic: second 'shift+tab' did not return to Diagnostic Summary")
	}
}
