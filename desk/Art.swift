// Kit in HD, drawn in code: each pose is a small grid of pixels, twice as fine as the Kit in the terminal.
import AppKit

/// A grid of pixels, 0xAARRGGBB with the colour already multiplied by its alpha. Drawing outside it is ignored.
struct Canvas {
    let w: Int, h: Int
    private(set) var px: [UInt32]

    init(_ w: Int, _ h: Int) {
        self.w = w
        self.h = h
        px = Array(repeating: 0, count: w * h)
    }

    func at(_ x: Int, _ y: Int) -> UInt32 { x >= 0 && y >= 0 && x < w && y < h ? px[y * w + x] : 0 }

    mutating func dot(_ x: Int, _ y: Int, _ rgb: UInt32, alpha: Double = 1) {
        guard x >= 0 && y >= 0 && x < w && y < h && alpha > 0 else { return }
        px[y * w + x] = Canvas.over(Canvas.fade(0xFF00_0000 | rgb, alpha), px[y * w + x])
    }

    mutating func box(_ x0: Int, _ y0: Int, _ x1: Int, _ y1: Int, _ rgb: UInt32) {
        guard x0 <= x1 && y0 <= y1 else { return }
        for y in y0...y1 { for x in x0...x1 { dot(x, y, rgb) } }
    }

    mutating func draw(_ c: Canvas, _ dx: Int, _ dy: Int, alpha: Double = 1) {
        for y in max(0, -dy)..<max(max(0, -dy), min(c.h, h - dy)) {
            for x in max(0, -dx)..<max(max(0, -dx), min(c.w, w - dx)) where c.px[y * c.w + x] != 0 {
                let i = (y + dy) * w + x + dx
                px[i] = Canvas.over(Canvas.fade(c.px[y * c.w + x], alpha), px[i])
            }
        }
    }

    var flipped: Canvas {
        var o = Canvas(w, h)
        for y in 0..<h { for x in 0..<w { o.px[y * w + x] = px[y * w + w - 1 - x] } }
        return o
    }

    /// Each row moved sideways by its own amount.
    func sheared(_ by: (Int) -> Int) -> Canvas {
        var o = Canvas(w, h)
        for y in 0..<h {
            let d = by(y)
            for x in 0..<w where x + d >= 0 && x + d < w { o.px[y * w + x + d] = px[y * w + x] }
        }
        return o
    }

    var image: CGImage? {
        let data = px.withUnsafeBytes { Data($0) } as CFData
        guard let from = CGDataProvider(data: data), let space = CGColorSpace(name: CGColorSpace.sRGB) else { return nil }
        let info = CGBitmapInfo(rawValue: CGImageAlphaInfo.premultipliedFirst.rawValue | CGBitmapInfo.byteOrder32Little.rawValue)
        return CGImage(width: w, height: h, bitsPerComponent: 8, bitsPerPixel: 32, bytesPerRow: w * 4, space: space, bitmapInfo: info,
                       provider: from, decode: nil, shouldInterpolate: false, intent: .defaultIntent)
    }

    private static func fade(_ c: UInt32, _ a: Double) -> UInt32 {
        if a >= 1 { return c }
        let k = UInt32(max(0, a) * 256)
        return (((c >> 24) * k) >> 8) << 24 | ((((c >> 16) & 255) * k) >> 8) << 16 | ((((c >> 8) & 255) * k) >> 8) << 8 | ((c & 255) * k) >> 8
    }

    private static func over(_ s: UInt32, _ d: UInt32) -> UInt32 {
        let k = 255 - (s >> 24)
        if k == 0 || d == 0 { return s }
        var o: UInt32 = 0
        for shift: UInt32 in [0, 8, 16, 24] { o |= min(255, ((s >> shift) & 255) + ((d >> shift) & 255) * k / 255) << shift }
        return o
    }
}

func whole(_ v: Double) -> Int { Int(v.rounded(.toNearestOrEven)) }

