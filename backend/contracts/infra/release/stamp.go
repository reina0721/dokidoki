package release

import (
	"runtime"
	"runtime/debug"
	"strings"
)

// Linker-injected release coordinates set by tools/localrelease via -ldflags -X.
var (
	stampedVersion   string
	stampedChannel   string
	stampedRevision  string
	stampedComponent string
	stampedProfile   string
)

// Stamp describes the immutable build identity of the running executable.
type Stamp struct {
	Version   string `json:"version"`
	Channel   string `json:"channel"`
	Revision  string `json:"revision"`
	Component string `json:"component"`
	Profile   string `json:"profile"`
	OS        string `json:"os"`
	Arch      string `json:"arch"`
	GoVersion string `json:"goVersion"`
}

// CurrentStamp returns the build identity embedded in the running process.
func CurrentStamp() Stamp {
	ver := strings.TrimPrefix(strings.TrimSpace(stampedVersion), "v")
	if ver == "" {
		ver = "0.0.0-dev"
	}
	ch := strings.TrimSpace(stampedChannel)
	if ch == "" {
		ch = "dev"
	}
	comp := strings.TrimSpace(stampedComponent)
	if comp == "" {
		comp = "server"
	}
	prof := strings.TrimSpace(stampedProfile)
	if prof == "" {
		prof = "serverfull"
	}
	rev := strings.TrimSpace(stampedRevision)
	if rev == "" {
		if info, ok := debug.ReadBuildInfo(); ok {
			for _, s := range info.Settings {
				if s.Key == "vcs.revision" && s.Value != "" {
					rev = s.Value
					break
				}
			}
		}
	}
	if rev == "" {
		rev = "development"
	}
	return Stamp{
		Version:   ver,
		Channel:   ch,
		Revision:  rev,
		Component: comp,
		Profile:   prof,
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
		GoVersion: runtime.Version(),
	}
}
