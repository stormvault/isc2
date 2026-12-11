package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"isc2prep/internal/engine"
	"isc2prep/internal/model"
)

var countPresets = []int{0, 5, 10, 15, 20, 25, 40}

type homeState struct {
	exams          []*model.Exam
	summaries      []model.ExamSummary
	selectedExam   int
	selectedMode   int
	domainIdx      int // 0 => All Domains, 1..len(domains) => Domains[domainIdx-1]
	countIdx       int // index into countPresets (0 => Auto/default)
	customCount    int // explicit CLI --count if provided
	timedOverride  bool
	noticeBanner   string
	highlightExams map[string]bool
}

func newHomeState(cfg Config) homeState {
	hl := make(map[string]bool, len(cfg.HighlightExams))
	for _, id := range cfg.HighlightExams {
		hl[strings.ToLower(strings.TrimSpace(id))] = true
	}

	selectedExam := 0
	if cfg.InitialExamID != "" {
		want := strings.ToLower(strings.TrimSpace(cfg.InitialExamID))
		for i, ex := range cfg.Exams {
			if strings.ToLower(ex.ID) == want {
				selectedExam = i
				break
			}
		}
	} else if len(hl) > 0 {
		for i, ex := range cfg.Exams {
			if hl[strings.ToLower(ex.ID)] {
				selectedExam = i
				break
			}
		}
	}

	selectedMode := 0
	if cfg.InitialMode != "" {
		for i, m := range model.AllModes {
			if m == cfg.InitialMode {
				selectedMode = i
				break
			}
		}
	}

	domainIdx := 0
	if cfg.DomainFilter > 0 && selectedExam < len(cfg.Exams) {
		for i, d := range cfg.Exams[selectedExam].Domains {
			if d.ID == cfg.DomainFilter {
				domainIdx = i + 1
				break
			}
		}
	}

	hs := homeState{
		exams:          cfg.Exams,
		selectedExam:   selectedExam,
		selectedMode:   selectedMode,
		domainIdx:      domainIdx,
		customCount:    cfg.QuestionCount,
		timedOverride:  cfg.Timed,
		noticeBanner:   cfg.NoticeBanner,
		highlightExams: hl,
	}
	hs.refreshSummaries(cfg.Store)
	return hs
}

func (h *homeState) refreshSummaries(store *engine.Store) {
	now := time.Now().UTC()
	h.summaries = make([]model.ExamSummary, len(h.exams))
	for i, ex := range h.exams {
		h.summaries[i] = store.ExamSummary(ex, now)
	}
}

func (h *homeState) activeExam() *model.Exam {
	if len(h.exams) == 0 || h.selectedExam < 0 || h.selectedExam >= len(h.exams) {
		return nil
	}
	return h.exams[h.selectedExam]
}

func (h *homeState) activeMode() model.Mode {
	if h.selectedMode < 0 || h.selectedMode >= len(model.AllModes) {
		return model.ModeStudy
	}
	return model.AllModes[h.selectedMode]
}

func (h *homeState) activeDomainFilter() int {
	ex := h.activeExam()
	if ex == nil || h.domainIdx <= 0 || h.domainIdx > len(ex.Domains) {
		return 0
	}
	return ex.Domains[h.domainIdx-1].ID
}

func (h *homeState) activeDomainLabel() string {
	ex := h.activeExam()
	if ex == nil {
		return "All Domains"
	}
	if h.domainIdx <= 0 || h.domainIdx > len(ex.Domains) {
		return fmt.Sprintf("All Domains (%d)", len(ex.Domains))
	}
	d := ex.Domains[h.domainIdx-1]
	return fmt.Sprintf("%s • %s (%d%%)", d.Code, d.Name, d.WeightPercent)
}

func (h *homeState) activeQuestionCount() int {
	if h.customCount > 0 {
		return h.customCount
	}
	if h.countIdx > 0 && h.countIdx < len(countPresets) {
		return countPresets[h.countIdx]
	}
	return 0
}

