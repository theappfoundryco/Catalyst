// The winter scene: a snowman as tall as Kit builds itself right beside Kit and melts, and Kit skates a little turn where
// it stood. About 13 seconds, all of it in a spot barely wider than the two of them, so it never spreads over someone's work.
// Everything is a function of the time since it began, apart from the ice chips, so a slow Mac skips frames and never lags.
import Foundation

/// Kit wears a woolly hat, and may play the scene, from 15 November to the end of February: the same days as in the
/// terminal (kit.Winter).
func isWinter(_ day: Date = Date()) -> Bool {
    let d = Calendar(identifier: .gregorian).dateComponents([.month, .day], from: day)
    guard let month = d.month, let date = d.day else { return false }
    return month == 11 && date >= 15 || month == 12 || month <= 2
}

/// How far t is from a to b, from 0 to 1.
private func part(_ t: Double, _ a: Double, _ b: Double) -> Double { max(0, min(1, (t - a) / (b - a))) }
private func smooth(_ q: Double) -> Double { q * q * (3 - 2 * q) }

/// A fall, then two small bounces, from 1 to 0.
private func bounce(_ t: Double) -> Double {
    if t < 0.55 { return 1 - (t / 0.55) * (t / 0.55) }
    if t < 0.8 { let q = (t - 0.55) / 0.25; return 0.64 * q * (1 - q) }
    let q = (t - 0.8) / 0.2
    return 0.2 * q * (1 - q)
}

final class Scene {
    static let length = 13.0
    static let w = 76, h = 38        // the stage, in Kit's pixels. Its last row is the edge of the screen
    static let home = 28             // where Kit's drawing starts on the stage
    static let farthest = 3          // and how far left it skates
    private static let snowman = 30  // the snowman's middle
    private static let near = 12, far = 69 // the ice and the snow stay between these

    private enum Snow {
        static let white: UInt32 = 0xFFFFFF, soft: UInt32 = 0xE3EEFC, shade: UInt32 = 0xBFD4EE, deep: UInt32 = 0x93B1D6
        static let ice: UInt32 = 0x9CC9F0
    }

    private var flakes: [(x: Double, y: Double, speed: Double, sway: Double)] = (0..<7).map { _ in
        (.random(in: 15..<66), .random(in: 0..<38), .random(in: 5..<8), .random(in: 0..<6))
    }
    private var chips: [(x: Double, y: Double, dx: Double, dy: Double, left: Int)] = []

    /// Kit's pose at t, where it is on the stage, and how high off the ground.
    static func kit(_ t: Double) -> (pose: Pose, x: Double, up: Double) {
        var p = Pose(hat: true)
        let start = Double(home), end = Double(farthest)
        switch t {
        case ..<4.6: // watching the snowman being built
            p.turn = t < 0.7 ? 0 : t < 0.85 ? 1 : 2
            p.eyes = [1.9, 3.3].contains { $0 < t && t < $0 + 0.14 } ? .shut : .open
            p.tail = sin(t * 2.2)
            return (p, start, 0)
        case ..<5.4: // two happy hops
            p.eyes = .happy
            p.tail = sin(t * 9)
            return (p, start, abs(sin((t - 4.6) / 0.4 * .pi)) * 4)
        case ..<7.6: // a last look while it melts
            p.turn = t > 5.7 && t < 7.4 ? 2 : 0
            p.eyes = t > 6.3 && t < 6.44 ? .shut : t < 5.7 ? .happy : .open
            p.tail = sin(t * 2.2)
            return (p, start, 0)
        case ..<8.2: // the skates go on
            p.turn = t < 7.95 ? 0 : 2
            p.skates = t > 7.7
            return (p, start, t < 7.7 ? 2 : 0)
        case ..<9.4: // out
            p.turn = 4
            p.skates = true
            p.leaning = true
            p.stride = t * 7.5
            p.tail = sin(t * 6)
            return (p, start + (end - start) * smooth(part(t, 8.2, 9.4)), 0)
        case ..<10.8: // a spin
            let steps: [(Pose.Side, Int)] = [(.left, 4), (.left, 2), (.left, 0), (.right, 2), (.right, 4), (.back, 0)]
            (p.side, p.turn) = steps[Int((t - 9.4) * 12) % 6]
            p.skates = true
            p.eyes = .happy
            return (p, end, 3 * sin(part(t, 9.4, 10.8) * .pi))
        case ..<12.0: // and back
            p.turn = 4
            p.side = .right
            p.skates = true
            p.leaning = true
            p.stride = t * 7.5
            p.tail = sin(t * 6)
            p.eyes = .happy
            return (p, end + (start - end) * smooth(part(t, 10.8, 12)), 0)
        default: // the skates come off
            p.turn = t < 12.15 ? 2 : 0
            p.side = t < 12.15 ? .right : .left
            p.skates = t < 12.4
            return (p, start, 0)
        }
    }

