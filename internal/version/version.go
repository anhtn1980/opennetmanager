// Package version exposes build information injected at link time.
//
// Set the variables with -ldflags, for example:
//
//	go build -ldflags "-X github.com/anhtn1980/opennetmanager/internal/version.Version=1.2.3" ./cmd/onm-server
package version

import (
	"fmt"
	"runtime"
)

// Injected by -ldflags; the defaults apply to a plain `go build`.
var (
	Version = "dev"
	Commit  = "unknown"
	Date    = "unknown"
)

// Info is the build information reported by `onm-server version`.
type Info struct {
	Version   string
	Commit    string
	Date      string
	GoVersion string
	Platform  string
}

// Get returns the current build information.
func Get() Info {
	return Info{
		Version:   Version,
		Commit:    Commit,
		Date:      Date,
		GoVersion: runtime.Version(),
		Platform:  runtime.GOOS + "/" + runtime.GOARCH,
	}
}

// String renders the information as a single line.
func (i Info) String() string {
	return fmt.Sprintf("onm-server version=%s commit=%s date=%s go=%s platform=%s",
		i.Version, i.Commit, i.Date, i.GoVersion, i.Platform)
}
