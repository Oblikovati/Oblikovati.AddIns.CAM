// SPDX-License-Identifier: GPL-2.0-only

package gen

import (
	"oblikovati.org/cam/bridge/gcode"
	"oblikovati.org/cam/bridge/geom2d"
)

// Pocket clearing patterns. The offset pattern walks concentric rings (the default); the zigzag
// pattern sweeps parallel back-and-forth rows across the region (the ZigZag mode).
const (
	PocketOffset = "offset"
	PocketZigzag = "zigzag"
)

// generateZigzagPocket clears the pocket interior with parallel rows swept back and forth. Each row
// is a horizontal scan line clipped to the tool-reachable region (the boundary inset by wallDist)
// and routed around the islands; consecutive runs are linked at depth when the straight move
// between them stays inside the pocket, otherwise the tool retracts and re-plunges. A finishing
// pass at the walls is appended when one was requested.
func generateZigzagPocket(boundary geom2d.Polygon, levels []float64, feeds Feeds, p PocketParams, wallDist float64) ([]gcode.Command, error) {
	inset, ok := geom2d.Offset(boundary, -wallDist)
	if !ok {
		return nil, pocketTooSmallErr(p, boundary)
	}
	keepouts := grownIslands(p.Islands, wallDist)
	finish := buildPocketFinish(boundary, p)

	minX, _, maxX, _ := bounds(inset)
	rows := scanRows(inset, p.stepDistance())

	var cmds []gcode.Command
	for _, z := range levels {
		cmds = append(cmds, zigzagLevel(inset, keepouts, minX, maxX, rows, z, feeds, p.OneWay, p.Climb, p.retractThreshold())...)
		cmds = append(cmds, walkPocketFinish(finish, z, feeds, p.Climb)...)
	}
	return cmds, nil
}

// scanRows returns the Y positions of the scan lines spanning wall-to-wall across the inset
// region (nudged 1e-4 mm inside minY/maxY so ClipInside hits cleanly without leaving step/2
// uncut strips along top/bottom walls) (#146).
func scanRows(inset geom2d.Polygon, spacing float64) []float64 {
	_, minY, _, maxY := bounds(inset)
	span := maxY - minY
	if spacing <= 0 || span <= 1e-3 {
		return []float64{(minY + maxY) / 2}
	}
	const wallEps = 1e-4
	lo, hi := minY+wallEps, maxY-wallEps
	n := int((hi-lo)/spacing) + 1
	if n < 1 {
		return []float64{(minY + maxY) / 2}
	}
	step := (hi - lo) / float64(n)
	rows := make([]float64, 0, n+1)
	for i := 0; i <= n; i++ {
		rows = append(rows, lo+float64(i)*step)
	}
	return rows
}

// zigzagLevel builds one depth level's runs and walks them. The default back-and-forth (zigzag)
// alternates row direction and links consecutive rows at depth; oneWay cuts every row in the same
// direction (reversing when !climb for consistent cut direction), rapiding back between rows.
func zigzagLevel(inset geom2d.Polygon, islands []geom2d.Polygon, minX, maxX float64, rows []float64, z float64, feeds Feeds, oneWay, climb bool, threshold float64) []gcode.Command {
	var ordered [][]geom2d.Point2
	for i, y := range rows {
		runs := rowRuns(inset, islands, minX, maxX, y)
		if (oneWay && climb) || (!oneWay && i%2 == 1) {
			runs = reverseRuns(runs)
		}
		ordered = append(ordered, runs...)
	}
	if oneWay {
		return walkSeparateRuns(ordered, z, feeds)
	}
	return walkLinkedRuns(ordered, inset, islands, z, feeds, threshold)
}

// walkSeparateRuns cuts each run as its own plunge-feed-retract pass — the one-direction mode,
// where the tool rapids back to the start side between rows rather than linking at depth.
func walkSeparateRuns(runs [][]geom2d.Point2, z float64, feeds Feeds) []gcode.Command {
	var cmds []gcode.Command
	for _, run := range runs {
		if len(run) < 2 {
			continue
		}
		cmds = append(cmds, plungeAt(run[0], z, feeds)...)
		for _, pt := range run[1:] {
			cmds = append(cmds, feedMove(pt, feeds.Horiz))
		}
		cmds = append(cmds, gcode.NewCommand("G0", map[string]float64{"Z": feeds.ClearanceZ}))
	}
	return cmds
}

