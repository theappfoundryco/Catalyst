package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/theappfoundryco/catalyst/internal/doctor"
	"github.com/theappfoundryco/catalyst/internal/host"
	"github.com/theappfoundryco/catalyst/internal/journal"
	"github.com/theappfoundryco/catalyst/internal/kit"
	"github.com/theappfoundryco/catalyst/internal/rcfile"
	"github.com/theappfoundryco/catalyst/internal/run"
	"github.com/theappfoundryco/catalyst/internal/session"
	"github.com/theappfoundryco/catalyst/internal/shellpath"
	"github.com/theappfoundryco/catalyst/internal/state"
	"github.com/theappfoundryco/catalyst/internal/ui"
)

func testApp(t *testing.T, goos string) (*App, *bytes.Buffer) {
	t.Helper()
	home, _ := filepath.EvalSymlinks(t.TempDir())
	var b bytes.Buffer
	e := host.ForTest(home, goos, run.Real{})
	e.Look = exec.LookPath
	s := state.New(home, nil)
	return &App{U: ui.Plain(&b, 100), E: e, Store: s, Journal: journal.New(s.Dir)}, &b
}

func put(t *testing.T, path, text string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func past(root string) {
	long := time.Now().Add(-200 * 24 * time.Hour)
	filepath.Walk(root, func(p string, _ os.FileInfo, _ error) error {
		os.Chtimes(p, long, long)
		return nil
	})
}

func TestParseAge(t *testing.T) {
	for in, want := range map[string]time.Duration{"14d": 14 * 24 * time.Hour, "2w": 14 * 24 * time.Hour, "48h": 48 * time.Hour, "0": 0, "1m": 30 * 24 * time.Hour} {
		got, err := ParseAge(in)
		if err != nil || got != want {
			t.Errorf("%s: %v %v", in, got, err)
		}
	}
	if _, err := ParseAge("soon"); err == nil {
		t.Error("should refuse")
	}
}

func TestParseSize(t *testing.T) {
	for in, want := range map[string]int64{"10MB": 10_000_000, "1gb": 1_000_000_000, "0B": 0} {
		got, err := ParseSize(in)
		if err != nil || got != want {
			t.Errorf("%s: %v %v", in, got, err)
		}
	}
	if _, err := ParseSize("big"); err == nil {
		t.Error("should refuse")
	}
}

func TestNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{{"v0.2.0", "0.1.0", true}, {"v0.1.0", "0.1.0", false}, {"v0.1.0", "0.2.0", false}, {"v0.1.10", "0.1.9", true}, {"v0.1.0", "0.1.0-dev", true}, {"v1.0.0", "0.9.9", true}}
	for _, c := range cases {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

func TestVerifySumRefusesWhatItCannotCheck(t *testing.T) {
	data := []byte("hello")
	good := "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
	if err := VerifySum(data, "a.tar.gz", good+"  a.tar.gz\n"); err != nil {
		t.Fatal(err)
	}
	if err := VerifySum(data, "a.tar.gz", strings.Repeat("0", 64)+"  a.tar.gz\n"); err == nil {
		t.Fatal("accepted a bad checksum")
	}
	if err := VerifySum(data, "a.tar.gz", good+"  other.tar.gz\n"); err == nil {
		t.Fatal("accepted a missing line")
	}
}

func TestTrendWords(t *testing.T) {
	now := time.Date(2026, 3, 12, 9, 0, 0, 0, time.Local) // a Thursday
	if got := trendWords(3, now.AddDate(0, 0, -2), now); got != "up 3 since Tuesday" {
		t.Error(got)
	}
	if got := trendWords(-4, now.AddDate(0, 0, -20), now); got != "down 4 since Feb 20" {
		t.Error(got)
	}
	if got := trendWords(0, now.AddDate(0, 0, -1), now); got != "same as Wednesday" {
		t.Error(got)
	}
}

func TestUnknownCommandIsAUsageError(t *testing.T) {
	a, b := testApp(t, "linux")
	if code := a.dispatch([]string{"bogus"}); code != ExitUsage {
		t.Fatal(code)
	}
	if !strings.Contains(b.String(), "bogus") {
		t.Fatal(b.String())
	}
}

func TestDocsListEveryCommandInHelp(t *testing.T) {
	a, b := testApp(t, "linux")
	cmdHelp(a, nil)
	for _, c := range commands() {
		if !strings.Contains(b.String(), c.Name) {
			t.Errorf("%s missing from help", c.Name)
		}
	}
}

func project(t *testing.T, a *App, name string) string {
	t.Helper()
	dir := a.E.Path("Developer", name)
	put(t, filepath.Join(dir, "package.json"), "{}")
	put(t, filepath.Join(dir, "node_modules", "dep", "index.js"), "module.exports = 1\n")
	put(t, filepath.Join(dir, "__pycache__", "a.pyc"), "x")
	past(dir)
	return dir
}

// The full round trip a person takes: sweep, then undo, with real files and the real Trash folders.
func TestSweepThenUndoPutsEverythingBack(t *testing.T) {
	a, b := testApp(t, "linux")
	dir := project(t, a, "app")
	root := a.E.Path("Developer")
	if code := a.dispatch([]string{"sweep", root, "--min-size", "0B", "--all", "--yes"}); code != ExitOK {
		t.Fatalf("%d\n%s", code, b.String())
	}
	if host.Exists(filepath.Join(dir, "node_modules")) || host.Exists(filepath.Join(dir, "__pycache__")) {
		t.Fatalf("not moved\n%s", b.String())
	}
	if !host.Exists(filepath.Join(dir, "package.json")) {
		t.Fatal("source was touched")
	}
	if !host.Exists(a.E.Path(".local/share/Trash/files/node_modules/dep/index.js")) {
		t.Fatal("not in the Trash")
	}
	b.Reset()
	if code := a.dispatch([]string{"undo", "--yes"}); code != ExitOK {
		t.Fatalf("%d\n%s", code, b.String())
	}
	if !host.Exists(filepath.Join(dir, "node_modules/dep/index.js")) || !host.Exists(filepath.Join(dir, "__pycache__/a.pyc")) {
		t.Fatalf("not restored\n%s", b.String())
	}
	b.Reset()
	a.dispatch([]string{"undo", "--yes"})
	if !strings.Contains(b.String(), "Nothing to undo") {
		t.Fatal(b.String())
	}
	b.Reset()
	a.dispatch([]string{"log"})
	if !strings.Contains(b.String(), "Node packages in app") {
		t.Fatal(b.String())
	}
}

func TestYesOnlyTakesWhatRebuildsItself(t *testing.T) {
	a, b := testApp(t, "linux")
	dir := project(t, a, "app")
	if code := a.dispatch([]string{"sweep", a.E.Path("Developer"), "--min-size", "0B", "--yes"}); code != ExitOK {
		t.Fatalf("%d\n%s", code, b.String())
	}
	if !host.Exists(filepath.Join(dir, "node_modules")) {
		t.Fatal("--yes took something that needs a reinstall")
	}
	if host.Exists(filepath.Join(dir, "__pycache__")) {
		t.Fatal("--yes should take what rebuilds itself")
	}
}

func TestDryRunMovesNothing(t *testing.T) {
	a, b := testApp(t, "linux")
	dir := project(t, a, "app")
	if code := a.dispatch([]string{"sweep", a.E.Path("Developer"), "--min-size", "0B", "--all", "--yes", "--dry-run"}); code != ExitOK {
		t.Fatal(code)
	}
	if !host.Exists(filepath.Join(dir, "node_modules")) || !strings.Contains(b.String(), "nothing was moved") {
		t.Fatal(b.String())
	}
}

// A folder in a cloned repository can be named to retitle the terminal or break the screen. Its row is shown escaped,
// on one line, and still swept and put back like any other.
func TestSweepShowsHostileNamesEscaped(t *testing.T) {
	a, b := testApp(t, "linux")
	project(t, a, "new\nline")
	project(t, a, "x\x1b]0;PWNED\x07")
	if code := a.dispatch([]string{"sweep", a.E.Path("Developer"), "--min-size", "0B", "--all", "--yes"}); code != ExitOK {
		t.Fatal(code)
	}
	out := b.String()
	if strings.Contains(out, "\x1b]") || strings.Contains(out, "\x07") || strings.Contains(out, "new\nline") {
		t.Fatalf("a control character reached the output: %q", out)
	}
	if !strings.Contains(out, `new\nline`) || !strings.Contains(out, `x\x1b]0;PWNED\x07`) {
		t.Fatalf("the names should still be recognisable: %q", out)
	}
	b.Reset()
	a.dispatch([]string{"undo", "--yes"})
	if !host.Exists(a.E.Path("Developer", "new\nline", "node_modules")) {
		t.Fatalf("undo did not put it back: %q", b.String())
	}
}

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{
		"  Sam  ":             "Sam",
		"Sam\x1b]0;PWNED\x07": "Sam]0;PWNED",
		"Zoë":                 "Zoë",
		"😀😀😀😀😀😀😀😀😀😀😀😀😀😀😀😀😀😀😀😀😀😀😀😀😀😀": "😀😀😀😀😀😀😀😀😀😀😀😀😀😀😀😀😀😀😀😀😀😀😀😀",
	} {
		if got := cleanName(in); got != want || !utf8.ValidString(got) {
			t.Errorf("cleanName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNoPersonNoYesChangesNothing(t *testing.T) {
	a, _ := testApp(t, "linux")
	dir := project(t, a, "app")
	if code := a.dispatch([]string{"sweep", a.E.Path("Developer"), "--min-size", "0B", "--all"}); code != ExitOK {
		t.Fatal(code)
	}
	if !host.Exists(filepath.Join(dir, "node_modules")) {
		t.Fatal("moved without being asked")
	}
}

func TestSweepJSONIsValid(t *testing.T) {
	a, b := testApp(t, "linux")
	project(t, a, "app")
	if code := a.dispatch([]string{"sweep", a.E.Path("Developer"), "--min-size", "0B", "--json"}); code != ExitOK {
		t.Fatal(code)
	}
	var r struct {
		Items []struct{ Path string } `json:"items"`
	}
	if err := json.Unmarshal(b.Bytes(), &r); err != nil || len(r.Items) != 2 {
		t.Fatalf("%v\n%s", err, b.String())
	}
}

func TestBadFlagsAreUsageErrors(t *testing.T) {
	a, _ := testApp(t, "linux")
	for _, args := range [][]string{{"sweep", "--older-than", "soon"}, {"sweep", "/no/such/folder"}, {"doctor", "--nope"}, {"ports", "kill", "abc"}, {"config", "set", "x", "y"}} {
		if code := a.dispatch(args); code != ExitUsage {
			t.Errorf("%v: %d", args, code)
		}
	}
}

func TestChmodFixIsUndoable(t *testing.T) {
	a, _ := testApp(t, "linux")
	p := a.E.Path(".ssh")
	os.MkdirAll(p, 0o755)
	os.Chmod(p, 0o755)
	f := doctor.Fix{Kind: doctor.FixChmod, Title: "x", Path: p, Mode: 0o700}
	if err := a.applyFix(f, "1"); err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(p)
	if st.Mode().Perm() != 0o700 {
		t.Fatal(st.Mode())
	}
	a.U.Yes = true
	if code := a.dispatch([]string{"undo"}); code != ExitOK {
		t.Fatal(code)
	}
	st, _ = os.Stat(p)
	if st.Mode().Perm() != 0o755 {
		t.Fatal(st.Mode())
	}
}

func TestAFailedRunFixIsReported(t *testing.T) {
	a, _ := testApp(t, "linux")
	f := doctor.Fix{Kind: doctor.FixRun, Title: "x", Command: []string{"sh", "-c", "echo nope >&2; exit 2"}}
	err := a.applyFix(f, "1")
	if err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatal(err)
	}
	if len(a.Journal.All()) != 0 {
		t.Fatal("a failure must not read as a change")
	}
}

func TestManualFixesNeverRun(t *testing.T) {
	a, _ := testApp(t, "linux")
	f := doctor.Fix{Kind: doctor.FixManual, Command: []string{"sh", "-c", "touch " + a.E.Path("ran")}}
	if err := a.applyFix(f, "1"); err == nil {
		t.Fatal("no error")
	}
	if host.Exists(a.E.Path("ran")) {
		t.Fatal("ran it")
	}
}

func TestLegacyTakesOnlyTheLinesThatJustLoadTheOldFile(t *testing.T) {
	a, out := testApp(t, "darwin")
	a.U.Yes = true
	rc := a.E.Path(".zshrc")
	text := "export A=1\n[[ -f ~/.zshrc_catalyst ]] && source ~/.zshrc_catalyst\n. \"$HOME/.zshrc_catalyst\"\n}source ~/.zshrc_catalyst\nsource ~/.zshrc_catalyst; export B=2\nalias b=c\n"
	put(t, rc, text)
	cmdLegacy(a, nil)
	got, _ := os.ReadFile(rc)
	want := "export A=1\n}source ~/.zshrc_catalyst\nsource ~/.zshrc_catalyst; export B=2\nalias b=c\n"
	if string(got) != want {
		t.Fatalf("%q", got)
	}
	for _, n := range []string{"Line 4 of ~/.zshrc", "Line 5 of ~/.zshrc"} {
		if !strings.Contains(out.String(), n) {
			t.Fatalf("did not point at %s: %s", n, out.String())
		}
	}
	cmdUndo(a, []string{"--yes"})
	if back, _ := os.ReadFile(rc); string(back) != text {
		t.Fatalf("undo left %q", back)
	}
}

// shellCheck answers "SHELL -n FILE" with the real bash's verdict on FILE, so the careful edit can be tested against a
// real parser whatever shell the file is for. Alpine and Void ship without bash: tests that need its verdict call needBash.
type shellCheck struct{ run.Runner }

func (s shellCheck) Run(t time.Duration, name string, args ...string) run.Result {
	if len(args) == 2 && args[0] == "-n" {
		return run.Real{}.Run(t, "bash", "-n", args[1])
	}
	return s.Runner.Run(t, name, args...)
}

// needBash skips a test that depends on bash judging a file. Without bash nothing can judge it, and the edit then says
// so instead of refusing, which other tests cover.
func needBash(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is not installed here, so no shell can say whether the file parses")
	}
}

func carefulApp(t *testing.T) (*App, *bytes.Buffer) {
	a, out := testApp(t, "linux")
	a.E.Run = shellCheck{run.Real{}}
	a.E.Look = func(n string) (string, error) { return "/bin/" + n, nil }
	a.U.Yes = true
	return a, out
}

func TestCarefulEditNeverBreaksAFileTheShellAccepted(t *testing.T) {
	needBash(t)
	a, out := carefulApp(t)
	rc := a.E.Path(".bashrc")
	text := "greet() {\n  echo hi\n}\n"
	put(t, rc, text)
	if a.editStartup(startupEdit{Path: rc, Title: "t", Change: func(l []string) []string { return append(l[:2], "", "x=1") }, Mends: true}) {
		t.Fatal("wrote a change that breaks the file")
	}
	if b, _ := os.ReadFile(rc); string(b) != text || !strings.Contains(out.String(), "would leave ~/.bashrc with a syntax error") {
		t.Fatalf("%q\n%s", b, out.String())
	}
	if len(a.Journal.LastUndoable()) != 0 {
		t.Fatal("recorded a change that never happened")
	}
}

func TestPathAddRefusesAFileTheShellAlreadyRejects(t *testing.T) {
	needBash(t)
	for _, text := range []string{
		"greet() {\n  echo hi\n}export PATH=\"$HOME/go/bin:$PATH\"\n", // the one from a real machine
		"greet() {\n  echo hi\n",                                 // never closed
		"export PATH=\"$HOME/go/bin:$PATH\nalias ll=\"ls -l\"\n", // a quote never closed
	} {
		a, out := carefulApp(t)
		a.E.Shell = ""
		rc := a.E.Path(".bashrc")
		put(t, rc, text)
		if a.editStartup(startupEdit{Path: rc, Title: "add", Change: func(l []string) []string { return shellpath.AddLines(l, false) }, Create: true}) {
			t.Fatalf("added a line after a syntax error in %q", text)
		}
		if b, _ := os.ReadFile(rc); string(b) != text {
			t.Fatalf("changed %q", b)
		}
		if !strings.Contains(out.String(), "already has a syntax error, so a line added to it would never run") || !strings.Contains(out.String(), "catalyst doctor --only shell.syntax --fix") {
			t.Fatal(out.String())
		}
	}
}

func TestCarefulEditStopsAtFoldersLinksToNothingAndFilesItCannotWrite(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can write anything")
	}
	add := func(l []string) []string { return shellpath.AddLines(l, false) }
	cases := map[string]func(a *App, rc string){
		"is a folder, not a file":   func(a *App, rc string) { os.MkdirAll(rc, 0o755) },
		"which is not there":        func(a *App, rc string) { os.Symlink(filepath.Join(a.E.Home, "gone", "bashrc"), rc) },
		"cannot be changed by you":  func(a *App, rc string) { put(t, rc, "alias a=b\n"); os.Chmod(rc, 0o444) },
		"does not look like a text": func(a *App, rc string) { put(t, rc, "\x00\x01binary") },
	}
	for want, plant := range cases {
		a, out := carefulApp(t)
		rc := a.E.Path(".bashrc")
		plant(a, rc)
		if a.editStartup(startupEdit{Path: rc, Title: "add", Change: add, Create: true}) || !strings.Contains(out.String(), want) {
			t.Errorf("%s: %s", want, out.String())
		}
	}
	// A link into a dotfiles folder is followed, and the link itself stays a link.
	a, _ := carefulApp(t)
	real := filepath.Join(a.E.Home, "dotfiles", "bashrc")
	put(t, real, "alias a=b\n")
	rc := a.E.Path(".bashrc")
	os.Symlink(real, rc)
	if !a.editStartup(startupEdit{Path: rc, Title: "add", Change: add}) {
		t.Fatal("did not follow the link")
	}
	if st, _ := os.Lstat(rc); st.Mode()&os.ModeSymlink == 0 {
		t.Fatal("replaced the link with a file")
	}
	if b, _ := os.ReadFile(real); !strings.Contains(string(b), shellpath.Mark) {
		t.Fatalf("%q", b)
	}
}

func TestDryRunShowsTheChangeAndWritesNothing(t *testing.T) {
	needBash(t)
	a, out := carefulApp(t)
	rc := a.E.Path(".bashrc")
	put(t, rc, "alias a=b\n")
	if a.editStartup(startupEdit{Path: rc, Title: "Add the line", Change: func(l []string) []string { return shellpath.AddLines(l, false) }, DryRun: true}) {
		t.Fatal("reported a change")
	}
	if b, _ := os.ReadFile(rc); string(b) != "alias a=b\n" {
		t.Fatalf("wrote %q", b)
	}
	for _, want := range []string{"+ " + shellpath.Line, "Dry run: nothing was written. bash reads the result without complaint."} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in %s", want, out.String())
		}
	}
}

