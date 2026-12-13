package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"isc2prep/internal/engine"
	"isc2prep/internal/model"
)

type reviewFilter int

const (
	filterMissed reviewFilter = iota
	filterShaky               // Dangerous Misconceptions & Lucky Guesses
	filterFlagged
	filterCorrect
	filterAll
)

type diagnosticState struct {
	exam       *model.Exam
	store      *engine.Store
	report     model.SessionReport
	notice     string
	reviewMode bool // false = Diagnostic Summary, true = Interactive Review Workbench
	filter     reviewFilter
	reviewIdx  int
	filtered   []int // indices into report.Answers
	vp         viewport.Model
	width      int
	height     int
	noColor    bool
}

func newDiagnosticState(exam *model.Exam, store *engine.Store, report model.SessionReport, notice string, width, height int, noColor bool) diagnosticState {
	d := diagnosticState{
		exam:    exam,
		store:   store,
		report:  report,
		notice:  notice,
		filter:  filterMissed,
		width:   width,
		height:  height,
		noColor: noColor,
		vp:      viewport.New(maxInt(30, width-4), maxInt(8, height-6)),
	}
	// Smart default review filter so Workbench opens on actionable items right away.
	d.pickSmartInitialFilter()
	d.resize(width, height)
	return d
}

func (d *diagnosticState) pickSmartInitialFilter() {
	if len(d.indicesForFilter(filterMissed)) > 0 {
		d.setFilter(filterMissed)
		return
	}
	if len(d.indicesForFilter(filterShaky)) > 0 {
		d.setFilter(filterShaky)
		return
	}
	if len(d.indicesForFilter(filterFlagged)) > 0 {
		d.setFilter(filterFlagged)
		return
	}
	d.setFilter(filterAll)
}

func (d *diagnosticState) indicesForFilter(f reviewFilter) []int {
	var out []int
	for i, a := range d.report.Answers {
		switch f {
		case filterMissed:
			if a.Answered && !a.Correct {
				out = append(out, i)
			}
		case filterShaky:
			if a.Answered && (a.Outcome == model.OutcomeDangerousMisconception || a.Outcome == model.OutcomeLuckyGuess) {
				out = append(out, i)
			}
		case filterFlagged:
			if a.Flagged {
				out = append(out, i)
			}
		case filterCorrect:
			if a.Answered && a.Correct {
				out = append(out, i)
			}
		case filterAll:
			out = append(out, i)
		}
	}
	return out
}

func (d *diagnosticState) setFilter(f reviewFilter) {
	d.filter = f
	d.filtered = d.indicesForFilter(f)
	d.reviewIdx = 0
	d.rebuildViewport()
	d.vp.GotoTop()
}

func (d *diagnosticState) setReviewMode(on bool) {
	if d.reviewMode == on {
		return
	}
	d.reviewMode = on
	d.resize(d.width, d.height)
	d.vp.GotoTop()
}

func (d *diagnosticState) stepReview(delta int) {
	if len(d.filtered) == 0 {
		return
	}
	n := len(d.filtered)
	d.reviewIdx = (d.reviewIdx + delta + n) % n
	d.rebuildViewport()
	d.vp.GotoTop()
}

func (d *diagnosticState) toggleFlagCurrent() {
	if !d.reviewMode || len(d.filtered) == 0 || d.reviewIdx < 0 || d.reviewIdx >= len(d.filtered) {
		return
	}
	origIdx := d.filtered[d.reviewIdx]
	rec := &d.report.Answers[origIdx]
	rec.Flagged = !rec.Flagged
	if d.store != nil && d.exam != nil {
		_ = d.store.SetFlag(d.exam.ID, rec.Question, rec.Flagged)
	}
	// Refresh filtered slice if currently viewing Flagged filter.
	if d.filter == filterFlagged {
		d.filtered = d.indicesForFilter(filterFlagged)
		if d.reviewIdx >= len(d.filtered) && len(d.filtered) > 0 {
			d.reviewIdx = len(d.filtered) - 1
		}
	}
	d.rebuildViewport()
}

