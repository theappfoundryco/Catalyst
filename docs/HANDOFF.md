# HANDOFF

Where the project stands, how it is put together, how to run the tests, and what has not been verified yet. Read it before you start, and update it when you finish something.

## What this is

A single-binary command line tool that diagnoses and cleans dev environments on macOS and Linux. It replaces the Catalyst Mac app (Swift, SwiftUI), whose history was deliberately not carried over. Version 0.1.0 is the first release of this tool, and the public history starts there.

## Architecture map

```
cmd/catalyst/         entry point
internal/cli/         the commands: doctor, sweep, undo, log, status, disk, battery, net, ports, startup, ssh, path, config, legacy, update, uninstall
internal/ui/          everything about how output looks: colour, step, menu, banner, bars, plain mode
internal/kit/         Kit's sprites and half-block drawing
internal/session/     bare `catalyst`: the home list on the terminal's separate screen, scrolling results, the only place Kit is drawn
internal/run/         runs programs: argv only, own session, no stdin, time limit, fixed locale. Fake for tests
internal/host/        the machine: env from a login shell, plus parsers for df, vm_stat, pmset, lsof, ss, smartctl and more
                      platform.go: distribution, family, libc, init, container, package managers
internal/doctor/      engine: runs checks at once, four result states, score
internal/doctor/checks/   one file per check
internal/project/     catalyst project: pinned versions, lockfiles, .env and hooks of the repository you are in
internal/explain/     catalyst explain: known error messages matched to the checks that explain them
internal/sweep/       rules table, walker, git safety, real sizes
internal/clean/       app caches and logs outside projects, open-app detection, admin areas explained
internal/space/       where the disk goes: home, apps, macOS's own volumes, named landmarks
internal/sysdata/     System Data area by area, each with its supported way out, or locked
internal/trash/       moves to the system Trash, by rename only (macOS and the freedesktop spec)
internal/journal/     records every change, for undo and log
internal/state/       settings and health history, under the XDG folders
internal/shellpath/   one marked PATH line in a startup file, removable
internal/rcfile/      reads startup files for slips (a line glued onto }, Windows endings, curly quotes, PATH reset), each with its line and its edit
demo/                 records README images from an invented machine
test/                 get.sh against a local server
get.sh                the one-line installer
scripts/              guards, release build, release notes
```

Ideas that hold it together:

- **One way to change anything.** Fixes are data, so the preview cannot disagree with what runs. Removals go through `internal/trash`, and every change through the journal.
- **One way to run anything.** `internal/run`. See the running-programs section of the anti-patterns.
- **One way to draw anything.** `internal/ui`. No command prints on its own.
- **Parsers are plain functions over text**, so both systems test anywhere.
- **Tabs and a list, no prompt.** Bare `catalyst` is arrows and Enter only: left and right pick a tab (Home, Clean up, Health, Developer, Catalyst), up and down a row. Home is where it opens: a calm summary (space, memory pressure, the last health score, what a sweep would free) drawn as `session.Item{Info: true}` lines the cursor passes over, the desktop Kit switch on a Mac that has it, and one kind verdict beside Kit instead of counts in red. The mouse wheel moves the list too, since the session takes the mouse while it is open, so Terminal.app cannot scroll back into the history behind it. The mouse is let go while a command runs, so its questions and sudo get plain keys. Rows are rebuilt after every command, so Undo can say what it would reverse, or sit dimmed and skipped when there is nothing. Anything with arguments belongs in the shell. Commands reach the home screen through `App.reaction`, and offer next steps through `session.Outcome`.
- **Rows you can act on.** A command marks a line with `a.row(keys...)` (an invisible `ui.Mark`), and the session puts a cursor on it. Keys either open a screen (`goTo`, or `a.page` for one drawn from data already in hand) or act in place (`Do`, such as copy or show in Finder). The session keeps a stack, so Esc returns to the screen a key came from, and `Outcome.Changed` makes that screen measure again. `Refresh` and `Live` give `r` and `l`.
- **Root through sudo's own prompt.** `run.Attached` gives a program the terminal, so sudo asks for the password itself. The session ignores Ctrl-C while it runs.
- **Two dependencies**, both from the Go project.

