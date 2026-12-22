# Catalyst Kit

Kit, sitting on the bottom edge of your screen. Click it to open Catalyst, or, when Catalyst is already open, to bring its terminal to the front (in Terminal and iTerm2 also the exact tab, once macOS has asked you to allow it). Drag it along the edge to move it. Right-click for its size, Open at Login and Hide Kit. Hiding also takes it out of Login Items, so it stays gone until you turn it back on from Catalyst's Home tab or with `catalyst config set desktop on`. Uninstalling Catalyst removes it too.

- **Small on purpose.** AppKit only, no web view and no images: Kit is a small grid of pixels drawn in code. It wakes a few times a minute to blink and sometimes wag, sleeps while nobody is at the Mac, and is about 8 MB in memory.
- **Dressed for the weather.** From 15 November to the end of February Kit wears a woolly hat, here and in the terminal. It comes and goes by itself.
- **A snowman, now and then.** In the same months, once or twice an hour while someone is at the Mac, a small snowman builds itself beside Kit and melts, and Kit skates a little turn where it stood. It takes about 13 seconds in a spot barely wider than the two of them, clicks pass through it, and pressing Kit ends it. It never plays while macOS is set to Reduce Motion. The Winter row on Catalyst's home screen (or `catalyst config set winter on|off`) switches it, and Play Winter Scene in Kit's right-click menu plays it once.
- **Nothing hidden.** Open at Login goes through macOS's own Login Items, so it shows in System Settings, General, Login Items, where you can turn it off. It reads nothing from the network.
- **The same Kit, finer.** The desktop Kit is drawn with twice the detail of the terminal's (`Art.swift`), since a terminal's pixels cannot get smaller. The scene is in `Scene.swift`.

It comes with Catalyst on every Mac: the installer and `catalyst update` put it in `~/Applications` (or replace the copy in `/Applications`), and it waits there until you show it from Catalyst's home screen. Its icon is the terminal's Kit, drawn from `internal/kit` by `go run ./desk/gen DIR.iconset`.

To build it yourself on a Mac with Xcode's command line tools (macOS 13 or later):

```bash
make desk                    # builds .cache/desk/Catalyst Kit.app
make desk ARGS=--install     # also copies it to ~/Applications and opens it
```