func (d *diagnosticState) resize(width, height int) {
	if width < 60 {
		width = 60
	}
	if height < 18 {
		height = 18
	}
	d.width = width
	d.height = height

	innerW := width - 2
	// Header(2) + Footer(2) = 4; Review Workbench adds Filter + Stepper bars (3 lines).
	overhead := 4
	if d.reviewMode {
		overhead += 3
	}
	d.vp.Width = innerW
	d.vp.Height = maxInt(6, height-overhead)
	d.rebuildViewport()
}

func (d *diagnosticState) updateViewport(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	d.vp, cmd = d.vp.Update(msg)
	return cmd
}

func (d *diagnosticState) rebuildViewport() {
	if d.exam == nil {
		d.vp.SetContent("No report data.")
		return
	}
	t := NewTheme(d.exam.ID, d.noColor)
	if d.reviewMode {
		d.vp.SetContent(d.buildReviewBody(t, d.vp.Width))
		return
	}
	d.vp.SetContent(d.buildSummaryBody(t, d.vp.Width))
}

func (d *diagnosticState) buildSummaryBody(t Theme, width int) string {
	r := d.report
	var b strings.Builder

	if strings.TrimSpace(d.notice) != "" {
		b.WriteString(t.CalloutWarn.Width(width - 2).Render(t.WarningText.Render("▲ ") + t.Body.Render(WrapText(d.notice, maxInt(20, width-6)))))
		b.WriteString("\n\n")
	}

	// 1. BIG HERO SCORE CARD
	cardInnerW := maxInt(24, width-6)
	heroStyle := t.CardActive
	if !t.NoColor {
		switch r.Verdict {
		case model.VerdictReady:
			heroStyle = t.Card.BorderForeground(t.Success)
		case model.VerdictBorderline:
			heroStyle = t.Card.BorderForeground(t.Warning)
		case model.VerdictNeedsWork:
			heroStyle = t.Card.BorderForeground(t.Error)
		}
	}

	scoreText := fmt.Sprintf("%d / %d", r.ScaledScore, r.MaxScore)
	if !t.NoColor {
		scoreCol := t.Primary
		switch r.Verdict {
		case model.VerdictReady:
			scoreCol = t.Success
		case model.VerdictBorderline:
			scoreCol = t.Warning
		case model.VerdictNeedsWork:
			scoreCol = t.Error
		}
		scoreText = t.newStyle().Bold(true).Foreground(scoreCol).Render(scoreText)
	}
	heroTopLeft := t.SectionHeading.Render("ISC2 SCALED SCORE") + "   " + scoreText + "   " + t.RenderReadinessBadge(r.Verdict)
	heroTopRight := t.Muted.Render(r.Mode.Label())
	heroTop := t.RenderTopBar(heroTopLeft, heroTopRight, cardInnerW)

	gaugeW := minInt(64, maxInt(24, cardInnerW-2))
	gauge := t.RenderScoreGauge(r.ScaledScore, r.PassingScore, r.MaxScore, gaugeW)

	statsLine := fmt.Sprintf("Raw Accuracy: %.1f%% (%d/%d)  ·  Avg Pace: %.1fs/Q  ·  Duration: %s",
		r.RawAccuracy, r.CorrectCount, r.AnsweredCount, r.AvgTimeSeconds, FormatDuration(r.Duration))

	heroLines := []string{
		heroTop,
		"",
		gauge,
		"",
		t.Muted.Render(Truncate(statsLine, cardInnerW)),
	}
	if r.IsCAT {
		catLine := fmt.Sprintf("Adaptive CAT Telemetry:  θ = %+.2f  (SE ±%.2f)  ·  %s",
			r.CATFinalTheta, r.CATFinalSE, r.CATStopReason)
		heroLines = append(heroLines, t.InfoText.Render(WrapText(catLine, cardInnerW)))
	}

	b.WriteString(heroStyle.Width(width - 2).Render(strings.Join(heroLines, "\n")))
	b.WriteString("\n\n")

	// 2. CONFIDENCE CALIBRATION QUADRANT
	b.WriteString(t.SectionHeading.Render("◈ CONFIDENCE CALIBRATION QUADRANT"))
	b.WriteString("\n")
	b.WriteString(d.renderCalibrationQuadrant(t, width))
	b.WriteString("\n")

	if strings.TrimSpace(r.RecommendedNext) != "" {
		nextHead := t.Title.Render("◆ RECOMMENDED NEXT STEP")
		if t.NoColor {
			nextHead = "[*] RECOMMENDED NEXT STEP"
		}
		b.WriteString(t.CalloutGist.Width(width - 2).Render(
			nextHead + "\n" + t.Body.Render(WrapText(r.RecommendedNext, maxInt(20, width-6))),
		))
		b.WriteString("\n\n")
	}

	// 3. DOMAIN-BY-DOMAIN PERFORMANCE BARS
	if len(r.Domains) > 0 {
		b.WriteString(t.SectionHeading.Render("◎ DOMAIN-BY-DOMAIN PERFORMANCE"))
		b.WriteString("\n")

		var domRows []string
		rowInnerW := maxInt(24, width-6)
		wide := rowInnerW >= 78

		for _, ds := range r.Domains {
			nameColW := 28
			barW := 18
			if !wide {
				nameColW = maxInt(16, rowInnerW-36)
				barW = 10
			}
			label := fmt.Sprintf("%s %s (%d%%)", ds.DomainCode, Truncate(ds.DomainName, nameColW-10), ds.WeightPercent)
			labelPad := fmt.Sprintf("%-*s", nameColW, Truncate(label, nameColW))

			bar := t.RenderAccuracyBar(ds.Accuracy, barW)
			scorePart := fmt.Sprintf("%2d/%-2d %5.1f%%", ds.Correct, ds.Total, ds.Accuracy)
			statusPart := t.RenderDomainStatus(ds.Status)
			if !wide && ds.Status == model.DomainWeak {
				statusPart = t.ErrorText.Render("✗ Weak")
			}

			row := t.Body.Render(labelPad) + " " + bar + " " + t.Muted.Render(scorePart) + "  " + statusPart
			if wide && ds.PointImpact >= 25 {
				impact := fmt.Sprintf(" (-%.0f pts)", ds.PointImpact)
				if lipgloss.Width(row)+len(impact) <= rowInnerW {
					row += t.Dim.Render(impact)
				}
			}
			domRows = append(domRows, row)
		}
		b.WriteString(t.Card.Width(width - 2).Render(strings.Join(domRows, "\n")))
		b.WriteString("\n\n")
	}

	// 4. QUICK ACTION LAUNCH STRIP
	weakCount := len(r.WeakQuestionIDs)
	drillText := fmt.Sprintf("[w] Drill My Missed & Shaky (%d items)", weakCount)
	if weakCount == 0 {
		drillText = "[w] Run Fresh Spaced-Repetition Drill"
	}
	otherText := "[r] Review Workbench  ·  [g] Domain & Gist Explorer"
	cta := t.Title.Render(drillText) + "  " + t.Dim.Render("·") + "  " + t.Muted.Render(otherText)
	if lipgloss.Width(cta) > cardInnerW {
		cta = t.Title.Render(Truncate(drillText, cardInnerW)) + "\n" + t.Muted.Render(Truncate(otherText, cardInnerW))
	}
	b.WriteString(t.CardAccent.Width(width - 2).Render(cta))

	return b.String()
}

