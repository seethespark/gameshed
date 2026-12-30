// Command multiplayer is the service that lets several players share one game (../../SPEC.md).
//
//	go run ./cmd/multiplayer -dev    # on this machine, with a throwaway key
//
// In production everything comes from the environment: MULTIPLAYER_ADDR, MULTIPLAYER_TICKET_KEY,
// MULTIPLAYER_ORIGINS and MULTIPLAYER_DATA.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"gameshed/multiplayer/server"
	"gameshed/multiplayer/ticket"
)

func main() {
	dev := flag.Bool("dev", false, "on this machine only: make a throwaway key and allow http://localhost:8080")
	flag.Parse()
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(log, *dev); err != nil {
		log.Error("stopped", "problem", err)
		os.Exit(1)
	}
}

func setting(name, otherwise string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return otherwise
}

func run(log *slog.Logger, dev bool) error {
	addr := setting("MULTIPLAYER_ADDR", "localhost:8090")
	data := setting("MULTIPLAYER_DATA", "./data")
	origins := os.Getenv("MULTIPLAYER_ORIGINS")
	key := os.Getenv("MULTIPLAYER_TICKET_KEY")
	if dev {
		if host, _, err := net.SplitHostPort(addr); err != nil || (host != "localhost" && !net.ParseIP(host).IsLoopback()) {
			return errors.New("-dev only listens on this machine")
		}
		if origins == "" {
			origins = "http://localhost:8080"
		}
		if key == "" {
			var err error
			if key, err = devKey(log, data); err != nil {
				return err
			}
		}
	}
	if key == "" || origins == "" {
		return errors.New("set MULTIPLAYER_TICKET_KEY and MULTIPLAYER_ORIGINS")
	}
	public, err := ticket.ParsePublicKey(key)
	if err != nil {
		return err
	}

	// Stop signals are caught before loading, so that one during it still ends tidily.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, os.Interrupt)

	// Listen first: a second copy fails here, before it can touch the room files.
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	s, err := server.New(server.Config{
		Key: public, Data: data, Log: log,
		Origins: strings.FieldsFunc(origins, func(r rune) bool { return r == ',' || r == ' ' }),
	})
	if err != nil {
		return err
	}
	served := make(chan error, 1)
	go func() { served <- s.Serve(listener) }()
	log.Info("listening", "address", listener.Addr().String())

	select {
	case err := <-served:
		return err
	case <-stop:
		log.Info("restarting: saying goodbye and writing rooms")
		if err := s.Shutdown(); err != nil {
			return fmt.Errorf("shutting down: %w", err)
		}
		log.Info("stopped with every room written")
		return nil
	}
}

// devKey reads this machine's throwaway private seed, or makes one, and answers with the public
// half. A web server running locally signs tickets with the seed.
func devKey(log *slog.Logger, data string) (string, error) {
	path := filepath.Join(data, "dev-ticket-key")
	text, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		seed := make([]byte, ed25519.SeedSize)
		rand.Read(seed)
		text = []byte(base64.RawURLEncoding.EncodeToString(seed) + "\n")
		if err = os.MkdirAll(data, 0o700); err == nil {
			err = os.WriteFile(path, text, 0o600)
		}
	}
	if err != nil {
		return "", err
	}
	seed, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(string(text)))
	if err != nil || len(seed) != ed25519.SeedSize {
		return "", fmt.Errorf("%s is not a key: delete it and start again", path)
	}
	public := base64.RawURLEncoding.EncodeToString(ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey))
	log.Info("development key: give the web server the private half", "private_seed_file", path, "public_key", public)
	return public, nil
}
