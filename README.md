# stormvault/ISC2
![Stormvault ISC2](https://repository-images.githubusercontent.com/1494895578/a2b9eb96-312f-43c0-9e18-8c913fe062fd)

**isc2** is a standalone Go CLI and terminal UI for studying and simulating four ISC2 certification exams: CISSP, CCSP, CSSLP, and SSCP. It runs natively on Linux, macOS (Apple Silicon and Intel), and WSL (Windows Subsystem for Linux).

All exam outlines, domain study guides, and practice question banks are embedded inside the single binary. Local progress and spaced-repetition state are stored in `progress.json` inside the platform's native application data directory.

## Supported certifications

| ID | Certification | Format | Domains | Passing score |
|----|---------------|--------|---------|---------------|
| `cissp` | Certified Information Systems Security Professional | CAT | 8 | 700 / 1000 |
| `ccsp` | Certified Cloud Security Professional | CAT | 6 | 700 / 1000 |
| `csslp` | Certified Secure Software Lifecycle Professional | Linear | 8 | 700 / 1000 |
| `sscp` | Systems Security Certified Practitioner | CAT | 7 | 700 / 1000 |

If you pass `--exam cssp`, `isc2` explains that ISC2 does not offer a CSSP certification and points you to CCSP, CSSLP, and SSCP (or opens the interactive picker with those exams highlighted when running in a terminal).

## Platform support and progress storage

Progress and SM-2 spaced-repetition state are saved to `progress.json` using the following precedence order (with `~/` expansion supported on explicit and environment paths):

1. `--data-dir <path>` flag
2. `ISC2_DATA_DIR` environment variable
3. `XDG_DATA_HOME` environment variable (uses `$XDG_DATA_HOME/isc2` when explicitly set)
4. OS-native default directory:
   * macOS (Darwin): `~/Library/Application Support/isc2` (if a legacy `~/.local/share/isc2/progress.json` already exists and the native file does not, `isc2` continues using the legacy path so existing progress is preserved)
   * Linux and WSL: `~/.local/share/isc2`
   * Windows: `%AppData%\isc2`

Terminal and filesystem portability details:

* macOS `Terminal.app`: automatically caps color output to 256 colors when `TERM_PROGRAM=Apple_Terminal` (even if `COLORTERM=truecolor` is inherited), adapts colors to light and dark terminal backgrounds, and renders faint text alongside `x A` and `[STRUCK]` markers where SGR strikethrough is not supported.
* WSL (WSL1 and WSL2): uses the Linux home directory by default and handles mounted Windows DrvFs paths (`/mnt/c/...`) safely by tolerating unsupported `fsync` errors and using a backup-and-swap rollback fallback if atomic rename over an existing file fails.
* Color suppression: honors `--no-color`, `NO_COLOR`, `CLICOLOR=0` (macOS/BSD convention, overridden by `CLICOLOR_FORCE` unless `NO_COLOR` is set), and `TERM=dumb`, and disables ANSI codes automatically when stdout is not a TTY.

## Building and installing

Requires Go 1.24 or newer. `make build` compiles a standalone binary (`CGO_ENABLED=0` by default) for your current platform.

```sh
make build
./bin/isc2 --help
```

To install into `~/.local/bin/isc2` (Linux, WSL, or macOS):

```sh
make install
```

On macOS, `~/.local/bin` is not always in `PATH` by default. You can either add `export PATH="$HOME/.local/bin:$PATH"` to `~/.zshrc` or install into `/usr/local/bin` (Intel) or `/opt/homebrew/bin` (Apple Silicon):

```sh
make install PREFIX=/usr/local
# or on Apple Silicon Homebrew setups:
make install PREFIX=/opt/homebrew
```

Run tests, linting, and cross-platform builds (`darwin/arm64`, `darwin/amd64`, `linux/arm64`, `linux/amd64`, `windows/amd64`):

```sh
make test
make lint
make cross-check
make build-all
```

## Study modes

Launch `isc2` with no flags in a terminal to open the home screen and pick an exam, mode, and optional domain filter. You can also jump directly into any mode with `-e` and `-m`:

```sh
# Guided study with immediate feedback, The Gist, ISC2 mindset, and hints
./bin/isc2 -e cissp -m study

# Timed exam simulation weighted to official ISC2 domain percentages
./bin/isc2 -e csslp -m exam -n 25

# Computerized Adaptive Testing (1PL/Rasch IRT) targeting 700/1000
./bin/isc2 -e cissp -m cat -n 20

# Weakness and SM-2 spaced-repetition drill
./bin/isc2 -e ccsp -m drill

# Domain and "The Gist" concept explorer (key concepts, objectives, pitfalls, Code of Ethics)
./bin/isc2 -e ccsp -m gist

# Review missed, shaky, and flagged questions from previous sessions
./bin/isc2 -e sscp -m review

# Filter any session to a single official domain
./bin/isc2 -e cissp -m study -d 1 -n 10 --timed
```

## Non-interactive commands

All inspection and export commands write plain output (or JSON with `--json`) and disable ANSI escape sequences automatically when stdout is not a TTY, when `--no-color` is passed, or when `NO_COLOR`, `CLICOLOR=0`, or `TERM=dumb` is set.

```sh
./bin/isc2 --list-exams
./bin/isc2 --list-exams --json
./bin/isc2 -e cissp -D                 # List official domains & weights (aliases: --domains, --list-domains)
./bin/isc2 -e cissp -D -d 1            # Show Domain 1 gist & official ISC2 Exam Outline objectives
./bin/isc2 -e ccsp --domains --json
./bin/isc2 --list-domains              # List domains for all four certifications
./bin/isc2 --stats
./bin/isc2 --stats --json
./bin/isc2 --gist-sheet -e cissp -d 1
./bin/isc2 --export ./isc2-study-guide.md
./bin/isc2 --export ./isc2-progress.json
./bin/isc2 --reset-progress -e cissp
./bin/isc2 --data-dir ~/isc2-custom --stats
```

## Scoring, adaptive selection, and spaced repetition

In standard study and exam modes, question selection uses Hamilton quota allocation proportional to each certification's official ISC2 domain weights, and scoring calculates both raw accuracy and a weight-adjusted 0-1000 scaled score against the 700 passing threshold.

In CAT mode, the engine estimates examinee ability (`theta`) and posterior standard error (`SE`) after each item using Bayes modal (MAP) estimation under a 1PL/Rasch model. Each next question maximizes Fisher information at the current `theta` while balancing content against official domain weights. On longer sessions (15 or more items), CAT can stop early once the 95% confidence interval falls cleanly above or below the passing threshold.

Before submitting each answer, you can tag your confidence (High, Medium, or Low) and strike through eliminated distractors. Every answer is classified into one of four confidence calibration quadrants:

* Mastered (correct with high or medium confidence)
* Lucky Guess (correct with low confidence, capped to a 1-day SM-2 interval for reinforcement)
* Dangerous Misconception (incorrect with high confidence, prioritized first in drill mode)
* Knowledge Gap (incorrect with medium or low confidence)

Per-question SM-2 state (`ease_factor`, `interval_days`, `repetitions`, `next_review`, and review flags) is written atomically to `progress.json`. If a progress file is corrupted on disk, `isc2` backs it up with a `.corrupt.<timestamp>` suffix and starts cleanly without crashing.

## Interactive keyboard controls

* `j` / `k` or `Up` / `Down`: move cursor or scroll feedback and study panes
* `Home` / `End` (macOS `Fn+Left` / `Fn+Right`), `PgUp` / `PgDown`, `Ctrl+B` / `Ctrl+F`: jump to top or bottom and page through long study, feedback, and review panes
* `Tab` / `Shift+Tab`: cycle confidence or switch study tabs
* `a`-`d` or `1`-`4`: select an answer choice directly
* `Space` / `Enter`: submit answer or advance to the next item
* `x` or `Shift+A`-`D`: toggle strikethrough elimination on a distractor
* `c`: cycle confidence (Medium, High, Low)
* `f`: flag or unflag a question for later review
* `h`: toggle the ISC2 mindset hint in study, drill, and review modes
* `n` / `p` and `v`: navigate questions and open the question map in exam mode
* `r` and `w`: open the review workbench or launch a targeted weak-items drill from the post-session report
* `?`: toggle the keyboard shortcut reference (`Esc`, `?`, `q`, `Backspace`, or `Ctrl+H` to dismiss)
* `Esc` / `q`: return home or quit

## Project layout

* `cmd/isc2/`: CLI entrypoint wiring embedded data, local store, non-interactive commands, and the TUI
* `data/`: embedded official ISC2 curriculum JSON datasets (`cissp.json`, `ccsp.json`, `csslp.json`, `sscp.json`) and `embed.go`
* `internal/model/`: exam, domain, question, session report, and progress schema definitions
* `internal/data/`: embedded dataset loader and canonical exam registry
* `internal/engine/`: weighted selector, 1PL/Rasch CAT engine, ISC2 scaled scorer, SM-2 scheduler, and cross-platform progress store
* `internal/cli/`: POSIX/GNU flag parser, formatters, Markdown/JSON exporter, and command runner
* `internal/tui/`: Bubble Tea and Lip Gloss terminal interface with adaptive light/dark themes and 256-color fallback
