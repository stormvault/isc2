package tui

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"isc2prep/internal/engine"
	"isc2prep/internal/model"
)

// Config configures the interactive ISC2 Bubble Tea TUI application.
type Config struct {
	Exams          []*model.Exam
	InitialExamID  string     // "" => Home picker
	InitialMode    model.Mode // "" => Home/default
	DomainFilter   int        // 0 => all domains
	QuestionCount  int        // 0 => mode smart default
	Timed          bool
	NoColor        bool
	NoticeBanner   string   // e.g. CSSP typo message or recovery warning
	HighlightExams []string // e.g. ["ccsp","csslp","sscp"] for --exam cssp
	Store          *engine.Store
	Version        string
}

type screen int

const (
	screenHome screen = iota
	screenRunner
	screenGist
	screenDiagnostic
)

type tickMsg time.Time

func tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

// Model is the root Bubble Tea model driving all screens of the ISC2 prep TUI.
type Model struct {
	cfg      Config
	noColor  bool
	width    int
	height   int
	screen   screen
	helpOpen bool

	home       homeState
	runner     runnerState
	gist       gistState
	diagnostic diagnosticState

	lastSessionMode   model.Mode
	lastDomainFilter  int
	lastQuestionCount int
	lastTimed         bool
}

// Run launches the interactive Bubble Tea TUI program in alternate-screen mode.
func Run(cfg Config) error {
	m := NewModel(cfg)
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err := p.Run()
	return err
}

// NewModel constructs a fully initialized root TUI model (exported for tests and embedding).
func NewModel(cfg Config) Model {
	noColor := shouldDisableColor(cfg.NoColor, os.Getenv)
	if cfg.NoticeBanner == "" && cfg.Store != nil && cfg.Store.RecoveredFromCorruption {
		cfg.NoticeBanner = cfg.Store.RecoveryWarning
	}

	m := Model{
		cfg:     cfg,
		noColor: noColor,
		width:   120,
		height:  38,
		screen:  screenHome,
		home:    newHomeState(cfg),
	}

	if strings.TrimSpace(cfg.InitialExamID) != "" {
		if ex := m.findExam(cfg.InitialExamID); ex != nil {
			mode := cfg.InitialMode
			if mode == "" {
				mode = model.ModeStudy
			}
			m.launch(ex, mode, cfg.DomainFilter, cfg.QuestionCount, cfg.Timed)
		}
	}

	return m
}

func (m *Model) findExam(id string) *model.Exam {
	want := strings.ToLower(strings.TrimSpace(id))
	for _, ex := range m.cfg.Exams {
		if strings.ToLower(ex.ID) == want {
			return ex
		}
	}
	return nil
}

func (m *Model) activeExam() *model.Exam {
	switch m.screen {
	case screenRunner:
		if m.runner.session != nil {
			return m.runner.session.Exam()
		}
	case screenGist:
		return m.gist.exam
	case screenDiagnostic:
		return m.diagnostic.exam
	}
	return m.home.activeExam()
}

func (m *Model) launch(ex *model.Exam, mode model.Mode, domainFilter, count int, timed bool) tea.Cmd {
	if ex == nil {
		return nil
	}
	if mode == "" {
		mode = model.ModeStudy
	}

	// Keep Home selection synced with whatever exam was launched.
	for i, e := range m.home.exams {
		if e.ID == ex.ID {
			m.home.selectedExam = i
			break
		}
	}

	if mode == model.ModeGist {
		m.gist = newGistState(ex, m.cfg.Store, domainFilter, m.width, m.height, m.noColor)
		m.screen = screenGist
		m.helpOpen = false
		return nil
	}

	sess, err := engine.NewSession(engine.SessionConfig{
		Exam:         ex,
		Mode:         mode,
		DomainFilter: domainFilter,
		Count:        count,
		Timed:        timed,
		Store:        m.cfg.Store,
	})
	if err != nil {
		m.screen = screenHome
		m.home.refreshSummaries(m.cfg.Store)
		switch {
		case errors.Is(err, engine.ErrNoReviewItems):
			m.home.noticeBanner = fmt.Sprintf("No missed, shaky, or flagged questions to review for %s yet — complete a Guided Study or Drill session first!", ex.Name)
		case errors.Is(err, engine.ErrNoQuestionsAvailable):
			m.home.noticeBanner = fmt.Sprintf("No questions available for that filter in %s — try All Domains.", ex.Name)
		default:
			m.home.noticeBanner = fmt.Sprintf("Could not start %s session: %v", mode.Label(), err)
		}
		return nil
	}

	m.lastSessionMode = mode
	m.lastDomainFilter = domainFilter
	m.lastQuestionCount = count
	m.lastTimed = timed

	m.runner = newRunnerState(sess, m.width, m.height, m.noColor)
	m.screen = screenRunner
	m.helpOpen = false
	if sess.IsTimed() {
		return tickCmd()
	}
	return nil
}

