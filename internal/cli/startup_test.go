package cli

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/theappfoundryco/catalyst/internal/run"
)

// launchd is a made-up launchd that remembers what was turned on and off, so the screen's check afterwards reads the
// state the commands left, the way the real one would.
type launchd struct {
	run.Fake
	gui     string
	off     map[string]bool
	running map[string]bool
}

func (l *launchd) Run(t time.Duration, name string, args ...string) run.Result {
	line := strings.TrimSpace(name + " " + strings.Join(args, " "))
	if name == "launchctl" && len(args) >= 2 {
		label := args[1][strings.LastIndex(args[1], "/")+1:]
		switch args[0] {
		case "enable":
			l.off[label] = false
		case "disable":
			l.off[label] = true
		case "bootout":
			l.running[label] = false
		case "bootstrap":
			if l.off[strings.TrimSuffix(filepath.Base(args[2]), ".plist")] {
				l.Calls = append(l.Calls, line)
				return run.Result{Code: 5, Stderr: "Bootstrap failed: 5: Input/output error"}
			}
			l.running[strings.TrimSuffix(filepath.Base(args[2]), ".plist")] = true
		case "print-disabled":
			l.Calls = append(l.Calls, line)
			var b strings.Builder
			b.WriteString("disabled services = {\n")
			if args[1] == l.gui {
				for k, v := range l.off {
					b.WriteString("\t\"" + k + "\" => " + map[bool]string{true: "disabled", false: "enabled"}[v] + "\n")
				}
			}
			return run.Result{Stdout: b.String() + "}\n"}
		}
		l.Calls = append(l.Calls, line)
		return run.Result{}
	}
	if line == "launchctl list" {
		l.Calls = append(l.Calls, line)
		out := "PID\tStatus\tLabel\n"
		for k, v := range l.running {
			if v {
				out += "-\t0\t" + k + "\n"
			}
		}
		return run.Result{Stdout: out}
	}
	return l.Fake.Run(t, name, args...)
}

func startupMac(t *testing.T, off bool) (*App, *launchd, string) {
	t.Helper()
	a, _ := testApp(t, "darwin")
	plist := a.E.Path("Library", "LaunchAgents", "com.example.sync.plist")
	put(t, plist, "<plist/>")
	l := &launchd{gui: "gui/" + strconv.Itoa(os.Getuid()), off: map[string]bool{"com.example.sync": off}, running: map[string]bool{"com.example.sync": !off}}
	l.Replies = map[string]run.Result{"plutil -convert json -o - " + plist: {Stdout: `{"Label":"com.example.sync","ProgramArguments":["/bin/sh"]}`}}
	a.E.Run = l
	return a, l, plist
}

// Turning on used to run launchctl enable alone, which only lets launchd start the item at the next login, so nothing
// changed on screen and it looked like the turn-on had failed. It must load it as well, in the person's own domain.
func TestStartupTurnOnLoadsTheAgentInTheUsersDomain(t *testing.T) {
	a, l, plist := startupMac(t, true)
	if code := a.dispatch([]string{"startup", "enable", "com.example.sync", "--yes"}); code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	calls := strings.Join(l.Calls, "\n")
	for _, want := range []string{"launchctl enable " + l.gui + "/com.example.sync", "launchctl bootstrap " + l.gui + " " + plist} {
		if !strings.Contains(calls, want) {
			t.Errorf("did not run %q:\n%s", want, calls)
		}
	}
	if strings.Contains(calls, "sudo") || strings.Contains(calls, "system/") {
		t.Errorf("an agent of the person's own was changed as the system's:\n%s", calls)
	}
	out := a.U.Out.(interface{ String() string }).String()
	if !strings.Contains(out, "Turned on com.example.sync. It is loaded now") {
		t.Errorf("no honest result:\n%s", out)
	}
}

func TestStartupTurnOffStopsItAndTheListOffersTurnOn(t *testing.T) {
	a, l, _ := startupMac(t, false)
	if code := a.dispatch([]string{"startup", "disable", "com.example.sync", "--yes"}); code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	calls := strings.Join(l.Calls, "\n")
	for _, want := range []string{"launchctl disable " + l.gui + "/com.example.sync", "launchctl bootout " + l.gui + "/com.example.sync"} {
		if !strings.Contains(calls, want) {
			t.Errorf("did not run %q:\n%s", want, calls)
		}
	}
	a.inSession = true
	a.outcome.Rows = nil
	a.dispatch([]string{"startup"})
	var keys []string
	for _, r := range a.outcome.Rows {
		for _, k := range r.Keys {
			keys = append(keys, k.Key+" "+k.Label+" "+strings.Join(k.Args, " "))
		}
	}
	if !strings.Contains(strings.Join(keys, "\n"), "t turn on startup enable com.example.sync") {
		t.Errorf("a turned-off item cannot be turned on from the list:\n%s", strings.Join(keys, "\n"))
	}
}

func TestStartupDryRunChangesNothing(t *testing.T) {
	a, l, _ := startupMac(t, true)
	a.dispatch([]string{"startup", "enable", "com.example.sync", "--dry-run", "--yes"})
	for _, c := range l.Calls {
		if strings.HasPrefix(c, "launchctl enable") || strings.HasPrefix(c, "launchctl bootstrap") {
			t.Errorf("a dry run ran %q", c)
		}
	}
}
