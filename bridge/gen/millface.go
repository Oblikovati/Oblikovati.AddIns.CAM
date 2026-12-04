// SPDX-License-Identifier: GPL-2.0-only

package gen

import (
	"fmt"

	"oblikovati.org/cam/bridge/gcode"
	"oblikovati.org/cam/bridge/geom2d"
)

// Facing patterns. Zigzag sweeps back and forth, linking rows at depth; bidirectional cuts both
// directions but lifts between rows; directional (one-way) cuts every row the same direction for a
// consistent climb, lifting and repositioning between rows; spiral walks concentric rings inward.
const (
	FacePatternZigzag        = "zigzag"
	FacePatternBidirectional = "bidirectional"
	FacePatternDirectional   = "directional"
	FacePatternSpiral        = "spiral"
)

// MillFaceParams configure a face-milling (facing) pass.
type MillFaceParams struct {
	ToolRadius float64 // mm
	StepOver   float64 // fraction of the tool diameter between passes (0..1); 0 → 0.5
	Pattern    string  // FacePattern* (default zigzag); empty + Spiral=true → spiral, for compatibility
	Angle      float64 // raster angle in degrees (0 = rows along X); ignored by the spiral pattern
	Spiral     bool    // legacy flag: clear with the inward spiral instead of a raster (use Pattern instead)
}

// GenerateMillFace clears the top of the stock over the boundary at each depth level. Raster
// patterns slice the un-inset boundary with a tool-radius pass extension so the cutter enters/exits
// outside stock and clears all corners cleanly; spiral walks inward offsets of the polygon (#147).
func GenerateMillFace(boundary geom2d.Polygon, levels []float64, feeds Feeds, p MillFaceParams) ([]gcode.Command, error) {
	if p.ToolRadius <= 0 {
		return nil, fmt.Errorf("face milling needs a positive tool radius, got %g", p.ToolRadius)
	}
	if p.StepOver > 1.0 {
		return nil, fmt.Errorf("face milling step-over must be <= 1.0, got %g", p.StepOver)
	}
	if len(boundary) < 3 {
		return nil, fmt.Errorf("face milling boundary needs at least 3 points, got %d", len(boundary))
	}
	spacing := stepDistanceFrac(p.StepOver, p.ToolRadius)

	if facingPattern(p) == FacePatternSpiral {
		rings := faceSpiralFromBoundary(boundary, p.ToolRadius, spacing)
		if len(rings) == 0 {
			return nil, fmt.Errorf("face milling: tool radius %g too large for the spiral region", p.ToolRadius)
		}
		var cmds []gcode.Command
		for _, z := range levels {
			cmds = append(cmds, walkSpiral(rings, z, feeds, true)...)
		}
		return cmds, nil
	}

	oneWay := facingPattern(p) == FacePatternDirectional
	linked := facingPattern(p) == FacePatternZigzag
	var cmds []gcode.Command
	for _, z := range levels {
		cmds = append(cmds, facingRasterLevel(boundary, z, feeds, p.ToolRadius, spacing, p.Angle, oneWay, linked)...)
	}
	return cmds, nil
}

// faceSpiralFromBoundary builds concentric facing rings directly from the polygon boundary (not
// its AABB), starting at delta = min(0, spacing - toolRadius) so corners are cleared (#147).
func faceSpiralFromBoundary(boundary geom2d.Polygon, toolRadius, spacing float64) []geom2d.Polygon {
	startOffset := spacing - toolRadius
	if startOffset > 0 {
		startOffset = 0
	}
	outer := boundary.EnsureCCW()
	if startOffset < 0 {
		off, ok := geom2d.Offset(outer, startOffset)
		if !ok {
			return nil
		}
		outer = off
	}
	return faceSpiralRings(outer, spacing)
}

// facingPattern resolves the requested facing pattern, honouring the explicit Pattern, then the
// legacy Spiral flag, defaulting to zigzag.
func facingPattern(p MillFaceParams) string {
	if p.Pattern != "" {
		return p.Pattern
	}
	if p.Spiral {
		return FacePatternSpiral
	}
	return FacePatternZigzag
}

// facingCut is one raster pass: a cut from a to b with its row index.
type facingCut struct {
	row  int
	a, b geom2d.Point2
}

