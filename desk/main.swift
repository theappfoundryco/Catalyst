// Catalyst Kit: Kit sitting on the bottom edge of the screen. Click it to open Catalyst in a terminal.
//
// It is kept small on purpose. AppKit only, no SwiftUI, no web view, no images: Kit is drawn as a few dozen
// rectangles. It wakes a few times a minute to blink, and stays asleep otherwise. Nothing is read from the network.
import AppKit
import ServiceManagement

let everySprite = Array(sprites.values) + Array(winterSprites.values)
let maxW = everySprite.map { $0.map(\.count).max() ?? 0 }.max() ?? 0
let maxH = everySprite.map(\.count).max() ?? 0

// Kit wears a woolly hat from 15 November to the end of February, the same days as in the terminal (kit.Winter). Read at
// every draw, and Kit blinks a few times a minute, so the hat comes and goes by itself in a Kit left running.
func isWinter(_ day: Date = Date()) -> Bool {
    let d = Calendar(identifier: .gregorian).dateComponents([.month, .day], from: day)
    guard let month = d.month, let date = d.day else { return false }
    return month == 11 && date >= 15 || month == 12 || month <= 2
}

@MainActor
final class KitView: NSView {
    var mood = "idle" { didSet { if mood != oldValue { needsDisplay = true } } }
    var scale: CGFloat = 4
    var onClick: () -> Void = {}
    private var pressed: NSPoint?
    private var startFrame: NSRect = .zero
    private var dragged = false
    private var lastOpen = Date.distantPast
    private var tracking: NSTrackingArea?
    var hovering = false

    override var isFlipped: Bool { true }

    override func draw(_ dirtyRect: NSRect) {
        guard let rows = (isWinter() ? winterSprites : sprites)[mood], let ctx = NSGraphicsContext.current?.cgContext else { return }
        // Sit on the bottom edge: rows are drawn from the bottom up, so moods of every height share the same floor.
        let top = CGFloat(maxH - rows.count)
        for (y, row) in rows.enumerated() {
            for (x, ch) in row.utf8.enumerated() {
                guard let c = palette[ch] else { continue }
                ctx.setFillColor(red: c.0, green: c.1, blue: c.2, alpha: 1)
                ctx.fill(CGRect(x: CGFloat(x) * scale, y: (top + CGFloat(y)) * scale, width: scale, height: scale))
            }
        }
    }

    override func updateTrackingAreas() {
        if let t = tracking { removeTrackingArea(t) }
        let t = NSTrackingArea(rect: bounds, options: [.mouseEnteredAndExited, .activeAlways], owner: self)
        addTrackingArea(t)
        tracking = t
    }

    override func mouseEntered(with event: NSEvent) { hovering = true; mood = "happy" }
    override func mouseExited(with event: NSEvent) { hovering = false; mood = "idle" }
    override func acceptsFirstMouse(for event: NSEvent?) -> Bool { true }

    override func mouseDown(with event: NSEvent) {
        pressed = NSEvent.mouseLocation
        startFrame = window?.frame ?? .zero
        dragged = false
    }

    // Kit can be dragged along the bottom edge of any screen. It stays on the floor of the screen under the pointer.
    override func mouseDragged(with event: NSEvent) {
        guard let start = pressed, let win = window else { return }
        let now = NSEvent.mouseLocation
        if !dragged && hypot(now.x - start.x, now.y - start.y) < 3 { return }
        dragged = true
        var f = startFrame
        f.origin.x += now.x - start.x
        win.setFrame(clamp(f, screen(at: now)), display: true)
    }

    override func mouseUp(with event: NSEvent) {
        if dragged {
            if let x = window?.frame.origin.x { UserDefaults.standard.set(Double(x), forKey: "x") }
        } else if Date().timeIntervalSince(lastOpen) > 1.5 { // a double-click opens one window, not two
            lastOpen = Date()
            onClick()
        }
        pressed = nil
    }
}

