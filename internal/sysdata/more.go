package sysdata

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/theappfoundryco/catalyst/internal/host"
)

// moreAreas covers the places that fill disks across many kinds of machines, beyond the developer tools in Scan: other
// toolchains' download caches, files that installers and devices leave behind, apps nobody opens, what removed apps
// leave, and big libraries that belong to their own app. The same rule holds: a supported way out, or locked.
func moreAreas(e *host.Env, size Measure) []Area {
	var out []Area
	add := func(a Area, floor int64) {
		if a.Bytes >= floor || a.Count > 0 {
			out = append(out, a)
		}
	}
	at := func(p string) (string, bool) {
		if strings.HasPrefix(p, "~/") {
			p = e.Path(strings.Split(p[2:], "/")...)
		}
		return p, Exists(p)
	}
	look := func(tool string) bool { _, err := e.Look(tool); return err == nil }
	const big = 300_000_000
	procs := processes(e)

	// Toolchain download caches. Each downloads again when a build needs it.
	for _, c := range []struct {
		path, name, about, busy string
		os                      string
	}{
		{"~/.gradle/caches", "Gradle caches", "Libraries and build caches Gradle downloaded for every project.", "GradleDaemon", ""},
		{"~/.gradle/wrapper/dists", "Gradle versions", "Every Gradle version a project's wrapper has downloaded.", "GradleDaemon", ""},
		{"~/.cargo/registry/cache", "Cargo download cache", "Compressed copies of every crate Cargo downloaded.", "cargo", ""},
		{"~/.cargo/registry/src", "Cargo unpacked sources", "Unpacked crate sources Cargo builds from.", "cargo", ""},
		{"~/.cargo/git/db", "Cargo git sources", "Git dependencies Cargo cloned.", "cargo", ""},
		{"~/.m2/repository", "Maven repository", "Libraries Maven downloaded. Anything you installed into it yourself with mvn install goes too, so rebuild those.", "plexus.classworlds", ""},
		{"~/.ivy2/cache", "Ivy and sbt cache", "Libraries sbt and Ivy downloaded.", "sbt-launch", ""},
		{"~/.nuget/packages", ".NET packages", "NuGet packages .NET downloaded.", "dotnet", ""},
		{"~/Library/Developer/CoreSimulator/Caches", "Simulator caches", "Shared libraries the simulators unpack for faster starts.", "Simulator", "darwin"},
		{"~/Library/Developer/Xcode/iOS Device Logs", "Xcode device logs", "Logs Xcode copied from devices you connected.", "Xcode", "darwin"},
		{"~/Library/Developer/Xcode/Products", "Xcode products", "Builds Xcode made for testing or the App Store.", "Xcode", "darwin"},
		{"~/Library/Caches/Google/AndroidStudio", "Android Studio cache", "Indexes Android Studio rebuilds when it opens.", "Android Studio", "darwin"},
		{"~/Library/Unity/cache", "Unity cache", "Packages and assets Unity downloaded.", "Unity", "darwin"},
		{"~/.cache/JetBrains", "JetBrains caches", "Indexes the IDEs rebuild when they open.", "com.intellij", "linux"},
	} {
		if c.os != "" && c.os != e.OS {
			continue
		}
		p, ok := at(c.path)
		if !ok {
			continue
		}
		a := Area{Name: c.name, Path: p, Way: Trash, Bytes: size(p), About: c.about, Cost: "It downloads or rebuilds again when a build needs it, which takes longer that one time."}
		if busy(procs, c.busy) {
			a.Way, a.Cost = Locked, "Something that uses it is running now. Close it and look again."
		}
		add(a, big)
	}
	// Owned by a tool with its own way to prune.
	condaPkgs := []string{"~/miniconda3/pkgs", "~/anaconda3/pkgs", "~/miniforge3/pkgs", "~/mambaforge/pkgs", "~/opt/miniconda3/pkgs", "~/opt/anaconda3/pkgs"}
	for _, c := range condaPkgs {
		if p, ok := at(c); ok {
			a := Area{Name: "Conda package cache", Path: p, Way: Owner, Bytes: size(p), Command: []string{"conda", "clean", "--all"},
				About: "Package downloads and unpacked copies Conda keeps after installing.", Cost: "Removes only what no environment uses. It lists them and asks first."}
			if !look("conda") {
				a.Way, a.Command, a.Cost = Locked, nil, "conda is not on your PATH, so there is no safe way to remove it from here."
			}
			add(a, big)
			break
		}
	}
	if p, ok := at("~/.pub-cache"); ok {
		a := Area{Name: "Dart and Flutter packages", Path: p, Way: Owner, Bytes: size(p), Command: []string{"dart", "pub", "cache", "clean"},
			About: "Every package version your Dart and Flutter projects downloaded.", Cost: "They download again on the next pub get. It asks first."}
		if !look("dart") {
			a.Way, a.Command, a.Cost = Locked, nil, "dart is not on your PATH, so there is no safe way to remove it from here."
		}
		add(a, big)
	}
	if look("brew") {
		if s, ok := e.Out("brew", "cleanup", "--dry-run"); ok {
			if n := BrewFrees(s); n >= 100_000_000 {
				out = append(out, Area{Name: "Old Homebrew versions", Bytes: n, Way: Owner, Command: []string{"brew", "cleanup"},
					About: "Older versions of what brew installed, kept after each upgrade, and old downloads.", Cost: "The versions you use now stay. You can no longer switch back to the old ones."})
			}
		}
	}
	for _, sdk := range []string{"~/Library/Android/sdk/system-images", "~/Android/Sdk/system-images"} {
		if p, ok := at(sdk); ok {
			add(Area{Name: "Android system images", Path: p, Way: Locked, Bytes: size(p), About: "The Android systems emulators start from, one per version.",
				Cost: "Remove the versions you no longer test on in Android Studio, Settings, Android SDK, or with sdkmanager --uninstall."}, big)
		}
	}
	if p, ok := at("~/.android/avd"); ok {
		add(Area{Name: "Android emulators", Path: p, Way: Locked, Bytes: size(p), About: "Your emulated phones, with what is installed on them.",
			Cost: "Remove ones you no longer use in Android Studio, Device Manager."}, big)
	}
	// Virtual machines are someone's chosen data. Their own app removes them.
	for _, v := range []struct{ path, name, how string }{
		{"~/Parallels", "Parallels virtual machines", "Remove one in Parallels Desktop, Control Center."},
		{"~/Library/Containers/com.utmapp.UTM", "UTM virtual machines", "Remove one in UTM."},
		{"~/Virtual Machines.localized", "VMware virtual machines", "Remove one in VMware Fusion."},
		{"~/VirtualBox VMs", "VirtualBox virtual machines", "Remove one in VirtualBox, with Remove, Delete all files."},
		{"~/.local/share/gnome-boxes", "GNOME Boxes machines", "Remove one in Boxes."},
		{"~/.vagrant.d/boxes", "Vagrant boxes", "vagrant box prune removes old versions of each box."},
	} {
		if p, ok := at(v.path); ok {
			add(Area{Name: v.name, Path: p, Way: Locked, Bytes: size(p), About: "Whole computers saved as files, with everything inside them.", Cost: v.how}, big)
		}
	}
	if e.Mac() {
		macAreas(e, size, procs, at, add)
	} else {
		if p, ok := at("~/.local/share/Steam/steamapps"); ok {
			add(Area{Name: "Steam games", Path: p, Way: Locked, Bytes: size(p), About: "Installed games.", Cost: "Uninstall games you no longer play in Steam."}, big)
		}
	}
	return out
}