// facingRasterLevel builds one depth level's raster passes over the raw boundary at the requested
// angle, extending each pass by toolRadius at both ends for clean entry/exit and full corner
// clearance (#147).
func facingRasterLevel(boundary geom2d.Polygon, z float64, feeds Feeds, toolRadius, spacing, angleDeg float64, oneWay, linked bool) []gcode.Command {
	primary, step := facingAxes(angleDeg)
	origin := boundary.Centroid()
	minT, maxT := projectBounds(boundary, step, origin)
	var passes []facingCut
	for rowIdx, t := range facingStepPositions(boundary, step, origin, toolRadius, spacing) {
		sliceT := clampFacingSliceT(t, minT, maxT)
		for _, seg := range facingSliceSegments(boundary, primary, step, origin, sliceT) {
			passes = append(passes, facingCut{
				row: rowIdx,
				a:   rasterPoint(origin, primary, step, seg[0]-toolRadius, t),
				b:   rasterPoint(origin, primary, step, seg[1]+toolRadius, t),
			})
		}
	}
	return walkFacingPasses(passes, z, feeds, oneWay, linked)
}

// clampFacingSliceT clamps a raster line's slicing coordinate slightly inside [minT, maxT] when
// a pass overhangs outside the boundary edge (StepOver < 0.5), so the pass still spans the edge (#147).
func clampFacingSliceT(t, minT, maxT float64) float64 {
	const eps = 1e-4
	if maxT-minT <= 2*eps {
		return (minT + maxT) / 2
	}
	if t < minT+eps {
		return minT + eps
	}
	if t > maxT-eps {
		return maxT - eps
	}
	return t
}

// walkFacingPasses emits the moves for the ordered raster passes, alternating direction by row
// index (not flat segment index) (#147).
func walkFacingPasses(passes []facingCut, z float64, feeds Feeds, oneWay, linked bool) []gcode.Command {
	var cmds []gcode.Command
	plunged := false
	for _, c := range passes {
		a, b := c.a, c.b
		if !oneWay && c.row%2 == 1 {
			a, b = b, a // alternate the cut direction on every other row
		}
		switch {
		case !plunged:
			cmds = append(cmds, plungeAt(a, z, feeds)...)
			plunged = true
		case linked:
			cmds = append(cmds, feedMove(a, feeds.Horiz)) // stay down, link to the next row's start
		default:
			cmds = append(cmds, plungeAt(a, z, feeds)...)
		}
		cmds = append(cmds, feedMove(b, feeds.Horiz)) // cut the pass
	}
	if plunged {
		cmds = append(cmds, gcode.NewCommand("G0", map[string]float64{"Z": feeds.ClearanceZ}))
	}
	return cmds
}

// insetRect builds the CCW rectangle the facing passes stay within (the region inset by the tool
// radius), used as the outer ring of the spiral facing pattern.
func insetRect(x0, y0, x1, y1 float64) geom2d.Polygon {
	return geom2d.Polygon{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}}
}

// faceSpiralRings builds the concentric facing rings for the spiral pattern: the inset rectangle,
// then itself offset inward by the spacing each time until an offset collapses at the centre. The
// rings are linked into one continuous stay-down spiral by walkSpiral, so the cut keeps a
// consistent climb direction and constant engagement — a cleaner facing finish than the zigzag.
func faceSpiralRings(rect geom2d.Polygon, spacing float64) []geom2d.Polygon {
	rings := []geom2d.Polygon{rect.EnsureCCW()}
	if spacing <= 0 {
		return rings
	}
	for d := spacing; ; d += spacing {
		ring, ok := geom2d.Offset(rect, -d)
		if !ok {
			break
		}
		rings = append(rings, ring)
	}
	return rings
}

// stepDistanceFrac converts a step-over fraction of the tool diameter to a distance (mm),
// defaulting to half the diameter.
func stepDistanceFrac(frac, radius float64) float64 {
	if frac <= 0 {
		frac = defaultStepOver
	}
	return frac * 2 * radius
}

// bounds returns the axis-aligned bounding box of a polygon.
func bounds(p geom2d.Polygon) (minX, minY, maxX, maxY float64) {
	minX, minY = p[0].X, p[0].Y
	maxX, maxY = p[0].X, p[0].Y
	for _, v := range p[1:] {
		minX, maxX = minf(minX, v.X), maxf(maxX, v.X)
		minY, maxY = minf(minY, v.Y), maxf(maxY, v.Y)
	}
	return minX, minY, maxX, maxY
}

func minf(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func maxf(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
