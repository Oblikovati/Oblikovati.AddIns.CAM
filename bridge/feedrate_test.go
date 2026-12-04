// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"testing"

	"oblikovati.org/cam/bridge/gcode"
	"oblikovati.org/cam/bridge/gen"
)

// TestApplyFeedRatesAssignsMissingAndPreservesExplicit verifies vertical/horizontal feed assignment,
// rapid omission, explicit-F preservation, and G95 feed-per-rev preservation (#139).
func TestApplyFeedRatesAssignsMissingAndPreservesExplicit(t *testing.T) {
	tc := ToolController{VertFeed: 120, HorizFeed: 480}
	in := gcode.NewPath([]gcode.Command{
		gcode.NewCommand("G0", map[string]float64{"X": 0, "Y": 0, "Z": 10}),
		gcode.NewCommand("G1", map[string]float64{"Z": -2}),
		gcode.NewCommand("G1", map[string]float64{"X": 10, "Y": 0}),
		gcode.NewCommand("G2", map[string]float64{"X": 0, "Y": 10, "I": 0, "J": 5}),
		gcode.NewCommand("G1", map[string]float64{"X": 5, "F": 999}),
		gcode.NewCommand("G95", nil),
		gcode.NewCommand("G84", map[string]float64{"X": 0, "Y": 0, "Z": -10, "R": 2, "F": 1.5}),
		gcode.NewCommand("G94", nil),
		gcode.NewCommand("G81", map[string]float64{"X": 5, "Y": 5, "Z": -5, "R": 2}),
	})
	got := ApplyFeedRates(in, tc, 0.5)
	if _, hasF := got.Commands[0].Params["F"]; hasF {
		t.Error("G0 rapid must not receive F")
	}
	if f := got.Commands[1].Params["F"]; f != 60 {
		t.Errorf("pure-Z G1 feed = %g, want 60 (120*0.5)", f)
	}
	if f := got.Commands[2].Params["F"]; f != 240 {
		t.Errorf("XY G1 feed = %g, want 240 (480*0.5)", f)
	}
	if f := got.Commands[3].Params["F"]; f != 240 {
		t.Errorf("G2 arc feed = %g, want 240 (480*0.5)", f)
	}
	if f := got.Commands[4].Params["F"]; f != 999 {
		t.Errorf("explicit F should be preserved, got %g", f)
	}
	if f := got.Commands[6].Params["F"]; f != 1.5 {
		t.Errorf("G95 tapping F=pitch must not be overwritten, got %g", f)
	}
	if f := got.Commands[8].Params["F"]; f != 60 {
		t.Errorf("G81 missing F should get VertFeed*scale = 60, got %g", f)
	}
}

// TestHelixCounterboreThreadMillEmitFeeds verifies HelixOp, CounterboreOp, and ThreadMillOp all
// attach positive F words to every cutting G1/G2/G3 command (#139).
func TestHelixCounterboreThreadMillEmitFeeds(t *testing.T) {
	job := NewJob()
	job.Tools = []ToolController{{
		ToolNumber: 1,
		Tool:       ToolBit{Name: "6mm", ShapeType: "endmill", Diameter: 6},
		VertFeed:   150,
		HorizFeed:  450,
	}}
	hole := []DrillTarget{{X: 10, Y: 10, Top: 0, Bottom: -10}}
	base := OpBase{OpLabel: "op", IsActive: true, ClearanceHeight: 10, SafeHeight: 5}

	ops := []Operation{
		&HelixOp{OpBase: base, HoleRadius: 6, Pitch: 2, Direction: gen.HelixCCW, Holes: hole},
		&CounterboreOp{OpBase: base, Diameter: 12, Depth: 4, Pitch: 2, Holes: hole},
		&ThreadMillOp{OpBase: base, MajorDiameter: 12, Pitch: 1.5, Internal: true, Climb: true, Holes: hole},
	}
	for _, op := range ops {
		path, err := op.Execute(job)
		if err != nil {
			t.Fatalf("%T.Execute: %v", op, err)
		}
		cuts := 0
		for _, c := range path.Commands {
			if c.Name == "G1" || c.Name == "G2" || c.Name == "G3" {
				cuts++
				if c.Params["F"] <= 0 {
					t.Errorf("%T emitted %s with missing/zero F: %+v", op, c.Name, c.Params)
				}
			}
		}
		if cuts == 0 {
			t.Errorf("%T emitted zero cutting moves", op)
		}
	}
}
