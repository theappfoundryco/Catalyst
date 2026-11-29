package cli

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/theappfoundryco/catalyst/internal/doctor"
	"github.com/theappfoundryco/catalyst/internal/host"
	"github.com/theappfoundryco/catalyst/internal/journal"
	"github.com/theappfoundryco/catalyst/internal/kit"
	"github.com/theappfoundryco/catalyst/internal/rcfile"
	"github.com/theappfoundryco/catalyst/internal/session"
	"github.com/theappfoundryco/catalyst/internal/state"
	"github.com/theappfoundryco/catalyst/internal/trash"
	"github.com/theappfoundryco/catalyst/internal/ui"
	"github.com/theappfoundryco/catalyst/internal/version"
)

const tagline = "The doctor for your dev environment. Nothing changes without asking."

type doctorReport struct {
	Schema  int             `json:"schema"`
	Version string          `json:"version"`
	OS      string          `json:"os"`
	Score   int             `json:"score"`
	Counts  doctor.Counts   `json:"counts"`
	Results []doctor.Result `json:"results"`
	// Platform says what this machine is, so a reader can tell why a check did not apply.
	Platform host.Platform `json:"platform"`
}

func cmdDoctor(a *App, args []string) int {
	fs := a.flags("doctor", "[--fix [--all-safe]] [--dry-run] [--only group] [--json] [-v] [--mute CHECK | --unmute CHECK]")
	fix := fs.Bool("fix", false, "")
	allSafe := fs.Bool("all-safe", false, "")
	asJSON := fs.Bool("json", false, "")
	only := fs.String("only", "", "")
	verbose := fs.Bool("v", false, "")
	yes := fs.Bool("yes", false, "")
	mute := fs.String("mute", "", "")
	unmute := fs.String("unmute", "", "")
	if code, ok := a.parse(fs, args); !ok {
		return code
	}
	if *mute != "" || *unmute != "" {
		return a.setMuted(*mute, *unmute)
	}
	if a.U.DryRun { // a dry run of doctor is one of its fixes: show each, change none
		*fix = true
	}
	a.U.Yes = a.U.Yes || *yes
	var filter []string
	if *only != "" {
		filter = strings.Split(*only, ",")
	}
	if *asJSON {
		return a.doctorJSON(filter)
	}
	u := a.U
	a.outcome.Refresh = true
	u.Banner(tagline)
	sp := u.Spin("Reading what a new terminal sees")
	a.E.LoadShell()
	sp.Stop()
	snap := make(chan state.Snapshot, 1)
	if len(filter) == 0 {
		go func() { snap <- a.snapshot(0) }() // alongside the checks, so it adds no time
	}
	scan := doctor.Start(a.E, doctor.All(), filter)
	if len(scan.Checks) == 0 {
		u.Stop("No check matches " + *only + ".")
		return ExitUsage
	}
	all := a.showScan(scan, *verbose)
	score := doctor.Score(all)
	counts := doctor.Count(all)
	if len(filter) == 0 {
		a.Store.Record(state.Health{Date: a.E.Now(), Score: score, Issues: counts.Critical + counts.Warning + counts.Info, Critical: counts.Critical})
		s := <-snap // what catalyst changes compares with, later
		s.Score = score
		a.Store.SaveSnapshot(s)
	}
	u.Blank()
	a.verdict(all, score, counts, *fix)
	if *fix {
		a.applyFixes(all, *allSafe)
	}
	u.Blank()
	switch {
	case counts.Critical+counts.Warning > 0:
		return ExitIssues
	case counts.Failed > 0:
		return ExitFailed
	}
	return ExitOK
}

func (a *App) doctorJSON(filter []string) int {
	a.E.LoadShell()
	scan := doctor.Start(a.E, doctor.All(), filter)
	var all []doctor.Result
	for i := range scan.Checks {
		all = append(all, scan.Wait(i)...)
	}
	doctor.Mute(all, a.Store.LoadConfig().IsMuted)
	c := doctor.Count(all)
	emit(a, doctorReport{Schema: 1, Version: version.Version, OS: a.E.OS, Score: doctor.Score(all), Counts: c, Results: all, Platform: a.E.Platform()})
	switch {
	case c.Critical+c.Warning > 0:
		return ExitIssues
	case c.Failed > 0:
		return ExitFailed
	}
	return ExitOK
}

// showScan prints groups in a fixed order while checks finish in any order, with a spinner on whichever it is waiting for.
func (a *App) showScan(scan *doctor.Run, verbose bool) []doctor.Result {
	u := a.U
	var all []doctor.Result
	for _, group := range doctor.GroupOrder {
		first := true
		for i, c := range scan.Checks {
			if c.Group != group {
				continue
			}
			sp := u.Spin(c.Name)
			rs := scan.Wait(i)
			doctor.Mute(rs, a.Store.LoadConfig().IsMuted)
			took := sp.Stop()
			for j, r := range rs {
				if (r.State == doctor.Skipped || r.Muted) && !verbose {
					continue
				}
				if first { // a heading only once something will sit under it
					u.Sect(group)
					first = false
				}
				a.printResult(r, verbose, took, j == 0)
			}
			all = append(all, rs...)
		}
	}
	return all
}

