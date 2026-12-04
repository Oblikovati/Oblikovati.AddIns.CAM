// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"
	"math"

	"oblikovati.org/cam/bridge/adaptive"
	"oblikovati.org/cam/bridge/gcode"
	"oblikovati.org/cam/bridge/gen"
	"oblikovati.org/cam/bridge/geom2d"
)

// adaptiveSolverTolerance is the step resolution (mm) handed to the constant-engagement solver.
const adaptiveSolverTolerance = 0.1

// adaptiveDefaultStepOver is the radial engagement (fraction of tool diameter) used when the op's
// StepOver is unset — 10%, the HSM signature.
const adaptiveDefaultStepOver = 0.1

// adaptiveLiftDistance is the small Z lift (mm) applied during MotionLinkClear rapid moves over
// already-cleared stock so the cutter bottom never rubs the floor (#149).
const adaptiveLiftDistance = 0.2

// adaptiveHelixRampAngleDeg is the helical entry ramp angle (degrees) used to bore smoothly into
// each depth level instead of plunging vertically (#149).
const adaptiveHelixRampAngleDeg = 5.0

// solverToolpath generates the adaptive clearing toolpath with the constant-engagement solver:
// it builds the solver config from the op, runs region clearing once in XY, and emits helical
// entry + cutting/link moves per region across all depth levels (#149). Returns
// adaptive.ErrUnavailable (wrapped) when the clearing engine is not built in.
func (op *AdaptiveOp) solverToolpath(tc ToolController, feeds gen.Feeds) (gcode.Path, error) {
	cfg := adaptive.Config{
		ToolDiameter:          tc.Tool.Diameter,
		StepOverFactor:        adaptiveStepOverFactor(op.StepOver),
		Tolerance:             adaptiveSolverTolerance,
		StockToLeave:          op.FinishAllowance,
		ForceInsideOut:        true,
		FinishingProfile:      true,
		KeepToolDownDistRatio: 3.0,
		OpType:                adaptive.ClearingInside,
	}
	boundary := polygonToDPath(op.Boundary)
	paths := []adaptive.DPath{boundary}
	for _, isl := range op.Islands {
		paths = append(paths, polygonToDPath(isl))
	}

	outputs, err := adaptive.Execute(cfg, []adaptive.DPath{boundary}, paths, nil)
	if err != nil {
		return gcode.Path{}, err
	}

	levels := gen.DepthLevels(op.StartDepth, op.FinalDepth, op.StepDown)
	var cmds []gcode.Command
	for _, out := range outputs {
		cmds = append(cmds, adaptiveRegionAllLevels(out, op.StartDepth, levels, feeds)...)
	}
	if !hasCuttingMove(cmds) {
		return gcode.Path{}, fmt.Errorf("adaptive clearing: tool diameter %g is too large to enter the region (area %g)", tc.Tool.Diameter, op.Boundary.Area())
	}
	return op.frame(cmds), nil
}

// adaptiveStepOverFactor normalises the op's step-over (fraction of tool diameter) for the solver,
// defaulting to adaptiveDefaultStepOver and clamping to <= 0.9 (#149).
func adaptiveStepOverFactor(stepOver float64) float64 {
	if stepOver <= 0 {
		return adaptiveDefaultStepOver
	}
	if stepOver > 0.9 {
		return 0.9
	}
	return stepOver
}

// adaptiveRegionAllLevels emits all Z depth levels for one connected region before moving to the
// next region, ramping helically from each previous depth down to the next (#149).
func adaptiveRegionAllLevels(out adaptive.Output, startDepth float64, levels []float64, feeds gen.Feeds) []gcode.Command {
	if len(out.AdaptivePaths) == 0 || len(levels) == 0 {
		return nil
	}
	cmds := []gcode.Command{
		gcode.NewCommand("G0", map[string]float64{"Z": feeds.ClearanceZ}),
		gcode.NewCommand("G0", map[string]float64{"X": out.StartPoint.X, "Y": out.StartPoint.Y}),
		gcode.NewCommand("G0", map[string]float64{"Z": feeds.SafeZ}),
	}
	prevZ := startDepth
	for i, z := range levels {
		if i > 0 {
			cmds = append(cmds, adaptiveReturnToStart(out, prevZ, feeds)...)
		}
		cmds = append(cmds, adaptiveHelixEntry(out.HelixCenter, out.StartPoint, prevZ, z, feeds)...)
		for _, tp := range out.AdaptivePaths {
			cmds = append(cmds, adaptiveMotionCommands(tp, z, feeds)...)
		}
		prevZ = z
	}
	return append(cmds, gcode.NewCommand("G0", map[string]float64{"Z": feeds.ClearanceZ}))
}

// adaptiveReturnToStart repositions the cutter back to StartPoint between depth levels.
func adaptiveReturnToStart(out adaptive.Output, prevZ float64, feeds gen.Feeds) []gcode.Command {
	if out.ReturnMotion == adaptive.MotionLinkClear {
		return []gcode.Command{
			gcode.NewCommand("G0", map[string]float64{"Z": prevZ + adaptiveLiftDistance}),
			gcode.NewCommand("G0", map[string]float64{"X": out.StartPoint.X, "Y": out.StartPoint.Y}),
		}
	}
	return []gcode.Command{
		gcode.NewCommand("G0", map[string]float64{"Z": feeds.ClearanceZ}),
		gcode.NewCommand("G0", map[string]float64{"X": out.StartPoint.X, "Y": out.StartPoint.Y}),
		gcode.NewCommand("G0", map[string]float64{"Z": feeds.SafeZ}),
	}
}

