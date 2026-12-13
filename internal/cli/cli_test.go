package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"isc2prep/internal/data"
	"isc2prep/internal/engine"
	"isc2prep/internal/model"
)

func testRegistry(t *testing.T) *data.Registry {
	t.Helper()
	makeExam := func(id, name, full string) *model.Exam {
		return &model.Exam{
			ID:               id,
			Name:             name,
			FullName:         full,
			Tagline:          "Tagline for " + name,
			OutlineEffective: "April 15, 2024",
			ExamInfo: model.ExamInfo{
				Format:          "CAT",
				MinQuestions:    100,
				MaxQuestions:    150,
				DurationMinutes: 180,
				PassingScore:    700,
				MaxScore:        1000,
			},
			CodeOfEthics: []string{"Protect society, the common good, necessary public trust and confidence, and the infrastructure."},
			ExamMindset:  []string{"Think like a risk advisor."},
			Domains: []model.Domain{
				{
					ID:                 1,
					Code:               "D1",
					Name:               "Domain One",
					WeightPercent:      60,
					Gist:               "Domain one core gist.",
					KeyConcepts:        []model.KeyConcept{{Term: "Risk", Gist: "Threat x Vuln", ExamTip: "Qualify first", OfficialRef: "1.5"}},
					OfficialObjectives: []string{"1.1 Understand ethics"},
					Pitfalls:           []string{"Jumping to tools before policy"},
				},
				{
					ID:                 2,
					Code:               "D2",
					Name:               "Domain Two",
					WeightPercent:      40,
					Gist:               "Domain two core gist.",
					OfficialObjectives: []string{"2.1 Classify data"},
				},
			},
			Questions: []model.Question{
				{
					ID:               id + "-d1-001",
					DomainID:         1,
					ObjectiveRef:     "1.1",
					Difficulty:       3,
					ScenarioType:     "decision",
					Stem:             "Which action comes FIRST in " + name + "?",
					Options:          []string{"Check policy", "Buy firewall", "Patch router", "Ignore alert"},
					Correct:          0,
					Hint:             "Governance first.",
					Gist:             "Policy drives technical controls.",
					Mindset:          "Think like a manager.",
					Explanation:      "Security governance begins with organizational policy.",
					OptionRationales: []string{"Correct.", "Too tactical.", "Too tactical.", "Negligent."},
					SourceRef:        "ISC2 Outline 1.1",
					Tags:             []string{"governance"},
				},
				{
					ID:               id + "-d2-001",
					DomainID:         2,
					ObjectiveRef:     "2.1",
					Difficulty:       2,
					ScenarioType:     "concept",
					Stem:             "Who owns data classification in " + name + "?",
					Options:          []string{"Data custodian", "Data owner", "Sysadmin", "Auditor"},
					Correct:          1,
					Hint:             "Accountability sits with leadership.",
					Gist:             "Data owners classify; custodians implement.",
					Mindset:          "Separate accountability from execution.",
					Explanation:      "Data owners are accountable for assigning classification labels.",
					OptionRationales: []string{"Custodians implement.", "Correct.", "Operational role.", "Assurance role."},
					SourceRef:        "ISC2 Outline 2.1",
					Tags:             []string{"asset-security"},
				},
			},
		}
	}

	reg, err := data.NewRegistry([]*model.Exam{
		makeExam("sscp", "SSCP", "Systems Security Certified Practitioner"),
		makeExam("cissp", "CISSP", "Certified Information Systems Security Professional"),
		makeExam("ccsp", "CCSP", "Certified Cloud Security Professional"),
		makeExam("csslp", "CSSLP", "Certified Secure Software Lifecycle Professional"),
	})
	if err != nil {
		t.Fatalf("NewRegistry failed: %v", err)
	}
	return reg
}

