package tui

import (
	"errors"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"isc2prep/internal/engine"
	"isc2prep/internal/model"
)

type runnerState struct {
	session      *engine.Session
	cursor       int  // highlighted option 0..3
	showingFeed  bool // true when showing Immediate Deep-Dive feedback
	hintOpen     bool
	navOpen      bool
	navCursor    int
	confirmExit  bool
	toast        string
	toastIsError bool
	optStartLine [4]int
	optEndLine   [4]int
	vp           viewport.Model
	width        int
	height       int
	noColor      bool
}

func newRunnerState(sess *engine.Session, width, height int, noColor bool) runnerState {
	r := runnerState{
		session: sess,
		cursor:  0,
		width:   width,
		height:  height,
		noColor: noColor,
		vp:      viewport.New(maxInt(30, width-4), maxInt(8, height-7)),
	}
	r.syncCursorFromRecord()
	r.resize(width, height)
	return r
}

func (r *runnerState) syncCursorFromRecord() {
	if r.session == nil {
		return
	}
	rec, ok := r.session.CurrentRecord()
	if !ok {
		return
	}
	if rec.Answered && rec.Selected >= 0 && rec.Selected < 4 {
		r.cursor = rec.Selected
	} else {
		r.cursor = 0
		for i := 0; i < 4; i++ {
			if !rec.Eliminated[i] {
				r.cursor = i
				break
			}
		}
	}
	r.hintOpen = rec.HintUsed
	r.toast = ""
	r.toastIsError = false
	r.confirmExit = false
}

func (r *runnerState) resize(width, height int) {
	if width < 60 {
		width = 60
	}
	if height < 18 {
		height = 18
	}
	r.width = width
	r.height = height

	innerW := width - 2
	// Top HUD (3 lines) + Footer (2 lines) + optional Toast (1 line)
	hudH := 3
	footerH := 2
	toastH := 0
	if r.toast != "" || r.confirmExit {
		toastH = 1
	}
	vpH := maxInt(6, height-hudH-footerH-toastH)
	r.vp.Width = innerW
	r.vp.Height = vpH
	r.rebuildViewport()
	if !r.showingFeed && !r.navOpen {
		r.ensureCursorVisible()
	}
}

func (r *runnerState) ensureCursorVisible() {
	if r.cursor < 0 || r.cursor >= 4 {
		return
	}
	start := r.optStartLine[r.cursor]
	end := r.optEndLine[r.cursor]
	if end < start {
		return
	}
	// If Option A and the full stem above it fit in one screen, reset to top so stem stays visible.
	if r.cursor == 0 && end < r.vp.Height {
		r.vp.SetYOffset(0)
		return
	}
	if end >= r.vp.YOffset+r.vp.Height {
		r.vp.SetYOffset(end - r.vp.Height + 1)
	}
	if start < r.vp.YOffset {
		r.vp.SetYOffset(start)
	}
}

func (r *runnerState) updateViewport(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	r.vp, cmd = r.vp.Update(msg)
	return cmd
}

func (r *runnerState) setToast(msg string, isErr bool) {
	hadToast := r.toast != "" || r.confirmExit
	r.toast = msg
	r.toastIsError = isErr
	hasToast := r.toast != "" || r.confirmExit
	if hadToast != hasToast {
		r.resize(r.width, r.height)
	}
}

func (r *runnerState) clearToast() {
	r.setToast("", false)
}

func (r *runnerState) moveCursor(delta int) {
	r.cursor = (r.cursor + delta + 4) % 4
	r.clearToast()
	r.rebuildViewport()
	r.ensureCursorVisible()
}

func (r *runnerState) selectOption(idx int) {
	if idx < 0 || idx >= 4 {
		return
	}
	r.cursor = idx
	r.clearToast()
	r.rebuildViewport()
	r.ensureCursorVisible()
}