// rowRuns clips one scan line at height y to the interior runs clear of every island.
func rowRuns(inset geom2d.Polygon, islands []geom2d.Polygon, minX, maxX, y float64) [][]geom2d.Point2 {
	line := []geom2d.Point2{{X: minX - 1, Y: y}, {X: maxX + 1, Y: y}}
	runs := geom2d.ClipInside(line, inset)
	for _, isl := range islands {
		var next [][]geom2d.Point2
		for _, r := range runs {
			next = append(next, geom2d.ClipOutside(r, isl)...)
		}
		runs = next
	}
	return runs
}

// reverseRuns reverses both the order of the runs and the points within each, so an odd row sweeps
// right-to-left for the back-and-forth motion.
func reverseRuns(runs [][]geom2d.Point2) [][]geom2d.Point2 {
	out := make([][]geom2d.Point2, 0, len(runs))
	for i := len(runs) - 1; i >= 0; i-- {
		r := runs[i]
		rev := make([]geom2d.Point2, len(r))
		for j := range r {
			rev[j] = r[len(r)-1-j]
		}
		out = append(out, rev)
	}
	return out
}

// walkLinkedRuns cuts the ordered runs: plunge at the first, feed along each, and between runs
// either feed straight across at depth (when the link is short enough and stays inside the pocket)
// or retract, rapid, and re-plunge.
func walkLinkedRuns(runs [][]geom2d.Point2, inset geom2d.Polygon, islands []geom2d.Polygon, z float64, feeds Feeds, threshold float64) []gcode.Command {
	var cmds []gcode.Command
	plunged := false
	var pos geom2d.Point2
	for _, run := range runs {
		if len(run) < 2 {
			continue
		}
		if !plunged {
			cmds = append(cmds, plungeAt(run[0], z, feeds)...)
			plunged = true
		} else if keepDownLink(pos, run[0], inset, islands, threshold) {
			cmds = append(cmds, feedMove(run[0], feeds.Horiz)) // stay down across the link
		} else {
			cmds = append(cmds, gcode.NewCommand("G0", map[string]float64{"Z": feeds.ClearanceZ}))
			cmds = append(cmds, plungeAt(run[0], z, feeds)...)
		}
		for _, pt := range run[1:] {
			cmds = append(cmds, feedMove(pt, feeds.Horiz))
		}
		pos = run[len(run)-1]
	}
	if plunged {
		cmds = append(cmds, gcode.NewCommand("G0", map[string]float64{"Z": feeds.ClearanceZ}))
	}
	return cmds
}

// plungeAt rapids over a point at the clearance plane and plunges to depth z at the vertical feed.
func plungeAt(pt geom2d.Point2, z float64, feeds Feeds) []gcode.Command {
	return []gcode.Command{
		gcode.NewCommand("G0", map[string]float64{"Z": feeds.ClearanceZ}),
		gcode.NewCommand("G0", map[string]float64{"X": pt.X, "Y": pt.Y}),
		gcode.NewCommand("G0", map[string]float64{"Z": feeds.SafeZ}),
		gcode.NewCommand("G1", map[string]float64{"Z": z, "F": feeds.Vert}),
	}
}

// keepDownLink reports whether the tool should stay at cutting depth across the link a→b rather
// than retract: the horizontal hop must be within threshold AND stay inside the cleared pocket.
func keepDownLink(a, b geom2d.Point2, inset geom2d.Polygon, islands []geom2d.Polygon, threshold float64) bool {
	dx, dy := b.X-a.X, b.Y-a.Y
	if dx*dx+dy*dy > threshold*threshold {
		return false
	}
	return connectorClear(a, b, inset, islands)
}

// connectorClear reports whether the straight move a→b stays inside the pocket without crossing
// out through a concave notch or into any island (#146).
func connectorClear(a, b geom2d.Point2, inset geom2d.Polygon, islands []geom2d.Polygon) bool {
	if inset.SegmentCrosses(a, b) {
		return false
	}
	mid := midpoint(a, b)
	if !inset.Contains(mid) && geom2d.DistanceToBoundary(mid, inset) > 1e-5 {
		return false // chord bridges outside a concave U-/C-pocket peninsula (#146)
	}
	for _, isl := range islands {
		if isl.SegmentCrosses(a, b) || isl.Contains(mid) {
			return false
		}
	}
	return true
}

// midpoint returns the point halfway between a and b.
func midpoint(a, b geom2d.Point2) geom2d.Point2 {
	return geom2d.Point2{X: (a.X + b.X) / 2, Y: (a.Y + b.Y) / 2}
}