func runCLI(t *testing.T, reg *data.Registry, isTTY bool, env map[string]string, args ...string) (Outcome, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	out := Execute(args, Deps{
		Registry: reg,
		Stdout:   &stdout,
		Stderr:   &stderr,
		IsTTY:    isTTY,
		Version:  "1.0.0-test",
		Now:      func() time.Time { return time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC) },
		EnvGet: func(k string) string {
			if env == nil {
				return ""
			}
			return env[k]
		},
	})
	return out, stdout.String(), stderr.String()
}

func TestHelpAndVersion(t *testing.T) {
	reg := testRegistry(t)

	out, stdout, stderr := runCLI(t, reg, false, nil, "--help")
	if out.ExitCode != 0 ||
		!strings.Contains(stdout, "--list-exams") ||
		!strings.Contains(stdout, "-D, --list-domains") ||
		!strings.Contains(stdout, "--domains") ||
		!strings.Contains(stdout, "isc2 -e cissp -D") ||
		stderr != "" {
		t.Fatalf("unexpected --help result: code=%d stderr=%q stdout=%q", out.ExitCode, stderr, stdout)
	}

	out, stdout, _ = runCLI(t, reg, false, nil, "--version")
	if out.ExitCode != 0 || strings.TrimSpace(stdout) != "isc2 1.0.0-test" {
		t.Fatalf("unexpected --version result: code=%d stdout=%q", out.ExitCode, stdout)
	}
}

func TestListExamsAndDomainsTextAndJSON(t *testing.T) {
	reg := testRegistry(t)

	// Text with NO_COLOR in TTY must contain zero ANSI escape codes.
	out, stdout, _ := runCLI(t, reg, true, map[string]string{"NO_COLOR": "1"}, "--list-exams")
	if out.ExitCode != 0 {
		t.Fatalf("--list-exams exit=%d", out.ExitCode)
	}
	if strings.Contains(stdout, "\x1b[") {
		t.Fatalf("NO_COLOR=1 should emit zero ANSI codes, got: %q", stdout)
	}
	for _, id := range []string{"cissp", "ccsp", "csslp", "sscp"} {
		if !strings.Contains(stdout, id) {
			t.Fatalf("--list-exams missing %s", id)
		}
	}

	// --list-exams --json produces valid JSON array of 4 exams.
	out, stdout, _ = runCLI(t, reg, false, nil, "--list-exams", "--json")
	if out.ExitCode != 0 {
		t.Fatalf("--list-exams --json exit=%d", out.ExitCode)
	}
	var exams []map[string]any
	if err := json.Unmarshal([]byte(stdout), &exams); err != nil || len(exams) != 4 {
		t.Fatalf("invalid --list-exams --json output: err=%v len=%d", err, len(exams))
	}

	// --list-domains -e cissp
	out, stdout, _ = runCLI(t, reg, false, nil, "--list-domains", "-e", "cissp")
	if out.ExitCode != 0 || !strings.Contains(stdout, "Domain One") || !strings.Contains(stdout, "100%") {
		t.Fatalf("unexpected --list-domains output: code=%d out=%q", out.ExitCode, stdout)
	}

	// --list-domains -e ccsp --json
	out, stdout, _ = runCLI(t, reg, false, nil, "--list-domains", "-e", "ccsp", "--json")
	if out.ExitCode != 0 {
		t.Fatalf("--list-domains --json exit=%d", out.ExitCode)
	}
	var domObj map[string]any
	if err := json.Unmarshal([]byte(stdout), &domObj); err != nil || domObj["id"] != "ccsp" {
		t.Fatalf("invalid --list-domains --json: err=%v obj=%v", err, domObj)
	}
}