func (r *runnerState) toggleEliminate(idx int) {
	if r.session == nil || r.showingFeed {
		return
	}
	struck := r.session.ToggleEliminate(idx)
	letter := model.OptionLetter(idx)
	if struck {
		r.setToast(fmt.Sprintf("Struck out option %s (press 'x' or Shift+%s to restore)", letter, letter), false)
	} else {
		r.setToast(fmt.Sprintf("Restored option %s", letter), false)
	}
	r.rebuildViewport()
	r.ensureCursorVisible()
}

func (r *runnerState) cycleConfidence() {
	if r.session == nil || r.showingFeed {
		return
	}
	conf := r.session.CycleConfidence()
	r.setToast(fmt.Sprintf("Confidence tagged: %s", conf.Label()), false)
	r.rebuildViewport()
	r.ensureCursorVisible()
}

func (r *runnerState) toggleFlag() {
	if r.session == nil {
		return
	}
	flagged := r.session.ToggleFlag()
	if flagged {
		r.setToast("⚑ Question flagged for review", false)
	} else {
		r.setToast("Removed review flag", false)
	}
	r.rebuildViewport()
	if !r.showingFeed && !r.navOpen {
		r.ensureCursorVisible()
	}
}

func (r *runnerState) toggleHint() {
	if r.session == nil || r.showingFeed {
		return
	}
	if !r.session.Mode().AllowsHints() {
		r.setToast("Hints are disabled during timed Exam & CAT simulations", true)
		return
	}
	r.hintOpen = !r.hintOpen
	if r.hintOpen {
		r.session.MarkHintUsed()
		r.clearToast()
	}
	r.rebuildViewport()
	r.ensureCursorVisible()
}

// submitCurrent attempts to submit the highlighted option.
// Returns (finishedSession, errorMsg).
func (r *runnerState) submitCurrent() (bool, error) {
	if r.session == nil {
		return false, nil
	}
	_, err := r.session.SubmitAnswer(r.cursor)
	if err != nil {
		if errors.Is(err, engine.ErrOptionEliminated) {
			letter := model.OptionLetter(r.cursor)
			r.setToast(fmt.Sprintf("Option %s is struck out — press 'x' to restore or choose another option", letter), true)
			return false, nil
		}
		r.setToast(err.Error(), true)
		return false, err
	}

	r.clearToast()
	if r.session.Mode().ShowsImmediateFeedback() {
		r.showingFeed = true
		r.rebuildViewport()
		r.vp.GotoTop()
		return false, nil
	}

	// Exam or CAT mode: no immediate peeking. Advance immediately or finish.
	if r.session.Mode() == model.ModeCAT {
		if r.session.Next() {
			r.syncCursorFromRecord()
			r.rebuildViewport()
			r.vp.GotoTop()
			return false, nil
		}
		return true, nil
	}

	// Standard Exam mode: advance to next unanswered or next item; if all answered and on last item, finish.
	if r.session.Next() {
		r.syncCursorFromRecord()
		r.rebuildViewport()
		r.vp.GotoTop()
		return false, nil
	}
	if r.session.IsComplete() {
		return true, nil
	}
	// On last item with skipped items remaining: open navigator so user can finish or revisit.
	r.navOpen = true
	r.navCursor = r.session.CurrentIndex()
	r.setToast("Reached final question — review skipped items or press [F] to finish & score", false)
	r.rebuildViewport()
	return false, nil
}

// advanceFromFeedback moves to the next question after Deep-Dive feedback.
// Returns true if the session is now finished and should transition to diagnostics.
func (r *runnerState) advanceFromFeedback() bool {
	if r.session == nil {
		return true
	}
	r.showingFeed = false
	r.clearToast()
	if r.session.Next() {
		r.syncCursorFromRecord()
		r.rebuildViewport()
		r.vp.GotoTop()
		return false
	}
	return true
}

