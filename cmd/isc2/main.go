package main

import (
	"fmt"
	"os"

	"github.com/mattn/go-isatty"

	"isc2prep/internal/cli"
	"isc2prep/internal/data"
	"isc2prep/internal/tui"
)

var version = "1.0.0"

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	reg, err := data.LoadEmbedded()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: failed to load embedded ISC2 datasets: %v\n", err)
		return 1
	}

	stdinTTY := isatty.IsTerminal(os.Stdin.Fd()) || isatty.IsCygwinTerminal(os.Stdin.Fd())
	stdoutTTY := isatty.IsTerminal(os.Stdout.Fd()) || isatty.IsCygwinTerminal(os.Stdout.Fd())

	outcome := cli.Execute(args, cli.Deps{
		Registry:    reg,
		Stdout:      os.Stdout,
		Stderr:      os.Stderr,
		IsTTY:       stdinTTY && stdoutTTY,
		IsStdoutTTY: stdoutTTY,
		Version:     version,
	})
	if outcome.Launch == nil {
		return outcome.ExitCode
	}

	req := outcome.Launch
	if err := tui.Run(tui.Config{
		Exams:          req.Exams,
		InitialExamID:  req.InitialExamID,
		InitialMode:    req.InitialMode,
		DomainFilter:   req.DomainFilter,
		QuestionCount:  req.QuestionCount,
		Timed:          req.Timed,
		NoColor:        req.NoColor,
		NoticeBanner:   req.NoticeBanner,
		HighlightExams: req.HighlightExams,
		Store:          req.Store,
		Version:        req.Version,
	}); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	return 0
}
