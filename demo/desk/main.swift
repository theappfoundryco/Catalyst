// Draws the desktop Kit for the README, with the app's own Art.swift and Scene.swift, so the pictures are what the app
// draws. shots.py compiles and runs it: main DIR writes one small PNG per picture, a pixel to a pixel.
import AppKit

let out = CommandLine.arguments[1]

func save(_ c: Canvas, _ name: String) {
    guard let image = c.image, let png = NSBitmapImageRep(cgImage: image).representation(using: .png, properties: [:]) else { exit(1) }
    do { try png.write(to: URL(fileURLWithPath: "\(out)/\(name).png")) } catch { exit(1) }
}

// The doctor's cap is only for the README's Kit: on the desktop Kit has no checkup to report.
func capped() -> Canvas {
    var c = Pose().draw()
    let x = Pose.left, y = Pose.top, white: UInt32 = 0xFFFFFF, soft: UInt32 = 0xDCE8F7, shade: UInt32 = 0xB9CCE4
    for (row, a, b) in [(-5, 10, 15), (-4, 9, 16), (-3, 8, 17), (-2, 8, 17), (-1, 7, 18), (0, 7, 18), (1, 7, 18), (2, 7, 18), (3, 7, 18), (4, 8, 17)] {
        c.box(x + a, y + row, x + b, y + row, white)
        c.box(x + b - 1, y + row, x + b, y + row, soft)
    }
    c.box(x + 7, y + 3, x + 18, y + 3, soft)
    c.box(x + 8, y + 4, x + 17, y + 4, shade)
    c.box(x + 12, y - 4, x + 13, y + 1, Ink.wool)
    c.box(x + 10, y - 2, x + 15, y - 1, Ink.wool)
    c.box(x + 8, y + 5, x + 17, y + 5, Ink.blueDark)
    return c
}

save(Pose().draw(), "kit")
save(capped(), "doctor")
save(Pose(hat: true).draw(), "winter")
let scene = Scene()
for i in 0..<Int(Scene.length * 20) {
    let t = Double(i) / 20, k = Scene.kit(t)
    var c = scene.stage(t)
    c.draw(k.pose.draw(), whole(k.x), Scene.h - Pose.h - whole(k.up))
    save(c, String(format: "scene-%03d", i))
}