func (r *runnerState) rebuildViewport() {
	if r.session == nil {
		r.vp.SetContent("")
		return
	}
	t := NewTheme(r.session.Exam().ID, r.noColor)
	if r.navOpen {
		r.vp.SetContent(r.buildNavigatorContent(t, r.vp.Width))
		return
	}
	rec, ok := r.session.CurrentRecord()
	if !ok {
		r.vp.SetContent("No question active.")
		return
	}
	if r.showingFeed {
		r.vp.SetContent(renderDeepDiveContent(t, r.session.Exam(), *rec, r.vp.Width, true))
		return
	}
	r.vp.SetContent(r.buildQuestionContent(t, *rec, r.vp.Width))
}

func (r *runnerState) buildQuestionContent(t Theme, rec model.AnswerRecord, width int) string {
	q := rec.Question
	var b strings.Builder

	// Scenario stem card
	cardInnerW := maxInt(24, width-6)
	typeTag := ""
	if strings.TrimSpace(q.ScenarioType) != "" {
		typeTag = strings.ToUpper(q.ScenarioType)
	}
	stemHeader := ""
	if typeTag != "" {
		left := t.Muted.Render("SCENARIO")
		if q.ObjectiveRef != "" {
			left = t.Muted.Render("SCENARIO  ·  OBJ " + q.ObjectiveRef)
		}
		right := t.Dim.Render(typeTag)
		stemHeader = t.RenderTopBar(left, right, cardInnerW) + "\n\n"
	}
	wrappedStem := WrapText(q.Stem, cardInnerW)
	stemCard := t.CardActive.Width(width - 2).Render(stemHeader + t.Body.Render(wrappedStem))
	b.WriteString(stemCard)
	b.WriteString("\n\n")

	// Optional Mindset Hint Callout
	if r.hintOpen && strings.TrimSpace(q.Hint) != "" {
		hintHead := t.SectionHeading.Render("◆ ISC2 MINDSET HINT")
		if t.NoColor {
			hintHead = "[*] ISC2 MINDSET HINT"
		}
		hintBody := WrapText(q.Hint, maxInt(20, width-6))
		b.WriteString(t.CalloutMind.Width(width - 2).Render(hintHead + "\n" + t.Body.Render(hintBody)))
		b.WriteString("\n\n")
	}

	// Options A..D
	r.optStartLine = [4]int{}
	r.optEndLine = [4]int{}
	optWrapW := maxInt(20, width-11)
	for i, opt := range q.Options {
		startLine := strings.Count(b.String(), "\n")
		letter := model.OptionLetter(i)
		focused := i == r.cursor
		eliminated := i < 4 && rec.Eliminated[i]
		savedPick := rec.Answered && rec.Selected == i

		prefix := "  "
		if focused {
			prefix = t.Title.Render("▸ ")
			if t.NoColor {
				prefix = "> "
			}
		}

		// Letter keycap
		var keyBadge string
		switch {
		case eliminated:
			if t.NoColor {
				keyBadge = fmt.Sprintf("[x %s]", letter)
			} else {
				keyBadge = t.newStyle().Foreground(t.TextDim).Render(fmt.Sprintf(" × %s ", letter))
			}
		case focused:
			if t.NoColor {
				keyBadge = fmt.Sprintf("[%s]", letter)
			} else {
				keyBadge = t.newStyle().Bold(true).Foreground(t.BadgeText).Background(t.Primary).Render(fmt.Sprintf(" %s ", letter))
			}
		default:
			if t.NoColor {
				keyBadge = fmt.Sprintf("(%s)", letter)
			} else {
				keyBadge = t.newStyle().Bold(true).Foreground(t.TextSecondary).Background(lipgloss.Color("#1E293B")).Render(fmt.Sprintf(" %s ", letter))
			}
		}

		// Append tag if eliminated or already saved (exam revisit)
		displayText := opt
		if eliminated {
			displayText += "  [STRUCK]"
		} else if savedPick {
			displayText += "  [SAVED]"
		}

		wrappedOpt := WrapText(displayText, optWrapW)
		optLines := strings.Split(wrappedOpt, "\n")

		// Style each line appropriately
		indent := strings.Repeat(" ", lipgloss.Width(prefix)+lipgloss.Width(keyBadge)+2)
		var renderedLines []string
		for li, ln := range optLines {
			var styledLn string
			switch {
			case eliminated:
				if t.NoColor {
					styledLn = "~ " + ln
				} else {
					styledLn = t.newStyle().Foreground(t.TextDim).Strikethrough(true).Render(ln)
				}
			case focused:
				if t.NoColor {
					styledLn = ln
				} else {
					styledLn = t.newStyle().Bold(true).Foreground(t.TextPrimary).Render(ln)
				}
			default:
				if t.NoColor {
					styledLn = ln
				} else {
					styledLn = t.newStyle().Foreground(t.TextSecondary).Render(ln)
				}
			}
			if li == 0 {
				renderedLines = append(renderedLines, prefix+keyBadge+"  "+styledLn)
			} else {
				renderedLines = append(renderedLines, indent+styledLn)
			}
		}

		rowStr := strings.Join(renderedLines, "\n")
		if focused && !t.NoColor {
			leftBar := lipgloss.Border{Left: "┃"}
			rowStr = t.newStyle().
				Border(leftBar, false, false, false, true).
				BorderForeground(t.Primary).
				PaddingLeft(1).
				Render(rowStr)
		} else {
			// Align unfocused options seamlessly with the 2-char left bar + padding of focused option.
			if !t.NoColor {
				var padded []string
				for _, rl := range strings.Split(rowStr, "\n") {
					padded = append(padded, "  "+rl)
				}
				rowStr = strings.Join(padded, "\n")
			}
		}

		b.WriteString(rowStr)
		endLine := startLine + strings.Count(rowStr, "\n")
		if i < 4 {
			r.optStartLine[i] = startLine
			r.optEndLine[i] = endLine
		}
		if i < len(q.Options)-1 {
			b.WriteString("\n\n")
		}
	}

	return b.String()
}

