package usage

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
)

// ServerFaults makes what records the server's own faults, while collecting is allowed. One that
// happens while another is being recorded is dropped, so that a fault in recording can't go round.
func (s *Service) ServerFaults(collecting func(context.Context) bool) func(context.Context, Fault) {
	var busy atomic.Bool
	return func(ctx context.Context, f Fault) {
		if !busy.CompareAndSwap(false, true) {
			return
		}
		defer busy.Store(false)
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		if !collecting(ctx) {
			return
		}
		f.Browser, f.Build = "server", serverBuild
		if err := s.Break(ctx, f); err != nil {
			slog.Warn("a fault couldn't be counted", "err", err)
		}
	}
}

// Watch passes every log line on to next, and records those that are errors. Only the line's own
// words, which are ours, and where it was written: none of its details.
func Watch(next slog.Handler, record func(context.Context, Fault)) slog.Handler {
	return watcher{next, record}
}

type watcher struct {
	slog.Handler
	record func(context.Context, Fault)
}

func (w watcher) Handle(ctx context.Context, r slog.Record) error {
	if r.Level >= slog.LevelError {
		frame, _ := runtime.CallersFrames([]uintptr{r.PC}).Next()
		w.record(ctx, Fault{Message: Clean(r.Message), Position: at(frame)})
	}
	return w.Handler.Handle(ctx, r)
}

func (w watcher) WithAttrs(a []slog.Attr) slog.Handler {
	return watcher{w.Handler.WithAttrs(a), w.record}
}

func (w watcher) WithGroup(name string) slog.Handler {
	return watcher{w.Handler.WithGroup(name), w.record}
}

// Recover records a panic, and then lets it carry on as it would have.
func Recover(next http.Handler, record func(context.Context, Fault)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			v := recover()
			if v == nil {
				return
			}
			if v != http.ErrAbortHandler {
				record(r.Context(), Fault{Message: Clean("panic: " + fmt.Sprint(v)), Position: panicked()})
			}
			panic(v)
		}()
		next.ServeHTTP(w, r)
	})
}

// panicked is the first of our own lines below a panic.
func panicked() string {
	pc := make([]uintptr, 32)
	frames := runtime.CallersFrames(pc[:runtime.Callers(3, pc)])
	for {
		f, more := frames.Next()
		if strings.HasPrefix(f.Function, "gameshed/") || strings.HasPrefix(f.Function, "main.") {
			return at(f)
		}
		if !more {
			return ""
		}
	}
}

// at is a line of our code, from the module's root, which is website/ in the repository.
func at(f runtime.Frame) string {
	file := f.File
	for _, top := range []string{"/internal/", "/cmd/"} {
		if i := strings.LastIndex(file, top); i >= 0 {
			return fmt.Sprintf("%s:%d", file[i+1:], f.Line)
		}
	}
	return fmt.Sprintf("%s:%d", file[strings.LastIndex(file, "/")+1:], f.Line)
}