func (m *Model) launchDrillWeak(ex *model.Exam, report model.SessionReport) tea.Cmd {
	if ex == nil {
		return nil
	}
	if len(report.WeakQuestionIDs) > 0 {
		cfg := engine.DrillWeakConfig(ex, report, m.cfg.Store)
		sess, err := engine.NewSession(cfg)
		if err == nil {
			m.lastSessionMode = model.ModeDrill
			m.lastDomainFilter = 0
			m.lastQuestionCount = len(report.WeakQuestionIDs)
			m.lastTimed = false
			m.runner = newRunnerState(sess, m.width, m.height, m.noColor)
			m.screen = screenRunner
			m.helpOpen = false
			return nil
		}
	}
	return m.launch(ex, model.ModeDrill, 0, 0, false)
}

func (m *Model) finishSession(notice string) {
	if m.runner.session == nil {
		m.returnHome()
		return
	}
	ex := m.runner.session.Exam()
	report, saveErr := m.runner.session.Finish()
	if saveErr != nil {
		if notice != "" {
			notice += " "
		}
		notice += fmt.Sprintf("(Warning: progress could not be saved: %v)", saveErr)
	}
	m.diagnostic = newDiagnosticState(ex, m.cfg.Store, report, notice, m.width, m.height, m.noColor)
	m.screen = screenDiagnostic
	m.helpOpen = false
	m.home.refreshSummaries(m.cfg.Store)
}

func (m *Model) returnHome() {
	m.screen = screenHome
	m.helpOpen = false
	m.home.refreshSummaries(m.cfg.Store)
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	if m.screen == screenRunner && m.runner.session != nil && m.runner.session.IsTimed() {
		return tickCmd()
	}
	return nil
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.width < 60 {
			m.width = 60
		}
		if m.height < 18 {
			m.height = 18
		}
		switch m.screen {
		case screenRunner:
			m.runner.resize(m.width, m.height)
		case screenGist:
			m.gist.resize(m.width, m.height)
		case screenDiagnostic:
			m.diagnostic.resize(m.width, m.height)
		}
		return m, nil

	case tickMsg:
		if m.screen == screenRunner && m.runner.session != nil && m.runner.session.IsTimed() {
			if m.runner.session.IsTimeExpired() {
				m.finishSession("Time expired — your exam was submitted and scored automatically.")
				return m, nil
			}
			return m, tickCmd()
		}
		return m, nil

	case tea.KeyMsg:
		key := msg.String()
		if key == "ctrl+c" {
			return m, tea.Quit
		}

		if m.helpOpen {
			switch key {
			case "?", "esc", "enter", " ", "q", "backspace", "ctrl+h":
				m.helpOpen = false
			}
			return m, nil
		}

		if key == "?" {
			m.helpOpen = true
			return m, nil
		}

		switch m.screen {
		case screenHome:
			return m.updateHome(msg)
		case screenGist:
			return m.updateGist(msg)
		case screenRunner:
			return m.updateRunner(msg)
		case screenDiagnostic:
			return m.updateDiagnostic(msg)
		}
	}

	return m, nil
}

