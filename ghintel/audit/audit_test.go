package audit

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/c1ayooo/4zreco/ghintel/quarantine"
)

func TestAuditLevels(t *testing.T) {
	sha := strings.Repeat("a", 64)
	cases := []struct {
		name        string
		findings    string
		want        Level
		wantSummary string
	}{
		{"safe", "[]", LevelSafe, "未发现"},
		{"suspicious", `[{"id":"AUD-1","title":"odd download","severity":"medium","status":"candidate","location":"content:3","impact":"downloads later"}]`, LevelSuspicious, "可疑"},
		{"dangerous", `[{"id":"AUD-2","title":"reverse shell","severity":"high","status":"confirmed","location":"content:7","impact":"operator host"}]`, LevelDangerous, "高危"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			workdir := t.TempDir()
			if err := os.WriteFile(filepath.Join(workdir, "content"), []byte("third party"), 0o600); err != nil {
				t.Fatal(err)
			}
			runner := Runner{Bin: writeScript(t, reportBody(tc.findings)), Dir: t.TempDir(), Timeout: 5 * time.Second}
			verdict, err := runner.Audit(context.Background(), workdir, quarantine.Meta{SHA: sha})
			if err != nil {
				t.Fatalf("Audit: %v", err)
			}
			if verdict.Level != tc.want {
				t.Fatalf("level = %q, want %q (summary %q)", verdict.Level, tc.want, verdict.Summary)
			}
			if !strings.Contains(verdict.Summary, tc.wantSummary) {
				t.Fatalf("summary = %q, want substring %q", verdict.Summary, tc.wantSummary)
			}
			if verdict.ReportDir == "" {
				t.Fatal("ReportDir is empty")
			}
			if tc.want != LevelSafe && len(verdict.Findings) == 0 {
				t.Fatal("findings were not read")
			}

			raw, err := os.ReadFile(filepath.Join(verdict.ReportDir, "argv.txt"))
			if err != nil {
				t.Fatalf("read argv: %v", err)
			}
			args := string(raw)
			for _, want := range []string{
				"--workdir\n" + workdir,
				"--report-dir\n" + verdict.ReportDir,
				"--output-format\nstream-json",
				"--timeout\n5",
				"-p\n" + Prompt,
			} {
				if !strings.Contains(args, want) {
					t.Fatalf("argv missing %q:\n%s", want, args)
				}
			}
		})
	}
}

// TestAuditLeavesReportDirToBinary reproduces the real integration failure:
// cyber-audit exits 1 with "report directory must be new" when the runner
// creates --report-dir before spawning it. The fake binary also uses plain
// mkdir, so a pre-created directory makes this test fail closed.
func TestAuditLeavesReportDirToBinary(t *testing.T) {
	runner := Runner{
		Bin:     writeScript(t, reportBody(`[]`)),
		Dir:     t.TempDir(),
		Timeout: 5 * time.Second,
	}
	verdict, err := runner.Audit(context.Background(), t.TempDir(), quarantine.Meta{SHA: strings.Repeat("e", 64)})
	if err != nil {
		t.Fatalf("Audit: %v", err)
	}
	if verdict.Level != LevelSafe {
		t.Fatalf("level = %q, want safe; summary = %q", verdict.Level, verdict.Summary)
	}
	if _, err := os.Stat(filepath.Join(verdict.ReportDir, "findings.json")); err != nil {
		t.Fatalf("auditor did not create the report: %v", err)
	}
}

func TestAuditAcceptsObjectFindings(t *testing.T) {
	runner := Runner{
		Bin:     writeScript(t, reportBody(`{"findings":[{"id":"AUD-3","title":"later","severity":"medium"}]}`)),
		Dir:     t.TempDir(),
		Timeout: 5 * time.Second,
	}
	verdict, err := runner.Audit(context.Background(), t.TempDir(), quarantine.Meta{SHA: strings.Repeat("b", 64)})
	if err != nil {
		t.Fatalf("Audit: %v", err)
	}
	if verdict.Level != LevelSuspicious || len(verdict.Findings) != 1 {
		t.Fatalf("verdict = %+v", verdict)
	}
}

func TestAuditFailsClosed(t *testing.T) {
	sha := strings.Repeat("c", 64)
	cases := []struct {
		name string
		bin  func(t *testing.T) string
		want string
	}{
		{"process-failed", func(t *testing.T) string { return writeScript(t, "exit 7\n") }, "审计进程失败"},
		{"missing-report", func(t *testing.T) string { return writeScript(t, ":\n") }, "findings.json"},
		{"unparseable-report", func(t *testing.T) string { return writeScript(t, reportBody("{")) }, "无法解析"},
		{"no-bin", func(t *testing.T) string { return "" }, "未配置审计程序"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runner := Runner{Bin: tc.bin(t), Dir: t.TempDir(), Timeout: 5 * time.Second}
			verdict, err := runner.Audit(context.Background(), t.TempDir(), quarantine.Meta{SHA: sha})
			if err != nil {
				t.Fatalf("fail-closed Audit returned error: %v", err)
			}
			if verdict.Level != LevelDangerous {
				t.Fatalf("level = %q, want dangerous", verdict.Level)
			}
			if !strings.Contains(verdict.Summary, tc.want) {
				t.Fatalf("summary = %q, want substring %q", verdict.Summary, tc.want)
			}
		})
	}
}

func TestAuditTimeoutFailsClosed(t *testing.T) {
	runner := Runner{
		Bin:     writeScript(t, "exec sleep 5\n"),
		Dir:     t.TempDir(),
		Timeout: 100 * time.Millisecond,
	}
	verdict, err := runner.Audit(context.Background(), t.TempDir(), quarantine.Meta{SHA: strings.Repeat("d", 64)})
	if err != nil {
		t.Fatalf("timeout Audit returned error: %v", err)
	}
	if verdict.Level != LevelDangerous || !strings.Contains(verdict.Summary, "超时") {
		t.Fatalf("verdict = %+v", verdict)
	}
}

func writeScript(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "audit.sh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nset -eu\n"+body), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func reportBody(findings string) string {
	return `workdir=""
report=""
original_args=$(printf '%s\n' "$@")
while [ "$#" -gt 0 ]; do
  case "$1" in
    --workdir) workdir="$2"; shift 2 ;;
    --report-dir) report="$2"; shift 2 ;;
    *) shift ;;
  esac
done
# Plain mkdir on purpose: cyber-audit refuses a --report-dir that already
# exists. If the runner pre-creates it, this script fails and every audit
# below falls closed instead of producing the expected verdict.
mkdir "$report"
printf '%s\n' "$original_args" > "$report/argv.txt"
cat > "$report/findings.json" <<'JSON'
` + findings + `
JSON
`
}
