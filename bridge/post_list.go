// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"

	"oblikovati.org/cam/bridge/gcode"
	"oblikovati.org/cam/bridge/post"
)

// PostObjects turns generated operation results into the labelled post objects the post
// processor renders, injecting the tool-change + spindle-start block (M6 Tn, then M3/M4 Sxxxx)
// before each operation that needs a fresh tool — the first op, and any op whose tool differs
// from the previous one. Consecutive operations sharing a tool keep the spindle running rather
// than re-selecting the same tool. The post-list ordering:
// it makes the program self-contained (a machine sees the tool select and spindle start it
// needs before the cutting moves). The tool number/spindle come from the operation's controller.
func PostObjects(results []OperationResult) []post.Object {
	objects := make([]post.Object, 0, len(results)+2)
	if header, ok := toolListHeader(results); ok {
		objects = append(objects, header)
	}
	if header, ok := safetyHeader(results); ok {
		objects = append(objects, header)
	}
	changes := toolChangeAt(results)
	for i, res := range results {
		commands := []gcode.Command{estimateComment(res)}
		if changes[i] {
			commands = append(commands, toolChangeBlock(res.Controller)...)
		} else if i > 0 {
			commands = append(commands, spindleChangeBlock(results[i-1].Controller, res.Controller)...)
		}
		if coolantStartsAt(results, changes, i) {
			commands = append(commands, coolantOn(res.Coolant)...)
		}
		commands = append(commands, res.Path.Commands...)
		if coolantEndsAt(results, changes, i) {
			commands = append(commands, coolantOff(res.Coolant)...)
		}
		if res.PauseAfter {
			commands = append(commands, gcode.NewCommand("M1", nil)) // optional stop — inspect before continuing
		}
		objects = append(objects, post.Object{Label: res.Label, Path: gcode.NewPath(commands)})
	}
	return objects
}

// coolantStartsAt reports whether the coolant should be (re)started before operation i: the first
// op, an op whose coolant differs from the previous one, or an op that begins with a tool change
// (which turns the coolant off). Within a same-tool, same-coolant run the coolant stays on rather
// than toggling off and back on between operations.
func coolantStartsAt(results []OperationResult, changes []bool, i int) bool {
	return i == 0 || changes[i] || results[i-1].PauseAfter || results[i-1].Coolant != results[i].Coolant
}

// coolantEndsAt reports whether the coolant should be stopped after operation i: the last op, an op
// before a coolant change, an op before a tool change (coolant must be off during the change), or
// an op with an optional stop (coolant off while the operator inspects).
func coolantEndsAt(results []OperationResult, changes []bool, i int) bool {
	if i == len(results)-1 || results[i].PauseAfter {
		return true
	}
	return changes[i+1] || results[i+1].Coolant != results[i].Coolant
}

// estimateComment is a whole-line comment with the operation's estimated cut time (the toolpath
// length over the feeds, the same model as the program total), so an operator reading the program
// sees the per-operation time breakdown and which operation dominates the cycle.
func estimateComment(res OperationResult) gcode.Command {
	return gcode.NewCommand(fmt.Sprintf("(%s: est %.1f min)", res.Label, pathMinutes(res.Path, res.Controller)), nil)
}

// toolChangeAt reports, per operation, whether it needs a fresh tool change: the first operation
// always does, and thereafter only when its tool number differs from the previous operation's.
// Shared by the post (which emits the M6 block) and the cycle-time estimate (which charges the
// allowance) so the two agree on how many tool changes the program really has.
func toolChangeAt(results []OperationResult) []bool {
	flags := make([]bool, len(results))
	prev, have := 0, false
	for i, r := range results {
		if !have || r.Controller.ToolNumber != prev {
			flags[i] = true
			prev, have = r.Controller.ToolNumber, true
		}
	}
	return flags
}

