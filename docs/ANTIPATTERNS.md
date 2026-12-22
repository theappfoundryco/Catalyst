# Anti-patterns

Mistakes that already happened in this project or the Mac app before it, so they do not happen twice. Each one says what to do instead.

## Changing a machine
- **Killing by port without checking who is listening.** `lsof -i :3000 -t | xargs kill -9` also kills anything connected to that port, which can be your browser. Find the listener only, show it, send TERM, wait, and ask before KILL.
- **Writing downloaded shell code into startup files.** The Mac app did this without showing it. Nothing Catalyst writes is downloaded, and the only downloaded thing it runs is Homebrew's own installer, shown in full first and run only on a yes. Anything it writes ships in the release itself.
- **Keeping a password.** The Mac app saved the admin password so people "authenticate once". Catalyst never sees one. If something needs root, show the command, ask, and let `sudo` ask for the password on the terminal itself. Its own few-minute memory is the only "once", and a changed password just means sudo asks again.
- **Running sudo from a program with no terminal.** `su -c`, a pipe, or `internal/run` (its own session) leaves sudo nowhere to ask. Root steps go through `run.Attached`, in the foreground, and the session ignores the Ctrl-C meant for them.
- **A delete that skips the Trash.** Every removal goes through `internal/trash`, including small ones like a plist. If the journal cannot record it, the move is put back.
- **Editing a startup file without a way back.** Back up first, have the shell parse the result, and restore if it objects. Every edit goes through `editStartup`: the file's own shell reads the new text from a scratch copy before the real file is touched, and Undo puts the copy back.
- **Adding a line to a file the shell already rejects.** A line after a syntax error never runs, and 0.1.3 said "It works in new terminals" anyway. Refuse, say where the error is, and ask a new terminal afterwards instead of promising.
- **Trusting a hand-rolled shell parser over the shell.** `internal/rcfile` finds slips, but a block it thinks is never closed is only reported when the shell itself rejects the file. If the shell accepts it, the scan misread something.
- **Undo that overwrites later work.** A startup file edited by hand after Catalyst's edit is left alone unless the person says otherwise, and the copy's path is shown.
- **Listing `~/.Trash`.** On a Mac, a terminal without Full Disk Access cannot list it, though it can stat a path and rename in and out. Do only those two things.
- **Copying across disks to trash something.** A rename either happens or does not. A copy can fail halfway through a 20 GB folder.

## Sweep
- **Treating a folder's name as proof.** A `venv` can be someone's notes and `build/` can hold hand-written scripts. Require a marker, and ask git.
- **Asking git only whether something is ignored.** A file can be tracked and ignored at once. Ask `check-ignore` and `ls-files`.
- **Taking the first date you find.** Git's index does not move when someone edits without staging. Use the newest of git state and source files, and ignore artifact folders.
- **Protection that is off by default.** Fourteen days is the default. The old toggle was off, and only skipped `.git` despite promising more.
- **Adding up file sizes.** Hard links counted repeatedly made pnpm projects look many times larger. Sum allocated blocks and count each inode once, and say "about".
- **Walking into app bundles and tool folders.** An Electron app holds a `node_modules` beside a `package.json`. So does a global tool. Removing those breaks them.

