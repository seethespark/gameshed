package server

import (
	"log"
	"log/slog"
	"net/netip"
)

// netipAddr is an address a connection came from. It is counted, never logged.
type netipAddr = netip.Addr

// fixed replaces whatever the HTTP library wants to say, which can include an address.
type fixed struct{ to *slog.Logger }

func (f fixed) Write(p []byte) (int, error) {
	f.to.Warn("the HTTP server reported a fault")
	return len(p), nil
}

func slogDiscarding(to *slog.Logger) *log.Logger { return log.New(fixed{to}, "", 0) }
