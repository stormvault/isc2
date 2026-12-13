package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"isc2prep/internal/engine"
	"isc2prep/internal/model"
)

type gistState struct {
	exam       *model.Exam
	store      *engine.Store
	summary    model.ExamSummary
	domainIdx  int
	showEthics bool
	vp         viewport.Model
	width      int
	height     int
	noColor    bool
}

func newGistState(exam *model.Exam, store *engine.Store, domainFilter int, width, height int, noColor bool) gistState {
	domIdx := 0
	if exam != nil && domainFilter > 0 {
		for i, d := range exam.Domains {
			if d.ID == domainFilter {
				domIdx = i
				break
			}
		}
	}
	g := gistState{
		exam:      exam,
		store:     store,
		domainIdx: domIdx,
		width:     width,
		height:    height,
		noColor:   noColor,
		vp:        viewport.New(maxInt(30, width-42), maxInt(8, height-6)),
	}
	g.refreshSummary()
	g.resize(width, height)
	return g
}

func (g *gistState) refreshSummary() {
	if g.exam == nil {
		return
	}
	g.summary = g.store.ExamSummary(g.exam, time.Now().UTC())
}

func (g *gistState) activeDomain() (model.Domain, bool) {
	if g.exam == nil || len(g.exam.Domains) == 0 {
		return model.Domain{}, false
	}
	if g.domainIdx < 0 || g.domainIdx >= len(g.exam.Domains) {
		g.domainIdx = 0
	}
	return g.exam.Domains[g.domainIdx], true
}

func (g *gistState) activeDomainID() int {
	if d, ok := g.activeDomain(); ok {
		return d.ID
	}
	return 0
}

func (g *gistState) selectDomain(idx int) {
	if g.exam == nil || len(g.exam.Domains) == 0 {
		return
	}
	n := len(g.exam.Domains)
	g.domainIdx = ((idx % n) + n) % n
	g.showEthics = false
	g.rebuildContent()
	g.vp.GotoTop()
}

func (g *gistState) toggleEthics() {
	g.showEthics = !g.showEthics
	g.rebuildContent()
	g.vp.GotoTop()
}

func (g *gistState) isSplit() bool {
	return g.width >= 96
}

func (g *gistState) resize(width, height int) {
	if width < 60 {
		width = 60
	}
	if height < 18 {
		height = 18
	}
	g.width = width
	g.height = height

	innerW := width - 2
	// Top bar (2 lines) + Footer (2 lines) = 4 lines; plus narrow ribbon (2 lines) if not split.
	var vpW, vpH int
	if g.isSplit() {
		leftOuterW := 36
		rightOuterW := innerW - leftOuterW - 1
		vpW = maxInt(24, rightOuterW-4)
		vpH = maxInt(6, height-6) // header(2) + border(2) + footer(2)
	} else {
		vpW = maxInt(24, innerW-4)
		vpH = maxInt(6, height-8) // header(2) + ribbon(2) + border(2) + footer(2)
	}
	g.vp.Width = vpW
	g.vp.Height = vpH
	g.rebuildContent()
}

func (g *gistState) updateViewport(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	g.vp, cmd = g.vp.Update(msg)
	return cmd
}

func (g *gistState) masteryForDomain(domainID int) (model.DomainMastery, bool) {
	for _, dm := range g.summary.DomainMastery {
		if dm.DomainID == domainID {
			return dm, true
		}
	}
	return model.DomainMastery{}, false
}

func (g *gistState) rebuildContent() {
	if g.exam == nil {
		g.vp.SetContent("No exam loaded.")
		return
	}
	t := NewTheme(g.exam.ID, g.noColor)
	wrapW := maxInt(24, g.vp.Width-2)

	if g.showEthics {
		g.vp.SetContent(g.buildEthicsContent(t, wrapW))
		return
	}
	g.vp.SetContent(g.buildDomainContent(t, wrapW))
}

