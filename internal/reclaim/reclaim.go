// Package reclaim reads where memory goes: which apps hold it, and which programs are still running long after
// whatever started them has gone. It only reads. Closing anything is the command's job, after asking.
//
// The rules are the same on every machine. Nothing here knows about one person's apps: an app is whatever a bundle
// or a program name says it is, and a leftover is judged by how it runs, never by what it is called.
package reclaim

import (
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Proc is one process, as ps reports it.
type Proc struct {
	PID, PPID, UID int
	RSS            int64 // bytes
	CPU            float64
	Age            time.Duration
	TTY            bool   // started from a terminal that is still there
	Path           string // the program: a full path on macOS, a short name on Linux
	Args           string // the whole command line, filled in by Join
}

// Name is the program's own name, without its folder.
func (p Proc) Name() string { return filepath.Base(p.Path) }

// ParsePS reads `ps -axo pid=,ppid=,uid=,rss=,pcpu=,etime=,tty=,comm=`. The program comes last because it can hold spaces.
func ParsePS(text string) []Proc {
	var out []Proc
	for _, l := range strings.Split(text, "\n") {
		f := strings.Fields(l)
		if len(f) < 8 {
			continue
		}
		pid, err1 := strconv.Atoi(f[0])
		ppid, err2 := strconv.Atoi(f[1])
		uid, err3 := strconv.Atoi(f[2])
		kb, err4 := strconv.ParseInt(f[3], 10, 64)
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
			continue
		}
		cpu, _ := strconv.ParseFloat(f[4], 64)
		age, _ := ParseEtime(f[5])
		out = append(out, Proc{
			PID: pid, PPID: ppid, UID: uid, RSS: kb * 1024, CPU: cpu, Age: age,
			TTY:  f[6] != "?" && f[6] != "??" && f[6] != "-",
			Path: strings.Join(f[7:], " "),
		})
	}
	return out
}

// ParseArgs reads `ps -axo pid=,args=` into command lines by process.
func ParseArgs(text string) map[int]string {
	out := map[int]string{}
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		id, rest, ok := strings.Cut(l, " ")
		if !ok {
			continue
		}
		if pid, err := strconv.Atoi(id); err == nil {
			out[pid] = strings.TrimSpace(rest)
		}
	}
	return out
}

// Join fills in each process's command line.
func Join(procs []Proc, args map[int]string) {
	for i := range procs {
		procs[i].Args = args[procs[i].PID]
	}
}

// ParseEtime reads ps's elapsed time, [[dd-]hh:]mm:ss, which macOS and Linux both print.
func ParseEtime(s string) (time.Duration, bool) {
	days := 0
	if d, rest, ok := strings.Cut(s, "-"); ok {
		n, err := strconv.Atoi(d)
		if err != nil {
			return 0, false
		}
		days, s = n, rest
	}
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	total := 0
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return 0, false
		}
		total = total*60 + n
	}
	return time.Duration(days)*24*time.Hour + time.Duration(total)*time.Second, true
}

// App is everything one app runs, counted together: the app, its helpers, its renderers.
type App struct {
	Name   string `json:"name"`
	Bundle string `json:"bundle,omitempty"` // the .app folder, on macOS
	RSS    int64  `json:"memory_bytes"`
	Count  int    `json:"processes"`
	Mine   bool   `json:"yours"` // run by this user, so this user can close it
	System bool   `json:"system"`
	Main   int    `json:"pid,omitempty"`  // the process to ask to quit
	Kept   bool   `json:"keeps_catalyst"` // Catalyst, or the terminal it runs in, is one of its processes
}

// Simulators is the name the processes of booted simulators are counted under.
const Simulators = "Simulators"

// owner works out which app a process belongs to. On macOS, a program inside a bundle belongs to the outermost .app
// it sits in, which is how a browser's renderers and an IDE's helpers come out as one line. A simulator's processes
// live under CoreSimulator, so they are counted together too.
func owner(p Proc) (name, bundle string, system bool) {
	path := p.Path
	if strings.Contains(path, "/CoreSimulator/") || strings.HasSuffix(path, "/launchd_sim") {
		return Simulators, "", false
	}
	if i := strings.Index(path, ".app/"); i > 0 && strings.HasPrefix(path, "/") {
		bundle = path[:i+4]
		system = strings.HasPrefix(bundle, "/System/")
		return strings.TrimSuffix(filepath.Base(bundle), ".app"), bundle, system
	}
	system = p.UID == 0 || strings.HasPrefix(path, "/System/") || strings.HasPrefix(path, "/usr/libexec/") ||
		strings.HasPrefix(path, "/usr/sbin/") || strings.HasPrefix(path, "/sbin/")
	name = filepath.Base(path)
	if strings.HasPrefix(name, "kworker") || strings.HasPrefix(name, "ksoftirqd") {
		system = true
	}
	return name, "", system
}