func (h *homeState) effectiveCountLabel() string {
	ex := h.activeExam()
	mode := h.activeMode()
	if mode == model.ModeGist {
		return "Study Guide"
	}
	cnt := h.activeQuestionCount()
	if cnt > 0 {
		return fmt.Sprintf("%d Qs", cnt)
	}
	poolSize := 0
	if ex != nil {
		poolSize = len(ex.QuestionsForDomain(h.activeDomainFilter()))
	}
	def := engine.DefaultCountForMode(mode, poolSize)
	if def > 0 {
		return fmt.Sprintf("Auto (%d)", def)
	}
	return "Auto"
}

func (h *homeState) moveExam(delta int) {
	if len(h.exams) == 0 {
		return
	}
	h.selectedExam = (h.selectedExam + delta + len(h.exams)) % len(h.exams)
	h.domainIdx = 0 // Reset domain filter when switching certifications.
}

func (h *homeState) moveExamRow(rowDelta int) {
	if len(h.exams) <= 2 {
		h.moveExam(rowDelta)
		return
	}
	next := h.selectedExam + rowDelta*2
	if next >= 0 && next < len(h.exams) {
		h.selectedExam = next
		h.domainIdx = 0
	} else {
		h.moveExam(rowDelta)
	}
}

func (h *homeState) cycleDomain(delta int) {
	ex := h.activeExam()
	if ex == nil {
		return
	}
	total := len(ex.Domains) + 1
	h.domainIdx = (h.domainIdx + delta + total) % total
}

func (h *homeState) cycleCount(delta int) {
	h.customCount = 0
	h.countIdx = (h.countIdx + delta + len(countPresets)) % len(countPresets)
}

func (h *homeState) cycleMode(delta int) {
	n := len(model.AllModes)
	h.selectedMode = (h.selectedMode + delta + n) % n
}

func (h *homeState) render(width, height int, noColor bool, version string) string {
	if width < 60 {
		width = 60
	}
	if height < 20 {
		height = 20
	}

	activeEx := h.activeExam()
	examID := ""
	if activeEx != nil {
		examID = activeEx.ID
	}
	t := NewTheme(examID, noColor)

	innerW := width - 2
	compact := height < 29 || width < 92

	var sections []string

	// 1. Banner
	sections = append(sections, h.renderBanner(t, innerW, compact, version))

	// 2. Notice banner (CSSP typo helper, corruption recovery, or empty review warning)
	if strings.TrimSpace(h.noticeBanner) != "" {
		sections = append(sections, h.renderNotice(t, innerW, compact))
	}

	// 3. 4 Exam Cards (2x2 grid)
	if !compact {
		gridHead := t.RenderTopBar(
			t.SectionHeading.Render("CERTIFICATIONS"),
			t.Dim.Render("Use ← ↑ ↓ → to switch exam theme & blueprint"),
			innerW,
		)
		sections = append(sections, gridHead+"\n"+h.renderExamGrid(t, innerW, compact, noColor))
	} else {
		sections = append(sections, h.renderExamGrid(t, innerW, compact, noColor))
	}

	// 4. Mode Launcher
	sections = append(sections, h.renderModeLauncher(t, innerW, compact))

	// 5. Domain Filter + Session Settings strip
	sections = append(sections, h.renderSessionControls(t, innerW, compact))

	sep := "\n"
	if !compact && height >= 35 {
		sep = "\n\n"
	}
	body := strings.Join(sections, sep)

	// Footer pinned cleanly
	hints := []keyHint{
		{Key: "←↑↓→", Desc: "Exam"},
		{Key: "1-6", Desc: "Launch Mode"},
		{Key: "m", Desc: "Mode"},
		{Key: "d", Desc: "Domain"},
		{Key: "+/-", Desc: "Qty"},
		{Key: "t", Desc: "Timer"},
		{Key: "Enter", Desc: "Start"},
		{Key: "?", Desc: "Help"},
		{Key: "q", Desc: "Quit"},
	}
	footer := t.RenderFooter(hints, innerW)

	// Pad vertically so footer sits cleanly at bottom without overflow.
	bodyLines := strings.Count(body, "\n") + 1
	footerLines := strings.Count(footer, "\n") + 1
	avail := height - footerLines
	if bodyLines < avail {
		body += strings.Repeat("\n", avail-bodyLines)
	}

	view := body + "\n" + footer
	return lipgloss.NewStyle().Padding(0, 1).Render(view)
}

