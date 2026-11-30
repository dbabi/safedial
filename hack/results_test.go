package hack

import (
	"fmt"
	"os/exec"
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
