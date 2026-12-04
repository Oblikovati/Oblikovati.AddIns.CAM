// SPDX-License-Identifier: GPL-2.0-only

package post

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"oblikovati.org/cam/bridge/gcode"
)

// MarlinOptions are the Marlin post's knobs. Defaults suit a hobby CNC / diode laser running
// Marlin or RepRap firmware: semicolon comments, metric, precision 3, canned drill cycles
// translated to G0/G1 (Marlin has none), tool changes turned into an M0 pause for a manual swap.
type MarlinOptions struct {
	OutputComments bool
	Precision      int
	Inches         bool
	WorkOffset     string
}

// parseMarlinArgs reads the shared scalar flags plus --work-offset into the options.
func parseMarlinArgs(argstring string) MarlinOptions {
	comments, inches, precision := parseScalarPostArgs(argstring, 3)
	o := MarlinOptions{OutputComments: comments, Inches: inches, Precision: precision}
	for _, tok := range shlexSplit(argstring) {
		if strings.HasPrefix(tok, "--work-offset=") {
			o.WorkOffset = workOffsetOr(strings.TrimPrefix(tok, "--work-offset="))
		}
	}
	return o
}

// marlinRenderer carries the Marlin export state: the current tool position and retract mode.
type marlinRenderer struct {
	opts             MarlinOptions
	curX, curY, curZ float64
	drillRetract     string
}

// ExportMarlin renders objects to Marlin/RepRap-dialect G-code: semicolon comments, a metric
// absolute preamble, each operation's blocks (canned drill cycles expanded, tool changes paused),
// and a spindle-off footer.
func ExportMarlin(objects []Object, argstring string) string {
	r := &marlinRenderer{opts: parseMarlinArgs(argstring), drillRetract: "G98"}
	var b strings.Builder
	r.comment(&b, "Exported by Oblikovati")
	r.comment(&b, "Post Processor: marlin")
	unit := "G21"
	if r.opts.Inches {
		unit = "G20"
	}
	b.WriteString(unit + "\n")
	b.WriteString("G90\n")
	if r.opts.WorkOffset != "" && r.opts.WorkOffset != "G54" {
		b.WriteString(r.opts.WorkOffset + "\n")
	}
	for _, obj := range objects {
		r.comment(&b, obj.Label)
		r.writePath(&b, obj)
	}
	b.WriteString("M5\n")
	r.comment(&b, "End")
	return b.String()
}

// comment writes a ";text" line when comments are enabled.
func (r *marlinRenderer) comment(b *strings.Builder, text string) {
	if r.opts.OutputComments {
		b.WriteString("; " + text + "\n")
	}
}

// writePath renders one object's commands, translating canned drill/tap cycles, G4 dwells,
// and tool changes (#142).
func (r *marlinRenderer) writePath(b *strings.Builder, obj Object) {
	for _, c := range obj.Path.Commands {
		switch {
		case c.Name == "G81" || c.Name == "G82" || c.Name == "G83" || c.Name == "G73" || c.Name == "G85":
			r.drillTranslate(b, c)
		case c.Name == "G84" || c.Name == "G74":
			r.tapTranslate(b, c)
		case c.Name == "G98" || c.Name == "G99":
			r.drillRetract = c.Name
		case c.Name == "G80" || c.Name == "G95" || c.Name == "G94":
			// Marlin has no canned cycles or feed-per-rev mode; suppress cleanly.
		case c.Name == "G4" || c.Name == "G04":
			if p, ok := c.Params["P"]; ok && p > 0 {
				b.WriteString("G4 S" + strconv.FormatFloat(p, 'g', -1, 64) + "\n")
			}
		case c.Name == "M6" || c.Name == "M06":
			b.WriteString("M5\n") // stop the spindle before the operator swaps the tool by hand
			r.comment(b, "tool change - pausing for a manual swap")
			b.WriteString("M0\n")
		case strings.HasPrefix(c.Name, "("):
			r.comment(b, strings.Trim(c.Name, "()"))
		default:
			if line := r.commandLine(c); line != "" {
				b.WriteString(line + "\n")
			}
			r.trackPosition(c)
		}
	}
}