func (h *homeState) renderBanner(t Theme, width int, compact bool, version string) string {
	ver := version
	if strings.TrimSpace(ver) == "" {
		ver = "v1.0"
	}
	brand := t.Pill(t.ExamPill, "◆ ISC2 EXAM PREP")
	if compact {
		right := t.Muted.Render("CISSP · CCSP · CSSLP · SSCP  " + ver)
		return t.RenderTopBar(brand+" "+t.Subtitle.Render("Command Center"), right, width)
	}

	titleLeft := brand + "  " + t.SectionHeading.Render("OFFICIAL BLUEPRINT STUDIO")
	titleRight := t.Dim.Render("CAT · SM-2 · Confidence Calibration · The Gist  ") + t.Muted.Render(ver)
	top := t.RenderTopBar(titleLeft, titleRight, width)
	sub := t.Muted.Render("  Train like exam day across CISSP, CCSP, CSSLP & SSCP — weighted to official ISC2 exam outlines.")
	return top + "\n" + sub + "\n" + t.Divider(width)
}

func (h *homeState) renderNotice(t Theme, width int, compact bool) string {
	contentW := maxInt(20, width-6)
	wrapped := WrapText(h.noticeBanner, contentW)
	if compact {
		// Keep compact notice tight (max 2 lines) so 80x24 fits without clipping.
		lines := strings.Split(wrapped, "\n")
		if len(lines) > 2 {
			lines = lines[:2]
			lines[1] = Truncate(lines[1], contentW)
		}
		wrapped = strings.Join(lines, "\n")
	}
	head := t.WarningText.Render("▲ NOTICE")
	if t.NoColor {
		head = "[!] NOTICE"
	}
	box := t.CalloutWarn.Width(width - 2).Render(head + "  " + wrapped)
	return box
}

func (h *homeState) renderExamGrid(t Theme, width int, compact bool, noColor bool) string {
	if len(h.exams) == 0 {
		return t.Card.Width(width - 2).Render(t.Muted.Render("No exam banks loaded."))
	}

	gap := 2
	cardOuterW := (width - gap) / 2
	if cardOuterW < 34 {
		cardOuterW = 34
	}

	cards := make([]string, len(h.exams))
	for i, ex := range h.exams {
		sum := model.ExamSummary{}
		if i < len(h.summaries) {
			sum = h.summaries[i]
		}
		cards[i] = h.renderExamCard(ex, sum, i == h.selectedExam, h.highlightExams[strings.ToLower(ex.ID)], cardOuterW, compact, noColor)
	}

	var rows []string
	spacer := strings.Repeat(" ", gap)
	for i := 0; i < len(cards); i += 2 {
		if i+1 < len(cards) {
			rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, cards[i], spacer, cards[i+1]))
		} else {
			rows = append(rows, cards[i])
		}
	}
	return strings.Join(rows, "\n")
}

