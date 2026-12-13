package tui

import (
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"isc2prep/internal/model"
)

// ExamPalette defines the signature colors for an ISC2 certification theme.
type ExamPalette struct {
	PrimaryHex        string
	SecondaryHex      string
	AccentBgHex       string
	BadgeTextHex      string
	LightPrimaryHex   string
	LightSecondaryHex string
	LightAccentBgHex  string
	LightBadgeTextHex string
	TagLabel          string
}

var examPalettes = map[string]ExamPalette{
	"cissp": {
		PrimaryHex:        "#5B8DEF", // Royal Sapphire
		SecondaryHex:      "#F2C94C", // Gold
		AccentBgHex:       "#172542",
		BadgeTextHex:      "#0B1220",
		LightPrimaryHex:   "#1D4ED8",
		LightSecondaryHex: "#B45309",
		LightAccentBgHex:  "#DBEAFE",
		LightBadgeTextHex: "#FFFFFF",
		TagLabel:          "ROYAL SAPPHIRE",
	},
	"ccsp": {
		PrimaryHex:        "#38BDF8", // Cloud Cyan
		SecondaryHex:      "#818CF8", // Indigo
		AccentBgHex:       "#12283C",
		BadgeTextHex:      "#07131E",
		LightPrimaryHex:   "#0369A1",
		LightSecondaryHex: "#4338CA",
		LightAccentBgHex:  "#E0F2FE",
		LightBadgeTextHex: "#FFFFFF",
		TagLabel:          "CLOUD CYAN",
	},
	"csslp": {
		PrimaryHex:        "#34D399", // Emerald
		SecondaryHex:      "#2DD4BF", // Mint
		AccentBgHex:       "#0F2B24",
		BadgeTextHex:      "#061813",
		LightPrimaryHex:   "#047857",
		LightSecondaryHex: "#0F766E",
		LightAccentBgHex:  "#D1FAE5",
		LightBadgeTextHex: "#FFFFFF",
		TagLabel:          "EMERALD MINT",
	},
	"sscp": {
		PrimaryHex:        "#FBBF24", // Warm Amber
		SecondaryHex:      "#FB7185", // Coral
		AccentBgHex:       "#2E2212",
		BadgeTextHex:      "#1C1206",
		LightPrimaryHex:   "#B45309",
		LightSecondaryHex: "#BE123C",
		LightAccentBgHex:  "#FEF3C7",
		LightBadgeTextHex: "#FFFFFF",
		TagLabel:          "WARM AMBER",
	},
}

var defaultPalette = ExamPalette{
	PrimaryHex:        "#5B8DEF",
	SecondaryHex:      "#F2C94C",
	AccentBgHex:       "#172542",
	BadgeTextHex:      "#0B1220",
	LightPrimaryHex:   "#1D4ED8",
	LightSecondaryHex: "#B45309",
	LightAccentBgHex:  "#DBEAFE",
	LightBadgeTextHex: "#FFFFFF",
	TagLabel:          "ISC2",
}

// PaletteForExam returns the signature palette for examID.
func PaletteForExam(examID string) ExamPalette {
	if p, ok := examPalettes[strings.ToLower(strings.TrimSpace(examID))]; ok {
		return p
	}
	return defaultPalette
}

