// SPDX-License-Identifier: GPL-2.0-only

// Package dressup holds toolpath dressups: transforms applied to a generated path to add
// manufacturing features the raw geometry does not — holding tabs, dogbone corner relief, …
// A dressup takes a gcode.Path and returns a modified one, leaf of the CAM add-in (it depends
// only on the toolpath model).
package dressup

import (
	"math"
	"sort"

	"oblikovati.org/cam/bridge/gcode"
)

// TagParams configure holding tabs: Count tabs spaced evenly by
// cutting arc-length, each Width long, lifting the tool Height above the cut so a bridge of
// material is left holding the part to the stock.
type TagParams struct {
	Count      int     // number of tabs around the contour
	Width      float64 // finished tab length along the path (mm)
	Height     float64 // tab height above the deepest cut Z (mm)
	ToolRadius float64 // cutter radius (mm); widens each tab lift by 2*ToolRadius so the physical tab keeps Width (#155)
}

// ApplyTags lifts the tool over evenly spaced holding tabs on a profile path. Tabs are aligned
// per Z pass (resetting arc-length per pass so upper passes never cut through lower tabs), widened
// by 2*ToolRadius, only applied to passes below minZ+Height, and bridged with explicit vertical
// lift/drop moves so tabs are never milled diagonally (#155).
func ApplyTags(path gcode.Path, p TagParams) gcode.Path {
	if p.Count <= 0 || p.Width <= 0 {
		return path
	}
	passes := cuttingPasses(path)
	if len(passes) == 0 {
		return path
	}
	minZ := math.Inf(1)
	for _, pass := range passes {
		for _, m := range pass {
			if m.cutZ < minZ {
				minZ = m.cutZ
			}
		}
	}
	tabTopZ := minZ + p.Height
	halfW := p.Width/2 + math.Max(0, p.ToolRadius)

	type movePlan struct {
		m     cutMove
		spans []tabSpan
	}
	byIndex := make(map[int]movePlan)
	for _, pass := range passes {
		if len(pass) == 0 || pass[len(pass)-1].end <= 1e-9 {
			continue
		}
		spans := tabSpans(pass[len(pass)-1].end, p.Count, halfW)
		for _, m := range pass {
			if m.cutZ < tabTopZ-1e-9 {
				byIndex[m.index] = movePlan{m: m, spans: spans}
			}
		}
	}
	if len(byIndex) == 0 {
		return path
	}

	out := make([]gcode.Command, 0, len(path.Commands)+len(byIndex)*2)
	for i, c := range path.Commands {
		if plan, ok := byIndex[i]; ok {
			out = append(out, splitOverTabs(c, plan.m, plan.spans, tabTopZ)...)
		} else {
			out = append(out, cloneCommand(c))
		}
	}
	return gcode.Path{Commands: out}
}

// splitOverTabs splits one cutting move at every tab boundary it crosses, emitting explicit
// vertical lift/drop moves at tab edges so the cutter never ramps diagonally through a tab (#155).
func splitOverTabs(c gcode.Command, m cutMove, spans []tabSpan, tabTopZ float64) []gcode.Command {
	length := m.end - m.start
	if length <= 1e-12 {
		return []gcode.Command{cloneCommand(c)}
	}
	stops := []float64{m.start}
	for _, s := range spans {
		stops = appendIfInside(stops, s.lo, m.start, m.end)
		stops = appendIfInside(stops, s.hi, m.start, m.end)
	}
	stops = append(stops, m.end)
	sort.Float64s(stops)

	moves := make([]gcode.Command, 0, (len(stops)-1)*2)
	feed, hasF := c.Params["F"]
	curZ := m.cutZ
	for k := 1; k < len(stops); k++ {
		if stops[k]-stops[k-1] <= 1e-12 {
			continue
		}
		t := (stops[k] - m.start) / length
		wantZ := m.cutZ
		if insideTab((stops[k-1]+stops[k])/2, spans) {
			wantZ = tabTopZ
		}
		if math.Abs(wantZ-curZ) > 1e-9 {
			zMove := map[string]float64{"Z": wantZ}
			if hasF {
				zMove["F"] = feed
			}
			moves = append(moves, gcode.NewCommand("G1", zMove))
			curZ = wantZ
		}
		params := map[string]float64{"X": m.sx + (m.ex-m.sx)*t, "Y": m.sy + (m.ey-m.sy)*t, "Z": wantZ}
		if hasF {
			params["F"] = feed
		}
		moves = append(moves, gcode.NewCommand("G1", params))
	}
	if math.Abs(curZ-m.cutZ) > 1e-9 {
		zMove := map[string]float64{"Z": m.cutZ}
		if hasF {
			zMove["F"] = feed
		}
		moves = append(moves, gcode.NewCommand("G1", zMove))
	}
	return moves
}

