// SPDX-License-Identifier: GPL-2.0-only

package gen

import (
	"fmt"

	"oblikovati.org/cam/bridge/gcode"
	"oblikovati.org/cam/bridge/geom2d"
)

// RestParams configure rest machining — clearing only the stock a previous, larger tool left
// behind. A tool of radius R can bring its centre no closer than R to the wall, so it leaves an
// uncut band hugging the boundary (and the concave corners). The current, smaller tool of radius
// ToolRadius clears that band: the concentric rings at offsets [ToolRadius, PrevRadius) from the
// boundary, which is precisely the wall stock the previous tool could not reach. PrevRadius must
// exceed ToolRadius (the rest tool has to be smaller than the one it follows).
type RestParams struct {
	ToolRadius float64
	PrevRadius float64
	StepOver   float64 // fraction of tool diameter between rings (0..1); 0 → defaultStepOver
	Climb      bool
	Islands    []geom2d.Polygon // standing regions; their walls leave their own uncut band to clear
}

// GenerateRest clears the uncut wall band left by a previous tool of radius PrevRadius: the
// boundary offset inward from one current-tool radius out to (but not reaching) the previous
// tool's radius, walked ring-by-ring at each depth level. The interior, which the previous tool
// already cleared, is left untouched. The offset & ring primitives are the same as the pocket's;
// rest machining differs only in WHICH rings it cuts — the rest-machining option of the
// clearing operations.
func GenerateRest(boundary geom2d.Polygon, levels []float64, feeds Feeds, p RestParams) ([]gcode.Command, error) {
	if p.ToolRadius <= 0 {
		return nil, fmt.Errorf("rest machining needs a positive tool radius, got %g", p.ToolRadius)
	}
	if p.PrevRadius <= p.ToolRadius {
		return nil, fmt.Errorf("rest machining needs a previous tool larger than the current one: prev radius %g <= current %g", p.PrevRadius, p.ToolRadius)
	}
	if p.StepOver > 1.0 {
		return nil, fmt.Errorf("rest machining step-over must be <= 1.0, got %g", p.StepOver)
	}
	// When Clipper2 booleans are available, clear only the true uncut rest regions (clearable minus
	// what PrevRadius actually cleared) — concave corners and narrow passages (#148).
	if regions, ok := booleanRestRegions(boundary, p); ok && len(regions) > 0 {
		return walkRestRegions(regions, levels, feeds, p), nil
	}
	return generateFallbackRest(boundary, levels, feeds, p)
}

// booleanRestRegions computes the exact uncut stock left by PrevRadius:
//
//	clearable   = (boundary - islands) inset by ToolRadius
//	prevCleared = ((boundary - islands) inset by PrevRadius) outset by PrevRadius
//	restArea    = clearable - prevCleared
func booleanRestRegions(boundary geom2d.Polygon, p RestParams) ([]geom2d.Polygon, bool) {
	outerReach, ok := geom2d.Offset(boundary, -p.ToolRadius)
	if !ok {
		return nil, false
	}
	clearable := []geom2d.Polygon{outerReach}
	if len(p.Islands) > 0 {
		grown := grownIslands(p.Islands, p.ToolRadius)
		sub, ok := geom2d.SubtractPolygons(clearable, grown)
		if !ok {
			return nil, false
		}
		clearable = sub
	}
	prevOuter, ok := geom2d.Offset(boundary, -p.PrevRadius)
	if !ok {
		return clearable, true // previous tool could not enter at all; entire region is rest
	}
	prevRegion := []geom2d.Polygon{prevOuter}
	if len(p.Islands) > 0 {
		prevGrown := grownIslands(p.Islands, p.PrevRadius)
		if sub, ok := geom2d.SubtractPolygons(prevRegion, prevGrown); ok {
			prevRegion = sub
		}
	}
	prevCleared := geom2d.OffsetMany(prevRegion, p.PrevRadius)
	if len(prevCleared) == 0 {
		return clearable, true
	}
	// Shrink prevCleared back by ToolRadius so tool-centre trajectories stay inside restArea.
	prevCenters := geom2d.OffsetMany(prevCleared, -p.ToolRadius)
	if len(prevCenters) == 0 {
		return clearable, true
	}
	return geom2d.SubtractPolygons(clearable, prevCenters)
}