// renderDeepDiveContent renders the full Immediate Deep-Dive / "The Gist" & Option-by-Option Autopsy view.
// Reused by both Study/Drill immediate feedback and the Post-Session Review Workbench!
func renderDeepDiveContent(t Theme, exam *model.Exam, rec model.AnswerRecord, width int, showStem bool) string {
	q := rec.Question
	var b strings.Builder
	cardInnerW := maxInt(24, width-6)

	// 1. Verdict Banner Card
	var verdictPill string
	var cardStyle lipgloss.Style
	if !rec.Answered {
		verdictPill = t.Pill(t.MutedPill, "· UNANSWERED")
		cardStyle = t.Card
	} else if rec.Correct {
		verdictPill = t.Pill(t.SuccessBadge, "✓ CORRECT")
		cardStyle = t.Card.BorderForeground(t.Success)
		if t.NoColor {
			cardStyle = t.Card
		}
	} else {
		verdictPill = t.Pill(t.ErrorBadge, "✗ INCORRECT")
		cardStyle = t.Card.BorderForeground(t.Error)
		if t.NoColor {
			cardStyle = t.Card
		}
	}

	outcomePill := ""
	if rec.Answered {
		outcomePill = "  " + t.RenderOutcomeBadge(rec.Outcome)
	}
	flagTag := ""
	if rec.Flagged {
		flagTag = "  " + t.Pill(t.FlagPill, "⚑ FLAGGED")
	}

	yourPick := "—"
	if rec.Answered && rec.Selected >= 0 {
		yourPick = model.OptionLetter(rec.Selected)
	}
	correctLetter := model.OptionLetter(q.Correct)
	metaLine := fmt.Sprintf("Your Pick: %s  ·  Correct: %s  ·  Confidence: %s  ·  Time: %.0fs",
		yourPick, correctLetter, rec.Confidence.Label(), rec.TimeSpent.Seconds())

	bannerTop := verdictPill + outcomePill + flagTag
	bannerBody := bannerTop + "\n" + t.Muted.Render(Truncate(metaLine, cardInnerW))
	b.WriteString(cardStyle.Width(width - 2).Render(bannerBody))
	b.WriteString("\n\n")

	// 2. Optional Scenario Stem recap
	if showStem {
		domLabel := fmt.Sprintf("D%d", q.DomainID)
		if d, ok := exam.DomainByID(q.DomainID); ok {
			domLabel = fmt.Sprintf("%s • %s (%d%%)", d.Code, d.Name, d.WeightPercent)
		}
		b.WriteString(t.Muted.Render("SCENARIO  ·  "+domLabel) + "\n")
		b.WriteString(t.Body.Render(WrapText(q.Stem, maxInt(24, width-2))))
		b.WriteString("\n\n")
	}

	// 3. THE GIST highlighted box
	gistHead := t.Title.Render("◆ THE GIST — EXAM-DAY TAKEAWAY")
	if t.NoColor {
		gistHead = "[*] THE GIST — EXAM-DAY TAKEAWAY"
	}
	gistBox := t.CalloutGist.Width(width - 2).Render(
		gistHead + "\n" + t.Body.Render(WrapText(q.Gist, maxInt(20, width-6))),
	)
	b.WriteString(gistBox)
	b.WriteString("\n\n")

	// 4. ISC2 MINDSET callout box
	if strings.TrimSpace(q.Mindset) != "" {
		mindHead := t.SectionHeading.Render("◈ ISC2 MINDSET")
		if t.NoColor {
			mindHead = "[>] ISC2 MINDSET"
		}
		mindBox := t.CalloutMind.Width(width - 2).Render(
			mindHead + "\n" + t.Body.Render(WrapText(q.Mindset, maxInt(20, width-6))),
		)
		b.WriteString(mindBox)
		b.WriteString("\n\n")
	}

	// 5. Explanation
	if strings.TrimSpace(q.Explanation) != "" {
		b.WriteString(t.SectionHeading.Render("EXPLANATION") + "\n")
		b.WriteString(t.Body.Render(WrapText(q.Explanation, maxInt(20, width-2))))
		b.WriteString("\n\n")
	}

	// 6. OPTION-BY-OPTION AUTOPSY
	b.WriteString(t.SectionHeading.Render("◎ OPTION-BY-OPTION AUTOPSY") + "\n")
	b.WriteString(t.Divider(width - 2))
	b.WriteString("\n")
	autopsyWrapW := maxInt(20, width-8)
	for i, opt := range q.Options {
		letter := model.OptionLetter(i)
		isCorrect := i == q.Correct
		isUserPick := rec.Answered && i == rec.Selected

		var marker string
		var tags string
		switch {
		case isCorrect && isUserPick:
			marker = t.SuccessText.Render("✓ " + letter + ".")
			tags = " " + t.Pill(t.SuccessBadge, "← YOUR PICK ✓ CORRECT")
		case isCorrect:
			marker = t.SuccessText.Render("✓ " + letter + ".")
			tags = " " + t.Pill(t.SuccessBadge, "← CORRECT")
		case isUserPick:
			marker = t.ErrorText.Render("✗ " + letter + ".")
			tags = " " + t.Pill(t.ErrorBadge, "← YOUR PICK")
		default:
			marker = t.Dim.Render("✗ " + letter + ".")
		}

		optWrapped := WrapText(opt, maxInt(20, width-12))
		optLines := strings.Split(optWrapped, "\n")
		tagPlaced := tags == ""
		for li, ln := range optLines {
			var lineStr string
			if li == 0 {
				textStyled := t.Body.Render(ln)
				if !isCorrect && !isUserPick {
					textStyled = t.Muted.Render(ln)
				}
				lineStr = "  " + marker + " " + textStyled
			} else {
				lineStr = "       " + t.Muted.Render(ln)
			}
			if !tagPlaced && li == len(optLines)-1 && lipgloss.Width(lineStr)+lipgloss.Width(tags) <= width-2 {
				lineStr += tags
				tagPlaced = true
			}
			b.WriteString(lineStr + "\n")
		}
		if !tagPlaced {
			b.WriteString("       " + strings.TrimSpace(tags) + "\n")
		}

		if i < len(q.OptionRationales) && strings.TrimSpace(q.OptionRationales[i]) != "" {
			ratWrapped := WrapText(q.OptionRationales[i], autopsyWrapW)
			for _, rl := range strings.Split(ratWrapped, "\n") {
				if isCorrect {
					b.WriteString("       " + t.Body.Render(rl) + "\n")
				} else {
					b.WriteString("       " + t.Dim.Render(rl) + "\n")
				}
			}
		}
		if i < len(q.Options)-1 {
			b.WriteString("\n")
		}
	}

	// 7. OFFICIAL SOURCE
	b.WriteString("\n")
	srcParts := []string{}
	if strings.TrimSpace(q.SourceRef) != "" {
		srcParts = append(srcParts, q.SourceRef)
	}
	if strings.TrimSpace(q.ObjectiveRef) != "" {
		srcParts = append(srcParts, "Objective "+q.ObjectiveRef)
	}
	srcText := strings.Join(srcParts, "  ·  ")
	if srcText == "" {
		srcText = exam.Name + " Official Exam Outline"
	}
	tagStr := ""
	if len(q.Tags) > 0 {
		var tags []string
		for _, tg := range q.Tags {
			tags = append(tags, "#"+tg)
		}
		tagStr = "\n" + t.Dim.Render("Tags: "+strings.Join(tags, " "))
	}
	srcHead := t.InfoText.Render("§ OFFICIAL SOURCE")
	if t.NoColor {
		srcHead = "[S] OFFICIAL SOURCE"
	}
	srcBox := t.CalloutInfo.Width(width - 2).Render(
		srcHead + "\n" + t.Muted.Render(WrapText(srcText, maxInt(20, width-6))) + tagStr,
	)
	b.WriteString(srcBox)

	return b.String()
}

