package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/theappfoundryco/catalyst/internal/journal"
	"github.com/theappfoundryco/catalyst/internal/reclaim"
	"github.com/theappfoundryco/catalyst/internal/run"
	"github.com/theappfoundryco/catalyst/internal/session"
	"github.com/theappfoundryco/catalyst/internal/ui"
)

// reclaimTop is how many apps the screen lists. The rest are small enough not to matter.
const reclaimTop = 8

// procs reads every process once. ps takes -A and -o the same way on macOS and Linux.
func (a *App) procs() ([]reclaim.Proc, bool) {
	s, ok := a.E.Out("ps", "-A", "-o", "pid=,ppid=,uid=,rss=,pcpu=,etime=,tty=,comm=")
	if !ok {
		return nil, false
	}
	list := reclaim.ParsePS(s)
	if args, ok := a.E.Out("ps", "-A", "-o", "pid=,args="); ok {
		reclaim.Join(list, reclaim.ParseArgs(args))
	}
	return list, len(list) > 0
}

type reclaimReport struct {
	Total     int64             `json:"memory_total_bytes"`
	Used      int64             `json:"memory_used_bytes"`
	SwapUsed  int64             `json:"swap_used_bytes"`
	Pressure  string            `json:"pressure,omitempty"`
	Apps      []reclaim.App     `json:"apps"`
	Leftovers []reclaimLeftover `json:"leftovers"`
}

type reclaimLeftover struct {
	PID     int    `json:"pid"`
	Name    string `json:"name"`
	RSS     int64  `json:"memory_bytes"`
	Minutes int    `json:"running_minutes"`
	Folder  string `json:"folder,omitempty"`
	Why     string `json:"why"`
}

