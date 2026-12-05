// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"math"
	"testing"

	"oblikovati.org/api/wire"
	"oblikovati.org/cam/bridge/gcode"
	"oblikovati.org/cam/bridge/gen"
)

// TestDetectDrillTargetsWithEval verifies that hole detection rejects external bosses and
// horizontal cylinders while extracting exact axis XY, diameter, and blind Z bounds (#150).
func TestDetectDrillTargetsWithEval(t *testing.T) {
	refs := wire.ReferenceKeysResult{Bodies: []wire.BodyTopology{{
		Faces: []wire.TopologyRef{
			{Key: "boss", Kind: "cylinder", Point: []float64{1, 1, 0.5}},
			{Key: "horiz", Kind: "cylinder", Point: []float64{2, 2, 0.5}},
			{Key: "blind", Kind: "cylinder", Point: []float64{3.2, 4, 0.7}}, // offset representative point
		},
	}}}
	rbox := wire.BodyRangeBoxResult{Min: []float64{0, 0, 0}, Max: []float64{10, 10, 1}} // 0..10 mm
	evalFn := func(faceKey string, inputs []float64) (wire.FaceEvaluateResult, error) {
		if len(inputs) == 0 {
			return wire.FaceEvaluateResult{ParamRange: []float64{0, 0, math.Pi, 1}}, nil
		}
		switch faceKey {
		case "boss": // convex vertical cylinder at (1,1), R=0.5 cm: outward normals point AWAY from axis
			return wire.FaceEvaluateResult{
				Points:  []float64{1.5, 1, 0, 1.5, 1, 1, 1.5, 1, 0.5, 1, 1.5, 0.5},
				Normals: []float64{1, 0, 0, 1, 0, 0, 1, 0, 0, 0, 1, 0},
			}, nil
		case "horiz": // horizontal cylinder along +X
			return wire.FaceEvaluateResult{
				Points:  []float64{2, 2, 0.5, 4, 2, 0.5, 3, 2, 0.5, 3, 2.5, 0.5},
				Normals: []float64{0, 0, -1, 0, 0, -1, 0, 0, -1, 0, -1, 0},
			}, nil
		case "blind": // concave vertical blind hole at (3,4) cm, R=0.4 cm, Z in [0.4, 1.0] cm (4..10 mm)
			return wire.FaceEvaluateResult{
				Points:  []float64{3.4, 4, 0.4, 3.4, 4, 1.0, 3.4, 4, 0.7, 3, 4.4, 0.7},
				Normals: []float64{-1, 0, 0, -1, 0, 0, -1, 0, 0, 0, -1, 0},
			}, nil
		}
		return wire.FaceEvaluateResult{}, nil
	}

	targets, err := DetectDrillTargetsWithEval(refs, rbox, 0, evalFn)
	if err != nil {
		t.Fatalf("DetectDrillTargetsWithEval: %v", err)
	}
	if len(targets) != 1 {
		t.Fatalf("got %d holes, want 1 (only blind concave vertical hole): %+v", len(targets), targets)
	}
	h := targets[0]
	if math.Abs(h.X-30) > 1e-6 || math.Abs(h.Y-40) > 1e-6 {
		t.Errorf("hole axis = (%g,%g), want (30,40) mm", h.X, h.Y)
	}
	if math.Abs(h.Top-10) > 1e-6 || math.Abs(h.Bottom-4) > 1e-6 {
		t.Errorf("blind hole Z = [%g,%g], want [4,10] mm", h.Bottom, h.Top)
	}
	if math.Abs(h.Diameter-8) > 1e-6 {
		t.Errorf("hole diameter = %g, want 8 mm", h.Diameter)
	}
}

// TestDrillingSafetyAndTipComp checks oversized drill rejection, negative peck rejection,
// safe default R-plane, and tip-angle compensation (#150).
func TestDrillingSafetyAndTipComp(t *testing.T) {
	// Oversized drill (⌀6 tool vs ⌀4 hole) must error.
	op := &DrillingOp{
		OpBase: OpBase{OpLabel: "Drill", IsActive: true, ClearanceHeight: 15},
		Holes:  []DrillTarget{{X: 10, Y: 10, Top: 10, Bottom: 0, Diameter: 4}},
	}
	if _, err := op.Execute(drillJob()); err == nil {
		t.Error("oversized drill must error")
	}

	// Negative peck must error.
	if _, err := gen.GenerateDrill(gcode.Vector3{Z: 10}, gcode.Vector3{Z: 0}, gen.DrillParams{Repeat: 1, PeckDepth: -1}); err == nil {
		t.Error("negative peck depth must error")
	}

	// Unset RetractHeight must not emit R=0 inside stock (top=10 -> R >= 12), and 90° tip adds R=3mm.
	opOK := &DrillingOp{
		OpBase:   OpBase{OpLabel: "Drill", IsActive: true, ClearanceHeight: 15},
		TipAngle: 90,
		Holes:    []DrillTarget{{X: 10, Y: 10, Top: 10, Bottom: 0, Diameter: 6}},
	}
	path, err := opOK.Execute(drillJob())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	for _, c := range path.Commands {
		if c.Name == "G81" {
			if c.Params["R"] <= 10 {
				t.Errorf("R = %g, want > 10 (above hole top)", c.Params["R"])
			}
			if math.Abs(c.Params["Z"]-(-3)) > 1e-6 {
				t.Errorf("90° tip-compensated Z = %g, want -3", c.Params["Z"])
			}
		}
	}
}

