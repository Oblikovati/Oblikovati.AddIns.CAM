// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"

	"oblikovati.org/cam/bridge/gcode"
	"oblikovati.org/cam/bridge/gen"
)

// HelixOp bores circular holes larger than the tool by helical interpolation, descending
// from the stock top to the hole bottom. It reuses the part's detected cylindrical holes
// (like Drilling) but cuts each with a helix instead of a canned cycle, so it suits holes
// wider than the drill/end-mill.
type HelixOp struct {
	OpBase
	HoleRadius float64 // mm — fallback radius of the hole to bore when DrillTarget.Diameter == 0
	Pitch      float64 // mm — vertical drop per turn
	StepOver   float64 // fraction of tool diameter between concentric passes (0..1); 0 → 0.5 (#150)
	Direction  string  // gen.HelixCCW (default climb) | gen.HelixCW (#150)
	Holes      []DrillTarget
}

// Features reports the property groups helix boring uses.
func (op *HelixOp) Features() FeatureFlag {
	return FeatureTool | FeatureDepths | FeatureHeights | FeatureBaseGeometry
}

// Execute generates the helical-bore toolpath for each hole: concentric helices from the inside
// out when HoleRadius > 2*toolR (avoiding an uncut centre core), defaulting to CCW climb milling
// and respecting per-hole diameters and OpBase depth bounds (#150).
func (op *HelixOp) Execute(job *Job) (gcode.Path, error) {
	tc, err := op.resolveTool(job)
	if err != nil {
		return gcode.Path{}, err
	}
	if len(op.Holes) == 0 {
		return gcode.Path{}, fmt.Errorf("helix operation %q has no holes to bore", op.OpLabel)
	}
	toolR := tc.Tool.Diameter / 2
	dir := op.Direction
	if dir == "" {
		dir = gen.HelixCCW // climb milling inside a bore with a standard CW spindle (#150)
	}
	stepFrac := op.StepOver
	if stepFrac <= 0 {
		stepFrac = 0.5
	}

	var cutting []gcode.Command
	for _, h := range orderedHoles(op.Holes) {
		holeR := op.HoleRadius
		if h.Diameter > 0 {
			holeR = h.Diameter / 2
		}
		outerR := holeR - toolR
		if outerR <= 0 {
			return gcode.Path{}, fmt.Errorf("helix operation %q: tool ⌀%g too large for hole radius %g", op.OpLabel, tc.Tool.Diameter, holeR)
		}
		top, bottom := resolveHoleDepths(h, op.OpBase, 0)
		// Clear concentric inner helices whenever the bore leaves an uncut centre core (holeR > 2*toolR).
		innerR, step := 0.0, 0.0
		if holeR > 2*toolR {
			innerR = toolR / 2
			step = stepFrac * tc.Tool.Diameter
		}
		cmds, err := gen.GenerateHelix(
			gcode.Vector3{X: h.X, Y: h.Y, Z: top}, gcode.Vector3{X: h.X, Y: h.Y, Z: bottom},
			gen.HelixParams{
				OuterRadius: outerR, InnerRadius: innerR, Step: step,
				Pitch: op.Pitch, ToolDiameter: tc.Tool.Diameter,
				RetractHeight: op.ClearanceHeight, Direction: dir,
				StartAt: gen.StartInside, FinishCircle: true, RampAngleRad: 1.5707963267948966,
			})
		if err != nil {
			return gcode.Path{}, fmt.Errorf("helix operation %q, hole at (%g,%g): %w", op.OpLabel, h.X, h.Y, err)
		}
		cutting = append(cutting, cmds...)
	}
	return ApplyFeedRates(op.frame(cutting), tc, op.feedFactor()), nil
}