func cmdReclaim(a *App, args []string) int {
	fs := a.flags("reclaim", "[stop PID | quit APP | simulators] [--dry-run] [--yes] [--json]")
	asJSON := fs.Bool("json", false, "")
	yes := fs.Bool("yes", false, "")
	if code, ok := a.parse(fs, args); !ok {
		return code
	}
	a.U.Yes = a.U.Yes || *yes
	switch {
	case fs.NArg() == 2 && fs.Arg(0) == "stop":
		pid, err := strconv.Atoi(fs.Arg(1))
		if err != nil || pid < 2 {
			a.U.Stop(fs.Arg(1) + " is not a process number.")
			return ExitUsage
		}
		return a.stopLeftover(pid)
	case fs.NArg() == 2 && fs.Arg(0) == "quit":
		return a.quitApp(fs.Arg(1))
	case fs.NArg() == 1 && fs.Arg(0) == "simulators":
		return a.stopSimulators()
	case fs.NArg() != 0:
		fs.Usage()
		return ExitUsage
	}

	procs, procsOK := a.procs()
	mem, memOK := a.E.Memory()
	pressure, _ := a.E.Pressure()
	uid := os.Getuid()
	keep := reclaim.Lineage(procs, os.Getpid())
	apps := reclaim.Group(procs, uid, keep)
	left := reclaim.Leftovers(procs, uid, keep)

	if *asJSON {
		r := reclaimReport{Total: mem.Total, Used: mem.Used, SwapUsed: mem.SwapUsed, Pressure: pressure, Apps: []reclaim.App{}, Leftovers: []reclaimLeftover{}}
		for i, ap := range apps {
			if i == 20 {
				break
			}
			r.Apps = append(r.Apps, ap)
		}
		for _, l := range left {
			r.Leftovers = append(r.Leftovers, reclaimLeftover{PID: l.PID, Name: l.Name(), RSS: l.RSS, Minutes: int(l.Age.Minutes()), Folder: a.E.Folder(l.PID), Why: l.Why})
		}
		return emit(a, r)
	}

	u := a.U
	a.outcome.Refresh = true
	u.Hdr("Reclaim memory")
	if !memOK && !procsOK {
		u.Skip("Could not read memory or the programs running on this machine.")
		u.Blank()
		return ExitFailed
	}
	if memOK {
		u.Row("Memory", u.Bar(mem.Percent(), 10, memWarn, memCrit)+"  "+u.Dim(ui.RAM(mem.Used)+" of "+ui.RAM(mem.Total)+" in use"))
		if mem.SwapUsed > 0 {
			swap := ui.RAM(mem.SwapUsed)
			if mem.SwapUsed > heavySwap {
				swap = u.Orange(swap)
			}
			u.Row("Swap", swap+"  "+u.Dim("disk standing in for memory"))
		}
	}
	switch pressure {
	case reclaim.Normal:
		u.Row("Pressure", u.Green("normal")+u.Dim("  memory is keeping up"))
	case reclaim.Warning:
		u.Row("Pressure", u.Orange("high")+u.Dim("  apps are waiting for memory"))
	case reclaim.Critical:
		u.Row("Pressure", u.Red("critical")+u.Dim("  apps are waiting a lot"))
	}
	if v := reclaim.Verdict(pressure, mem.SwapUsed > heavySwap); v != "" {
		u.Blank()
		u.Say("  " + u.Bold(v))
	}
	u.Blank()

	if !procsOK {
		u.Skip("Could not list running programs, so there is nothing to suggest closing.")
		u.Blank()
		return ExitOK
	}
	_, simTool := a.E.SafeTool("xcrun") // without Xcode's tools, xcrun is a stub that opens an install dialog
	simTool = simTool && a.E.Mac()
	var system int64
	var shown []reclaim.App
	for _, ap := range apps {
		if ap.System {
			system += ap.RSS
		} else if len(shown) < reclaimTop {
			shown = append(shown, ap)
		}
	}
	u.Say("  " + u.Bold("What is using memory"))
	u.Blank()
	nameW := 12
	for _, ap := range shown {
		nameW = max(nameW, min(28, ui.Visible(ui.Printable(ap.Name))))
	}
	for _, ap := range shown {
		ap := ap
		var keys []session.Action
		note := ""
		switch {
		case ap.Name == reclaim.Simulators:
			note = "booted simulators"
			if simTool {
				keys = append(keys, goTo("s", "shut them down", "Reclaim", "reclaim", "simulators"))
			}
		case ap.Kept && keep[os.Getpid()] && ap.Name == selfName(procs):
			note = "this is Catalyst"
		case ap.Kept:
			note = "Catalyst runs in it"
		case a.background(ap):
			note = "runs in the background"
		case a.canQuit(ap):
			keys = append(keys, goTo("s", "quit it", "Reclaim", "reclaim", "quit", ap.Name))
		case !ap.Mine:
			note = "another user's"
		}
		if ap.Count > 1 {
			if note != "" {
				note += ", "
			}
			note += strconv.Itoa(ap.Count) + " processes"
		}
		name := ui.Fit(ui.Printable(ap.Name), nameW)
		name += strings.Repeat(" ", max(0, nameW-ui.Visible(name)))
		u.Say(strings.TrimRight(fmt.Sprintf("  %s%s  %8s  %s", a.row(keys...), name, "~"+ui.RAM(ap.RSS), u.Dim(note)), " "))
	}
	if system > 0 {
		u.Say(fmt.Sprintf("  %s%-*s  %8s  %s", a.row(), nameW, "The system", "~"+ui.RAM(system), u.Dim(osWord(a)+" itself, never closed from here")))
	}
	u.Blank()

	if len(left) > 0 {
		u.Say("  " + u.Bold("Probably forgotten") + u.Faint("  ·  ") + u.Dim("no terminal, what started them has quit, running for hours"))
		u.Blank()
		for _, l := range left {
			l := l
			keys := []session.Action{
				a.page("⏎", "details", fmt.Sprintf("Process %d", l.PID), func() { a.leftoverDetails(l) }),
				goTo("s", "stop it", "Reclaim", "reclaim", "stop", strconv.Itoa(l.PID)),
			}
			where := ""
			if dir := a.E.Folder(l.PID); dir != "" {
				where = "in " + a.E.Tilde(dir)
			}
			u.Say(fmt.Sprintf("  %s%-*s  %8s  %s", a.row(keys...), nameW, ui.Fit(ui.Printable(l.Name()), nameW), "~"+ui.RAM(l.RSS), u.Dim(ui.Fit(ui.Printable(ago(l.Age)+" "+where), 50))))
		}
		u.Blank()
	}

	u.Hint("Sizes are about: apps share some memory, so these add up to more than is in use.")
	if mem.SwapUsed > 0 {
		u.Hint("Swap shrinks by itself once memory is free again. It is never cleared by hand.")
	}
	if !a.inSession {
		switch {
		case len(left) > 0:
			u.Hint("To stop one: catalyst reclaim stop PID")
		case a.E.Mac():
			u.Hint("To quit an app: catalyst reclaim quit NAME")
		}
	}
	u.Blank()
	return ExitOK
}