func (r *runnerState) buildNavigatorContent(t Theme, width int) string {
	recs := r.session.Records()
	answered := r.session.AnsweredCount()
	flagged := 0
	for _, rec := range recs {
		if rec.Flagged {
			flagged++
		}
	}
	unanswered := len(recs) - answered

	var b strings.Builder
	b.WriteString(t.Title.Render("◎ EXAM QUESTION NAVIGATOR") + "\n")
	b.WriteString(t.Muted.Render(fmt.Sprintf("Answered: %d/%d  ·  Flagged: %d  ·  Unanswered: %d", answered, len(recs), flagged, unanswered)))
	b.WriteString("\n" + t.Divider(width-2) + "\n\n")

	cols := 5
	if width >= 100 {
		cols = 8
	}
	cellW := maxInt(10, (width-6)/cols)

	for i, rec := range recs {
		status := "·"
		if rec.Answered && rec.Flagged {
			status = "✓⚑"
		} else if rec.Answered {
			status = "✓"
		} else if rec.Flagged {
			status = "⚑"
		}
		label := fmt.Sprintf("Q%-2d %s", i+1, status)

		var cell string
		if i == r.navCursor {
			if t.NoColor {
				cell = fmt.Sprintf("[>%-*s]", cellW-3, label)
			} else {
				cell = t.newStyle().Bold(true).Foreground(t.BadgeText).Background(t.Primary).Width(cellW).Padding(0, 1).Render("▸ " + label)
			}
		} else if rec.Flagged {
			if t.NoColor {
				cell = fmt.Sprintf(" %-*s ", cellW-2, label)
			} else {
				cell = t.newStyle().Foreground(t.Warning).Width(cellW).Padding(0, 1).Render("  " + label)
			}
		} else if rec.Answered {
			if t.NoColor {
				cell = fmt.Sprintf(" %-*s ", cellW-2, label)
			} else {
				cell = t.newStyle().Foreground(t.Success).Width(cellW).Padding(0, 1).Render("  " + label)
			}
		} else {
			if t.NoColor {
				cell = fmt.Sprintf(" %-*s ", cellW-2, label)
			} else {
				cell = t.newStyle().Foreground(t.TextMuted).Width(cellW).Padding(0, 1).Render("  " + label)
			}
		}

		b.WriteString(cell)
		if (i+1)%cols == 0 || i == len(recs)-1 {
			b.WriteString("\n")
		}
	}

	b.WriteString("\n")
	b.WriteString(t.CalloutInfo.Width(width - 2).Render(
		t.Body.Render("Use arrows to choose a question and press [Enter] to jump directly.\nPress [F] at any time to finish and score the exam, or [v]/[Esc] to return."),
	))
	return b.String()
}

