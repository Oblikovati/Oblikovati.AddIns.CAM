// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"testing"

	"oblikovati.org/cam/bridge/gcode"
)

// TestPostObjectsUpdatesSpindleOnSharedTool verifies consecutive ops sharing a tool number still
// emit M3/M4/M5 + S when SpindleSpeed or SpindleDir changes (#143).
func TestPostObjectsUpdatesSpindleOnSharedTool(t *testing.T) {
	results := []OperationResult{
		{
			Label:      "rough",
			Path:       gcode.NewPath([]gcode.Command{gcode.ParseCommand("G1 X10 F300")}),
			Controller: ToolController{ToolNumber: 1, SpindleDir: "Forward", SpindleSpeed: 6000},
		},
		{
			Label:      "finish",
			Path:       gcode.NewPath([]gcode.Command{gcode.ParseCommand("G1 X20 F200")}),
			Controller: ToolController{ToolNumber: 1, SpindleDir: "Forward", SpindleSpeed: 10000},
		},
		{
			Label:      "reverse",
			Path:       gcode.NewPath([]gcode.Command{gcode.ParseCommand("G1 X30 F200")}),
			Controller: ToolController{ToolNumber: 1, SpindleDir: "Reverse", SpindleSpeed: 10000},
		},
	}
	objs := PostObjects(results)
	// objs[0] is Tool list; objs[1]=rough, objs[2]=finish, objs[3]=reverse.
	if !pathHasCmd(objs[2].Path, "M3", "S", 10000) {
		t.Errorf("finish op should emit M3 S10000 on RPM change, got %+v", objs[2].Path.Commands)
	}
	if pathHasCmdName(objs[2].Path, "M6") {
		t.Error("shared tool should not emit redundant M6")
	}
	if !pathHasCmd(objs[3].Path, "M4", "S", 10000) {
		t.Errorf("reverse op should emit M4 S10000 on dir change, got %+v", objs[3].Path.Commands)
	}
}

// TestPostObjectsRestartsCoolantAfterPause verifies coolant turns back on after M1 PauseAfter (#143).
func TestPostObjectsRestartsCoolantAfterPause(t *testing.T) {
	tc := ToolController{ToolNumber: 1, SpindleDir: "Forward", SpindleSpeed: 5000}
	results := []OperationResult{
		{Label: "op1", Path: gcode.NewPath(nil), Controller: tc, Coolant: CoolantFlood, PauseAfter: true},
		{Label: "op2", Path: gcode.NewPath(nil), Controller: tc, Coolant: CoolantFlood},
	}
	objs := PostObjects(results)
	if !pathHasCmdName(objs[1].Path, "M9") || !pathHasCmdName(objs[1].Path, "M1") {
		t.Errorf("op1 should stop coolant (M9) and pause (M1), got %+v", objs[1].Path.Commands)
	}
	if !pathHasCmdName(objs[2].Path, "M8") {
		t.Errorf("op2 must restart flood coolant (M8) after op1 PauseAfter, got %+v", objs[2].Path.Commands)
	}
}

func pathHasCmdName(p gcode.Path, name string) bool {
	for _, c := range p.Commands {
		if c.Name == name {
			return true
		}
	}
	return false
}

func pathHasCmd(p gcode.Path, name, param string, want float64) bool {
	for _, c := range p.Commands {
		if c.Name == name && c.Params[param] == want {
			return true
		}
	}
	return false
}
