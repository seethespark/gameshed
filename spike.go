package main

// Throwaway: GS3 measures Argon2id inside a Vercel function. Never merged.

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/argon2"
)

var started = time.Now()
var served atomic.Int64

func limit(s string, lo, hi, def int) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return min(max(n, lo), hi)
}

func spike(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p := limit(q.Get("p"), 1, 4, 1)
	at := limit(q.Get("together"), 1, 8, 1)
	m := limit(q.Get("mib"), 8, 64, 64)
	first := served.Add(1) == 1
	salt := make([]byte, 16)
	rand.Read(salt)
	ms := make([]int64, at)
	var wg sync.WaitGroup
	t0 := time.Now()
	for i := range ms {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t := time.Now()
			argon2.IDKey([]byte("a passphrase of some length"), salt, 3, uint32(m)*1024, uint8(p), 32)
			ms[i] = time.Since(t).Milliseconds()
		}()
	}
	wg.Wait()
	total := time.Since(t0).Milliseconds()
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	limitFile := ""
	for _, f := range []string{"/sys/fs/cgroup/memory.max", "/proc/meminfo"} {
		if b, err := os.ReadFile(f); err == nil {
			limitFile += f + ": " + strings.SplitN(string(b), "\n", 2)[0] + "; "
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"first_request": first, "up_ms": time.Since(started).Milliseconds(), "go": runtime.Version(),
		"cpus": runtime.NumCPU(), "procs": runtime.GOMAXPROCS(0), "region": os.Getenv("VERCEL_REGION"),
		"mib": m, "p": p, "each_ms": ms, "total_ms": total, "sys_mib": mem.Sys >> 20, "limit": limitFile,
		"mem_env": os.Getenv("AWS_LAMBDA_FUNCTION_MEMORY_SIZE"), "gomemlimit": debug.SetMemoryLimit(-1) >> 20,
	})
}