// Undo must not throw away what someone wrote after Catalyst's edit without saying so.
func TestUndoLeavesAFileChangedSinceUnlessAsked(t *testing.T) {
	a, out := carefulApp(t)
	rc := a.E.Path(".bashrc")
	put(t, rc, "alias a=b\n")
	if !a.editStartup(startupEdit{Path: rc, Title: "add", Change: func(l []string) []string { return shellpath.AddLines(l, false) }}) {
		t.Fatal(out.String())
	}
	b, _ := os.ReadFile(rc)
	later := string(b) + "alias mine=yes\n"
	put(t, rc, later)
	cmdUndo(a, []string{"--yes"})
	if now, _ := os.ReadFile(rc); string(now) != later {
		t.Fatalf("undo threw away the later edit: %q", now)
	}
	if !strings.Contains(out.String(), "was changed again after Catalyst edited it") || !strings.Contains(out.String(), "The copy from before is at") {
		t.Fatal(out.String())
	}
	if len(a.Journal.LastUndoable()) != 1 {
		t.Fatal("the change is no longer offered for undo")
	}
}

// Two fixes to one file in one run are undone together, newest first, with no warning that the file changed since.
func TestDoctorFixesToOneFileUndoTogether(t *testing.T) {
	a, out := carefulApp(t)
	rc := a.E.Path(".bashrc")
	orig := "greet() {\n  echo hi\n\n}export PATH=\"$HOME/go/bin:$PATH\""
	put(t, rc, orig)
	f1 := doctor.Fix{Kind: doctor.FixEdit, Title: "glued", Path: rc, Slip: rcfile.GluedClose, Line: 4}
	f2 := doctor.Fix{Kind: doctor.FixEdit, Title: "newline", Path: rc, Slip: rcfile.NoNewline, Line: 4}
	batch := journal.NewBatch(a.E.Now())
	for _, f := range []doctor.Fix{f1, f2} {
		if err := a.applyFix(f, batch); err != nil {
			t.Fatal(err, out.String())
		}
	}
	if b, _ := os.ReadFile(rc); string(b) != "greet() {\n  echo hi\n\n}\nexport PATH=\"$HOME/go/bin:$PATH\"\n" {
		t.Fatalf("%q", b)
	}
	out.Reset()
	cmdUndo(a, []string{"--yes"})
	if b, _ := os.ReadFile(rc); string(b) != orig || strings.Contains(out.String(), "changed again") {
		t.Fatalf("%q\n%s", b, out.String())
	}
}