func (r *runnerState) render() string {
	if r.session == nil {
		return "No active session."
	}
	t := NewTheme(r.session.Exam().ID, r.noColor)
	innerW := r.width - 2

	// Top HUD (Row 1 + Row 2 + Divider)
	hud := r.renderHUD(t, innerW)

	// Main viewport
	body := r.vp.View()

	// Optional inline toast / exit confirm bar
	toastLine := ""
	if r.confirmExit {
		msg := "Exit session?  [Esc] Confirm Home  ·  [F] Finish & Score Now  ·  [Enter] Resume"
		if t.NoColor {
			toastLine = "\n[!] " + msg
		} else {
			toastLine = "\n" + t.WarningText.Render("▲ "+msg)
		}
	} else if r.toast != "" {
		if t.NoColor {
			toastLine = "\n> " + Truncate(r.toast, innerW-2)
		} else if r.toastIsError {
			toastLine = "\n" + t.ErrorText.Render("▲ "+Truncate(r.toast, innerW-2))
		} else {
			toastLine = "\n" + t.InfoText.Render("◆ "+Truncate(r.toast, innerW-2))
		}
	}

	// Footer
	footer := t.RenderFooter(r.footerHints(), innerW)

	view := hud + "\n" + body + toastLine + "\n" + footer
	return lipgloss.NewStyle().Padding(0, 1).Render(view)
}

