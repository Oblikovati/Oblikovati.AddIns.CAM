// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"

	"oblikovati.org/cam/bridge/gcode"
	"oblikovati.org/cam/bridge/gen"
)

// ThreadMillOp cuts a thread into each detected hole by helical interpolation — a single thread
// mill orbiting the hole axis, advancing one pitch per turn. It reuses the part's holes (like
// Drilling/Helix) but produces a thread instead of a plain bore, so it suits tapped holes cut
// without a tap.
type ThreadMillOp struct {
	OpBase
	MajorDiameter float64 // mm — nominal major thread diameter
	MinorDiameter float64 // mm — minor thread diameter (pilot hole for internal; root for external) (#151)
	Pitch         float64 // mm — exact thread lead (axial advance per revolution)
	Internal      bool    // internal (in a hole) vs external (on a boss)
	LeftHand      bool    // false → right-hand thread; true → left-hand thread (#151)
	Climb         bool    // climb vs conventional milling
	Passes        int     // radial step-in passes (>=1) (#151)
	Holes         []DrillTarget
}

// Features reports the property groups thread milling uses.
func (op *ThreadMillOp) Features() FeatureFlag {
	return FeatureTool | FeatureDepths | FeatureHeights | FeatureBaseGeometry
}

// Execute generates the thread-milling toolpath for each hole, respecting OpBase StartDepth /
// FinalDepth fallback, thread handedness, and clearance height (#151).
func (op *ThreadMillOp) Execute(job *Job) (gcode.Path, error) {
	tc, err := op.resolveTool(job)
	if err != nil {
		return gcode.Path{}, err
	}
	if len(op.Holes) == 0 {
		return gcode.Path{}, fmt.Errorf("thread mill operation %q has no holes to thread", op.OpLabel)
	}
	var cutting []gcode.Command
	for _, h := range orderedHoles(op.Holes) {
		top, bottom := resolveHoleDepths(h, op.OpBase, 0)
		cmds, err := gen.GenerateThreadMill(
			gcode.Vector3{X: h.X, Y: h.Y, Z: top}, gcode.Vector3{X: h.X, Y: h.Y, Z: bottom},
			gen.ThreadMillParams{
				MajorRadius:   op.MajorDiameter / 2,
				MinorRadius:   op.MinorDiameter / 2,
				ToolRadius:    tc.Tool.Diameter / 2,
				Pitch:         op.Pitch,
				Internal:      op.Internal,
				LeftHand:      op.LeftHand,
				Climb:         op.Climb,
				Passes:        op.Passes,
				RetractHeight: op.ClearanceHeight,
			})
		if err != nil {
			return gcode.Path{}, fmt.Errorf("thread mill operation %q, hole at (%g,%g): %w", op.OpLabel, h.X, h.Y, err)
		}
		cutting = append(cutting, cmds...)
	}
	return ApplyFeedRates(op.frame(cutting), tc, op.feedFactor()), nil
}