// marlinParams is Marlin's address output order.
var marlinParams = []string{"X", "Y", "Z", "I", "J", "K", "F", "S", "T"}

// commandLine formats one ordinary command (name + parameters in marlinParams order), or "" for a
// bare/empty command.
func (r *marlinRenderer) commandLine(c gcode.Command) string {
	tokens := []string{c.Name}
	for _, p := range marlinParams {
		if v, ok := c.Params[p]; ok {
			if tok, emit := r.formatParam(c.Name, p, v); emit {
				tokens = append(tokens, tok)
			}
		}
	}
	if len(tokens) == 1 && tokens[0] == "" {
		return ""
	}
	return formatOutstring(tokens)
}

// formatParam formats one address value: feeds suppressed on rapids, K stripped on XY arcs,
// spindle/tool as integers, the rest as unit-converted fixed-precision lengths.
func (r *marlinRenderer) formatParam(name, p string, v float64) (string, bool) {
	switch p {
	case "F":
		if name == "G0" || name == "G00" || v <= 0 {
			return "", false
		}
		return "F" + r.fixed(r.toUnit(v)), true
	case "S", "T":
		return p + strconv.Itoa(int(math.Round(v))), true
	case "K":
		if name == "G2" || name == "G02" || name == "G3" || name == "G03" {
			return "", false
		}
		return "K" + r.fixed(r.toUnit(v)), true
	default: // X Y Z I J (lengths)
		return p + r.fixed(r.toUnit(v)), true
	}
}

// drillTranslate expands G81/G82/G83/G73/G85 into explicit moves, lifting Z before XY when
// below R, using G4 S (seconds) for G82 dwell, and updating tracked position (#142).
func (r *marlinRenderer) drillTranslate(b *strings.Builder, c gcode.Command) {
	x, y := r.coord(c, "X", r.curX), r.coord(c, "Y", r.curY)
	z, rPlane := c.Params["Z"], c.Params["R"]
	if rPlane < z {
		r.comment(b, "drill cycle error: R below Z")
		return
	}
	clearZ := r.clearanceZ(rPlane)
	feed := r.feedSuffix(c.Params["F"])
	for rep := 0; rep < cycleRepeatCount(c); rep++ {
		r.positionOverHole(b, x, y, rPlane)
		switch c.Name {
		case "G83":
			r.peck(b, z, rPlane, c.Params["Q"], feed, false)
			b.WriteString("G0 Z" + r.fixed(r.toUnit(clearZ)) + "\n")
		case "G73":
			r.peck(b, z, rPlane, c.Params["Q"], feed, true)
			b.WriteString("G0 Z" + r.fixed(r.toUnit(clearZ)) + "\n")
		case "G85":
			b.WriteString("G1 Z" + r.fixed(r.toUnit(z)) + feed)
			b.WriteString("G1 Z" + r.fixed(r.toUnit(rPlane)) + feed)
			if clearZ > rPlane {
				b.WriteString("G0 Z" + r.fixed(r.toUnit(clearZ)) + "\n")
			}
		default: // G81 / G82
			b.WriteString("G1 Z" + r.fixed(r.toUnit(z)) + feed)
			if c.Name == "G82" && c.Params["P"] > 0 {
				b.WriteString("G4 S" + strconv.FormatFloat(c.Params["P"], 'g', -1, 64) + "\n")
			}
			b.WriteString("G0 Z" + r.fixed(r.toUnit(clearZ)) + "\n")
		}
		r.curX, r.curY, r.curZ = x, y, clearZ
	}
}

// positionOverHole lifts to R before moving in XY when curZ < R to prevent lateral crashes.
func (r *marlinRenderer) positionOverHole(b *strings.Builder, x, y, rPlane float64) {
	if r.curZ < rPlane {
		b.WriteString("G0 Z" + r.fixed(r.toUnit(rPlane)) + "\n")
	}
	b.WriteString("G0 X" + r.fixed(r.toUnit(x)) + " Y" + r.fixed(r.toUnit(y)) + "\n")
	if r.curZ > rPlane {
		b.WriteString("G0 Z" + r.fixed(r.toUnit(rPlane)) + "\n")
	}
}

