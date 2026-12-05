// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"math"
	"strings"
	"testing"

	"oblikovati.org/cam/bridge/gcode"
	"oblikovati.org/cam/bridge/ocl"
)

// TestWorkplaneRoundTripAndMeshTransform verifies orthonormal frame construction, world<->local
// round-trip, and triangle transformation into local Z-up for 3+2 OCL machining (#159).
func TestWorkplaneRoundTripAndMeshTransform(t *testing.T) {
	// Tilted face normal at 45° in the YZ plane (tilted about +X).
	wp, err := WorkplaneFromOriginNormal(
		gcode.Vector3{X: 10, Y: 20, Z: 30},
		gcode.Vector3{X: 0, Y: -1, Z: 1},
		gcode.Vector3{X: 1, Y: 0, Z: 0},
	)
	if err != nil {
		t.Fatalf("WorkplaneFromOriginNormal: %v", err)
	}
	wp.WCS = "G55"

	worldPt := gcode.Vector3{X: 15, Y: 25, Z: 40}
	localPt := wp.WorldToLocal(worldPt)
	back := wp.LocalToWorld(localPt)
	if math.Abs(back.X-worldPt.X) > 1e-6 || math.Abs(back.Y-worldPt.Y) > 1e-6 || math.Abs(back.Z-worldPt.Z) > 1e-6 {
		t.Errorf("round-trip failed: got %+v, want %+v", back, worldPt)
	}

	// Triangle lying on the tilted plane (origin + 10*XAxis, origin + 10*YAxis) must have local Z = 0.
	pA := wp.Origin
	pB := wp.LocalToWorld(gcode.Vector3{X: 10, Y: 0, Z: 0})
	pC := wp.LocalToWorld(gcode.Vector3{X: 0, Y: 10, Z: 0})
	localTris := wp.TransformTrianglesToLocal([]ocl.Triangle{{
		A: [3]float64{pA.X, pA.Y, pA.Z},
		B: [3]float64{pB.X, pB.Y, pB.Z},
		C: [3]float64{pC.X, pC.Y, pC.Z},
	}})
	if math.Abs(localTris[0].A[2]) > 1e-6 || math.Abs(localTris[0].B[2]) > 1e-6 || math.Abs(localTris[0].C[2]) > 1e-6 {
		t.Errorf("tilted face triangle did not flatten to local Z=0: %+v", localTris[0])
	}

	// Verify Fanuc G68.2 and Heidenhain PLANE SPATIAL dialects.
	fanuc := wp.TiltedPlaneSetupCommands(TiltedPlaneFanucG682)
	if len(fanuc) < 3 || fanuc[0].Name != "G55" || fanuc[1].Name != "G68.2" || fanuc[2].Name != "G53.1" {
		t.Errorf("unexpected Fanuc tilted setup: %+v", fanuc)
	}
	if cancel := TiltedPlaneCancelCommands(TiltedPlaneFanucG682); len(cancel) != 1 || cancel[0].Name != "G69" {
		t.Errorf("unexpected Fanuc cancel: %+v", cancel)
	}
	hh := wp.TiltedPlaneSetupCommands(TiltedPlaneHeidenhain)
	if len(hh) < 2 || !strings.HasPrefix(hh[1].Name, "PLANE SPATIAL") {
		t.Errorf("unexpected Heidenhain tilted setup: %+v", hh)
	}
	if cancel := TiltedPlaneCancelCommands(TiltedPlaneHeidenhain); len(cancel) != 1 || cancel[0].Name != "PLANE RESET STAY" {
		t.Errorf("unexpected Heidenhain cancel: %+v", cancel)
	}
}

// TestMachineKinematicsAndToolHolderEnvelope checks multi-axis limit validation and stepped tool
// holder radius envelope queries (#159).
func TestMachineKinematicsAndToolHolderEnvelope(t *testing.T) {
	m := MachineKinematics{
		Name:   "5X Trunnion",
		Config: "AC-trunnion",
		MaxRPM: 12000,
		AxisLimits: map[string]AxisLimit{
			"A": {Min: -110, Max: 110},
			"Z": {Min: -200, Max: 200},
		},
	}
	p := gcode.NewPath([]gcode.Command{
		gcode.NewCommand("M3", map[string]float64{"S": 18000}),
		gcode.NewCommand("G0", map[string]float64{"A": 125, "Z": 50}),
	})
	issues := ValidateMultiAxisPath(p, m)
	if len(issues) != 2 {
		t.Fatalf("expected 2 kinematics violations (RPM + A-axis), got %d: %v", len(issues), issues)
	}

	tb := ToolBit{
		ShapeType: "bullnose", Diameter: 10, CornerRadius: 2, CuttingEdgeHeight: 20,
		ShankDiameter: 12, OverallLength: 40, Material: "Carbide",
		Holder: &ToolHolder{
			Name: "ER32",
			Segments: []HolderSegment{
				{LowerDiameter: 20, UpperDiameter: 40, Height: 20},
			},
		},
	}
	if r := tb.EnvelopeRadiusAt(10); math.Abs(r-5) > 1e-6 {
		t.Errorf("flute radius at z=10 = %g, want 5", r)
	}
	if r := tb.EnvelopeRadiusAt(30); math.Abs(r-6) > 1e-6 {
		t.Errorf("shank radius at z=30 = %g, want 6", r)
	}
	// z=50 is 10mm into the 20mm tapered holder (diam 20→40 → diam=30 → radius=15).
	if r := tb.EnvelopeRadiusAt(50); math.Abs(r-15) > 1e-6 {
		t.Errorf("holder radius at z=50 = %g, want 15", r)
	}
	spec := toolBitToCutterSpec(tb)
	if spec.Kind != ocl.CutterBull || spec.CornerRadius != 2 {
		t.Errorf("bullnose CutterSpec = %+v, want CutterBull CornerRadius=2", spec)
	}
}