Files on a person's machine: the program in `~/.local/bin`, `~/.local/state/catalyst` (health history, journal, last sweep), `~/.config/catalyst/config.json`, and at most one marked line in a shell startup file.

### Kit in the terminal

The terminal's Kit (`internal/kit/sprites.go`) is the desktop's (`desk/Art.swift`) at a little over half its size: the same ears, cheeks, low body, small paws, tail and hat. Change one and change the other, since people see them side by side. `kit.Render` paints with backgrounds and ▄, matches to the nearest of the 256 colours, and the sprites are laid out so that the eyes, hat and body fill whole characters, all because of how Terminal.app draws: it leaves a hairline at the foot of a half filled one, which showed as loose lines under the paws. It is 6 lines tall, and 8 with the hat, which still leaves room for Home in an 80 by 24 window. Smaller versions were tried and did not look like the same cat. The app icon keeps its own plainer Kit in `desk/gen/icon.go`.

### Kit's winter hat

`internal/kit/winter.go` draws one hat over every mood from 15 November to the end of February (`kit.Winter`), so a new mood gets it for free. The doctor keeps the nurse's cap. `kit.Sprites` stays hatless, so README art drawn from it does not change with the season, and the app icon has a Kit of its own. The terminal reads the date from `host.Env.Now`, which the demo pins to March. The desktop Kit draws its own finer hat and reads the date at every draw, so `isWinter` in `desk/Scene.swift` must match `kit.Winter`. It is winter by the calendar of the northern half of the world, with no setting.

### The desktop Kit (`desk/`)

A separate Swift app, not part of the Go binary. Details in `desk/README.md`.

- `desk/` builds `Catalyst Kit.app` with `make desk`: AppKit only, universal, ad-hoc signed. On a real Apple silicon Mac with macOS 15 it sat on the bottom edge of the screen and stayed between 8.2 and 8.8 MB of memory over 3 minutes, at about 0.04% CPU and one wake every 8 seconds. It builds clean in Swift 5 and 6 modes.
- **How it is drawn.** `desk/Art.swift` draws each pose into a 48 by 31 grid of pixels, at half the size of the terminal Kit's, with no image files. `desk/Scene.swift` is the winter scene as a function of time: Kit's pose and place, and the stage behind it. During it Kit's own window moves, so Kit can still be pressed, and the stage is a second window that ignores the mouse and closes at the end. Near the left edge of the screen the whole scene is mirrored.
- **The winter switch.** The app keeps it in its own preferences (`winter`, on when never set), since it must know it with Catalyst closed. Catalyst runs the app with `--winter on|off`, which saves it, tells a running Kit through a distributed notification, and leaves; on also plays the scene once. Exit code 3 means Reduce Motion is on. A Kit from before this would take `--winter` for a normal start and open a second Kit, so Catalyst looks for `CatalystWinterScene` in its Info.plist first, and shows no Winter row without it.
- **Showing, hiding and removing it.** Right-click, Hide Kit takes it out of Login Items and quits, so it stays gone. `catalyst config set desktop on|off` (also the Kit row on Home, shown only when the app is installed or running; Settings has no Kit rows, and Kit on the home screen has no off switch) opens it, or runs the app with `--hide` (only the app itself can leave Login Items) and quits every running copy. `catalyst uninstall` lists it and then does the same, and moves the app, its launcher folder and its preferences to the Trash. Hiding was run for real on a Mac against a build copy; uninstall only as `--dry-run` and in tests.
- Not verified yet: clicking it to open Catalyst, Open at Login (it needs the app in a stable place such as ~/Applications), two monitors, an Intel Mac, and macOS 13 or 14. It is not in the release archives yet.

## Run the tests

```bash
make test     # everything: recorded output, real git repositories, temporary folders. Touches nothing real
make check    # format, vet, data guard, personal values
make build    # ./catalyst
make demo     # re-record the README images (see demo/shots.py; review them first)
```

## Cut a release

```bash
# on main, after the change is merged
git switch main && git pull --ff-only origin main
git log --oneline "$(git describe --tags --abbrev=0)"..HEAD   # read every subject: these are the release notes
git tag v0.2.0 && git push origin v0.2.0
```

