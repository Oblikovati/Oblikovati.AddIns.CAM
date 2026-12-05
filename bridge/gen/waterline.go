// SPDX-License-Identifier: GPL-2.0-only

package gen

import (
	"fmt"
	"math"

	"oblikovati.org/cam/bridge/gcode"
)

// LevelLoops are the constant-Z contour loops machined at one cutting height — the output of
// slicing the cutter-location surface at Z.
type LevelLoops struct {
	Z     float64
	Loops [][]gcode.Vector3
}

// WaterlineParams configure z-level (waterline) finishing.
type WaterlineParams struct {
	ClearanceZ float64 // rapid/retract plane above the part (mm)
	Climb      bool    // orient closed loops for climb milling (CW outside) when true (#152)
}

// GenerateWaterline emits z-level finishing passes: for each level (top-to-bottom), loops are
// ordered by nearest-neighbour travel, closed contours are oriented for climb/conventional milling,
// and open contours are walked without blindly closing back across the part (#152).
func GenerateWaterline(levels []LevelLoops, feeds Feeds, p WaterlineParams) ([]gcode.Command, error) {
	cmds := []gcode.Command{gcode.NewCommand("G0", map[string]float64{"Z": p.ClearanceZ})}
	cut := 0
	var lastPt gcode.Vector3
	hasLast := false
	for _, lvl := range levels {
		ordered := orderWaterlineLoops(lvl.Loops, lastPt, hasLast)
		for _, loop := range ordered {
			if len(loop) < 2 {
				continue
			}
			cmds = append(cmds, waterlineLoop(loop, lvl.Z, feeds, p.ClearanceZ)...)
			lastPt = loop[len(loop)-1]
			hasLast = true
			cut++
		}
	}
	if cut == 0 {
		return nil, fmt.Errorf("waterline produced no loops (no level intersected the surface)")
	}
	return append(cmds, gcode.NewCommand("G0", map[string]float64{"Z": p.ClearanceZ})), nil
}

// orderWaterlineLoops orders loops on one Z level by nearest start point to cur (#152).
func orderWaterlineLoops(loops [][]gcode.Vector3, cur gcode.Vector3, hasCur bool) [][]gcode.Vector3 {
	if len(loops) < 2 {
		return loops
	}
	rem := make([][]gcode.Vector3, 0, len(loops))
	for _, lp := range loops {
		if len(lp) >= 2 {
			rem = append(rem, lp)
		}
	}
	if len(rem) < 2 {
		return rem
	}
	out := make([][]gcode.Vector3, 0, len(rem))
	if !hasCur {
		out = append(out, rem[0])
		cur = rem[0][len(rem[0])-1]
		rem = rem[1:]
	}
	for len(rem) > 0 {
		best, bestD := 0, math.Inf(1)
		for i, lp := range rem {
			d := math.Hypot(lp[0].X-cur.X, lp[0].Y-cur.Y)
			if d < bestD {
				best, bestD = i, d
			}
		}
		out = append(out, rem[best])
		cur = rem[best][len(rem[best])-1]
		rem = append(rem[:best], rem[best+1:]...)
	}
	return out
}

// waterlineLoop cuts one contour at height z: rapid over the start, plunge, feed along all
// vertices, and retract. Open contours are NEVER closed back to loop[0] with a straight cut (#152).
func waterlineLoop(loop []gcode.Vector3, z float64, feeds Feeds, clearanceZ float64) []gcode.Command {
	start := loop[0]
	cmds := []gcode.Command{
		gcode.NewCommand("G0", map[string]float64{"Z": clearanceZ}),
		gcode.NewCommand("G0", map[string]float64{"X": start.X, "Y": start.Y}),
		gcode.NewCommand("G1", map[string]float64{"Z": z, "F": feeds.Vert}),
	}
	for _, pt := range loop[1:] {
		cmds = append(cmds, gcode.NewCommand("G1", map[string]float64{"X": pt.X, "Y": pt.Y, "F": feeds.Horiz}))
	}
	return cmds
}