func (g *gistState) buildDomainContent(t Theme, wrapW int) string {
	d, ok := g.activeDomain()
	if !ok {
		return "No domains available."
	}

	var b strings.Builder

	// Domain Hero Header
	title := t.Title.Render(fmt.Sprintf("%s • %s", d.Code, d.Name))
	weightPill := t.Pill(t.ModePill, fmt.Sprintf("%d%% EXAM WEIGHT", d.WeightPercent))
	b.WriteString(t.RenderTopBar(title, weightPill, wrapW))
	b.WriteString("\n")

	if dm, found := g.masteryForDomain(d.ID); found {
		barW := minInt(22, maxInt(10, wrapW/4))
		bar := t.RenderAccuracyBar(dm.Accuracy, barW)
		if dm.TotalAttempts == 0 {
			bar = t.RenderProgressBar(0, barW)
		}
		meta := fmt.Sprintf("Personal Mastery: %s  %s  (%d/%d seen · %d due)",
			bar,
			t.RenderDomainStatus(dm.Status),
			dm.Seen,
			dm.TotalInBank,
			dm.DueCount,
		)
		b.WriteString(t.Muted.Render(meta))
		b.WriteString("\n")
	}
	b.WriteString(t.Divider(wrapW))
	b.WriteString("\n\n")

	// THE GIST Callout
	gistHead := t.Title.Render("◆ DOMAIN GIST — THE BIG PICTURE")
	if t.NoColor {
		gistHead = "[*] DOMAIN GIST — THE BIG PICTURE"
	}
	gistBody := WrapText(d.Gist, maxInt(20, wrapW-4))
	b.WriteString(t.CalloutGist.Width(wrapW).Render(gistHead + "\n" + t.Body.Render(gistBody)))
	b.WriteString("\n\n")

	// HIGH-YIELD KEY CONCEPT CARDS
	if len(d.KeyConcepts) > 0 {
		b.WriteString(t.SectionHeading.Render(fmt.Sprintf("★ HIGH-YIELD KEY CONCEPTS (%d)", len(d.KeyConcepts))))
		b.WriteString("\n")
		cardInnerW := maxInt(20, wrapW-6)
		for _, kc := range d.KeyConcepts {
			termLine := t.Title.Render(kc.Term)
			refLine := ""
			if strings.TrimSpace(kc.OfficialRef) != "" {
				refLine = t.Dim.Render(Truncate("§ "+kc.OfficialRef, maxInt(14, cardInnerW/2)))
			}
			head := t.RenderTopBar(termLine, refLine, cardInnerW)

			var cardLines []string
			cardLines = append(cardLines, head)
			if strings.TrimSpace(kc.Gist) != "" {
				cardLines = append(cardLines, t.Body.Render(WrapText(kc.Gist, cardInnerW)))
			}
			if strings.TrimSpace(kc.ExamTip) != "" {
				tipPrefix := t.WarningText.Render("Exam Tip: ")
				if t.NoColor {
					tipPrefix = "Exam Tip: "
				}
				tipWrapped := WrapText("Exam Tip: "+kc.ExamTip, cardInnerW)
				tipWrapped = strings.Replace(tipWrapped, "Exam Tip: ", tipPrefix, 1)
				cardLines = append(cardLines, tipWrapped)
			}
			card := t.Card.Width(wrapW - 2).Render(strings.Join(cardLines, "\n"))
			b.WriteString(card)
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}

	// OFFICIAL ISC2 EXAM OUTLINE OBJECTIVES
	if len(d.OfficialObjectives) > 0 {
		b.WriteString(t.SectionHeading.Render("§ OFFICIAL ISC2 EXAM OUTLINE OBJECTIVES"))
		b.WriteString("\n")
		for _, obj := range d.OfficialObjectives {
			wrapped := WrapText(obj, maxInt(20, wrapW-4))
			lines := strings.Split(wrapped, "\n")
			for i, ln := range lines {
				if i == 0 {
					b.WriteString(t.Title.Render("  • ") + t.Body.Render(ln) + "\n")
				} else {
					b.WriteString("    " + t.Body.Render(ln) + "\n")
				}
			}
		}
		b.WriteString("\n")
	}

	// COMMON EXAM PITFALLS
	if len(d.Pitfalls) > 0 {
		pitHead := t.WarningText.Render("▲ COMMON EXAM PITFALLS & TRAPS")
		if t.NoColor {
			pitHead = "[!] COMMON EXAM PITFALLS & TRAPS"
		}
		var pitLines []string
		pitLines = append(pitLines, pitHead)
		for _, p := range d.Pitfalls {
			wrapped := WrapText(p, maxInt(20, wrapW-7))
			lines := strings.Split(wrapped, "\n")
			for i, ln := range lines {
				if i == 0 {
					pitLines = append(pitLines, t.ErrorText.Render("✗ ")+t.Body.Render(ln))
				} else {
					pitLines = append(pitLines, "  "+t.Body.Render(ln))
				}
			}
		}
		b.WriteString(t.CalloutWarn.Width(wrapW).Render(strings.Join(pitLines, "\n")))
		b.WriteString("\n")
	}

	return strings.TrimRight(b.String(), "\n")
}

func (g *gistState) buildEthicsContent(t Theme, wrapW int) string {
	var b strings.Builder

	head := t.Title.Render(WrapText(fmt.Sprintf("§ %s — CODE OF ETHICS & EXAM MINDSET PLAYBOOK", g.exam.Name), wrapW))
	b.WriteString(head + "\n")
	b.WriteString(t.Muted.Render(WrapText("Apply the 4 ISC2 Canons in strict canonical priority order (Canon #1 overrides all others).", wrapW)))
	b.WriteString("\n" + t.Divider(wrapW) + "\n\n")

	// ISC2 Code of Ethics
	b.WriteString(t.SectionHeading.Render("★ ISC2 CODE OF ETHICS — 4 CANONS (PRIORITY ORDER)"))
	b.WriteString("\n")
	cardInnerW := maxInt(20, wrapW-6)
	for i, canon := range g.exam.CodeOfEthics {
		priorityTag := fmt.Sprintf("CANON #%d", i+1)
		if i == 0 {
			priorityTag = "CANON #1 • HIGHEST PRIORITY"
		}
		badge := t.Pill(t.ModePill, priorityTag)
		body := t.Body.Render(WrapText(canon, cardInnerW))
		b.WriteString(t.CardAccent.Width(wrapW - 2).Render(badge + "\n" + body))
		b.WriteString("\n")
	}
	b.WriteString("\n")

	// Exam Mindset Playbook
	if len(g.exam.ExamMindset) > 0 {
		b.WriteString(t.SectionHeading.Render(fmt.Sprintf("◈ %s EXAM-DAY MINDSET PLAYBOOK", g.exam.Name)))
		b.WriteString("\n")
		var mindLines []string
		for i, tip := range g.exam.ExamMindset {
			wrapped := WrapText(tip, maxInt(20, wrapW-8))
			lines := strings.Split(wrapped, "\n")
			for j, ln := range lines {
				if j == 0 {
					mindLines = append(mindLines, t.Title.Render(fmt.Sprintf("%d. ", i+1))+t.Body.Render(ln))
				} else {
					mindLines = append(mindLines, "   "+t.Body.Render(ln))
				}
			}
		}
		b.WriteString(t.CalloutMind.Width(wrapW).Render(strings.Join(mindLines, "\n")))
		b.WriteString("\n\n")
	}

	// Blueprint & Sources
	info := g.exam.ExamInfo
	qRange := fmt.Sprintf("%d questions", info.MaxQuestions)
	if info.MinQuestions > 0 && info.MinQuestions != info.MaxQuestions {
		qRange = fmt.Sprintf("%d–%d questions (%d pretest)", info.MinQuestions, info.MaxQuestions, info.PretestItems)
	} else if info.PretestItems > 0 {
		qRange = fmt.Sprintf("%d questions (%d pretest)", info.MaxQuestions, info.PretestItems)
	}
	b.WriteString(t.SectionHeading.Render("◎ OFFICIAL EXAM BLUEPRINT & REFERENCES"))
	b.WriteString("\n")
	var meta []string
	meta = append(meta, fmt.Sprintf("Format:     %s · %s · %d minutes", info.Format, qRange, info.DurationMinutes))
	meta = append(meta, fmt.Sprintf("Passing:    %d / %d scaled score", g.exam.PassingThreshold(), g.exam.MaxScaledScore()))
	if g.exam.OutlineEffective != "" {
		meta = append(meta, fmt.Sprintf("Outline:    Effective %s", g.exam.OutlineEffective))
	}
	if info.ExperienceRequirement != "" {
		meta = append(meta, "Experience: "+info.ExperienceRequirement)
	}
	for _, m := range meta {
		b.WriteString(t.Body.Render(WrapText(m, wrapW)) + "\n")
	}
	if len(g.exam.OfficialSources) > 0 {
		b.WriteString("\n" + t.Muted.Render("Official Sources:") + "\n")
		for _, src := range g.exam.OfficialSources {
			b.WriteString(t.Dim.Render("  • "+Truncate(src, wrapW-4)) + "\n")
		}
	}

	return strings.TrimRight(b.String(), "\n")
}

func (g *gistState) render() string {
	if g.exam == nil {
		return "No exam loaded."
	}
	t := NewTheme(g.exam.ID, g.noColor)
	innerW := g.width - 2

	// Header bar
	tabGuide := t.Pill(t.MutedPill, "Domain Guide")
	tabEthics := t.Pill(t.MutedPill, "Ethics & Mindset")
	if !g.showEthics {
		tabGuide = t.Pill(t.ExamPill, "● Domain Guide")
	} else {
		tabEthics = t.Pill(t.ExamPill, "● Ethics & Mindset")
	}
	leftHead := t.Pill(t.ExamPill, g.exam.Name) + " " + t.Pill(t.ModePill, "GIST EXPLORER")
	rightHead := tabGuide + " " + tabEthics
	header := t.RenderTopBar(leftHead, rightHead, innerW) + "\n" + t.Divider(innerW)

	var mainArea string
	if g.isSplit() {
		leftOuterW := 36
		rightOuterW := innerW - leftOuterW - 1
		paneH := g.vp.Height + 2

		leftPane := g.renderDomainSidebar(t, leftOuterW, paneH)
		rightPane := t.Card.Width(rightOuterW - 2).Height(g.vp.Height).Render(g.vp.View())
		mainArea = lipgloss.JoinHorizontal(lipgloss.Top, leftPane, " ", rightPane)
	} else {
		ribbon := g.renderNarrowRibbon(t, innerW)
		rightPane := t.Card.Width(innerW - 2).Height(g.vp.Height).Render(g.vp.View())
		mainArea = ribbon + "\n" + rightPane
	}

	scrollPct := fmt.Sprintf("%3.0f%%", g.vp.ScrollPercent()*100)
	domKey := fmt.Sprintf("1-%d/←→", len(g.exam.Domains))
	hints := []keyHint{
		{Key: domKey, Desc: "Domain"},
		{Key: "↑↓", Desc: "Scroll " + scrollPct},
		{Key: "Tab/e", Desc: "Ethics & Mindset"},
		{Key: "d", Desc: "Study Domain"},
		{Key: "w", Desc: "Drill Domain"},
		{Key: "?", Desc: "Help"},
		{Key: "Esc", Desc: "Home"},
	}
	footer := t.RenderFooter(hints, innerW)

	return t.newStyle().Padding(0, 1).Render(header + "\n" + mainArea + "\n" + footer)
}

func (g *gistState) renderDomainSidebar(t Theme, outerW, totalH int) string {
	innerW := outerW - 4
	innerH := maxInt(6, totalH-2)

	var lines []string
	lines = append(lines, t.SectionHeading.Render("OFFICIAL DOMAINS (100%)"))
	lines = append(lines, t.Divider(innerW))

	// Decide compactness so all domains + ethics entry fit without overflowing pane.
	showBar := innerH >= len(g.exam.Domains)*2+4
	showSpacer := innerH >= len(g.exam.Domains)*3+3

	for i, d := range g.exam.Domains {
		active := !g.showEthics && i == g.domainIdx
		prefix := "  "
		if active {
			prefix = "▸ "
		}
		weight := fmt.Sprintf("%2d%%", d.WeightPercent)
		nameMax := maxInt(10, innerW-lipgloss.Width(prefix)-lipgloss.Width(d.Code)-lipgloss.Width(weight)-2)
		name := Truncate(d.Name, nameMax)
		line1Raw := fmt.Sprintf("%s%s %s", prefix, d.Code, name)

		var line1 string
		if active {
			line1 = t.RenderTopBar(t.Title.Render(line1Raw), t.SectionHeading.Render(weight), innerW)
		} else {
			line1 = t.RenderTopBar(t.Body.Render(line1Raw), t.Muted.Render(weight), innerW)
		}
		lines = append(lines, line1)

		if showBar {
			acc := 0.0
			attempts := 0
			if dm, ok := g.masteryForDomain(d.ID); ok {
				acc = dm.Accuracy
				attempts = dm.TotalAttempts
			}
			barW := maxInt(8, innerW-12)
			var bar string
			var pctStr string
			if attempts > 0 {
				bar = t.RenderAccuracyBar(acc, barW)
				pctStr = t.Muted.Render(fmt.Sprintf("%3.0f%%", acc))
			} else {
				bar = t.RenderProgressBar(0, barW)
				pctStr = t.Dim.Render("  —")
			}
			lines = append(lines, "  "+bar+" "+pctStr)
			if showSpacer && i < len(g.exam.Domains)-1 {
				lines = append(lines, "")
			}
		}
	}

	lines = append(lines, t.Divider(innerW))
	ethPrefix := "  "
	if g.showEthics {
		ethPrefix = "▸ "
	}
	ethLabel := ethPrefix + "★ Code of Ethics & Mindset"
	if g.showEthics {
		lines = append(lines, t.SectionHeading.Render(Truncate(ethLabel, innerW)))
	} else {
		lines = append(lines, t.Muted.Render(Truncate(ethLabel, innerW)))
	}

	if len(lines) > innerH {
		lines = lines[:innerH]
	}

	return t.Card.Width(outerW - 2).Height(innerH).Render(strings.Join(lines, "\n"))
}

func (g *gistState) renderNarrowRibbon(t Theme, width int) string {
	var pills []string
	for i, d := range g.exam.Domains {
		tag := fmt.Sprintf("%s %d%%", d.Code, d.WeightPercent)
		if !g.showEthics && i == g.domainIdx {
			pills = append(pills, t.Pill(t.ExamPill, tag))
		} else {
			pills = append(pills, t.Muted.Render(tag))
		}
	}
	line := "◂ " + strings.Join(pills, " ") + " ▸"
	return Truncate(line, width)
}