The tag starts `.github/workflows/release.yml`, which builds the desktop Kit on a macOS runner first, then tests, builds four archives (both Mac ones carry `Catalyst Kit.app`; the release fails without it) and `SHA256SUMS`, and publishes the GitHub Release. `get.sh` and `catalyst update` both follow the newest release. If Actions is ever down: `scripts/release-build.sh v0.2.0`, then `gh release create` by hand.

## What has been verified

As of 0.1.0, built and run on Apple silicon macOS 15 and ARM64 Linux containers:

- The full test suite on macOS, and on Linux as both a normal user and root.
- Every read-only command on a real Mac, and on Debian, Fedora, Alpine and Ubuntu containers with almost nothing installed. `doctor` found real problems on the Mac.
- A real sweep, `log`, `undo` and `path add` and `remove` as a normal user in an Ubuntu container, against real git repositories: it took only the idle ignored folder and left a tracked `build/` and an active project alone. The freedesktop Trash layout was checked by eye.
- The home list, `More`, the keys under each result, the sweep menu and questions, driven on a real pseudo-terminal at 30 by 10, 50 by 20, 88 by 24, 100 by 30 and 120 by 12. Keys reach a menu opened from the list.
- `get.sh` piped into `sh` on a real pseudo-terminal: it asks about PATH, clears the window, opens the list, takes the keyboard, and returns to the shell with its last note.
- A real sweep, undo from the key under its result, and sweep again as a normal user in an Ubuntu container, driven through the list.
- A real clean in an Ubuntu container: moved to the Trash, emptied from it on request, space freed, and Undo stopped offering what was emptied.
- Stopping a real port from the chooser in an Ubuntu container: asked first, stopped with TERM, the list shrank.
- `space` and `clean --dry-run` read-only on a real Mac. The separate screen opening and closing, checked in the raw output, including a Ctrl-C while a question waits.
- A rename into and out of `~/.Trash` on a Mac whose terminal has no Full Disk Access.
- `get.sh` against a local server, including refusing a bad or missing checksum.
- After the interactive rows: Ports, PATH, SSH, Startup, Doctor guides, Space, the macOS explainer, System Data, Status live, Battery, Disk, Network and an address test, all driven read-only on a real Mac through a pseudo-terminal.
- In an Ubuntu container: stopping a port from its row, then Esc, lands on Ports measured again without it. System Data ran `sudo apt-get autoremove` after sudo itself asked for the password, as a normal user with a real terminal.
- The health dot breathes: 31 distinct shades in 3.5 seconds of raw output for a score of 70.
- Every command and screen end to end (#74): read-only natively on Ubuntu at 80 and 60 columns. In a Debian container as a user without sudo: the list at 100 and 60 columns, plus a real sweep, undo, history, `doctor --fix` and its undo, `ports kill`, `path add`, settings and uninstall.
- Every row of the list on macOS 15 (Apple silicon and Intel) and the latest runner, driven by `scripts/screens.py` in CI (#75).
- The new checks (#77 to #81) with planted problems: broken scripts, a dead link, an arm64 binary and a glibc program on Alpine. SSH cases against real openssh, which computed GitHub's old host key fingerprint. A real sparse file for the VM disk. Unused versions (#86) removed for real through System Data with real nvm and real mise in a Debian container, keeping the defaults. On this Ubuntu machine they find no false alarms, and the full checkup takes about 1.3 s.

### Added on 2026-11-21 (overnight, x86_64 Linux)

- **x86_64 Linux, natively.** Every read-only command on an x86_64 Ubuntu 24.04 desktop with systemd, snap and Homebrew on Linux: doctor, status, space, clean --dry-run, ports, path, ssh, disk, startup, battery, plus the new why, project, report, changes and completion. No crash. Doctor takes 1.4 s there.
- **The platform profile on 19 images**, as root and as uid 1000, with `scripts/distro-matrix.sh`: debian 11, 12, 13, ubuntu 20.04, 22.04, 24.04, fedora 40, 41, rockylinux 9, almalinux 8, amazonlinux 2023, opensuse leap 15.6 and tumbleweed, archlinux, alpine 3.18 and 3.20, void-glibc, nixos/nix and golang:1.27. Every read-only command ran, no stack trace, and the right family each time. The test suite (static test binaries) passed in alpine, debian and amazonlinux as root and as a user.
- **macOS 15.7 Intel (macos-15-intel), macOS 15 and macOS 26.7 Apple silicon**, through GitHub runners: the test suite and every read-only command, and the platform reported as x86_64 or ARM64, launchd, brew. This is the first Intel Mac run.
- **A real systemd**, in a privileged `jrei/systemd-debian:12` booted with `/sbin/init`: a failing unit was reported for root and for `nobody`, and the journal size was read.
- **Package names**: every install suggestion resolved with its manager's simulate mode in its own image (dnf --assumeno, zypper --dry-run, pacman --print, apk --simulate, xbps-install -n, apt-get -s). openSUSE Leap's `devel_basis` pattern conflicts inside the image itself (its libncurses6 is newer than its repositories).
- **Real, in throwaway containers**: Docker locked out (uid 1234 with the socket mounted) gives the warning and the usermod command; pip's break-system-packages on Debian 12 is caught; `go clean -modcache` from System Data on 466 MB of modules.
- **The home list** with the new Project, Changes and Report rows, and `w` on PATH's hidden tools, driven on a pseudo-terminal with pyte at 100 by 30, 50 by 20 and 100 by 40.
- **Shell completions** parsed by bash, zsh and fish, and completing in fish and a simulated bash, in debian:12.

### Added on 2026-11-22 (an end-to-end run as a new user, in a Debian container)

- A messy home planted as user `sam`: Node, Python and Rust projects, a tracked `node_modules`, links into `/usr/lib` and `~/Documents`, decoy `build` and `target` folders, folders named with spaces, quotes, `;`, `-rf`, `$(touch PWNED)`, a newline, Chinese characters, 200 letters and 120 levels deep, a symlink loop, locked folders and 20,000 files in one `node_modules`. Sweep found only the real build output, swept all 17 for real, and undo put back every one of 20,012 files byte for byte. Nothing ran from a name.
- Corrupt, half-written and unwritable state files, no HOME, no SHELL, a relative XDG folder, two sweeps at once, a journal that cannot be written (every move was put back, exit 3), a 10 MB paste into explain, TERM=dumb, NO_COLOR and widths from 5 to 100 columns. No stack trace anywhere.
- Every row of the list driven on a pseudo-terminal at 100 by 40 and 60 by 24, and the welcome at 30 by 12.

### Added on 2026-11-24 (startup files, in Ubuntu 24.04 containers with bash, zsh and dash)

- 30 broken `.bashrc` and `.zshrc` files planted for fresh users: `}export PATH=...` (with and without a final line break, in bash and zsh), two exports run together, Windows line endings, curly quotes, a byte order mark, spaces around = (zsh stops reading there), `~` inside quotes, PATH replaced, `exit`, a function, an `if` and a quote never closed, Catalyst's mark glued onto a brace, and all of them at once. Doctor named each on its line, `doctor --fix` mended each, the shell accepted the result, a new login terminal got the PATH, and two undos gave back every file byte for byte.
- `path add` refused every file the shell already rejected, and confirmed with a new terminal elsewhere. It explained a later PATH reset and a missing `~/.profile`. A folder, a read-only root-owned file and a link to nothing were refused in plain words; a dotfiles link was followed and kept.
- The scanner was run over about 980 real shell files on an Ubuntu desktop (bash-completion, zsh functions, profile.d, skeleton files) with no false alarms.

### Added on 2026-11-24 (--dry-run on every command)

- In an Ubuntu container as a normal user: `doctor`, `doctor --fix --all-safe --yes`, `path add` and `remove`, `undo --yes`, `ports kill --yes`, `sweep`, `clean`, `uninstall --yes`, `helpers install --yes`, `config set`, `doctor --mute`, `report --out` and `setup`, each with `--dry-run`. Every file and mode in the home folder was the same afterwards, the port was still served, and the only file written was Catalyst's own record of what the sweep found, which it always keeps. `path remove` named the two other tools new terminals would lose.

### Added on 2026-11-24 (details under findings)

- Read-only on this x86_64 Ubuntu desktop: the Docker finding named both stopped containers, their images (one with no name left) and when each stopped; the PATH finding named each repeated folder.
- In an Ubuntu container: missing PATH folders, five broken scripts (three on their own, two under "2 more", each with why), a GitHub token and an AWS key in history (named by line and kind; none of the values in the text or `--json`), and sweep naming the folder it protected and when it was touched.

### Added on 2026-12-18 (more of what fills a disk)

- Clean offers the web caches Electron and Chromium apps keep in Application Support (VS Code, Slack, Discord, Chrome profiles and the rest), only for an app it can find by name and only while it is closed. Service Worker storage is never offered. System Data adds toolchain caches (Gradle, Cargo, Maven, Ivy, NuGet), Conda, Dart and Homebrew's own clean-ups, SwiftUI preview simulators, simulator caches, old device updates, opened Mail attachments, old installers in Downloads, apps not opened in six months, containers of removed apps, Adobe's media cache, and big libraries that belong to their app (Photos, Music, Podcasts, iCloud Drive, Messages, WhatsApp, Telegram, Steam, virtual machines, Android images), each locked or on its supported way out.
- Read-only on a real Mac (macOS 15, Apple silicon): `clean --dry-run` and `system --json` found only true items, left two apps' caches alone because those apps were open, and System Data took 15 s instead of 9 s. Spotlight was partly off there, so unused apps and leftovers found nothing, which is the safe way to fail.
- Not verified yet: a Linux run (only fake-environment tests and cross-builds), and a real removal of any new area.

### Added on 2026-12-18 (screen fixes, startup turn-on, the installer's progress)
- **Startup on macOS, for real, with a throwaway agent** in a temporary home (`com.example.catalyst-check`, running `/usr/bin/true`, removed afterwards): turn on, turn off, turn on again. After each step launchd's own `launchctl list` and `print-disabled` agreed with what the screen said. No item of the maintainer's was changed.
- **Every home row at 100x45 and 60x24** with the screen driver: no highlighted row moves sideways any more, on any screen.
- **`get.sh` in a terminal:** from GitHub through `curl | sh` on macOS 15, and from a slowed local server in Alpine (BusyBox `sh` and `wget`) and Ubuntu (dash and curl). The window was narrowed from 100 to 50 columns mid-download, and Ctrl-C mid-download left the cursor shown, exited 130 and installed nothing. Through a pipe it prints plain lines.

### Added on 2026-12-19 (Home, the desktop Kit shipped, its icon and its click)
- **Every selected row on 20 screens, measured.** A pseudo-terminal walk read the colour of every character on the cursor's band: labels now read #bcbcbc on #303030 (they were #585858), and red on the band is lifted to a brighter red (4.4:1). pyte does not draw dim text, so dim hints were checked by eye only.
- **A release built locally with the desktop Kit, installed by `get.sh` from a local server** into a temporary home: catalyst and `Catalyst Kit.app` (ad-hoc signature valid, no quarantine), a running Kit quit and reopened as the new copy, and a second run replacing the first with one copy left. The installed Catalyst opened on Home with the Kit row, and the row hid and showed the running Kit, with Home updated after each.
- **The icon** read back from macOS for the installed app, and its bounds measured: Kit spans x 182 to 842 of 1024, the tile's 10% safe area.
- **The desktop Kit's click**, as its process walk run on its own: with Catalyst open in Terminal and Calculator in front, it found Terminal through `login` (root's) and brought it to the front.
- **The screen driver** now checks Home first and walks the other tabs: 22 screens at 100x45 and 60x24.

## What has not been verified

- **The desktop Kit's exact-tab selection.** Terminal and iTerm2 are scripted by tty through AppleScript, which macOS asks the person to allow once. Not allowed on the development Mac, so not run; without it the terminal app still comes to the front.
- **`catalyst update` installing the desktop Kit from a real release.** Unpacking, replacing and the shared `/Applications` case are unit tested; the first real run is the first update after the release that ships it.
- **The release workflow's macOS job** before its first tag.

- **Startup-file fixes on a real Mac, and fish.** The slips and fixes ran in Linux containers. zsh on macOS and fish's `-n` were not run.

- **A real Intel Mac by hand.** CI's macos-15-intel runner ran the read-only commands. Nobody has looked at the output on a person's Intel Mac.
- **A real laptop on Linux.** Linux batteries are covered by recorded output only. Systemd ran for real only in a privileged container.
- **The new Mac checks on a person's Mac**: Xcode path and licence, Rosetta, the 256 open file limit, Xcode DeviceSupport. Tested with recorded output and on clean CI runners, where none of them fire.
- **A restart actually pending** on Fedora, openSUSE or Arch. The "restart needed" wording comes from dnf-plugins-core and zypper's source, not from a recorded run.
- **WSL, an image-based system (Silverblue, NixOS), Gentoo.** Detection is tested with recorded files only.
- **`smartctl`.** Parsed from recorded output. Not installed on the development Mac, and Helpers has not installed it for real there.
- **System Data's Mac steps.** `tmutil deletelocalsnapshots`, `colima delete`, `docker system prune`, `xcrun simctl delete` and moving an installer to the Trash are tested as data and through the Linux sudo path, not run on a real Mac, on purpose.
- **Homebrew's installer from Helpers.** Shown and wired, not run, since the development Mac already has Homebrew.
- **Opening System Settings pages.** The URLs are Apple's, for macOS 13 and later. Not opened during testing, so as not to take over the maintainer's screen.
- **The startup commands.** `startup disable` and `enable` have not been run for real, on purpose: they change a real machine.
- **`catalyst legacy` on a Mac with the old app installed.** The zshrc edit is tested. The Keychain and app paths have not run against a real install.
- **Other volumes.** Trash on an external disk (`.Trashes`, `.Trash-UID`) is written to the spec but has not run on a real second disk.
- **Fish and bash as the login shell.** zsh and sh have run. Fish has not.
- **The new checks on a real Mac** (#77 to #81): a Homebrew library removed for real, python.org's Python without its certificates, Docker Desktop's real `Docker.raw`, keys kept in the macOS keychain. Covered by synthetic files and the CI runners only.
- **Unused versions with fnm, rbenv, SDKMAN and asdf** (#86). nvm and mise were run for real in a container; the others are tested from files. Simulator runtimes are tested from a sample of `xcrun simctl runtime list -j` only.
- **Colima's and OrbStack's VM disks.** Left out of the disk check, since their files do not show the limit.
- **Startup for a system daemon.** Turning a daemon on or off needs sudo, so it was tested only with the fake runner. Agents in `/Library/LaunchAgents` now change in the person's own domain without a password, and were checked through the same path as a user agent.
- **Reclaim's actions on a real machine.** `reclaim quit`, `reclaim stop` and `reclaim simulators` were run only as `--dry-run` and in tests with a fake runner. The read-only screen ran on macOS 15 (Apple silicon) in a real pseudo-terminal. Not run on Linux by hand; its parsing is tested from recorded `ps` output, including a user systemd adopting an orphan. Whether `osascript` asks for Automation permission the first time depends on the terminal app.
- **Notarized macOS downloads.** Not done. `curl` and Homebrew do not quarantine, so `get.sh` is fine. A DMG or browser download would need it.

## Known gaps and open work

- No Homebrew tap yet. Add `theappfoundryco/homebrew-tap` and a formula when there is a reason to.
- Login items on macOS are not listed, because reading them either opens a permission prompt or needs root. `catalyst startup` points at System Settings.
- WSL2 is refused politely by `get.sh`. Windows is out of scope.
- The list takes no arguments, so `startup disable`, `path add` and `sweep --deep` are shell only.
- `clean` on a real Mac has only run as `--dry-run`, by design: it would change the maintainer's machine. Its Mac rules are tested with recorded `lsappinfo` output.
- `doctor --fix` applies one fix at a time on purpose. `--fix --all-safe` asks once for every fix that can be undone.
- Completions are printed by `catalyst completion`, not installed. Whether get.sh or setup should install them is an open question.
- 182 open Dependabot alerts all point at `OLDC/requirements.txt`, from the old Mac app. That file is not on main, so the alerts can be dismissed as "not used".
- Snapshot and migrate from the Mac app is parked. Brewfile, chezmoi and mise cover it well.

## Good first things

Run `catalyst doctor` on your own machine and write down everything that surprises you, especially anything wrong. A wrong result, with the raw tool output, is the most useful issue there is. Then pick a check idea from the issues, or a Linux distro difference you can test and nobody else can.
