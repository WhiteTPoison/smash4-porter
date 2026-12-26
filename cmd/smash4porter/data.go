package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	. "modernc.org/tk9.0"
)

// dataDir is a folder next to the program, or "" when the program sits somewhere it can't write.
var dataDir = sync.OnceValue(func() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	if i := strings.Index(exe, ".app/Contents/MacOS/"); i >= 0 {
		exe = exe[:i]
	}
	d := filepath.Join(filepath.Dir(exe), "data")
	if os.MkdirAll(d, 0o755) != nil {
		return ""
	}
	f, err := os.CreateTemp(d, "")
	if err != nil {
		return ""
	}
	f.Close()
	os.Remove(f.Name())
	return d
})

// startTk unpacks Tcl/Tk into the data folder. The library only looks in the user's cache folder, so that is
// pointed there while it starts.
func startTk() {
	if d := dataDir(); d != "" {
		k := "XDG_CACHE_HOME"
		switch runtime.GOOS {
		case "windows":
			k = "LocalAppData"
		case "darwin":
			k = "HOME"
		}
		old, had := os.LookupEnv(k)
		os.Setenv(k, d)
		defer func() {
			if had {
				os.Setenv(k, old)
			} else {
				os.Unsetenv(k)
			}
		}()
	}
	Initialize()
}
