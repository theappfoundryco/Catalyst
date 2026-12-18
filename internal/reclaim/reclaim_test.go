package reclaim

import (
	"strings"
	"testing"
	"time"
)

// A made-up Mac: a browser with helpers, an editor, a booted simulator, the system, a forgotten dev server, a dev
// server still in its terminal, a young one, a small one, and another user's program.
const macPS = `
    1     0     0  16112   0.1 21-15:55:42 ??       /sbin/launchd
   88     1     0  24576   0.4 21-15:55:38 ??       /usr/libexec/logd
  300     1   501 400000   2.0    03:10:00 ??       /Applications/Web Browser.app/Contents/MacOS/Web Browser
  301   300   501 300000   1.0    03:09:00 ??       /Applications/Web Browser.app/Contents/Frameworks/Web Browser Framework.framework/Helpers/Web Browser Helper (Renderer).app/Contents/MacOS/Web Browser Helper (Renderer)
  302   300   501 200000   1.0    03:09:00 ??       /Applications/Web Browser.app/Contents/Frameworks/Web Browser Framework.framework/Helpers/Web Browser Helper.app/Contents/MacOS/Web Browser Helper
  400     1   501 150000   0.0    01:00:00 ??       /Applications/Editor.app/Contents/MacOS/Editor
  500     1   501  90000   0.0    05:00:00 ??       /Library/Developer/CoreSimulator/Volumes/iOS_22A/Library/Developer/CoreSimulator/Profiles/Runtimes/iOS 18.0.simruntime/Contents/Resources/RuntimeRoot/sbin/launchd_sim
  501   500   501  60000   0.0    05:00:00 ??       /Library/Developer/CoreSimulator/Volumes/iOS_22A/SpringBoard
  600     1   501 120000   0.0  2-04:00:00 ??       node
  601   700   501 120000   0.0    09:00:00 ttys001  node
  602     1   501 120000   0.0       30:00 ??       python3.12
  603     1   501   2000   0.0  1-00:00:00 ??       ruby
  604     1   502 120000   0.0  3-00:00:00 ??       node
  605     1   501 200000   0.0  3-00:00:00 ??       /usr/local/bin/backupd
  700     1   501   3000   0.0    09:00:00 ttys001  -zsh
  bad line
`

const macArgs = `
  600 node /Users/alex/code/shop/node_modules/.bin/next dev
  601 node server.js
`

func procs(t *testing.T) []Proc {
	t.Helper()
	p := ParsePS(macPS)
	Join(p, ParseArgs(macArgs))
	if len(p) != 15 {
		t.Fatalf("parsed %d processes, want 15", len(p))
	}
	return p
}

