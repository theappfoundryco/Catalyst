package cli

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/theappfoundryco/catalyst/internal/journal"
)

// The desktop Kit is a separate Mac app (desk/). Catalyst only finds it, shows it, hides it and removes it.
const (
	deskName   = "Catalyst Kit.app"
	deskExec   = "/Contents/MacOS/Catalyst Kit"
	deskBundle = "co.theappfoundry.catalyst.kit"
)

// deskApps are the copies installed where apps live. A copy anywhere else (a build folder) is the developer's.
func (a *App) deskApps() []string {
	var out []string
	for _, dir := range []string{a.E.Path("Applications"), "/Applications"} {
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
