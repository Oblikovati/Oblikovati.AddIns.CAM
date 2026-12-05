// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"math"
	"testing"

	"oblikovati.org/cam/bridge/gcode"
)

// TestParseCommandNNumbersCompactAndComments verifies N-numbered lines (Fanuc/Haas/Heidenhain),
// compact words, semicolon comments, and modal coordinate lines parse cleanly (#158).
func TestParseCommandNNumbersCompactAndComments(t *testing.T) {
	c1 := gcode.ParseCommand("N10 G0 X10 Y20 ; rapid")
	if c1.Name != "G0" || c1.Params["X"] != 10 || c1.Params["Y"] != 20 {
		t.Errorf("N-numbered line parsed as %+v, want G0 X10 Y20", c1)
	}
	c2 := gcode.ParseCommand("G1X5.5Y-3.2F400(cut)")
	if c2.Name != "G1" || c2.Params["X"] != 5.5 || c2.Params["Y"] != -3.2 || c2.Params["F"] != 400 {
		t.Errorf("compact line parsed as %+v", c2)
	}
	c3 := gcode.ParseCommand("X12 Y34")
	if c3.Name != "" || c3.Params["X"] != 12 || c3.Params["Y"] != 34 {
		t.Errorf("modal line parsed as %+v, want empty Name with X12 Y34", c3)
	}
	// Path extraction on N-numbered Fanuc G-code must yield motion points, not 0.
	pts := toolpathFromGCode("N10 G0 X0 Y0 Z10\nN20 G1 Z-2 F100\nN30 G1 X20 Y0 F400\n")
	if len(pts) < 3 {
		t.Errorf("Fanuc N-numbered G-code yielded %d points, want >=3", len(pts))
	}
}

// TestSimulatorArcInterpolationAndRapidCrash checks G2/G3 arcs are interpolated (not chords)
// and G0 rapid moves through solid stock are flagged as rapid collisions (#158).
func TestSimulatorArcInterpolationAndRapidCrash(t *testing.T) {
	// Full 360° G3 circle of radius 5 about (0,0) starting at (5,0) must emit >4 path points
	// reaching (-5, 0) on the opposite side (chord would stay at (5,0) with 0 length).
	pts := toolpathFromGCode("G0 X5 Y0 Z0\nG3 X5 Y0 I-5 J0 Z-2 F200\n")
	if len(pts) < 8 {
		t.Fatalf("full 360° G3 helix produced only %d points, want >=8", len(pts))
	}
	minX := math.Inf(1)
	for _, p := range pts {
		if p.X < minX {
			minX = p.X
		}
	}
	if minX > -4.5 {
		t.Errorf("360° G3 helix minX = %g, want near -5 (arc was not interpolated)", minX)
	}

	// G0 rapid move straight through solid stock [0,10]^3 must be flagged by sweepMoveChecksRapid.
	g := NewVoxelGrid(gcode.Vector3{X: 0, Y: 0, Z: 0}, gcode.Vector3{X: 10, Y: 10, Z: 10}, 1.0)
	crash := voxelMove{
		cutter: Cutter{Shape: CutterFlat, Radius: 1, Height: 10},
		from:   gcode.Vector3{X: -2, Y: 5, Z: 5},
		to:     gcode.Vector3{X: 12, Y: 5, Z: 5},
		rapid:  true,
	}
	if !sweepMoveChecksRapid(g, crash) {
		t.Error("G0 rapid move through occupied stock must be flagged as a rapid collision")
	}
	safe := crash
	safe.from.Z, safe.to.Z = 15, 15
	if sweepMoveChecksRapid(g, safe) {
		t.Error("G0 rapid move above stock must not be flagged as a collision")
	}
}

// TestEstimateMinutesArcAndG95Tapping verifies arc lengths and G95 per-rev feed scaling (#158).
func TestEstimateMinutesArcAndG95Tapping(t *testing.T) {
	tc := ToolController{SpindleSpeed: 1000, HorizFeed: 1000, HorizRapid: 3000}
	// Semicircle of radius 10 (length = 10π ≈ 31.4159 mm) at F=1000 mm/min → ~0.0314 min (chord would be 0.02).
	arcPath := gcode.NewPath([]gcode.Command{
		gcode.NewCommand("G0", map[string]float64{"X": 10, "Y": 0, "Z": 0}),
		gcode.NewCommand("G3", map[string]float64{"X": -10, "Y": 0, "I": -10, "J": 0, "F": 1000}),
	})
	arcMin := pathMinutes(arcPath, tc)
	if math.Abs(arcMin-10*math.Pi/1000) > 1e-4 {
		t.Errorf("semicircle time = %g min, want %g min", arcMin, 10*math.Pi/1000)
	}

	// G95 tapping at F=1.0 mm/rev, S=1000 rpm → effective 1000 mm/min, 10 mm plunge+retract = 0.02 min (not 20 min!).
	tapPath := gcode.NewPath([]gcode.Command{
		gcode.NewCommand("G95", nil),
		gcode.NewCommand("G0", map[string]float64{"X": 0, "Y": 0, "Z": 10}),
		gcode.NewCommand("G1", map[string]float64{"Z": 0, "F": 1.0}),
		gcode.NewCommand("G1", map[string]float64{"Z": 10, "F": 1.0}),
		gcode.NewCommand("G94", nil),
	})
	tapMin := pathMinutes(tapPath, tc)
	if tapMin > 0.1 {
		t.Errorf("G95 tapping time = %g min, want ~0.02 min (must multiply F by SpindleSpeed)", tapMin)
	}
}
