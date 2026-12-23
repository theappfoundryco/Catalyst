package cli

import (
	"bytes"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/theappfoundryco/catalyst/internal/run"
	"github.com/theappfoundryco/catalyst/internal/session"
	"github.com/theappfoundryco/catalyst/internal/ui"
)

func TestParseDeskPSFindsOnlyThisUsersKit(t *testing.T) {
	ps := `
  10 501 /Users/alex/Applications/Catalyst Kit.app/Contents/MacOS/Catalyst Kit
  11 502 /Applications/Catalyst Kit.app/Contents/MacOS/Catalyst Kit
  12 501 /Applications/Catalyst.app/Contents/MacOS/Catalyst
  13 501 /Users/alex/code/catalyst/.cache/desk/Catalyst Kit.app/Contents/MacOS/Catalyst Kit
`
	got := parseDeskPS(ps, 501)
	if len(got) != 2 || got[0] != 10 || got[1] != 13 {
		t.Errorf("got %v, want this user's two Kits (10, 13)", got)
	}
}

// deskMac is a made-up Mac with the desktop Kit installed in ~/Applications and not running. Hiding runs the app's own
// --hide through the fake runner, so no real app is started.
func deskMac(t *testing.T) (*App, *run.Fake, string) {
	t.Helper()
	a, _ := testApp(t, "darwin")
	app := a.E.Path("Applications", deskName)
	put(t, app+deskExec, "#!/bin/sh\n")
	f := &run.Fake{Replies: map[string]run.Result{
		"ps -A -o pid=,uid=,comm=": {Stdout: "  1 0 /sbin/launchd\n"},
		app + deskExec + " --hide": {},
		"open " + app:              {},
	}}
	a.E.Run = f
	return a, f, app
}

func TestDesktopKitOffTakesItOutOfLoginItems(t *testing.T) {
	a, f, app := deskMac(t)
	if code := cmdConfig(a, []string{"set", "desktop", "off"}); code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(strings.Join(f.Calls, "\n"), app+deskExec+" --hide") {
		t.Errorf("never asked the app to leave Login Items: %v", f.Calls)
	}
	if len(a.Journal.All()) != 1 {
		t.Error("hiding was not written to the journal")
	}
}

func TestDesktopKitOnOpensIt(t *testing.T) {
	a, f, app := deskMac(t)
	cmdConfig(a, []string{"set", "desktop", "on"})
	if !strings.Contains(strings.Join(f.Calls, "\n"), "open "+app) {
		t.Errorf("never opened it: %v", f.Calls)
	}
}

func TestDesktopKitDryRunChangesNothing(t *testing.T) {
	a, f, _ := deskMac(t)
	cmdConfig(a, []string{"set", "desktop", "off", "--dry-run"})
	cmdConfig(a, []string{"set", "desktop", "on", "--dry-run"})
	for _, c := range f.Calls {
		if strings.Contains(c, "--hide") || strings.HasPrefix(c, "open ") {
			t.Fatalf("a dry run ran %q", c)
		}
	}
}

// The desktop Kit is offered on Home, where Catalyst opens, and only on a Mac that has it. Settings has no Kit rows.
func TestHomeOffersTheDesktopKitOnlyWhenItIsThere(t *testing.T) {
	kitRow := func(a *App) *session.Item {
		for _, it := range a.homeTab().Items {
			if it.Name == "Kit" {
				return &it
			}
		}
		return nil
	}
	a, _, _ := deskMac(t)
	row := kitRow(a)
	if row == nil || strings.Join(row.Args, " ") != "config set desktop on" || row.Disabled {
		t.Fatalf("installed and not running should offer to show it: %+v", row)
	}
	a3, _ := testApp(t, "darwin")
	a3.E.Run = &run.Fake{}
	if kitRow(a3) != nil {
		t.Error("a Mac without the desktop Kit offers it")
	}
	a4, out := testApp(t, "darwin")
	a4.E.Run, a4.E.Home = a.E.Run, a.E.Home
	cmdConfig(a4, nil)
	if regexp.MustCompile(`(?m)^\s+(Desktop )?Kit\s`).MatchString(out.String()) {
		t.Errorf("Settings should have no Kit rows:\n%s", out)
	}
}

func TestDesktopKitOnLinuxSaysSo(t *testing.T) {
	a, out := testApp(t, "linux")
	cmdConfig(a, []string{"set", "desktop", "off"})
	if !strings.Contains(out.String(), "Mac app") {
		t.Error(out.String())
	}
}

func TestUninstallListsTheDesktopKitAndDryRunKeepsIt(t *testing.T) {
	a, f, app := deskMac(t)
	a2, out := testApp(t, "darwin")
	a2.E.Run, a2.E.Home = f, a.E.Home
	cmdUninstall(a2, []string{"--dry-run"})
	if !strings.Contains(out.String(), "The desktop Kit") || !strings.Contains(out.String(), "~/Applications/"+deskName) {
		t.Errorf("uninstall does not say it removes the desktop Kit:\n%s", out)
	}
	if _, err := os.Stat(app); err != nil {
		t.Error("a dry run removed the app")
	}
	for _, c := range f.Calls {
		if strings.Contains(c, "--hide") {
			t.Fatal("a dry run hid the app")
		}
	}
}