func (r *runnerState) renderHUD(t Theme, width int) string {
	exam := r.session.Exam()
	mode := r.session.Mode()

	qIdx := r.session.CurrentIndex() + 1
	qTotal := r.session.TotalTarget()
	if qTotal < qIdx {
		qTotal = qIdx
	}

	// Row 1 Left: Exam pill + Mode badge + Q x/N + progress bar
	examPill := t.Pill(t.ExamPill, exam.Name)
	modeLabel := strings.ToUpper(string(mode))
	switch mode {
	case model.ModeStudy:
		modeLabel = "STUDY"
	case model.ModeExam:
		modeLabel = "EXAM SIM"
	case model.ModeCAT:
		modeLabel = "ADAPTIVE CAT"
	case model.ModeDrill:
		modeLabel = "SR DRILL"
	case model.ModeReview:
		modeLabel = "REVIEW"
	}
	modePill := t.Pill(t.ModePill, modeLabel)
	qCounter := t.Body.Render(fmt.Sprintf("Q %d/%d", qIdx, qTotal))

	pct := float64(r.session.AnsweredCount()) / float64(maxInt(1, qTotal))
	if r.showingFeed {
		pct = float64(qIdx) / float64(maxInt(1, qTotal))
	}
	barW := 14
	if width < 95 {
		barW = 8
	}
	progBar := t.RenderProgressBar(pct, barW)
	row1Left := examPill + " " + modePill + "  " + qCounter + " " + progBar

	// Row 1 Right: CAT telemetry + Timer + Flagged
	var rightParts []string
	if mode == model.ModeCAT {
		st := r.session.CATStatus()
		catStr := fmt.Sprintf("θ %+.2f ±%.2f", st.Theta, st.SE)
		if st.ItemsAnswered > 0 {
			catStr += fmt.Sprintf(" · Est %d", st.EstimatedScore)
		}
		if t.NoColor {
			rightParts = append(rightParts, "["+catStr+"]")
		} else {
			rightParts = append(rightParts, t.newStyle().Bold(true).Foreground(t.Secondary).Render(catStr))
		}
	}
	if r.session.IsTimed() {
		rem := r.session.RemainingTime()
		clockStr := "◷ " + FormatDuration(rem)
		if t.NoColor {
			clockStr = "T-" + FormatDuration(rem)
		} else if rem < 60_000_000_000 { // < 1 min
			clockStr = t.ErrorText.Render(clockStr)
		} else if rem < 300_000_000_000 { // < 5 min
			clockStr = t.WarningText.Render(clockStr)
		} else {
			clockStr = t.Body.Render(clockStr)
		}
		rightParts = append(rightParts, clockStr)
	}
	if rec, ok := r.session.CurrentRecord(); ok && rec.Flagged {
		rightParts = append(rightParts, t.Pill(t.FlagPill, "⚑ FLAGGED"))
	}
	row1Right := strings.Join(rightParts, "  ")
	row1 := t.RenderTopBar(row1Left, row1Right, width)

	// Row 2: Domain tag + Difficulty pips | Confidence pill
	row2Left := ""
	row2Right := ""
	if rec, ok := r.session.CurrentRecord(); ok {
		q := rec.Question
		domText := fmt.Sprintf("D%d", q.DomainID)
		if d, found := exam.DomainByID(q.DomainID); found {
			maxDomName := maxInt(16, width-56)
			domText = fmt.Sprintf("%s • %s • %d%%", d.Code, Truncate(d.Name, maxDomName), d.WeightPercent)
		}
		diffPips := t.RenderDifficultyPips(q.Difficulty)
		row2Left = t.Muted.Render(domText) + "   " + t.Dim.Render("Diff ") + diffPips

		if !r.showingFeed {
			row2Right = t.Dim.Render("Conf: ") + t.RenderConfidencePill(rec.Confidence)
			if r.vp.TotalLineCount() > r.vp.Height {
				pctScroll := fmt.Sprintf("  ↕ %3.0f%%", r.vp.ScrollPercent()*100)
				row2Right += t.Dim.Render(pctScroll)
			}
		} else {
			pctScroll := fmt.Sprintf("%3.0f%%", r.vp.ScrollPercent()*100)
			row2Right = t.Dim.Render("Deep-Dive  ↕ " + pctScroll)
		}
	}
	row2 := t.RenderTopBar(row2Left, row2Right, width)

	return row1 + "\n" + row2 + "\n" + t.Divider(width)
}

