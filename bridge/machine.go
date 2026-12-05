// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"

	"oblikovati.org/cam/bridge/gcode"
)

// AxisLimit bounds one linear (mm) or rotary (deg) machine axis.
type AxisLimit struct {
	Min, Max float64
}

// MachineKinematics describes a 3-axis or 5-axis CNC machine's travel, rotary limits, and spindle
// envelope so multi-axis paths can be validated before post-processing (#159).
type MachineKinematics struct {
	Name       string               `json:"name"`
	Config     string               `json:"config"` // "3-axis" | "AC-trunnion" | "BC-head-table"
	AxisLimits map[string]AxisLimit `json:"axisLimits,omitempty"`
	MaxRPM     float64              `json:"maxRPM,omitempty"`
	MaxRapid   float64              `json:"maxRapid,omitempty"`
}

// ValidateMultiAxisPath checks every command in path against the machine's linear/rotary axis
// travel limits and spindle RPM cap, returning human-readable violation messages (#159).
func ValidateMultiAxisPath(path gcode.Path, m MachineKinematics) []string {
	var issues []string
	for i, c := range path.Commands {
		if m.MaxRPM > 0 {
			if s, ok := c.Params["S"]; ok && s > m.MaxRPM {
				issues = append(issues, fmt.Sprintf("cmd %d (%s): spindle speed %g rpm exceeds machine max %g rpm", i, c.Name, s, m.MaxRPM))
			}
		}
		for axis, lim := range m.AxisLimits {
			if v, ok := c.Params[axis]; ok && (v < lim.Min || v > lim.Max) {
				issues = append(issues, fmt.Sprintf("cmd %d (%s): axis %s=%g outside machine limit [%g, %g]", i, c.Name, axis, v, lim.Min, lim.Max))
			}
		}
	}
	return issues
}
