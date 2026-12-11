package cli

import (
	"fmt"
	"strconv"
	"strings"
)

// Options represents all parsed CLI flags for the isc2 binary.
type Options struct {
	Exam           string
	Mode           string
	Domain         int
	HasDomain      bool
	Count          int
	HasCount       bool
	Timed          bool
	NoColor        bool
	NonInteractive bool
	DataDir        string

	// Non-interactive UNIX commands.
	ListExams     bool
	ListDomains   bool
	Stats         bool
	GistSheet     bool
	ExportPath    string
	ResetProgress bool
	JSON          bool
	Version       bool
	Help          bool
}

// UsageError indicates invalid CLI arguments (exit code 2).
type UsageError struct {
	Msg string
}

func (e *UsageError) Error() string { return e.Msg }

// ParseArgs parses POSIX/GNU-style command-line arguments into Options.
func ParseArgs(args []string) (Options, error) {
	var opts Options

	nextVal := func(flag string, inline string, hasInline bool, i *int) (string, error) {
		if hasInline {
			if inline == "" {
				return "", &UsageError{Msg: fmt.Sprintf("flag %s requires a value", flag)}
			}
			return inline, nil
		}
		if *i+1 >= len(args) {
			return "", &UsageError{Msg: fmt.Sprintf("flag %s requires a value", flag)}
		}
		*i++
		return args[*i], nil
	}

	parseIntFlag := func(flag string, raw string, min int) (int, error) {
		n, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil {
			return 0, &UsageError{Msg: fmt.Sprintf("invalid integer for %s: %q", flag, raw)}
		}
		if n < min {
			return 0, &UsageError{Msg: fmt.Sprintf("%s must be >= %d (got %d)", flag, min, n)}
		}
		return n, nil
	}

	parseBoolInline := func(flag string, inline string, hasInline bool) (bool, error) {
		if !hasInline {
			return true, nil
		}
		b, err := strconv.ParseBool(strings.TrimSpace(inline))
		if err != nil {
			return false, &UsageError{Msg: fmt.Sprintf("invalid boolean for %s: %q", flag, inline)}
		}
		return b, nil
	}

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			if i+1 < len(args) {
				return opts, &UsageError{Msg: fmt.Sprintf("unexpected positional argument: %q", args[i+1])}
			}
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			return opts, &UsageError{Msg: fmt.Sprintf("unexpected positional argument: %q (run 'isc2 --help' for usage)", arg)}
		}

		name := arg
		inline := ""
		hasInline := false
		if eq := strings.IndexByte(arg, '='); eq != -1 {
			name = arg[:eq]
			inline = arg[eq+1:]
			hasInline = true
		}

		// Handle short flag attached value like -d1 or -n10.
		if !strings.HasPrefix(name, "--") && len(name) > 2 && !hasInline {
			short := name[:2]
			rest := name[2:]
			switch short {
			case "-e", "-m", "-d", "-n":
				name = short
				inline = rest
				hasInline = true
			}
		}

		switch name {
		case "-h", "--help":
			v, err := parseBoolInline(name, inline, hasInline)
			if err != nil {
				return opts, err
			}
			opts.Help = v
		case "-v", "-V", "--version":
			v, err := parseBoolInline(name, inline, hasInline)
			if err != nil {
				return opts, err
			}
			opts.Version = v
		case "-e", "--exam":
			val, err := nextVal(name, inline, hasInline, &i)
			if err != nil {
				return opts, err
			}
			opts.Exam = strings.TrimSpace(val)
		case "-m", "--mode":
			val, err := nextVal(name, inline, hasInline, &i)
			if err != nil {
				return opts, err
			}
			opts.Mode = strings.TrimSpace(val)
		case "-d", "--domain":
			val, err := nextVal(name, inline, hasInline, &i)
			if err != nil {
				return opts, err
			}
			n, err := parseIntFlag(name, val, 1)
			if err != nil {
				return opts, err
			}
			opts.Domain = n
			opts.HasDomain = true
		case "-n", "--count":
			val, err := nextVal(name, inline, hasInline, &i)
			if err != nil {
				return opts, err
			}
			n, err := parseIntFlag(name, val, 1)
			if err != nil {
				return opts, err
			}
			opts.Count = n
			opts.HasCount = true
		case "--timed":
			v, err := parseBoolInline(name, inline, hasInline)
			if err != nil {
				return opts, err
			}
			opts.Timed = v
		case "--no-color":
			v, err := parseBoolInline(name, inline, hasInline)
			if err != nil {
				return opts, err
			}
			opts.NoColor = v
		case "--non-interactive":
			v, err := parseBoolInline(name, inline, hasInline)
			if err != nil {
				return opts, err
			}
			opts.NonInteractive = v
		case "--data-dir":
			val, err := nextVal(name, inline, hasInline, &i)
			if err != nil {
				return opts, err
			}
			opts.DataDir = val
		case "--list-exams":
			v, err := parseBoolInline(name, inline, hasInline)
			if err != nil {
				return opts, err
			}
			opts.ListExams = v
		case "-D", "--domains", "--list-domains":
			v, err := parseBoolInline(name, inline, hasInline)
			if err != nil {
				return opts, err
			}
			opts.ListDomains = v
		case "--stats":
			v, err := parseBoolInline(name, inline, hasInline)
			if err != nil {
				return opts, err
			}
			opts.Stats = v
		case "--gist-sheet":
			v, err := parseBoolInline(name, inline, hasInline)
			if err != nil {
				return opts, err
			}
			opts.GistSheet = v
		case "--export":
			val, err := nextVal(name, inline, hasInline, &i)
			if err != nil {
				return opts, err
			}
			opts.ExportPath = val
		case "--reset-progress":
			v, err := parseBoolInline(name, inline, hasInline)
			if err != nil {
				return opts, err
			}
			opts.ResetProgress = v
		case "--json":
			v, err := parseBoolInline(name, inline, hasInline)
			if err != nil {
				return opts, err
			}
			opts.JSON = v
		default:
			return opts, &UsageError{Msg: fmt.Sprintf("unknown flag: %s (run 'isc2 --help' for usage)", arg)}
		}
	}

	return opts, nil
}