// macAreas adds the places only a Mac has.
func macAreas(e *host.Env, size Measure, procs []string, at func(string) (string, bool), add func(Area, int64)) {
	const big = 300_000_000
	if p, ok := at("~/Library/Developer/Xcode/UserData/Previews"); ok && e.HasCLT() {
		add(Area{Name: "SwiftUI preview simulators", Path: p, Way: Owner, Bytes: size(p), Command: []string{"xcrun", "simctl", "--set", "previews", "delete", "all"},
			About: "Simulators Xcode makes for SwiftUI previews, never removed by itself.", Cost: "Xcode makes them again for the next preview, which takes longer that one time."}, big)
	}
	// Files a download or a device left behind, which are not needed once used.
	for _, d := range []struct{ path, name, about string }{
		{"~/Library/iTunes/iPhone Software Updates", "Old iPhone system updates", "Updates Finder or iTunes downloaded to install on an iPhone."},
		{"~/Library/iTunes/iPad Software Updates", "Old iPad system updates", "Updates Finder or iTunes downloaded to install on an iPad."},
		{"~/Library/Containers/com.apple.mail/Data/Library/Mail Downloads", "Mail attachments you opened", "Copies of attachments made when you opened them. The originals stay in your mail."},
	} {
		if p, ok := at(d.path); ok {
			add(Area{Name: d.name, Path: p, Way: Trash, Bytes: size(p), About: d.about, Cost: "Nothing you made is lost. They download again if ever needed."}, 100_000_000)
		}
	}
	for _, a := range installerFiles(e, size) {
		add(a, 100_000_000)
	}
	for _, a := range unusedApps(e, size, procs) {
		add(a, 200_000_000)
	}
	for _, a := range leftovers(e, size) {
		add(a, 100_000_000)
	}
	if !busy(procs, "Adobe Premiere Pro", "After Effects", "Adobe Media Encoder", "Audition", "Character Animator") {
		for _, c := range []string{"~/Library/Application Support/Adobe/Common/Media Cache Files", "~/Library/Application Support/Adobe/Common/Media Cache"} {
			if p, ok := at(c); ok {
				add(Area{Name: "Adobe media cache", Path: p, Way: Trash, Bytes: size(p), About: "Audio and video Premiere Pro and After Effects converted for smooth playback.",
					Cost: "They convert your media again the next time you open those projects."}, big)
			}
		}
	}
	// Big libraries that belong to their own app. Shown, so a person knows where the space is and where its switch is.
	for _, l := range []struct{ path, name, about string }{
		{"~/Pictures/Photos Library.photoslibrary", "Photos library", "Your photos and videos. With iCloud Photos, Photos, Settings, iCloud, Optimize Mac Storage keeps small copies here and the originals in iCloud."},
		{"~/Music/Music/Media.localized", "Music downloads", "Songs downloaded to this Mac. Remove downloads in Music, or turn on Optimize Storage in Music, Settings, Files."},
		{"~/Music/Music/Media", "Music downloads", "Songs downloaded to this Mac. Remove downloads in Music, or turn on Optimize Storage in Music, Settings, Files."},
		{"~/Library/Group Containers/243LU875E5.groups.com.apple.podcasts", "Podcast downloads", "Episodes downloaded to this Mac. Podcasts, Settings can remove played episodes by itself."},
		{"~/Library/Containers/com.apple.TV/Data/Library/Caches", "Apple TV downloads", "Films and shows downloaded to watch offline. Remove them in the TV app, Downloaded."},
		{"/Library/Application Support/GarageBand", "GarageBand sound library", "Instruments and loops. GarageBand, Sound Library manages them."},
		{"/Library/Application Support/Logic", "Logic Pro sound library", "Instruments and loops. Logic Pro, Sound Library manages them, and can move them to another drive."},
		{"/Library/Audio/Apple Loops", "Apple Loops", "Loops for GarageBand and Logic Pro. Their Sound Library manages them."},
		{"~/Library/Application Support/Steam/steamapps", "Steam games", "Installed games. Uninstall games you no longer play in Steam."},
		{"~/Library/Group Containers/group.net.whatsapp.WhatsApp.shared", "WhatsApp chats and media", "Your chats, with their photos, videos and files. WhatsApp, Settings, Storage and Data, Manage Storage removes them chat by chat."},
		{"~/Library/Application Support/Telegram Desktop", "Telegram media", "Media Telegram keeps from your chats. Telegram, Settings, Data and Storage, Storage Usage clears it."},
	} {
		if p, ok := at(l.path); ok {
			add(Area{Name: l.name, Path: p, Way: Locked, Bytes: size(p), About: l.about}, big)
		}
	}
	tg, _ := Glob(e.Path("Library", "Group Containers") + "/*.ru.keepcoder.Telegram")
	for _, p := range tg {
		add(Area{Name: "Telegram media", Path: p, Way: Locked, Bytes: size(p), About: "Media Telegram keeps from your chats. Telegram, Settings, Data and Storage, Storage Usage clears it."}, big)
	}
	if p, ok := at("~/Library/Mobile Documents"); ok {
		add(Area{Name: "iCloud Drive on this Mac", Path: p, Way: Settings, Settings: settingsAppleID, Bytes: size(p), About: "Copies of your iCloud Drive files kept on this Mac.",
			Cost: "Turn on Optimize Mac Storage under iCloud Drive, and macOS keeps only what you use recently here. Nothing leaves iCloud."}, big)
	}
	if p, ok := at("~/Library/Messages/Attachments"); ok {
		add(Area{Name: "Messages attachments", Path: p, Way: Settings, Settings: settingsStorage, Bytes: size(p), About: "Photos, videos and files from your conversations.",
			Cost: "In Storage, Messages lists the biggest ones to remove, and can keep messages for a year instead of forever."}, big)
	}
}