    /// The stage at t, without Kit, who is in a window of its own in front.
    func stage(_ t: Double) -> Canvas {
        var c = Canvas(Scene.w, Scene.h)
        let floor = Scene.h - 1
        let snowing = min(part(t, 0.4, 1.2), 1 - part(t, 11.5, 12.6))
        for f in flakes {
            let y = (f.y + t * f.speed).truncatingRemainder(dividingBy: Double(Scene.h))
            let x = f.x + sin(t * 0.8 + f.sway) * 2
            c.dot(Int(x), Int(y), Snow.shade, alpha: snowing * 0.75 * min(1, y / 10)) // fading in, not cut off, at the top
        }
        let frozen = min(part(t, 7.7, 8.1), 1 - part(t, 12.2, 12.7)) // the ice grows from its middle, and goes the same way
        if frozen > 0 {
            let mid = (Scene.near + Scene.far) / 2, reach = Int(Double(Scene.far - mid) * frozen)
            for x in (mid - reach)...(mid + reach) where abs(x - mid) < reach - 4 || x % 2 == 0 {
                c.dot(x, floor, (x * 7) % 11 > 1 ? Snow.ice : Ink.blade)
            }
        }
        drawSnowman(&c, t)
        throwChips(&c, t, floor)
        for start in [7.65, 12.35] where t > start && t < start + 0.25 { // a puff as the skates come and go
            let q = (t - start) / 0.25
            for i in 0..<8 {
                let a = Double(i) * 0.79, y = sin(a) < 0 ? whole(Double(floor) - 2 + sin(a) * (1 + q * 3)) : floor - 1
                c.dot(whole(Double(Scene.home + 23) + cos(a) * (8 + q * 7)), y, Snow.white)
            }
        }
        return c
    }

    private func throwChips(_ c: inout Canvas, _ t: Double, _ floor: Int) {
        if t > 8.2 && t < 12 {
            let k = Scene.kit(t), speed = Scene.kit(t - 0.05).x - Scene.kit(t + 0.05).x
            if t > 9.4 && t < 10.8 {
                let m = Bool.random() ? -1.0 : 1
                chips.append((k.x + 23 + m * 12, Double(floor - 1), m * .random(in: 0..<0.9), -.random(in: 0.3..<1.3), 5))
            } else if abs(speed) > 1.2 {
                let away = speed > 0 ? 1.0 : -1
                chips.append((k.x + 23 + away * 11, Double(floor - 1), away * .random(in: 0..<0.9), -.random(in: 0.4..<1.5), 6))
            }
        }
        for i in chips.indices {
            c.dot(whole(chips[i].x), min(floor, whole(chips[i].y)), chips[i].left > 3 ? Snow.white : Snow.ice)
            chips[i].x += chips[i].dx
            chips[i].y += chips[i].dy
            chips[i].dy += 0.28
            chips[i].left -= 1
        }
        chips.removeAll { $0.left <= 0 }
    }

    private func drawBall(_ c: inout Canvas, _ r: Double, _ cx: Double, _ bottom: Double, squash: Double = 1, roll: Double? = nil) {
        let n = Int(r) + 2, left = whole(cx - Double(n)), top = whole(bottom - Double(n) - r * squash)
        for y in 0...(2 * n) {
            for x in 0...(2 * n) {
                let dx = Double(x - n), dy = Double(y - n) / squash
                guard dx * dx + dy * dy <= r * r else { continue }
                let light = (dx * 0.6 + dy * 0.8) / r
                var k = light < -0.15 ? Snow.white : light < 0.35 ? Snow.soft : light < 0.75 ? Snow.shade : Snow.deep
                if (x + y) % 2 == 1 { // a little mixing where two shades meet
                    if abs(light - 0.35) < 0.09 { k = Snow.shade }
                    if abs(light + 0.15) < 0.09 { k = Snow.white }
                }
                c.dot(left + x, top + y, k)
            }
        }
        if let roll, r > 2.5 { // marks that turn, so it is seen to roll
            for q in 0..<3 {
                let a = roll + Double(q) * 2.1, x = left + whole(Double(n) + cos(a) * r * 0.6), y = top + whole(Double(n) + sin(a) * r * 0.6)
                c.dot(x, y, Snow.deep)
                c.dot(x + 1, y, Snow.shade)
            }
        }
    }

