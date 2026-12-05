// SPDX-License-Identifier: GPL-2.0-only

package gen

import (
	"fmt"
	"math"

	"oblikovati.org/cam/bridge/gcode"
	"oblikovati.org/cam/bridge/geom2d"
)

// ChamferParams configure a chamfer / edge-break pass cut with a V-shaped chamfer tool. The
// tool flank bevels the top edge of the contour: the tip traces the boundary offset to the edge
// side by the chamfer width, riding at a depth set by the tool's included angle so the flank
// produces a bevel exactly Width wide. A sharp-tipped V-tool is assumed (no tip radius).
type ChamferParams struct {
	Width        float64 // mm — horizontal width of the bevel face
	ToolAngleDeg float64 // included angle of the V-tool (degrees); <=0 → 90°, must be < 180°
	TipDiameter  float64 // mm — flat tip diameter of the V-tool (0 = sharp tip)
	ExtraDepth   float64 // mm — extra depth past bevel bottom so the zero-SFM tip clears the edge
	Side         string  // SideOutside | SideInside | SideOn — which side of the boundary the edge faces
	Climb        bool    // climb vs conventional milling
	Passes       int     // number of flank passes to reach full width (>1 roughs a wide bevel); 0/1 → single pass
	Open         bool    // true to deburr an open polyline without closing back to start
}

// defaultChamferAngleDeg is the V-tool included angle used when ToolAngleDeg is unset — 90°,
// whose 45° half-angle makes the chamfer depth equal its width.
const defaultChamferAngleDeg = 90.0

// maxChamferPasses caps the flank passes so a huge count can't explode the path.
const maxChamferPasses = 100

// GenerateChamfer cuts the bevel around the boundary with a V-tool. For a V-tool with half-angle
// α, tip radius r_tip, and extra depth h, cutting a horizontal bevel of width W requires:
//
//	depth  = W / tan(α) + h
//	offset = r_tip + h * tan(α)   (0 for a sharp tip with h = 0, so the flank cuts [-W, 0])
//
// With Passes > 1 the bevel is stepped in flank passes from top down to full width (#148).
func GenerateChamfer(boundary geom2d.Polygon, top float64, feeds Feeds, p ChamferParams) ([]gcode.Command, error) {
	if p.Width <= 0 {
		return nil, fmt.Errorf("chamfer needs a positive width, got %g", p.Width)
	}
	if p.ToolAngleDeg >= 180 {
		return nil, fmt.Errorf("chamfer tool angle must be < 180°, got %g", p.ToolAngleDeg)
	}
	if p.TipDiameter < 0 || p.ExtraDepth < 0 {
		return nil, fmt.Errorf("chamfer tip diameter (%g) and extra depth (%g) cannot be negative", p.TipDiameter, p.ExtraDepth)
	}
	minPts := 3
	if p.Open {
		minPts = 2
	}
	if len(boundary) < minPts {
		return nil, fmt.Errorf("chamfer boundary needs at least %d points, got %d", minPts, len(boundary))
	}
	tan := math.Tan(chamferHalfAngle(p.ToolAngleDeg))
	offsetDist := p.TipDiameter/2 + p.ExtraDepth*tan
	if !p.Open {
		if _, err := chamferTipPath(boundary, p.Side, offsetDist, p.Width); err != nil {
			return nil, err
		}
	}
	n := chamferPasses(p.Passes)

	var cmds []gcode.Command
	for j := 1; j <= n; j++ {
		w := p.Width * float64(j) / float64(n)
		z := top - (w/tan + p.ExtraDepth)
		if p.Open {
			cmds = append(cmds, walkOpenPath(boundary, z, feeds)...)
			continue
		}
		tip, err := chamferTipPath(boundary, p.Side, offsetDist, w)
		if err != nil {
			continue
		}
		cmds = append(cmds, walkLoop(orientForSide(tip, p.Climb, p.Side), z, feeds)...)
	}
	return cmds, nil
}

// chamferPasses clamps the flank-pass count to at least one and no more than the cap.
func chamferPasses(passes int) int {
	if passes < 1 {
		return 1
	}
	if passes > maxChamferPasses {
		return maxChamferPasses
	}
	return passes
}

// chamferHalfAngle returns the V-tool half-angle in radians, defaulting to 45° (a 90° tool).
func chamferHalfAngle(angleDeg float64) float64 {
	if angleDeg <= 0 {
		angleDeg = defaultChamferAngleDeg
	}
	return angleDeg / 2 * math.Pi / 180
}

// chamferTipPath offsets the boundary to the edge side by offsetDist (tipRadius + extraDepth*tan).
// On SideInside it also verifies the chamfer width fits inside the feature (#148).
func chamferTipPath(boundary geom2d.Polygon, side string, offsetDist, width float64) (geom2d.Polygon, error) {
	if side == SideInside {
		if _, ok := geom2d.Offset(boundary, -(offsetDist + width)); !ok {
			return nil, fmt.Errorf("chamfer side %q: width %g collapses the contour — too wide for the feature", side, width)
		}
	}
	if side == SideOn || offsetDist <= 1e-9 {
		return boundary.EnsureCCW(), nil
	}
	d := offsetDist
	if side == SideInside {
		d = -d
	}
	tip, ok := geom2d.Offset(boundary, d)
	if !ok {
		return nil, fmt.Errorf("chamfer side %q: offset %g collapses the contour", side, offsetDist)
	}
	return tip, nil
}