func osWord(a *App) string {
	if a.E.Mac() {
		return "macOS"
	}
	return "Linux"
}

// ago is how long something has run, in the largest sensible unit.
func ago(d time.Duration) string {
	switch {
	case d >= 48*time.Hour:
		return fmt.Sprintf("%d days", int(d.Hours()/24))
	case d >= 2*time.Hour:
		return fmt.Sprintf("%d hours", int(d.Hours()))
	}
	return fmt.Sprintf("%d minutes", int(d.Minutes()))
}

// canQuit is true for an app this user runs, with a main program to ask, outside the system, on a Mac. Quitting goes
// through the app's own Quit, so it can ask to save. Linux has no single way to do that, so there the app is listed only.
func (a *App) canQuit(ap reclaim.App) bool {
	return a.E.Mac() && ap.Mine && !ap.System && !ap.Kept && ap.Main > 0 && safeAppName(ap.Name) && !a.background(ap)
}

// background is true for an app that says in its Info.plist that it runs in the background only: no window, no menu,
// no Dock icon. Such an app is started and kept by another one, and it may never answer a request to quit, which
// would leave the question hanging. It is listed, never offered to quit.
func (a *App) background(ap reclaim.App) bool {
	if !a.E.Mac() || ap.Bundle == "" || ap.System || !ap.Mine {
		return false
	}
	out, ok := a.E.Out("plutil", "-extract", "LSBackgroundOnly", "raw", "-o", "-", filepath.Join(ap.Bundle, "Contents", "Info.plist"))
	switch strings.ToLower(strings.TrimSpace(out)) {
	case "true", "1", "yes":
		return ok
	}
	return false
}

// selfName is the name Catalyst's own process is listed under.
func selfName(procs []reclaim.Proc) string {
	for _, p := range procs {
		if p.PID == os.Getpid() {
			return reclaim.Group([]reclaim.Proc{p}, p.UID, nil)[0].Name
		}
	}
	return ""
}

// safeAppName keeps the name usable inside an AppleScript string. A name with a quote or backslash is not offered.
func safeAppName(n string) bool {
	return n != "" && !strings.ContainsAny(n, "\"\\\n\r")
}

func (a *App) leftoverDetails(l reclaim.Leftover) {
	u := a.U
	u.Hdr(fmt.Sprintf("Process %d", l.PID))
	u.Row("Program", u.Bold(ui.Printable(l.Name())))
	u.Row("Memory", "about "+ui.RAM(l.RSS))
	u.Row("Running for", ago(l.Age))
	if l.Args != "" {
		u.Row("Command", ui.Printable(l.Args))
	}
	if dir := a.E.Folder(l.PID); dir != "" {
		u.Row("Working in", a.E.Tilde(dir))
	}
	u.Blank()
	u.Note("It has no terminal, and whatever started it has quit. That usually means a dev server or watcher was left behind. If you started it on purpose, leave it.")
	u.Hint("Stopping it asks it to quit first, and only forces it if you say so.")
	a.outcome.Actions = append(a.outcome.Actions, goTo("s", "stop it", "Reclaim", "reclaim", "stop", strconv.Itoa(l.PID)))
	u.Blank()
}