// toolListHeader builds a comment-only "setup sheet" object listing the distinct tools the program
// uses (number, shape, diameter), in first-use order, so the operator knows what to load before
// running. Returns false when no operation carries a tool. The lines are whole-line comments, so
// every post renders them in its own comment style.
func toolListHeader(results []OperationResult) (post.Object, bool) {
	var lines []gcode.Command
	seen := map[int]bool{}
	for _, r := range results {
		if seen[r.Controller.ToolNumber] {
			continue
		}
		seen[r.Controller.ToolNumber] = true
		lines = append(lines, gcode.NewCommand(toolListLine(r.Controller), nil))
	}
	if len(lines) == 0 {
		return post.Object{}, false
	}
	return post.Object{Label: "Tool list", Path: gcode.NewPath(lines)}, true
}

// safetyHeader builds a comment-only object listing any rapid-through-stock warnings the generated
// operations contain (a lateral rapid taken below the clearance plane). It returns false when every
// operation is clean, so a safe program carries no safety block. The lines are whole-line comments,
// rendered in each post's own comment style, so the operator sees the warning at the top of the NC
// file before running. See gcode.LintRapids.
func safetyHeader(results []OperationResult) (post.Object, bool) {
	var lines []gcode.Command
	for _, r := range results {
		for _, w := range gcode.LintRapids(r.Path) {
			lines = append(lines, gcode.NewCommand(fmt.Sprintf("(WARNING %s: %s)", r.Label, w), nil))
		}
	}
	if len(lines) == 0 {
		return post.Object{}, false
	}
	return post.Object{Label: "Safety", Path: gcode.NewPath(lines)}, true
}

// toolListLine formats one tool's setup-sheet comment, e.g. "(T1  endmill  D6.0mm)".
func toolListLine(tc ToolController) string {
	shape := tc.Tool.ShapeType
	if shape == "" {
		shape = "tool"
	}
	return fmt.Sprintf("(T%d  %s  D%.1fmm)", tc.ToolNumber, shape, tc.Tool.Diameter)
}

// coolantOn returns the coolant-start command for a mode (M8 flood, M7 mist), or nothing.
func coolantOn(mode string) []gcode.Command {
	switch mode {
	case CoolantFlood:
		return []gcode.Command{gcode.NewCommand("M8", nil)}
	case CoolantMist:
		return []gcode.Command{gcode.NewCommand("M7", nil)}
	default:
		return nil
	}
}

// coolantOff returns the coolant-stop command (M9) when a mode was on, or nothing.
func coolantOff(mode string) []gcode.Command {
	if mode == CoolantFlood || mode == CoolantMist {
		return []gcode.Command{gcode.NewCommand("M9", nil)}
	}
	return nil
}

// spindleChangeBlock emits updated M3/M4/M5 + S commands when consecutive operations share the
// same tool number but change SpindleDir or SpindleSpeed (#143).
func spindleChangeBlock(prev, cur ToolController) []gcode.Command {
	if prev.SpindleDir == cur.SpindleDir && prev.SpindleSpeed == cur.SpindleSpeed {
		return nil
	}
	spindle := cur.spindleM3M4()
	if spindle == "" {
		if prev.spindleM3M4() != "" {
			return []gcode.Command{gcode.NewCommand("M5", nil)}
		}
		return nil
	}
	cmds := []gcode.Command{gcode.NewCommand(spindle, map[string]float64{"S": cur.SpindleSpeed})}
	if cur.SpinUpSecs > 0 {
		cmds = append(cmds, gcode.NewCommand("G4", map[string]float64{"P": cur.SpinUpSecs}))
	}
	return cmds
}

// toolChangeBlock builds the leading M6/spindle commands for a controller: the tool select
// (M6 Tn), the spindle start (M3/M4 Sxxxx) when the controller drives the spindle, and a dwell
// (G4 P<secs>) after it when a spin-up time is set, so the spindle reaches speed before cutting.
// An empty spindle direction omits the spindle command (and the dwell).
func toolChangeBlock(tc ToolController) []gcode.Command {
	block := []gcode.Command{gcode.NewCommand("M6", map[string]float64{"T": float64(tc.ToolNumber)})}
	spindle := tc.spindleM3M4()
	if spindle == "" {
		return block
	}
	block = append(block, gcode.NewCommand(spindle, map[string]float64{"S": tc.SpindleSpeed}))
	if tc.SpinUpSecs > 0 {
		block = append(block, gcode.NewCommand("G4", map[string]float64{"P": tc.SpinUpSecs}))
	}
	return block
}
