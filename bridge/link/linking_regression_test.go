// SPDX-License-Identifier: GPL-2.0-only

package link

import (
	"testing"

	"oblikovati.org/cam/bridge/gcode"
)

type alwaysClearProbe struct{}

func (alwaysClearProbe) PartClearance([]gcode.Vector3, float64) (float64, error) { return 100, nil }

// TestGetLinkingMovesNeverPlungesBelowTarget verifies candidate heights below max(start.Z, target.Z)
// are filtered out and never cause a G0 plunge below target.Z (#156).
func TestGetLinkingMovesNeverPlungesBelowTarget(t *testing.T) {
	start := gcode.Vector3{X: 0, Y: 0, Z: 0}
	target := gcode.Vector3{X: 10, Y: 0, Z: 2}
	cmds, err := GetLinkingMoves(start, target, []float64{-5, -2, 0, 5, 10}, alwaysClearProbe{}, 2, 1)
	if err != nil {
		t.Fatalf("GetLinkingMoves: %v", err)
	}
	for _, c := range cmds {
		if z, ok := c.Params["Z"]; ok && z < 2-1e-6 {
			t.Errorf("link emitted G0 Z=%g below target.Z=2", z)
		}
	}
}

// TestOptimizeRetractsPreservesCurvedStayDownAndBarriers checks that multi-waypoint curved rapid
// links (e.g. AdaptiveOp MotionLinkClear) are never collapsed into straight lines, and retracts
// across M6 tool changes are never lowered (#156).
func TestOptimizeRetractsPreservesCurvedStayDownAndBarriers(t *testing.T) {
	p := gcode.NewPath([]gcode.Command{
		gcode.NewCommand("G0", map[string]float64{"X": 0, "Y": 0, "Z": 10}),
		gcode.NewCommand("G1", map[string]float64{"Z": -2, "F": 100}),
		gcode.NewCommand("G1", map[string]float64{"X": 10, "Y": 0, "F": 400}),
		// Curved 3-waypoint stay-down link around an island at Z=-1.8.
		gcode.NewCommand("G0", map[string]float64{"Z": -1.8}),
		gcode.NewCommand("G0", map[string]float64{"X": 15, "Y": 5}),
		gcode.NewCommand("G0", map[string]float64{"X": 10, "Y": 10}),
		gcode.NewCommand("G0", map[string]float64{"Z": -2}),
		gcode.NewCommand("G1", map[string]float64{"X": 0, "Y": 10, "F": 400}),
		// Full retract before M6 tool change must stay at Z=10.
		gcode.NewCommand("G0", map[string]float64{"Z": 10}),
		gcode.NewCommand("M6", map[string]float64{"T": 2}),
		gcode.NewCommand("G1", map[string]float64{"X": 5, "Y": 5, "F": 400}),
	})
	opt, err := OptimizeRetracts(p, 2, 10, alwaysClearProbe{}, 2, 1)
	if err != nil {
		t.Fatalf("OptimizeRetracts: %v", err)
	}
	sawMidWaypoint, sawRetractBeforeM6 := false, false
	for i, c := range opt.Commands {
		if c.Name == "G0" && c.Params["X"] == 15 && c.Params["Y"] == 5 {
			sawMidWaypoint = true
		}
		if c.Name == "M6" && i > 0 && opt.Commands[i-1].Name == "G0" && opt.Commands[i-1].Params["Z"] == 10 {
			sawRetractBeforeM6 = true
		}
	}
	if !sawMidWaypoint {
		t.Error("curved stay-down waypoint (15,5) was collapsed by OptimizeRetracts")
	}
	if !sawRetractBeforeM6 {
		t.Error("retract to Z=10 before M6 tool change was lowered or removed")
	}
}