// Theme encapsulates Lip Gloss styles and helpers for the active certification.
type Theme struct {
	ExamID  string
	Palette ExamPalette
	NoColor bool

	renderer *lipgloss.Renderer

	// Core adaptive colors (readable on both dark terminals and macOS/WSL light themes)
	Primary   lipgloss.TerminalColor
	Secondary lipgloss.TerminalColor
	AccentBg  lipgloss.TerminalColor
	BadgeText lipgloss.TerminalColor

	TextPrimary   lipgloss.TerminalColor
	TextSecondary lipgloss.TerminalColor
	TextMuted     lipgloss.TerminalColor
	TextDim       lipgloss.TerminalColor
	MutedBg       lipgloss.TerminalColor
	BorderSubtle  lipgloss.TerminalColor
	BorderMuted   lipgloss.TerminalColor

	Success   lipgloss.TerminalColor
	SuccessBg lipgloss.TerminalColor
	Error     lipgloss.TerminalColor
	ErrorBg   lipgloss.TerminalColor
	Warning   lipgloss.TerminalColor
	WarningBg lipgloss.TerminalColor
	Info      lipgloss.TerminalColor
	InfoBg    lipgloss.TerminalColor

	// Prebuilt styles
	AppHeader      lipgloss.Style
	ExamPill       lipgloss.Style
	ModePill       lipgloss.Style
	MutedPill      lipgloss.Style
	FlagPill       lipgloss.Style
	Title          lipgloss.Style
	Subtitle       lipgloss.Style
	SectionHeading lipgloss.Style
	Body           lipgloss.Style
	Muted          lipgloss.Style
	Dim            lipgloss.Style
	KeyCap         lipgloss.Style
	KeyDesc        lipgloss.Style

	Card        lipgloss.Style
	CardActive  lipgloss.Style
	CardAccent  lipgloss.Style
	CalloutGist lipgloss.Style
	CalloutMind lipgloss.Style
	CalloutWarn lipgloss.Style
	CalloutInfo lipgloss.Style

	SuccessBadge lipgloss.Style
	ErrorBadge   lipgloss.Style
	WarningBadge lipgloss.Style
	InfoBadge    lipgloss.Style
	SuccessText  lipgloss.Style
	ErrorText    lipgloss.Style
	WarningText  lipgloss.Style
	InfoText     lipgloss.Style
}

// shouldDisableColor evaluates CLI flag and cross-platform terminal environment variables
// (NO_COLOR, macOS/BSD CLICOLOR=0 / CLICOLOR_FORCE, and TERM=dumb).
func shouldDisableColor(flagNoColor bool, getenv func(string) string) bool {
	if flagNoColor {
		return true
	}
	if getenv == nil {
		return false
	}
	if getenv("NO_COLOR") != "" {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(getenv("TERM")), "dumb") {
		return true
	}
	if strings.TrimSpace(getenv("CLICOLOR")) == "0" {
		force := strings.TrimSpace(getenv("CLICOLOR_FORCE"))
		if force == "" || force == "0" {
			return true
		}
	}
	return false
}

// newThemeRenderer picks the Lip Gloss renderer for the current terminal environment,
// honoring noColor and capping macOS Terminal.app (256-color only) even when
// COLORTERM=truecolor is inherited from shell config or SSH.
func newThemeRenderer(noColor bool, getenv func(string) string) *lipgloss.Renderer {
	if noColor {
		r := lipgloss.NewRenderer(io.Discard)
		r.SetColorProfile(termenv.Ascii)
		return r
	}
	def := lipgloss.DefaultRenderer()
	if getenv != nil &&
		strings.EqualFold(strings.TrimSpace(getenv("TERM_PROGRAM")), "Apple_Terminal") &&
		def.ColorProfile() == termenv.TrueColor {
		r := lipgloss.NewRenderer(io.Discard)
		r.SetColorProfile(termenv.ANSI256)
		r.SetHasDarkBackground(def.HasDarkBackground())
		return r
	}
	return def
}

// NewTheme builds a signature Theme for examID, honoring noColor, NO_COLOR, CLICOLOR=0,
// TERM=dumb, macOS Terminal.app 256-color cap, and adaptive light/dark terminal backgrounds.
func NewTheme(examID string, noColor bool) Theme {
	noColor = shouldDisableColor(noColor, os.Getenv)

	pal := PaletteForExam(examID)
	r := newThemeRenderer(noColor, os.Getenv)

	t := Theme{
		ExamID:        strings.ToLower(strings.TrimSpace(examID)),
		Palette:       pal,
		NoColor:       noColor,
		renderer:      r,
		Primary:       lipgloss.AdaptiveColor{Light: pal.LightPrimaryHex, Dark: pal.PrimaryHex},
		Secondary:     lipgloss.AdaptiveColor{Light: pal.LightSecondaryHex, Dark: pal.SecondaryHex},
		AccentBg:      lipgloss.AdaptiveColor{Light: pal.LightAccentBgHex, Dark: pal.AccentBgHex},
		BadgeText:     lipgloss.AdaptiveColor{Light: pal.LightBadgeTextHex, Dark: pal.BadgeTextHex},
		TextPrimary:   lipgloss.AdaptiveColor{Light: "#0F172A", Dark: "#F1F5F9"},
		TextSecondary: lipgloss.AdaptiveColor{Light: "#334155", Dark: "#CBD5E1"},
		TextMuted:     lipgloss.AdaptiveColor{Light: "#475569", Dark: "#94A3B8"},
		TextDim:       lipgloss.AdaptiveColor{Light: "#64748B", Dark: "#64748B"},
		MutedBg:       lipgloss.AdaptiveColor{Light: "#E2E8F0", Dark: "#1E293B"},
		BorderSubtle:  lipgloss.AdaptiveColor{Light: "#CBD5E1", Dark: "#334155"},
		BorderMuted:   lipgloss.AdaptiveColor{Light: "#94A3B8", Dark: "#475569"},
		Success:       lipgloss.AdaptiveColor{Light: "#15803D", Dark: "#4ADE80"},
		SuccessBg:     lipgloss.AdaptiveColor{Light: "#DCFCE7", Dark: "#0F2D1E"},
		Error:         lipgloss.AdaptiveColor{Light: "#BE123C", Dark: "#FB7185"},
		ErrorBg:       lipgloss.AdaptiveColor{Light: "#FFE4E6", Dark: "#33121B"},
		Warning:       lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#FBBF24"},
		WarningBg:     lipgloss.AdaptiveColor{Light: "#FEF3C7", Dark: "#33240C"},
		Info:          lipgloss.AdaptiveColor{Light: "#0369A1", Dark: "#38BDF8"},
		InfoBg:        lipgloss.AdaptiveColor{Light: "#E0F2FE", Dark: "#0F2537"},
	}

	if noColor {
		t.initNoColorStyles()
	} else {
		t.initColorStyles()
	}
	return t
}

