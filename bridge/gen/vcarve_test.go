// SPDX-License-Identifier: GPL-2.0-only

//go:build cgo

package gen

import (
	"math"
	"testing"

	"oblikovati.org/cam/bridge/gcode"
	"oblikovati.org/cam/bridge/geom2d"
)

// minCutZ returns the deepest Z among the feed moves, and whether any feed move was seen.
func minCutZ(cmds []gcode.Command) (float64, bool) {
	minZ, seen := math.Inf(1), false
	for _, c := range cmds {
		if c.Name != "G1" {
			continue
		}
		if z, ok := c.Params["Z"]; ok {
			if z < minZ {
				minZ = z
			}
			seen = true
		}
	}
	return minZ, seen
}

// TestVCarveCentreDepthEqualsClearance is the medial-axis depth oracle: on a 40mm square the medial
// axis runs through the centre, where the largest inscribed circle has radius 20mm. With a 90° bit
// (scale 1) big enough not to bottom out, the deepest carved point is therefore z = -20 — the
// clearance times the scale.
func TestVCarveCentreDepthEqualsClearance(t *testing.T) {
	cmds, err := GenerateVCarve(square(40), 0, testFeeds, VCarveParams{
		ToolAngleDeg: 90, ToolDiameter: 40, FinalDepth: -100,
	})
	if err != nil {
		t.Fatalf("GenerateVCarve: %v", err)
	}
	z, ok := minCutZ(cmds)
	if !ok {
		t.Fatal("v-carve produced no cutting moves")
	}
	if math.Abs(z-(-20)) > 1e-3 {
		t.Errorf("deepest carve = %.4f, want -20 (the centre clearance of a 40mm square)", z)
	}
}

// TestVCarveClampsToToolDepth checks the bit's reach limits the carve: a 4mm 90° bit can only reach
// rMax·scale = 2mm deep, so no point is cut past z = -2 however wide the region, and the depth still
// varies (the walls are cut shallower than the spine).
func TestVCarveClampsToToolDepth(t *testing.T) {
	cmds, err := GenerateVCarve(square(40), 0, testFeeds, VCarveParams{
		ToolAngleDeg: 90, ToolDiameter: 4, FinalDepth: -100,
	})
	if err != nil {
		t.Fatalf("GenerateVCarve: %v", err)
	}
	deepest, ok := minCutZ(cmds)
	if !ok {
		t.Fatal("v-carve produced no cutting moves")
	}
	if math.Abs(deepest-(-2)) > 1e-3 {
		t.Errorf("deepest carve = %.4f, want -2 (the 4mm bit bottoms out at rMax·scale)", deepest)
	}
	// Depth must vary: some feed move is shallower than the floor (the walls are not at full depth).
	shallow := false
	for _, c := range cmds {
		if c.Name == "G1" {
			if z, ok := c.Params["Z"]; ok && z > deepest+1e-6 {
				shallow = true
				break
			}
		}
	}
	if !shallow {
		t.Error("v-carve depth should vary from the walls to the spine, not be a single plane")
	}
}

// TestVCarveStepDownReachesFullDepth verifies StepDown loops through multiple passes down to the
// full usable carve depth instead of stopping after pass 1 (#154).
func TestVCarveStepDownReachesFullDepth(t *testing.T) {
	cmds, err := GenerateVCarve(square(20), 0, testFeeds, VCarveParams{
		ToolAngleDeg: 90, ToolDiameter: 20, FinalDepth: -10, StepDown: 2,
	})
	if err != nil {
		t.Fatalf("GenerateVCarve stepdown: %v", err)
	}
	deepest, ok := minCutZ(cmds)
	if !ok {
		t.Fatal("v-carve produced no cutting moves")
	}
	if math.Abs(deepest-(-10)) > 1e-3 {
		t.Errorf("stepdown deepest Z = %.4f, want -10 (must not stop at pass 1 = -2)", deepest)
	}
	// Expect at least 5 passes worth of plunges (depth 10 / stepdown 2).
	if p := countPlunges(cmds); p < 5 {
		t.Errorf("expected multiple step-down passes (>=5 plunges), got %d", p)
	}
}

// TestVCarveParabolicLShapeNoOvercut checks that curved parabolic Voronoi edges around a reflex
// corner are discretized so no point cuts deeper than its true distance to the boundary (#154).
func TestVCarveParabolicLShapeNoOvercut(t *testing.T) {
	l := geom2d.Polygon{{X: 0, Y: 0}, {X: 30, Y: 0}, {X: 30, Y: 10}, {X: 10, Y: 10}, {X: 10, Y: 30}, {X: 0, Y: 30}}
	cmds, err := GenerateVCarve(l, 0, testFeeds, VCarveParams{
		ToolAngleDeg: 90, ToolDiameter: 30, FinalDepth: -50,
	})
	if err != nil {
		t.Fatalf("GenerateVCarve L-shape: %v", err)
	}
	for _, c := range cmds {
		if c.Name != "G1" {
			continue
		}
		x, hasX := c.Params["X"]
		y, hasY := c.Params["Y"]
		z, hasZ := c.Params["Z"]
		if !hasX || !hasY || !hasZ {
			continue
		}
		dist := geom2d.DistanceToBoundary(geom2d.Point2{X: x, Y: y}, l)
		if -z > dist+0.05 {
			t.Errorf("L-shape V-carve point (%g,%g) cut depth %g exceeds wall clearance %g (parabola overcut)", x, y, -z, dist)
		}
	}
}

// TestVCarveWithIsland checks multi-wire carving around an interior island (e.g. letter O) (#154).
func TestVCarveWithIsland(t *testing.T) {
	island := geom2d.Polygon{{X: 15, Y: 15}, {X: 25, Y: 15}, {X: 25, Y: 25}, {X: 15, Y: 25}}
	cmds, err := GenerateVCarve(square(40), 0, testFeeds, VCarveParams{
		ToolAngleDeg: 90, ToolDiameter: 20, FinalDepth: -50, Islands: []geom2d.Polygon{island},
	})
	if err != nil {
		t.Fatalf("GenerateVCarve island: %v", err)
	}
	if _, ok := minCutZ(cmds); !ok {
		t.Fatal("v-carve with island produced no cutting moves")
	}
	if cutsInside(cmds, island) > 0 {
		t.Error("v-carve must not cut inside an interior island")
	}
}

// TestVCarveErrors covers the degenerate tool/boundary cases.
func TestVCarveErrors(t *testing.T) {
	if _, err := GenerateVCarve(square(40), 0, testFeeds, VCarveParams{ToolDiameter: 0}); err == nil {
		t.Error("a zero tool diameter must error")
	}
	if _, err := GenerateVCarve(square(40)[:2], 0, testFeeds, VCarveParams{ToolDiameter: 4}); err == nil {
		t.Error("a degenerate boundary must error")
	}
	if _, err := GenerateVCarve(square(40), 0, testFeeds, VCarveParams{ToolDiameter: 4, ToolAngleDeg: 180}); err == nil {
		t.Error("ToolAngleDeg >= 180 must error")
	}
	if _, err := GenerateVCarve(square(40), 0, testFeeds, VCarveParams{ToolDiameter: 4, TipDiameter: 4}); err == nil {
		t.Error("TipDiameter >= ToolDiameter must error")
	}
}
