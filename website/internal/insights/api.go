package insights

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"gameshed/internal/code"
	"gameshed/internal/ids"
	"gameshed/internal/limit"
	"gameshed/internal/messages"
	"gameshed/internal/tidy"
	"gameshed/internal/usage"
)

// Prefix is where the API is.
const Prefix = "/insights/v1/"

const (
	// refusalFloor is the soonest a refusal is answered, so that all of them take the same time.
	refusalFloor = 250 * time.Millisecond
	mostRuns     = 200
	mostDeploys  = 100
)

var (
	// fromRule counts everybody from one address, before anything is looked at.
	fromRule  = limit.Rule{Name: "insights_from", Max: 600, Window: time.Hour}
	tokenRule = limit.Rule{Name: "insights_token", Max: 300, Window: time.Hour}
	// refusedRule bounds how many refusals are written down, from everybody together, so that they
	// can't fill the database.
	refusedRule = limit.Rule{Name: "insights_refused", Max: 600, Window: time.Hour}
)

// API serves it. It reads, and writes nothing but the record of its own calls.
type API struct {
	Store  Store
	Source Source
	// Runs are what the daily deleting did, newest first.
	Runs interface {
		Recent(ctx context.Context, limit int) ([]tidy.Run, error)
	}
	Limits *limit.Limiter
	// From is who is asking, for limits only.
	From func(*http.Request) string
	Now  func() time.Time
	// Build is what is running, and Committed when its commit was made.
	Build     string
	Committed *time.Time

	floor time.Duration // for tests
}

// Has reports whether a request is for the API.
func (a *API) Has(r *http.Request) bool { return strings.HasPrefix(r.URL.Path, Prefix) }

type endpoint struct {
	span   span
	answer func(a *API, ctx context.Context, w Window) (any, error)
}

var endpoints = map[string]endpoint{
	"events": {daysSpan, func(a *API, ctx context.Context, w Window) (any, error) {
		to := w.To.AddDate(0, 0, 1)
		counts, err := a.Source.Events(ctx, w.From, to)
		if err != nil {
			return nil, err
		}
		plays, err := a.Source.Plays(ctx, w.From, to)
		if err != nil {
			return nil, err
		}
		return answerEvents(w, usage.UKDay(a.Now()), counts, plays), nil
	}},
	"feedback": {weeksSpan, func(a *API, ctx context.Context, w Window) (any, error) {
		from, to := weeks(w)
		// A day either side, as a UK day doesn't begin when a UTC one does. The answer is cut exactly.
		given, err := a.Source.Feedback(ctx, from.AddDate(0, 0, -1), to.AddDate(0, 0, 1))
		if err != nil {
			return nil, err
		}
		return answerFeedback(w, given), nil
	}},
	"errors": {stateSpan, func(a *API, ctx context.Context, w Window) (any, error) {
		broken, err := a.Source.Faults(ctx, w.From, w.To.AddDate(0, 0, 1))
		if err != nil {
			return nil, err
		}
		return answerErrors(w, broken), nil
	}},
	"jobs": {stateSpan, func(a *API, ctx context.Context, w Window) (any, error) {
		done, err := a.Runs.Recent(ctx, mostRuns)
		if err != nil {
			return nil, err
		}
		var runs []Run
		for _, r := range done { // none of the counts of what was deleted: they are about people
			runs = append(runs, Run{r.Started, r.Finished, r.Counts[tidy.WarningsFailed]})
		}
		return answerJobs(w, a.Now(), runs), nil
	}},
	"deploys": {stateSpan, func(a *API, ctx context.Context, w Window) (any, error) {
		seen, err := a.Store.Deploys(ctx, w.From.AddDate(0, 0, -1), w.To.AddDate(0, 0, 2), mostDeploys)
		if err != nil {
			return nil, err
		}
		kept := seen[:0]
		for _, d := range seen {
			if day := usage.UKDay(d.FirstSeen); !day.Before(w.From) && !day.After(w.To) {
				kept = append(kept, d)
			}
		}
		return answerDeploys(w, a.Build, a.Committed, kept), nil
	}},
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	ctx, started := r.Context(), time.Now()

	if err := a.Limits.Allow(ctx, fromRule, a.From(r)); err != nil {
		a.refuse(w, err)
		return
	}
	// The same is done for a missing, a wrong and an ended token: one look, one note, one wait.
	given, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	token, err := a.Store.ByHash(ctx, sha256.Sum256([]byte(given)))
	if err != nil && !errors.Is(err, ErrNotFound) {
		a.refuse(w, err)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, Prefix)
	point, known := endpoints[name]
	if !known {
		name = "other"
	}
	note := func(who ids.UUID, status int) error {
		return a.Store.Record(context.WithoutCancel(ctx), Call{Token: who, Endpoint: name, Status: status, At: a.Now()})
	}
	if err != nil || !token.Live(a.Now()) {
		if a.Limits.Allow(ctx, refusedRule, "all") == nil {
			if err := note(token.ID, http.StatusUnauthorized); err != nil {
				slog.Error("a refused insights call couldn't be noted", "err", err)
			}
		}
		floor := a.floor
		if floor == 0 {
			floor = refusalFloor
		}
		select {
		case <-time.After(time.Until(started.Add(floor))):
		case <-ctx.Done():
		}
		h.Set("WWW-Authenticate", "Bearer")
		a.refuse(w, ErrUnauthorised)
		return
	}

	var answer any
	err = a.Limits.Allow(ctx, tokenRule, token.ID.String())
	switch {
	case err != nil:
	case !known:
		err = ErrUnknown
	case r.Method != http.MethodGet:
		h.Set("Allow", "GET")
		err = ErrMethod
	default:
		var win Window
		if win, err = window(r.URL.Query().Get("from"), r.URL.Query().Get("to"), usage.UKDay(a.Now()), point.span); err == nil {
			answer, err = point.answer(a, ctx, win)
		}
	}
	status := statusOf(err)
	// Every call is on record, or it isn't answered.
	if e := note(token.ID, status); e != nil {
		a.refuse(w, e)
		return
	}
	if err != nil {
		a.refuse(w, err)
		return
	}
	h.Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(answer)
}

func statusOf(err error) int {
	switch {
	case err == nil:
		return http.StatusOK
	case errors.Is(err, ErrUnauthorised):
		return http.StatusUnauthorized
	case errors.Is(err, ErrWindow):
		return http.StatusBadRequest
	case errors.Is(err, ErrUnknown):
		return http.StatusNotFound
	case errors.Is(err, ErrMethod):
		return http.StatusMethodNotAllowed
	case errors.Is(err, limit.ErrTooMany):
		return http.StatusTooManyRequests
	}
	return http.StatusInternalServerError
}

// refuse says why not, as a code and words. A fault of ours is logged and says nothing.
func (a *API) refuse(w http.ResponseWriter, err error) {
	status := statusOf(err)
	if status == http.StatusInternalServerError {
		slog.Error("an insights call failed", "err", err)
		err = code.New("insights.failed")
	}
	var c *code.Error
	errors.As(err, &c)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"code": c.Code, "message": messages.ForError(err)})
}
