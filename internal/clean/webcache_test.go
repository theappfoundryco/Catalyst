package clean

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/theappfoundryco/catalyst/internal/host"
	"github.com/theappfoundryco/catalyst/internal/run"
)

func TestWebCachesKeepDataAndSkipOpenApps(t *testing.T) {
	home := t.TempDir()
	sup := filepath.Join(home, "Library", "Application Support")
	mk := func(parts ...string) { os.MkdirAll(filepath.Join(append([]string{sup}, parts...)...), 0o755) }
	touch := func(parts ...string) {
		os.WriteFile(filepath.Join(append([]string{sup}, parts...)...), []byte("{}"), 0o644)
	}
	mk("Slack", "Cache")
	mk("Slack", "Local Storage")
	touch("Slack", "Preferences")
	mk("Google", "Chrome", "Default", "Code Cache")
	mk("Google", "Chrome", "Default", "IndexedDB")
	touch("Google", "Chrome", "Local State")
	mk("Notes", "Cache") // no Preferences or Local State: not a Chromium app, so not offered
	mk("Codex", "Cache")
	touch("Codex", "Preferences") // belongs to an app with another name, so it cannot be told open or closed
	defer func(f func(*host.Env, string) bool) { InstalledApp = f }(InstalledApp)
	InstalledApp = func(_ *host.Env, name string) bool { return name == "Slack" || name == "Google Chrome" }
	web := webCaches(host.ForTest(home, "darwin", &run.Fake{}))
	got := map[string][]string{}
	for _, w := range web {
		for _, p := range w.paths {
			rel, _ := filepath.Rel(w.dir, p)
			got[w.name] = append(got[w.name], rel)
		}
	}
	if len(got["Slack"]) != 1 || got["Slack"][0] != "Cache" {
		t.Errorf("slack: %v", got)
	}
	if len(got["Google Chrome"]) != 1 || got["Google Chrome"][0] != filepath.Join("Default", "Code Cache") {
		t.Errorf("chrome: %v", got)
	}
	if _, ok := got["Codex"]; ok {
		t.Errorf("offered the cache of an app it cannot match: %v", got)
	}
	if _, ok := got["Notes"]; ok {
		t.Errorf("offered a folder that is not a web cache: %v", got)
	}
	ps := "/Applications/Slack.app/Contents/MacOS/Slack\n/usr/libexec/other\n"
	if !appOpen(ps, true, "Slack") || appOpen(ps, true, "Google Chrome") || !appOpen("", false, "Anything") {
		t.Error("open apps")
	}
}