func (d *diagnosticState) renderCalibrationQuadrant(t Theme, width int) string {
	cal := d.report.Calibration
	type tile struct {
		title  string
		count  int
		desc   string
		color  lipgloss.TerminalColor
		symbol string
	}
	tiles := []tile{
		{title: "MASTERED", count: cal.Mastered, desc: "Correct with confident recall", color: t.Success, symbol: "✓"},
		{title: "LUCKY GUESSES", count: cal.LuckyGuesses, desc: "Right on low certainty — reinforce", color: t.Warning, symbol: "▲"},
		{title: "DANGEROUS MISCONCEPTIONS", count: cal.DangerousMisconceptions, desc: "High-confidence misses — fix FIRST", color: t.Error, symbol: "!"},
		{title: "KNOWLEDGE GAPS", count: cal.KnowledgeGaps, desc: "Low/med certainty misses — study", color: t.Info, symbol: "◇"},
	}

	if width < 82 {
		// Compact stacked rows for narrow 80-col screens
		var rows []string
		for _, tl := range tiles {
			head := fmt.Sprintf("%s %-24s  %2d", tl.symbol, tl.title, tl.count)
			if !t.NoColor {
				head = t.newStyle().Bold(true).Foreground(tl.color).Render(head)
			}
			rows = append(rows, head+"  "+t.Dim.Render(Truncate(tl.desc, maxInt(14, width-38))))
		}
		return t.Card.Width(width - 2).Render(strings.Join(rows, "\n"))
	}

	gap := 2
	cardOuterW := (width - gap) / 2
	innerW := maxInt(20, cardOuterW-4)

	renderTile := func(tl tile) string {
		st := t.Card.Width(cardOuterW - 2)
		if !t.NoColor && tl.count > 0 {
			st = st.BorderForeground(tl.color)
		}
		left := fmt.Sprintf("%s %s", tl.symbol, tl.title)
		countStr := fmt.Sprintf("%d", tl.count)
		if !t.NoColor {
			left = t.newStyle().Bold(true).Foreground(tl.color).Render(left)
			countStr = t.newStyle().Bold(true).Foreground(tl.color).Render(countStr)
		}
		top := t.RenderTopBar(left, countStr, innerW)
		sub := t.Dim.Render(Truncate(tl.desc, innerW))
		return st.Render(top + "\n" + sub)
	}

	spacer := strings.Repeat(" ", gap)
	row1 := lipgloss.JoinHorizontal(lipgloss.Top, renderTile(tiles[0]), spacer, renderTile(tiles[1]))
	row2 := lipgloss.JoinHorizontal(lipgloss.Top, renderTile(tiles[2]), spacer, renderTile(tiles[3]))
	return row1 + "\n" + row2
}