// TestTappingSpindleAndRigid checks M3/M4 spindle direction matching and M29 rigid tapping (#150).
func TestTappingSpindleAndRigid(t *testing.T) {
	op := &TappingOp{
		OpBase:   OpBase{OpLabel: "Tap", IsActive: true, ClearanceHeight: 15, RetractHeight: 12},
		Pitch:    1.25,
		LeftHand: true,
		Rigid:    true,
		Holes:    []DrillTarget{{X: 5, Y: 5, Top: 10, Bottom: 0}},
	}
	path, err := op.Execute(drillJob())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	hasM4, hasM29, hasG74 := false, false, false
	for _, c := range path.Commands {
		switch c.Name {
		case "M4":
			hasM4 = true
		case "M29":
			hasM29 = true
		case "G74":
			hasG74 = true
		}
	}
	if !hasM4 || !hasM29 || !hasG74 {
		t.Errorf("left-hand rigid tap missing expected codes: M4=%v M29=%v G74=%v", hasM4, hasM29, hasG74)
	}
}

// TestHelixConcentricAndCounterboreCountersink checks wide-bore concentric helix clearing,
// counterbore clearance retracts, and countersink leading clearance / angle guard (#150).
func TestHelixConcentricAndCounterboreCountersink(t *testing.T) {
	// Wide bore: HoleRadius=8 with ⌀6 tool (2*toolR=6 < 8) must emit multiple concentric G3 helices.
	hx := &HelixOp{
		OpBase:     OpBase{OpLabel: "Helix", IsActive: true, ClearanceHeight: 15},
		HoleRadius: 8,
		Pitch:      2,
		Holes:      []DrillTarget{{X: 0, Y: 0, Top: 10, Bottom: 0}},
	}
	hp, err := hx.Execute(millJob(6))
	if err != nil {
		t.Fatalf("Helix Execute: %v", err)
	}
	g3Count, g0Z15 := 0, 0
	for _, c := range hp.Commands {
		if c.Name == "G3" {
			g3Count++
		}
		if c.Name == "G0" && c.Params["Z"] == 15 {
			g0Z15++
		}
	}
	if g3Count == 0 {
		t.Error("default HelixOp should emit CCW G3 (climb) arcs")
	}
	if g0Z15 < 3 {
		t.Errorf("wide bore should clear multiple concentric helices with clearance retracts, got %d retracts", g0Z15)
	}

	// Counterbore must retract to ClearanceHeight (15), never h.Top (10).
	cb := &CounterboreOp{
		OpBase:   OpBase{OpLabel: "CB", IsActive: true, ClearanceHeight: 15},
		Diameter: 12, Depth: 3, Pitch: 1.5,
		Holes: []DrillTarget{{X: 0, Y: 0, Top: 10, Bottom: 0}},
	}
	cbp, err := cb.Execute(millJob(4))
	if err != nil {
		t.Fatalf("Counterbore Execute: %v", err)
	}
	for _, c := range cbp.Commands {
		if c.Name == "G0" {
			if z, ok := c.Params["Z"]; ok && z < 15 {
				t.Errorf("counterbore rapid Z = %g < ClearanceHeight 15", z)
			}
		}
	}

	// Countersink must reject ToolAngleDeg >= 180 and account for TipDiameter.
	if _, err := gen.GenerateCountersink(gcode.Vector3{Z: 10}, 200, gen.CountersinkParams{
		Diameter: 10, ToolAngleDeg: 180, ToolDiameter: 12,
	}); err == nil {
		t.Error("countersink with 180° angle must error")
	}
	csCmds, err := gen.GenerateCountersink(gcode.Vector3{Z: 10}, 200, gen.CountersinkParams{
		Diameter: 10, ToolAngleDeg: 90, ToolDiameter: 12, TipDiameter: 2, SafeZ: 12, VertFeed: 80,
	})
	if err != nil {
		t.Fatalf("GenerateCountersink: %v", err)
	}
	// Final Z should be 10 - (5 - 1)/tan(45°) = 6.
	lastZ := csCmds[len(csCmds)-1].Params["Z"]
	if math.Abs(lastZ-6) > 1e-6 {
		t.Errorf("flat-tip countersink final Z = %g, want 6", lastZ)
	}
}
