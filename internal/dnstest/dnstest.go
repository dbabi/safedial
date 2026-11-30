// Package dnstest is a tiny authoritative DNS server for tests: A and AAAA answers over UDP on a loopback address,
// from a table the test fills, with a per-name query count and an optional per-query answer function for rebinding.
// It answers whatever it is given, so tests can serve every bad answer a hostile name server could.
//
// It also holds the test port range. Every test server listens on 127.0.0.1, on the first port from 18130 to 18139
// that is free when it starts: Start for this DNS server, Listen for a TCP server. Two test runs on one machine then
// take different ports.
package dnstest

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
)

// DNS record types.
const (
	TypeA    = 1
	TypeAAAA = 28
)

// AnswerFunc answers query number n (from 1) for a name: the addresses to answer, of any family. The server keeps the
// ones of the queried type: IPv4 for A, IPv6 (IPv4-mapped included) for AAAA.
type AnswerFunc func(qtype uint16, n int) []netip.Addr

// Server is a running test DNS server.
type Server struct {
	Addr string // host:port it listens on
	pc   net.PacketConn
	mu   sync.Mutex
	fns  map[string]AnswerFunc
	n    map[string]int
	done chan struct{}
}

// The test port range (DECISIONS 13 and 35).
const firstPort, lastPort = 18130, 18139

// first returns what listen returns for the first port where it succeeds, trying the test range from start in steps
// of step: from the bottom (firstPort, 1) or from the top (lastPort, -1).
func first[T any](network string, start, step int, listen func(network, addr string) (T, error)) (T, error) {
	var err error
	for p := start; firstPort <= p && p <= lastPort; p += step {
		var l T
		if l, err = listen(network, net.JoinHostPort("127.0.0.1", strconv.Itoa(p))); err == nil {
			return l, nil
		}
	}
	var zero T
	return zero, fmt.Errorf("dnstest: no free %s port in the test range, 127.0.0.1:%d-%d: %w", network, firstPort, lastPort, err)
}

// Listen listens for TCP on 127.0.0.1, on the first free port in the test range.
func Listen() (net.Listener, error) { return first("tcp", firstPort, 1, net.Listen) }

// ListenTop is Listen from the top of the range down. Servers fill the range from the bottom, so a test that needs a
// port where nothing listens can close this listener and dial its port.
func ListenTop() (net.Listener, error) { return first("tcp", lastPort, -1, net.Listen) }

// Start listens for UDP on 127.0.0.1, on the first free port in the test range, and serves until Close.
func Start() (*Server, error) {
	pc, err := first("udp", firstPort, 1, net.ListenPacket)
	if err != nil {
		return nil, err
	}
	s := &Server{Addr: pc.LocalAddr().String(), pc: pc, fns: map[string]AnswerFunc{}, n: map[string]int{}, done: make(chan struct{})}
	go s.serve()
	return s, nil
}

// Close stops the server.
func (s *Server) Close() error {
	err := s.pc.Close()
	<-s.done
	return err
}

func canon(name string) string { return strings.TrimSuffix(strings.ToLower(name), ".") }

// Set answers name with addrs on every query. No addresses: the name exists with no records of either type.
func (s *Server) Set(name string, addrs ...netip.Addr) {
	s.Handle(name, func(uint16, int) []netip.Addr { return addrs })
}

// Handle answers name with fn.
func (s *Server) Handle(name string, fn AnswerFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fns[canon(name)] = fn
	s.n[canon(name)] = 0
}

// Queries is how many A and AAAA queries name has had since it was last set.
func (s *Server) Queries(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.n[canon(name)]
}

// Resolver is a pure-Go resolver that asks only this server.
func (s *Server) Resolver() *net.Resolver {
	return &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "udp", s.Addr)
	}}
}

func (s *Server) serve() {
	defer close(s.done)
	buf := make([]byte, 1500)
	for {
		n, from, err := s.pc.ReadFrom(buf)
		if err != nil {
			return
		}
		if resp, err := s.answer(buf[:n]); err == nil {
			_, _ = s.pc.WriteTo(resp, from)
		}
	}
}

// Query is a parsed question.
type Query struct {
	ID    uint16
	Name  string // lower case, no trailing dot
	Type  uint16
	Class uint16
	raw   []byte // the question section as sent
}

var errMalformed = errors.New("dnstest: malformed query")

// ParseQuery reads the header and first question of a DNS query.
func ParseQuery(m []byte) (Query, error) {
	if len(m) < 12 || binary.BigEndian.Uint16(m[4:]) < 1 || m[2]&0x80 != 0 {
		return Query{}, errMalformed
	}
	var labels []string
	o := 12
	for {
		if o >= len(m) {
			return Query{}, errMalformed
		}
		l := int(m[o])
		o++
		if l == 0 {
			break
		}
		if l > 63 || o+l > len(m) {
			return Query{}, errMalformed // compression pointers never appear in a query's first name
		}
		labels = append(labels, string(m[o:o+l]))
		o += l
	}
	if o+4 > len(m) {
		return Query{}, errMalformed
	}
	q := Query{ID: binary.BigEndian.Uint16(m), Name: canon(strings.Join(labels, ".")),
		Type: binary.BigEndian.Uint16(m[o:]), Class: binary.BigEndian.Uint16(m[o+2:]), raw: m[12 : o+4]}
	return q, nil
}

func (s *Server) answer(m []byte) ([]byte, error) {
	q, err := ParseQuery(m)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	fn, ok := s.fns[q.Name]
	if ok && (q.Type == TypeA || q.Type == TypeAAAA) {
		s.n[q.Name]++
	}
	count := s.n[q.Name]
	s.mu.Unlock()
	var addrs []netip.Addr
	if ok && q.Class == 1 && (q.Type == TypeA || q.Type == TypeAAAA) {
		addrs = fn(q.Type, count)
	}
	return Response(q, ok, addrs), nil
}

// Response builds the reply to q: NXDOMAIN unless exists, else the addresses of q's type, TTL 0.
func Response(q Query, exists bool, addrs []netip.Addr) []byte {
	var rrs [][]byte
	for _, a := range addrs {
		var rd []byte
		switch {
		case q.Type == TypeA && a.Is4():
			b := a.As4()
			rd = b[:]
		case q.Type == TypeAAAA && a.Is6():
			b := a.As16()
			rd = b[:]
		default:
			continue
		}
		rr := []byte{0xc0, 12} // the question's name
		rr = binary.BigEndian.AppendUint16(rr, q.Type)
		rr = binary.BigEndian.AppendUint16(rr, 1)
		rr = binary.BigEndian.AppendUint32(rr, 0)
		rr = binary.BigEndian.AppendUint16(rr, uint16(len(rd)))
		rrs = append(rrs, append(rr, rd...))
	}
	flags := uint16(0x8580) // QR, AA, RD, RA
	if !exists {
		flags |= 3 // NXDOMAIN
	}
	out := binary.BigEndian.AppendUint16(nil, q.ID)
	out = binary.BigEndian.AppendUint16(out, flags)
	out = binary.BigEndian.AppendUint16(out, 1)
	out = binary.BigEndian.AppendUint16(out, uint16(len(rrs)))
	out = append(out, 0, 0, 0, 0)
	out = append(out, q.raw...)
	for _, rr := range rrs {
		out = append(out, rr...)
	}
	return out
}