func (m Model) updateHome(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "esc":
		return m, tea.Quit
	case "left", "h":
		m.home.moveExam(-1)
	case "right", "l":
		m.home.moveExam(1)
	case "up", "k":
		m.home.moveExamRow(-1)
	case "down", "j":
		m.home.moveExamRow(1)
	case "tab", "m":
		m.home.cycleMode(1)
	case "shift+tab", "M":
		m.home.cycleMode(-1)
	case "d", "]":
		m.home.cycleDomain(1)
	case "D", "[":
		m.home.cycleDomain(-1)
	case "+", "=":
		m.home.cycleCount(1)
	case "-", "_":
		m.home.cycleCount(-1)
	case "t":
		m.home.timedOverride = !m.home.timedOverride
	case "1", "2", "3", "4", "5", "6":
		idx := int(msg.String()[0] - '1')
		if idx >= 0 && idx < len(model.AllModes) {
			m.home.selectedMode = idx
			m.home.noticeBanner = ""
			cmd := m.launch(
				m.home.activeExam(),
				m.home.activeMode(),
				m.home.activeDomainFilter(),
				m.home.activeQuestionCount(),
				m.home.timedOverride,
			)
			return m, cmd
		}
	case "enter", " ":
		m.home.noticeBanner = ""
		cmd := m.launch(
			m.home.activeExam(),
			m.home.activeMode(),
			m.home.activeDomainFilter(),
			m.home.activeQuestionCount(),
			m.home.timedOverride,
		)
		return m, cmd
	}
	return m, nil
}

func (m Model) updateGist(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "esc":
		m.returnHome()
		return m, nil
	case "q":
		return m, tea.Quit
	case "tab", "shift+tab", "e":
		m.gist.toggleEthics()
		return m, nil
	case "left", "h", "[":
		m.gist.selectDomain(m.gist.domainIdx - 1)
		return m, nil
	case "right", "l", "]":
		m.gist.selectDomain(m.gist.domainIdx + 1)
		return m, nil
	case "d", "s", "enter":
		domID := 0
		if !m.gist.showEthics {
			domID = m.gist.activeDomainID()
		}
		cmd := m.launch(m.gist.exam, model.ModeStudy, domID, 0, false)
		return m, cmd
	case "w":
		domID := 0
		if !m.gist.showEthics {
			domID = m.gist.activeDomainID()
		}
		cmd := m.launch(m.gist.exam, model.ModeDrill, domID, 0, false)
		return m, cmd
	case "g", "home":
		m.gist.vp.GotoTop()
		return m, nil
	case "G", "end":
		m.gist.vp.GotoBottom()
		return m, nil
	case "ctrl+b":
		m.gist.vp.PageUp()
		return m, nil
	case "ctrl+f":
		m.gist.vp.PageDown()
		return m, nil
	}

	if len(key) == 1 && key[0] >= '1' && key[0] <= '9' {
		idx := int(key[0] - '1')
		if m.gist.exam != nil && idx < len(m.gist.exam.Domains) {
			m.gist.selectDomain(idx)
			return m, nil
		}
	}

	cmd := m.gist.updateViewport(msg)
	return m, cmd
}

