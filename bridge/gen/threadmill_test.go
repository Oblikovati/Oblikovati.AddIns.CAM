// SPDX-License-Identifier: GPL-2.0-only

package gen

import (
	"math"
	"testing"

	"oblikovati.org/cam/bridge/gcode"
)

// TestThreadMillHelix checks a right-hand internal climb thread cuts bottom-up with G3 arcs,
// starts with a leading clearance retract, and advances by exact Pitch per revolution (#151).
func TestThreadMillHelix(t *testing.T) {
	top := gcode.Vector3{X: 5, Y: 5, Z: 0}
	bottom := gcode.Vector3{X: 5, Y: 5, Z: -6}
	cmds, err := GenerateThreadMill(top, bottom, ThreadMillParams{MajorRadius: 4, ToolRadius: 1, Pitch: 2, Internal: true, Climb: true, RetractHeight: 10})
	if err != nil {
		t.Fatalf("GenerateThreadMill: %v", err)
	}
	if cmds[0].Name != "G0" || !approx(cmds[0].Params["Z"], 10) {
		t.Fatalf("first command must be leading clearance G0 Z10, got %+v", cmds[0])
	}
	// Right-hand internal climb → CCW (G3) moving bottom-up (+Z) (#151).
	var arcZs []float64
	for _, c := range cmds {
		if c.Name == "G3" {
			arcZs = append(arcZs, c.Params["Z"])
		}
		if c.Name == "G2" {
			t.Errorf("internal climb thread should be all G3, found a G2: %+v", c.Params)
		}
	}
	// 3 turns (6mm / 2mm pitch) → 6 half-arcs + 2 lead arcs = 8.
	if len(arcZs) != 8 {
		t.Fatalf("arc count = %d, want 8 (3 turns ×2 + lead-in + lead-out)", len(arcZs))
	}
	for i := 1; i < len(arcZs); i++ {
		if arcZs[i] <= arcZs[i-1] {
			t.Errorf("right-hand internal climb must ascend (+Z), got Z[%d]=%g <= Z[%d]=%g", i, arcZs[i], i-1, arcZs[i-1])
		}
	}
	// Full thread turns (indices 1..6) advance by exact Pitch/2 = 1.0 per 180° half-arc.
	if dz := arcZs[3] - arcZs[1]; !approx(dz, 2.0) {
		t.Errorf("full-turn pitch = %g, want exact 2.0", dz)
	}
}

// TestThreadMillExactPitchNonIntegerDepth verifies pitch stays exact (1.5 mm/rev) even when
// depth (8 mm) is not an integer multiple of pitch (#151).
func TestThreadMillExactPitchNonIntegerDepth(t *testing.T) {
	cmds, err := GenerateThreadMill(
		gcode.Vector3{Z: 0}, gcode.Vector3{Z: -8},
		ThreadMillParams{MajorRadius: 5, ToolRadius: 1.5, Pitch: 1.5, Internal: true, Climb: true, RetractHeight: 5},
	)
	if err != nil {
		t.Fatalf("GenerateThreadMill: %v", err)
	}
	var zs []float64
	for _, c := range cmds {
		if c.Name == "G3" {
			zs = append(zs, c.Params["Z"])
		}
	}
	// Helix half-arcs start after lead-in (index 0); two half-arcs = one full turn = exact 1.5 mm.
	if got := zs[3] - zs[1]; !approx(got, 1.5) {
		t.Errorf("non-integer depth full-turn Z delta = %g, want exact 1.5", got)
	}
}

// TestThreadMillOrbitRadius checks internal orbit radius and verifies external threads approach
// outside the boss (never plunging through the boss centre) at MinorRadius + ToolRadius (#151).
func TestThreadMillOrbitRadius(t *testing.T) {
	top := gcode.Vector3{X: 0, Y: 0, Z: 0}
	bottom := gcode.Vector3{X: 0, Y: 0, Z: -2}
	internal, err := GenerateThreadMill(top, bottom, ThreadMillParams{MajorRadius: 4, ToolRadius: 1, Pitch: 2, Internal: true, Climb: true})
	if err != nil {
		t.Fatalf("internal: %v", err)
	}
	if r := maxAbsX(internal); !approx(r, 3) {
		t.Errorf("internal orbit radius = %g, want 3 (major 4 − tool 1)", r)
	}
	external, err := GenerateThreadMill(top, bottom, ThreadMillParams{MajorRadius: 4, MinorRadius: 3, ToolRadius: 1, Pitch: 2, Internal: false, Climb: true})
	if err != nil {
		t.Fatalf("external: %v", err)
	}
	for _, c := range external {
		if x, ok := c.Params["X"]; ok && math.Abs(x) < 4-1e-6 {
			t.Errorf("external thread move entered boss (|X|=%g < orbit 4): %+v", math.Abs(x), c)
		}
	}
}

// maxAbsX returns the largest |X| any move reaches (the orbit radius about an axis at X=0).
func maxAbsX(cmds []gcode.Command) float64 {
	m := 0.0
	for _, c := range cmds {
		if x, ok := c.Params["X"]; ok {
			m = math.Max(m, math.Abs(x))
		}
	}
	return m
}

// TestThreadMillErrors covers the degenerate geometry and tool cases.
func TestThreadMillErrors(t *testing.T) {
	top := gcode.Vector3{X: 0, Y: 0, Z: 0}
	bottom := gcode.Vector3{X: 0, Y: 0, Z: -2}
	if _, err := GenerateThreadMill(top, bottom, ThreadMillParams{MajorRadius: 1, ToolRadius: 2, Pitch: 1, Internal: true}); err == nil {
		t.Error("a tool larger than the internal major radius must error")
	}
	if _, err := GenerateThreadMill(top, bottom, ThreadMillParams{MajorRadius: 4, ToolRadius: 1, Pitch: 0, Internal: true}); err == nil {
		t.Error("a non-positive pitch must error")
	}
	if _, err := GenerateThreadMill(top, gcode.Vector3{X: 1, Y: 0, Z: -2}, ThreadMillParams{MajorRadius: 4, Pitch: 1}); err == nil {
		t.Error("a non-vertical thread axis must error")
	}
	if _, err := GenerateThreadMill(top, bottom, ThreadMillParams{MajorRadius: 4, MinorRadius: 3, ToolRadius: 3.1, Pitch: 1, Internal: true}); err == nil {
		t.Error("an internal tool wider than the pilot hole MinorRadius must error")
	}
}