// winterMac is deskMac with Kit on screen, on a day in December, and a copy of the app that can play the scene.
func winterMac(t *testing.T) (*App, *run.Fake, string) {
	t.Helper()
	a, f, app := deskMac(t)
	put(t, app+"/Contents/Info.plist", "<plist><dict><key>CatalystWinterScene</key><true/></dict></plist>")
	f.Replies["ps -A -o pid=,uid=,comm="] = run.Result{Stdout: fmt.Sprintf("  10 %d %s%s\n", os.Getuid(), app, deskExec)}
	f.Replies[app+deskExec+" --winter on"] = run.Result{}
	f.Replies[app+deskExec+" --winter off"] = run.Result{}
	a.E.Now = func() time.Time { return time.Date(2026, 12, 23, 9, 0, 0, 0, time.Local) }
	return a, f, app
}

func winterRow(a *App) string {
	for _, it := range a.homeTab().Items {
		if it.Name == "Winter" {
			return strings.Join(it.Args, " ")
		}
	}
	return ""
}

func TestHomeOffersTheSnowmanOnlyInWinterWithKitThere(t *testing.T) {
	a, f, app := winterMac(t)
	if got := winterRow(a); got != "config set winter off" { // never touched is on
		t.Fatalf("got %q", got)
	}
	f.Replies["defaults read "+deskBundle+" winter"] = run.Result{Stdout: "0\n"}
	if got := winterRow(a); got != "config set winter on" {
		t.Fatalf("switched off, got %q", got)
	}
	december := a.E.Now
	a.E.Now = func() time.Time { return time.Date(2026, 7, 1, 9, 0, 0, 0, time.Local) }
	if winterRow(a) != "" {
		t.Error("offered in July")
	}
	a.E.Now = december
	put(t, app+"/Contents/Info.plist", "<plist><dict></dict></plist>")
	if winterRow(a) != "" {
		t.Error("offered for a Kit from before the scene, which would open a second Kit")
	}
	b, _, app := winterMac(t)
	b.E.Run.(*run.Fake).Replies["ps -A -o pid=,uid=,comm="] = run.Result{Stdout: "  1 0 /sbin/launchd\n"}
	if winterRow(b) != "" {
		t.Error("offered with Kit hidden", app)
	}
}

func TestSnowFallsOnHomeInWinterUntilItIsSwitchedOff(t *testing.T) {
	a, f, app := winterMac(t)
	if !a.homeTab().Snow {
		t.Error("no snow in December")
	}
	f.Replies["defaults read "+deskBundle+" winter"] = run.Result{Stdout: "0\n"}
	if a.homeTab().Snow {
		t.Error("snow after it was switched off")
	}
	put(t, app+"/Contents/Info.plist", "<plist><dict></dict></plist>")
	if !a.homeTab().Snow {
		t.Error("no snow without a desktop Kit that has the switch")
	}
	a.E.Now = func() time.Time { return time.Date(2026, 7, 1, 9, 0, 0, 0, time.Local) }
	if a.homeTab().Snow {
		t.Error("snow in July")
	}
}

func TestTheWinterSwitch(t *testing.T) {
	asked := func(f *run.Fake) string {
		for _, c := range f.Calls {
			if i := strings.Index(c, "--winter"); i >= 0 {
				return c[i:]
			}
		}
		return ""
	}
	for _, c := range []struct {
		word string
		code int
		exit int
		says string
	}{
		{"on", 0, ExitOK, "on its way"},
		{"off", 0, ExitOK, "keeps its hat"},
		{"on", deskStill, ExitOK, "Reduce Motion"},
		{"on", 1, ExitFailed, "did not take"},
	} {
		a, f, app := winterMac(t)
		out := &bytes.Buffer{}
		a.U = ui.Plain(out, 200)
		f.Replies[app+deskExec+" --winter "+c.word] = run.Result{Code: c.code}
		if got := cmdConfig(a, []string{"set", "winter", c.word}); got != c.exit || asked(f) != "--winter "+c.word || !strings.Contains(out.String(), c.says) {
			t.Errorf("%+v: exit %d, asked %q, said:\n%s", c, got, asked(f), out)
		}
	}
	a, f, _ := winterMac(t)
	cmdConfig(a, []string{"set", "winter", "off", "--dry-run"})
	if asked(f) != "" {
		t.Error("a dry run changed it")
	}
	if cmdConfig(a, []string{"set", "winter", "maybe"}) != ExitUsage {
		t.Error("maybe is not an answer")
	}
	a, f, app := winterMac(t) // a Kit from before the scene is never run with a word it does not know
	put(t, app+"/Contents/Info.plist", "<plist><dict></dict></plist>")
	if cmdConfig(a, []string{"set", "winter", "on"}) != ExitOK || asked(f) != "" {
		t.Error("ran an old Kit")
	}
}

// Every verdict fits beside Kit in an 80 column window, the size Terminal opens at: 55 columns, two of them the dot's.
func TestHomeVerdictsFitAnOrdinaryWindow(t *testing.T) {
	for _, machine := range []string{"Your Mac", "This computer"} {
		for _, v := range []string{
			homeVerdict(machine, 0, 0, 0, false), homeVerdict(machine, 40, 2, 5, true), homeVerdict(machine, 90, 0, 1, true),
			homeVerdict(machine, 70, 0, 4, true), homeVerdict(machine, 100, 0, 0, true), homeVerdict(machine, 50, 0, 0, true),
		} {
			if n := ui.Visible(v) + 2; n > 55 {
				t.Errorf("%d columns: %q", n, v)
			}
		}
	}
}
