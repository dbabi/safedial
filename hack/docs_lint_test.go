// From agentbox hack/docs_lint_test.go (Apache-2.0, same author).
package hack

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// runDocsLint runs docs-lint.sh under dash on the given files and returns its findings, one "file:line: rule" each.
func runDocsLint(t *testing.T, files ...string) []string {
	t.Helper()
	dash, err := exec.LookPath("dash")
	if err != nil {
		t.Skip("dash not installed")
	}
	out, err := exec.Command(dash, append([]string{"docs-lint.sh"}, files...)...).Output()
	if _, ok := err.(*exec.ExitError); err != nil && !ok {
		t.Fatal(err)
	}
	if (err == nil) != (len(out) == 0) {
		t.Fatalf("exit status %v does not match the findings:\n%s", err, out)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if lines[0] == "" {
		return nil
	}
	return lines
}

// TestDocsLintRules: each rule fires on its bad line, and only there. Evidence in a fenced code block or in
// Testing-and-Gates.md passes.
func TestDocsLintRules(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "exists.md"), nil, 0o644)
	bad := []struct{ rule, line string }{
		{"plan-version", "This follows design v5.3."},
		{"staffing", "Two engineers build it."},
		{"schedule", "The 16-week plan ends in March."},
		{"phase-weeks", "The rows are phases, not weeks."},
		{"proposal-letter", "Proposal B adds a cache."},
		{"planning-record", "See LEDGER.md for the reason."},
		{"finding-id", "This fixes finding-12."},
		{"plan-section", "As in plan §4.2."},
		{"author-path", "Run it from /" + "Users/someone/src."},
		{"author-path", "The repo is in /" + "Volumes/work/safedial."},
		{"private-key", "-----BEGIN " + "OPENSSH PRIVATE KEY-----"},
		{"commit-evidence", "The gate passed at `fb89de4`."},
		{"suite-id", "The w3-firewall suite runs it."},
		{"gate-count", "All 54 checks passed."},
		{"broken-link", "Read [the guide](missing.md)."},
	}
	good := []string{
		"# A page",
		"Read [the guide](exists.md#a-heading), [the site](https://example.com) and [the top](#a-page).",
		"<img src=\"exists.md\" alt=\"\">",
		"Use safedial v0.1.0 with Go 1.26. The ledger of answers keeps every row.",
		"```sh",
		"git show fb89de4 # at `fb89de4`, the w3-firewall suite: 54 checks passed",
		"[nothing](missing-in-code.md)",
		"```",
		"[ref]: exists.md",
	}
	var text []string
	var want []string
	for i, b := range bad {
		text = append(text, b.line)
		f := filepath.Join(dir, "page.md") + ":" + strconv.Itoa(i+1) + ": " + b.rule
		if b.rule == "broken-link" {
			f += " missing.md"
		}
		want = append(want, f)
	}
	text = append(text, good...)
	page := filepath.Join(dir, "page.md")
	os.WriteFile(page, []byte(strings.Join(text, "\n")+"\n"), 0o644)
	got := runDocsLint(t, page)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("findings:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	tg := filepath.Join(dir, "Testing-and-Gates.md")
	os.WriteFile(tg, []byte("| `w3-firewall` | Passed: 54 checks passed | at `fb89de4` |\n"), 0o644)
	if got := runDocsLint(t, tg); got != nil {
		t.Errorf("evidence in Testing-and-Gates.md must pass: %q", got)
	}
}

// TestDocsLintRepo: the docs in this checkout pass.
func TestDocsLintRepo(t *testing.T) {
	if got := runDocsLint(t); got != nil {
		t.Errorf("hack/docs-lint.sh fails on the repo docs:\n%s", strings.Join(got, "\n"))
	}
}

// TestDocsLintDesign: with no files, the script applies its privacy rules to docs/design/*.md. A copy of it runs in a
// tree that holds only that copy and one design page; the pages the tree lacks give no findings.
func TestDocsLintDesign(t *testing.T) {
	script, err := os.ReadFile("docs-lint.sh")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	os.Mkdir(filepath.Join(root, "hack"), 0o755)
	os.MkdirAll(filepath.Join(root, "docs", "design"), 0o755)
	os.WriteFile(filepath.Join(root, "hack", "docs-lint.sh"), script, 0o755)
	os.WriteFile(filepath.Join(root, "docs", "design", "page.md"), []byte("Run it from /"+"Users/someone/src.\n"), 0o644)
	t.Chdir(filepath.Join(root, "hack"))
	want := "docs/design/page.md:1: author-path"
	if got := strings.Join(runDocsLint(t), "\n"); got != want {
		t.Errorf("findings:\n%s\nwant:\n%s", got, want)
	}
}