// The screen holding a point, or the main one.
@MainActor func screen(at p: NSPoint) -> NSScreen? {
    NSScreen.screens.first { $0.frame.minX <= p.x && p.x < $0.frame.maxX && $0.frame.minY <= p.y && p.y <= $0.frame.maxY } ?? NSScreen.main
}

// The screen whose width holds this x, so a Kit left on a second display goes back to it.
@MainActor func screen(forX x: CGFloat) -> NSScreen? {
    NSScreen.screens.first { $0.frame.minX <= x && x < $0.frame.maxX } ?? NSScreen.main
}

@MainActor func clamp(_ f: NSRect, _ screen: NSScreen?) -> NSRect {
    guard let v = screen?.visibleFrame else { return f }
    var r = f
    r.origin.x = min(max(r.origin.x, v.minX), v.maxX - r.width)
    r.origin.y = v.minY
    return r
}

@MainActor
final class App: NSObject, NSApplicationDelegate, NSMenuDelegate {
    var panel: NSPanel!
    let view = KitView()
    var timer: Timer?
    var asleep = false

    func applicationDidFinishLaunching(_ note: Notification) {
        let saved = UserDefaults.standard.double(forKey: "scale")
        view.scale = saved > 0 ? CGFloat(saved) : 4
        panel = NSPanel(contentRect: .zero, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: false)
        panel.isOpaque = false
        panel.backgroundColor = .clear
        panel.hasShadow = false
        panel.level = .floating
        panel.hidesOnDeactivate = false
        panel.collectionBehavior = [.canJoinAllSpaces, .stationary, .ignoresCycle]
        panel.contentView = view
        view.onClick = openCatalyst
        view.menu = makeMenu()
        place()
        panel.orderFrontRegardless()
        NotificationCenter.default.addObserver(self, selector: #selector(place), name: NSApplication.didChangeScreenParametersNotification, object: nil)
        schedule()
    }

    // The bottom edge of the screen it was left on, above the Dock, where it was left last time.
    @objc func place() {
        let size = NSSize(width: CGFloat(maxW) * view.scale, height: CGFloat(maxH) * view.scale)
        let saved = (UserDefaults.standard.object(forKey: "x") as? Double).map { CGFloat($0) }
        let target = saved.map { screen(forX: $0) } ?? NSScreen.main
        let v = target?.visibleFrame ?? .zero
        let x = saved ?? (v.maxX - size.width - 24)
        panel.setFrame(clamp(NSRect(origin: NSPoint(x: x, y: v.minY), size: size), target), display: true)
        view.frame = NSRect(origin: .zero, size: size)
        view.needsDisplay = true
    }

    // One timer, a few times a minute: blink, sometimes wag, and sleep while nobody is at the Mac.
    func schedule() {
        let t = Timer(timeInterval: 7, repeats: true) { [weak self] _ in MainActor.assumeIsolated { self?.tick() } }
        t.tolerance = 2
        RunLoop.main.add(t, forMode: .common)
        timer = t
    }

    func tick() {
        let away = CGEventSource.secondsSinceLastEventType(.combinedSessionState, eventType: CGEventType(rawValue: ~0)!)
        if away > 300 {
            asleep = true
            view.mood = "sleep"
            return
        }
        if asleep { asleep = false; view.mood = "idle" }
        if view.hovering { return }
        if Int.random(in: 0..<4) == 0 {
            wag(times: 4)
        } else {
            view.mood = "blink"
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.18) { [weak self] in
                if self?.view.hovering == false { self?.view.mood = "idle" }
            }
        }
    }