    private func drawSnowman(_ c: inout Canvas, _ t: Double) {
        guard t > 0.6 && t < 7.7 else { return }
        var s = Canvas(Scene.w, Scene.h)
        let m = Scene.snowman, mid = Double(m), ground = Double(Scene.h), from = Double(Scene.near) + 1
        // three balls: each starts as a crumb of snow and grows as it rolls, and the second and third hop onto the one before
        let onBase = ground - 10.5, onMiddle = onBase - 7
        for (r, begin, end, rest) in [(6.4, 0.6, 1.5, ground), (4.6, 1.6, 2.2, onBase), (3.6, 2.3, 2.9, onMiddle)] where t > begin {
            let q = part(t, begin, end), hop = rest == ground ? 0 : max(0, (q - 0.4) / 0.6), x = from + (mid - from) * q
            let landing = sin(part(t, end, end + 0.25) * .pi)
            drawBall(&s, 1 + (r - 1) * q, x, ground - (ground - rest) * smooth(hop) - sin(hop * .pi) * 5, squash: 0.95 - 0.12 * landing, roll: q < 1 ? x / 3 : nil)
        }
        let head = whole(onMiddle - 3.6)
        if t > 3.6 { s.dot(m - 2, head - 1, Ink.ink) }
        if t > 3.75 { s.dot(m + 1, head - 1, Ink.ink) }
        if t > 3.9 {
            s.box(m, head, m + 3, head, 0xFF9A3D)
            s.dot(m, head + 1, 0xE0762A)
        }
        for (at, y) in [(4.05, 6), (4.15, 8)] where t > at { s.dot(m, head + y, Ink.ink) }
        if t > 4.3 {
            for side in [-1, 1] {
                let wave = side > 0 && t > 4.6 && t < 5.8 && Int(t * 5) % 2 == 1 ? 1 : 0 // hello
                for i in 0..<4 { s.dot(m + side * (4 + i), head + 7 - i / 2 - (i > 1 ? wave : 0), i % 2 == 1 ? 0x8A5F3E : 0x6B472D) }
                s.dot(m + side * 6, head + 5 - wave, 0x8A5F3E)
            }
        }
        if t > 4.45 {
            for x in -3...3 { s.dot(m + x, head + 3, Ink.blue) }
            for x in -3...3 where x % 2 != 0 { s.dot(m + x, head + 3, Ink.blueDark) }
            s.box(m - 3, head + 4, m - 2, head + 6, Ink.blue)
            s.box(m - 3, head + 7, m - 2, head + 7, Ink.blueLight)
        }
        let melt = smooth(part(t, 6.4, 7.3)), there = 1 - part(t, 7.2, 7.7)
        let hatRest = head - 8
        if melt > 0 { // sink and spread, with the feet on the ground
            let tall = Scene.h - (head - 4), short = max(1, whole(Double(tall) * (1 - melt * 0.95))), wide = 1 + melt * 0.3
            var o = Canvas(Scene.w, Scene.h)
            for y in 0..<short {
                let row = head - 4 + Int((Double(y) + 0.5) * Double(tall) / Double(short))
                for x in 0..<Scene.w {
                    let k = s.at(Int((mid + (Double(x) + 0.5 - mid) / wide).rounded(.down)), row)
                    if k != 0 { o.dot(x, Scene.h - short + y, k & 0xFFFFFF) }
                }
            }
            s = o
        }
        c.draw(s, 0, 0, alpha: there)
        if t > 3 {
            let y = melt > 0 ? whole(Double(hatRest) + Double(Scene.h - 6 - hatRest) * melt) : hatRest - whole(9 * bounce(part(t, 3, 3.5)))
            c.draw(Scene.topHat, m - 5, y, alpha: there * part(t, 3, 3.12))
        }
    }

    private static let topHat: Canvas = {
        var h = Canvas(11, 6)
        h.box(2, 0, 8, 4, 0x2B3447)
        h.box(3, 0, 3, 4, 0x5A6987)
        h.box(4, 0, 6, 4, 0x3E4A63)
        h.box(2, 3, 8, 3, Ink.wool)
        h.dot(8, 3, Ink.woolDark)
        h.box(0, 5, 10, 5, 0x3E4A63)
        return h
    }()
}
