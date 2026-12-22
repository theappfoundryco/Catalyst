// Command gen draws the desktop Kit's app icon from internal/kit, at every size an .icns holds.
// Run it from the repository root: go run ./desk/gen DIR.iconset
package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go run ./desk/gen DIR.iconset")
		os.Exit(2)
	}
	if err := writeIconset(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
