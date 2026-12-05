// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"

	"oblikovati.org/cam/bridge/gcode"
	"oblikovati.org/cam/bridge/gen"
	"oblikovati.org/cam/bridge/geom2d"
)

// MillFaceOp faces (clears the top of) the stock over a boundary region with a raster
// pattern, stepping down in Z.
type MillFaceOp struct {
	OpBase
	StepOver float64        // pass spacing as a fraction of the tool diameter (0..1)
	StepDown float64        // max Z step per pass (mm)
	Pattern  string         // gen.FacePattern* (zigzag default, or directional / bidirectional / spiral)
	Angle    float64        // raster angle in degrees (0 = rows along X)
	Spiral   bool           // legacy: clear with the inward spiral (prefer Pattern = "spiral")
	Boundary geom2d.Polygon // region to face (mm)
}

// Features reports the property groups face milling uses.
func (op *MillFaceOp) Features() FeatureFlag {
	return FeatureTool | FeatureDepths | FeatureHeights | FeatureStepDown | FeatureBaseGeometry
}

// Execute generates the facing toolpath.
func (op *MillFaceOp) Execute(job *Job) (gcode.Path, error) {
	tc, err := op.resolveTool(job)
	if err != nil {
		return gcode.Path{}, err
	}
	if len(op.Boundary) < 3 {
		return gcode.Path{}, fmt.Errorf("face operation %q has no boundary region", op.OpLabel)
	}
	feeds := op.feeds(tc)
	cmds, err := gen.GenerateMillFace(op.Boundary, gen.DepthLevels(op.StartDepth, op.FinalDepth, op.StepDown), feeds, gen.MillFaceParams{
		ToolRadius: tc.Tool.Diameter / 2,
		StepOver:   op.StepOver,
		Pattern:    op.Pattern,
		Angle:      op.Angle,
		Spiral:     op.Spiral,
	})
	if err != nil {
		return gcode.Path{}, fmt.Errorf("face operation %q: %w", op.OpLabel, err)
	}
	return op.frame(cmds), nil
}

// EngraveOp follows a contour with the tool centred on the path (no radius compensation),
// cutting to a single depth — for marking text/outlines. It is a profile with side "on", so
// it reuses the profile generator.
type EngraveOp struct {
	OpBase
	StepDown float64        // max Z step per pass (mm); <=0 → single pass
	Climb    bool           // cut direction
	Open     bool           // true to engrave open strokes without closing back to start (#148)
	Boundary geom2d.Polygon // contour or open stroke to engrave (mm)
}

// Features reports the property groups engraving uses (no tool compensation, so the radius
// only sets the feeds, not an offset).
func (op *EngraveOp) Features() FeatureFlag {
	return FeatureTool | FeatureDepths | FeatureHeights | FeatureStepDown | FeatureBaseGeometry
}

// Execute generates the engraving toolpath: the contour run on the tool centre at each depth
// level. A zero tool radius is allowed (engraving with a V-bit tip is modelled as side "on"),
// and Open=true leaves strokes open (#148).
func (op *EngraveOp) Execute(job *Job) (gcode.Path, error) {
	tc, err := op.resolveTool(job)
	if err != nil {
		return gcode.Path{}, err
	}
	feeds := op.feeds(tc)
	levels := gen.DepthLevels(op.StartDepth, op.FinalDepth, op.StepDown)
	var cmds []gcode.Command
	if op.Open {
		if len(op.Boundary) < 2 {
			return gcode.Path{}, fmt.Errorf("engrave operation %q has no stroke points", op.OpLabel)
		}
		cmds, err = gen.GenerateOpenPath(op.Boundary, levels, feeds)
	} else {
		if len(op.Boundary) < 3 {
			return gcode.Path{}, fmt.Errorf("engrave operation %q has no boundary contour", op.OpLabel)
		}
		radius := tc.Tool.Diameter / 2
		if radius <= 0 {
			radius = 1e-3 // pointed V-bit / scribing tip runs SideOn without offset (#148)
		}
		cmds, err = gen.GenerateProfile(op.Boundary, levels, feeds, gen.ProfileParams{
			ToolRadius: radius,
			Side:       gen.SideOn,
			Climb:      op.Climb,
		})
	}
	if err != nil {
		return gcode.Path{}, fmt.Errorf("engrave operation %q: %w", op.OpLabel, err)
	}
	return op.frame(cmds), nil
}
