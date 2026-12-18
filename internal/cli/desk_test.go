package cli

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/theappfoundryco/catalyst/internal/run"
	"github.com/theappfoundryco/catalyst/internal/session"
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
