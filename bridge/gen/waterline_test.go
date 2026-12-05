// SPDX-License-Identifier: GPL-2.0-only

package gen

import (
	"testing"

	"oblikovati.org/cam/bridge/gcode"
)

// TestGenerateWaterline emits a plunge and walks closed loops back to their start.
func TestGenerateWaterline(t *testing.T) {
	levels := []LevelLoops{
		{Z: 5, Loops: [][]gcode.Vector3{{{X: 0, Y: 0}, {X: 4, Y: 0}, {X: 4, Y: 4}, {X: 0, Y: 4}, {X: 0, Y: 0}}}},
		{Z: 2, Loops: [][]gcode.Vector3{{{X: -1, Y: -1}, {X: 5, Y: -1}, {X: 5, Y: 5}, {X: -1, Y: 5}, {X: -1, Y: -1}}}},
	}
	cmds, err := GenerateWaterline(levels, surfFeeds(), WaterlineParams{ClearanceZ: 20})
	if err != nil {
		t.Fatalf("GenerateWaterline: %v", err)
	}
	plunges := 0
	for _, c := range cmds {
		if _, hasZ := c.Params["Z"]; c.Name == "G1" && hasZ {
			plunges++
		}
	}
	if plunges != 2 { // one plunge per loop / level
		t.Errorf("want 2 plunges (one per level loop), got %d", plunges)
	}
	if !closesLoop(cmds, 0, 0) {
		t.Error("a closed waterline loop must return to its start")
	}
}

// TestGenerateWaterlineOpenContourNotClosed verifies open contours are never blindly closed back
// across the part (#152).
func TestGenerateWaterlineOpenContourNotClosed(t *testing.T) {
	open := []LevelLoops{{Z: 5, Loops: [][]gcode.Vector3{{{X: 0, Y: 0}, {X: 10, Y: 0}, {X: 10, Y: 10}}}}}
	cmds, err := GenerateWaterline(open, surfFeeds(), WaterlineParams{ClearanceZ: 20})
	if err != nil {
		t.Fatalf("GenerateWaterline open: %v", err)
	}
	if closesLoop(cmds, 0, 0) {
		t.Error("an open waterline contour must not emit a closing G1 move back to (0,0)")
	}
}

// TestChainSegmentsBidirectional verifies an open polyline whose segments start in the middle
// chains into one single polyline without splitting (#152).
func TestChainSegmentsBidirectional(t *testing.T) {
	segs := [][2][2]float64{
		{{1, 0}, {2, 0}}, // middle segment first
		{{0, 0}, {1, 0}}, // precedes middle
		{{2, 0}, {3, 0}}, // follows middle
	}
	chains := chainSegments(segs)
	if len(chains) != 1 || len(chains[0]) != 4 {
		t.Fatalf("expected 1 chain of 4 points, got %d chains: %v", len(chains), chains)
	}
}

// TestGenerateWaterlineEmpty errors when nothing intersects.
func TestGenerateWaterlineEmpty(t *testing.T) {
	if _, err := GenerateWaterline(nil, surfFeeds(), WaterlineParams{}); err == nil {
		t.Error("no levels must error")
	}
	if _, err := GenerateWaterline([]LevelLoops{{Z: 1, Loops: [][]gcode.Vector3{{{X: 0}}}}}, surfFeeds(), WaterlineParams{}); err == nil {
		t.Error("only degenerate loops must error")
	}
}

// closesLoop reports whether some cutting move returns to (x, y).
func closesLoop(cmds []gcode.Command, x, y float64) bool {
	for _, c := range cmds {
		if c.Name == "G1" && c.Params["X"] == x && c.Params["Y"] == y {
			if _, hasZ := c.Params["Z"]; !hasZ {
				return true
			}
		}
	}
	return false
}