// alive says whether a process is still there. Signal 0 checks without sending anything.
func alive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

// stopLeftover stops one forgotten program the same careful way as ports kill: only a process the list would offer,
// asked first, TERM, a wait, and KILL only on a second yes, after checking the number still belongs to the same program.
func (a *App) stopLeftover(pid int) int {
	u := a.U
	find := func() *reclaim.Leftover {
		procs, _ := a.procs()
		for _, l := range reclaim.Leftovers(procs, os.Getuid(), reclaim.Lineage(procs, os.Getpid())) {
			if l.PID == pid {
				return &l
			}
		}
		return nil
	}
	l := find()
	if l == nil {
		u.Say("  " + u.Dim(fmt.Sprintf("Process %d is not one Reclaim would stop: it is gone, in use, someone else's, or part of an app.", pid)))
		u.Blank()
		return ExitOK
	}
	u.Blank()
	u.Say(fmt.Sprintf("  %s %s, about %s, running for %s", u.Bold(ui.Printable(l.Name())), u.Dim(fmt.Sprintf("(process %d)", pid)), ui.RAM(l.RSS), ago(l.Age)))
	if l.Args != "" {
		u.Hint(ui.Fit(ui.Printable(l.Args), 90))
	}
	u.Hint("It is asked to quit first. Unsaved work in it can be lost.")
	if !u.Ask("Stop it?") {
		return ExitOK
	}
	a.outcome.Changed = true
	batch := journal.NewBatch(a.E.Now())
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		u.Stop("Could not stop it: " + err.Error())
		return ExitIssues
	}
	a.Journal.Add(journal.Entry{Time: a.E.Now(), Batch: batch, Kind: journal.KindRun, Title: "Stopped " + l.Name() + " to free memory", Command: []string{"kill", "-TERM", strconv.Itoa(pid)}})
	for i := 0; i < 25; i++ {
		time.Sleep(200 * time.Millisecond)
		if !alive(pid) {
			u.Ok(fmt.Sprintf("Stopped %s. About %s is free again.", l.Name(), ui.RAM(l.RSS)))
			return ExitOK
		}
	}
	u.Warn(l.Name() + " did not stop when asked.")
	if !u.Ask("Force it? It will not get a chance to save anything") {
		return ExitIssues
	}
	// Process numbers get reused, so check it is still the same program before forcing.
	if now := find(); now == nil || now.Path != l.Path || now.Args != l.Args {
		u.Ok("It stopped by itself.")
		return ExitOK
	}
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		u.Stop("Could not force it: " + err.Error())
		return ExitIssues
	}
	a.Journal.Add(journal.Entry{Time: a.E.Now(), Batch: batch, Kind: journal.KindRun, Title: "Forced " + l.Name() + " to stop", Command: []string{"kill", "-KILL", strconv.Itoa(pid)}})
	u.Ok(fmt.Sprintf("Stopped %s.", l.Name()))
	return ExitOK
}

// quitWait is how long an app has to answer a request to quit. One that is busy or never answers would otherwise hold
// the screen for the two minutes macOS gives it.
const quitWait = 10 * time.Second

// quitFailed says why a request to quit did not go through. AppleScript's own error numbers tell the cases apart:
// -1743 is macOS refusing the terminal, -1712 is the app not answering in time.
func quitFailed(name string, r run.Result) string {
	switch {
	case strings.Contains(r.Stderr, "(-1743)"):
		return "macOS did not let the terminal ask " + name + " to quit. Quit it from its menu instead. To allow it, see System Settings, Privacy & Security, Automation."
	case r.TimedOut || strings.Contains(r.Stderr, "(-1712)"):
		return name + " did not answer, so it is still open. Quit it from its own menu."
	}
	return name + " could not be asked to quit. Quit it from its own menu."
}

