// SPDX-License-Identifier: GPL-2.0-only

package gen

import (
	"fmt"
	"math"

	"oblikovati.org/cam/bridge/gcode"
)

// Tool-setter approach gap and probe over-travel (mm): the probe starts this far above the
// setter top and is allowed to travel this far below it before erroring.
const (
	toolSetterGap   = 5.0
	toolProbeReach  = 20.0
	toolLengthLcode = 10 // G10 L10 computes tool-length offset from current probed position (#144)
)

// GenerateToolLengthProbe measures a tool against a fixed tool-setter and sets its length offset:
// stop spindle (M5), cancel active TLO (G49), lift above the setter top, rapid in machine
// coordinates (G53 G0) over the setter, probe down (G38.2 Z), record TLO relative to the probed
// position (G10 L10), retract, and activate G43 H<toolNumber> (#144).
func GenerateToolLengthProbe(setterX, setterY, setterTop float64, toolNumber int, p ProbeParams) ([]gcode.Command, error) {
	if p.ProbeFeed <= 0 {
		return nil, fmt.Errorf("tool-length probing needs a positive probe feed, got %g", p.ProbeFeed)
	}
	if toolNumber <= 0 {
		return nil, fmt.Errorf("tool-length probing needs a positive tool number, got %d", toolNumber)
	}
	safeClearZ := math.Max(p.ClearanceZ, setterTop+toolSetterGap)
	return []gcode.Command{
		gcode.NewCommand("M5", nil),
		gcode.NewCommand("G49", nil),
		gcode.NewCommand("G0", map[string]float64{"Z": safeClearZ}),
		gcode.NewCommand("G53 G0", map[string]float64{"X": setterX, "Y": setterY}),
		gcode.NewCommand("G0", map[string]float64{"Z": setterTop + toolSetterGap}),
		gcode.NewCommand("G38.2", map[string]float64{"Z": setterTop - toolProbeReach, "F": p.ProbeFeed}),
		gcode.NewCommand("G10", map[string]float64{"L": toolLengthLcode, "P": float64(toolNumber), "Z": setterTop}),
		gcode.NewCommand("G0", map[string]float64{"Z": safeClearZ}),
		gcode.NewCommand("G43", map[string]float64{"H": float64(toolNumber)}),
	}, nil
}