func (a *App) printResult(r doctor.Result, verbose bool, took time.Duration, firstOfCheck bool) {
	u := a.U
	title := r.Title
	if firstOfCheck {
		title += u.Took(took)
	}
	if r.State == doctor.Issue || r.State == doctor.Failed {
		keys := []session.Action{a.page("⏎", "how to fix", "Doctor", func() { a.showGuide(r) })}
		if r.Fix != nil && r.Fix.Kind != doctor.FixManual {
			keys = append(keys, goTo("f", "fix it", "Doctor", "doctor", "--fix", "--only", r.Check))
		}
		if r.State == doctor.Issue {
			keys = append(keys, goTo("m", "mute", "Doctor", "doctor", "--mute", r.Check))
		}
		title = a.row(keys...) + title
	}
	if r.Muted {
		u.Skip("muted: " + r.Title)
		u.Hint("Hear about it again: catalyst doctor --unmute " + r.Check)
		return
	}
	switch r.State {
	case doctor.Passed:
		u.Ok(title)
	case doctor.Skipped:
		if verbose {
			u.Skip(r.Title)
		}
		return
	case doctor.Failed:
		u.Warn("Could not check: " + title)
	case doctor.Issue:
		switch r.Severity {
		case doctor.Critical:
			u.Stop(title)
		case doctor.Warning:
			u.Warn(title)
		default:
			u.Note(title)
		}
	}
	if r.Hint != "" {
		u.Hint(r.Hint)
	}
	a.printItems(r, verbose)
}

// shownItems is how many of a finding's items the report lists. The rest are one key away, on the finding's own screen.
const shownItems = 3

// printItems names what a finding counts, so nobody has to remember which containers or folders it means.
func (a *App) printItems(r doctor.Result, all bool) {
	u := a.U
	n := len(r.Items)
	if n == 0 {
		return
	}
	show := n
	if !all && n > shownItems+1 { // "and 1 more" takes the room of the one it hides
		show = shownItems
	}
	for _, it := range r.Items[:show] {
		u.Hint("  · " + it)
	}
	if show < n {
		more := fmt.Sprintf("  and %d more", n-show)
		if a.inSession {
			more += ". Press Enter on it for every one."
		} else {
			more += ". Every one: catalyst doctor --only " + r.Check + " -v"
		}
		u.Hint(more)
	}
	if r.Look != "" {
		u.Hint("See them yourself: " + r.Look)
	}
}

func (a *App) verdict(all []doctor.Result, score int, c doctor.Counts, fixing bool) {
	u := a.U
	barWidth := 24
	if u.Width() < 70 {
		barWidth = 14
	}
	head := u.Bold("Health") + " " + u.HealthBar(score, barWidth)
	if change, since, ok := state.Trend(a.Store.History()); ok {
		head += "   " + u.Dim(trendWords(change, since, a.E.Now()))
	}
	u.Say("  " + head)
	u.Say("  " + u.Dim(countWords(c)))
	fixable := 0
	for _, r := range all {
		if r.State == doctor.Issue && r.Fix != nil && r.Fix.Kind != doctor.FixManual {
			fixable++
		}
	}
	switch {
	case fixable > 0 && !fixing && a.inSession:
		u.Say("  " + u.Dim("Move to a finding and press Enter for how to sort it out. F fixes all that can be, each shown first."))
		a.outcome.Actions = append(a.outcome.Actions, session.Action{Key: "F", Label: "fix all", Title: "Doctor", Args: []string{"doctor", "--fix"}})
	case a.inSession && c.Critical+c.Warning+c.Info > 0:
		u.Say("  " + u.Dim("Move to a finding and press Enter for how to sort it out."))
	case fixable > 0 && !fixing:
		u.Say("  " + u.Bold("Next:") + " catalyst doctor --fix   " + u.Dim("shows each change before it runs"))
	case c.Critical+c.Warning+c.Info == 0 && c.Failed == 0:
		u.Say("  " + u.Dim(ui.Signoffs[a.E.Now().Nanosecond()%len(ui.Signoffs)]))
	}
	a.reaction.mood = kit.Doctor
	switch {
	case c.Critical > 0:
		a.reaction.mood = kit.Alarm
	case score == 100 && c.Failed == 0:
		a.reaction.mood = kit.Party
	}
}

func plural1(n int) string {
	if n == 1 {
		return "s"
	}
	return ""
}

