package main

import "testing"

// Kit fills the tile's 10% safe area by its longer side, and the tile's corners are see-through.
func TestIconKeepsKitInTheSafeArea(t *testing.T) {
	img := Icon(1024)
	if a := img.NRGBAAt(2, 2).A; a != 0 {
		t.Fatalf("the corner should be see-through, alpha %d", a)
	}
	minX, maxX := 1024, -1
	for y := 0; y < 1024; y++ {
		for x := 0; x < 1024; x++ {
			c := img.NRGBAAt(x, y)
			if c.A == 255 && int(c.R)+int(c.G)+int(c.B) > 200 { // Kit is far brighter than the navy tile
				minX, maxX = min(minX, x), max(maxX, x)
			}
		}
	}
	if minX != 182 || maxX != 841 { // 100 + 82.4 to 924 - 82.4
		t.Fatalf("Kit spans x %d to %d, want 182 to 841", minX, maxX)
	}
	if s := Icon(16); s.Bounds().Dx() != 16 {
		t.Fatal("the 16 px icon is the wrong size")
	}
}