func (m Model) updateRunner(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	// Exit confirmation sub-state
	if m.runner.confirmExit {
		switch key {
		case "esc":
			m.returnHome()
			return m, nil
		case "F", "f":
			m.finishSession("")
			return m, nil
		default:
			m.runner.confirmExit = false
			m.runner.resize(m.width, m.height)
			return m, nil
		}
	}

	// Exam Question Navigator Grid sub-state
	if m.runner.navOpen {
		total := m.runner.session.LoadedCount()
		cols := 5
		if m.runner.vp.Width >= 100 {
			cols = 8
		}
		switch key {
		case "v", "esc":
			m.runner.navOpen = false
			m.runner.clearToast()
			m.runner.rebuildViewport()
		case "left", "h":
			if m.runner.navCursor > 0 {
				m.runner.navCursor--
				m.runner.rebuildViewport()
			}
		case "right", "l":
			if m.runner.navCursor+1 < total {
				m.runner.navCursor++
				m.runner.rebuildViewport()
			}
		case "up", "k":
			if m.runner.navCursor-cols >= 0 {
				m.runner.navCursor -= cols
				m.runner.rebuildViewport()
			}
		case "down", "j":
			if m.runner.navCursor+cols < total {
				m.runner.navCursor += cols
				m.runner.rebuildViewport()
			}
		case "enter", " ":
			if m.runner.session.JumpTo(m.runner.navCursor) {
				m.runner.navOpen = false
				m.runner.syncCursorFromRecord()
				m.runner.rebuildViewport()
				m.runner.vp.GotoTop()
			}
		case "F":
			m.finishSession("")
		}
		return m, nil
	}

	// Immediate Deep-Dive Feedback sub-state (Study / Drill / Review)
	if m.runner.showingFeed {
		switch key {
		case "enter", " ", "n", "right":
			if m.runner.advanceFromFeedback() {
				m.finishSession("")
			}
			return m, nil
		case "f":
			m.runner.toggleFlag()
			return m, nil
		case "esc":
			m.runner.confirmExit = true
			m.runner.resize(m.width, m.height)
			return m, nil
		case "g", "home":
			m.runner.vp.GotoTop()
			return m, nil
		case "G", "end":
			m.runner.vp.GotoBottom()
			return m, nil
		case "ctrl+b":
			m.runner.vp.PageUp()
			return m, nil
		case "ctrl+f":
			m.runner.vp.PageDown()
			return m, nil
		default:
			cmd := m.runner.updateViewport(msg)
			return m, cmd
		}
	}

	// Active Question Answering sub-state
	switch key {
	case "up", "k":
		m.runner.moveCursor(-1)
	case "down", "j":
		m.runner.moveCursor(1)
	case "1", "a":
		m.runner.selectOption(0)
	case "2", "b":
		m.runner.selectOption(1)
	case "3":
		m.runner.selectOption(2)
	case "4", "d":
		m.runner.selectOption(3)
	case "x":
		m.runner.toggleEliminate(m.runner.cursor)
	case "A":
		m.runner.toggleEliminate(0)
	case "B":
		m.runner.toggleEliminate(1)
	case "C":
		m.runner.toggleEliminate(2)
	case "D":
		m.runner.toggleEliminate(3)
	case "c", "tab", "shift+tab":
		m.runner.cycleConfidence()
	case "f":
		m.runner.toggleFlag()
	case "h":
		m.runner.toggleHint()
	case "enter", " ":
		done, _ := m.runner.submitCurrent()
		if done {
			m.finishSession("")
		}
	case "n", "right":
		if m.runner.session.Mode().AllowsNavigation() {
			if m.runner.session.Next() {
				m.runner.syncCursorFromRecord()
				m.runner.rebuildViewport()
				m.runner.vp.GotoTop()
			}
		}
	case "p", "left":
		if m.runner.session.Mode().AllowsNavigation() {
			if m.runner.session.Prev() {
				m.runner.syncCursorFromRecord()
				m.runner.rebuildViewport()
				m.runner.vp.GotoTop()
			}
		}
	case "v":
		if m.runner.session.Mode().AllowsNavigation() {
			m.runner.navOpen = true
			m.runner.navCursor = m.runner.session.CurrentIndex()
			m.runner.rebuildViewport()
			m.runner.vp.GotoTop()
		}
	case "F":
		if m.runner.session.Mode().AllowsNavigation() || m.runner.session.AnsweredCount() > 0 {
			m.finishSession("")
		}
	case "esc":
		if m.runner.session.AnsweredCount() == 0 {
			m.returnHome()
		} else {
			m.runner.confirmExit = true
			m.runner.resize(m.width, m.height)
		}
	case "home":
		m.runner.vp.GotoTop()
	case "end":
		m.runner.vp.GotoBottom()
	case "ctrl+b":
		m.runner.vp.PageUp()
	case "ctrl+f":
		m.runner.vp.PageDown()
	case "pgup", "pgdown", "ctrl+u", "ctrl+d":
		cmd := m.runner.updateViewport(msg)
		return m, cmd
	}

	return m, nil
}

