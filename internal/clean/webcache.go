package clean

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/theappfoundryco/catalyst/internal/host"
)

// webCacheDirs are the folders Chromium and every Electron app (Slack, Discord, VS Code, Teams, Notion and the rest)
// keep beside their data rather than in the caches folder. Each one is rebuilt by the app as it needs it. Their data
// (Local Storage, IndexedDB, Cookies) sits beside them and is never offered, and neither is Service Worker/CacheStorage:
// sites and installed web apps keep offline data there, which does not come back.
var webCacheDirs = []string{
	"Cache", "Code Cache", "GPUCache", "DawnCache", "DawnGraphiteCache", "DawnWebGPUCache", "GrShaderCache", "ShaderCache",
	"Service Worker/ScriptCache", "CachedData", "CachedExtensionVSIXs", "CachedProfilesData",
}

// webCache is one app's rebuildable web caches.
type webCache struct {
	dir   string
	paths []string
	name  string // the app, as a person knows it, which is also the name its app bundle or program has
}

// The folder an app keeps its data in, and the app's own name when the two differ.
var webAppNames = map[string]string{
	"Code": "Visual Studio Code", "Code - Insiders": "Visual Studio Code - Insiders", "discord": "Discord",
	"Microsoft Teams": "Microsoft Teams", "Google/Chrome": "Google Chrome", "BraveSoftware/Brave-Browser": "Brave Browser",
	"Microsoft Edge": "Microsoft Edge", "Chromium": "Chromium", "Arc/User Data": "Arc", "Vivaldi": "Vivaldi",
	"google-chrome": "chrome", "chromium": "chromium", "microsoft-edge": "msedge", "Slack": "Slack",
}

// webCaches finds the web caches of every app that keeps them, in Application Support on a Mac and in ~/.config on
// Linux, including each browser profile.
func webCaches(e *host.Env) []webCache {
	root := e.Path(".config")
	if e.Mac() {
		root = e.Path("Library", "Application Support")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var bases []string
	for _, ent := range entries {
		if !ent.IsDir() || strings.HasPrefix(ent.Name(), ".") || strings.HasPrefix(ent.Name(), "com.apple.") {
			continue
		}
		bases = append(bases, ent.Name())
	}
	// Browsers keep a level down.
	for _, b := range []string{"Google/Chrome", "BraveSoftware/Brave-Browser", "Arc/User Data"} {
		if _, err := os.Stat(filepath.Join(root, b)); err == nil {
			bases = append(bases, b)
		}
	}
	var out []webCache
	for _, b := range bases {
		dir := filepath.Join(root, b)
		// Only folders that look like a Chromium profile: an Electron app keeps a Preferences or Local State file.
		if !hasAny(dir, "Local State", "Preferences") {
			continue
		}
		var paths []string
		for _, profile := range profiles(dir) {
			for _, c := range webCacheDirs {
				p := filepath.Join(profile, c)
				if st, err := os.Stat(p); err == nil && st.IsDir() {
					paths = append(paths, p)
				}
			}
		}
		if len(paths) == 0 {
			continue
		}
		app := b
		if n, ok := webAppNames[b]; ok {
			app = n
		}
		// On a Mac the app must be found by name, or there is no way to tell whether it is open: ChatGPT keeps its data
		// in a folder called Codex. A folder that cannot be matched to an installed app is left alone.
		if e.Mac() && !InstalledApp(e, app) {
			continue
		}
		out = append(out, webCache{dir: dir, paths: paths, name: app})
	}
	return out
}

// InstalledApp says whether an app of this name is in one of the Applications folders. Tests replace it.
var InstalledApp = func(e *host.Env, name string) bool {
	for _, dir := range []string{"/Applications", e.Path("Applications")} {
		if _, err := os.Stat(filepath.Join(dir, name+".app")); err == nil {
			return true
		}
	}
	return false
}

// profiles are the folder itself and, for a browser, each profile inside it.
func profiles(dir string) []string {
	out := []string{dir}
	entries, _ := os.ReadDir(dir)
	for _, ent := range entries {
		n := ent.Name()
		if ent.IsDir() && (n == "Default" || strings.HasPrefix(n, "Profile ")) {
			out = append(out, filepath.Join(dir, n))
		}
	}
	return out
}

func hasAny(dir string, names ...string) bool {
	for _, n := range names {
		if _, err := os.Stat(filepath.Join(dir, n)); err == nil {
			return true
		}
	}
	return false
}

// appOpen says whether an app is running, from the full command lines of running programs: its app bundle on a Mac, or
// a program of that name.
func appOpen(ps string, ok bool, app string) bool {
	if !ok {
		return true // without a process list, assume it is open and leave its cache
	}
	n := strings.ToLower(app)
	for _, l := range strings.Split(strings.ToLower(ps), "\n") {
		l = strings.TrimSpace(l)
		if strings.Contains(l, "/"+n+".app/") || l == n || strings.HasPrefix(l, n+" ") || strings.HasSuffix(l, "/"+n) || strings.Contains(l, "/"+n+" ") {
			return true
		}
	}
	return false
}
