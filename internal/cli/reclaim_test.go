package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/theappfoundryco/catalyst/internal/run"
)

// reclaimMac is a made-up Mac whose user is whoever runs the test, so the screen offers what that user could close.
// The process numbers are far above anything real, and every test runs as a dry run, so nothing is ever signalled.
func reclaimMac(t *testing.T) (*App, *bytes.Buffer, *run.Fake) {
	t.Helper()
	a, out := testApp(t, "darwin")
	me := os.Getuid()
	ps := fmt.Sprintf(`
     1     0     0  16112 0.1 21-15:55:42 ??  /sbin/launchd
    88     1     0  24576 0.4 21-15:55:38 ??  /usr/libexec/logd
 90300     1  %[1]d 400000 2.0  03:10:00 ??  /Applications/Web Browser.app/Contents/MacOS/Web Browser
 90301 90300  %[1]d 300000 1.0  03:09:00 ??  /Applications/Web Browser.app/Contents/Frameworks/Web Browser Helper.app/Contents/MacOS/Web Browser Helper
 90500     1  %[1]d  90000 0.0  05:00:00 ??  /Library/Developer/CoreSimulator/Volumes/iOS_22A/sbin/launchd_sim
 90600     1  %[1]d 120000 0.0 2-04:00:00 ??  node
`, me)
	f := &run.Fake{Replies: map[string]run.Result{
		"ps -A -o pid=,ppid=,uid=,rss=,pcpu=,etime=,tty=,comm=": {Stdout: ps},
		"ps -A -o pid=,args=":  {Stdout: " 90600 node /Users/alex/code/shop/node_modules/.bin/next dev\n"},
		"sysctl -n hw.memsize": {Stdout: "8589934592\n"},
		"vm_stat":              {Stdout: "Mach Virtual Memory Statistics: (page size of 16384 bytes)\nPages active:  200000.\nPages wired down:  60000.\nPages occupied by compressor:  50000.\n"},
		"sysctl vm.swapusage":  {Stdout: "vm.swapusage: total = 2048.00M  used = 900.00M  free = 1148.00M  (encrypted)\n"},
		"sysctl -n kern.memorystatus_vm_pressure_level": {Stdout: "1\n"},
	}}
	a.E.Run = f
	return a, out, f
}

func TestReclaimShowsAppsTheSystemAndForgottenPrograms(t *testing.T) {
	a, _, _ := reclaimMac(t)
	a.inSession = true
	a.U.Marks = true
	if code := cmdReclaim(a, nil); code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	keys := map[string]bool{}
	for _, r := range a.outcome.Rows {
		for _, k := range r.Keys {
			keys[k.Key+" "+strings.Join(k.Args, " ")] = true
		}
	}
	for _, want := range []string{"s reclaim quit Web Browser", "s reclaim stop 90600"} {
		if !keys[want] {
			t.Errorf("no key %q in %v", want, keys)
		}
	}
	if !a.outcome.Refresh {
		t.Error("the screen cannot be measured again")
	}
}

func TestReclaimScreenText(t *testing.T) {
	a, out, _ := reclaimMac(t)
	cmdReclaim(a, nil)
	s := out.String()
	for _, want := range []string{"Reclaim memory", "normal", "Memory is not what is slowing", "Web Browser", "2 processes", "Simulators", "The system", "macOS itself", "Probably forgotten", "node", "2 days", "Sizes are about", "Swap shrinks by itself"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in:\n%s", want, s)
		}
	}
	if strings.Contains(s, "\u2014") {
		t.Error("an em dash")
	}
}

func TestReclaimJSON(t *testing.T) {
	a, out, _ := reclaimMac(t)
	cmdReclaim(a, []string{"--json"})
	var r reclaimReport
	if err := json.Unmarshal([]byte(out.String()), &r); err != nil {
		t.Fatal(err, out.String())
	}
	if r.Total != 8<<30 || r.Pressure != "normal" || len(r.Apps) == 0 || r.Apps[0].Name != "Web Browser" {
		t.Errorf("%+v", r)
	}
	if len(r.Leftovers) != 1 || r.Leftovers[0].PID != 90600 || r.Leftovers[0].Minutes != 52*60 {
		t.Errorf("leftovers = %+v", r.Leftovers)
	}
}

func TestReclaimDryRunClosesNothing(t *testing.T) {
	a, out, f := reclaimMac(t)
	// --yes too: a dry run must win over it. Quitting goes through the fake runner, so even a broken dry run here
	// signals nothing real. stop sends a real signal, so it is tested without --yes: with no terminal, nothing is asked.
	cmdReclaim(a, []string{"quit", "Web Browser", "--dry-run", "--yes"})
	cmdReclaim(a, []string{"stop", "90600", "--dry-run"})
	if n := strings.Count(out.String(), "dry run: not asked"); n != 2 {
		t.Errorf("%d questions were answered as a dry run, want 2:\n%s", n, out)
	}
	for _, c := range f.Calls {
		if strings.HasPrefix(c, "osascript") || strings.HasPrefix(c, "kill") {
			t.Fatalf("a dry run ran %q", c)
		}
	}
	if es := a.Journal.All(); len(es) != 0 {
		t.Errorf("a dry run wrote %d journal entries", len(es))
	}
}

