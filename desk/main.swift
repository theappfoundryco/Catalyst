// Catalyst Kit: Kit sitting on the bottom edge of the screen. Click it to open Catalyst in a terminal.
//
// It is kept small on purpose. AppKit only, no SwiftUI, no web view, no images: Kit is drawn as a few dozen
// rectangles. It wakes a few times a minute to blink, and stays asleep otherwise. Nothing is read from the network.
import AppKit
import ServiceManagement

let maxW = sprites.values.map { $0.map(\.count).max() ?? 0 }.max() ?? 0
let maxH = sprites.values.map(\.count).max() ?? 0

final class KitView: NSView {
    var mood = "idle" { didSet { if mood != oldValue { needsDisplay = true } } }
    var scale: CGFloat = 4
    var onClick: () -> Void = {}
    private var pressed: NSPoint?
    private var dragged = false
    private var tracking: NSTrackingArea?
    var hovering = false

    override var isFlipped: Bool { true }

    override func draw(_ dirtyRect: NSRect) {
        guard let rows = sprites[mood], let ctx = NSGraphicsContext.current?.cgContext else { return }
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
        dragged = false
    }

    // Kit can be dragged along the bottom edge. It stays on the floor.
    override func mouseDragged(with event: NSEvent) {
        guard let start = pressed, let win = window else { return }
        let now = NSEvent.mouseLocation
        if !dragged && abs(now.x - start.x) < 3 { return }
        dragged = true
        var f = win.frame
        f.origin.x += now.x - start.x
        pressed = now
        win.setFrame(clamp(f, win.screen ?? NSScreen.main), display: true)
    }

    override func mouseUp(with event: NSEvent) {
        if dragged {
            if let x = window?.frame.origin.x { UserDefaults.standard.set(Double(x), forKey: "x") }
        } else {
            onClick()
        }
        pressed = nil
    }
}

func clamp(_ f: NSRect, _ screen: NSScreen?) -> NSRect {
    guard let v = screen?.visibleFrame else { return f }
    var r = f
    r.origin.x = min(max(r.origin.x, v.minX), v.maxX - r.width)
    r.origin.y = v.minY
    return r
}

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

    // The bottom edge of the main screen, above the Dock, where it was left last time.
    @objc func place() {
        let screen = NSScreen.main
        let size = NSSize(width: CGFloat(maxW) * view.scale, height: CGFloat(maxH) * view.scale)
        let v = screen?.visibleFrame ?? .zero
        let saved = UserDefaults.standard.object(forKey: "x") as? Double
        let x = saved.map { CGFloat($0) } ?? (v.maxX - size.width - 24)
        panel.setFrame(clamp(NSRect(origin: NSPoint(x: x, y: v.minY), size: size), screen), display: true)
        view.frame = NSRect(origin: .zero, size: size)
        view.needsDisplay = true
    }

    // One timer, a few times a minute: blink, sometimes wag, and sleep while nobody is at the Mac.
    func schedule() {
        let t = Timer(timeInterval: 7, repeats: true) { [weak self] _ in self?.tick() }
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
        m.addItem(withTitle: "Quit Kit", action: #selector(NSApplication.terminate(_:)), keyEquivalent: "")
        return m
    }

    func menuNeedsUpdate(_ menu: NSMenu) {
        menu.item(withTag: 99)?.state = SMAppService.mainApp.status == .enabled ? .on : .off
        if let sub = menu.item(withTitle: "Size")?.submenu {
            for i in sub.items { i.state = CGFloat(i.tag) == view.scale ? .on : .off }
        }
    }

    @objc func openFromMenu() { openCatalyst() }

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

    // Catalyst runs in a terminal. A .command file opens in whichever terminal app the person has chosen for them.
    func openCatalyst() {
        let fm = FileManager.default
        let home = fm.homeDirectoryForCurrentUser.path
        let found = [home + "/.local/bin/catalyst", "/opt/homebrew/bin/catalyst", "/usr/local/bin/catalyst"].first { fm.isExecutableFile(atPath: $0) }
        guard let bin = found else {
            let a = NSAlert()
            a.messageText = "Catalyst is not installed"
            a.informativeText = "Install it in a terminal with:\n\ncurl -fsSL https://raw.githubusercontent.com/theappfoundryco/catalyst/main/get.sh | sh"
            NSApp.activate(ignoringOtherApps: true)
            a.runModal()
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

let app = NSApplication.shared
let delegate = App()
app.delegate = delegate
app.setActivationPolicy(.accessory)
app.run()