func TestPathRemoveKeepsALineChangedByHandAndSaysSo(t *testing.T) {
	a, out := carefulApp(t)
	rc := a.E.Path(".bashrc")
	mine := `export PATH="$HOME/.local/bin:$HOME/go/bin:$PATH"`
	put(t, rc, shellpath.Mark+"\n"+mine+"\n")
	if !a.removePathLines() {
		t.Fatal(out.String())
	}
	if b, _ := os.ReadFile(rc); string(b) != mine+"\n" || !strings.Contains(out.String(), "changed by hand, so it stays") {
		t.Fatalf("%q\n%s", b, out.String())
	}
}

// With no prompt left, a command missing from the list would be out of reach for anyone in the session.
func TestEveryCommandIsReachableFromTheList(t *testing.T) {
	a, _ := testApp(t, "linux")
	reach := map[string]bool{}
	var walk func(items []session.Item)
	walk = func(items []session.Item) {
		for _, it := range items {
			if len(it.Name) > 10 {
				t.Errorf("%q is wider than the name column", it.Name)
			}
			if it.Sub != nil {
				walk(it.Sub)
			} else {
				reach[it.Args[0]] = true
			}
		}
	}
	walk(homeAll(a))
	// legacy appears only where the old app left something. why takes a name and completion writes a script, and anything
	// with arguments belongs in the shell (why is a key on PATH's hidden tools instead).
	skip := map[string]bool{"help": true, "version": true, "legacy": true, "setup": true, "why": true, "completion": true}
	for _, c := range commands() {
		if !skip[c.Name] && !reach[c.Name] {
			t.Errorf("%s is not on the list", c.Name)
		}
	}
}