## Running programs
- **A child process in a background group with the terminal still attached.** An interactive shell freezes on SIGTTOU, which looked like a 12-second hang only in a real terminal. Every program runs in its own session.
- **Leaving stdin open.** A hidden prompt must fail, never wait where nobody can see it.
- **Reading a pipe with no limit.** A daemon that inherits the pipe (git's fsmonitor, `system_profiler`) keeps it open after the program exits. Every call has a time limit and `WaitDelay`.
- **Running `git` or `python3` on a Mac to see if they exist.** Without Command Line Tools, those are stubs that open Apple's install dialog. Use `SafeTool`.
- **Checking the environment you were started with.** A process's PATH is rarely what a new terminal gets. Ask a login shell, and tolerate whatever startup files print.
- **Trusting SHELL and HOME to be set.** `docker exec`, cron and dev containers start programs without them. Without SHELL no login shell was asked, and without HOME history landed in the current folder. Take both from the user database.
- **Finding a tool and calling it working.** A command can resolve and still fail. Run it.
- **launchctl enable alone.** It only lets launchd start the item at the next login, so a turn-on looked like it did nothing. Enable and bootstrap, then read the state back. An agent in `/Library/LaunchAgents` runs in the person's own `gui/UID` domain, not in `system`.
- **Parsing text in the user's language.** Everything runs with `LC_ALL=C`.

## Reporting
- **An empty `catch` that reads as healthy.** A check that could not run says so. It is never a pass.
- **Calling normal things problems.** A dev server on port 3000 is not an issue, so it is not reported as one. One false alarm costs more trust than one miss.
- **Parsing a value back out of display text.** The old fix read the port number from the issue title. Fixes carry structured data.
- **Printing a secret to prove you found it.** Counts only, everywhere, including `--json`.

## Output
- **Printing a name as it is.** A folder in a cloned repository, a process or a stored name can hold a newline or an escape that retitles the terminal or writes to its clipboard. Every line goes through `ui.Printable`, and paths through `Tilde`.
- **Counting characters as columns.** 名前 and most emoji take two columns each. Measure with `ui.Visible`.
- **Trusting half blocks and even colour steps.** Terminal draws ▀ a few pixels low and lightens characters on the bare background, and the 256 colours are not evenly spaced. Kit had stripes, split eyes, and teal where it should be navy. Paint with backgrounds first, use ▄ and never ▀, and pick the nearest colour by measuring.
- **A sentence that ends in dots.** "A few things could use a lo…" sat at the top of the home screen in an ordinary 80 column window. The lines beside Kit are written to fit 80 columns, and in less they lose whole sentences.
- **Output wider than the terminal.** A spinner line longer than the window wraps and stacks on every redraw. Fit lines to the width, and never cut text inside brackets.
- **A background key reader.** It steals the keys meant for a command's own menu. Wait for input with `select`, and read only when a key is ready.
- **Raw logs on screen.** Long steps show a spinner. Details appear only when something fails.
- **A question after a long step has started.** Ask first, then work.
- **A count with nothing behind it.** "2 stopped Docker containers" left people trying to remember which two. A finding names what it counts with `List` (the first few in the report, every one on its screen and in `--json`) and the tool's own command to look with `See`. Secrets stay line numbers and kinds only.
- **A dry run that is only a promise.** `--dry-run` works the same on every command because it lives in `ui.Ask`: a dry run answers every question no, without asking, whatever `--yes` says. A change with no question in front of it must check `u.DryRun` itself, and a no from a dry run is never remembered as the person's answer.
- **A row key the screen keeps for itself.** Reclaim offered q to quit an app, and q left the screen instead, every time. `session.Reserved` lists the keys a result screen keeps, and a test fails if any action uses one.
- **Taking an indent off by bytes.** A line that starts with a colour code does not start with two spaces, so the cursor's bar was added on top and the row jumped sideways when selected. Use `ui.Unindent`, which looks past colour codes.
- **A setting that changes only next time.** Kit turned on in Settings stayed off on the home screen until Catalyst was opened again. A switch changes what is on screen at once.
- **A still screen during a slow read.** Network waited 4 seconds for macOS to describe the Wi-Fi with nothing moving, and the installer said "Downloading" once and went quiet. Anything slower than a moment gets a spinner, and a download gets a bar.
- **A result you can only read.** A finding, a port or a folder on screen should offer what you would do next: details, open it, copy it, fix it. Rows carry their own keys, and Esc returns to the screen they came from, measured again if something changed.
- **A list and a prompt on one screen.** 0.1.0 showed a list you could arrow through with a box to type in, and Enter only obeyed the box. Pick one way to choose. The session is a list.
- **A switch that hides the best part.** Kit had an off switch in Settings, and the desktop Kit a row there, so the first thing people would meet could be turned off without meaning to, and the desktop Kit was nowhere to be found. Kit is always on the home screen, and the desktop Kit's switch is on Home, where Catalyst opens.
- **Opening on a menu.** Catalyst opened on Clean up, with counts in red at the top. Home says how the machine is, kindly, and the work waits in the other tabs.
- **A show that spreads over someone's work.** The first winter scene ran 400 points along the edge of the screen, across whatever was open there. Anything Kit plays on the desktop stays in the spot where Kit sits.
- **Kit on every screen.** Repeated Kits stacked up the scrollback and meant nothing. Kit is drawn once, on the home screen, and reacts there.
- **Kit in a pipe.** Kit and colour are for a person at a terminal. Never in `--json`, CI, `NO_COLOR` or narrow windows.
- **Spreading a menu to the window's edge.** Sizes far from their names are hard to read across. Columns are as wide as their content.
- **A cheerful line nobody checked.** The status card said "All systems nominal" under a red CPU bar. A sign-off prints only after the values were looked at.
- **Celebrating a failure.** The party mood is for a clean 100, and only then.
- **A stack trace.** Catch it, and say in plain words what to do.

## Scope
- **Wrapping what developers already do.** The Mac app had nine screens over `pip` and `brew`, and that is what people called overkill. Catalyst diagnoses those tools. It does not manage them.
- **Cleaning what is not a cache.** Clean takes app caches and old logs, which rebuild themselves, and nothing else. Models, virtual machines, backups and simulators are someone's chosen data: show them with their own tool's way to remove them. On Linux they hide in `~/.cache` too (torch, lm-studio, whisper), so not every folder there is a cache.
- **Cleaning under a running app.** An app writing to its cache while it disappears can lose work or crash. Leave an open app's cache, and say so.
- **Touching Apple's caches or admin areas by hand.** macOS manages `com.apple.*`, `/Library/Caches`, `/private/var/folders`, its logs and its downloaded assets. Measure and explain them, locked. Offer only what has a supported way out (Time Machine's `tmutil`, Wallpaper or Software Update settings, an app's own command), and run that way.
- **Calling macOS clearable.** The sealed system, Preboot and Recovery can never be cleared, and swap only shrinks by itself. Say so on screen, every time someone looks.
- **Promising space that the Trash still holds.** Moving to the Trash frees nothing until it is emptied. Say so, and offer to empty only what was just moved, as a separate, final step.

## Process
- **Pushing to `main`.** Use a branch and a pull request.
- **Large pull requests that mix tasks.** One task per branch.
- **Acting on a guess.** Investigate, report, then fix.
- **Reading test output through a filter.** A grep that hides passing lines also hid a failing one, and a red test reached CI. Read `go test`'s exit code.
- **Bypassing a hook with `--no-verify`.** If a guard fails, fix the cause.
- **Real output in tests or docs.** Tool output holds usernames, hostnames and serial numbers. Take them out first. Screenshots come from `make demo` only.
