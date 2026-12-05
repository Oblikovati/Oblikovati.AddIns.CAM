// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"math"
	"testing"

	"oblikovati.org/cam/bridge/gcode"
)

// TestRunSanityCheckDetectsConflictsAndCrashes verifies duplicate tool numbers, zero feeds,
// rapid stock crashes, and Z envelope reporting (#160).
func TestRunSanityCheckDetectsConflictsAndCrashes(t *testing.T) {
	job := NewJob()
	job.Stock = Stock{Min: gcode.Vector3{X: 0, Y: 0, Z: 0}, Max: gcode.Vector3{X: 50, Y: 50, Z: 10}}
	job.Tools = []ToolController{
		{ToolNumber: 1, SpindleSpeed: 10000, HorizFeed: 500, Tool: ToolBit{ShapeType: "endmill", Diameter: 6}},
		{ToolNumber: 1, SpindleSpeed: 8000, HorizFeed: 400, Tool: ToolBit{ShapeType: "ballend", Diameter: 4}}, // conflict!
	}
	res := []OperationResult{{
		Label:      "BadOp",
		Controller: ToolController{ToolNumber: 1}, // zero spindle & zero feed!
		Path: gcode.NewPath([]gcode.Command{
			gcode.NewCommand("G0", map[string]float64{"X": 0, "Y": 0, "Z": 5}),
			gcode.NewCommand("G1", map[string]float64{"Z": -2, "F": 100}),
			gcode.NewCommand("G0", map[string]float64{"X": 20, "Y": 0}), // rapid crash at cutting depth Z=-2!
		}),
	}}
	rep := RunSanityCheck(job, res)
	if !rep.HasErrors() {
		t.Fatal("sanity check should report errors for tool conflict, zero feed, and rapid crash")
	}
	codes := map[string]bool{}
	for _, f := range rep.Findings {
		codes[f.Code] = true
	}
	for _, want := range []string{"DUPLICATE_TOOL_NUMBER", "ZERO_FEED", "ZERO_SPINDLE", "RAPID_CRASH"} {
		if !codes[want] {
			t.Errorf("missing expected finding code %q in %+v", want, rep.Findings)
		}
	}
	if rep.ZMin != -2 || rep.ZMax != 5 {
		t.Errorf("Z envelope = [%g, %g], want [-2, 5]", rep.ZMin, rep.ZMax)
	}
}

// TestSetupSheetAndOutputFilename checks parametric depth binding and filename tokens (#160).
func TestSetupSheetAndOutputFilename(t *testing.T) {
	stock := Stock{Min: gcode.Vector3{Z: -10}, Max: gcode.Vector3{Z: 5}}
	var base OpBase
	sd := DefaultSetupSheet().ApplyToBase(stock, 6, &base)
	if base.ClearanceHeight != 10 || base.SafeHeight != 7 || base.StartDepth != 5 || base.FinalDepth != -10 {
		t.Errorf("SetupSheet applied unexpected heights: %+v", base)
	}
	if math.Abs(sd-3.0) > 1e-6 {
		t.Errorf("parametric stepdown = %g, want 3.0 (0.5 * 6mm)", sd)
	}
	got := FormatOutputFilename("%D_%j_%W_%T_%O.nc", "Bracket", "Setup1", "G54", "Pocket", 2)
	if got != "Bracket_Setup1_G54_T2_Pocket.nc" {
		t.Errorf("FormatOutputFilename = %q", got)
	}
}
