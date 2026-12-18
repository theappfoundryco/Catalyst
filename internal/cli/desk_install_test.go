package cli

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"

	"github.com/theappfoundryco/catalyst/internal/run"
)

type tarEntry struct {
	name string
	dir  bool
	mode int64
	body string
}

func tarGz(t *testing.T, entries ...tarEntry) []byte {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Mode: e.mode, Size: int64(len(e.body)), Typeflag: tar.TypeReg}
		if e.dir {
			h.Typeflag, h.Size = tar.TypeDir, 0
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(e.body))
	}
	tw.Close()
	gz.Close()
	return b.Bytes()
}

func kitArchive(t *testing.T, version string) []byte {
	return tarGz(t,
		tarEntry{name: "catalyst", mode: 0o755, body: "program"},
		tarEntry{name: "Catalyst Kit.app/", dir: true, mode: 0o755},
		tarEntry{name: "Catalyst Kit.app/Contents/Info.plist", mode: 0o644, body: version},
		tarEntry{name: "Catalyst Kit.app/Contents/MacOS/Catalyst Kit", mode: 0o755, body: "kit " + version},
	)
}

func deskTestApp(t *testing.T) *App {
	a, _ := testApp(t, "darwin")
	a.E.Run = &run.Fake{} // no real ps, so no real Kit is ever quit
	systemApps = filepath.Join(t.TempDir(), "Applications")
	t.Cleanup(func() { systemApps = "/Applications" })
	return a
}

func TestUpdateInstallsTheDesktopKitAndReplacesTheOldOne(t *testing.T) {
	a := deskTestApp(t)
	where, err := a.deskFromArchive(kitArchive(t, "1"))
	if err != nil || where != a.E.Path("Applications", deskName) {
		t.Fatalf("first install went to %q, %v", where, err)
	}
	if _, err := a.deskFromArchive(kitArchive(t, "2")); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(where, "Contents", "MacOS", "Catalyst Kit")
	got, _ := os.ReadFile(exe)
	st, _ := os.Stat(exe)
	if string(got) != "kit 2" || st.Mode().Perm()&0o100 == 0 {
		t.Fatalf("the new Kit should replace the old one and run: %q %v", got, st.Mode())
	}
	left, _ := filepath.Glob(filepath.Join(a.E.Path("Applications"), ".catalyst-kit-*"))
	if len(left) > 0 {
		t.Fatalf("the staging folder was left behind: %v", left)
	}
	if len(a.deskApps()) != 1 {
		t.Fatalf("there should be one Kit, found %v", a.deskApps())
	}
}

func TestUpdateReplacesAKitInTheSharedApplicationsFolder(t *testing.T) {
	a := deskTestApp(t)
	os.MkdirAll(filepath.Join(systemApps, deskName, "Contents", "MacOS"), 0o755)
	where, err := a.deskFromArchive(kitArchive(t, "2"))
	if err != nil || where != filepath.Join(systemApps, deskName) {
		t.Fatalf("Kit should be replaced where it is, went to %q, %v", where, err)
	}
	if _, err := os.Stat(a.E.Path("Applications", deskName)); err == nil {
		t.Fatal("a second copy was put in ~/Applications")
	}
}

func TestAnArchiveCannotWriteOutsideTheApp(t *testing.T) {
	dest := t.TempDir()
	_, err := untarApp(tarGz(t, tarEntry{name: "Catalyst Kit.app/../../evil", mode: 0o644, body: "x"}), dest, deskName)
	if _, serr := os.Stat(filepath.Join(filepath.Dir(dest), "evil")); serr == nil {
		t.Fatal("a file was written outside the app")
	}
	_ = err // refused or skipped are both fine, as long as nothing landed outside
	found, err := untarApp(tarGz(t, tarEntry{name: "catalyst", mode: 0o755, body: "x"}), dest, deskName)
	if found || err != nil {
		t.Fatalf("an archive with no Kit should install nothing: %v %v", found, err)
	}
}