// Group adds processes up by app, largest first. Memory is resident size, so pages shared between processes are
// counted once per process: the totals are an upper bound, which is why they are shown as "about". keep is Lineage:
// an app holding one of those is never offered to quit.
func Group(procs []Proc, uid int, keep map[int]bool) []App {
	byName := map[string]*App{}
	for _, p := range procs {
		name, bundle, system := owner(p)
		// One name is one line, so an app and a program of the same name outside it never read as two.
		key := name
		if system {
			key = "\x00" + name // a system program never merges into an app it happens to share a name with
		}
		a, ok := byName[key]
		if !ok {
			a = &App{Name: name, System: system}
			byName[key] = a
		}
		if a.Bundle == "" {
			a.Bundle = bundle
		}
		a.RSS += p.RSS
		a.Count++
		a.Kept = a.Kept || keep[p.PID]
		if p.UID == uid {
			a.Mine = true
		}
		// The app's own program is the one at the bundle's top, Contents/MacOS. Its helpers sit deeper.
		if bundle != "" && p.UID == uid && strings.HasPrefix(p.Path, bundle+"/Contents/MacOS/") &&
			strings.Count(p.Path[len(bundle):], ".app/") == 0 {
			a.Main = p.PID
		}
	}
	out := make([]App, 0, len(byName))
	for _, a := range byName {
		out = append(out, *a)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].RSS != out[j].RSS {
			return out[i].RSS > out[j].RSS
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// runtimes are programs people start by hand for development: servers, watchers, notebooks, build daemons. Any of
// them running for hours with no terminal and nobody waiting on it is most likely forgotten.
var runtimes = map[string]bool{
	"node": true, "deno": true, "bun": true, "python": true, "ruby": true, "php": true,
	"java": true, "dotnet": true, "beam.smp": true, "erl": true, "esbuild": true, "watchman": true,
}

func isRuntime(name string) bool {
	if runtimes[name] {
		return true
	}
	// python3, python3.12, ruby3.3
	for _, base := range []string{"python", "ruby", "php"} {
		if strings.HasPrefix(name, base) {
			rest := strings.TrimPrefix(name, base)
			if rest != "" && strings.Trim(rest, "0123456789.") == "" {
				return true
			}
		}
	}
	return false
}

// Leftover is a program that looks forgotten, and why.
type Leftover struct {
	Proc
	Why string `json:"why"`
}

// LeftoverAge is how long a program must have run before it counts as forgotten. Under that, it is more likely in use.
const LeftoverAge = 2 * time.Hour

// LeftoverMin is the least memory worth mentioning. A small forgotten process costs nothing worth a question.
const LeftoverMin = 50 << 20

// Leftovers finds this user's development programs that have outlived what started them: no terminal, the parent
// gone (adopted by process 1, or by the user's systemd on Linux), running for hours, using real memory, and outside any app bundle. keep holds the
// processes that must never be offered, such as Catalyst and the shells it runs in.
//
// It errs towards missing one. A program a person started on purpose and left running looks the same as a forgotten
// one, which is why each comes with its command line and folder, and is only ever stopped after asking.
func Leftovers(procs []Proc, uid int, keep map[int]bool) []Leftover {
	// On Linux an orphan goes to the user's own systemd, which adopts it in place of process 1.
	adopter := map[int]bool{1: true}
	for _, p := range procs {
		if p.UID == uid && p.Name() == "systemd" {
			adopter[p.PID] = true
		}
	}
	var out []Leftover
	for _, p := range procs {
		if p.UID != uid || keep[p.PID] || p.TTY || !adopter[p.PPID] || p.Age < LeftoverAge || p.RSS < LeftoverMin {
			continue
		}
		if strings.Contains(p.Path, ".app/") || !isRuntime(p.Name()) {
			continue
		}
		out = append(out, Leftover{Proc: p, Why: "running with no terminal, and what started it has quit"})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].RSS > out[j].RSS })
	return out
}

// Lineage is a process and every parent above it, so Catalyst never offers to stop itself or the terminal it is in.
func Lineage(procs []Proc, pid int) map[int]bool {
	parent := map[int]int{}
	for _, p := range procs {
		parent[p.PID] = p.PPID
	}
	keep := map[int]bool{}
	for pid > 1 && !keep[pid] {
		keep[pid] = true
		pid = parent[pid]
	}
	return keep
}

// Pressure levels, from host.Pressure.
const (
	Normal   = "normal"
	Warning  = "warning"
	Critical = "critical"
)

// Verdict is the plain answer to "is memory why this machine is slow?".
// heavySwap says a lot is on disk, by the same line the doctor's memory check uses.
func Verdict(pressure string, heavySwap bool) string {
	switch {
	case pressure == Critical:
		return "Memory is short, and that is slowing this machine down. Closing something below will help most."
	case pressure == Warning:
		return "Memory is tight. Closing one of the larger apps below will help."
	case heavySwap:
		return "Memory is fine right now, but a lot was moved to disk earlier. That happens when memory ran short, and it eases by itself."
	case pressure == Normal:
		return "Memory is not what is slowing this machine down."
	}
	return ""
}