const (
	settingsAppleID = "x-apple.systempreferences:com.apple.systempreferences.AppleIDSettings"
	settingsStorage = "x-apple.systempreferences:com.apple.settings.Storage"
)

// installerFiles are disk images and installer packages in Downloads that were opened long ago. Once an app is
// installed, its installer is only a copy of something you can download again.
func installerFiles(e *host.Env, size Measure) []Area {
	dir := e.Path("Downloads")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	cut := e.Now().Add(-14 * 24 * time.Hour)
	var out []Area
	for _, ent := range entries {
		n := ent.Name()
		ext := strings.ToLower(filepath.Ext(n))
		if ext != ".dmg" && ext != ".pkg" && ext != ".xip" && ext != ".ipsw" && ext != ".mpkg" {
			continue
		}
		info, err := ent.Info()
		if err != nil || !info.Mode().IsRegular() || info.ModTime().After(cut) {
			continue
		}
		p := filepath.Join(dir, n)
		out = append(out, Area{Name: "Installer: " + n, Path: p, Way: Trash, Bytes: size(p), About: "An installer you downloaded more than two weeks ago.",
			Cost: "Installed apps are not affected. Download it again if you ever need it."})
	}
	return out
}

// appleOptional are Apple apps people choose to install, and may no longer use. Every other Apple app came with macOS.
var appleOptional = map[string]bool{
	"com.apple.dt.Xcode": true, "com.apple.iMovieApp": true, "com.apple.garageband10": true, "com.apple.FinalCut": true,
	"com.apple.logic10": true, "com.apple.iWork.Keynote": true, "com.apple.iWork.Pages": true, "com.apple.iWork.Numbers": true,
	"com.apple.mainstage3": true, "com.apple.motionapp": true, "com.apple.Compressor": true,
}

