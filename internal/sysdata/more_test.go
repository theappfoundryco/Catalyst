package sysdata

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/theappfoundryco/catalyst/internal/host"
	"github.com/theappfoundryco/catalyst/internal/run"
)

func TestParseMdls(t *testing.T) {
	got := ParseMdls("kMDItemCFBundleIdentifier = \"com.example.paint\"\nkMDItemLastUsedDate       = 2025-03-04 10:20:30 +0000\n")
	if len(got) != 1 || got[0].ID != "com.example.paint" || got[0].Used.Year() != 2025 {
		t.Fatalf("%+v", got)
	}
	never := ParseMdls("kMDItemCFBundleIdentifier = \"com.example.paint\"\nkMDItemLastUsedDate       = (null)\n")
	if len(never) != 1 || !never[0].Used.IsZero() {
		t.Fatalf("an app with no date must have none: %+v", never)
	}
}

func TestBrewFrees(t *testing.T) {
	if n := BrewFrees("Would remove: /x (10 files, 1MB)\n==> This operation would free approximately 1.5GB of disk space.\n"); n != 1_500_000_000 {
		t.Fatal(n)
	}
	if BrewFrees("") != 0 {
		t.Fatal("nothing to free")
	}
}

func TestContainerOwners(t *testing.T) {
	installed := []string{"com.example.chat"}
	for id, want := range map[string]bool{
		"com.example.chat":           true,
		"com.example.chat.share":     true, // its extension
		"COM.EXAMPLE.CHAT":           true,
		"com.example.chatter":        false,
		"org.example.removed.editor": false,
	} {
		if hasOwner(id, installed) != want {
			t.Errorf("%s: want %v", id, want)
		}
	}
}

func TestBusy(t *testing.T) {
	procs := []string{"/applications/xcode.app/contents/macos/xcode", "/usr/bin/java -cp x org.gradle.launcher.daemon.bootstrap.gradledaemon 8.5", "cargo build"}
	for name, want := range map[string]bool{"Xcode": true, "GradleDaemon": true, "cargo": true, "Unity": false, "car": false} {
		if busy(procs, name) != want {
			t.Errorf("%s: want %v", name, want)
		}
	}
}

func TestInstallersOnlyWhenOld(t *testing.T) {
	home := t.TempDir()
	dl := filepath.Join(home, "Downloads")
	os.MkdirAll(dl, 0o755)
	for _, n := range []string{"Old.dmg", "New.pkg", "notes.txt"} {
		os.WriteFile(filepath.Join(dl, n), []byte("x"), 0o644)
	}
	old := time.Now().Add(-30 * 24 * time.Hour)
	os.Chtimes(filepath.Join(dl, "Old.dmg"), old, old)
	os.Chtimes(filepath.Join(dl, "notes.txt"), old, old)
	e := host.ForTest(home, "darwin", &run.Fake{})
	got := installerFiles(e, fixed(1))
	if len(got) != 1 || got[0].Name != "Installer: Old.dmg" || got[0].Way != Trash {
		t.Fatalf("%+v", got)
	}
}

func TestToolCachesLockWhileBuilding(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".gradle", "caches"), 0o755)
	os.MkdirAll(filepath.Join(home, ".cargo", "registry", "cache"), 0o755)
	e := host.ForTest(home, "linux", &run.Fake{Replies: map[string]run.Result{
		"ps -axo command=": {Stdout: "/usr/bin/java org.gradle.launcher.daemon.bootstrap.GradleDaemon 8.5\n"},
	}})
	seen := map[string]Area{}
	for _, a := range moreAreas(e, fixed(1_000_000_000)) {
		seen[a.Name] = a
	}
	if a := seen["Gradle caches"]; a.Way != Locked {
		t.Errorf("gradle is building, so its cache must stay: %+v", a)
	}
	if a := seen["Cargo download cache"]; a.Way != Trash {
		t.Errorf("cargo: %+v", a)
	}
}

func TestSameMakerKeepsItsContainers(t *testing.T) {
	installed := []string{"com.example.cloud", "io.example.fs.launchservice.daemon"}
	for id, want := range map[string]bool{
		"com.example.cloud.FinderSync": true,
		"com.example.other.Extension":  true, // same maker as something installed
		"io.example.fs.fsmodule":       true, // known only from a background job's name
		"org.gone.editor":              false,
	} {
		if sameVendor(id, installed) != want {
			t.Errorf("%s: want %v", id, want)
		}
	}
}