func (h *homeState) renderExamCard(
	ex *model.Exam,
	sum model.ExamSummary,
	selected bool,
	highlighted bool,
	outerW int,
	compact bool,
	noColor bool,
) string {
	et := NewTheme(ex.ID, noColor)
	innerW := maxInt(20, outerW-4) // 2 border + 2 horizontal padding

	// Choose border style
	boxStyle := et.Card.Width(outerW - 2)
	if selected {
		boxStyle = et.CardActive.Width(outerW - 2)
	} else if highlighted {
		boxStyle = et.CardAccent.Width(outerW - 2)
	}

	// Format exam info string
	qRange := fmt.Sprintf("%dQ", ex.ExamInfo.MaxQuestions)
	if ex.ExamInfo.MinQuestions > 0 && ex.ExamInfo.MinQuestions != ex.ExamInfo.MaxQuestions {
		qRange = fmt.Sprintf("%d-%dQ", ex.ExamInfo.MinQuestions, ex.ExamInfo.MaxQuestions)
	}
	fmtTag := strings.TrimSpace(ex.ExamInfo.Format)
	if fmtTag == "" {
		fmtTag = "Exam"
	}

	// Row 1: Exam badge + selection cursor + format metadata
	prefix := "  "
	if selected {
		prefix = et.Title.Render("▸ ")
		if noColor {
			prefix = "> "
		}
	}
	badge := et.Pill(et.ExamPill, ex.Name)
	if !selected && !noColor {
		badge = et.newStyle().Bold(true).Foreground(et.Primary).Render(ex.Name)
	}
	hlTag := ""
	if highlighted {
		if noColor {
			hlTag = " [*]"
		} else {
			hlTag = " " + et.newStyle().Bold(true).Foreground(et.Secondary).Render("★ Match")
		}
	}

	if compact {
		right1 := et.Muted.Render(fmtTag)
		if sum.SeenQuestions > 0 {
			right1 = et.RenderReadinessBadge(sum.Verdict)
		}
		row1 := et.RenderTopBar(prefix+badge+hlTag, right1, innerW)

		scoreStr := et.Muted.Render("Not started")
		if sum.SeenQuestions > 0 {
			scoreStr = et.Body.Render(fmt.Sprintf("%d/%d", sum.EstimatedScaledScore, ex.MaxScaledScore()))
		}
		metaStr := et.Dim.Render(fmt.Sprintf("%dD · %dQ · %d due", len(ex.Domains), len(ex.Questions), sum.DueForReview))
		row2 := et.RenderTopBar("  "+scoreStr, metaStr, innerW)

		barW := maxInt(8, innerW-12)
		bar := et.RenderProgressBar(sum.MasteryPercent/100.0, barW)
		pct := et.Muted.Render(fmt.Sprintf("%3.0f%%", sum.MasteryPercent))
		row3 := "  " + bar + " " + pct

		return boxStyle.Render(row1 + "\n" + row2 + "\n" + row3)
	}

	// Standard lush card (5 lines inside border)
	metaRight := et.Muted.Render(fmt.Sprintf("%s · %s · %dm", fmtTag, qRange, ex.ExamInfo.DurationMinutes))
	row1 := et.RenderTopBar(prefix+badge+hlTag, metaRight, innerW)

	row2 := "  " + et.Subtitle.Render(Truncate(ex.FullName, innerW-2))

	var scoreLeft string
	if sum.SeenQuestions > 0 {
		scoreNum := et.Body.Render(fmt.Sprintf("%d / %d", sum.EstimatedScaledScore, ex.MaxScaledScore()))
		scoreLeft = "  " + scoreNum + " " + et.RenderReadinessBadge(sum.Verdict)
	} else {
		scoreLeft = "  " + et.Muted.Render("Not started") + " " + et.Dim.Render(fmt.Sprintf("· %d pass bar", ex.PassingThreshold()))
	}
	seenRight := et.Muted.Render(fmt.Sprintf("%d/%d seen", sum.SeenQuestions, sum.TotalBankQuestions))
	row3 := et.RenderTopBar(scoreLeft, seenRight, innerW)

	barW := maxInt(10, innerW-18)
	bar := et.RenderProgressBar(sum.MasteryPercent/100.0, barW)
	row4 := "  " + bar + " " + et.Muted.Render(fmt.Sprintf("%3.0f%% mastered", sum.MasteryPercent))

	dueText := fmt.Sprintf("%d due", sum.DueForReview)
	if sum.DueForReview > 0 && !noColor {
		dueText = et.WarningText.Render(dueText)
	} else {
		dueText = et.Dim.Render(dueText)
	}
	statsLeft := fmt.Sprintf("  %d domains · %dQ bank", len(ex.Domains), len(ex.Questions))
	statsRight := dueText + et.Dim.Render(fmt.Sprintf(" · %d flagged", sum.FlaggedCount))
	row5 := et.RenderTopBar(et.Dim.Render(statsLeft), statsRight, innerW)

	return boxStyle.Render(strings.Join([]string{row1, row2, row3, row4, row5}, "\n"))
}

