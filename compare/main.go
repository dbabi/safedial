// Command compare runs safedial's address corpus through code.dny.dev/ssrf's address check, which needs no network,
// and prints where the two disagree. It is a separate module so safedial itself has no dependencies.
package main

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"os"

	"code.dny.dev/ssrf"
	"github.com/dbabi/safedial"
)

func main() {
	b, err := os.ReadFile("../testdata/corpus.json")
	if err != nil {
		panic(err)
	}
	var c struct {
		Cases []struct{ Addr, Reason string }
	}
	if err := json.Unmarshal(b, &c); err != nil {
		panic(err)
	}
	guards := []struct {
		name string
		g    *ssrf.Guardian
	}{
		{"ssrf default", ssrf.New()},
		{"ssrf +NAT64", ssrf.New(ssrf.WithAllowedV6Prefixes(ssrf.IPv6NAT64Prefix))},
	}
	verdict := func(err error) string {
		if err != nil {
			return "refuse"
		}
		return "allow"
	}
	fmt.Printf("%-40s %-16s %-13s %-13s\n", "address", "safedial", guards[0].name, guards[1].name)
	diff := make([]int, len(guards))
	for _, k := range c.Cases {
		a, err := netip.ParseAddr(k.Addr)
		if err != nil || a.Zone() != "" {
			continue // ssrf's check takes no zones
		}
		sd := safedial.Check(a)
		row := fmt.Sprintf("%-40s %-16s", k.Addr, map[bool]string{true: "allow", false: "refuse " + k.Reason}[sd == nil])
		mark := false
		for i, g := range guards {
			v := verdict(g.g.SafeAddr(a))
			if v != verdict(sd) {
				diff[i]++
				v += " *"
				mark = true
			}
			row += fmt.Sprintf(" %-13s", v)
		}
		if mark {
			fmt.Println(row)
		}
	}
	fmt.Printf("\n%d corpus addresses; rows above are disagreements (*). ssrf default: %d, ssrf +NAT64: %d\n", len(c.Cases), diff[0], diff[1])
}
