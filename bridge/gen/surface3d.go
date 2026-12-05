// SPDX-License-Identifier: GPL-2.0-only

package gen

import (
	"fmt"
	"math"

	"oblikovati.org/cam/bridge/gcode"
	"oblikovati.org/cam/bridge/geom2d"
)

// SurfaceFinishParams configure a parallel 3D finishing pass built from drop-cutter rows.
type SurfaceFinishParams struct {
	ClearanceZ   float64        // rapid/retract plane above the part (mm)
	Zigzag       bool           // alternate row direction (true) vs one-way passes (false)
	StayDown     bool           // transition directly between adjacent zigzag rows without retracting (#153)
	StepDown     float64        // Z roughing step-down (mm); <=0 → single finishing pass (#153)
	StartDepth   float64        // top Z for multi-pass step-down (mm) (#153)
	FinalDepth   float64        // minimum Z clamp (mm) when HasFinalDepth is true (#153)
	HasFinalDepth bool          // enable FinalDepth lower clamp (#153)
	DepthOffset  float64        // Z allowance added to surface Z (mm, >0 leaves finishing stock) (#153)
	Boundary     geom2d.Polygon // optional XY clipping boundary; empty → uncut stock extent (#153)
}

// GenerateSurfaceFinish turns drop-cutter cutter-location rows (each a scan line's points
// already riding the surface, mm) into a single-pass or multi-pass Z-stepped 3D toolpath,
// optionally clipped to Boundary and using stay-down zigzag transitions (#153).
func GenerateSurfaceFinish(rows [][]gcode.Vector3, feeds Feeds, p SurfaceFinishParams) ([]gcode.Command, error) {
	clipped := clipSurfaceRows(rows, p.Boundary, p.DepthOffset, p.FinalDepth, p.HasFinalDepth)
	if len(clipped) == 0 {
		return nil, fmt.Errorf("3D finish produced no usable rows (need at least one scan line with 2+ points)")
	}
	layers := surfaceDepthLayers(clipped, p)
	var cmds []gcode.Command
	for _, layerZ := range layers {
		cmds = append(cmds, emitSurfaceLayer(clipped, layerZ, feeds, p)...)
	}
	return append(cmds, gcode.NewCommand("G0", map[string]float64{"Z": p.ClearanceZ})), nil
}

// surfaceDepthLayers returns the descending Z clamp heights (one -Inf entry for a single pass).
func surfaceDepthLayers(rows [][]gcode.Vector3, p SurfaceFinishParams) []float64 {
	if p.StepDown <= 0 {
		return []float64{math.Inf(-1)}
	}
	minZ, maxZ := math.Inf(1), math.Inf(-1)
	for _, row := range rows {
		for _, pt := range row {
			minZ = math.Min(minZ, pt.Z)
			maxZ = math.Max(maxZ, pt.Z)
		}
	}
	top := p.StartDepth
	if top <= minZ {
		top = maxZ
	}
	bot := minZ
	if p.HasFinalDepth && p.FinalDepth > bot {
		bot = p.FinalDepth
	}
	if top <= bot {
		return []float64{math.Inf(-1)}
	}
	return DepthLevels(top, bot, p.StepDown)
}

// emitSurfaceLayer emits all rows clamped to >= layerZ, with optional zigzag stay-down transitions.
func emitSurfaceLayer(rows [][]gcode.Vector3, layerZ float64, feeds Feeds, p SurfaceFinishParams) []gcode.Command {
	var cmds []gcode.Command
	emitted := 0
	for _, row := range rows {
		pts := orientRow(row, p.Zigzag && emitted%2 == 1)
		first := clampSurfaceZ(pts[0], layerZ)
		if emitted > 0 && p.Zigzag && p.StayDown {
			cmds = append(cmds, gcode.NewCommand("G1", map[string]float64{"X": first.X, "Y": first.Y, "Z": first.Z, "F": feeds.Horiz}))
		} else {
			cmds = append(cmds, leadInSurface(first, feeds, p.ClearanceZ)...)
		}
		for _, pt := range pts[1:] {
			c := clampSurfaceZ(pt, layerZ)
			cmds = append(cmds, gcode.NewCommand("G1", map[string]float64{"X": c.X, "Y": c.Y, "Z": c.Z, "F": feeds.Horiz}))
		}
		emitted++
	}
	return cmds
}

func clampSurfaceZ(pt gcode.Vector3, layerZ float64) gcode.Vector3 {
	if pt.Z < layerZ {
		pt.Z = layerZ
	}
	return pt
}

// clipSurfaceRows applies DepthOffset, optional FinalDepth clamping, and optional XY Boundary
// clipping (splitting rows into contiguous inside-boundary segments of >=2 points) (#153).
func clipSurfaceRows(rows [][]gcode.Vector3, boundary geom2d.Polygon, depthOffset, finalDepth float64, hasFinal bool) [][]gcode.Vector3 {
	hasBound := len(boundary) >= 3
	var out [][]gcode.Vector3
	for _, row := range rows {
		var cur []gcode.Vector3
		for _, pt := range row {
			if hasBound && !boundary.Contains(geom2d.Point2{X: pt.X, Y: pt.Y}) {
				if len(cur) >= 2 {
					out = append(out, cur)
				}
				cur = nil
				continue
			}
			pt.Z += depthOffset
			if hasFinal && pt.Z < finalDepth {
				pt.Z = finalDepth
			}
			cur = append(cur, pt)
		}
		if len(cur) >= 2 {
			out = append(out, cur)
		}
	}
	return out
}

// leadInSurface retracts to clearance, rapids over the row's first point, and plunges to it.
func leadInSurface(first gcode.Vector3, feeds Feeds, clearanceZ float64) []gcode.Command {
	return []gcode.Command{
		gcode.NewCommand("G0", map[string]float64{"Z": clearanceZ}),
		gcode.NewCommand("G0", map[string]float64{"X": first.X, "Y": first.Y}),
		gcode.NewCommand("G1", map[string]float64{"Z": first.Z, "F": feeds.Vert}),
	}
}

// orientRow returns the row reversed when this pass runs the opposite direction (zigzag).
func orientRow(row []gcode.Vector3, flip bool) []gcode.Vector3 {
	if !flip {
		return row
	}
	out := make([]gcode.Vector3, len(row))
	for i, p := range row {
		out[len(row)-1-i] = p
	}
	return out
}
