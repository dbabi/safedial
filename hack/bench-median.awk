# bench-median.awk: the median of each column over each benchmark's runs in a `go test -bench -count N` log, one line
# per benchmark in the order they first appear, without the -GOMAXPROCS suffix. hack/results.sh writes
# results/bench-summary.txt with it. An even number of runs takes the mean of the middle two.

function median(unit, name,    v, i, j, t, n) {
	n = runs[name]
	for (i = 1; i <= n; i++) v[i] = val[unit, name, i]
	for (i = 2; i <= n; i++)
		for (j = i; j > 1 && v[j - 1] > v[j]; j--) { t = v[j]; v[j] = v[j - 1]; v[j - 1] = t }
	return n % 2 ? v[(n + 1) / 2] : (v[n / 2] + v[n / 2 + 1]) / 2
}

$1 ~ /^Benchmark/ && $4 == "ns/op" {
	name = $1
	sub(/-[0-9]+$/, "", name)
	if (!(name in runs)) order[++names] = name
	k = ++runs[name]
	for (i = 3; i < NF; i += 2) val[$(i + 1), name, k] = $i + 0 # + 0: compare as numbers, not strings
}

END {
	for (i = 1; i <= names; i++) {
		name = order[i]
		printf "%-40s%14d ns/op%7d B/op%5d allocs/op\n", name, median("ns/op", name) + 0.5,
			median("B/op", name), median("allocs/op", name)
	}
}
