// SPDX-License-Identifier: GPL-2.0-only

package dressup

import (
	"math"
	"testing"

	"oblikovati.org/cam/bridge/gcode"
)

// TestFitArcsCollapsesCircularPolyline verifies co-circular G1 chords collapse into native G3 (#160).
func TestFitArcsCollapsesCircularPolyline(t *testing.T) {
	const r = 10.0
	cmds := []gcode.Command{
		gcode.NewCommand("G0", map[string]float64{"X": r, "Y": 0, "Z": 0}),
	}
	// 12 chords along a 90° CCW quarter-circle of radius 10 about (0,0).
	for i := 1; i <= 12; i++ {
		ang := (math.Pi / 2) * float64(i) / 12
		cmds = append(cmds, gcode.NewCommand("G1", map[string]float64{"X": r * math.Cos(ang), "Y": r * math.Sin(ang), "F": 400}))
	}
	out := FitArcs(gcode.NewPath(cmds), 0.01)
	g3Count := 0
	for _, c := range out.Commands {
		if c.Name == "G3" {
			g3Count++
			if math.Abs(c.Params["X"]-0) > 1e-6 || math.Abs(c.Params["Y"]-r) > 1e-6 {
				t.Errorf("fitted G3 end = (%g,%g), want (0,10)", c.Params["X"], c.Params["Y"])
			}
			if math.Abs(c.Params["I"]-(-r)) > 1e-4 || math.Abs(c.Params["J"]) > 1e-4 {
				t.Errorf("fitted G3 I/J = (%g,%g), want (-10,0)", c.Params["I"], c.Params["J"])
			}
		}
	}
	if g3Count != 1 {
		t.Errorf("expected 1 fitted G3 arc replacing 12 chords, got %d (total cmds=%d)", g3Count, len(out.Commands))
	}
}

// TestArrayMirrorZCorrectAndBoundary exercises the Wave 5 parity dress-ups (#160).
func TestArrayMirrorZCorrectAndBoundary(t *testing.T) {
	p := gcode.NewPath([]gcode.Command{
		gcode.NewCommand("G0", map[string]float64{"X": 0, "Y": 0, "Z": 5}),
		gcode.NewCommand("G1", map[string]float64{"Z": -1, "F": 100}),
		gcode.NewCommand("G3", map[string]float64{"X": 10, "Y": 0, "I": 5, "J": 0, "F": 400}),
	})

	arr := ApplyArray(p, 2, 2, 20, 30)
	if len(arr.Commands) != 4*len(p.Commands) {
		t.Errorf("2×2 array commands = %d, want %d", len(arr.Commands), 4*len(p.Commands))
	}

	mir := ApplyMirror(p, true, false, 0, 0)
	if mir.Commands[2].Name != "G2" || mir.Commands[2].Params["X"] != -10 || mir.Commands[2].Params["I"] != -5 {
		t.Errorf("X-mirrored G3 should flip to G2 X-10 I-5, got %+v", mir.Commands[2])
	}

	zc := ApplyZCorrect(p, func(x, y float64) float64 { return 0.5 })
	if math.Abs(zc.Commands[1].Params["Z"]-(-0.5)) > 1e-6 {
		t.Errorf("ZCorrect Z = %g, want -0.5", zc.Commands[1].Params["Z"])
	}

	bnd := ApplyBoundary(gcode.NewPath([]gcode.Command{
		gcode.NewCommand("G0", map[string]float64{"X": 0, "Y": 0, "Z": 5}),
		gcode.NewCommand("G1", map[string]float64{"Z": -1}),
		gcode.NewCommand("G1", map[string]float64{"X": 5, "Y": 0}),
		gcode.NewCommand("G1", map[string]float64{"X": 25, "Y": 0}), // outside [0,10]
	}), 0, 0, 10, 10, 5)
	for _, c := range bnd.Commands {
		if c.Name == "G1" && c.Params["X"] > 10 {
			t.Errorf("boundary dress-up failed to clip X=%g", c.Params["X"])
		}
	}
}
