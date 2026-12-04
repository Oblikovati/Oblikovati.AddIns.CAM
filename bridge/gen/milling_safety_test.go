// SPDX-License-Identifier: GPL-2.0-only

package gen

import (
	"testing"

	"oblikovati.org/cam/bridge/geom2d"
)

// TestProfileClimbWindingOutsideCWInsideCCW verifies climb milling winds outside contours CW and
// inside contours CCW under a standard CW spindle (#146).
func TestProfileClimbWindingOutsideCWInsideCCW(t *testing.T) {
	sq := geom2d.Polygon{{X: 0, Y: 0}, {X: 20, Y: 0}, {X: 20, Y: 20}, {X: 0, Y: 20}}
	outClimb := orientForSide(sq, true, SideOutside)
	if outClimb.SignedArea() >= 0 {
		t.Errorf("outside climb must be CW (negative signed area), got %g", outClimb.SignedArea())
	}
	inClimb := orientForSide(sq, true, SideInside)
	if inClimb.SignedArea() <= 0 {
		t.Errorf("inside climb must be CCW (positive signed area), got %g", inClimb.SignedArea())
	}
	outConv := orientForSide(sq, false, SideOutside)
	if outConv.SignedArea() <= 0 {
		t.Errorf("outside conventional must be CCW, got %g", outConv.SignedArea())
	}
}

// TestPocketFinishPassPreservesAllFourIslandWalls verifies island finish rings are not
// self-clipped against themselves (#146).
func TestPocketFinishPassPreservesAllFourIslandWalls(t *testing.T) {
	boundary := geom2d.Polygon{{X: 0, Y: 0}, {X: 40, Y: 0}, {X: 40, Y: 40}, {X: 0, Y: 40}}
	island := geom2d.Polygon{{X: 15, Y: 15}, {X: 25, Y: 15}, {X: 25, Y: 25}, {X: 15, Y: 25}}
	f := buildPocketFinish(boundary, PocketParams{ToolRadius: 2, Islands: []geom2d.Polygon{island}, FinishAllowance: 1})
	cmds := walkPocketFinish(f, -2, testFeeds, true)
	// Island finish ring is [13,27]x[13,27]; verify all 4 corners (13,13), (27,13), (27,27), (13,27) are visited.
	want := map[[2]int]bool{{13, 13}: false, {27, 13}: false, {27, 27}: false, {13, 27}: false}
	for _, c := range cmds {
		if c.Name == "G1" || c.Name == "G0" {
			x, hasX := c.Params["X"]
			y, hasY := c.Params["Y"]
			if hasX && hasY {
				k := [2]int{int(x + 0.5), int(y + 0.5)}
				if _, ok := want[k]; ok {
					want[k] = true
				}
			}
		}
	}
	for corner, seen := range want {
		if !seen {
			t.Errorf("island finish pass dropped corner %v", corner)
		}
	}
}

// TestZigzagConnectorClearRejectsConcavePeninsula verifies connectorClear refuses straight links
// across the solid peninsula of a U-shaped concave pocket (#146).
func TestZigzagConnectorClearRejectsConcavePeninsula(t *testing.T) {
	// U-shaped inset pocket: left arm x=[0,10], right arm x=[20,30], bottom bar y=[0,10].
	uShape := geom2d.Polygon{
		{X: 0, Y: 0}, {X: 30, Y: 0}, {X: 30, Y: 30}, {X: 20, Y: 30},
		{X: 20, Y: 10}, {X: 10, Y: 10}, {X: 10, Y: 30}, {X: 0, Y: 30},
	}
	// Link across the solid peninsula between (10,25) and (20,25) lies completely outside uShape.
	if connectorClear(geom2d.Point2{X: 10, Y: 25}, geom2d.Point2{X: 20, Y: 25}, uShape, nil) {
		t.Error("connectorClear must reject chord crossing outside concave U-pocket peninsula")
	}
	// Link along the left arm boundary (0,15)->(0,20) stays on boundary and must be allowed.
	if !connectorClear(geom2d.Point2{X: 0, Y: 15}, geom2d.Point2{X: 0, Y: 20}, uShape, nil) {
		t.Error("connectorClear should allow link along pocket boundary")
	}
}

// TestPocketValidationRejectsInvalidParams verifies StepOver > 1 and FinishAllowance < 0 error (#146).
func TestPocketValidationRejectsInvalidParams(t *testing.T) {
	sq := geom2d.Polygon{{X: 0, Y: 0}, {X: 20, Y: 0}, {X: 20, Y: 20}, {X: 0, Y: 20}}
	if _, err := GeneratePocket(sq, []float64{-2}, testFeeds, PocketParams{ToolRadius: 2, StepOver: 1.5}); err == nil {
		t.Error("StepOver > 1.0 must error")
	}
	if _, err := GeneratePocket(sq, []float64{-2}, testFeeds, PocketParams{ToolRadius: 2, FinishAllowance: -1}); err == nil {
		t.Error("FinishAllowance < 0 must error")
	}
}