// unusedApps are apps in the Applications folders that Spotlight says were last opened more than six months ago. An app
// Spotlight has no date for is left out: "never opened" and "not indexed" look the same.
func unusedApps(e *host.Env, size Measure, procs []string) []Area {
	var apps []string
	for _, pattern := range []string{"/Applications/*.app", e.Path("Applications") + "/*.app"} {
		found, _ := Glob(pattern)
		apps = append(apps, found...)
	}
	if len(apps) == 0 {
		return nil
	}
	cut := e.Now().AddDate(0, -6, 0)
	var out []Area
	// One app at a time: mdls stops lining up with the list when one of several files cannot be read.
	for _, app := range apps {
		s, ok := e.Out("mdls", "-name", "kMDItemLastUsedDate", "-name", "kMDItemCFBundleIdentifier", app)
		if !ok {
			continue
		}
		found := ParseMdls(s)
		if len(found) != 1 {
			continue
		}
		info := found[0]
		name := strings.TrimSuffix(filepath.Base(app), ".app")
		if info.Used.IsZero() || info.Used.After(cut) || info.ID == "" {
			continue
		}
		if strings.HasPrefix(info.ID, "com.apple.") && !appleOptional[info.ID] {
			continue
		}
		if busy(procs, name) {
			continue
		}
		out = append(out, Area{Name: name + " (not opened since " + info.Used.Format("Jan 2006") + ")", Path: app, Way: Trash, Bytes: size(app),
			About: "An app you have not opened in over six months.",
			Cost:  "Its settings stay, so it picks up where it was if you install it again. If it came with its own uninstaller, use that instead."})
	}
	return out
}

