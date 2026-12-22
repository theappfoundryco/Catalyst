// Catalyst Kit: Kit sitting on the bottom edge of the screen. Click it to open Catalyst in a terminal.
//
// It is kept small on purpose. AppKit only, no SwiftUI, no web view, no images: Kit is a small grid of pixels, drawn in
// code (Art.swift). It wakes a few times a minute to blink, and stays asleep otherwise. In winter it now and then plays
// a short scene with a snowman (Scene.swift). Nothing is read from the network.
import AppKit
import ServiceManagement

// What Catalyst sends a running Kit when the winter scene is switched on or off, or asked for. See --winter below.
let winterNews = Notification.Name("co.theappfoundry.catalyst.kit.winter")
let winterKey = "winter"

/// A window's worth of pixels, scaled up without smoothing and standing on the bottom edge.
@MainActor
class PixelView: NSView {
    var unit: CGFloat = 2 // points to one of Kit's pixels
    var shift: CGFloat = 0
    override var isFlipped: Bool { false }

    func picture() -> Canvas? { nil }

    override func draw(_ dirtyRect: NSRect) {
        guard let c = picture(), let image = c.image, let ctx = NSGraphicsContext.current?.cgContext else { return }
        ctx.interpolationQuality = .none
        ctx.draw(image, in: CGRect(x: shift, y: 0, width: CGFloat(c.w) * unit, height: CGFloat(c.h) * unit))
    }
}

/// The snowman, the snow and the ice, in a window clicks pass through.
@MainActor
final class StageView: PixelView {
    var canvas: Canvas? { didSet { needsDisplay = true } }
    override func picture() -> Canvas? { canvas }
}

@MainActor
final class KitView: PixelView {
    var mood = "idle" { didSet { if mood != oldValue { needsDisplay = true } } }
    var wag = 0.0 { didSet { if wag != oldValue { needsDisplay = true } } }
    var acting: Pose? { didSet { needsDisplay = true } } // the pose in the winter scene, which goes before the mood
    var onPress: () -> Void = {}
    var onClick: () -> Void = {}
    private var pressed: NSPoint?
    private var startFrame: NSRect = .zero
    private var dragged = false
    private var lastOpen = Date.distantPast
    private var tracking: NSTrackingArea?
    var hovering = false

    override func picture() -> Canvas? {
        if let acting { return acting.draw() }
        var p = Pose(hat: isWinter(), tail: wag)
        switch mood {
        case "blink": p.eyes = .shut
        case "happy": p.eyes = .happy
        case "sleep":
            p.eyes = .shut
            p.asleep = true
        default: break
        }
        return p.draw()
    }

    /// Where Kit's body is in the view. The room around it is for turning and skating.
    var body: NSRect {
        NSRect(x: CGFloat(Pose.left) * unit, y: 0, width: CGFloat(Pose.bodyW) * unit, height: CGFloat(Pose.h) * unit)
    }

    override func updateTrackingAreas() {
        if let t = tracking { removeTrackingArea(t) }
        let t = NSTrackingArea(rect: body, options: [.mouseEnteredAndExited, .activeAlways], owner: self)
        addTrackingArea(t)
        tracking = t
    }

    override func mouseEntered(with event: NSEvent) { hovering = true; mood = "happy" }
    override func mouseExited(with event: NSEvent) { hovering = false; mood = "idle" }
    override func acceptsFirstMouse(for event: NSEvent?) -> Bool { true }

    override func mouseDown(with event: NSEvent) {
        onPress() // a scene stops first, with Kit back where it sat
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
        win.setFrame(clamp(f, screen(at: now), body), display: true)
    }