func (t *Theme) newStyle() lipgloss.Style {
	return t.renderer.NewStyle()
}

func (t *Theme) initColorStyles() {
	t.AppHeader = t.newStyle().
		Bold(true).
		Foreground(t.TextPrimary)

	t.ExamPill = t.newStyle().
		Bold(true).
		Foreground(t.BadgeText).
		Background(t.Primary).
		Padding(0, 1)

	t.ModePill = t.newStyle().
		Bold(true).
		Foreground(t.Secondary).
		Background(t.AccentBg).
		Padding(0, 1)

	t.MutedPill = t.newStyle().
		Foreground(t.TextSecondary).
		Background(t.MutedBg).
		Padding(0, 1)

	t.FlagPill = t.newStyle().
		Bold(true).
		Foreground(lipgloss.AdaptiveColor{Light: "#FFFFFF", Dark: "#1C1206"}).
		Background(t.Warning).
		Padding(0, 1)

	t.Title = t.newStyle().
		Bold(true).
		Foreground(t.Primary)

	t.Subtitle = t.newStyle().
		Foreground(t.TextMuted)

	t.SectionHeading = t.newStyle().
		Bold(true).
		Foreground(t.Secondary)

	t.Body = t.newStyle().
		Foreground(t.TextPrimary)

	t.Muted = t.newStyle().
		Foreground(t.TextMuted)

	t.Dim = t.newStyle().
		Foreground(t.TextDim)

	t.KeyCap = t.newStyle().
		Bold(true).
		Foreground(t.Primary)

	t.KeyDesc = t.newStyle().
		Foreground(t.TextMuted)

	t.Card = t.newStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(t.BorderSubtle).
		Padding(0, 1)

	t.CardActive = t.newStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(t.Primary).
		Padding(0, 1)

	t.CardAccent = t.newStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(t.Secondary).
		Padding(0, 1)

	leftBorder := lipgloss.Border{Left: "┃"}
	t.CalloutGist = t.newStyle().
		Border(leftBorder, false, false, false, true).
		BorderForeground(t.Primary).
		PaddingLeft(1)

	t.CalloutMind = t.newStyle().
		Border(leftBorder, false, false, false, true).
		BorderForeground(t.Secondary).
		PaddingLeft(1)

	t.CalloutWarn = t.newStyle().
		Border(leftBorder, false, false, false, true).
		BorderForeground(t.Warning).
		PaddingLeft(1)

	t.CalloutInfo = t.newStyle().
		Border(leftBorder, false, false, false, true).
		BorderForeground(t.Info).
		PaddingLeft(1)

	t.SuccessBadge = t.newStyle().
		Bold(true).
		Foreground(lipgloss.AdaptiveColor{Light: "#FFFFFF", Dark: "#052E16"}).
		Background(t.Success).
		Padding(0, 1)

	t.ErrorBadge = t.newStyle().
		Bold(true).
		Foreground(lipgloss.AdaptiveColor{Light: "#FFFFFF", Dark: "#2A0610"}).
		Background(t.Error).
		Padding(0, 1)

	t.WarningBadge = t.newStyle().
		Bold(true).
		Foreground(lipgloss.AdaptiveColor{Light: "#FFFFFF", Dark: "#1F1303"}).
		Background(t.Warning).
		Padding(0, 1)

	t.InfoBadge = t.newStyle().
		Bold(true).
		Foreground(lipgloss.AdaptiveColor{Light: "#FFFFFF", Dark: "#051C2C"}).
		Background(t.Info).
		Padding(0, 1)

	t.SuccessText = t.newStyle().Bold(true).Foreground(t.Success)
	t.ErrorText = t.newStyle().Bold(true).Foreground(t.Error)
	t.WarningText = t.newStyle().Bold(true).Foreground(t.Warning)
	t.InfoText = t.newStyle().Bold(true).Foreground(t.Info)
}

