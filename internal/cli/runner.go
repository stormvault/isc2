package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"isc2prep/internal/data"
	"isc2prep/internal/engine"
	"isc2prep/internal/model"
)

// TUILaunchRequest carries resolved parameters when the CLI hands off to the interactive Bubble Tea TUI.
type TUILaunchRequest struct {
	Exams          []*model.Exam
	InitialExamID  string
	InitialMode    model.Mode
	DomainFilter   int
	QuestionCount  int
	Timed          bool
	NoColor        bool
	NoticeBanner   string
	HighlightExams []string
	Store          *engine.Store
	Version        string
}

// Deps bundles external dependencies for clean unit testing of the CLI layer.
type Deps struct {
	Registry    *data.Registry
	Stdout      io.Writer
	Stderr      io.Writer
	IsTTY       bool // true when both stdin and stdout are attached to an interactive TTY
	IsStdoutTTY bool // true when stdout is attached to a TTY (enables CLI ANSI output color)
	Version     string
	Now         func() time.Time
	EnvGet      func(string) string
}

// shouldDisableColor evaluates CLI flag and cross-platform terminal environment variables
// (NO_COLOR, macOS/BSD CLICOLOR=0 / CLICOLOR_FORCE, and TERM=dumb).
func shouldDisableColor(flagNoColor bool, envGet func(string) string) bool {
	if flagNoColor {
		return true
	}
	if envGet == nil {
		return false
	}
	if envGet("NO_COLOR") != "" {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(envGet("TERM")), "dumb") {
		return true
	}
	if strings.TrimSpace(envGet("CLICOLOR")) == "0" {
		force := strings.TrimSpace(envGet("CLICOLOR_FORCE"))
		if force == "" || force == "0" {
			return true
		}
	}
	return false
}

// Outcome describes what cmd/isc2/main.go should do after Execute finishes.
type Outcome struct {
	ExitCode int
	Launch   *TUILaunchRequest
}