func TestOldAppRowOnlyWhenItLeftSomething(t *testing.T) {
	a, _ := testApp(t, "darwin")
	row := func() bool {
		for _, it := range homeAll(a) {
			if it.Args[0] == "legacy" {
				return true
			}
		}
		return false
	}
	if _, err := os.Lstat("/Applications/Catalyst.app"); err == nil {
		t.Skip("this Mac still has the old app")
	}
	if row() {
		t.Fatal("offered a cleanup with nothing to clean")
	}
	put(t, a.E.Path(legacySource), "x")
	if !row() {
		t.Fatal("hid the cleanup")
	}
}

// A red bar and "All systems nominal" on one card is how people stop believing a tool.
func TestStatusOnlyCheersWhenEverythingIsGreen(t *testing.T) {
	if p, clear := statusVerdict(100, 76, 68, true, true, 0); clear || len(p) != 1 || !strings.Contains(p[0], "CPU") {
		t.Fatal(p, clear)
	}
	if p, clear := statusVerdict(10, 95, 95, true, true, 0); clear || len(p) != 2 {
		t.Fatal(p, clear)
	}
	if p, clear := statusVerdict(10, 76, 20, true, true, 0); clear || len(p) != 0 { // yellow memory is normal on a Mac: no alarm, no cheer
		t.Fatal(p, clear)
	}
	if p, clear := statusVerdict(10, 20, 20, true, true, 0); !clear || len(p) != 0 {
		t.Fatal(p, clear)
	}
	if _, clear := statusVerdict(10, 99, 99, false, false, 0); !clear { // what could not be read does not count against it
		t.Fatal(clear)
	}
	if p, clear := statusVerdict(10, 20, 20, true, true, 6<<30); clear || len(p) != 1 || !strings.Contains(p[0], "swap") {
		t.Fatal(p, clear)
	}
}

