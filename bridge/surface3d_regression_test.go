// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"math"
	"testing"

	"oblikovati.org/api/wire"
	"oblikovati.org/cam/bridge/gcode"
	"oblikovati.org/cam/bridge/gen"
	"oblikovati.org/cam/bridge/geom2d"
	"oblikovati.org/cam/bridge/ocl"
)

// TestFacetsToTrianglesSafety checks out-of-bounds index rejection, concave quad ear-clipping,
// and preservation of fine-fillet sliver triangles (#153).
func TestFacetsToTrianglesSafety(t *testing.T) {
	// Out-of-bounds vertex index must be skipped instead of producing a vertex at [0,0,0].
	oob := wire.FacetSetResult{
		VertexCoordinates: []float64{1, 1, 1, 2, 1, 1}, // only 2 vertices
		VertexIndices:     []int{0, 1, 99},
		IndexCountPerFace: []int{3},
	}
	if tris := facetsToTriangles(oob); len(tris) != 0 {
		t.Errorf("out-of-bounds index produced %d triangles, want 0", len(tris))
	}

	// Fine-fillet sliver (0.1 mm × 0.01 mm, area = 5e-4 mm², area2 ≈ 1e-6 > 1e-14) must be kept.
	sliver := wire.FacetSetResult{
		VertexCoordinates: []float64{0, 0, 0, 0.01, 0, 0, 0, 0.001, 0}, // cm → 0.1 mm × 0.01 mm
		VertexIndices:     []int{0, 1, 2},
		IndexCountPerFace: []int{3},
	}
	if tris := facetsToTriangles(sliver); len(tris) != 1 {
		t.Errorf("valid fine-fillet sliver dropped: got %d triangles, want 1", len(tris))
	}

	// Concave arrow-shaped quad must triangulate with positive total Z-normal area (no inverted tri).
	concave := wire.FacetSetResult{
		VertexCoordinates: []float64{
			0, 0, 0,
			2, 0, 0,
			0.5, 0.5, 0, // reflex vertex
			0, 2, 0,
		},
		VertexIndices:     []int{0, 1, 2, 3},
		IndexCountPerFace: []int{4},
	}
	tris := facetsToTriangles(concave)
	if len(tris) != 2 {
		t.Fatalf("concave quad produced %d triangles, want 2", len(tris))
	}
	for i, tri := range tris {
		cr := cross3(sub3(tri.B, tri.A), sub3(tri.C, tri.A))
		if cr[2] <= 0 {
			t.Errorf("triangle %d inverted: normal Z = %g", i, cr[2])
		}
	}
}

// TestSurface3DStepDownBoundaryStayDown checks multi-pass Z step-down, XY boundary clipping,
// and zigzag stay-down transitions (#153).
func TestSurface3DStepDownBoundaryStayDown(t *testing.T) {
	rows := [][]gcode.Vector3{
		{{X: 0, Y: 0, Z: -10}, {X: 5, Y: 0, Z: -4}, {X: 10, Y: 0, Z: -4}, {X: 20, Y: 0, Z: -10}},
		{{X: 0, Y: 2, Z: -10}, {X: 5, Y: 2, Z: -4}, {X: 10, Y: 2, Z: -4}, {X: 20, Y: 2, Z: -10}},
	}
	bound := geom2d.Polygon{{X: 2, Y: -2}, {X: 15, Y: -2}, {X: 15, Y: 5}, {X: 2, Y: 5}}
	feeds := gen.Feeds{ClearanceZ: 10, SafeZ: 2, Horiz: 600, Vert: 200}
	cmds, err := gen.GenerateSurfaceFinish(rows, feeds, gen.SurfaceFinishParams{
		ClearanceZ: 10, Zigzag: true, StayDown: true,
		StepDown: 2, StartDepth: 0, FinalDepth: -4, HasFinalDepth: true,
		Boundary: bound,
	})
	if err != nil {
		t.Fatalf("GenerateSurfaceFinish: %v", err)
	}
	// Expect 2 layers (Z=-2, Z=-4), no points outside [2,15], and only 2 plunges (one per layer via StayDown).
	plunges := 0
	sawLayerMinus2, sawLayerMinus4 := false, false
	for _, c := range cmds {
		if c.Name != "G1" {
			continue
		}
		if x, ok := c.Params["X"]; ok && (x < 2-1e-6 || x > 15+1e-6) {
			t.Errorf("unclipped point X=%g outside boundary [2,15]", x)
		}
		if z, ok := c.Params["Z"]; ok {
			if _, hasX := c.Params["X"]; !hasX {
				plunges++
			}
			if math.Abs(z-(-2)) < 1e-6 {
				sawLayerMinus2 = true
			}
			if math.Abs(z-(-4)) < 1e-6 {
				sawLayerMinus4 = true
			}
		}
	}
	if !sawLayerMinus2 || !sawLayerMinus4 {
		t.Errorf("expected step-down layers at -2 and -4: got -2=%v -4=%v", sawLayerMinus2, sawLayerMinus4)
	}
	if plunges != 2 {
		t.Errorf("stay-down zigzag across 2 layers should plunge twice, got %d", plunges)
	}
}

// TestToolBitToCutterSpec checks mapping from ToolBit.ShapeType to OpenCAMLib CutterKind (#153).
func TestToolBitToCutterSpec(t *testing.T) {
	cases := []struct {
		shape string
		want  ocl.CutterKind
	}{
		{"ballend", ocl.CutterBall},
		{"endmill", ocl.CutterCyl},
		{"bullnose", ocl.CutterBull},
		{"vbit", ocl.CutterCone},
	}
	for _, tc := range cases {
		spec := toolBitToCutterSpec(ToolBit{ShapeType: tc.shape, Diameter: 6, CuttingEdgeHeight: 15})
		if spec.Kind != tc.want || spec.Length != 15 {
			t.Errorf("shape %q → spec=%+v, want kind=%v len=15", tc.shape, spec, tc.want)
		}
	}
}