// AppInfo is what Spotlight knows about one app.
type AppInfo struct {
	ID   string
	Used time.Time
}

var mdlsLine = regexp.MustCompile(`^(kMDItem\w+)\s*=\s*(.*)$`)

// ParseMdls reads mdls output for several files, asked for kMDItemLastUsedDate and kMDItemCFBundleIdentifier, in the
// order the files were given. mdls prints the attributes of each file in name order, so each identifier ends a file.
func ParseMdls(text string) []AppInfo {
	var out []AppInfo
	var cur AppInfo
	for _, l := range strings.Split(text, "\n") {
		m := mdlsLine.FindStringSubmatch(strings.TrimSpace(l))
		if m == nil {
			continue
		}
		v := strings.Trim(strings.TrimSpace(m[2]), `"`)
		switch m[1] {
		case "kMDItemCFBundleIdentifier":
			if v != "(null)" {
				cur.ID = v
			}
		case "kMDItemLastUsedDate":
			if t, err := time.Parse("2006-01-02 15:04:05 -0700", v); err == nil {
				cur.Used = t
			}
			// The date is the last attribute in name order, so it ends the file.
			out = append(out, cur)
			cur = AppInfo{}
		}
	}
	return out
}

var reverseDNS = regexp.MustCompile(`^[A-Za-z0-9-]+(\.[A-Za-z0-9-]+){2,}$`)

// leftovers are app containers in ~/Library/Containers whose app is no longer on this Mac and which have not been
// written to in three months. A container holds a sandboxed app's data, so only stale ones are offered, to the Trash.
func leftovers(e *host.Env, size Measure) []Area {
	root := e.Path("Library", "Containers")
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	installed := installedIDs(e)
	installed = append(installed, launchdLabels(e)...)
	cut := e.Now().AddDate(0, -3, 0)
	var out []Area
	for _, ent := range entries {
		id := ent.Name()
		if !ent.IsDir() || strings.HasPrefix(id, "com.apple.") || !reverseDNS.MatchString(id) || hasOwner(id, installed) || sameVendor(id, installed) {
			continue
		}
		p := filepath.Join(root, id)
		if newest(filepath.Join(p, "Data")).After(cut) {
			continue
		}
		// Spotlight knows apps anywhere on the disk, including ones outside the Applications folders and their helpers.
		if s, ok := e.Out("mdfind", "kMDItemCFBundleIdentifier == '"+id+"'"); !ok || strings.TrimSpace(s) != "" {
			continue
		}
		out = append(out, Area{Name: "Left by a removed app: " + id, Path: p, Way: Trash, Bytes: size(p),
			About: "The data of an app that is no longer on this Mac, unused for three months.",
			Cost:  "If you install that app again, it starts fresh. Undo puts it back until the Trash is emptied."})
	}
	return out
}

// launchdLabels are the names of the background jobs apps installed, which carry their maker's identifier even when
// the app itself lives outside the Applications folders, such as macFUSE.
func launchdLabels(e *host.Env) []string {
	var out []string
	for _, dir := range []string{"/Library/LaunchDaemons", "/Library/LaunchAgents", e.Path("Library", "LaunchAgents")} {
		found, _ := Glob(dir + "/*.plist")
		for _, f := range found {
			out = append(out, strings.TrimSuffix(filepath.Base(f), ".plist"))
		}
	}
	return out
}