func TestCSSPSmartHandlerTTYAndNonTTY(t *testing.T) {
	reg := testRegistry(t)

	// Non-TTY: prints helpful friendly message pointing to CCSP, CSSLP, SSCP.
	out, stdout, _ := runCLI(t, reg, false, nil, "--exam", "cssp")
	if out.ExitCode != 0 || out.Launch != nil {
		t.Fatalf("non-TTY --exam cssp should print help cleanly without TUI launch: %+v", out)
	}
	for _, want := range []string{"CSSP", "ccsp", "csslp", "sscp"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("CSSP message missing %q:\n%s", want, stdout)
		}
	}

	// TTY: launches TUI Home picker with NoticeBanner & HighlightExams.
	dataDir := t.TempDir()
	out, _, _ = runCLI(t, reg, true, nil, "--exam", "cssp", "--data-dir", dataDir)
	if out.ExitCode != 0 || out.Launch == nil {
		t.Fatalf("TTY --exam cssp should prepare TUI launch: %+v", out)
	}
	if out.Launch.InitialExamID != "" || !strings.Contains(out.Launch.NoticeBanner, "CSSP") || len(out.Launch.HighlightExams) != 3 {
		t.Fatalf("unexpected CSSP TUI launch config: %+v", out.Launch)
	}

	// TTY with --non-interactive: prints message, does NOT launch TUI.
	out, stdout, _ = runCLI(t, reg, true, nil, "--exam", "cssp", "--non-interactive")
	if out.ExitCode != 0 || out.Launch != nil || !strings.Contains(stdout, "CSSP") {
		t.Fatalf("--non-interactive --exam cssp failed: %+v stdout=%q", out, stdout)
	}
}

