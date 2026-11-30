package safedial

import (
	"errors"
	"net/netip"
)

// RefusedError is an address the checks refused. A Dialer refuses the whole name when any one answer fails, and
// returns the first failing answer here.
type RefusedError struct {
	Host   string     // the name as dialed; empty for Check and IP literals
	Addr   netip.Addr // the refused address
	Reason Reason
	// Inner is the IPv4 address a NAT64, 6to4 or IPv4-mapped address carries, and InnerReason why it is refused
	// (zero for a mapped address whose IPv4 address would pass: mapped addresses are refused whatever they map).
	Inner       netip.Addr
	InnerReason Reason
}

func (e *RefusedError) Error() string {
	s := "safedial: refused "
	if e.Host != "" && e.Host != e.Addr.String() {
		s += e.Host + ": "
	}
	s += e.Addr.String() + " is " + e.Reason.String()
	if e.Inner.IsValid() {
		s += " of " + e.Inner.String()
		if e.InnerReason != 0 {
			s += " (" + e.InnerReason.String() + ")"
		}
	}
	return s
}

// Unwrap gives the Reason and, for a wrapped address, the InnerReason, so errors.Is matches either.
func (e *RefusedError) Unwrap() []error {
	if e.InnerReason != 0 {
		return []error{e.Reason, e.InnerReason}
	}
	return []error{e.Reason}
}

// DialError is a dial that reached none of the checked addresses. Err is the last address's failure: the one the rest
// of the budget went to.
type DialError struct {
	Host  string
	Addrs []netip.Addr // every address tried, in order
	Err   error
}

func (e *DialError) Error() string { return "safedial: dial " + e.Host + ": " + e.Err.Error() }
func (e *DialError) Unwrap() error { return e.Err }

// ErrNoAddress is a name that resolved to no address of the network's family.
var ErrNoAddress = errors.New("safedial: no address")

// ErrNetwork is a network other than tcp, tcp4, tcp6, udp, udp4 or udp6.
var ErrNetwork = errors.New("safedial: unsupported network")