// clearanceZ returns the post-cycle retract height from G98/G99 and current Z.
func (r *marlinRenderer) clearanceZ(rPlane float64) float64 {
	if r.drillRetract == "G98" && r.curZ >= rPlane {
		return r.curZ
	}
	return rPlane
}

// tapTranslate expands a tapping cycle (G84/G74) into explicit moves, converting per-rev pitch
// F into per-minute feed = F * S when S > 0 (#142).
func (r *marlinRenderer) tapTranslate(b *strings.Builder, c gcode.Command) {
	x, y := r.coord(c, "X", r.curX), r.coord(c, "Y", r.curY)
	z, rPlane := c.Params["Z"], c.Params["R"]
	if rPlane < z {
		r.comment(b, "tap cycle error: R below Z")
		return
	}
	hand := "right-hand"
	if c.Name == "G74" {
		hand = "left-hand"
	}
	r.comment(b, "soft tap "+hand+": feed in/out, spindle reverse by tapping head")
	clearZ := r.clearanceZ(rPlane)
	rawFeed := c.Params["F"]
	if s := c.Params["S"]; s > 0 {
		rawFeed *= s
	}
	feed := r.feedSuffix(rawFeed)
	for rep := 0; rep < cycleRepeatCount(c); rep++ {
		r.positionOverHole(b, x, y, rPlane)
		b.WriteString("G1 Z" + r.fixed(r.toUnit(z)) + feed)
		b.WriteString("G1 Z" + r.fixed(r.toUnit(rPlane)) + feed)
		if clearZ > rPlane {
			b.WriteString("G0 Z" + r.fixed(r.toUnit(clearZ)) + "\n")
		}
		r.curX, r.curY, r.curZ = x, y, clearZ
	}
}

// peck emits G83 (full retract to R) or G73 (short chip-break) peck moves.
func (r *marlinRenderer) peck(b *strings.Builder, z, rPlane, step float64, feed string, chipBreak bool) {
	if step <= 0 {
		b.WriteString("G1 Z" + r.fixed(r.toUnit(z)) + feed)
		return
	}
	aBit := math.Max(step*0.05, 0.5)
	depth := rPlane - step
	for depth > z {
		b.WriteString("G1 Z" + r.fixed(r.toUnit(depth)) + feed)
		retract := rPlane
		if chipBreak {
			retract = math.Min(rPlane, depth+aBit)
		}
		b.WriteString("G0 Z" + r.fixed(r.toUnit(retract)) + "\n")
		depth -= step
	}
	b.WriteString("G1 Z" + r.fixed(r.toUnit(z)) + feed)
}

// coord returns a command's address value, or the fallback when absent.
func (r *marlinRenderer) coord(c gcode.Command, addr string, fallback float64) float64 {
	if v, ok := c.Params[addr]; ok {
		return v
	}
	return fallback
}

// trackPosition updates the current tool position from a motion command.
func (r *marlinRenderer) trackPosition(c gcode.Command) {
	if x, ok := c.Params["X"]; ok {
		r.curX = x
	}
	if y, ok := c.Params["Y"]; ok {
		r.curY = y
	}
	if z, ok := c.Params["Z"]; ok {
		r.curZ = z
	}
}

// toUnit converts mm to the output unit.
func (r *marlinRenderer) toUnit(mm float64) float64 {
	if r.opts.Inches {
		return mm / 25.4
	}
	return mm
}

// fixed formats with the options' precision.
func (r *marlinRenderer) fixed(v float64) string {
	return fmt.Sprintf("%.*f", r.opts.Precision, v)
}

// feedSuffix renders the plunge-feed suffix (" F..\n") in the active speed unit.
func (r *marlinRenderer) feedSuffix(f float64) string {
	if r.opts.Inches {
		f /= 25.4
	}
	return " F" + r.fixed(f) + "\n"
}