func TestGistSheetStatsExportAndReset(t *testing.T) {
	reg := testRegistry(t)
	dataDir := t.TempDir()

	// Seed one recorded session into store so stats & export have real data.
	store, err := engine.OpenStore(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	cissp, _ := reg.Get("cissp")
	sess, err := engine.NewSession(engine.SessionConfig{
		Exam:     cissp,
		Mode:     model.ModeStudy,
		Count:    2,
		Store:    store,
		RandSeed: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	q0, _ := sess.CurrentQuestion()
	sess.SetConfidence(model.ConfidenceHigh)
	_, _ = sess.SubmitAnswer((q0.Correct + 1) % 4) // Dangerous Misconception
	sess.Next()
	q1, _ := sess.CurrentQuestion()
	_, _ = sess.SubmitAnswer(q1.Correct)
	if _, err := sess.Finish(); err != nil {
		t.Fatal(err)
	}

	// --gist-sheet -e cissp -d 1
	out, stdout, _ := runCLI(t, reg, false, nil, "--gist-sheet", "-e", "cissp", "-d", "1")
	if out.ExitCode != 0 || !strings.Contains(stdout, "THE GIST:") || !strings.Contains(stdout, "Domain One") {
		t.Fatalf("--gist-sheet failed: code=%d out=%q", out.ExitCode, stdout)
	}

	// --stats --json
	out, stdout, _ = runCLI(t, reg, false, nil, "--stats", "--json", "--data-dir", dataDir)
	if out.ExitCode != 0 {
		t.Fatalf("--stats --json failed: code=%d", out.ExitCode)
	}
	var statsDoc struct {
		Exams []model.ExamSummary `json:"exams"`
	}
	if err := json.Unmarshal([]byte(stdout), &statsDoc); err != nil || len(statsDoc.Exams) != 4 {
		t.Fatalf("invalid --stats --json: err=%v len=%d", err, len(statsDoc.Exams))
	}
	if statsDoc.Exams[0].SeenQuestions != 2 || statsDoc.Exams[0].Calibration.DangerousMisconceptions != 1 {
		t.Fatalf("unexpected CISSP stats summary: %+v", statsDoc.Exams[0])
	}

	// --export Markdown & JSON
	mdPath := filepath.Join(t.TempDir(), "guide.md")
	out, stdout, _ = runCLI(t, reg, false, nil, "--export", mdPath, "--data-dir", dataDir)
	if out.ExitCode != 0 || !strings.Contains(stdout, mdPath) {
		t.Fatalf("--export .md failed: code=%d out=%q", out.ExitCode, stdout)
	}
	mdBytes, err := os.ReadFile(mdPath)
	if err != nil || !strings.Contains(string(mdBytes), "Missed, Shaky & Flagged Study Guide") {
		t.Fatalf("exported markdown missing study guide section: err=%v", err)
	}

	jsonPath := filepath.Join(t.TempDir(), "guide.json")
	out, _, _ = runCLI(t, reg, false, nil, "--export", jsonPath, "--data-dir", dataDir)
	if out.ExitCode != 0 {
		t.Fatalf("--export .json failed: code=%d", out.ExitCode)
	}
	jsonBytes, err := os.ReadFile(jsonPath)
	if err != nil || !json.Valid(jsonBytes) {
		t.Fatalf("exported JSON invalid: err=%v", err)
	}

	// --reset-progress -e cissp
	out, _, _ = runCLI(t, reg, false, nil, "--reset-progress", "-e", "cissp", "--data-dir", dataDir)
	if out.ExitCode != 0 {
		t.Fatalf("--reset-progress failed: code=%d", out.ExitCode)
	}
	out, stdout, _ = runCLI(t, reg, false, nil, "--stats", "--json", "-e", "cissp", "--data-dir", dataDir)
	if out.ExitCode != 0 {
		t.Fatalf("--stats after reset failed")
	}
	var afterReset struct {
		Exams []model.ExamSummary `json:"exams"`
	}
	_ = json.Unmarshal([]byte(stdout), &afterReset)
	if afterReset.Exams[0].SeenQuestions != 0 {
		t.Fatalf("expected 0 seen after reset, got %d", afterReset.Exams[0].SeenQuestions)
	}
}

func TestInvalidFlagsAndErrorExitCodes(t *testing.T) {
	reg := testRegistry(t)

	cases := [][]string{
		{"--unknown-flag"},
		{"-e", "bogus"},
		{"-m", "bogus-mode"},
		{"-e", "cissp", "-d", "99"},
		{"-n", "0"},
		{"-n", "abc"},
		{"positional-arg"},
	}
	for _, tc := range cases {
		out, _, stderr := runCLI(t, reg, false, nil, tc...)
		if out.ExitCode == 0 || stderr == "" {
			t.Fatalf("expected non-zero exit & error message for %v, got code=%d stderr=%q", tc, out.ExitCode, stderr)
		}
	}

	// Interactive launch in TTY builds valid TUILaunchRequest.
	dataDir := t.TempDir()
	out, _, _ := runCLI(t, reg, true, nil, "-e", "cissp", "-m", "cat", "-d", "1", "-n", "4", "--timed", "--data-dir", dataDir)
	if out.ExitCode != 0 || out.Launch == nil {
		t.Fatalf("expected TUI launch request, got %+v", out)
	}
	if out.Launch.InitialExamID != "cissp" || out.Launch.InitialMode != model.ModeCAT || out.Launch.DomainFilter != 1 || out.Launch.QuestionCount != 4 || !out.Launch.Timed {
		t.Fatalf("unexpected Launch fields: %+v", out.Launch)
	}
}

func TestListDomainsAliasesFilteringAndEdgeCases(t *testing.T) {
	reg := testRegistry(t)

	// 1. Aliases (-D, --domains, --list-domains), flag ordering, inline values, and case-insensitive -e.
	aliasVariants := [][]string{
		{"-e", "cissp", "-D"},
		{"-D", "-e", "cissp"},
		{"-e", "cissp", "--domains"},
		{"--domains", "-e", "cissp"},
		{"-e", "cissp", "--list-domains"},
		{"-e=cissp", "-D=true"},
		{"-ecissp", "-D"},
		{"-e", "CISSP", "-D"},
		{"-e", "CisSp", "--domains"},
	}
	var baseline string
	for idx, args := range aliasVariants {
		out, stdout, stderr := runCLI(t, reg, false, nil, args...)
		if out.ExitCode != 0 || stderr != "" {
			t.Fatalf("args %v failed: code=%d stderr=%q", args, out.ExitCode, stderr)
		}
		if idx == 0 {
			baseline = stdout
		} else if stdout != baseline {
			t.Fatalf("args %v output diverged from baseline:\ngot:\n%s\nwant:\n%s", args, stdout, baseline)
		}
		for _, want := range []string{"CISSP", "D1", "Domain One", "D2", "Domain Two", "100%", "Tip: run 'isc2 -e cissp -d <1-2>'"} {
			if !strings.Contains(stdout, want) {
				t.Fatalf("args %v missing %q:\n%s", args, want, stdout)
			}
		}
	}

	// 2. -D=false does not trigger --list-domains; invalid boolean fails with exit code 2.
	dataDir := t.TempDir()
	out, _, _ := runCLI(t, reg, true, nil, "-e", "cissp", "-D=false", "--data-dir", dataDir)
	if out.ExitCode != 0 || out.Launch == nil || out.Launch.InitialExamID != "cissp" {
		t.Fatalf("-D=false should fall through to TUI launch, got: %+v", out)
	}
	out, _, stderr := runCLI(t, reg, false, nil, "-e", "cissp", "-D=notabool")
	if out.ExitCode != 2 || !strings.Contains(stderr, "invalid boolean") {
		t.Fatalf("-D=notabool expected exit 2, got code=%d stderr=%q", out.ExitCode, stderr)
	}

	// 3. Works across all 4 certifications.
	for _, examID := range []string{"cissp", "ccsp", "csslp", "sscp"} {
		out, stdout, stderr := runCLI(t, reg, false, nil, "-e", examID, "-D")
		if out.ExitCode != 0 || stderr != "" || !strings.Contains(stdout, strings.ToUpper(examID)) || !strings.Contains(stdout, "100%") {
			t.Fatalf("-e %s -D failed: code=%d stderr=%q stdout=%q", examID, out.ExitCode, stderr, stdout)
		}
	}

	// 4. Omitted -e lists all 4 certifications with multi-exam tip.
	out, stdout, stderr := runCLI(t, reg, false, nil, "-D")
	if out.ExitCode != 0 || stderr != "" {
		t.Fatalf("-D (all exams) failed: code=%d stderr=%q", out.ExitCode, stderr)
	}
	for _, want := range []string{"CISSP", "CCSP", "CSSLP", "SSCP", "Tip: pass '-e <id> -D -d <num>'"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("-D (all exams) missing %q:\n%s", want, stdout)
		}
	}

	// 5. -e cssp -D returns friendly CSSP clarification with exit code 2 (non-interactive).
	out, stdout, stderr = runCLI(t, reg, true, nil, "-e", "cssp", "-D")
	if out.ExitCode != 2 || out.Launch != nil || stdout != "" {
		t.Fatalf("-e cssp -D expected exit 2 with no TUI launch, got: code=%d launch=%v stdout=%q", out.ExitCode, out.Launch, stdout)
	}
	for _, want := range []string{"CSSP", "ccsp", "csslp", "sscp"} {
		if !strings.Contains(stderr, want) {
			t.Fatalf("-e cssp -D missing %q in stderr:\n%s", want, stderr)
		}
	}

	// 6. Single-domain detail mode (-e cissp -D -d 1) text and --json.
	out, stdout, stderr = runCLI(t, reg, false, nil, "-e", "cissp", "-D", "-d", "1")
	if out.ExitCode != 0 || stderr != "" {
		t.Fatalf("-e cissp -D -d 1 failed: code=%d stderr=%q", out.ExitCode, stderr)
	}
	for _, want := range []string{"[D1]", "Domain One", "Official Weight: 60%", "THE GIST:", "Domain one core gist.", "OFFICIAL ISC2 OBJECTIVES", "1.1 Understand ethics", "Bank Questions: 1", "Key Concept Cards: 1"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("-e cissp -D -d 1 missing %q:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, "Domain Two") {
		t.Fatalf("-e cissp -D -d 1 should not include Domain Two:\n%s", stdout)
	}

	out, stdout, stderr = runCLI(t, reg, false, nil, "-e", "cissp", "-D", "-d", "1", "--json")
	if out.ExitCode != 0 || stderr != "" {
		t.Fatalf("-e cissp -D -d 1 --json failed: code=%d stderr=%q", out.ExitCode, stderr)
	}
	var domDetail struct {
		ID      string `json:"id"`
		Domains []struct {
			ID                 int      `json:"id"`
			Code               string   `json:"code"`
			OfficialObjectives []string `json:"official_objectives"`
		} `json:"domains"`
	}
	if err := json.Unmarshal([]byte(stdout), &domDetail); err != nil {
		t.Fatalf("invalid single-domain JSON: %v\n%s", err, stdout)
	}
	if domDetail.ID != "cissp" || len(domDetail.Domains) != 1 || domDetail.Domains[0].ID != 1 || len(domDetail.Domains[0].OfficialObjectives) != 1 {
		t.Fatalf("unexpected single-domain JSON payload: %+v", domDetail)
	}

	// 7. Error cases: out-of-range domain and -d without -e.
	out, _, stderr = runCLI(t, reg, false, nil, "-e", "cissp", "-D", "-d", "99")
	if out.ExitCode != 2 || !strings.Contains(stderr, "domain 99 not found") {
		t.Fatalf("-e cissp -D -d 99 expected exit 2, got code=%d stderr=%q", out.ExitCode, stderr)
	}
	out, _, stderr = runCLI(t, reg, false, nil, "-D", "-d", "1")
	if out.ExitCode != 2 || !strings.Contains(stderr, "--domain requires --exam when using --list-domains") {
		t.Fatalf("-D -d 1 expected exit 2, got code=%d stderr=%q", out.ExitCode, stderr)
	}

	// 8. NO_COLOR=1 and --no-color emit zero ANSI codes even in TTY mode.
	for _, envAndArgs := range []struct {
		env  map[string]string
		args []string
	}{
		{map[string]string{"NO_COLOR": "1"}, []string{"-e", "cissp", "-D"}},
		{map[string]string{"NO_COLOR": "1"}, []string{"-e", "cissp", "-D", "-d", "1"}},
		{nil, []string{"-e", "cissp", "-D", "--no-color"}},
		{nil, []string{"-e", "cissp", "-D", "-d", "1", "--no-color"}},
	} {
		out, stdout, stderr := runCLI(t, reg, true, envAndArgs.env, envAndArgs.args...)
		if out.ExitCode != 0 || stderr != "" {
			t.Fatalf("no-color case %v failed: code=%d stderr=%q", envAndArgs.args, out.ExitCode, stderr)
		}
		if strings.Contains(stdout, "\x1b[") {
			t.Fatalf("no-color case %v emitted ANSI codes:\n%q", envAndArgs.args, stdout)
		}
	}
}

func TestCLITTYColorEnvAndTildeExpansion(t *testing.T) {
	reg := testRegistry(t)
	dataDir := t.TempDir()

	// 1. Help documents cross-platform environment variables and macOS/Linux/WSL defaults.
	out, stdout, stderr := runCLI(t, reg, false, nil, "--help")
	if out.ExitCode != 0 || stderr != "" {
		t.Fatalf("--help failed: code=%d stderr=%q", out.ExitCode, stderr)
	}
	for _, want := range []string{"ENVIRONMENT", "ISC2_DATA_DIR", "CLICOLOR", "Library/Application Support/isc2", "~/.local/share/isc2"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("--help missing %q:\n%s", want, stdout)
		}
	}

	// 2. CLICOLOR=0 disables ANSI color in TTY and sets Launch.NoColor=true.
	out, stdout, _ = runCLI(t, reg, true, map[string]string{"CLICOLOR": "0"}, "--list-exams")
	if out.ExitCode != 0 || strings.Contains(stdout, "\x1b[") {
		t.Fatalf("CLICOLOR=0 should suppress ANSI color: code=%d out=%q", out.ExitCode, stdout)
	}
	out, _, _ = runCLI(t, reg, true, map[string]string{"CLICOLOR": "0"}, "-e", "cissp", "--data-dir", dataDir)
	if out.ExitCode != 0 || out.Launch == nil || !out.Launch.NoColor {
		t.Fatalf("CLICOLOR=0 should propagate NoColor=true to TUI launch: %+v", out)
	}

	// 3. CLICOLOR_FORCE=1 overrides CLICOLOR=0, but NO_COLOR=1 still wins.
	out, stdout, _ = runCLI(t, reg, true, map[string]string{"CLICOLOR": "0", "CLICOLOR_FORCE": "1"}, "--list-exams")
	if out.ExitCode != 0 || !strings.Contains(stdout, "\x1b[") {
		t.Fatalf("CLICOLOR_FORCE=1 should re-enable ANSI color over CLICOLOR=0: code=%d out=%q", out.ExitCode, stdout)
	}
	out, stdout, _ = runCLI(t, reg, true, map[string]string{"CLICOLOR": "0", "CLICOLOR_FORCE": "1", "NO_COLOR": "1"}, "--list-exams")
	if out.ExitCode != 0 || strings.Contains(stdout, "\x1b[") {
		t.Fatalf("NO_COLOR=1 must win over CLICOLOR_FORCE=1: code=%d out=%q", out.ExitCode, stdout)
	}

	// 4. TERM=dumb disables ANSI color and propagates NoColor=true.
	out, stdout, _ = runCLI(t, reg, true, map[string]string{"TERM": "dumb"}, "--list-exams")
	if out.ExitCode != 0 || strings.Contains(stdout, "\x1b[") {
		t.Fatalf("TERM=dumb should suppress ANSI color: code=%d out=%q", out.ExitCode, stdout)
	}
	out, _, _ = runCLI(t, reg, true, map[string]string{"TERM": "dumb"}, "-e", "cissp", "--data-dir", dataDir)
	if out.ExitCode != 0 || out.Launch == nil || !out.Launch.NoColor {
		t.Fatalf("TERM=dumb should propagate NoColor=true to TUI launch: %+v", out)
	}

	// 5. Decoupled TTY: stdout-only TTY colors CLI output, while interactive TUI still requires stdin+stdout TTY.
	var outBuf, errBuf bytes.Buffer
	res := Execute([]string{"--list-exams"}, Deps{
		Registry:    reg,
		Stdout:      &outBuf,
		Stderr:      &errBuf,
		IsTTY:       false,
		IsStdoutTTY: true,
		Version:     "1.0.0-test",
		EnvGet:      func(string) string { return "" },
	})
	if res.ExitCode != 0 || !strings.Contains(outBuf.String(), "\x1b[") {
		t.Fatalf("stdout-only TTY should enable ANSI CLI color: code=%d out=%q", res.ExitCode, outBuf.String())
	}

	outBuf.Reset()
	errBuf.Reset()
	res = Execute([]string{"--data-dir", dataDir}, Deps{
		Registry:    reg,
		Stdout:      &outBuf,
		Stderr:      &errBuf,
		IsTTY:       false,
		IsStdoutTTY: true,
		Version:     "1.0.0-test",
		EnvGet:      func(string) string { return "" },
	})
	if res.ExitCode != 1 || res.Launch != nil || !strings.Contains(errBuf.String(), "requires a terminal") {
		t.Fatalf("stdout-only TTY must not launch interactive TUI: code=%d launch=%v err=%q", res.ExitCode, res.Launch, errBuf.String())
	}

	// 6. Tilde expansion on --export and --data-dir.
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	t.Setenv("USERPROFILE", fakeHome)
	out, stdout, stderr = runCLI(t, reg, false, nil, "--export", "~/sub/study-guide.md", "--data-dir", "~/custom-store")
	if out.ExitCode != 0 || stderr != "" {
		t.Fatalf("--export ~/... failed: code=%d stderr=%q", out.ExitCode, stderr)
	}
	wantExport := filepath.Join(fakeHome, "sub", "study-guide.md")
	if !strings.Contains(stdout, wantExport) {
		t.Fatalf("expected expanded export path %q in stdout, got %q", wantExport, stdout)
	}
	if _, err := os.Stat(wantExport); err != nil {
		t.Fatalf("expected exported file at %s, stat err=%v", wantExport, err)
	}
}