func trendWords(change int, since, now time.Time) string {
	when := "since " + since.Local().Format("Jan 2")
	if now.Sub(since) < 6*24*time.Hour {
		when = "since " + since.Local().Format("Monday")
	}
	switch {
	case change > 0:
		return fmt.Sprintf("up %d %s", change, when)
	case change < 0:
		return fmt.Sprintf("down %d %s", -change, when)
	}
	return "same as " + strings.TrimPrefix(when, "since ")
}

// applyFixes offers each fix in turn. Every one is shown before it runs, and none happens without a yes.
// undoable is a fix the journal can reverse: a mode change or a move to the Trash.
func undoable(f *doctor.Fix) bool {
	return f != nil && (f.Kind == doctor.FixChmod || f.Kind == doctor.FixTrash || f.Kind == doctor.FixEdit)
}

// applyFixes offers each fix in turn. With allSafe, every fix that can be undone is shown together and asked once,
// and only those that cannot be undone are still asked one by one.
func (a *App) applyFixes(all []doctor.Result, allSafe bool) {
	u := a.U
	batch := journal.NewBatch(a.E.Now())
	any, changed := false, false
	done := map[int]bool{}
	if allSafe {
		var safe []int
		for i, r := range all {
			if r.State == doctor.Issue && !r.Muted && undoable(r.Fix) {
				safe = append(safe, i)
			}
		}
		if len(safe) > 0 {
			u.Sect("Fixes that can be undone")
			for _, i := range safe {
				u.Say("  " + all[i].Title)
				u.Hint(a.preview(*all[i].Fix))
			}
			u.Blank()
			q := "Make this change? Undo reverses it."
			if len(safe) > 1 {
				q = fmt.Sprintf("Make these %d changes? Undo reverses them all at once.", len(safe))
			}
			if u.Ask(q) {
				for _, i := range safe {
					if err := a.applyFix(*all[i].Fix, batch); err != nil {
						u.Stop(all[i].Title + ": that did not work: " + err.Error())
						continue
					}
					changed = true
					a.outcome.Changed = true
				}
				if changed {
					u.Ok("Done")
				}
			}
			for _, i := range safe {
				done[i] = true
			}
			any = true
		}
	}
	for i, r := range all {
		if r.State != doctor.Issue || r.Fix == nil || r.Muted || done[i] {
			continue
		}
		f := *r.Fix
		if !any || (allSafe && i == firstLeft(all, done)) {
			u.Sect("Fixes")
			any = true
		}
		if f.Kind == doctor.FixManual {
			u.Note(r.Title)
			u.Hint("Only you can do this one: " + f.Preview())
			continue
		}
		if f.Kind == doctor.FixEdit { // shows the lines that change, and asks, itself
			if a.editStartup(a.slipEdit(f, batch, true)) {
				u.Ok("Done")
				changed = true
			}
			continue
		}
		u.Say("  " + r.Title)
		u.Hint(a.preview(f))
		if !u.Ask("Do it?") {
			continue
		}
		if err := a.applyFix(f, batch); err != nil {
			u.Stop("That did not work: " + err.Error())
			continue
		}
		u.Ok("Done")
		changed = true
		a.outcome.Changed = true
	}
	if !any {
		u.Blank()
		u.Say("  " + u.Dim("Nothing here can be fixed automatically."))
		return
	}
	switch {
	case !changed:
	case a.inSession:
		u.Say("  " + u.Dim("Change your mind? Undo is on the home screen."))
	default:
		u.Say("  " + u.Dim("Change your mind? catalyst undo"))
		u.Say("  " + u.Dim("See everything: catalyst log"))
	}
}

func (a *App) applyFix(f doctor.Fix, batch string) error {
	now := a.E.Now()
	switch f.Kind {
	case doctor.FixChmod:
		st, err := os.Stat(f.Path)
		if err != nil {
			return err
		}
		e := journal.Entry{Time: now, Batch: batch, Kind: journal.KindChmod, Title: f.Title, From: f.Path, OldMode: st.Mode().Perm(), NewMode: f.Mode}
		if err := a.Journal.Add(e); err != nil {
			return err
		}
		return os.Chmod(f.Path, f.Mode)
	case doctor.FixTrash:
		return a.moveToTrash(f.Path, f.Title, batch, 0)
	case doctor.FixEdit:
		ed := a.slipEdit(f, batch, false)
		ed.Quiet = true
		if !a.editStartup(ed) {
			return fmt.Errorf("it was left as it was")
		}
		return nil
	case doctor.FixRun:
		r := a.E.Run.Run(5*time.Minute, f.Command[0], f.Command[1:]...)
		if !r.OK() {
			msg := strings.TrimSpace(r.Stderr)
			if msg == "" {
				msg = fmt.Sprintf("it stopped with code %d", r.Code)
			}
			return fmt.Errorf("%s", msg)
		}
		return a.Journal.Add(journal.Entry{Time: now, Batch: batch, Kind: journal.KindRun, Title: f.Title, Command: f.Command})
	}
	return fmt.Errorf("this fix cannot be run automatically")
}