func TestHeaderFollowsWhatJustHappened(t *testing.T) {
	a, _ := testApp(t, "linux")
	if h := a.header(); h.Mood != kit.Idle || !strings.Contains(strings.Join(h.Lines, " "), "Welcome. Have a look around.") {
		t.Fatal(h)
	}
	a.reaction = reaction{kit.Happy, "Moved 2 folders"}
	h := a.header()
	if h.Mood != kit.Happy || h.Lines[len(h.Lines)-1] != "Moved 2 folders" {
		t.Fatal(h)
	}
	if len(h.Lines) > 5 {
		t.Fatalf("%d lines beside Kit", len(h.Lines))
	}
	a.Store.Record(state.Health{Date: time.Now(), Score: 70, Issues: 3})
	if h := a.header(); len(h.Lines) > 5 || h.Lines[len(h.Lines)-1] != "Moved 2 folders" {
		t.Fatal(h)
	}
}

// The hat goes on and off by the date alone, with and without a checkup on record.
func TestKitDressesForWinter(t *testing.T) {
	a, _ := testApp(t, "darwin")
	for i := 0; i < 2; i++ {
		for month, want := range map[time.Month]bool{time.November: false, time.December: true, time.February: true, time.March: false} {
			a.E.Now = func() time.Time { return time.Date(2026, month, 10, 9, 0, 0, 0, time.Local) }
			if got := a.header().Winter; got != want {
				t.Errorf("%s: hat is %v", month, got)
			}
		}
		a.Store.Record(state.Health{Date: time.Now(), Score: 100})
	}
}

func TestNoCommandDrawsKit(t *testing.T) {
	a, out := testApp(t, "linux")
	a.U.Mascot = true
	cmdHelp(a, nil)
	cmdStatus(a, nil)
	if strings.ContainsAny(out.String(), "▀▄") {
		t.Fatal(out.String())
	}
}

func undoRow(a *App) session.Item {
	for _, it := range homeAll(a) {
		if it.Name == "Undo" {
			return it
		}
	}
	return session.Item{}
}

// Undo is dimmed and skipped with nothing to reverse, and otherwise says what it would reverse.
func TestUndoRowSaysWhatItWouldReverse(t *testing.T) {
	a, _ := testApp(t, "linux")
	if r := undoRow(a); !r.Disabled || r.Detail != "" {
		t.Fatal(r)
	}
	now := time.Date(2026, 11, 7, 14, 7, 0, 0, time.Local)
	a.E.Now = func() time.Time { return now }
	batch := journal.NewBatch(now)
	for _, name := range []string{"one", "two"} {
		dir := filepath.Join(a.E.Home, ".Trash", name)
		os.MkdirAll(dir, 0o755)
		a.Journal.Add(journal.Entry{Time: now, Batch: batch, Kind: journal.KindTrash, Title: name, From: "/x/" + name, To: dir})
	}
	r := undoRow(a)
	if r.Disabled || r.Detail != "Moved 2 folders to the Trash, today 2:07 PM" {
		t.Fatalf("%+v", r)
	}
	a.Journal.Add(journal.Entry{Time: now, Batch: batch, Kind: journal.KindUndo, Title: "Undone"})
	if r := undoRow(a); !r.Disabled || r.Detail != "" {
		t.Fatalf("still offered after it was undone: %+v", r)
	}
}

