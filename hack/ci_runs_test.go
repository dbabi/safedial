package hack

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// runID matches a GitHub Actions run ID: a number of 11 or more digits with no leading 0.
// shortcut: every such number counts as a run ID. The 10-digit IPv4 spelling 2130706433 and 017700000001 do not match;
// if a page ever needs another number that long, match "run <id>" instead.
var runID = regexp.MustCompile(`\b[1-9][0-9]{10,}\b`)

// TestCIRunExcerpts: every CI run that a Markdown page of the repository cites has results/ci/<run-id>.txt, the lines
// the docs cite from its log. GitHub deletes run logs after 90 days at most.
func TestCIRunExcerpts(t *testing.T) {
	// The top-level pages are named, not globbed, so a local page there that git ignores is not read.
	var pages []string
	for _, p := range []string{"README.md", "SECURITY.md", "AGENTS.md", "DECISIONS.md", "STATUS.md"} {
		pages = append(pages, filepath.Join("..", p))
	}
	for _, g := range []string{
		filepath.Join("..", "docs", "*.md"),
		filepath.Join("..", "docs", "wiki", "*.md"),
		filepath.Join("..", "docs", "design", "*.md"),
		filepath.Join("..", "mascot", "*.md"),
		filepath.Join("..", ".github", "*.md"),
	} {
		m, err := filepath.Glob(g)
		if err != nil {
			t.Fatal(err)
		}
		pages = append(pages, m...)
	}
	seen := map[string]bool{}
	citing := 0
	for _, p := range pages {
		text, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		ids := runID.FindAllString(string(text), -1)
		if len(ids) > 0 {
			citing++
		}
		for _, id := range ids {
			if seen[id] {
				continue
			}
			seen[id] = true
			if _, err := os.Stat(filepath.Join("..", "results", "ci", id+".txt")); err != nil {
				t.Errorf("%s cites CI run %s, but results/ci/%s.txt is missing", p, id, id)
			}
		}
	}
	t.Logf("%d of %d pages cite %d CI runs", citing, len(pages), len(seen))
}