/// The colours. The blues, pinks and ink are the terminal Kit's (internal/kit), with a lighter and a darker step.
enum Ink {
    static let blue: UInt32 = 0x3D9BFF, blueLight: UInt32 = 0x6DB8FF, blueDark: UInt32 = 0x2C82E6
    static let paw: UInt32 = 0x1F6FE0, pawDark: UInt32 = 0x1857B8
    static let pink: UInt32 = 0xFFB7A8, cheek: UInt32 = 0xF49A92, nose: UInt32 = 0xFF7F98
    static let ink: UInt32 = 0x0B1B33, white: UInt32 = 0xFFFFFF, whisker: UInt32 = 0xCFE4FF, dream: UInt32 = 0x9DB7D8
    static let wool: UInt32 = 0xFF5A5F, woolLight: UInt32 = 0xFF7A7C, woolDark: UInt32 = 0xD93F4C, woolDeep: UInt32 = 0xA92B3C
    static let cream: UInt32 = 0xFFDDBF, creamLight: UInt32 = 0xFFF1DF, creamDark: UInt32 = 0xE3B48F
    static let blade: UInt32 = 0xE8F1FB, steel: UInt32 = 0x93A6BD
}

/// One pose of Kit.
struct Pose {
    enum Eyes { case open, shut, happy }
    enum Side { case left, right, back }
    var turn = 0            // 0 faces you, 4 is side on
    var side = Side.left    // which way a turned Kit looks
    var eyes = Eyes.open
    var hat = false
    var skates = false
    var stride = 0.0        // where the skating step is, in radians
    var tail = 0.0          // -1 to 1, a wag
    var leaning = false
    var asleep = false

    // The room every pose is drawn in. Kit's body is centred in it, so turning around does not move Kit.
    static let w = 48, h = 31
    static let left = 11, top = 14   // the corner of the ears
    static let bodyW = 30            // from the whiskers to the tail

    func draw() -> Canvas {
        var c = Canvas(Pose.w, Pose.h)
        let ox = Pose.left, oy = Pose.top - (skates ? 3 : 0)
        let back = side == .back
        if !back { drawTail(&c, ox, oy) }
        drawPaws(&c, ox, oy)
        for (i, x) in [3, 18].enumerated() {
            func ear(_ rows: [(Int, Int, Int)], _ colour: (Int, Int) -> UInt32) {
                for (y, a, b) in rows { for k in a...b { c.dot(ox + x + (i == 0 ? k : 4 - k), oy + y, colour(k, a)) } }
            }
            ear([(-3, 1, 1), (-2, 0, 2), (-1, 0, 3), (0, 0, 3), (1, 0, 4), (2, 0, 4), (3, 0, 4), (4, 0, 4)]) { $0 == $1 ? Ink.blueLight : Ink.blue }
            if !back { ear([(-1, 1, 1), (0, 1, 2), (1, 1, 2), (2, 1, 2)]) { _, _ in Ink.pink } }
        }
        for y in 4...14 {
            let inset = y == 14 ? 2 : y == 4 || y == 13 ? 1 : 0
            for x in (2 + inset)...(23 - inset) {
                c.dot(ox + x, oy + y, y >= 13 || x >= 22 ? Ink.blueDark : y <= 5 && x > 3 ? Ink.blueLight : Ink.blue)
            }
        }
        if back {
            for (i, p) in [(12, 14), (12, 13), (12, 12), (13, 11), (13, 10), (12, 9), (11, 8), (11, 7), (12, 6)].enumerated() {
                c.box(ox + p.0, oy + p.1, ox + p.0 + 1, oy + p.1, i < 7 ? Ink.paw : Ink.blueLight)
            }
        } else {
            drawFace(&c, ox, oy)
        }
        if hat { drawHat(&c, ox, oy) }
        if asleep {
            for (x, y, n) in [(36, 9, 4), (42, 3, 5)] {
                c.box(x, y, x + n - 1, y, Ink.dream)
                c.box(x, y + n - 1, x + n - 1, y + n - 1, Ink.dream)
                for k in 1..<(n - 1) { c.dot(x + n - 1 - k, y + k, Ink.dream) }
            }
        }
        if leaning { // forward, feet still, and the face moves as one piece so the eyes keep their shape
            let b = Pose.top - 3
            c = c.sheared { y in
                whole(-4 * (y >= b + 15 ? 0 : y == b + 14 ? 0.25 : y > b ? 0.5 : 0.5 + 0.5 * min(1, Double(b + 1 - y) / 9)))
            }
        }
        return side == .right ? c.flipped : c
    }

    private func drawTail(_ c: inout Canvas, _ ox: Int, _ oy: Int) {
        let sway = Double(whole(tail * 1.4))
        var x = 0, y = 0
        for (px, py, f) in [(23, 13, 0.0), (25, 13, 0), (26, 12, 0), (27, 11, 0), (27, 9, 0.4), (27, 7, 0.8), (28, 5, 1)] {
            x = ox + px + whole(sway * f)
            y = oy + py
            c.box(x, y - 1, x + 1, y + 1, Ink.paw)
        }
        c.box(x, y - 2, x + 1, y - 1, Ink.blueLight)
    }