func TestWhenSaid(t *testing.T) {
	now := time.Date(2026, 11, 7, 9, 0, 0, 0, time.Local)
	for in, want := range map[time.Time]string{
		now.Add(-time.Hour):      "today 8:00 AM",
		now.Add(-12 * time.Hour): "yesterday 9:00 PM",
		now.Add(-72 * time.Hour): "Nov 4, 9:00 AM",
	} {
		if got := whenSaid(in, now); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestOnlyOwnNonSystemPortsCanBeStopped(t *testing.T) {
	a, _ := testApp(t, "linux")
	cases := []struct {
		l    host.Listener
		want bool
	}{
		{host.Listener{Port: 3000, PID: 4242, Command: "node"}, true},
		{host.Listener{Port: 53, PID: 0, Command: ""}, false}, // another user's: no process number to signal
		{host.Listener{Port: 5000, PID: 88, Command: "ControlCenter"}, false},
		{host.Listener{Port: 9, PID: os.Getpid(), Command: "catalyst"}, false},
	}
	for _, c := range cases {
		if got := a.canStop(c.l); got != c.want {
			t.Errorf("%+v: got %v", c.l, got)
		}
	}
	if !wide(host.Listener{Address: "*"}) || !wide(host.Listener{Address: "0.0.0.0"}) || wide(host.Listener{Address: "127.0.0.1"}) {
		t.Fatal("wide")
	}
}

func TestGreetingFollowsTheClock(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 11, 7, h, 0, 0, 0, time.Local) }
	for h, want := range map[int]string{8: "Good morning, Alex", 14: "Good afternoon, Alex", 20: "Good evening, Alex", 2: "Up late, Alex?"} {
		if got := greeting("Alex", at(h)); got != want {
			t.Errorf("%d: %q", h, got)
		}
	}
	if got := greeting("", at(8)); got != "Good morning" {
		t.Fatal(got)
	}
}

func TestSayingNoToAHelperIsRemembered(t *testing.T) {
	a, _ := testApp(t, "linux")
	a.decline("smartmontools")
	a.decline("smartmontools")
	c := a.Store.LoadConfig()
	if !c.Declined("smartmontools") || len(c.NoHelpers) != 1 {
		t.Fatalf("%+v", c)
	}
}

func TestSSHHostsUsingAKey(t *testing.T) {
	home := t.TempDir()
	cfg := filepath.Join(home, ".ssh", "config")
	put(t, cfg, "Host github.com\n  IdentityFile ~/.ssh/id_work\nHost box\n  IdentityFile \"~/.ssh/id_home\"\n")
	k := host.SSHKey{Private: filepath.Join(home, ".ssh", "id_work"), Public: filepath.Join(home, ".ssh", "id_work.pub")}
	if got := sshHosts(cfg, home, k); len(got) != 1 || got[0] != "github.com" {
		t.Fatal(got)
	}
}

func TestEveryRowOnPortsHasKeysAndProtectedOnesCannotStop(t *testing.T) {
	a, _ := testApp(t, "linux")
	a.inSession = true
	a.U.Marks = true
	a.E.Run = &run.Fake{Replies: map[string]run.Result{
		"ss -tlnpH": {Stdout: `LISTEN 0 128 127.0.0.1:3000 0.0.0.0:* users:(("node",pid=4242,fd=20))
LISTEN 0 128 0.0.0.0:22 0.0.0.0:* users:(("sshd",pid=1,fd=3))`},
	}}
	cmdPorts(a, nil)
	if len(a.outcome.Rows) != 2 || !a.outcome.Refresh {
		t.Fatalf("%+v", a.outcome)
	}
	stops := func(r session.Row) bool {
		for _, k := range r.Keys {
			if k.Key == "s" {
				return true
			}
		}
		return false
	}
	if !stops(a.outcome.Rows[1]) || stops(a.outcome.Rows[0]) { // sorted by port: 22 is sshd, 3000 is node
		t.Fatalf("%+v", a.outcome.Rows)
	}
}

func TestPortsNamesHiddenProgramsOnceAndKeepsColumnsInLine(t *testing.T) {
	a, out := testApp(t, "linux")
	a.E.Look = func(string) (string, error) { return "/usr/bin/ss", nil }
	a.E.Run = &run.Fake{Replies: map[string]run.Result{
		"ss -tlnpH": {Stdout: `LISTEN 0 4096 0.0.0.0:22 0.0.0.0:*
LISTEN 0 4096 127.0.0.1:631 0.0.0.0:*
LISTEN 0 128 127.0.0.1:3000 0.0.0.0:* users:(("node",pid=4242,fd=20))
LISTEN 0 128 127.0.0.1:7781 0.0.0.0:* users:(("a-program-with-a-very-long-name",pid=4243,fd=3))`},
	}}
	cmdPorts(a, nil)
	got := out.String()
	if strings.Contains(got, "another user's") || strings.Count(got, "hidden") != 3 { // two rows and the note
		t.Fatal(got)
	}
	if !strings.Contains(got, "2 programs are hidden") || !strings.Contains(got, "sudo ss -tlnp") {
		t.Fatal(got)
	}
	at := -1
	for _, line := range strings.Split(got, "\n") {
		i := strings.Index(line, "●")
		if i < 0 || !strings.Contains(line, "this machine only") && !strings.Contains(line, "your whole network") {
			continue
		}
		if col := ui.Visible(line[:i]); at < 0 {
			at = col
		} else if col != at {
			t.Fatalf("the reach column moved from %d to %d:\n%s", at, col, got)
		}
	}
	if at < 0 {
		t.Fatal(got)
	}
	out.Reset()
	a.portDetails(host.Listener{Port: 631, Address: "127.0.0.1"})
	if got := out.String(); !strings.Contains(got, "hidden, because root or another user runs it") || strings.Contains(got, "unknown") {
		t.Fatal(got)
	}
}