    override func mouseUp(with event: NSEvent) {
        if dragged {
            if let x = window?.frame.origin.x { UserDefaults.standard.set(Double(x + body.minX), forKey: "x") }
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

// Kit's window kept so that its body is on the screen. The empty room around it may hang over the edge.
@MainActor func clamp(_ f: NSRect, _ screen: NSScreen?, _ body: NSRect) -> NSRect {
    guard let v = screen?.visibleFrame else { return f }
    var r = f
    r.origin.x = min(max(r.origin.x, v.minX - body.minX), v.maxX - body.maxX)
    r.origin.y = v.minY
    return r
}

@MainActor
final class App: NSObject, NSApplicationDelegate, NSMenuDelegate, NSMenuItemValidation {
    var panel: NSPanel!
    let view = KitView()
    var timer: Timer?
    var asleep = false
    // The winter scene, while it plays
    var scene: Scene?
    var stage: NSPanel?
    let stageView = StageView()
    var sceneTimer: Timer?
    var sceneStart = Date()
    var sceneHome = NSPoint.zero
    var mirrored = false
    var nextScene = App.soon()

    // Once or twice an hour, and never twice at the same distance.
    static func soon() -> Date { Date().addingTimeInterval(.random(in: 30 * 60...60 * 60)) }

    func applicationDidFinishLaunching(_ note: Notification) {
        let saved = UserDefaults.standard.double(forKey: "scale")
        view.unit = (saved > 0 ? CGFloat(saved) : 4) / 2 // sizes were saved for a Kit with pixels twice as big
        panel = makePanel(view)
        view.onClick = { [weak self] in self?.openCatalyst() }
        view.onPress = { [weak self] in self?.endScene() }
        view.menu = makeMenu()
        place()
        panel.orderFrontRegardless()
        NotificationCenter.default.addObserver(self, selector: #selector(place), name: NSApplication.didChangeScreenParametersNotification, object: nil)
        // Kit is never the active app, so news must not wait until it is
        DistributedNotificationCenter.default().addObserver(self, selector: #selector(heardWinter(_:)), name: winterNews, object: nil, suspensionBehavior: .deliverImmediately)
        schedule()
    }

    func makePanel(_ content: NSView) -> NSPanel {
        let p = NSPanel(contentRect: .zero, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: false)
        p.isOpaque = false
        p.backgroundColor = .clear
        p.hasShadow = false
        p.level = .floating
        p.hidesOnDeactivate = false
        p.isReleasedWhenClosed = false
        p.collectionBehavior = [.canJoinAllSpaces, .stationary, .ignoresCycle]
        p.contentView = content
        return p
    }

    // The bottom edge of the screen it was left on, above the Dock, where it was left last time.
    @objc func place() {
        endScene()
        let size = NSSize(width: CGFloat(Pose.w) * view.unit, height: CGFloat(Pose.h) * view.unit)
        let saved = (UserDefaults.standard.object(forKey: "x") as? Double).map { CGFloat($0) }
        let target = saved.map { screen(forX: $0) } ?? NSScreen.main
        let v = target?.visibleFrame ?? .zero
        let x = saved ?? (v.maxX - 40 * view.unit - 24)
        view.frame = NSRect(origin: .zero, size: size)
        panel.setFrame(clamp(NSRect(origin: NSPoint(x: x - view.body.minX, y: v.minY), size: size), target, view.body), display: true)
        view.updateTrackingAreas()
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
        if scene != nil { return }
        let away = CGEventSource.secondsSinceLastEventType(.combinedSessionState, eventType: CGEventType(rawValue: ~0)!)
        if away > 300 {
            asleep = true
            view.mood = "sleep"
            return
        }
        if asleep { asleep = false; view.mood = "idle" }
        if view.hovering { return }
        if Date() >= nextScene {
            // A switch that was never touched is on. Wait for someone to be there to see it.
            if away < 60 && UserDefaults.standard.object(forKey: winterKey) as? Bool ?? true && playScene() { return }
        }
        if Int.random(in: 0..<4) == 0 {
            wag()
        } else {
            view.mood = "blink"
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.18) { [weak self] in
                if self?.view.hovering == false { self?.view.mood = "idle" }
            }
        }
    }

    // Two sways of the tail.
    func wag(_ step: Int = 1) {
        guard step < 12, !view.hovering, scene == nil else { view.wag = 0; return }
        view.wag = sin(Double(step) / 12 * 4 * .pi)
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.09) { [weak self] in self?.wag(step + 1) }
    }

    // MARK: the winter scene

    @objc func heardWinter(_ note: Notification) {
        if note.object as? String == "off" { endScene() } else { playScene() }
    }

    @objc func playFromMenu() { playScene() }

    var canPlay: Bool { scene == nil && isWinter() && !NSWorkspace.shared.accessibilityDisplayShouldReduceMotion && panel.isVisible }

    /// Starts the scene from where Kit sits. It plays toward the side with room, so near the left edge it is mirrored.
    @discardableResult
    func playScene() -> Bool {
        guard canPlay, NSEvent.pressedMouseButtons == 0, let s = screen(forX: panel.frame.midX) else { return false }
        nextScene = App.soon()
        asleep = false
        view.mood = "idle"
        view.wag = 0
        let u = view.unit, reach = CGFloat(Scene.home - Scene.farthest) * u
        sceneHome = panel.frame.origin
        let left = sceneHome.x + view.body.minX - s.visibleFrame.minX, right = s.visibleFrame.maxX - sceneHome.x - view.body.maxX
        mirrored = left < reach && right > left
        // the stage, cut to this screen so it never shows on the one beside it
        let before = CGFloat(mirrored ? Scene.w - Scene.home - Pose.w : Scene.home) * u
        let whole = NSRect(x: sceneHome.x - before, y: sceneHome.y, width: CGFloat(Scene.w) * u, height: CGFloat(Scene.h) * u)
        let seen = whole.intersection(s.frame)
        guard !seen.isEmpty else { return false }
        let p = makePanel(stageView)
        p.ignoresMouseEvents = true
        stageView.unit = u
        stageView.shift = whole.minX - seen.minX
        p.setFrame(seen, display: false)
        p.order(.below, relativeTo: panel.windowNumber)
        stage = p
        scene = Scene()
        sceneStart = Date()
        let t = Timer(timeInterval: 1.0 / 20, repeats: true) { [weak self] _ in MainActor.assumeIsolated { self?.act() } }
        RunLoop.main.add(t, forMode: .common)
        sceneTimer = t
        act()
        return true
    }

    /// One frame: Kit's own window moves, so Kit can still be clicked, and the stage behind it is drawn again.
    func act() {
        guard let scene else { return }
        let t = Date().timeIntervalSince(sceneStart)
        guard t >= 0 && t < Scene.length else { endScene(); return }
        var (pose, x, up) = Scene.kit(t)
        if mirrored && pose.side != .back && pose.turn > 0 { pose.side = pose.side == .left ? .right : .left }
        view.acting = pose
        let along = CGFloat(x.rounded() - Double(Scene.home)) * view.unit
        panel.setFrameOrigin(NSPoint(x: sceneHome.x + (mirrored ? -along : along), y: sceneHome.y + CGFloat(up.rounded()) * view.unit))
        let c = scene.stage(t)
        stageView.canvas = mirrored ? c.flipped : c
    }

    /// Ends the scene, finished or not. Kit sits down where it started.
    func endScene() {
        guard scene != nil else { return }
        scene = nil
        sceneTimer?.invalidate()
        sceneTimer = nil
        stage?.orderOut(nil)
        stage?.contentView = nil
        stage = nil
        stageView.canvas = nil
        view.acting = nil
        panel.setFrameOrigin(sceneHome)
        view.hovering = view.body.offsetBy(dx: sceneHome.x, dy: sceneHome.y).contains(NSEvent.mouseLocation)
        view.mood = view.hovering ? "happy" : "idle"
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
        let play = m.addItem(withTitle: "Play Winter Scene", action: #selector(playFromMenu), keyEquivalent: "")
        play.target = self
        play.tag = 98
        let login = m.addItem(withTitle: "Open at Login", action: #selector(toggleLogin), keyEquivalent: "")
        login.target = self
        login.tag = 99
        m.addItem(.separator())
        m.addItem(withTitle: "Hide Kit", action: #selector(hide), keyEquivalent: "").target = self
        return m
    }

    func menuNeedsUpdate(_ menu: NSMenu) {
        menu.item(withTag: 99)?.state = SMAppService.mainApp.status == .enabled ? .on : .off
        menu.item(withTag: 98)?.isHidden = !isWinter()
        if let sub = menu.item(withTitle: "Size")?.submenu {
            for i in sub.items { i.state = CGFloat(i.tag) == view.unit * 2 ? .on : .off }
        }
    }

    // Greyed out while the scene plays, and when macOS is set to Reduce Motion.
    func validateMenuItem(_ item: NSMenuItem) -> Bool { item.tag == 98 ? canPlay : true }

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
        endScene()
        view.unit = CGFloat(sender.tag) / 2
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
    // `--winter on|off` is Catalyst's switch for the winter scene. It is saved with Kit's own settings, and a running
    // Kit is told: on plays the scene at once, so it is seen. Exit code 3 says macOS is set to Reduce Motion, which wins.
    if let i = CommandLine.arguments.firstIndex(of: "--winter") {
        let word = CommandLine.arguments.dropFirst(i + 1).first ?? ""
        guard word == "on" || word == "off" else { exit(2) }
        UserDefaults.standard.set(word == "on", forKey: winterKey)
        UserDefaults.standard.synchronize()
        DistributedNotificationCenter.default().postNotificationName(winterNews, object: word, userInfo: nil, deliverImmediately: true)
        exit(word == "on" && NSWorkspace.shared.accessibilityDisplayShouldReduceMotion ? 3 : 0)
    }
    let app = NSApplication.shared
    let delegate = App() // the app holds its delegate weakly; this lives as long as run does
    app.delegate = delegate
    app.setActivationPolicy(.accessory)
    app.run()
}
