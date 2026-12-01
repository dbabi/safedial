package hack

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestBenchMedian: bench-median.awk takes the median of each column as numbers, the mean of the middle two for an even
// count, rounds ns/op to the nearest integer, and drops the -GOMAXPROCS suffix but not a hyphen in the name.
func TestBenchMedian(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("hack/results.sh runs on Unix only")
	}
	awk, err := exec.LookPath("awk")
	if err != nil {
		t.Skip("awk not installed")
	}
	cmd := exec.Command(awk, "-f", "bench-median.awk")
	// as strings, "10.6" < "100.1" < "9.5", and the median would be 100.1
	cmd.Stdin = strings.NewReader(`goos: linux
BenchmarkCheck/8.8.8.8-4                	1000	       100.1 ns/op	       0 B/op	       0 allocs/op
BenchmarkCheck/8.8.8.8-4                	1000	         9.5 ns/op	       0 B/op	       0 allocs/op
BenchmarkCheck/8.8.8.8-4                	1000	        10.6 ns/op	       0 B/op	       0 allocs/op
BenchmarkResolve/safedial-no-own-4      	1000	        1000 ns/op	    9430 B/op	     130 allocs/op
BenchmarkResolve/safedial-no-own-4      	1000	        3000 ns/op	    9428 B/op	     128 allocs/op
PASS
ok  	github.com/dbabi/safedial	1.000s
`)
	got, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	line := "%-40s%14d ns/op%7d B/op%5d allocs/op\n"
	want := fmt.Sprintf(line, "BenchmarkCheck/8.8.8.8", 11, 0, 0) +
		fmt.Sprintf(line, "BenchmarkResolve/safedial-no-own", 2000, 9429, 129)
	if string(got) != want {
		t.Errorf("got:\n%swant:\n%s", got, want)
	}
}

// TestResultsLintStops: results.sh stops at a failed lint check, and a relative output directory is taken from the
// caller's directory. Stubs stand in for go, gofmt and shellcheck, and only go vet fails.
func TestResultsLintStops(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("hack/results.sh runs on Unix only")
	}
	script, err := filepath.Abs("results.sh")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"go": `[ "$1" != vet ]`, "gofmt": "exit 0", "shellcheck": "exit 0"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("sh", script, "1s", "out")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if log, err := cmd.CombinedOutput(); err == nil {
		t.Errorf("results.sh exited 0 after go vet failed:\n%s", log)
	}
	lint, err := os.ReadFile(filepath.Join(dir, "out", "lint.txt"))
	if err != nil {
		t.Fatalf("lint.txt is not under the caller's directory: %v", err)
	}
	if lines := strings.Split(strings.TrimSpace(string(lint)), "\n"); lines[len(lines)-1] == "docs-lint: clean" {
		t.Errorf("lint.txt ends with docs-lint: clean after go vet failed:\n%s", lint)
	}
	if _, err := os.Stat(filepath.Join(dir, "out", "test.txt")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("results.sh went on to test.txt after go vet failed (stat: %v)", err)
	}
}