func (m Model) updateDiagnostic(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "q":
		return m, tea.Quit
	case "esc":
		m.returnHome()
		return m, nil
	case "tab", "shift+tab":
		m.diagnostic.setReviewMode(!m.diagnostic.reviewMode)
		return m, nil
	case "r":
		m.diagnostic.setReviewMode(true)
		return m, nil
	case "d":
		m.diagnostic.setReviewMode(false)
		return m, nil
	case "w":
		cmd := m.launchDrillWeak(m.diagnostic.exam, m.diagnostic.report)
		return m, cmd
	case "g":
		cmd := m.launch(m.diagnostic.exam, model.ModeGist, 0, 0, false)
		return m, cmd
	case "home":
		m.diagnostic.vp.GotoTop()
		return m, nil
	case "G", "end":
		m.diagnostic.vp.GotoBottom()
		return m, nil
	case "ctrl+b":
		m.diagnostic.vp.PageUp()
		return m, nil
	case "ctrl+f":
		m.diagnostic.vp.PageDown()
		return m, nil
	}

	if !m.diagnostic.reviewMode {
		switch key {
		case "n":
			cmd := m.launch(m.diagnostic.exam, m.lastSessionMode, m.lastDomainFilter, m.lastQuestionCount, m.lastTimed)
			return m, cmd
		default:
			cmd := m.diagnostic.updateViewport(msg)
			return m, cmd
		}
	}

	// Review Workbench controls
	switch key {
	case "1":
		m.diagnostic.setFilter(filterMissed)
		return m, nil
	case "2":
		m.diagnostic.setFilter(filterShaky)
		return m, nil
	case "3":
		m.diagnostic.setFilter(filterFlagged)
		return m, nil
	case "4":
		m.diagnostic.setFilter(filterCorrect)
		return m, nil
	case "5":
		m.diagnostic.setFilter(filterAll)
		return m, nil
	case "left", "h", "p":
		m.diagnostic.stepReview(-1)
		return m, nil
	case "right", "l", "n":
		m.diagnostic.stepReview(1)
		return m, nil
	case "f":
		m.diagnostic.toggleFlagCurrent()
		return m, nil
	default:
		cmd := m.diagnostic.updateViewport(msg)
		return m, cmd
	}
}

// View implements tea.Model.
func (m Model) View() string {
	if m.helpOpen {
		return m.renderHelpOverlay()
	}
	switch m.screen {
	case screenRunner:
		return m.runner.render()
	case screenGist:
		return m.gist.render()
	case screenDiagnostic:
		return m.diagnostic.render()
	default:
		return m.home.render(m.width, m.height, m.noColor, m.cfg.Version)
	}
}