// walkRestRegions clears each boolean rest region with concentric inward rings.
func walkRestRegions(regions []geom2d.Polygon, levels []float64, feeds Feeds, p RestParams) []gcode.Command {
	spacing := p.stepDistance()
	var rings []geom2d.Polygon
	for _, reg := range regions {
		rings = append(rings, reg.EnsureCCW())
		for d := spacing; ; d += spacing {
			off, ok := geom2d.Offset(reg, -d)
			if !ok {
				break
			}
			rings = append(rings, off)
			if spacing <= 0 {
				break
			}
		}
	}
	var cmds []gcode.Command
	for _, z := range levels {
		for _, ring := range rings {
			cmds = append(cmds, walkLoop(orient(ring, p.Climb), z, feeds)...)
		}
	}
	return cmds
}

// generateFallbackRest is the non-cgo fallback when Clipper2 is unavailable, ordering passes
// inner-to-wall and clipping island bands against the outer wall and sibling islands (#148).
func generateFallbackRest(boundary geom2d.Polygon, levels []float64, feeds Feeds, p RestParams) ([]gcode.Command, error) {
	rings := restRings(boundary, p.ToolRadius, p.PrevRadius, p.stepDistance())
	if len(rings) == 0 {
		return nil, fmt.Errorf("rest machining: no wall band to clear (tool radius %g, previous %g, area %g)", p.ToolRadius, p.PrevRadius, boundary.Area())
	}
	outerReach, hasOuter := geom2d.Offset(boundary, -p.ToolRadius)
	keepouts := grownIslands(p.Islands, p.ToolRadius)
	islandBands := restIslandBands(p.Islands, p.ToolRadius, p.PrevRadius, p.stepDistance())
	var cmds []gcode.Command
	for _, z := range levels {
		for i := len(rings) - 1; i >= 0; i-- { // inner-to-wall avoids slamming full-slot into corners
			oriented := orient(rings[i], p.Climb)
			if len(keepouts) == 0 {
				cmds = append(cmds, walkLoop(oriented, z, feeds)...)
				continue
			}
			for _, run := range clipRingAroundIslands(oriented, keepouts) {
				cmds = append(cmds, walkOpenPath(run, z, feeds)...)
			}
		}
		for _, ring := range islandBands {
			oriented := orientForSide(ring, p.Climb, SideOutside)
			runs := [][]geom2d.Point2{closeLoop(oriented)}
			if hasOuter {
				runs = clipRunsInside(runs, outerReach)
			}
			for _, run := range runs {
				cmds = append(cmds, walkOpenPath(run, z, feeds)...)
			}
		}
	}
	return cmds, nil
}

// restIslandBands builds the wall-band rings around each island. A previous, larger tool could
// bring its centre no closer than its radius to an island wall, so it leaves an uncut band hugging
// every island just as it does the outer boundary. The current tool clears it with rings offset
// OUTWARD from each island — from one current-tool radius (the tool just touching the island wall)
// out to (but not reaching) the previous tool's radius. Islands set close together do not mutually
// clip their bands (the common case is well-separated islands).
func restIslandBands(islands []geom2d.Polygon, radius, prevRadius, spacing float64) []geom2d.Polygon {
	var rings []geom2d.Polygon
	for _, isl := range islands {
		if len(isl) < 3 {
			continue
		}
		ccw := isl.EnsureCCW()
		for d := radius; d < prevRadius; d += spacing {
			ring, ok := geom2d.Offset(ccw, d) // positive offset grows the island outward
			if !ok {
				break
			}
			rings = append(rings, ring)
			if spacing <= 0 { // guard against a non-advancing loop
				break
			}
		}
	}
	return rings
}

// stepDistance is the spacing between rings in millimetres (step-over fraction × tool diameter),
// defaulting to defaultStepOver of the diameter when unset.
func (p RestParams) stepDistance() float64 {
	frac := p.StepOver
	if frac <= 0 {
		frac = defaultStepOver
	}
	return frac * 2 * p.ToolRadius
}

// restRings builds the wall-band rings from the current tool's wall pass (offset by one radius,
// so the tool just touches the boundary) inward by the spacing, stopping before the previous
// tool's reach — everything from there inward was already cleared. A collapsing offset (the band
// pinches out in a narrow feature) ends the band early.
func restRings(boundary geom2d.Polygon, radius, prevRadius, spacing float64) []geom2d.Polygon {
	var rings []geom2d.Polygon
	for d := radius; d < prevRadius; d += spacing {
		ring, ok := geom2d.Offset(boundary, -d)
		if !ok {
			break
		}
		rings = append(rings, ring)
		if spacing <= 0 { // guard against a non-advancing loop
			break
		}
	}
	return rings
}