    func wag(times: Int) {
        guard times > 0, !view.hovering else { view.mood = view.hovering ? "happy" : "idle"; return }
        view.mood = view.mood == "wag" ? "idle" : "wag"
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.25) { [weak self] in self?.wag(times: times - 1) }
    }

    func makeMenu() -> NSMenu {
        let m = NSMenu()
        m.delegate = self
        m.addItem(withTitle: "Open Catalyst", action: #selector(openFromMenu), keyEquivalent: "").target = self
        m.addItem(.separator())
        let size = NSMenuItem(title: "Size", action: nil, keyEquivalent: "")
        let sub = NSMenu()
        for (name, s) in [("Small", 3.0), ("Medium", 4.0), ("Large", 6.0)] {
            let i = sub.addItem(withTitle: name, action: #selector(resize(_:)), keyEquivalent: "")
            i.target = self
            i.tag = Int(s)
        }
        size.submenu = sub
        m.addItem(size)
        let login = m.addItem(withTitle: "Open at Login", action: #selector(toggleLogin), keyEquivalent: "")
        login.target = self
        login.tag = 99
        m.addItem(.separator())
        m.addItem(withTitle: "Hide Kit", action: #selector(hide), keyEquivalent: "").target = self
        return m
    }

    func menuNeedsUpdate(_ menu: NSMenu) {
        menu.item(withTag: 99)?.state = SMAppService.mainApp.status == .enabled ? .on : .off
        if let sub = menu.item(withTitle: "Size")?.submenu {
            for i in sub.items { i.state = CGFloat(i.tag) == view.scale ? .on : .off }
        }
    }

    @objc func openFromMenu() { openCatalyst() }

    // Hide means gone until asked back: out of Login Items too, so it does not return at the next login. Catalyst's
    // Settings (or `catalyst config set desktop on`) brings it back.
    @objc func hide() {
        let a = NSAlert()
        a.messageText = "Hide Kit?"
        a.informativeText = "Kit leaves your desktop and stops opening at login. To bring it back, open Catalyst's Settings, or run: catalyst config set desktop on"
        a.addButton(withTitle: "Hide")
        a.addButton(withTitle: "Cancel")
        NSApp.activate(ignoringOtherApps: true)
        guard a.runModal() == .alertFirstButtonReturn else { return }
        try? SMAppService.mainApp.unregister()
        NSApp.terminate(nil)
    }

    @objc func resize(_ sender: NSMenuItem) {
        view.scale = CGFloat(sender.tag)
        UserDefaults.standard.set(Double(sender.tag), forKey: "scale")
        place()
    }

    // Start at login through macOS's own Login Items, which the person can see and turn off in System Settings.
    @objc func toggleLogin() {
        let s = SMAppService.mainApp
        do {
            if s.status == .enabled { try s.unregister() } else { try s.register() }
        } catch {
            SMAppService.openSystemSettingsLoginItems()
        }
        if s.status == .requiresApproval { SMAppService.openSystemSettingsLoginItems() }
    }

    // A Catalyst already open in a terminal is brought to the front instead of opening another. It is found by its
    // process: a catalyst (or kit) of this user's with a terminal of its own. The app it runs in is the nearest
    // ancestor that is a regular app. Terminal and iTerm2 can also pick the exact window and tab by the terminal's
    // name, which macOS asks the person to allow once; if they say no, the app still comes to the front.
    func focusRunningCatalyst() -> Bool {
        guard let ps = run("/bin/ps", ["-A", "-o", "pid=,ppid=,uid=,tty=,comm="]) else { return false }
        var parent: [Int32: Int32] = [:]
        var found: [(pid: Int32, tty: String)] = []
        for line in ps.split(separator: "\n") {
            let f = line.split(separator: " ", maxSplits: 4, omittingEmptySubsequences: true)
            guard f.count == 5, let pid = Int32(f[0]), let ppid = Int32(f[1]), let uid = UInt32(f[2]) else { continue }
            parent[pid] = ppid // every process, since the chain up to the terminal passes through login, which is root's
            let name = (String(f[4]) as NSString).lastPathComponent
            if uid == getuid() && (name == "catalyst" || name == "kit") && f[3] != "??" {
                found.append((pid, "/dev/" + f[3]))
            }
        }
        for c in found.sorted(by: { $0.pid > $1.pid }) { // the newest first
            var p = c.pid
            for _ in 0..<32 {
                guard let up = parent[p], up > 1 else { break }
                p = up
                if let app = NSRunningApplication(processIdentifier: p), app.activationPolicy == .regular {
                    selectTab(app: app, tty: c.tty)
                    app.activate(options: [.activateAllWindows])
                    return true
                }
            }
        }
        return false
    }

    func selectTab(app: NSRunningApplication, tty: String) {
        let script: String
        switch app.bundleIdentifier {
        case "com.apple.Terminal":
            script = """
            tell application "Terminal"
              repeat with w in windows
                repeat with t in tabs of w
                  if tty of t is "\(tty)" then
                    set selected of t to true
                    set index of w to 1
                    return
                  end if
                end repeat
              end repeat
            end tell
            """
        case "com.googlecode.iterm2":
            script = """
            tell application "iTerm2"
              repeat with w in windows
                repeat with t in tabs of w
                  repeat with s in sessions of t
                    if tty of s is "\(tty)" then
                      select w
                      select t
                      select s
                      return
                    end if
                  end repeat
                end repeat
              end repeat
            end tell
            """
        default:
            return
        }
        var err: NSDictionary?
        NSAppleScript(source: script)?.executeAndReturnError(&err) // a no leaves err set, and the app still comes forward
    }

    func run(_ path: String, _ args: [String]) -> String? {
        let p = Process()
        p.executableURL = URL(fileURLWithPath: path)
        p.arguments = args
        let out = Pipe()
        p.standardOutput = out
        p.standardError = FileHandle.nullDevice
        do { try p.run() } catch { return nil }
        let data = out.fileHandleForReading.readDataToEndOfFile()
        p.waitUntilExit()
        return String(data: data, encoding: .utf8)
    }

    // Catalyst runs in a terminal. A .command file opens in whichever terminal app the person has chosen for them.
    func openCatalyst() {
        if focusRunningCatalyst() {
            view.mood = "happy"
            return
        }
        let fm = FileManager.default
        let home = fm.homeDirectoryForCurrentUser.path
        let found = [home + "/.local/bin/catalyst", "/opt/homebrew/bin/catalyst", "/usr/local/bin/catalyst"].first { fm.isExecutableFile(atPath: $0) }
        guard let bin = found else {
            let install = "curl -fsSL https://raw.githubusercontent.com/theappfoundryco/catalyst/main/get.sh | sh"
            let a = NSAlert()
            a.messageText = "Catalyst is not installed"
            a.informativeText = "Install it in a terminal with:\n\n" + install
            a.addButton(withTitle: "Copy Command")
            a.addButton(withTitle: "Close")
            NSApp.activate(ignoringOtherApps: true)
            if a.runModal() == .alertFirstButtonReturn {
                NSPasteboard.general.clearContents()
                NSPasteboard.general.setString(install, forType: .string)
            }
            return
        }
        let dir = fm.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0].appendingPathComponent("Catalyst Kit")
        try? fm.createDirectory(at: dir, withIntermediateDirectories: true)
        let file = dir.appendingPathComponent("Catalyst.command")
        let quoted = "'" + bin.replacingOccurrences(of: "'", with: "'\\''") + "'"
        let script = "#!/bin/sh\nclear\nexec " + quoted + "\n"
        do {
            try script.write(to: file, atomically: true, encoding: .utf8)
            try fm.setAttributes([.posixPermissions: 0o755], ofItemAtPath: file.path)
        } catch { return }
        NSWorkspace.shared.open(file)
        view.mood = "happy"
    }
}

MainActor.assumeIsolated {
    // `--hide` is how Catalyst turns Kit off: take it out of Login Items and leave, without drawing anything. Catalyst
    // quits a Kit that is already running itself.
    if CommandLine.arguments.contains("--hide") {
        try? SMAppService.mainApp.unregister()
        exit(0)
    }
    let app = NSApplication.shared
    let delegate = App() // the app holds its delegate weakly; this lives as long as run does
    app.delegate = delegate
    app.setActivationPolicy(.accessory)
    app.run()
}
