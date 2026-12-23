package cli

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/theappfoundryco/catalyst/internal/journal"
	"github.com/theappfoundryco/catalyst/internal/kit"
)

// The desktop Kit is a separate Mac app (desk/). Catalyst only finds it, shows it, hides it and removes it.
const (
	deskName   = "Catalyst Kit.app"
	deskExec   = "/Contents/MacOS/Catalyst Kit"
	deskBundle = "co.theappfoundry.catalyst.kit"
	deskStill  = 3 // the app's exit code when macOS is set to Reduce Motion
)

// systemApps is where Macs keep apps for everyone. Tests point it at a temporary folder.
var systemApps = "/Applications"

// deskApps are the copies installed where apps live. A copy anywhere else (a build folder) is the developer's.
func (a *App) deskApps() []string {
	var out []string
	for _, dir := range []string{a.E.Path("Applications"), systemApps} {
		p := filepath.Join(dir, deskName)
		if st, err := os.Stat(p + deskExec); err == nil && st.Mode().IsRegular() {
			out = append(out, p)
		}
	}
	return out
}

// deskRunning lists this user's running desktop Kits, wherever they were started from.
func (a *App) deskRunning() []int {
	s, ok := a.E.Out("ps", "-A", "-o", "pid=,uid=,comm=")
	if !ok {
		return nil
	}
	return parseDeskPS(s, os.Getuid())
}

// parseDeskPS picks the desktop Kit's processes out of `ps -A -o pid=,uid=,comm=`.
func parseDeskPS(s string, uid int) []int {
	var out []int
	for _, l := range strings.Split(s, "\n") {
		f := strings.Fields(l)
		if len(f) < 3 {
			continue
		}
		pid, err1 := strconv.Atoi(f[0])
		owner, err2 := strconv.Atoi(f[1])
		comm := strings.Join(f[2:], " ")
		if err1 == nil && err2 == nil && owner == uid && strings.HasSuffix(comm, deskName+deskExec) {
			out = append(out, pid)
		}
	}
	return out
}

// deskHide takes the desktop Kit out of Login Items (only the app itself can, so it is run with --hide) and quits every
// running copy. It reports whether anything was there to hide.
func (a *App) deskHide(batch string) bool {
	apps, running := a.deskApps(), a.deskRunning()
	for _, app := range apps {
		a.E.Run.Run(10*time.Second, app+deskExec, "--hide")
	}
	for _, pid := range running {
		syscall.Kill(pid, syscall.SIGTERM) // Kit keeps nothing unsaved: its size and place are stored when they change
	}
	for i := 0; i < 15 && len(a.deskRunning()) > 0; i++ {
		time.Sleep(200 * time.Millisecond)
	}
	if len(apps)+len(running) > 0 {
		a.Journal.Add(journal.Entry{Time: a.E.Now(), Batch: batch, Kind: journal.KindRun, Title: "Hid the desktop Kit", Command: []string{"catalyst", "config", "set", "desktop", "off"}})
	}
	return len(apps)+len(running) > 0
}

// deskShow opens the installed desktop Kit.
func (a *App) deskShow() bool {
	apps := a.deskApps()
	if len(apps) == 0 {
		return false
	}
	return a.E.Run.Run(10*time.Second, "open", apps[0]).OK()
}

// deskState is how Settings describes the desktop Kit: "" when it is not installed and not running.
func (a *App) deskState() string {
	if !a.E.Mac() {
		return ""
	}
	switch {
	case len(a.deskRunning()) > 0:
		return "shown"
	case len(a.deskApps()) > 0:
		return "hidden"
	}
	return ""
}

// deskWinter is the installed desktop Kit that can play the winter scene, or "". A copy from before the scene does not
// know --winter and would open a second Kit, so the app says in its Info.plist that it can.
func (a *App) deskWinter() string {
	for _, app := range a.deskApps() {
		if b, err := os.ReadFile(filepath.Join(app, "Contents", "Info.plist")); err == nil && bytes.Contains(b, []byte("<key>CatalystWinterScene</key><true/>")) {
			return app
		}
	}
	return ""
}

// winterOn says whether the desktop Kit plays the winter scene now and then. It is on until it is switched off. The
// answer lives with the app's own settings, since the app has to know it when Catalyst is not open.
func (a *App) winterOn() bool {
	s, ok := a.E.Out("defaults", "read", deskBundle, "winter")
	return !ok || strings.TrimSpace(s) != "0"
}

// setWinter switches the winter scene on or off. Switching it on also plays it once, so the person sees what it is.
func (a *App) setWinter(on bool) int {
	u := a.U
	word := map[bool]string{true: "on", false: "off"}[on]
	app := ""
	if a.E.Mac() {
		app = a.deskWinter()
	}
	switch {
	case app == "":
		u.Say("  " + u.Dim("The winter scene is played by the desktop Kit, a Mac app, and this computer has no copy that can."))
		u.Blank()
		return ExitOK
	case u.DryRun:
		u.Say("  " + u.Dim("Dry run: the winter scene would be switched "+word+"."))
		return ExitOK
	}
	r := a.E.Run.Run(10*time.Second, app+deskExec, "--winter", word)
	if !r.OK() && r.Code != deskStill {
		u.Stop("The desktop Kit did not take the change. Hide it and show it again from Home, then try once more.")
		return ExitFailed
	}
	a.outcome.Changed = true
	switch {
	case !on:
		u.Ok("No more snow or snowman. Kit keeps its hat until the end of February.")
	case r.Code == deskStill:
		u.Ok("The winter scene is on, but macOS is set to Reduce Motion, so it stays still until that is off.")
	case !kit.Winter(a.E.Now()):
		u.Ok("The winter scene is on. It starts on 15 November.")
	case len(a.deskRunning()) == 0:
		u.Ok("The winter scene is on. Show Kit from Home to see it.")
	default:
		u.Ok("A snowman is on its way to Kit. After this it visits once or twice an hour.")
	}
	return ExitOK
}

