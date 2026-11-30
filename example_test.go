package safedial_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"

	"github.com/dbabi/safedial"
)

// A drop-in http.Client: every connection, redirects included, is resolved once, checked and pinned.
func ExampleDialer_Transport() {
	d := &safedial.Dialer{}
	client := &http.Client{Transport: d.Transport()}
	_, err := client.Get("http://169.254.169.254/latest/meta-data/")
	fmt.Println(errors.Is(err, safedial.Metadata))
	// Output: true
}

// The Dialer has net.Dialer's DialContext, so it fits anything that takes a dial function.
func ExampleDialer_DialContext() {
	var dial func(ctx context.Context, network, addr string) (net.Conn, error) = (&safedial.Dialer{}).DialContext
	_, err := dial(context.Background(), "tcp", "[::ffff:127.0.0.1]:6379")
	var re *safedial.RefusedError
	if errors.As(err, &re) {
		fmt.Println(re.Reason.String(), re.Inner, re.InnerReason.String())
	}
	// Output: ipv4-mapped 127.0.0.1 loopback
}

func ExampleCheck() {
	for _, s := range []string{"8.8.8.8", "100.100.100.200", "64:ff9b::a9fe:a9fe", "2002:c0a8:101::1", "2606:4700::1"} {
		fmt.Println(s, safedial.Check(netip.MustParseAddr(s)))
	}
	// Output:
	// 8.8.8.8 <nil>
	// 100.100.100.200 safedial: refused 100.100.100.200 is metadata
	// 64:ff9b::a9fe:a9fe safedial: refused 64:ff9b::a9fe:a9fe is nat64 of 169.254.169.254 (metadata)
	// 2002:c0a8:101::1 safedial: refused 2002:c0a8:101::1 is 6to4 of 192.168.1.1 (private)
	// 2606:4700::1 <nil>
}

// Resolve returns the checked addresses without dialing, for callers that pin them elsewhere, such as a firewall set.
func ExampleDialer_Resolve() {
	d := &safedial.Dialer{}
	_, err := d.Resolve(context.Background(), "tcp", "fd00:ec2::254")
	fmt.Println(err)
	// Output: safedial: refused fd00:ec2::254 is metadata
}
