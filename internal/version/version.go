// Package version holds build metadata injected via -ldflags.
package version

import (
	"fmt"
	"runtime"
)

// Build metadata, overridden at link time:
//
//	-X github.com/jvzantvoort/awxlog/internal/version.Version=v1.2.3
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

// String returns the human readable version line.
func String() string {
	return fmt.Sprintf("awxlog %s (%s, %s, %s)", Version, Commit, Date, runtime.Version())
}

// Info returns the version metadata as a map for structured output.
func Info() map[string]string {
	return map[string]string{"version": Version, "commit": Commit, "date": Date, "go": runtime.Version()}
}