func (t *Theme) initNoColorStyles() {
	plain := t.newStyle()
	t.AppHeader = plain
	t.ExamPill = plain.Padding(0, 1)
	t.ModePill = plain.Padding(0, 1)
	t.MutedPill = plain.Padding(0, 1)
	t.FlagPill = plain.Padding(0, 1)
	t.Title = plain
	t.Subtitle = plain
	t.SectionHeading = plain
	t.Body = plain
	t.Muted = plain
	t.Dim = plain
	t.KeyCap = plain
	t.KeyDesc = plain

	t.Card = plain.Border(lipgloss.RoundedBorder()).Padding(0, 1)
	t.CardActive = plain.Border(lipgloss.DoubleBorder()).Padding(0, 1)
	t.CardAccent = plain.Border(lipgloss.RoundedBorder()).Padding(0, 1)

	leftBorder := lipgloss.Border{Left: "|"}
	t.CalloutGist = plain.Border(leftBorder, false, false, false, true).PaddingLeft(1)
	t.CalloutMind = plain.Border(leftBorder, false, false, false, true).PaddingLeft(1)
	t.CalloutWarn = plain.Border(leftBorder, false, false, false, true).PaddingLeft(1)
	t.CalloutInfo = plain.Border(leftBorder, false, false, false, true).PaddingLeft(1)

	t.SuccessBadge = plain
	t.ErrorBadge = plain
	t.WarningBadge = plain
	t.InfoBadge = plain
	t.SuccessText = plain
	t.ErrorText = plain
	t.WarningText = plain
	t.InfoText = plain
}

// Pill formats a badge string cleanly, wrapping with brackets in NO_COLOR mode.
func (t Theme) Pill(style lipgloss.Style, label string) string {
	if t.NoColor {
		return "[" + label + "]"
	}
	return style.Render(label)
}

// RenderProgressBar renders a smooth horizontal gradient progress bar using the exam's
// signature Primary->Secondary colors, or crisp plain ASCII blocks when NoColor is enabled.
func (t Theme) RenderProgressBar(percent float64, width int) string {
	if width < 4 {
		width = 4
	}
	if percent < 0 {
		percent = 0
	}
	if percent > 1 {
		percent = 1
	}
	filled := int(math.Round(percent * float64(width)))
	if filled > width {
		filled = width
	}
	if t.NoColor {
		return "[" + strings.Repeat("#", filled) + strings.Repeat("-", width-filled) + "]"
	}

	startHex, endHex := t.Palette.PrimaryHex, t.Palette.SecondaryHex
	if !t.renderer.HasDarkBackground() {
		startHex, endHex = t.Palette.LightPrimaryHex, t.Palette.LightSecondaryHex
	}
	r1, g1, b1 := parseHexColor(startHex)
	r2, g2, b2 := parseHexColor(endHex)

	var sb strings.Builder
	for i := 0; i < filled; i++ {
		frac := 0.0
		if width > 1 {
			frac = float64(i) / float64(width-1)
		}
		cr := uint8(math.Round(float64(r1) + (float64(r2)-float64(r1))*frac))
		cg := uint8(math.Round(float64(g1) + (float64(g2)-float64(g1))*frac))
		cb := uint8(math.Round(float64(b1) + (float64(b2)-float64(b1))*frac))
		hex := fmt.Sprintf("#%02X%02X%02X", cr, cg, cb)
		sb.WriteString(t.newStyle().Foreground(lipgloss.Color(hex)).Render("━"))
	}
	if empty := width - filled; empty > 0 {
		sb.WriteString(t.newStyle().Foreground(t.BorderSubtle).Render(strings.Repeat("─", empty)))
	}
	return sb.String()
}