// adaptiveHelixEntry emits a CCW G3 helical ramp from topZ down to targetZ about center starting
// at start, followed by one flat cleanup circle at targetZ. Falls back to a vertical G1 plunge
// when the helix radius is negligible or topZ <= targetZ (#149).
func adaptiveHelixEntry(center, start adaptive.DoublePoint, topZ, targetZ float64, feeds gen.Feeds) []gcode.Command {
	dx := start.X - center.X
	dy := start.Y - center.Y
	radius := math.Hypot(dx, dy)
	drop := topZ - targetZ
	if radius < 1e-4 || drop <= 1e-6 {
		return []gcode.Command{gcode.NewCommand("G1", map[string]float64{"Z": targetZ, "F": feeds.Vert})}
	}
	pitch := 2 * math.Pi * radius * math.Tan(adaptiveHelixRampAngleDeg*math.Pi/180)
	turns := int(math.Ceil(drop / pitch))
	if turns < 1 {
		turns = 1
	}
	dzHalf := drop / float64(turns*2)
	oppX, oppY := center.X-dx, center.Y-dy

	cmds := make([]gcode.Command, 0, turns*2+3)
	cmds = append(cmds, gcode.NewCommand("G1", map[string]float64{"Z": topZ, "F": feeds.Vert}))
	curZ := topZ
	for i := 0; i < turns; i++ {
		curZ -= dzHalf
		cmds = append(cmds, gcode.NewCommand("G3", map[string]float64{
			"X": oppX, "Y": oppY, "Z": curZ, "I": -dx, "J": -dy, "F": feeds.Vert,
		}))
		curZ -= dzHalf
		if i == turns-1 {
			curZ = targetZ
		}
		cmds = append(cmds, gcode.NewCommand("G3", map[string]float64{
			"X": start.X, "Y": start.Y, "Z": curZ, "I": dx, "J": dy, "F": feeds.Vert,
		}))
	}
	// Flat cleanup circle at targetZ so the hole floor is level before radial engagement begins.
	cmds = append(cmds,
		gcode.NewCommand("G3", map[string]float64{"X": oppX, "Y": oppY, "I": -dx, "J": -dy, "F": feeds.Horiz}),
		gcode.NewCommand("G3", map[string]float64{"X": start.X, "Y": start.Y, "I": dx, "J": dy, "F": feeds.Horiz}),
	)
	return cmds
}

// adaptiveMotionCommands emits one sub-path: engaged cuts as G1 feeds, a cleared link as a lifted
// stay-down rapid (+adaptiveLiftDistance), and a not-clear link as a full retract/reposition/plunge.
func adaptiveMotionCommands(tp adaptive.TPath, z float64, feeds gen.Feeds) []gcode.Command {
	if len(tp.Pts) == 0 {
		return nil
	}
	switch tp.Motion {
	case adaptive.MotionLinkNotClear:
		end := tp.Pts[len(tp.Pts)-1]
		return []gcode.Command{
			gcode.NewCommand("G0", map[string]float64{"Z": feeds.ClearanceZ}),
			gcode.NewCommand("G0", map[string]float64{"X": end.X, "Y": end.Y}),
			gcode.NewCommand("G0", map[string]float64{"Z": feeds.SafeZ}),
			gcode.NewCommand("G1", map[string]float64{"Z": z, "F": feeds.Vert}),
		}
	case adaptive.MotionLinkClear:
		cmds := make([]gcode.Command, 0, len(tp.Pts)+2)
		cmds = append(cmds, gcode.NewCommand("G0", map[string]float64{"Z": z + adaptiveLiftDistance}))
		for _, p := range tp.Pts {
			cmds = append(cmds, gcode.NewCommand("G0", map[string]float64{"X": p.X, "Y": p.Y}))
		}
		cmds = append(cmds, gcode.NewCommand("G1", map[string]float64{"Z": z, "F": feeds.Vert}))
		return cmds
	default: // MotionCutting
		cmds := make([]gcode.Command, 0, len(tp.Pts))
		for _, p := range tp.Pts {
			cmds = append(cmds, gcode.NewCommand("G1", map[string]float64{"X": p.X, "Y": p.Y, "F": feeds.Horiz}))
		}
		return cmds
	}
}

// hasCuttingMove reports whether any command is an XY feed (so the region produced real cutting).
func hasCuttingMove(cmds []gcode.Command) bool {
	for _, c := range cmds {
		if c.Name == "G1" {
			if _, hasX := c.Params["X"]; hasX {
				return true
			}
		}
	}
	return false
}

// polygonToDPath converts a millimetre polygon to the adaptive solver's point list.
func polygonToDPath(poly geom2d.Polygon) adaptive.DPath {
	out := make(adaptive.DPath, len(poly))
	for i, p := range poly {
		out[i] = adaptive.DoublePoint{X: p.X, Y: p.Y}
	}
	return out
}
