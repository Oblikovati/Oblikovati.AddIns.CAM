// SPDX-License-Identifier: GPL-2.0-only

//go:build cgo

// The finishing pass walks the precomputed finishing wall paths after the bulk has been cleared,
// linking to and cutting each one. process() is the whole ProcessPolyNode: clear the region, then
// (optionally) finish it. cgo-only, like the rest of the clearing machinery.

package adaptive

import (
	"math"

	"oblikovati.org/cam/bridge/clipper"
)

// finishWallOffset is how far the finishing tool-bound is grown/shrunk off each finishing path so a
// finishing lead-in has somewhere to sit.
const finishWallOffset = 3.0

// process clears one region and then runs the finishing wall pass when finishing is enabled. It is
// the full ProcessPolyNode. Returns without finishing if the region could not be entered.
func (rp *regionProcessor) process(stockInputPaths, finishingPaths clipper.Paths) error {
	if err := rp.clearRegion(); err != nil {
		return err
	}
	if rp.output.StartPointNotFound {
		return nil
	}
	if rp.s.cfg.FinishingProfile {
		if err := rp.finishingPass(stockInputPaths, finishingPaths); err != nil {
			return err
		}
	}
	return rp.finalizeClearedArea()
}

// finishingPass cuts the thin finishing allowance along the walls: it splits finishingPaths by Z=1
// into closed loops and open wall runs, expands the stock by toolRadius for air-cut filtering,
// links to and cuts each segment, and sets the region's return-motion type (#149).
func (rp *regionProcessor) finishingPass(stockInputPaths, finishingPaths clipper.Paths) error {
	closedFin, openFin := splitFinishingByZ1(finishingPaths)
	if len(closedFin) == 0 && len(openFin) == 0 {
		return rp.setReturnMotion()
	}
	rp.toolBoundPaths = finishingToolBound(finishingPaths)
	if len(rp.toolBoundPaths) == 0 {
		rp.output.FailedToSetUpFinishingPass = true
		return rp.setReturnMotion()
	}
	stockCheck := stockInputPaths
	if len(stockInputPaths) > 0 {
		if expanded, err := clipper.Offset(stockInputPaths, clipper.Round, clipper.ClosedPolygon, float64(rp.s.toolRadiusScaled), 0, 0); err == nil && len(expanded) > 0 {
			stockCheck = expanded
		}
	}

	remaining := closedFin
	for len(remaining) > 0 {
		var finShifted clipper.Path
		var ok bool
		finShifted, remaining, ok = popPathWithClosestPoint(remaining, rp.toolPos, rp.s.stepOverScaled)
		if !ok {
			break
		}
		if len(finShifted) == 0 || allPointsOutsideStock(finShifted, stockCheck) {
			continue
		}
		if err := rp.cutFinishingPath(finShifted, true); err != nil {
			return err
		}
	}
	for _, seg := range openFin {
		if len(seg) < 2 || allPointsOutsideStock(seg, stockCheck) {
			continue
		}
		if err := rp.cutFinishingPath(seg, false); err != nil {
			return err
		}
	}
	return rp.setReturnMotion()
}

// setReturnMotion records whether the tool can rapid back to the entry point over cleared stock.
func (rp *regionProcessor) setReturnMotion() error {
	returnPath := clipper.Path{rp.toolPos, rp.entryPoint}
	clear, err := rp.isClearPath(returnPath, rp.cleared, 0)
	if err != nil {
		return err
	}
	if clear {
		rp.output.ReturnMotion = MotionLinkClear
	} else {
		rp.output.ReturnMotion = MotionLinkNotClear
	}
	return nil
}

// splitFinishingByZ1 separates finishing contours into full Z=1 closed loops and partial Z=1 open
// wall runs, dropping Z=0 stock-overshoot boundaries (#149).
func splitFinishingByZ1(paths clipper.Paths) (closed, open clipper.Paths) {
	for _, fp := range paths {
		if len(fp) < 2 {
			continue
		}
		z1Count := 0
		for _, pt := range fp {
			if pt.Z == 1 {
				z1Count++
			}
		}
		if z1Count == 0 {
			continue
		}
		if z1Count == len(fp) {
			closed = append(closed, fp)
			continue
		}
		open = append(open, extractZ1Runs(fp)...)
	}
	return closed, open
}