func parseHexColor(hex string) (uint8, uint8, uint8) {
	hex = strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(hex) != 6 {
		return 91, 141, 239
	}
	var r, g, b uint8
	_, _ = fmt.Sscanf(hex, "%02x%02x%02x", &r, &g, &b)
	return r, g, b
}

// RenderAccuracyBar renders a semantic colored accuracy bar (green >=75%, amber >=60%, red <60%).
func (t Theme) RenderAccuracyBar(accuracy float64, width int) string {
	if width < 4 {
		width = 4
	}
	pct := accuracy / 100.0
	if pct < 0 {
		pct = 0
	}
	if pct > 1 {
		pct = 1
	}
	filled := int(math.Round(pct * float64(width)))
	if filled > width {
		filled = width
	}
	if t.NoColor {
		return "[" + strings.Repeat("=", filled) + strings.Repeat(".", width-filled) + "]"
	}
	fillColor := t.Error
	switch {
	case accuracy >= 75:
		fillColor = t.Success
	case accuracy >= 60:
		fillColor = t.Warning
	}
	filledStr := t.newStyle().Foreground(fillColor).Render(strings.Repeat("━", filled))
	emptyStr := t.newStyle().Foreground(t.BorderSubtle).Render(strings.Repeat("─", width-filled))
	return filledStr + emptyStr
}

// RenderScoreGauge renders an ISC2 0..1000 scaled-score gauge with a clear passing threshold tick.
func (t Theme) RenderScoreGauge(score, passing, maxScore, width int) string {
	if maxScore <= 0 {
		maxScore = 1000
	}
	if passing <= 0 || passing >= maxScore {
		passing = 700
	}
	if width < 20 {
		width = 20
	}

	fillPos := int(math.Round((float64(score) / float64(maxScore)) * float64(width)))
	if fillPos < 0 {
		fillPos = 0
	}
	if fillPos > width {
		fillPos = width
	}
	passPos := int(math.Round((float64(passing) / float64(maxScore)) * float64(width)))
	if passPos < 1 {
		passPos = 1
	}
	if passPos >= width {
		passPos = width - 1
	}

	var bar strings.Builder
	for i := 0; i < width; i++ {
		if i == passPos {
			if t.NoColor {
				bar.WriteString("|")
			} else {
				bar.WriteString(t.newStyle().Bold(true).Foreground(t.Secondary).Render("┃"))
			}
			continue
		}
		if i < fillPos {
			if t.NoColor {
				bar.WriteString("#")
			} else {
				col := t.Error
				if score >= passing {
					col = t.Success
				} else if score >= passing-80 {
					col = t.Warning
				}
				bar.WriteString(t.newStyle().Foreground(col).Render("█"))
			}
		} else {
			if t.NoColor {
				bar.WriteString("-")
			} else {
				bar.WriteString(t.newStyle().Foreground(t.BorderSubtle).Render("░"))
			}
		}
	}

	// Build scale line underneath: 0 ... 700 PASS ... 1000
	passLabel := fmt.Sprintf("▲ %d PASS", passing)
	passLabelW := lipgloss.Width(passLabel)
	leftPad := passPos - 1
	if leftPad < 2 {
		leftPad = 2
	}
	maxLabel := fmt.Sprintf("%d", maxScore)
	maxLabelW := lipgloss.Width(maxLabel)

	rightGap := width - (1 + leftPad + passLabelW + maxLabelW)
	if rightGap < 1 {
		leftPad = maxInt(1, width-1-passLabelW-maxLabelW-1)
		rightGap = maxInt(1, width-1-leftPad-passLabelW-maxLabelW)
	}

	scale := "0" + strings.Repeat(" ", leftPad) + passLabel + strings.Repeat(" ", rightGap) + maxLabel
	if !t.NoColor {
		scale = t.Dim.Render("0") +
			strings.Repeat(" ", leftPad) +
			t.newStyle().Bold(true).Foreground(t.Secondary).Render(passLabel) +
			strings.Repeat(" ", rightGap) +
			t.Dim.Render(maxLabel)
	}
	return bar.String() + "\n" + scale
}