// appendIfInside adds a tab-boundary arc-length to the split stops when it falls strictly inside
// the segment (start, end).
func appendIfInside(stops []float64, at, start, end float64) []float64 {
	if at > start && at < end {
		return append(stops, at)
	}
	return stops
}

// cutMove records a cutting move: its index in the path, the cutting-arc-length span its segment
// covers ([start, end]), the segment's XY endpoints, and the cut depth in effect.
type cutMove struct {
	index          int
	start, end     float64
	sx, sy, ex, ey float64
	cutZ           float64
}

// cuttingPasses groups cutting G1 moves into separate per-Z-level passes (resetting arc length on
// every rapid or Z change) so tabs align vertically across multi-pass profiles (#155).
func cuttingPasses(path gcode.Path) [][]cutMove {
	var passes [][]cutMove
	var cur []cutMove
	var curZ, px, py, dist float64
	posKnown := false
	flush := func() {
		if len(cur) > 0 {
			passes = append(passes, cur)
			cur = nil
			dist = 0
		}
	}
	for i, c := range path.Commands {
		if c.Name == "G0" {
			flush()
		}
		if z, ok := c.Params["Z"]; ok {
			if len(cur) > 0 && math.Abs(z-curZ) > 1e-9 {
				flush()
			}
			curZ = z
		}
		nx, ny := px, py
		_, hasX := c.Params["X"]
		if hasX {
			nx = c.Params["X"]
		}
		_, hasY := c.Params["Y"]
		if hasY {
			ny = c.Params["Y"]
		}
		if c.Name == "G1" && (hasX || hasY) && posKnown {
			seg := math.Hypot(nx-px, ny-py)
			if seg > 1e-12 {
				start := dist
				dist += seg
				cur = append(cur, cutMove{index: i, start: start, end: dist, sx: px, sy: py, ex: nx, ey: ny, cutZ: curZ})
			}
		}
		if hasX || hasY {
			px, py, posKnown = nx, ny, true
		}
	}
	flush()
	return passes
}

// tabSpan is a tab's arc-length interval [lo, hi] along the contour.
type tabSpan struct{ lo, hi float64 }

// tabSpans returns Count tab spans spaced evenly along a contour of the given total length, each
// centred in its equal share and halfWidth to either side.
func tabSpans(total float64, count int, halfWidth float64) []tabSpan {
	share := total / float64(count)
	spans := make([]tabSpan, count)
	for i := range spans {
		c := share * (float64(i) + 0.5)
		spans[i] = tabSpan{lo: c - halfWidth, hi: c + halfWidth}
	}
	return spans
}

// insideTab reports whether an arc-length position falls within any tab span.
func insideTab(at float64, spans []tabSpan) bool {
	for _, s := range spans {
		if at >= s.lo && at <= s.hi {
			return true
		}
	}
	return false
}

// cloneCommand deep-copies a command so the dressup does not mutate the caller's path.
func cloneCommand(c gcode.Command) gcode.Command {
	params := make(map[string]float64, len(c.Params))
	for k, v := range c.Params {
		params[k] = v
	}
	return gcode.Command{Name: c.Name, Params: params}
}

// clonePath deep-copies a path so a dressup does not mutate the caller's commands.
func clonePath(path gcode.Path) gcode.Path {
	out := gcode.Path{Commands: make([]gcode.Command, len(path.Commands))}
	for i, c := range path.Commands {
		out.Commands[i] = cloneCommand(c)
	}
	return out
}
