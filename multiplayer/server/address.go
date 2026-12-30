package server

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

// The limits by address (SPEC.md §8).
const (
	addressConns   = 20
	refusedTickets = 20 // a minute
)

type address struct {
	conns int
	spent float64 // refused tickets, draining at refusedTickets a minute
	at    time.Time
}

func (a *address) drain(now time.Time) {
	if d := now.Sub(a.at); d > 0 {
		a.spent = max(0, a.spent-d.Minutes()*refusedTickets)
		a.at = now
	}
}

// addresses counts per address, in memory only. Addresses are never logged or written.
type addresses struct {
	mu    sync.Mutex
	all   map[netip.Addr]*address
	total int
	swept time.Time
}

// clientOf is who is asking: what Caddy passes on, believed only from this machine. An IPv6
// address counts as its /64.
func clientOf(r *http.Request) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	addr, _ := netip.ParseAddr(host)
	if addr.IsLoopback() {
		if forwarded := r.Header.Values("X-Forwarded-For"); len(forwarded) > 0 {
			last := forwarded[len(forwarded)-1]
			last = last[strings.LastIndexByte(last, ',')+1:]
			if a, err := netip.ParseAddr(strings.TrimSpace(last)); err == nil {
				addr = a
			}
		}
	}
	addr = addr.Unmap().WithZone("")
	if addr.Is6() {
		p, _ := addr.Prefix(64)
		addr = p.Addr()
	}
	return addr
}

// open takes a place for a connection, or refuses.
func (l *addresses) open(a netip.Addr, now time.Time, most int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.swept) >= time.Minute {
		for k, v := range l.all {
			if v.drain(now); v.conns == 0 && v.spent == 0 {
				delete(l.all, k)
			}
		}
		l.swept = now
	}
	v := l.all[a]
	if v == nil {
		v = &address{at: now}
		l.all[a] = v
	}
	v.drain(now)
	if l.total >= most || v.conns >= addressConns || v.spent > refusedTickets-1 {
		return false
	}
	v.conns++
	l.total++
	return true
}

func (l *addresses) close(a netip.Addr) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if v := l.all[a]; v != nil {
		v.conns--
		l.total--
	}
}

func (l *addresses) refused(a netip.Addr, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if v := l.all[a]; v != nil {
		v.drain(now)
		v.spent++
	}
}

func (l *addresses) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.total
}