// RenderDifficultyPips renders 1..5 difficulty pips (●●●○○).
func (t Theme) RenderDifficultyPips(difficulty int) string {
	if difficulty < 1 {
		difficulty = 1
	}
	if difficulty > 5 {
		difficulty = 5
	}
	filled := strings.Repeat("●", difficulty)
	empty := strings.Repeat("○", 5-difficulty)
	if t.NoColor {
		return filled + empty
	}
	col := t.Success
	switch {
	case difficulty >= 4:
		col = t.Error
	case difficulty == 3:
		col = t.Warning
	}
	return t.newStyle().Foreground(col).Render(filled) + t.Dim.Render(empty)
}

// RenderConfidencePill renders the learner's confidence indicator (High ●●● / Medium ●●○ / Low ●○○).
func (t Theme) RenderConfidencePill(conf model.Confidence) string {
	if conf == "" {
		conf = model.ConfidenceMedium
	}
	var pips string
	var col lipgloss.TerminalColor
	switch conf {
	case model.ConfidenceHigh:
		pips = "●●●"
		col = t.Success
	case model.ConfidenceLow:
		pips = "●○○"
		col = t.Error
	default:
		pips = "●●○"
		col = t.Warning
	}
	label := fmt.Sprintf("%s %s", conf.Label(), pips)
	if t.NoColor {
		return "[" + label + "]"
	}
	return t.newStyle().Bold(true).Foreground(col).Render(label)
}

// RenderOutcomeBadge renders the confidence calibration badge for a submitted answer.
func (t Theme) RenderOutcomeBadge(outcome model.CalibrationOutcome) string {
	switch outcome {
	case model.OutcomeMastered:
		return t.Pill(t.SuccessBadge, "✓ MASTERED")
	case model.OutcomeLuckyGuess:
		return t.Pill(t.WarningBadge, "▲ LUCKY GUESS")
	case model.OutcomeDangerousMisconception:
		return t.Pill(t.ErrorBadge, "! DANGEROUS MISCONCEPTION")
	case model.OutcomeKnowledgeGap:
		return t.Pill(t.InfoBadge, "◇ KNOWLEDGE GAP")
	default:
		return t.Pill(t.MutedPill, strings.ToUpper(string(outcome)))
	}
}

// RenderReadinessBadge renders READY / BORDERLINE / NEEDS WORK / NOT STARTED.
func (t Theme) RenderReadinessBadge(verdict model.ReadinessVerdict) string {
	switch verdict {
	case model.VerdictReady:
		return t.Pill(t.SuccessBadge, "✓ "+verdict.Label())
	case model.VerdictBorderline:
		return t.Pill(t.WarningBadge, "▲ "+verdict.Label())
	case model.VerdictNeedsWork:
		return t.Pill(t.ErrorBadge, "✗ "+verdict.Label())
	default:
		return t.Pill(t.MutedPill, "· "+verdict.Label())
	}
}

// RenderDomainStatus renders a compact colored domain status tag.
func (t Theme) RenderDomainStatus(status model.DomainStatus) string {
	switch status {
	case model.DomainStrong:
		if t.NoColor {
			return "✓ Strong"
		}
		return t.SuccessText.Render("✓ Strong")
	case model.DomainBorderline:
		if t.NoColor {
			return "▲ Borderline"
		}
		return t.WarningText.Render("▲ Borderline")
	case model.DomainWeak:
		if t.NoColor {
			return "✗ Weak — Drill First"
		}
		return t.ErrorText.Render("✗ Weak — Drill First")
	default:
		return t.Dim.Render("· Untested")
	}
}

// keyHint pairs a keycap and concise action description for footer bars.
type keyHint struct {
	Key  string
	Desc string
}

// RenderFooter renders a crisp single-line keybinding footer fitted to width.
func (t Theme) RenderFooter(hints []keyHint, width int) string {
	if width <= 0 {
		width = 80
	}
	sep := " · "
	if !t.NoColor {
		sep = t.Dim.Render(" · ")
	}
	sepW := 3

	var parts []string
	used := 0
	for _, h := range hints {
		var item string
		if t.NoColor {
			item = fmt.Sprintf("[%s] %s", h.Key, h.Desc)
		} else {
			item = t.KeyCap.Render("["+h.Key+"]") + " " + t.KeyDesc.Render(h.Desc)
		}
		itemW := lipgloss.Width(item)
		addW := itemW
		if len(parts) > 0 {
			addW += sepW
		}
		if used+addW > width && len(parts) > 0 {
			break
		}
		parts = append(parts, item)
		used += addW
	}
	line := strings.Join(parts, sep)
	if !t.NoColor {
		div := t.Dim.Render(strings.Repeat("─", width))
		return div + "\n" + line
	}
	return strings.Repeat("-", width) + "\n" + line
}