func (d *diagnosticState) buildReviewBody(t Theme, width int) string {
	if len(d.filtered) == 0 {
		msg := "No questions match this filter — great work!\nPress [1]–[5] to switch review filter, or [d]/[Tab] to return to the Diagnostic Summary."
		return "\n" + t.Card.Width(width-2).Render(t.Muted.Render(WrapText(msg, maxInt(24, width-6))))
	}
	if d.reviewIdx < 0 || d.reviewIdx >= len(d.filtered) {
		d.reviewIdx = 0
	}
	rec := d.report.Answers[d.filtered[d.reviewIdx]]
	return renderDeepDiveContent(t, d.exam, rec, width, true)
}

func (d *diagnosticState) render() string {
	if d.exam == nil {
		return "No diagnostic report available."
	}
	t := NewTheme(d.exam.ID, d.noColor)
	innerW := d.width - 2

	// Header Bar
	tabSummary := t.Pill(t.MutedPill, "Diagnostic Summary")
	tabReview := t.Pill(t.MutedPill, "Review Workbench")
	if !d.reviewMode {
		tabSummary = t.Pill(t.ExamPill, "● Diagnostic Summary")
	} else {
		tabReview = t.Pill(t.ExamPill, "● Review Workbench")
	}
	leftHead := t.Pill(t.ExamPill, d.exam.Name) + " " + t.Pill(t.ModePill, "SESSION DEBRIEF")
	rightHead := tabSummary + " " + tabReview
	header := t.RenderTopBar(leftHead, rightHead, innerW) + "\n" + t.Divider(innerW)

	// Optional pinned Review Filter + Stepper bars
	subHeader := ""
	if d.reviewMode {
		subHeader = d.renderReviewToolbar(t, innerW) + "\n"
	}

	body := d.vp.View()

	scrollPct := fmt.Sprintf("%3.0f%%", d.vp.ScrollPercent()*100)
	var hints []keyHint
	if !d.reviewMode {
		hints = []keyHint{
			{Key: "r/Tab", Desc: "Review Workbench"},
			{Key: "w", Desc: "Drill Weak"},
			{Key: "n", Desc: "New Session"},
			{Key: "g", Desc: "Gist Explorer"},
			{Key: "↑↓", Desc: "Scroll " + scrollPct},
			{Key: "Esc", Desc: "Home"},
			{Key: "q", Desc: "Quit"},
		}
	} else {
		hints = []keyHint{
			{Key: "1-5", Desc: "Filter"},
			{Key: "←→/np", Desc: "Item"},
			{Key: "↑↓", Desc: "Scroll " + scrollPct},
			{Key: "f", Desc: "Flag"},
			{Key: "w", Desc: "Drill Weak"},
			{Key: "d/Tab", Desc: "Summary"},
			{Key: "Esc", Desc: "Home"},
		}
	}
	footer := t.RenderFooter(hints, innerW)

	view := header + "\n" + subHeader + body + "\n" + footer
	return t.newStyle().Padding(0, 1).Render(view)
}

