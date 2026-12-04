// SPDX-License-Identifier: GPL-2.0-only

package gen

import (
	"fmt"

	"oblikovati.org/cam/bridge/gcode"
)

// ProbePoint is one touch probe: rapid to Approach, then feed in a straight line toward Target
// until the probe trips (G38.2). Target differs from Approach in the probed axis (or axes for a
// diagonal probe). SetAxis, when non-empty ("X"/"Y"/"Z"), zeroes that axis of the work offset at
// the touch — so a corner cycle's three touches set the work origin to the probed corner.
type ProbePoint struct {
	Approach gcode.Vector3
	Target   gcode.Vector3
	SetAxis  string
}

// ProbeParams configure a probing cycle.
type ProbeParams struct {
	ClearanceZ  float64 // mm — rapid/retract plane above the part
	ProbeFeed   float64 // mm/min — slow feed for the probe moves
	WorkOffset  int     // work coordinate system to set (1=G54 … 6=G59); 0 disables the G10 set
	ProbeRadius float64 // mm — stylus ball radius for X/Y edge compensation (0 = uncompensated)
}

// GenerateProbe emits a touch-probing cycle: stop spindle (M5), then for each point rapid to
// clearance, position over Approach, drop to Approach.Z, probe toward Target (G38.2), optionally
// set the work offset (compensated by ProbeRadius on X/Y edges), back off horizontally to
// Approach before retracting Z (so a deflected stylus is never dragged up the wall), and retract
// to clearance (#144).
func GenerateProbe(points []ProbePoint, p ProbeParams) ([]gcode.Command, error) {
	if p.ProbeFeed <= 0 {
		return nil, fmt.Errorf("probing needs a positive probe feed, got %g", p.ProbeFeed)
	}
	if len(points) == 0 {
		return nil, fmt.Errorf("probing needs at least one probe point")
	}
	cmds := []gcode.Command{gcode.NewCommand("M5", nil)}
	for i, pt := range points {
		probe, ok := probeMove(pt, p.ProbeFeed)
		if !ok {
			return nil, fmt.Errorf("probe point %d has no probe direction (target == approach)", i)
		}
		cmds = append(cmds,
			gcode.NewCommand("G0", map[string]float64{"Z": p.ClearanceZ}),
			gcode.NewCommand("G0", map[string]float64{"X": pt.Approach.X, "Y": pt.Approach.Y}),
			gcode.NewCommand("G0", map[string]float64{"Z": pt.Approach.Z}),
			probe,
		)
		if set, ok := workOffsetSet(pt, p.WorkOffset, p.ProbeRadius); ok {
			cmds = append(cmds, set)
		}
		if isHorizontalProbe(pt) {
			cmds = append(cmds, gcode.NewCommand("G0", map[string]float64{"X": pt.Approach.X, "Y": pt.Approach.Y}))
		}
		cmds = append(cmds, gcode.NewCommand("G0", map[string]float64{"Z": p.ClearanceZ}))
	}
	return cmds, nil
}

// isHorizontalProbe reports whether a probe moves in X or Y (requiring XY backoff before Z retract).
func isHorizontalProbe(pt ProbePoint) bool {
	return !isClose(pt.Target.X-pt.Approach.X, 0) || !isClose(pt.Target.Y-pt.Approach.Y, 0)
}

// workOffsetSet builds the G10 L20 command that sets the point's SetAxis in the given work
// coordinate system, compensating for stylus ball radius on X/Y edge touches (#144).
func workOffsetSet(pt ProbePoint, offset int, probeRadius float64) (gcode.Command, bool) {
	if pt.SetAxis == "" || offset <= 0 {
		return gcode.Command{}, false
	}
	val := 0.0
	if probeRadius > 0 {
		switch pt.SetAxis {
		case "X":
			if pt.Target.X > pt.Approach.X {
				val = -probeRadius
			} else if pt.Target.X < pt.Approach.X {
				val = probeRadius
			}
		case "Y":
			if pt.Target.Y > pt.Approach.Y {
				val = -probeRadius
			} else if pt.Target.Y < pt.Approach.Y {
				val = probeRadius
			}
		}
	}
	return gcode.NewCommand("G10", map[string]float64{"L": 20, "P": float64(offset), pt.SetAxis: val}), true
}

// probeMove builds the G38.2 straight-probe command toward the target, addressing only the axes
// that move. Reports ok=false when no axis moves.
func probeMove(pt ProbePoint, feed float64) (gcode.Command, bool) {
	params := map[string]float64{"F": feed}
	moved := false
	if !isClose(pt.Target.X-pt.Approach.X, 0) {
		params["X"], moved = pt.Target.X, true
	}
	if !isClose(pt.Target.Y-pt.Approach.Y, 0) {
		params["Y"], moved = pt.Target.Y, true
	}
	if !isClose(pt.Target.Z-pt.Approach.Z, 0) {
		params["Z"], moved = pt.Target.Z, true
	}
	if !moved {
		return gcode.Command{}, false
	}
	return gcode.NewCommand("G38.2", params), true
}
