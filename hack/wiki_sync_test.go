package hack

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var (
	// linkTarget matches the target of an inline link or image, after any spaces. Unlike wiki-sync.py's LINK, it needs
	// neither the label nor a ")" right after the target. So neither brackets in the label nor a title can hide a link
	// that the script left alone.
	linkTarget = regexp.MustCompile(`\]\(\s*([^)\s]+)`)
	absolute   = regexp.MustCompile(`^(https?:|mailto:|#)`)
)

// TestWikiSync: hack/wiki-sync.py writes one wiki page per docs/wiki/*.md, README.md as Home.md, plus _Sidebar.md and
// _Footer.md. Every inline link it writes is a URL, an anchor or a wiki page. The script converts links in fenced code
// blocks too, and docs-lint.sh skips those, so a link to a missing page there fails here and nowhere else before merge.
func TestWikiSync(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 not installed")
	}
	dir := t.TempDir()
	// go test caches by the files this process touches; stat the script so a change to it reruns the test
	if _, err := os.Stat("wiki-sync.py"); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(py, "-I", "wiki-sync.py", "../docs/wiki", dir, "dbabi/safedial").CombinedOutput(); err != nil {
		t.Fatalf("wiki-sync.py: %v\n%s", err, out)
	}
	src, _ := filepath.Glob(filepath.Join("..", "docs", "wiki", "*.md"))
	if len(src) == 0 {
		t.Fatal("no pages in docs/wiki")
	}
	pages := map[string]bool{}
	want := []string{"_Footer.md", "_Sidebar.md"}
	for _, f := range src {
		p := strings.TrimSuffix(filepath.Base(f), ".md")
		if p == "README" {
			p = "Home"
		}
		pages[p] = true
		want = append(want, p+".md")
	}
	slices.Sort(want)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	if !slices.Equal(got, want) {
		t.Fatalf("wiki-sync.py wrote %q, want %q", got, want)
	}
	links := 0
	for _, name := range got {
		text, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range linkTarget.FindAllStringSubmatch(string(text), -1) {
			links++
			if p, _, _ := strings.Cut(m[1], "#"); !pages[p] && !absolute.MatchString(m[1]) {
				t.Errorf("%s: link %s is not a URL, an anchor or a wiki page", name, m[1])
			}
		}
	}
	t.Logf("%d pages, _Sidebar.md and _Footer.md, with %d inline links", len(pages), links)
}
