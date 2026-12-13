package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"isc2prep/internal/engine"
	"isc2prep/internal/model"
)

type styler struct {
	color bool
}

func (s styler) wrap(code, text string) string {
	if !s.color {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func (s styler) bold(t string) string   { return s.wrap("1", t) }
func (s styler) dim(t string) string    { return s.wrap("2", t) }
func (s styler) cyan(t string) string   { return s.wrap("1;36", t) }
func (s styler) blue(t string) string   { return s.wrap("1;34", t) }
func (s styler) green(t string) string  { return s.wrap("1;32", t) }
func (s styler) yellow(t string) string { return s.wrap("1;33", t) }
func (s styler) red(t string) string    { return s.wrap("1;31", t) }

func (s styler) verdict(v model.ReadinessVerdict) string {
	switch v {
	case model.VerdictReady:
		return s.green(v.Label())
	case model.VerdictBorderline:
		return s.yellow(v.Label())
	case model.VerdictNeedsWork:
		return s.red(v.Label())
	default:
		return s.dim(v.Label())
	}
}

func (s styler) domainStatus(st model.DomainStatus) string {
	switch st {
	case model.DomainStrong:
		return s.green("Strong")
	case model.DomainBorderline:
		return s.yellow("Borderline")
	case model.DomainWeak:
		return s.red("Weak")
	default:
		return s.dim("Untested")
	}
}

func progressBar(pct float64, width int) string {
	if width <= 0 {
		width = 16
	}
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	filled := int((pct/100.0)*float64(width) + 0.5)
	if filled > width {
		filled = width
	}
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}

// CSSPNoticePlain returns the concise banner text used for the TUI notice on --exam cssp.
func CSSPNoticePlain() string {
	return `ISC2 has no "CSSP" exam — try CCSP (Cloud), CSSLP (AppSec), or SSCP (SecOps) below.`
}

// WriteCSSPMessage writes a friendly CLI explanation when the user passes --exam cssp.
func WriteCSSPMessage(w io.Writer, color bool) {
	st := styler{color: color}
	fmt.Fprintln(w, st.yellow(`Note: ISC2 does not offer a "CSSP" certification.`))
	fmt.Fprintln(w)
	fmt.Fprintln(w, "You likely meant one of these official ISC2 certifications:")
	fmt.Fprintf(w, "  %s  Certified Cloud Security Professional (Cloud architecture, data, ops & legal)\n", st.cyan("ccsp "))
	fmt.Fprintf(w, "  %s  Certified Secure Software Lifecycle Professional (AppSec & Secure SDLC)\n", st.cyan("csslp"))
	fmt.Fprintf(w, "  %s  Systems Security Certified Practitioner (Hands-on security operations)\n", st.cyan("sscp "))
	fmt.Fprintf(w, "  %s  Certified Information Systems Security Professional (Broad security leadership)\n", st.cyan("cissp"))
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Examples:")
	fmt.Fprintln(w, "  isc2 --exam ccsp                 Launch CCSP Guided Study")
	fmt.Fprintln(w, "  isc2 --exam csslp --mode gist    Explore CSSLP Domains & The Gist")
	fmt.Fprintln(w, "  isc2 --exam sscp --mode cat      Run an adaptive SSCP CAT simulation")
	fmt.Fprintln(w, "  isc2                             Open the interactive exam picker")
}

// WriteHelp prints clean POSIX/GNU help text.
func WriteHelp(w io.Writer, version string, color bool) {
	st := styler{color: color}
	fmt.Fprintf(w, "%s — Interactive UNIX CLI & TUI Exam Prep for ISC2 Certifications (%s)\n\n", st.bold("isc2"), version)
	fmt.Fprintln(w, st.bold("USAGE"))
	fmt.Fprintln(w, "  isc2 [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, st.bold("SUPPORTED EXAMS"))
	fmt.Fprintln(w, "  cissp   Certified Information Systems Security Professional (8 domains, CAT)")
	fmt.Fprintln(w, "  ccsp    Certified Cloud Security Professional (6 domains, CAT)")
	fmt.Fprintln(w, "  csslp   Certified Secure Software Lifecycle Professional (8 domains)")
	fmt.Fprintln(w, "  sscp    Systems Security Certified Practitioner (7 domains, CAT)")
	fmt.Fprintln(w)
	fmt.Fprintln(w, st.bold("SESSION FLAGS (Interactive TUI)"))
	fmt.Fprintln(w, "  -e, --exam <id>         Select exam directly (cissp|ccsp|csslp|sscp); omit for picker")
	fmt.Fprintln(w, "  -m, --mode <mode>       Session mode: study, exam, cat, drill, gist, review")
	fmt.Fprintln(w, "  -d, --domain <num>      Filter questions, domain details (-D), or gist sheet to one domain number")
	fmt.Fprintln(w, "  -n, --count <num>       Number of questions (smart defaults: 15 study/drill, 25 exam/cat)")
	fmt.Fprintln(w, "      --timed             Enable exam countdown timer in study/drill modes (always on in exam/cat)")
	fmt.Fprintln(w, "      --no-color          Disable ANSI colors (also honors NO_COLOR, CLICOLOR=0, TERM=dumb)")
	fmt.Fprintln(w, "      --non-interactive   Never launch the TUI (print text output / exit cleanly)")
	fmt.Fprintln(w, "      --data-dir <path>   Override local progress directory (default: OS-native app data dir)")
	fmt.Fprintln(w)
	fmt.Fprintln(w, st.bold("NON-INTERACTIVE UNIX COMMANDS (stdout, pipe-friendly)"))
	fmt.Fprintln(w, "      --list-exams        List supported ISC2 exams, formats, domains, and bank counts")
	fmt.Fprintln(w, "  -D, --list-domains      List official ISC2 domains & exam weights (alias: --domains; use with -e, optional -d)")
	fmt.Fprintln(w, "      --stats             Show mastery dashboard, scaled readiness, weak domains & SM-2 due counts")
	fmt.Fprintln(w, "      --gist-sheet        Print a formatted 'The Gist' study sheet (use with -e and optional -d)")
	fmt.Fprintln(w, "      --export <path>     Export progress & missed-question study guide (.md or .json)")
	fmt.Fprintln(w, "      --reset-progress    Reset saved progress (for -e <exam>, or all exams if omitted)")
	fmt.Fprintln(w, "      --json              Output machine-readable JSON for --list-exams, --list-domains, --stats")
	fmt.Fprintln(w, "  -v, --version           Print version information")
	fmt.Fprintln(w, "  -h, --help              Show this help message")
	fmt.Fprintln(w)
	fmt.Fprintln(w, st.bold("ENVIRONMENT"))
	fmt.Fprintln(w, "  ISC2_DATA_DIR           Override progress directory (takes precedence over XDG_DATA_HOME)")
	fmt.Fprintln(w, "  XDG_DATA_HOME           Optional XDG base dir ($XDG_DATA_HOME/isc2); otherwise OS default:")
	fmt.Fprintln(w, "                          macOS ~/Library/Application Support/isc2, Linux/WSL ~/.local/share/isc2")
	fmt.Fprintln(w, "  NO_COLOR                Disable ANSI colors when set to any non-empty value")
	fmt.Fprintln(w, "  CLICOLOR                Set to 0 to disable ANSI colors (macOS/BSD convention)")
	fmt.Fprintln(w)
	fmt.Fprintln(w, st.bold("EXAMPLES"))
	fmt.Fprintln(w, "  isc2                                   Launch the interactive Home & Exam Picker")
	fmt.Fprintln(w, "  isc2 -e cissp -D                       List CISSP official domains & weights (alias: --list-domains)")
	fmt.Fprintln(w, "  isc2 -e cissp -D -d 1                  Show CISSP Domain 1 gist & official ISC2 objectives")
	fmt.Fprintln(w, "  isc2 -e cissp -m cat -n 20             Run a 20-question adaptive CISSP CAT simulation")
	fmt.Fprintln(w, "  isc2 -e ccsp -m gist                   Open CCSP Domain & 'The Gist' Concept Explorer")
	fmt.Fprintln(w, "  isc2 -e csslp -m study -d 1 -n 10      Study CSSLP Domain 1 with immediate feedback")
	fmt.Fprintln(w, "  isc2 --gist-sheet -e cissp -d 1        Print CISSP Domain 1 quick-reference sheet")
	fmt.Fprintln(w, "  isc2 --stats --json | jq .             Inspect progress metrics in JSON")
}

// WriteListExams renders --list-exams as plain/ANSI text or JSON.
func WriteListExams(w io.Writer, exams []*model.Exam, asJSON, color bool) error {
	type examItem struct {
		ID               string `json:"id"`
		Name             string `json:"name"`
		FullName         string `json:"full_name"`
		Tagline          string `json:"tagline"`
		OutlineEffective string `json:"outline_effective"`
		Format           string `json:"format"`
		MinQuestions     int    `json:"min_questions"`
		MaxQuestions     int    `json:"max_questions"`
		DurationMinutes  int    `json:"duration_minutes"`
		PassingScore     int    `json:"passing_score"`
		MaxScore         int    `json:"max_score"`
		DomainCount      int    `json:"domain_count"`
		QuestionCount    int    `json:"question_count"`
	}

	items := make([]examItem, 0, len(exams))
	for _, ex := range exams {
		items = append(items, examItem{
			ID:               ex.ID,
			Name:             ex.Name,
			FullName:         ex.FullName,
			Tagline:          ex.Tagline,
			OutlineEffective: ex.OutlineEffective,
			Format:           ex.ExamInfo.Format,
			MinQuestions:     ex.ExamInfo.MinQuestions,
			MaxQuestions:     ex.ExamInfo.MaxQuestions,
			DurationMinutes:  ex.ExamInfo.DurationMinutes,
			PassingScore:     ex.PassingThreshold(),
			MaxScore:         ex.MaxScaledScore(),
			DomainCount:      len(ex.Domains),
			QuestionCount:    len(ex.Questions),
		})
	}

	if asJSON {
		return writeJSON(w, items)
	}

	st := styler{color: color}
	fmt.Fprintln(w, st.bold("Supported ISC2 Certifications"))
	fmt.Fprintln(w, strings.Repeat("─", 88))
	fmt.Fprintf(w, "%-7s %-8s %-8s %-9s %-10s %-11s %s\n",
		"ID", "FORMAT", "DOMAINS", "BANK QS", "DURATION", "PASSING", "FULL NAME")
	fmt.Fprintln(w, strings.Repeat("─", 88))
	for _, it := range items {
		fmt.Fprintf(w, "%s %-8s %-8d %-9d %-10s %-11s %s\n",
			st.cyan(fmt.Sprintf("%-7s", it.ID)),
			it.Format,
			it.DomainCount,
			it.QuestionCount,
			fmt.Sprintf("%dm", it.DurationMinutes),
			fmt.Sprintf("%d/%d", it.PassingScore, it.MaxScore),
			it.FullName,
		)
	}
	fmt.Fprintln(w, strings.Repeat("─", 88))
	fmt.Fprintln(w, st.dim("Tip: Run 'isc2 -e <id>' to launch interactive prep, or 'isc2 -e <id> -D' for official domains & weights."))
	return nil
}

// WriteListDomains renders -D / --domains / --list-domains for one or all exams,
// or a detailed single-domain breakdown when domainFilter > 0.
func WriteListDomains(w io.Writer, exams []*model.Exam, domainFilter int, asJSON, color bool) error {
	type domainJSON struct {
		ID                 int      `json:"id"`
		Code               string   `json:"code"`
		Name               string   `json:"name"`
		WeightPercent      int      `json:"weight_percent"`
		QuestionCount      int      `json:"question_count"`
		ConceptCount       int      `json:"concept_count"`
		ObjectiveCount     int      `json:"objective_count"`
		Gist               string   `json:"gist"`
		OfficialObjectives []string `json:"official_objectives,omitempty"`
	}
	type examDomainsJSON struct {
		ID               string       `json:"id"`
		Name             string       `json:"name"`
		FullName         string       `json:"full_name"`
		OutlineEffective string       `json:"outline_effective"`
		Domains          []domainJSON `json:"domains"`
	}

	payload := make([]examDomainsJSON, 0, len(exams))
	for _, ex := range exams {
		qCounts := make(map[int]int)
		for _, q := range ex.Questions {
			qCounts[q.DomainID]++
		}
		ed := examDomainsJSON{
			ID:               ex.ID,
			Name:             ex.Name,
			FullName:         ex.FullName,
			OutlineEffective: ex.OutlineEffective,
			Domains:          make([]domainJSON, 0, len(ex.Domains)),
		}
		for _, d := range ex.Domains {
			if domainFilter > 0 && d.ID != domainFilter {
				continue
			}
			objs := make([]string, len(d.OfficialObjectives))
			copy(objs, d.OfficialObjectives)
			ed.Domains = append(ed.Domains, domainJSON{
				ID:                 d.ID,
				Code:               d.Code,
				Name:               d.Name,
				WeightPercent:      d.WeightPercent,
				QuestionCount:      qCounts[d.ID],
				ConceptCount:       len(d.KeyConcepts),
				ObjectiveCount:     len(d.OfficialObjectives),
				Gist:               d.Gist,
				OfficialObjectives: objs,
			})
		}
		payload = append(payload, ed)
	}

	if asJSON {
		if len(payload) == 1 {
			return writeJSON(w, payload[0])
		}
		return writeJSON(w, payload)
	}

	st := styler{color: color}

	// Detailed single-domain view when -d <num> is passed alongside -D / --list-domains.
	if domainFilter > 0 {
		for _, ed := range payload {
			if len(ed.Domains) == 0 {
				continue
			}
			d := ed.Domains[0]
			fmt.Fprintf(w, "%s — %s", st.bold(ed.Name), ed.FullName)
			if ed.OutlineEffective != "" {
				fmt.Fprintf(w, " %s", st.dim("(Outline effective: "+ed.OutlineEffective+")"))
			}
			fmt.Fprintln(w)
			fmt.Fprintln(w, strings.Repeat("─", 84))
			fmt.Fprintf(w, "%s  %s  %s\n",
				st.cyan(fmt.Sprintf("[%s]", d.Code)),
				st.bold(d.Name),
				st.dim(fmt.Sprintf("(Official Weight: %d%%)", d.WeightPercent)),
			)
			fmt.Fprintf(w, "%s\n\n",
				st.dim(fmt.Sprintf("Domain ID: %d  |  Bank Questions: %d  |  Key Concept Cards: %d  |  Official Objectives: %d",
					d.ID, d.QuestionCount, d.ConceptCount, d.ObjectiveCount)),
			)
			if d.Gist != "" {
				fmt.Fprintf(w, "%s %s\n\n", st.yellow("THE GIST:"), d.Gist)
			}
			if len(d.OfficialObjectives) > 0 {
				fmt.Fprintln(w, st.bold("OFFICIAL ISC2 OBJECTIVES"))
				for _, obj := range d.OfficialObjectives {
					fmt.Fprintf(w, "  • %s\n", obj)
				}
				fmt.Fprintln(w)
			}
			fmt.Fprintln(w, strings.Repeat("─", 84))
			fmt.Fprintln(w, st.dim(fmt.Sprintf("Tip: run 'isc2 -e %s -d %d' to study this domain, or 'isc2 --gist-sheet -e %s -d %d' for concept cards.",
				ed.ID, d.ID, ed.ID, d.ID)))
		}
		return nil
	}

	for idx, ed := range payload {
		if idx > 0 {
			fmt.Fprintln(w)
		}
		fmt.Fprintf(w, "%s — %s", st.bold(ed.Name), ed.FullName)
		if ed.OutlineEffective != "" {
			fmt.Fprintf(w, " %s", st.dim("(Outline effective: "+ed.OutlineEffective+")"))
		}
		fmt.Fprintln(w)
		fmt.Fprintln(w, strings.Repeat("─", 84))
		fmt.Fprintf(w, "%-5s %-50s %7s %8s %8s\n", "CODE", "OFFICIAL ISC2 DOMAIN", "WEIGHT", "BANK QS", "CARDS")
		fmt.Fprintln(w, strings.Repeat("─", 84))
		totalWeight, totalQs, totalCards := 0, 0, 0
		for _, d := range ed.Domains {
			totalWeight += d.WeightPercent
			totalQs += d.QuestionCount
			totalCards += d.ConceptCount
			fmt.Fprintf(w, "%s %-50s %6d%% %8d %8d\n",
				st.cyan(fmt.Sprintf("%-5s", d.Code)),
				truncate(d.Name, 50),
				d.WeightPercent,
				d.QuestionCount,
				d.ConceptCount,
			)
		}
		fmt.Fprintln(w, strings.Repeat("─", 84))
		fmt.Fprintf(w, "%-56s %6d%% %8d %8d\n", "TOTAL", totalWeight, totalQs, totalCards)
		if len(payload) == 1 && len(ed.Domains) > 0 {
			fmt.Fprintln(w, st.dim(fmt.Sprintf("Tip: run 'isc2 -e %s -d <1-%d>' to focus on one domain, or add '-d <num>' here for official objectives.",
				ed.ID, len(ed.Domains))))
		}
	}
	if len(payload) > 1 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, st.dim("Tip: pass '-e <id> -D -d <num>' to inspect a specific domain's official objectives."))
	}
	return nil
}

// WriteStats renders --stats as plain/ANSI dashboard or JSON.
func WriteStats(w io.Writer, exams []*model.Exam, store *engine.Store, now time.Time, asJSON, color bool) error {
	summaries := make([]model.ExamSummary, 0, len(exams))
	for _, ex := range exams {
		summaries = append(summaries, store.ExamSummary(ex, now))
	}

	if asJSON {
		payload := struct {
			DataDir   string              `json:"data_dir"`
			UpdatedAt time.Time           `json:"updated_at"`
			Exams     []model.ExamSummary `json:"exams"`
		}{
			DataDir:   store.DataDir(),
			UpdatedAt: now.UTC(),
			Exams:     summaries,
		}
		return writeJSON(w, payload)
	}

	st := styler{color: color}
	fmt.Fprintln(w, st.bold("ISC2 Readiness & Spaced-Repetition Dashboard"))
	fmt.Fprintf(w, "%s %s\n", st.dim("Data store:"), store.FilePath())
	fmt.Fprintln(w, strings.Repeat("═", 84))

	for i, sum := range summaries {
		if i > 0 {
			fmt.Fprintln(w)
		}
		scoreStr := "Not started"
		if sum.SeenQuestions > 0 {
			scoreStr = fmt.Sprintf("%d / 1000 (Pass: %d)", sum.EstimatedScaledScore, sum.PassingScore)
		}
		fmt.Fprintf(w, "%s  %s  |  %s  |  %s\n",
			st.cyan(fmt.Sprintf("%-5s", sum.ExamName)),
			st.verdict(sum.Verdict),
			st.bold(scoreStr),
			st.dim(fmt.Sprintf("%s • %d sessions", sum.Format, sum.SessionsCompleted)),
		)
		fmt.Fprintf(w, "  Coverage: %s %5.1f%% (%d/%d seen, %d mastered)\n",
			progressBar(sum.CoveragePercent, 18),
			sum.CoveragePercent,
			sum.SeenQuestions,
			sum.TotalBankQuestions,
			sum.MasteredQuestions,
		)
		fmt.Fprintf(w, "  Queue:    SM-2 Due: %d  |  Missed: %d  |  Flagged: %d  |  Shaky: %d\n",
			sum.DueForReview, sum.MissedCount, sum.FlaggedCount, sum.ShakyCount,
		)
		if sum.Calibration.Total() > 0 {
			fmt.Fprintf(w, "  Matrix:   Mastered: %d  |  Lucky Guesses: %d  |  Dangerous Misconceptions: %d  |  Knowledge Gaps: %d\n",
				sum.Calibration.Mastered,
				sum.Calibration.LuckyGuesses,
				sum.Calibration.DangerousMisconceptions,
				sum.Calibration.KnowledgeGaps,
			)
		}

		// Show domain breakdown when focused on a single exam or when progress exists.
		if len(summaries) == 1 || sum.SeenQuestions > 0 {
			fmt.Fprintln(w, "  Domains:")
			for _, dm := range sum.DomainMastery {
				accStr := "  —  "
				if dm.TotalAttempts > 0 {
					accStr = fmt.Sprintf("%5.1f%%", dm.Accuracy)
				}
				fmt.Fprintf(w, "    %-3s %-42s (%2d%%)  %2d/%-2d seen  %s  due:%-2d  %s\n",
					dm.DomainCode,
					truncate(dm.DomainName, 42),
					dm.WeightPercent,
					dm.Seen,
					dm.TotalInBank,
					accStr,
					dm.DueCount,
					st.domainStatus(dm.Status),
				)
			}
		}
	}
	return nil
}

// WriteGistSheet prints a clean terminal-formatted "The Gist" study sheet.
func WriteGistSheet(w io.Writer, exams []*model.Exam, domainFilter int, color bool) error {
	st := styler{color: color}

	for exIdx, ex := range exams {
		if exIdx > 0 {
			fmt.Fprintln(w)
			fmt.Fprintln(w, strings.Repeat("═", 84))
			fmt.Fprintln(w)
		}

		fmt.Fprintf(w, "%s — %s\n", st.bold(ex.Name+" — THE GIST STUDY SHEET"), ex.FullName)
		meta := fmt.Sprintf("Format: %s | %d–%d Qs | %d min | Passing: %d/%d",
			ex.ExamInfo.Format, ex.ExamInfo.MinQuestions, ex.ExamInfo.MaxQuestions,
			ex.ExamInfo.DurationMinutes, ex.PassingThreshold(), ex.MaxScaledScore())
		if ex.OutlineEffective != "" {
			meta += " | Outline: " + ex.OutlineEffective
		}
		fmt.Fprintln(w, st.dim(meta))
		fmt.Fprintln(w, strings.Repeat("─", 84))

		// Include Code of Ethics and Exam Mindset when printing full exam sheet (no domain filter).
		if domainFilter == 0 {
			if len(ex.CodeOfEthics) > 0 {
				fmt.Fprintln(w, st.yellow("ISC2 CODE OF ETHICS (Canonical Priority Order)"))
				for i, canon := range ex.CodeOfEthics {
					fmt.Fprintf(w, "  %d. %s\n", i+1, canon)
				}
				fmt.Fprintln(w)
			}
			if len(ex.ExamMindset) > 0 {
				fmt.Fprintln(w, st.cyan("ISC2 EXAM MINDSET"))
				for _, tip := range ex.ExamMindset {
					fmt.Fprintf(w, "  • %s\n", tip)
				}
				fmt.Fprintln(w)
			}
		}

		for _, d := range ex.Domains {
			if domainFilter > 0 && d.ID != domainFilter {
				continue
			}
			fmt.Fprintf(w, "%s  %s  %s\n",
				st.blue(fmt.Sprintf("[%s]", d.Code)),
				st.bold(d.Name),
				st.dim(fmt.Sprintf("(Official Weight: %d%%)", d.WeightPercent)),
			)
			fmt.Fprintln(w, strings.Repeat("─", 84))
			fmt.Fprintf(w, "%s %s\n\n", st.yellow("THE GIST:"), d.Gist)

			if len(d.KeyConcepts) > 0 {
				fmt.Fprintln(w, st.bold("HIGH-YIELD KEY CONCEPTS"))
				for _, kc := range d.KeyConcepts {
					fmt.Fprintf(w, "  ▸ %s", st.cyan(kc.Term))
					if kc.OfficialRef != "" {
						fmt.Fprintf(w, " %s", st.dim("["+kc.OfficialRef+"]"))
					}
					fmt.Fprintln(w)
					fmt.Fprintf(w, "      Gist:     %s\n", kc.Gist)
					if kc.ExamTip != "" {
						fmt.Fprintf(w, "      Exam Tip: %s\n", kc.ExamTip)
					}
				}
				fmt.Fprintln(w)
			}

			if len(d.OfficialObjectives) > 0 {
				fmt.Fprintln(w, st.bold("OFFICIAL ISC2 OBJECTIVES"))
				for _, obj := range d.OfficialObjectives {
					fmt.Fprintf(w, "  • %s\n", obj)
				}
				fmt.Fprintln(w)
			}

			if len(d.Pitfalls) > 0 {
				fmt.Fprintln(w, st.red("COMMON EXAM PITFALLS"))
				for _, pit := range d.Pitfalls {
					fmt.Fprintf(w, "  ! %s\n", pit)
				}
				fmt.Fprintln(w)
			}
		}
	}
	return nil
}

// ExportProgress writes full progress and a missed/flagged study guide to outPath (.json or .md).
func ExportProgress(outPath string, exams []*model.Exam, store *engine.Store, now time.Time) error {
	outPath = engine.ExpandHomePath(outPath)
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create export directory %s: %w", dir, err)
		}
	}

	summaries := make([]model.ExamSummary, 0, len(exams))
	for _, ex := range exams {
		summaries = append(summaries, store.ExamSummary(ex, now))
	}

	if strings.EqualFold(filepath.Ext(outPath), ".json") {
		type missedCard struct {
			ExamID      string                   `json:"exam_id"`
			QuestionID  string                   `json:"question_id"`
			DomainID    int                      `json:"domain_id"`
			Outcome     model.CalibrationOutcome `json:"outcome"`
			Flagged     bool                     `json:"flagged"`
			Stem        string                   `json:"stem"`
			CorrectText string                   `json:"correct_answer"`
			Gist        string                   `json:"gist"`
			Mindset     string                   `json:"mindset"`
			Explanation string                   `json:"explanation"`
			SourceRef   string                   `json:"source_ref"`
		}
		studyCards := make([]missedCard, 0)
		for _, ex := range exams {
			for _, qid := range store.MissedOrFlaggedQuestionIDs(ex, 0) {
				q, ok := ex.QuestionByID(qid)
				if !ok {
					continue
				}
				qp, _ := store.QuestionState(qid)
				studyCards = append(studyCards, missedCard{
					ExamID:      ex.ID,
					QuestionID:  q.ID,
					DomainID:    q.DomainID,
					Outcome:     qp.LastOutcome,
					Flagged:     qp.Flagged,
					Stem:        q.Stem,
					CorrectText: q.Options[q.Correct],
					Gist:        q.Gist,
					Mindset:     q.Mindset,
					Explanation: q.Explanation,
					SourceRef:   q.SourceRef,
				})
			}
		}

		doc := struct {
			ExportedAt time.Time           `json:"exported_at"`
			Summaries  []model.ExamSummary `json:"summaries"`
			Progress   model.ProgressData  `json:"progress"`
			StudyGuide []missedCard        `json:"missed_and_flagged_study_guide"`
		}{
			ExportedAt: now.UTC(),
			Summaries:  summaries,
			Progress:   store.Snapshot(),
			StudyGuide: studyCards,
		}
		b, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return err
		}
		b = append(b, '\n')
		return os.WriteFile(outPath, b, 0o644)
	}

	// Default: rich Markdown report + Missed & Flagged Study Guide.
	var sb strings.Builder
	sb.WriteString("# ISC2 Exam Prep Progress & Study Guide\n\n")
	sb.WriteString(fmt.Sprintf("_Exported: %s_\n\n", now.UTC().Format(time.RFC3339)))

	sb.WriteString("## Certification Readiness Overview\n\n")
	sb.WriteString("| Exam | Verdict | Est. Scaled Score | Coverage | Mastered | SM-2 Due | Flagged | Sessions |\n")
	sb.WriteString("|------|---------|-------------------|----------|----------|----------|---------|----------|\n")
	for _, sum := range summaries {
		score := "Not started"
		if sum.SeenQuestions > 0 {
			score = fmt.Sprintf("%d / 1000", sum.EstimatedScaledScore)
		}
		sb.WriteString(fmt.Sprintf("| **%s** | %s | %s | %.1f%% (%d/%d) | %d | %d | %d | %d |\n",
			sum.ExamName, sum.Verdict.Label(), score, sum.CoveragePercent,
			sum.SeenQuestions, sum.TotalBankQuestions, sum.MasteredQuestions,
			sum.DueForReview, sum.FlaggedCount, sum.SessionsCompleted))
	}
	sb.WriteString("\n")

	for i, ex := range exams {
		sum := summaries[i]
		sb.WriteString(fmt.Sprintf("## %s — %s\n\n", ex.Name, ex.FullName))
		sb.WriteString("| Domain | Official Weight | Seen | Accuracy | SM-2 Due | Status |\n")
		sb.WriteString("|--------|-----------------|------|----------|----------|--------|\n")
		for _, dm := range sum.DomainMastery {
			acc := "—"
			if dm.TotalAttempts > 0 {
				acc = fmt.Sprintf("%.1f%%", dm.Accuracy)
			}
			sb.WriteString(fmt.Sprintf("| %s: %s | %d%% | %d/%d | %s | %d | %s |\n",
				dm.DomainCode, dm.DomainName, dm.WeightPercent, dm.Seen, dm.TotalInBank,
				acc, dm.DueCount, dm.Status.Label()))
		}
		sb.WriteString("\n")

		reviewIDs := store.MissedOrFlaggedQuestionIDs(ex, 0)
		if len(reviewIDs) > 0 {
			sb.WriteString(fmt.Sprintf("### %s Missed, Shaky & Flagged Study Guide (%d items)\n\n", ex.Name, len(reviewIDs)))
			for _, qid := range reviewIDs {
				q, ok := ex.QuestionByID(qid)
				if !ok {
					continue
				}
				qp, _ := store.QuestionState(qid)
				dom, _ := ex.DomainByID(q.DomainID)
				flags := []string{}
				if qp.LastOutcome != "" {
					flags = append(flags, qp.LastOutcome.Label())
				}
				if qp.Flagged {
					flags = append(flags, "Flagged")
				}
				sb.WriteString(fmt.Sprintf("#### %s (%s • %s)\n\n", q.ID, dom.Code, strings.Join(flags, ", ")))
				sb.WriteString(fmt.Sprintf("**Scenario:** %s\n\n", q.Stem))
				sb.WriteString(fmt.Sprintf("**Correct Answer (%s):** %s\n\n", model.OptionLetter(q.Correct), q.Options[q.Correct]))
				sb.WriteString(fmt.Sprintf("- **The Gist:** %s\n", q.Gist))
				sb.WriteString(fmt.Sprintf("- **ISC2 Mindset:** %s\n", q.Mindset))
				sb.WriteString(fmt.Sprintf("- **Explanation:** %s\n", q.Explanation))
				sb.WriteString(fmt.Sprintf("- **Official Source:** %s\n\n", q.SourceRef))
			}
		} else {
			sb.WriteString("_No missed, shaky, or flagged items recorded yet for this certification._\n\n")
		}
	}

	return os.WriteFile(outPath, []byte(sb.String()), 0o644)
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 1 {
		return string(r[:max])
	}
	return string(r[:max-1]) + "…"
}