// Execute parses args, runs any requested non-interactive UNIX command, or prepares a TUI launch.
func Execute(args []string, deps Deps) Outcome {
	stdout := deps.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stderr := deps.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}
	nowFn := deps.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	envGet := deps.EnvGet
	if envGet == nil {
		envGet = os.Getenv
	}
	version := deps.Version
	if version == "" {
		version = "dev"
	}

	opts, err := ParseArgs(args)
	stdoutTTY := deps.IsStdoutTTY || deps.IsTTY
	noColor := shouldDisableColor(opts.NoColor, envGet)
	useColor := stdoutTTY && !noColor

	if err != nil {
		var uerr *UsageError
		if errors.As(err, &uerr) {
			fmt.Fprintf(stderr, "error: %s\n", uerr.Msg)
			return Outcome{ExitCode: 2}
		}
		fmt.Fprintf(stderr, "error: %v\n", err)
		return Outcome{ExitCode: 1}
	}

	if opts.Help {
		WriteHelp(stdout, version, useColor)
		return Outcome{ExitCode: 0}
	}

	if opts.Version {
		fmt.Fprintf(stdout, "isc2 %s\n", version)
		return Outcome{ExitCode: 0}
	}

	// Validate mode if explicitly passed.
	var mode model.Mode
	if opts.Mode != "" {
		parsed, ok := model.ParseMode(opts.Mode)
		if !ok {
			fmt.Fprintf(stderr, "error: invalid mode %q (valid modes: study, exam, cat, drill, gist, review)\n", opts.Mode)
			return Outcome{ExitCode: 2}
		}
		mode = parsed
	}

	// Handle non-interactive flags that don't require resolving a single exam first.
	isNonInteractiveCmd := opts.ListExams || opts.ListDomains || opts.Stats ||
		opts.GistSheet || opts.ExportPath != "" || opts.ResetProgress

	// Smart CSSP typo handler!
	if data.IsCSSPTypo(opts.Exam) {
		if !isNonInteractiveCmd && deps.IsTTY && !opts.NonInteractive {
			store, err := engine.OpenStore(opts.DataDir)
			if err != nil {
				fmt.Fprintf(stderr, "error: %v\n", err)
				return Outcome{ExitCode: 1}
			}
			notice := CSSPNoticePlain()
			if store.RecoveredFromCorruption {
				notice += " (" + store.RecoveryWarning + ")"
			}
			return Outcome{
				ExitCode: 0,
				Launch: &TUILaunchRequest{
					Exams:          deps.Registry.All(),
					InitialMode:    mode,
					DomainFilter:   opts.Domain,
					QuestionCount:  opts.Count,
					Timed:          opts.Timed,
					NoColor:        noColor,
					NoticeBanner:   notice,
					HighlightExams: []string{"ccsp", "csslp", "sscp"},
					Store:          store,
					Version:        version,
				},
			}
		}
		// Non-TTY or --non-interactive or combined with a non-interactive query:
		// print a clear, helpful guide explaining ISC2 has no CSSP.
		out := stderr
		if !isNonInteractiveCmd && !opts.JSON {
			out = stdout
		}
		WriteCSSPMessage(out, useColor)
		if isNonInteractiveCmd {
			return Outcome{ExitCode: 2}
		}
		return Outcome{ExitCode: 0}
	}

	// Resolve target exam(s) if --exam was specified.
	var selectedExam *model.Exam
	targetExams := deps.Registry.All()
	if opts.Exam != "" {
		ex, ok := deps.Registry.Get(opts.Exam)
		if !ok {
			fmt.Fprintf(stderr, "error: unknown exam %q (supported exams: %s)\n",
				opts.Exam, strings.Join(deps.Registry.IDs(), ", "))
			return Outcome{ExitCode: 2}
		}
		selectedExam = ex
		targetExams = []*model.Exam{ex}
	}

	// Validate --domain against selectedExam when specified.
	if opts.HasDomain && selectedExam != nil {
		if _, ok := selectedExam.DomainByID(opts.Domain); !ok {
			fmt.Fprintf(stderr, "error: domain %d not found in %s (valid domains: 1-%d)\n",
				opts.Domain, selectedExam.Name, len(selectedExam.Domains))
			return Outcome{ExitCode: 2}
		}
	}

	if opts.ListExams {
		if err := WriteListExams(stdout, targetExams, opts.JSON, useColor); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return Outcome{ExitCode: 1}
		}
		return Outcome{ExitCode: 0}
	}

	if opts.ListDomains {
		if opts.HasDomain && selectedExam == nil {
			fmt.Fprintf(stderr, "error: --domain requires --exam when using --list-domains\n")
			return Outcome{ExitCode: 2}
		}
		if err := WriteListDomains(stdout, targetExams, opts.Domain, opts.JSON, useColor); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return Outcome{ExitCode: 1}
		}
		return Outcome{ExitCode: 0}
	}

	if opts.GistSheet {
		if opts.HasDomain && selectedExam == nil {
			fmt.Fprintf(stderr, "error: --domain requires --exam when using --gist-sheet\n")
			return Outcome{ExitCode: 2}
		}
		if err := WriteGistSheet(stdout, targetExams, opts.Domain, useColor); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return Outcome{ExitCode: 1}
		}
		return Outcome{ExitCode: 0}
	}

	// Remaining commands & interactive TUI use the local progress store.
	store, err := engine.OpenStore(opts.DataDir)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return Outcome{ExitCode: 1}
	}
	if store.RecoveredFromCorruption && !opts.JSON {
		fmt.Fprintf(stderr, "warning: %s\n", store.RecoveryWarning)
	}

	if opts.ResetProgress {
		if selectedExam != nil {
			if err := store.ResetExam(selectedExam.ID); err != nil {
				fmt.Fprintf(stderr, "error: reset %s progress: %v\n", selectedExam.Name, err)
				return Outcome{ExitCode: 1}
			}
			fmt.Fprintf(stdout, "Reset saved progress for %s (%s).\n", selectedExam.Name, store.FilePath())
		} else {
			if err := store.ResetAll(); err != nil {
				fmt.Fprintf(stderr, "error: reset all progress: %v\n", err)
				return Outcome{ExitCode: 1}
			}
			fmt.Fprintf(stdout, "Reset all saved ISC2 progress (%s).\n", store.FilePath())
		}
		return Outcome{ExitCode: 0}
	}

	if opts.Stats {
		if err := WriteStats(stdout, targetExams, store, nowFn(), opts.JSON, useColor); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return Outcome{ExitCode: 1}
		}
		return Outcome{ExitCode: 0}
	}

	if opts.ExportPath != "" {
		resolvedExport := engine.ExpandHomePath(opts.ExportPath)
		if err := ExportProgress(resolvedExport, targetExams, store, nowFn()); err != nil {
			fmt.Fprintf(stderr, "error: export progress: %v\n", err)
			return Outcome{ExitCode: 1}
		}
		fmt.Fprintf(stdout, "Exported progress and study guide to %s\n", resolvedExport)
		return Outcome{ExitCode: 0}
	}

	// Interactive TUI launch path.
	if opts.NonInteractive || !deps.IsTTY {
		fmt.Fprintln(stderr, "error: interactive TUI requires a terminal (TTY). Use --list-exams, --list-domains, --stats, --gist-sheet, --export, or --help.")
		return Outcome{ExitCode: 1}
	}

	initialExamID := ""
	if selectedExam != nil {
		initialExamID = selectedExam.ID
	}
	notice := ""
	if store.RecoveredFromCorruption {
		notice = store.RecoveryWarning
	}

	return Outcome{
		ExitCode: 0,
		Launch: &TUILaunchRequest{
			Exams:         deps.Registry.All(),
			InitialExamID: initialExamID,
			InitialMode:   mode,
			DomainFilter:  opts.Domain,
			QuestionCount: opts.Count,
			Timed:         opts.Timed,
			NoColor:       noColor,
			NoticeBanner:  notice,
			Store:         store,
			Version:       version,
		},
	}
}