// deskLeftovers are the files the desktop Kit keeps besides itself: the launcher it writes and its saved size and place.
func (a *App) deskLeftovers() []string {
	var out []string
	for _, p := range []string{
		a.E.Path("Library", "Application Support", "Catalyst Kit"),
		a.E.Path("Library", "Preferences", deskBundle+".plist"),
	} {
		if _, err := os.Lstat(p); err == nil {
			out = append(out, p)
		}
	}
	return out
}

// setDesk shows or hides the desktop Kit. It is the app's own state, not Catalyst's, so nothing is saved in config.
func (a *App) setDesk(on bool) int {
	u := a.U
	if !a.E.Mac() {
		u.Say("  " + u.Dim("The desktop Kit is a Mac app, so there is nothing to show or hide here."))
		u.Blank()
		return ExitOK
	}
	if u.DryRun {
		if on {
			u.Say("  " + u.Dim("Dry run: the desktop Kit would open."))
		} else {
			u.Say("  " + u.Dim("Dry run: the desktop Kit would leave your screen and Login Items."))
		}
		return ExitOK
	}
	a.outcome.Changed = true
	if on {
		if !a.deskShow() {
			u.Say("  " + u.Dim("The desktop Kit is not installed. It lives in ~/Applications or /Applications as "+deskName+"."))
			u.Blank()
			return ExitOK
		}
		u.Ok("Kit is on your desktop. Right-click it for Open at Login.")
		return ExitOK
	}
	if !a.deskHide(journal.NewBatch(a.E.Now())) {
		u.Say("  " + u.Dim("The desktop Kit is not installed or running, so there is nothing to hide."))
		u.Blank()
		return ExitOK
	}
	if left := a.deskRunning(); len(left) > 0 {
		u.Warn("Kit did not quit. Right-click it and choose Hide Kit.")
		return ExitIssues
	}
	u.Ok("Kit has left your desktop and will not open at login. Turn it back on here, or with: catalyst config set desktop on")
	return ExitOK
}

// deskFromArchive installs the desktop Kit from a release archive, replacing the copy that is there (in /Applications
// when one is there and can be written, else ~/Applications). A running Kit is quit and opened again as the new one.
// It returns where Kit went, or "" when the archive has none. The old copy is Catalyst's own app, so it is replaced
// like the program itself, not put in the Trash.
func (a *App) deskFromArchive(archive []byte) (string, error) {
	dir := a.E.Path("Applications")
	if st, err := os.Stat(filepath.Join(systemApps, deskName)); err == nil && st.IsDir() && writable(systemApps) == nil {
		dir = systemApps
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(dir, ".catalyst-kit-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage) // only what this function unpacked, and the old copy it replaced
	if found, err := untarApp(archive, stage, deskName); err != nil || !found {
		return "", err
	}
	running := a.deskRunning()
	for _, pid := range running {
		syscall.Kill(pid, syscall.SIGTERM)
	}
	for i := 0; i < 15 && len(a.deskRunning()) > 0; i++ {
		time.Sleep(200 * time.Millisecond)
	}
	dest := filepath.Join(dir, deskName)
	old := filepath.Join(stage, "old.app")
	if _, err := os.Lstat(dest); err == nil {
		if err := os.Rename(dest, old); err != nil {
			return "", err
		}
	}
	if err := os.Rename(filepath.Join(stage, deskName), dest); err != nil {
		os.Rename(old, dest)
		return "", err
	}
	if len(running) > 0 {
		a.E.Run.Run(10*time.Second, "open", dest)
	}
	return dest, nil
}

// untarApp unpacks the entries under app/ from a release archive into dest. It accepts only plain folders and files
// below app/, so an archive can never write anywhere else.
func untarApp(archive []byte, dest, app string) (bool, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return false, err
	}
	t := tar.NewReader(gz)
	found := false
	for {
		h, err := t.Next()
		if err == io.EOF {
			return found, nil
		}
		if err != nil {
			return found, err
		}
		name := filepath.Clean(h.Name)
		if name != app && !strings.HasPrefix(name, app+"/") {
			continue
		}
		if strings.Contains(name, "..") || filepath.IsAbs(name) {
			return found, fmt.Errorf("the download holds an unsafe path: %s", h.Name)
		}
		target := filepath.Join(dest, name)
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return found, err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return found, err
			}
			mode := os.FileMode(0o644)
			if h.Mode&0o111 != 0 {
				mode = 0o755
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return found, err
			}
			_, err = io.Copy(f, io.LimitReader(t, 50<<20))
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return found, err
			}
		default:
			continue // links and the rest: the app has none, so nothing else is trusted
		}
		found = true
	}
}