func TestStartupFileEditIsShownKeptAndUndone(t *testing.T) {
	a, out := testApp(t, "darwin")
	a.U.Yes = true
	rc := filepath.Join(a.E.Home, ".zshrc_catalyst")
	before := "alias ll='ls -l'\n# CATALYST_BEGIN path-order\nexport PATH=\"/usr/bin:/bin:/opt/homebrew/bin\"\n# CATALYST_END path-order\nalias gs='git status'\n"
	put(t, rc, before)
	if !a.editStartup(startupEdit{Path: rc, Title: "Remove the old app's PATH block", Change: dropBlock("# CATALYST_BEGIN path-order", "# CATALYST_END path-order"), Ask: true, Mends: true}) {
		t.Fatal(out.String())
	}
	b, _ := os.ReadFile(rc)
	if strings.Contains(string(b), "PATH") || !strings.Contains(string(b), "alias gs") {
		t.Fatalf("after: %q", b)
	}
	if !strings.Contains(out.String(), "- export PATH") {
		t.Fatalf("the change was not shown first: %s", out.String())
	}
	if last := a.Journal.LastUndoable(); len(last) != 1 || !strings.Contains(a.lastChange(last), "Edited ~/.zshrc_catalyst") {
		t.Fatalf("%+v", last)
	}
	cmdUndo(a, []string{"--yes"})
	if b, _ := os.ReadFile(rc); string(b) != before {
		t.Fatalf("undo left %q", b)
	}
}

func TestDropBlockWithoutItsEndRemovesNothing(t *testing.T) {
	drop := dropBlock("# BEGIN", "# END")
	lines := []string{"a", "# BEGIN", "x", "b", "c"}
	if got := drop(append([]string{}, lines...)); strings.Join(got, "|") != strings.Join(lines, "|") {
		t.Fatalf("took %v", got)
	}
	if got := drop([]string{"a", "# BEGIN", "x", "# END", "b", "# BEGIN", "y", "# END"}); strings.Join(got, "|") != "a|b" {
		t.Fatal(got)
	}
}

// A count is never left on its own: the report names the first few, says how to see every one, and the finding's own
// screen lists them all, with the tool's own command to look for yourself.
func TestFindingsNameWhatTheyCount(t *testing.T) {
	a, out := testApp(t, "linux")
	r := doctor.Note("5 stopped Docker containers are still taking up space").
		List("web-1 (nginx:alpine), stopped 3 weeks ago", "db (postgres:16), stopped 2 days ago", "c", "d", "e").
		See("docker ps -a --filter status=exited")
	r.Check = "machine.docker"
	a.printResult(r, false, 0, false)
	got := out.String()
	for _, want := range []string{"· web-1 (nginx:alpine), stopped 3 weeks ago", "· c", "and 2 more. Every one: catalyst doctor --only machine.docker -v", "See them yourself: docker ps -a --filter status=exited"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "· e") {
		t.Fatal("listed more than the first few")
	}
	out.Reset()
	a.printResult(r, true, 0, false)
	if !strings.Contains(out.String(), "· e") || strings.Contains(out.String(), "more") {
		t.Fatal("-v should list every one:", out.String())
	}
	// Four is shown whole: "and 1 more" would take the room of the one it hides.
	out.Reset()
	r.Items = r.Items[:4]
	a.printResult(r, false, 0, false)
	if !strings.Contains(out.String(), "· d") || strings.Contains(out.String(), "more") {
		t.Fatal(out.String())
	}
	out.Reset()
	a.showGuide(r)
	if !strings.Contains(out.String(), "WHICH ONES") || !strings.Contains(out.String(), "db (postgres:16)") {
		t.Fatal(out.String())
	}
}

func TestReplaceLineOnlyWhenItStillReadsTheSame(t *testing.T) {
	lines := []string{"a", "export JAVA_HOME=/gone", "b"}
	got := replaceLine(2, "export JAVA_HOME=/gone", "# off")(append([]string{}, lines...))
	if got[1] != "# off" {
		t.Fatal(got)
	}
	got = replaceLine(2, "something else", "# off")(append([]string{}, lines...))
	if got[1] != "export JAVA_HOME=/gone" {
		t.Fatal("changed a line that no longer matched")
	}
}

func TestKitLinkIsAddedOnceAndNeverTakesAnotherKit(t *testing.T) {
	a, _ := testApp(t, "darwin")
	a.E.Look = func(string) (string, error) { return "", exec.ErrNotFound }
	dir := t.TempDir()
	self := filepath.Join(dir, "catalyst")
	put(t, self, "binary")
	if got := a.linkKit(self); got != kitAdded {
		t.Fatal(got)
	}
	if to, _ := os.Readlink(filepath.Join(dir, "kit")); to != "catalyst" {
		t.Fatalf("kit points at %q", to)
	}
	if got := a.linkKit(self); got != kitThere {
		t.Fatal("a second run should find it there:", got)
	}
	// Someone else's kit on the PATH is never shadowed.
	other := t.TempDir()
	put(t, filepath.Join(other, "kit"), "another tool")
	a.E.Look = func(n string) (string, error) { return filepath.Join(other, n), nil }
	dir2 := t.TempDir()
	put(t, filepath.Join(dir2, "catalyst"), "binary")
	if got := a.linkKit(filepath.Join(dir2, "catalyst")); got != kitTaken {
		t.Fatal(got)
	}
	if _, err := os.Lstat(filepath.Join(dir2, "kit")); err == nil {
		t.Fatal("made a kit that would hide another one")
	}
	// A Homebrew copy is left to Homebrew.
	if got := a.linkKit("/opt/homebrew/Cellar/catalyst/0.1.1/bin/catalyst"); got != kitNo {
		t.Fatal(got)
	}
}

func TestFlagProblemInPlainWords(t *testing.T) {
	for in, want := range map[string]string{
		"flag provided but not defined: -nope": "doctor has no option --nope.",
		"flag needs an argument: -n":           "-n needs a value.",
	} {
		if got := flagProblem("doctor", errors.New(in)); got != want {
			t.Errorf("%s: %q", in, got)
		}
	}
}

