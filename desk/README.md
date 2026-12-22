# Catalyst Kit

Kit, sitting on the bottom edge of your screen. Click it to open Catalyst, or, when Catalyst is already open, to bring its terminal to the front (in Terminal and iTerm2 also the exact tab, once macOS has asked you to allow it). Drag it along the edge to move it. Right-click for its size, Open at Login and Hide Kit. Hiding also takes it out of Login Items, so it stays gone until you turn it back on from Catalyst's Home tab or with `catalyst config set desktop on`. Uninstalling Catalyst removes it too.

- **Small on purpose.** AppKit only, no web view and no images: Kit is a few dozen rectangles. It wakes a few times a minute to blink and sometimes wag, sleeps while nobody is at the Mac, and is about 9 MB in memory.
- **Dressed for the weather.** From 15 November to the end of February Kit wears a woolly hat, here and in the terminal. It comes and goes by itself.
- **Nothing hidden.** Open at Login goes through macOS's own Login Items, so it shows in System Settings, General, Login Items, where you can turn it off. It reads nothing from the network.
- **Same Kit.** `Sprites.swift` is generated from `internal/kit` by `go run ./desk/gen`, and a test fails if they drift apart.

It comes with Catalyst on every Mac: the installer and `catalyst update` put it in `~/Applications` (or replace the copy in `/Applications`), and it waits there until you show it from Catalyst's home screen. Its icon is drawn from the same pixels by `go run ./desk/gen -icon DIR`.

To build it yourself on a Mac with Xcode's command line tools (macOS 13 or later):

```bash
make desk                    # builds .cache/desk/Catalyst Kit.app
make desk ARGS=--install     # also copies it to ~/Applications and opens it
```
