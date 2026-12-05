// SPDX-License-Identifier: GPL-2.0-only

package gen

import (
	"testing"

	"oblikovati.org/cam/bridge/geom2d"
)

// TestSlotSinglePass cuts a slot exactly the tool's width as one centreline pass on the boundary.
func TestSlotSinglePass(t *testing.T) {
	cmds, err := GenerateSlot(square(20), []float64{0}, testFeeds, SlotParams{ToolRadius: 2, Width: 4, Climb: true})
	if err != nil {
		t.Fatalf("GenerateSlot: %v", err)
	}
	if got := countPlunges(cmds); got != 1 {
		t.Errorf("a tool-width slot should be one pass, got %d", got)
	}
	// the single pass runs on the boundary centreline → 20×20 = 400.
	if a := cutPolygon(cmds).Area(); !approx(a, 400) {
		t.Errorf("centreline pass area = %g, want 400 (on the boundary)", a)
	}
}

// TestSlotWidePasses cuts a wider slot with symmetric side passes including the centreline.
func TestSlotWidePasses(t *testing.T) {
	// width 10, tool ⌀4 → halfClear = 3; at 0.75 step-over (3mm) → offsets -3,0,3 → 3 passes.
	cmds, err := GenerateSlot(square(40), []float64{0}, testFeeds, SlotParams{ToolRadius: 2, Width: 10, StepOver: 0.75, Climb: true})
	if err != nil {
		t.Fatalf("GenerateSlot: %v", err)
	}
	if got := countPlunges(cmds); got != 3 {
		t.Errorf("wide slot passes = %d, want 3 (centre + two sides)", got)
	}
	// passes run centreline-first (0, -3, +3), so the first pass is the boundary centreline (40×40 = 1600).
	if a := cutPolygon(cmds).Area(); !approx(a, 1600) {
		t.Errorf("first (centreline) pass area = %g, want 1600 (40×40)", a)
	}
	// last pass is the outer flank (+3 → 46×46 = 2116).
	if a := lastLoopArea(cmds); !approx(a, 2116) {
		t.Errorf("final (outer) pass area = %g, want 2116 (46×46)", a)
	}
}

// TestSlotOpenPath checks an open slot walks the polyline without closing back to the start (#148).
func TestSlotOpenPath(t *testing.T) {
	line := geom2d.Polygon{{X: 0, Y: 0}, {X: 30, Y: 0}}
	cmds, err := GenerateSlot(line, []float64{-2}, testFeeds, SlotParams{ToolRadius: 2, Width: 4, Open: true})
	if err != nil {
		t.Fatalf("GenerateSlot open: %v", err)
	}
	var lastX float64
	for _, c := range cmds {
		if c.Name == "G1" {
			if x, ok := c.Params["X"]; ok {
				lastX = x
			}
		}
	}
	if !approx(lastX, 30) {
		t.Errorf("open slot final X = %g, want 30 (must not close back to 0)", lastX)
	}
}

// TestSlotErrors covers the degenerate tool/width cases.
func TestSlotErrors(t *testing.T) {
	if _, err := GenerateSlot(square(20), []float64{0}, testFeeds, SlotParams{ToolRadius: 0, Width: 4}); err == nil {
		t.Error("a zero tool radius must error")
	}
	if _, err := GenerateSlot(square(20), []float64{0}, testFeeds, SlotParams{ToolRadius: 3, Width: 4}); err == nil {
		t.Error("a slot narrower than the tool must error")
	}
	if _, err := GenerateSlot(square(20), []float64{0}, testFeeds, SlotParams{ToolRadius: 2, Width: 8, StepOver: 1.5}); err == nil {
		t.Error("a step-over > 1.0 must error")
	}
}