    private func drawPaws(_ c: inout Canvas, _ ox: Int, _ oy: Int) {
        let step = skates ? whole(sin(stride) * 3) : 0
        for (i, px) in [4, 18].enumerated() {
            let x = ox + px + (i == 0 ? step : -step)
            let y = oy + 15 - (skates && (cos(stride) > 0.3) == (i == 0) ? 1 : 0)
            if skates {
                c.box(x, y - 1, x + 4, y + 1, Ink.creamLight)
                c.box(x, y + 2, x + 4, y + 2, Ink.creamDark)
                c.box(x + 1, y, x + 3, y, Ink.wool)
                c.dot(x + 1, y + 3, Ink.steel)
                c.dot(x + 3, y + 3, Ink.steel)
                c.box(x - 1, y + 4, x + 5, y + 4, Ink.blade)
            } else {
                c.box(x, y, x + 4, y + 1, Ink.paw)
                c.box(x + 1, y, x + 3, y, Ink.blue)
                c.dot(x, y + 1, Ink.pawDark)
                c.dot(x + 4, y + 1, Ink.pawDark)
            }
        }
    }

    private func drawFace(_ c: inout Canvas, _ ox: Int, _ oy: Int) {
        let far: Int? = [6, 4, 3, nil, nil][turn], near = [18, 16, 13, 9, 6][turn]
        for (first, eye) in [(true, far), (false, near)] {
            guard let x = eye else { continue }
            let wide = first && turn == 2 ? 0 : 1
            switch eyes {
            case .open:
                c.box(ox + x, oy + 6, ox + x + wide, oy + 9, Ink.ink)
                c.dot(ox + x + wide, oy + 6, Ink.white)
            case .shut:
                c.box(ox + x - 1, oy + 8, ox + x + wide + 1, oy + 8, Ink.ink)
            case .happy:
                for (dx, y) in [(-1, 8), (0, 7), (1, 7), (2, 8)] { c.dot(ox + x + dx, oy + y, Ink.ink) }
            }
            let cheek = ox + x + (first ? -2 : 2)
            c.box(cheek, oy + 10, cheek + 1, oy + 10, Ink.cheek)
        }
        let n = ox + [12, 10, 7, 3, 1][turn]
        c.box(n, oy + 10, n + 1, oy + 10, Ink.nose)
        if turn < 3 { // no mouth: at this size it reads as a moustache
            c.box(ox, oy + 10, ox + 1, oy + 11, Ink.whisker)
            if turn < 2 { c.box(ox + 24, oy + 10, ox + 25, oy + 11, Ink.whisker) }
        }
    }

    private func drawHat(_ c: inout Canvas, _ ox: Int, _ oy: Int) {
        for (y, a, b) in [(-6, 12, 17), (-5, 10, 18), (-4, 9, 18), (-3, 8, 18), (-2, 8, 18), (-1, 7, 18), (0, 7, 18), (1, 7, 18)] {
            for x in a...b { // ribs two pixels wide, with small stitches on the raised ones
                let raised = (x / 2) % 2 == 1
                var k = raised ? ((x + y) % 2 == 0 ? Ink.woolLight : Ink.wool) : Ink.woolDark
                if x >= b - 1 { k = raised ? Ink.woolDark : Ink.woolDeep }
                if x == a { k = Ink.woolDark }
                c.dot(ox + x, oy + y, k)
            }
        }
        for (y, a, b) in [(-10, 18, 20), (-9, 17, 21), (-8, 16, 22), (-7, 16, 22), (-6, 16, 22), (-5, 17, 21), (-4, 18, 20)] {
            for x in a...b {
                let even = (x + y) % 2 == 0
                var k = x + y < 11 && even ? Ink.creamLight : Ink.cream
                if (y >= -6 && x >= 19) || y == -4 { k = even ? Ink.cream : Ink.creamDark }
                c.dot(ox + x, oy + y, k)
            }
        }
        c.dot(ox + 17, oy - 10, Ink.creamLight)
        c.dot(ox + 22, oy - 5, Ink.creamDark)
        for y in 2...4 {
            for x in 6...19 {
                c.dot(ox + x, oy + y, x == 19 || x % 2 == 0 ? Ink.creamDark : y == 2 ? Ink.creamLight : Ink.cream)
            }
        }
        for x in 7...18 { c.dot(ox + x, oy + 5, Ink.blueDark) } // the shadow under the wool
    }
}