func (d *diagnosticState) renderReviewToolbar(t Theme, width int) string {
	type fSpec struct {
		f     reviewFilter
		key   string
		label string
	}
	specs := []fSpec{
		{filterMissed, "1", "Missed"},
		{filterShaky, "2", "Misconceptions & Lucky"},
		{filterFlagged, "3", "Flagged"},
		{filterCorrect, "4", "Correct"},
		{filterAll, "5", "All"},
	}
	if width < 96 {
		specs[1].label = "Shaky"
	}

	var pills []string
	for _, sp := range specs {
		cnt := len(d.indicesForFilter(sp.f))
		txt := fmt.Sprintf("[%s] %s (%d)", sp.key, sp.label, cnt)
		if d.filter == sp.f {
			pills = append(pills, t.Pill(t.ExamPill, txt))
		} else {
			pills = append(pills, t.Pill(t.MutedPill, txt))
		}
	}
	row1 := Truncate(strings.Join(pills, " "), width)

	// Stepper line
	var stepLeft string
	if len(d.filtered) == 0 {
		stepLeft = t.Muted.Render("0 items in selected filter")
	} else {
		origIdx := d.filtered[d.reviewIdx]
		rec := d.report.Answers[origIdx]
		domName := fmt.Sprintf("D%d", rec.Question.DomainID)
		if dm, ok := d.exam.DomainByID(rec.Question.DomainID); ok {
			domName = fmt.Sprintf("%s • %s (%d%%)", dm.Code, Truncate(dm.Name, maxInt(16, width-56)), dm.WeightPercent)
		}
		stepLeft = t.Title.Render(fmt.Sprintf("Item %d / %d", d.reviewIdx+1, len(d.filtered))) +
			t.Dim.Render(fmt.Sprintf("  ·  Q%d (%s)  ·  ", origIdx+1, rec.Question.ID)) +
			t.Muted.Render(domName)
	}
	stepRight := t.Dim.Render("◂ [p] Prev  ·  [n] Next ▸")
	row2 := t.RenderTopBar(stepLeft, stepRight, width)

	return row1 + "\n" + row2 + "\n" + t.Divider(width)
}