func (h *homeState) renderModeLauncher(t Theme, width int, compact bool) string {
	innerW := maxInt(20, width-4)
	exName := "ISC2"
	if ex := h.activeExam(); ex != nil {
		exName = ex.Name
	}

	headLeft := t.SectionHeading.Render("STUDY & EXAM MODES") + "  " + t.Muted.Render("for "+exName)
	headRight := t.Dim.Render("Press 1–6 to launch or Enter")
	header := t.RenderTopBar(headLeft, headRight, innerW)

	// 2 rows x 3 columns
	colW := (innerW - 4) / 3
	if colW < 18 {
		colW = 18
	}

	renderModeCell := func(idx int, m model.Mode) string {
		label := m.Label()
		if compact {
			switch m {
			case model.ModeStudy:
				label = "Guided Study"
			case model.ModeExam:
				label = "Exam Sim"
			case model.ModeCAT:
				label = "Adaptive CAT"
			case model.ModeDrill:
				label = "SR Drill"
			case model.ModeGist:
				label = "Gist Explorer"
			case model.ModeReview:
				label = "Review"
			}
		}
		txt := Truncate(fmt.Sprintf("[%d] %s", idx+1, label), colW-2)
		if idx == h.selectedMode {
			if t.NoColor {
				return fmt.Sprintf("%-*s", colW, "> "+txt)
			}
			return t.newStyle().
				Bold(true).
				Foreground(t.BadgeText).
				Background(t.Primary).
				Width(colW).
				Padding(0, 1).
				Render(txt)
		}
		if t.NoColor {
			return fmt.Sprintf("%-*s", colW, "  "+txt)
		}
		return t.newStyle().
			Foreground(t.TextSecondary).
			Width(colW).
			Padding(0, 1).
			Render(txt)
	}

	row1 := lipgloss.JoinHorizontal(lipgloss.Top,
		renderModeCell(0, model.AllModes[0]), "  ",
		renderModeCell(1, model.AllModes[1]), "  ",
		renderModeCell(2, model.AllModes[2]),
	)
	row2 := lipgloss.JoinHorizontal(lipgloss.Top,
		renderModeCell(3, model.AllModes[3]), "  ",
		renderModeCell(4, model.AllModes[4]), "  ",
		renderModeCell(5, model.AllModes[5]),
	)

	if compact {
		return t.Card.Width(width - 2).Render(header + "\n" + row1 + "\n" + row2)
	}

	desc := t.Muted.Render("▸ " + Truncate(h.activeMode().Description(), innerW-2))
	return t.Card.Width(width - 2).Render(header + "\n" + row1 + "\n" + row2 + "\n" + desc)
}

func (h *homeState) renderSessionControls(t Theme, width int, compact bool) string {
	mode := h.activeMode()
	domLabel := h.activeDomainLabel()
	maxDomW := maxInt(18, width-44)
	if compact {
		maxDomW = maxInt(16, width-34)
	}
	domVal := Truncate(domLabel, maxDomW)

	domPart := t.Muted.Render("Domain: ") + t.Title.Render("◂ "+domVal+" ▸")
	if t.NoColor {
		domPart = "Domain: < " + domVal + " >"
	}

	qtyVal := h.effectiveCountLabel()
	qtyPart := t.Muted.Render("Length: ") + t.Body.Render("◂ "+qtyVal+" ▸")
	if t.NoColor {
		qtyPart = "Length: < " + qtyVal + " >"
	}

	timerLabel := "Off"
	if mode.IsTimedByDefault() {
		timerLabel = "On (Exam)"
	} else if h.timedOverride {
		timerLabel = "On"
	}
	if mode == model.ModeGist {
		timerLabel = "—"
	}
	timerPart := t.Muted.Render("Timer: ") + t.Body.Render(timerLabel)
	if !t.NoColor && (mode.IsTimedByDefault() || h.timedOverride) && mode != model.ModeGist {
		timerPart = t.Muted.Render("Timer: ") + t.WarningText.Render(timerLabel)
	}

	right := qtyPart + "   " + timerPart
	line := t.RenderTopBar(domPart, right, width-4)
	return t.Card.Width(width - 2).Render(line)
}