// RenderTopBar renders a crisp header row with left content and right-aligned metadata.
func (t Theme) RenderTopBar(left, right string, width int) string {
	if width <= 0 {
		width = 80
	}
	leftW := lipgloss.Width(left)
	rightW := lipgloss.Width(right)
	gap := width - leftW - rightW
	if gap < 1 {
		// Fit cleanly without wrapping by truncating right if necessary.
		if leftW+2 < width {
			right = Truncate(right, width-leftW-2)
			rightW = lipgloss.Width(right)
			gap = maxInt(1, width-leftW-rightW)
		} else {
			return Truncate(left, width)
		}
	}
	return left + strings.Repeat(" ", gap) + right
}

// Divider returns a full-width horizontal rule.
func (t Theme) Divider(width int) string {
	if width < 1 {
		width = 1
	}
	if t.NoColor {
		return strings.Repeat("-", width)
	}
	return t.newStyle().Foreground(t.BorderSubtle).Render(strings.Repeat("─", width))
}

// FormatDuration formats a timer duration as MM:SS or H:MM:SS.
func FormatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	totalSec := int(math.Ceil(d.Seconds()))
	h := totalSec / 3600
	m := (totalSec % 3600) / 60
	s := totalSec % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

// WrapText wraps plain text cleanly at word boundaries to maxWidth display columns,
// preserving explicit newlines and never producing lines wider than maxWidth.
func WrapText(s string, maxWidth int) string {
	if maxWidth <= 4 {
		return s
	}
	paragraphs := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(paragraphs))
	for _, para := range paragraphs {
		if strings.TrimSpace(para) == "" {
			out = append(out, "")
			continue
		}
		words := strings.Fields(para)
		var line strings.Builder
		lineW := 0
		for _, w := range words {
			wW := lipgloss.Width(w)
			if wW > maxWidth {
				if lineW > 0 {
					out = append(out, line.String())
					line.Reset()
					lineW = 0
				}
				chunks := splitHard(w, maxWidth)
				for i, c := range chunks {
					if i < len(chunks)-1 {
						out = append(out, c)
					} else {
						line.WriteString(c)
						lineW = lipgloss.Width(c)
					}
				}
				continue
			}
			if lineW == 0 {
				line.WriteString(w)
				lineW = wW
			} else if lineW+1+wW <= maxWidth {
				line.WriteByte(' ')
				line.WriteString(w)
				lineW += 1 + wW
			} else {
				out = append(out, line.String())
				line.Reset()
				line.WriteString(w)
				lineW = wW
			}
		}
		if lineW > 0 {
			out = append(out, line.String())
		}
	}
	return strings.Join(out, "\n")
}

func splitHard(s string, maxWidth int) []string {
	if maxWidth < 1 {
		return []string{s}
	}
	var out []string
	var cur strings.Builder
	curW := 0
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if rw < 1 {
			rw = 1
		}
		if curW+rw > maxWidth && curW > 0 {
			out = append(out, cur.String())
			cur.Reset()
			curW = 0
		}
		cur.WriteRune(r)
		curW += rw
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// Truncate truncates plain or ANSI-styled text to at most maxWidth display columns,
// appending '…' if cut while preserving ANSI escape sequences cleanly.
func Truncate(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxWidth {
		return s
	}
	if maxWidth == 1 {
		return "…"
	}

	var b strings.Builder
	w := 0
	hasANSI := false
	i := 0
	for i < len(s) {
		if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == '[' {
			// Copy entire CSI escape sequence without adding display width.
			hasANSI = true
			j := i + 2
			for j < len(s) && !(s[j] >= 0x40 && s[j] <= 0x7E) {
				j++
			}
			if j < len(s) {
				j++
			}
			b.WriteString(s[i:j])
			i = j
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		rw := lipgloss.Width(string(r))
		if w+rw > maxWidth-1 {
			break
		}
		b.WriteRune(r)
		w += rw
		i += size
	}
	b.WriteRune('…')
	if hasANSI {
		b.WriteString("\x1b[0m")
	}
	return b.String()
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