func TestReclaimRefusesWhatItWouldNotOffer(t *testing.T) {
	a, _, _ := reclaimMac(t)
	a.U.Yes = true
	// 88 is the system, 90300 is an app (quit, never stopped), 5 is not there.
	for _, pid := range []string{"88", "90300", "5"} {
		if code := cmdReclaim(a, []string{"stop", pid}); code != ExitOK || a.outcome.Changed {
			t.Errorf("stop %s: exit %d, changed %v", pid, code, a.outcome.Changed)
		}
	}
	if code := cmdReclaim(a, []string{"quit", "logd"}); code != ExitOK || a.outcome.Changed {
		t.Error("offered to quit a system program")
	}
	for _, bad := range [][]string{{"stop", "abc"}, {"stop", "1"}, {"nope"}} {
		if code := cmdReclaim(a, bad); code != ExitUsage {
			t.Errorf("%v: exit %d, want usage", bad, code)
		}
	}
}

func TestReclaimQuitOnLinuxPointsToTheWindow(t *testing.T) {
	a, out := testApp(t, "linux")
	cmdReclaim(a, []string{"quit", "firefox"})
	if !strings.Contains(out.String(), "own window") {
		t.Error(out.String())
	}
}

func TestReclaimIsOnTheHealthTab(t *testing.T) {
	a, _ := testApp(t, "darwin")
	for _, tab := range a.homeTabs() {
		for _, it := range tab.Items {
			if len(it.Args) > 0 && it.Args[0] == "reclaim" {
				if tab.Name != "Health" {
					t.Errorf("Reclaim is on %s", tab.Name)
				}
				return
			}
		}
	}
	t.Error("Reclaim is not on the home screen")
}

// A background-only app, like a cloud suite's helper, never answers a request to quit, so it is listed and never offered.
func TestReclaimNeverOffersToQuitABackgroundApp(t *testing.T) {
	a, out, f := reclaimMac(t)
	me := os.Getuid()
	f.Replies["ps -A -o pid=,ppid=,uid=,rss=,pcpu=,etime=,tty=,comm="] = run.Result{Stdout: fmt.Sprintf(`
 90300     1  %[1]d 400000 2.0  03:10:00 ??  /Applications/Web Browser.app/Contents/MacOS/Web Browser
 90700     1  %[1]d  36000 0.0  03:10:00 ??  /Library/Application Support/Suite/Suite Service.app/Contents/MacOS/Suite Service
`, me)}
	f.Replies["plutil -extract LSBackgroundOnly raw -o - /Library/Application Support/Suite/Suite Service.app/Contents/Info.plist"] = run.Result{Stdout: "true\n"}
	a.inSession = true
	a.U.Marks = true
	cmdReclaim(a, nil)
	keys := map[string]bool{}
	for _, r := range a.outcome.Rows {
		for _, k := range r.Keys {
			keys[strings.Join(k.Args, " ")] = true
		}
	}
	if keys["reclaim quit Suite Service"] || !keys["reclaim quit Web Browser"] {
		t.Errorf("keys = %v", keys)
	}
	if !strings.Contains(out.String(), "runs in the background") {
		t.Error(out.String())
	}
	a.U.Yes = true
	cmdReclaim(a, []string{"quit", "Suite Service"})
	for _, c := range f.Calls {
		if strings.HasPrefix(c, "osascript") {
			t.Fatalf("asked a background app to quit: %q", c)
		}
	}
	if !strings.Contains(out.String(), "not asked to quit") || a.outcome.Changed {
		t.Error(out.String())
	}
}

func TestReclaimSaysWhyAQuitFailed(t *testing.T) {
	for _, c := range []struct {
		r    run.Result
		want string
	}{
		{run.Result{Code: 1, Stderr: "execution error: Not authorized to send Apple events to Web Browser. (-1743)"}, "Automation"},
		{run.Result{Code: 1, Stderr: "execution error: Web Browser got an error: AppleEvent timed out. (-1712)"}, "did not answer"},
		{run.Result{TimedOut: true}, "did not answer"},
		{run.Result{Code: 1, Stderr: "something else"}, "could not be asked"},
	} {
		got := quitFailed("Web Browser", c.r)
		if !strings.Contains(got, c.want) {
			t.Errorf("%+v: %q, want %q", c.r, got, c.want)
		}
		if c.want != "Automation" && strings.Contains(got, "Automation") {
			t.Errorf("%+v blames Automation: %q", c.r, got)
		}
	}
	if quitWait > 10*time.Second {
		t.Errorf("a quit can hold the screen for %v", quitWait)
	}
}

func TestReclaimReportsAnAppThatDoesNotAnswer(t *testing.T) {
	a, out, f := reclaimMac(t)
	f.Replies[`osascript -e quit app "Web Browser"`] = run.Result{TimedOut: true, Code: -1}
	a.U.Yes = true
	if code := cmdReclaim(a, []string{"quit", "Web Browser"}); code != ExitIssues {
		t.Errorf("exit %d", code)
	}
	if s := out.String(); !strings.Contains(s, "did not answer") || strings.Contains(s, "Automation") {
		t.Error(s)
	}
}