func (r *runnerState) footerHints() []keyHint {
	if r.navOpen {
		return []keyHint{
			{Key: "←↑↓→", Desc: "Move"},
			{Key: "Enter", Desc: "Jump"},
			{Key: "F", Desc: "Finish & Score"},
			{Key: "v/Esc", Desc: "Close Grid"},
		}
	}
	if r.showingFeed {
		nextLabel := "Next Q"
		if r.session.CurrentIndex()+1 >= r.session.TotalTarget() {
			nextLabel = "View Report"
		}
		return []keyHint{
			{Key: "Enter/n", Desc: nextLabel},
			{Key: "↑↓", Desc: "Scroll"},
			{Key: "f", Desc: "Flag"},
			{Key: "?", Desc: "Help"},
			{Key: "Esc", Desc: "Home"},
		}
	}

	hints := []keyHint{
		{Key: "↑↓/a-d", Desc: "Select"},
		{Key: "Enter", Desc: "Submit"},
		{Key: "x", Desc: "Strike"},
		{Key: "c", Desc: "Confidence"},
		{Key: "f", Desc: "Flag"},
	}
	if r.session.Mode().AllowsHints() {
		hints = append(hints, keyHint{Key: "h", Desc: "Hint"})
	}
	if r.session.Mode().AllowsNavigation() {
		hints = append(hints,
			keyHint{Key: "n/p", Desc: "Skip"},
			keyHint{Key: "v", Desc: "Grid"},
			keyHint{Key: "F", Desc: "Finish"},
		)
	}
	hints = append(hints, keyHint{Key: "?", Desc: "Help"}, keyHint{Key: "Esc", Desc: "Exit"})
	return hints
}
