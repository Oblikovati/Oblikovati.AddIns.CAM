// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"

	"oblikovati.org/cam/bridge/gcode"
	"oblikovati.org/cam/bridge/gen"
	"oblikovati.org/cam/bridge/geom2d"
)

// SurfaceOp finishes a 3D surface with parallel drop-cutter passes, supporting multi-pass
// StepDown roughing, DepthOffset, XY Boundary clipping, and stay-down zigzag transitions (#153).
type SurfaceOp struct {
	OpBase
	StepOver    float64           // distance between parallel scan lines (mm)
	Sampling    float64           // point spacing along a scan line (mm)
	StepDown    float64           // Z roughing step-down (mm); <=0 → single pass (#153)
	DepthOffset float64           // extra Z stock allowance (mm) (#153)
	Zigzag      bool              // alternate pass direction
	StayDown    bool              // transition directly between zigzag rows without retracting (#153)
	Boundary    geom2d.Polygon    // optional XY clipping boundary (#153)
	Rows        [][]gcode.Vector3 // drop-cutter cutter-location rows (mm), populated by the engine
	CrossRows   [][]gcode.Vector3 // optional perpendicular rows for a crosshatch finish, populated by the engine
}

// Features reports the property groups a 3D surface op uses.
func (op *SurfaceOp) Features() FeatureFlag {
	return FeatureTool | FeatureDepths | FeatureHeights | FeatureStepDown | FeatureBaseGeometry
}

// Execute shapes the precomputed drop-cutter rows into a parallel finishing toolpath.
func (op *SurfaceOp) Execute(job *Job) (gcode.Path, error) {
	tc, err := op.resolveTool(job)
	if err != nil {
		return gcode.Path{}, err
	}
	if len(op.Rows) == 0 {
		return gcode.Path{}, fmt.Errorf("surface operation %q has no drop-cutter rows — the engine resolves them from the part mesh", op.OpLabel)
	}
	params := gen.SurfaceFinishParams{
		ClearanceZ:    op.ClearanceHeight,
		Zigzag:        op.Zigzag,
		StayDown:      op.StayDown,
		StepDown:      op.StepDown,
		StartDepth:    op.StartDepth,
		FinalDepth:    op.FinalDepth,
		HasFinalDepth: op.StartDepth > op.FinalDepth,
		DepthOffset:   op.DepthOffset,
		Boundary:      op.Boundary,
	}
	cmds, err := gen.GenerateSurfaceFinish(op.Rows, op.feeds(tc), params)
	if err != nil {
		return gcode.Path{}, fmt.Errorf("surface operation %q: %w", op.OpLabel, err)
	}
	// A crosshatch finish follows the parallel passes with a perpendicular set for a finer scallop.
	if len(op.CrossRows) > 0 {
		cross, err := gen.GenerateSurfaceFinish(op.CrossRows, op.feeds(tc), params)
		if err != nil {
			return gcode.Path{}, fmt.Errorf("surface operation %q crosshatch: %w", op.OpLabel, err)
		}
		cmds = append(cmds, cross...)
	}
	return op.frame(cmds), nil
}