// sameVendor says whether anything installed comes from the same maker, by the first two parts of the identifier.
// Makers put extensions in containers whose names do not start with the app's own, like com.adobe.accmac.ACCFinderSync
// for Creative Cloud, so while anything of theirs is installed, none of their containers is called left behind.
func sameVendor(id string, installed []string) bool {
	v := vendor(id)
	if v == "" {
		return true
	}
	for _, i := range installed {
		if vendor(i) == v {
			return true
		}
	}
	return false
}

func vendor(id string) string {
	parts := strings.Split(strings.ToLower(id), ".")
	if len(parts) < 3 {
		return ""
	}
	return parts[0] + "." + parts[1]
}

// newest is the latest change to a folder or anything directly inside it. A folder's own date moves only when an entry
// is added or removed, not when a file in it is written.
func newest(dir string) time.Time {
	var t time.Time
	if st, err := os.Stat(dir); err == nil {
		t = st.ModTime()
	} else {
		return time.Now() // cannot tell, so treat it as in use
	}
	entries, _ := os.ReadDir(dir)
	for _, ent := range entries {
		if info, err := ent.Info(); err == nil && info.ModTime().After(t) {
			t = info.ModTime()
		}
	}
	return t
}

// installedIDs are the bundle identifiers of the apps in the Applications folders.
func installedIDs(e *host.Env) []string {
	var apps []string
	for _, pattern := range []string{"/Applications/*.app", "/Applications/*/*.app", e.Path("Applications") + "/*.app"} {
		found, _ := Glob(pattern)
		apps = append(apps, found...)
	}
	var ids []string
	for _, app := range apps {
		if id, ok := e.Out("plutil", "-extract", "CFBundleIdentifier", "raw", "-o", "-", filepath.Join(app, "Contents", "Info.plist")); ok {
			ids = append(ids, strings.TrimSpace(id))
		}
	}
	return ids
}

// hasOwner says whether an installed app owns a container: the same identifier, or one its helpers and extensions
// start with, such as com.example.app.share for com.example.app.
func hasOwner(id string, installed []string) bool {
	low := strings.ToLower(id)
	for _, i := range installed {
		l := strings.ToLower(i)
		if l == "" {
			continue
		}
		if low == l || strings.HasPrefix(low, l+".") || strings.HasPrefix(l, low+".") {
			return true
		}
	}
	return false
}

var brewFree = regexp.MustCompile(`free approximately ([\d.]+)([KMGT]?B)`)

// BrewFrees reads what brew cleanup --dry-run says it would free.
func BrewFrees(text string) int64 {
	m := brewFree.FindStringSubmatch(text)
	if m == nil {
		return 0
	}
	f, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0
	}
	mult := map[string]float64{"B": 1, "KB": 1e3, "MB": 1e6, "GB": 1e9, "TB": 1e12}[m[2]]
	return int64(f * mult)
}

// processes lists every running program with its arguments, to tell whether a tool or app is using what would go. A
// JVM tool such as Gradle shows only in its arguments.
func processes(e *host.Env) []string {
	s, ok := e.Out("ps", "-axo", "command=")
	if !ok {
		return nil
	}
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, strings.ToLower(l))
		}
	}
	sort.Strings(out)
	return out
}

// busy says whether a program with any of these names is running: a program of that name, an app of that name, or, for
// longer names, one that mentions it in its arguments.
func busy(procs []string, names ...string) bool {
	for _, p := range procs {
		for _, n := range names {
			n = strings.ToLower(n)
			if n == "" {
				continue
			}
			if p == n || strings.HasPrefix(p, n+" ") || strings.HasSuffix(p, "/"+n) || strings.Contains(p, "/"+n+" ") ||
				strings.Contains(p, "/"+n+".app/") || (len(n) > 6 && strings.Contains(p, n)) {
				return true
			}
		}
	}
	return false
}