func (m Model) renderHelpOverlay() string {
	examID := ""
	if ex := m.activeExam(); ex != nil {
		examID = ex.ID
	}
	t := NewTheme(examID, m.noColor)

	modalOuterW := minInt(74, maxInt(54, m.width-6))
	innerW := modalOuterW - 4

	type binding struct {
		keys string
		desc string
	}

	var title string
	var rows []binding
	switch m.screen {
	case screenHome:
		title = "HOME COMMAND CENTER — KEYBOARD SHORTCUTS"
		rows = []binding{
			{"← ↑ ↓ → / h j k l", "Select certification card (CISSP / CCSP / CSSLP / SSCP)"},
			{"1 – 6", "Launch study / exam / CAT / drill / gist / review mode"},
			{"m / Tab", "Cycle highlighted mode to read its description"},
			{"d / D  ([ / ])", "Filter to a specific official domain or All Domains"},
			{"+ / -", "Adjust session length (Auto, 5, 10, 15, 20, 25, 40)"},
			{"t", "Toggle optional countdown timer in Study / Drill modes"},
			{"Enter / Space", "Launch selected certification & mode"},
			{"q / Ctrl+C", "Quit"},
		}
	case screenRunner:
		title = "QUESTION RUNNER & DEEP-DIVE — KEYBOARD SHORTCUTS"
		rows = []binding{
			{"↑ / ↓  or  j / k", "Move highlight across options A–D"},
			{"1–4  (or a/b/d)", "Jump directly to option A, B, C, or D"},
			{"Enter / Space", "Submit highlighted answer (or advance after Deep-Dive)"},
			{"x  or  Shift+A–D", "Pearson VUE strikethrough elimination (toggle)"},
			{"c  or  Tab", "Cycle Confidence: High ●●● / Medium ●●○ / Low ●○○"},
			{"h", "Reveal ISC2 Mindset Hint (Study / Drill / Review)"},
			{"f", "Flag / unflag question for later review"},
			{"n / p  (Exam mode)", "Skip forward / revisit previous question"},
			{"v / F  (Exam mode)", "Open Question Navigator Grid / Finish & Score Exam"},
			{"↑ / ↓ / PgUp / PgDn", "Scroll Deep-Dive explanation & option autopsy"},
			{"Esc", "Return to Home (prompts if answers in progress)"},
		}
	case screenGist:
		title = "DOMAIN & GIST EXPLORER — KEYBOARD SHORTCUTS"
		domMax := 8
		if m.gist.exam != nil && len(m.gist.exam.Domains) > 0 {
			domMax = len(m.gist.exam.Domains)
		}
		rows = []binding{
			{fmt.Sprintf("1 – %d  or  ← / →", domMax), "Switch official ISC2 exam domain"},
			{"↑ / ↓ / PgUp / PgDn", "Scroll study guide, concept cards & pitfalls"},
			{"Tab  or  e", "Toggle ISC2 Code of Ethics (4 Canons) & Mindset Playbook"},
			{"d  or  Enter", "Launch Guided Study focused on the current domain"},
			{"w", "Launch Weakness & SR Drill for the current domain"},
			{"Esc / q", "Return to Home / Quit"},
		}
	case screenDiagnostic:
		title = "DIAGNOSTIC & REVIEW WORKBENCH — KEYBOARD SHORTCUTS"
		rows = []binding{
			{"r / d / Tab", "Switch between Diagnostic Summary & Review Workbench"},
			{"1 – 5  (Review)", "Filter: Missed · Misconceptions/Lucky · Flagged · Correct · All"},
			{"← / →  or  p / n", "Step through filtered questions in Review Workbench"},
			{"f  (Review)", "Toggle persistent review flag on current question"},
			{"w", "Drill My Missed & Shaky Concepts immediately"},
			{"g / n  (Summary)", "Open Gist Explorer / Start a fresh session"},
			{"↑ / ↓ / PgUp / PgDn", "Scroll dashboard or option-by-option autopsy"},
			{"Esc / q", "Return to Home / Quit"},
		}
	}

	var b strings.Builder
	b.WriteString(t.Title.Render("◆ "+title) + "\n")
	b.WriteString(t.Divider(innerW) + "\n\n")

	keyColW := 21
	descW := maxInt(20, innerW-keyColW-2)
	for _, rw := range rows {
		kPad := fmt.Sprintf("%-*s", keyColW, rw.keys)
		kStyled := t.KeyCap.Render(kPad)
		dStyled := t.Body.Render(Truncate(rw.desc, descW))
		b.WriteString(kStyled + "  " + dStyled + "\n")
	}

	b.WriteString("\n" + t.Divider(innerW) + "\n")
	b.WriteString(t.Muted.Render("Press [?], [Esc], or [Enter] to close this help dialog."))

	modal := t.CardActive.Width(modalOuterW - 2).Render(b.String())
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, modal)
}