// preview is a fix written out for reading, with the home folder said as ~, the way the rest of Catalyst says it.
func (a *App) preview(f doctor.Fix) string {
	return ui.Printable(strings.ReplaceAll(f.Preview(), a.E.Home+"/", "~/"))
}

// slipEdit mends one slip in a startup file. The edit is worked out again on the file as it is now, since an earlier fix
// can have moved its lines or mended it already, and it is never applied to a line that no longer reads the same.
func (a *App) slipEdit(f doctor.Fix, batch string, ask bool) startupEdit {
	return startupEdit{Path: f.Path, Title: f.Title, Ask: ask, Batch: batch, Mends: true, Quiet: true,
		Change: func(lines []string) []string {
			s, ok := rcfile.Again(f.Path, strings.Join(lines, "\n"), f.Slip, f.Line)
			if !ok {
				return lines // mended already
			}
			next, ok := rcfile.Apply(lines, s.Edits)
			if !ok {
				return lines
			}
			return next
		}}
}

// moveToTrash is the one path every removal takes. If the journal cannot record it, the move is reversed: nothing may
// leave without a way back.
func (a *App) moveToTrash(path, title, batch string, size int64) error {
	bin := trash.New(a.E.Home)
	bin.OS = a.E.OS
	m, err := bin.Move(path)
	if err != nil {
		return err
	}
	e := journal.Entry{Time: a.E.Now(), Batch: batch, Kind: journal.KindTrash, Title: title, From: m.From, To: m.To, Info: m.Info, Size: size}
	if err := a.Journal.Add(e); err != nil {
		if rerr := trash.Restore(m.From, m.To, m.Info); rerr != nil {
			return fmt.Errorf("could not record the move, and could not undo it: %v", rerr)
		}
		return fmt.Errorf("could not record the move, so it was put back: %v", err)
	}
	return nil
}

// setMuted mutes or unmutes one check by its ID, as doctor --json and catalyst doctor -v name them.
func (a *App) setMuted(mute, unmute string) int {
	u := a.U
	id := mute + unmute
	known := false
	for _, c := range doctor.All() {
		if c.ID == id {
			known = true
		}
	}
	if !known {
		u.Stop("There is no check called " + id + ".")
		u.Hint("Each finding's check is in catalyst doctor --json, as \"check\".")
		return ExitUsage
	}
	c := a.Store.LoadConfig()
	var keep []string
	for _, m := range c.Muted {
		if m != id {
			keep = append(keep, m)
		}
	}
	if mute != "" {
		keep = append(keep, id)
	}
	c.Muted = keep
	if u.DryRun {
		u.Say("  " + u.Dim("Dry run: "+id+" was not muted or unmuted."))
		return ExitOK
	}
	if err := a.Store.SaveConfig(c); err != nil {
		u.Stop("Could not save the setting: " + err.Error())
		return ExitFailed
	}
	a.outcome.Changed = true
	if mute != "" {
		u.Ok("Muted " + id + ". Doctor still checks it, and lists it with -v, but it no longer counts against your score.")
		u.Hint("Hear about it again: catalyst doctor --unmute " + id)
	} else {
		u.Ok("Unmuted " + id + ".")
	}
	return ExitOK
}

// firstLeft is the first fix still to offer one by one, so its section heading prints once.
func firstLeft(all []doctor.Result, done map[int]bool) int {
	for i, r := range all {
		if r.State == doctor.Issue && r.Fix != nil && !r.Muted && !done[i] {
			return i
		}
	}
	return -1
}

// countWords is the one-line tally under the health bar. The report says it the same way.
func countWords(c doctor.Counts) string {
	parts := []string{}
	if c.Fine > 0 {
		parts = append(parts, fmt.Sprintf("%d fine", c.Fine))
	}
	if n := c.Warning + c.Info; n > 0 {
		parts = append(parts, ui.Count(n, "worth a look", "worth a look"))
	}
	if c.Critical > 0 {
		parts = append(parts, fmt.Sprintf("%d need%s fixing", c.Critical, plural1(c.Critical)))
	}
	if c.Skipped > 0 {
		parts = append(parts, fmt.Sprintf("%d skipped", c.Skipped))
	}
	if c.Failed > 0 {
		parts = append(parts, fmt.Sprintf("%d could not run", c.Failed))
	}
	if c.Muted > 0 {
		parts = append(parts, fmt.Sprintf("%d muted", c.Muted))
	}
	return strings.Join(parts, ", ")
}
