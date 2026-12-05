// SPDX-License-Identifier: GPL-2.0-only

package dressup

import (
	"math"
	"testing"

	"oblikovati.org/cam/bridge/gcode"
)

// TestTagsVerticalBridgeAndToolRadius checks holding tags emit explicit vertical Z lifts (not
// diagonal ramps), widen spans by 2*ToolRadius, and stay aligned across multiple Z passes (#155).
func TestTagsVerticalBridgeAndToolRadius(t *testing.T) {
	// Single 40mm edge at Z=-4 with 1 tab of Width=4, ToolRadius=2 → bridge spans [16, 24] at Z=-2.
	p := gcode.Path{Commands: []gcode.Command{
		gcode.NewCommand("G0", map[string]float64{"X": 0, "Y": 0, "Z": 5}),
		gcode.NewCommand("G1", map[string]float64{"Z": -4, "F": 100}),
		gcode.NewCommand("G1", map[string]float64{"X": 40, "Y": 0, "F": 400}),
	}}
	out := ApplyTags(p, TagParams{Count: 1, Width: 4, Height: 2, ToolRadius: 2})
	// Look for explicit vertical lift G1 Z-2 (no X/Y) before the horizontal bridge to X=24 at Z=-2.
	sawLift, sawBridge, sawDrop := false, false, false
	for _, c := range out.Commands {
		if c.Name != "G1" {
			continue
		}
		_, hasX := c.Params["X"]
		z, hasZ := c.Params["Z"]
		if !hasX && hasZ && math.Abs(z-(-2)) < 1e-6 {
			sawLift = true
		}
		if hasX && hasZ && math.Abs(c.Params["X"]-24) < 1e-6 && math.Abs(z-(-2)) < 1e-6 {
			sawBridge = true
		}
		if !hasX && hasZ && math.Abs(z-(-4)) < 1e-6 && sawBridge {
			sawDrop = true
		}
	}
	if !sawLift || !sawBridge || !sawDrop {
		t.Errorf("expected explicit vertical lift, flat bridge at X=24 Z=-2, and vertical drop: lift=%v bridge=%v drop=%v",
			sawLift, sawBridge, sawDrop)
	}
}

// TestLeadOutSweeps90DegForward checks lead-out places its exit point forward (+dx*r) instead of
// backward (-dx*r, which caused a 270° three-quarter circle) (#155).
func TestLeadOutSweeps90DegForward(t *testing.T) {
	// Cut along +X from (0,0) to (20,0), SideLeft (+1), Radius=2:
	// Lead-out centre is (20, 2); 90° CCW exit ends at (22, 2), NOT (18, 2).
	p := gcode.Path{Commands: []gcode.Command{
		gcode.NewCommand("G0", map[string]float64{"X": 0, "Y": 0, "Z": 5}),
		gcode.NewCommand("G1", map[string]float64{"Z": -2, "F": 100}),
		gcode.NewCommand("G1", map[string]float64{"X": 20, "Y": 0, "F": 400}),
		gcode.NewCommand("G0", map[string]float64{"Z": 5}),
	}}
	out := ApplyLeadInOut(p, LeadInOutParams{Radius: 2, Side: SideLeft})
	var arcs []gcode.Command
	for _, c := range out.Commands {
		if c.Name == "G2" || c.Name == "G3" {
			arcs = append(arcs, c)
		}
	}
	if len(arcs) != 2 {
		t.Fatalf("want 2 lead arcs (in + out), got %d", len(arcs))
	}
	exitArc := arcs[1]
	if math.Abs(exitArc.Params["X"]-22) > 1e-6 || math.Abs(exitArc.Params["Y"]-2) > 1e-6 {
		t.Errorf("lead-out exit = (%g,%g), want (22,2) (90° forward arc, not 270° backward)",
			exitArc.Params["X"], exitArc.Params["Y"])
	}
}

// TestDogboneAdaptiveLengthAndFullCircleArc checks adaptive relief length from ToolRadius and
// full 360° arcAngle == 2π (#155).
func TestDogboneAdaptiveLengthAndFullCircleArc(t *testing.T) {
	m := arcMove(gcode.Vector3{X: 1, Y: 0}, gcode.Vector3{X: 1, Y: 0}, -1, 0, true)
	if got := m.arcAngle(); math.Abs(got-2*math.Pi) > 1e-6 {
		t.Errorf("full-circle arcAngle = %g, want 2π", got)
	}
	// 90° corner with ToolRadius=3 → adaptive dogbone reach = 3*(sqrt(2)-1) ≈ 1.24264 mm.
	k := newKink(
		straightMove(gcode.Vector3{X: 0, Y: 0}, gcode.Vector3{X: 10, Y: 0}),
		straightMove(gcode.Vector3{X: 10, Y: 0}, gcode.Vector3{X: 10, Y: 10}),
	)
	got := adaptiveBoneLength(k, DogboneParams{Style: StyleDogbone, ToolRadius: 3})
	want := 3 * (math.Sqrt2 - 1)
	if math.Abs(got-want) > 1e-6 {
		t.Errorf("adaptive 90° dogbone length = %g, want %g", got, want)
	}
}