// Without a home folder every path would be relative, and history would land in whatever folder this ran in.
func TestNoHomeFolderRefusesToRun(t *testing.T) {
	a, b := testApp(t, "linux")
	a.E.Home = ""
	if code := a.dispatch([]string{"sweep", "--dry-run"}); code != ExitFailed || !strings.Contains(b.String(), "HOME is not set") {
		t.Fatalf("%d %q", code, b.String())
	}
	for _, args := range [][]string{{"version"}, {"--version"}, {"help"}, {"completion", "bash"}} {
		if code := a.dispatch(args); code != ExitOK {
			t.Errorf("%v needs no home folder, but exited %d", args, code)
		}
	}
}

// A dry run must never change anything, whatever else is asked for: --yes included, every command the same way.
func TestDryRunChangesNothingAnywhere(t *testing.T) {
	a, out := carefulApp(t) // --yes is on
	look := a.E.Look
	a.E.Look = func(n string) (string, error) {
		if n == "catalyst" {
			return "", exec.ErrNotFound
		}
		return look(n)
	}
	rc := a.E.Path(".profile") // no shell is named here, so this is the file path add writes to
	put(t, rc, "alias a=b\n")
	if code := cmdPath(a, []string{"add", "--dry-run"}); code != ExitOK {
		t.Fatal(code, out.String())
	}
	if b, _ := os.ReadFile(rc); string(b) != "alias a=b\n" || !strings.Contains(out.String(), "+ "+shellpath.Line) || !strings.Contains(out.String(), "Dry run: nothing was written.") {
		t.Fatalf("%q\n%s", b, out.String())
	}
	if a.U.DryRun = false; a.U.DryRun {
		t.Fatal()
	}
	// The flag is per command: the next one without it is real.
	out.Reset()
	if cmdPath(a, []string{"add"}); !strings.Contains(string(must(os.ReadFile(rc))), shellpath.Mark) {
		t.Fatal("a command after a dry run stayed dry:", out.String())
	}
	before := string(must(os.ReadFile(rc)))
	cmdUndo(a, []string{"--dry-run"})
	if string(must(os.ReadFile(rc))) != before || len(a.Journal.LastUndoable()) != 1 || !strings.Contains(out.String(), "(dry run: not asked, and nothing changes)") {
		t.Fatal("undo --dry-run undid it:", out.String())
	}
	cmdPath(a, []string{"remove", "--dry-run"})
	if string(must(os.ReadFile(rc))) != before {
		t.Fatal("path remove --dry-run removed the line")
	}
	cmdConfig(a, []string{"set", "animations", "off", "--dry-run"})
	if !a.Store.LoadConfig().MotionOn() {
		t.Fatal("config --dry-run saved the setting")
	}
	key := a.E.Path(".ssh", "id_ed25519")
	put(t, key, "key")
	os.Chmod(key, 0o644)
	a.U.DryRun = true
	a.applyFixes([]doctor.Result{doctor.Crit("key is readable").Chmod(key, 0o600)}, true)
	if st, _ := os.Stat(key); st.Mode().Perm() != 0o644 {
		t.Fatal("doctor --fix --dry-run changed a mode")
	}
	a.decline("smartmontools")
	if a.Store.LoadConfig().Declined("smartmontools") {
		t.Fatal("a dry run's no was remembered")
	}
}

// Taking Catalyst's PATH line out also takes ~/.local/bin off the PATH, and with it every other tool kept there.
func TestPathRemoveSaysWhatElseNewTerminalsWouldLose(t *testing.T) {
	a, out := carefulApp(t)
	a.U.Yes = false // no person to answer: the guard must hold
	bin := a.E.Path(".local", "bin")
	for _, n := range []string{"catalyst", "kit", "pipx", "poetry"} {
		put(t, filepath.Join(bin, n), "#!/bin/sh\n")
		os.Chmod(filepath.Join(bin, n), 0o755)
	}
	a.E.Entries = []string{bin, "/usr/bin"}
	rc := a.E.Path(".bashrc")
	text := "alias a=b\n\n" + shellpath.Mark + "\n" + shellpath.Line + "\n"
	put(t, rc, text)
	if got := a.lostWithoutLine(bin); strings.Join(got, ",") != "pipx,poetry" {
		t.Fatal(got)
	}
	cmdPath(a, []string{"remove"})
	if string(must(os.ReadFile(rc))) != text || !strings.Contains(out.String(), "would also stop finding 2 other commands") || !strings.Contains(out.String(), "· pipx") {
		t.Fatal("removed it without a yes:", out.String())
	}
	// Ubuntu's own ~/.profile adds the folder too, so nothing is lost.
	put(t, a.E.Path(".profile"), "if [ -d \"$HOME/.local/bin\" ] ; then\n    PATH=\"$HOME/.local/bin:$PATH\"\nfi\n")
	if got := a.lostWithoutLine(bin); len(got) != 0 {
		t.Fatal(got)
	}
}

func must(b []byte, _ error) []byte { return b }

// homeAll is every row on the home screen, tab after tab.
// homeAll is every row that can be chosen, in every tab. Home's summary lines are read, never chosen, so they are left out.
func homeAll(a *App) []session.Item {
	var out []session.Item
	for _, t := range a.homeTabs() {
		for _, it := range t.Items {
			if !it.Info {
				out = append(out, it)
			}
		}
	}
	return out
}

// A row or screen key that the result screen keeps for itself is never reached: q on Reclaim went home instead of
// quitting the app. Every key is written as a literal in a call, so reading the source finds them all.
func TestNoKeyUsesOneTheScreenKeeps(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	call := regexp.MustCompile(`(?:goTo|a\.page|copyKey|Key:)\(?\s*"([^"]*)"`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range call.FindAllStringSubmatch(string(b), -1) {
			for _, r := range session.Reserved {
				if m[1] == r {
					t.Errorf("%s: key %q is kept by every result screen, so this action can never run", f, r)
				}
			}
		}
	}
}