func TestParseEtime(t *testing.T) {
	for in, want := range map[string]time.Duration{
		"05:09":       5*time.Minute + 9*time.Second,
		"01:00:00":    time.Hour,
		"2-04:00:00":  52 * time.Hour,
		"21-15:55:42": 21*24*time.Hour + 15*time.Hour + 55*time.Minute + 42*time.Second,
	} {
		if got, ok := ParseEtime(in); !ok || got != want {
			t.Errorf("ParseEtime(%q) = %v, %v; want %v", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "5", "a:b", "x-01:00"} {
		if _, ok := ParseEtime(bad); ok {
			t.Errorf("ParseEtime(%q) read as a time", bad)
		}
	}
}

func TestParsePS(t *testing.T) {
	p := procs(t)
	b := p[2]
	if b.PID != 300 || b.UID != 501 || b.RSS != 400000*1024 || b.TTY || b.Name() != "Web Browser" {
		t.Errorf("browser read as %+v", b)
	}
	if !p[9].TTY || p[8].TTY {
		t.Error("a terminal-started process and a detached one were not told apart")
	}
	if p[8].Args != "node /Users/alex/code/shop/node_modules/.bin/next dev" {
		t.Errorf("args = %q", p[8].Args)
	}
}

func TestGroupCountsHelpersWithTheirApp(t *testing.T) {
	apps := Group(procs(t), 501, nil)
	byName := map[string]App{}
	for _, a := range apps {
		byName[a.Name] = a
	}
	b := byName["Web Browser"]
	if b.Count != 3 || b.RSS != 900000*1024 || b.Main != 300 || !b.Mine || b.System {
		t.Errorf("browser = %+v, want its three processes as one, asked to quit through 300", b)
	}
	if apps[0].Name != "Web Browser" {
		t.Errorf("largest first, got %s", apps[0].Name)
	}
	if s := byName[Simulators]; s.Count != 2 || s.System {
		t.Errorf("simulators = %+v", s)
	}
	if !byName["launchd"].System || !byName["logd"].System {
		t.Error("system programs not marked as the system")
	}
	if Group(procs(t), 501, map[int]bool{301: true})[0].Kept != true {
		t.Error("an app holding a kept process is not marked")
	}
	if n := byName["node"]; n.Count != 3 || !n.Mine {
		t.Errorf("node = %+v", n)
	}
}

func TestGroupKeepsSystemApartFromAppsOfTheSameName(t *testing.T) {
	ps := `
  10  1   0 1000 0.0 01:00 ??  /usr/sbin/Notes
  20  1 501 1000 0.0 01:00 ??  /Applications/Notes.app/Contents/MacOS/Notes
`
	apps := Group(ParsePS(ps), 501, nil)
	if len(apps) != 2 {
		t.Fatalf("got %d lines, want the app and the system program apart", len(apps))
	}
}

func TestLeftovers(t *testing.T) {
	p := procs(t)
	left := Leftovers(p, 501, nil)
	if len(left) != 1 || left[0].PID != 600 {
		t.Fatalf("leftovers = %+v, want only the detached dev server (600)", left)
	}
	// 601 is in a terminal, 602 is young, 603 is small, 604 is someone else's, 605 is not a dev runtime.
	if left[0].Why == "" {
		t.Error("a leftover must say why")
	}
	if got := Leftovers(p, 501, map[int]bool{600: true}); len(got) != 0 {
		t.Error("a kept process was offered")
	}
}

func TestLeftoversOnLinuxAdoptedByUserSystemd(t *testing.T) {
	ps := `
    1     0     0  9000 0.0 9-00:00:00 ?  systemd
  900     1  1000  9000 0.0 9-00:00:00 ?  systemd
  901   900  1000 90000 0.0   05:00:00 ?  python3
  902   900  1000 90000 0.0   05:00:00 ?  gnome-shell
`
	left := Leftovers(ParsePS(ps), 1000, nil)
	if len(left) != 1 || left[0].PID != 901 {
		t.Errorf("leftovers = %+v, want python3 adopted by the user's systemd", left)
	}
}

func TestLineageKeepsCatalystAndItsTerminal(t *testing.T) {
	ps := `
  1    0 0 1 0 01:00 ?? /sbin/launchd
  50   1 501 1 0 01:00 ?? /Applications/Terminal.app/Contents/MacOS/Terminal
  60  50 501 1 0 01:00 ttys000 -zsh
  70  60 501 1 0 01:00 ttys000 catalyst
  80   1 501 1 0 01:00 ?? node
`
	keep := Lineage(ParsePS(ps), 70)
	for _, pid := range []int{70, 60, 50} {
		if !keep[pid] {
			t.Errorf("%d not kept", pid)
		}
	}
	if keep[80] || keep[1] {
		t.Error("kept a process outside Catalyst's line")
	}
}

func TestIsRuntime(t *testing.T) {
	for _, n := range []string{"node", "python3", "python3.12", "ruby3.3", "java", "bun"} {
		if !isRuntime(n) {
			t.Errorf("%s not a runtime", n)
		}
	}
	for _, n := range []string{"pythonista", "nodejs-helper", "backupd", "rubymine"} {
		if isRuntime(n) {
			t.Errorf("%s read as a runtime", n)
		}
	}
}

func TestVerdict(t *testing.T) {
	if v := Verdict(Critical, false); !strings.Contains(v, "short") {
		t.Errorf("critical: %q", v)
	}
	if v := Verdict(Normal, true); !strings.Contains(v, "moved to disk") {
		t.Errorf("heavy swap: %q", v)
	}
	if v := Verdict(Normal, false); !strings.Contains(v, "not what") {
		t.Errorf("normal: %q", v)
	}
	if Verdict("", false) != "" {
		t.Error("a verdict without a reading")
	}
}