// quitApp asks an app to quit through its own Quit, as Cmd-Q would. It can still ask to save, and it is never forced:
// an app that stays open is waiting on its owner.
func (a *App) quitApp(name string) int {
	u := a.U
	if !a.E.Mac() {
		u.Say("  " + u.Dim("On Linux, close an app from its own window."))
		u.Blank()
		return ExitOK
	}
	procs, _ := a.procs()
	var app *reclaim.App
	var kept, behind bool
	for _, ap := range reclaim.Group(procs, os.Getuid(), reclaim.Lineage(procs, os.Getpid())) {
		if strings.EqualFold(ap.Name, name) && ap.Kept {
			kept = true
		}
		if strings.EqualFold(ap.Name, name) && a.background(ap) {
			behind = true
		}
		if strings.EqualFold(ap.Name, name) && a.canQuit(ap) {
			app = &ap
			break
		}
	}
	switch {
	case kept:
		u.Stop("Catalyst is running inside " + ui.Printable(name) + ", so it stays open.")
		return ExitIssues
	case behind:
		u.Say("  " + u.Dim(ui.Printable(name)+" runs in the background, with no window or menu, so it is not asked to quit. Quitting the app that started it closes it too."))
		u.Blank()
		return ExitOK
	case app == nil:
		u.Say("  " + u.Dim(ui.Printable(name)+" is not an open app that Reclaim can quit."))
		u.Blank()
		return ExitOK
	}
	u.Blank()
	u.Say(fmt.Sprintf("  %s is using about %s", u.Bold(ui.Printable(app.Name)), ui.RAM(app.RSS)))
	u.Hint("It is asked to quit the way Cmd-Q does, so it can ask to save your work first. macOS may ask once to let your terminal do this.")
	if !u.Ask("Quit " + app.Name + "?") {
		return ExitOK
	}
	a.outcome.Changed = true
	script := `quit app "` + app.Name + `"`
	r := a.E.Run.Run(quitWait, "osascript", "-e", script)
	a.Journal.Add(journal.Entry{Time: a.E.Now(), Batch: journal.NewBatch(a.E.Now()), Kind: journal.KindRun, Title: "Asked " + app.Name + " to quit", Command: []string{"osascript", "-e", script}})
	if !r.OK() {
		u.Stop(quitFailed(app.Name, r))
		return ExitIssues
	}
	for i := 0; i < 25; i++ {
		if !alive(app.Main) {
			u.Ok(fmt.Sprintf("%s quit. About %s is free again.", app.Name, ui.RAM(app.RSS)))
			return ExitOK
		}
		time.Sleep(200 * time.Millisecond)
	}
	u.Note(app.Name + " is still open. It may be asking to save something: check its window.")
	return ExitOK
}

// stopSimulators shuts down every booted simulator with Xcode's own command.
func (a *App) stopSimulators() int {
	u := a.U
	if _, ok := a.E.SafeTool("xcrun"); !ok || !a.E.Mac() {
		u.Say("  " + u.Dim("Simulators need Xcode, and it is not set up here."))
		u.Blank()
		return ExitOK
	}
	cmd := []string{"xcrun", "simctl", "shutdown", "all"}
	u.Blank()
	u.Say("  " + u.Bold("Shut down every booted simulator?") + "  " + u.Dim(strings.Join(cmd, " ")))
	u.Hint("Apps running inside them close. Their data stays, and they start again from Xcode.")
	if !u.Ask("Shut them down?") {
		return ExitOK
	}
	a.outcome.Changed = true
	sp := u.Spin("Shutting down")
	r := a.E.Run.Run(90*time.Second, cmd[0], cmd[1:]...)
	sp.Stop()
	a.Journal.Add(journal.Entry{Time: a.E.Now(), Batch: journal.NewBatch(a.E.Now()), Kind: journal.KindRun, Title: "Shut down booted simulators", Command: cmd})
	if !r.OK() {
		u.Stop("Xcode could not shut them down. Close them from the Simulator app instead.")
		return ExitIssues
	}
	u.Ok("Every simulator is shut down.")
	return ExitOK
}