// extractZ1Runs returns maximal contiguous Z=1 point runs from a mixed Z=0/Z=1 closed loop.
func extractZ1Runs(fp clipper.Path) clipper.Paths {
	n := len(fp)
	// Start right after a Z=0 vertex so no Z=1 run wraps across index 0.
	start := 0
	for i := 0; i < n; i++ {
		if fp[i].Z != 1 {
			start = (i + 1) % n
			break
		}
	}
	var runs clipper.Paths
	var cur clipper.Path
	for i := 0; i < n; i++ {
		pt := fp[(start+i)%n]
		if pt.Z == 1 {
			cur = append(cur, pt)
			continue
		}
		if len(cur) >= 2 {
			runs = append(runs, cur)
		}
		cur = nil
	}
	if len(cur) >= 2 {
		runs = append(runs, cur)
	}
	return runs
}

// finishingToolBound rebuilds the tool-bound paths around the finishing paths: each finishing path
// is offset outward (solid) or inward (hole) by a small amount and reoriented to match, so the
// finishing lead-ins resolve against a bound that hugs the walls. Exact port of the tbpModified
// block.
func finishingToolBound(finishingPaths clipper.Paths) clipper.Paths {
	var tbp clipper.Paths
	for _, fp := range finishingPaths {
		delta := -finishWallOffset
		if getPathNestingLevel(fp, finishingPaths)%2 == 1 {
			delta = finishWallOffset
		}
		out, err := clipper.Offset(clipper.Paths{fp}, clipper.Round, clipper.ClosedPolygon, delta, 0, 0)
		if err != nil || len(out) == 0 {
			continue
		}
		orientation := clipper.Orientation(fp)
		for _, p := range out {
			if clipper.Orientation(p) != orientation {
				clipper.ReversePath(p)
			}
			tbp = append(tbp, p)
		}
	}
	return tbp
}

// allPointsOutsideStock reports whether a finishing path lies entirely outside the stock (so there
// is no material to finish): it checks each vertex and each segment midpoint. Exact port.
func allPointsOutsideStock(path clipper.Path, stockInputPaths clipper.Paths) bool {
	prev := path[0]
	for _, pt := range path {
		mid := clipper.IntPoint{X: (prev.X + pt.X) / 2, Y: (prev.Y + pt.Y) / 2}
		if isPointWithinCutRegion(stockInputPaths, mid) || isPointWithinCutRegion(stockInputPaths, pt) {
			return false
		}
		prev = pt
	}
	return true
}

// cutFinishingPath links to a single finishing path and cuts it: it optionally closes and cleans
// the path, resolves a lead-in, appends it, and folds it (and its cutting link) into the cleared
// area. Open Z=1 runs are never closed back to their start (#149).
func (rp *regionProcessor) cutFinishingPath(finShifted clipper.Path, closed bool) error {
	if closed {
		finShifted = append(finShifted, finShifted[0])
	}
	finCleaned := cleanPath(finShifted, cleanPathTolerance)
	if closed {
		if len(finCleaned) > 1 && math.Sqrt(distanceSqrd(finCleaned[0], finCleaned[len(finCleaned)-1])) < cleanPathTolerance {
			finCleaned = finCleaned[:len(finCleaned)-1]
		}
		finCleaned = append(finCleaned, finCleaned[0])
	}
	if len(finCleaned) < 2 {
		return nil
	}

	link, ok, err := rp.findLinkPath(&rp.toolPos, finCleaned[0], getPathDirectionV(finCleaned, 1), rp.cleared, rp.toolBoundPaths)
	if err != nil {
		return err
	}
	if !ok {
		rp.output.FinishingLeadInFailed = true
		return nil
	}

	pos, dir, gotPos, err := rp.appendToolPath(finCleaned, link, rp.cleared, rp.toolBoundPaths)
	if err != nil {
		return err
	}
	if gotPos {
		rp.toolPos, rp.toolDir = pos, dir
	} else {
		rp.toolPos = finCleaned[len(finCleaned)-1]
		rp.toolDir = getPathDirectionV(finCleaned, len(finCleaned)-1)
	}

	if err := rp.cleared.expandCleared(finCleaned); err != nil {
		return err
	}
	for _, lp := range link {
		if lp.Motion == MotionCutting {
			if err := rp.cleared.expandCleared(rp.scaleToClipperPath(lp.Pts)); err != nil {
				return err
			}
		}
	}
	return nil
}
