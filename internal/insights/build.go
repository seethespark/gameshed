package insights

import (
	"regexp"
	"runtime/debug"
	"time"
)

var commit = regexp.MustCompile(`^[0-9a-f]{7,40}$`)

// Running is the build that is running: the start of its commit, and when that commit was made if
// the binary knows. host is the commit the host says it built, where it says; no setting of ours is
// needed. Empty if nobody can tell.
func Running(host string) (build string, committed *time.Time) {
	var revision, at string
	if b, ok := debug.ReadBuildInfo(); ok {
		for _, s := range b.Settings {
			switch s.Key {
			case "vcs.revision":
				revision = s.Value
			case "vcs.time":
				at = s.Value
			}
		}
	}
	return identify(host, revision, at)
}

func identify(host, revision, at string) (string, *time.Time) {
	build := host
	if !commit.MatchString(build) {
		build = revision
	}
	if !commit.MatchString(build) {
		return "", nil
	}
	short := build[:min(12, len(build))]
	if t, err := time.Parse(time.RFC3339, at); err == nil && revision == build {
		return short, &t
	}
	return short, nil
}
