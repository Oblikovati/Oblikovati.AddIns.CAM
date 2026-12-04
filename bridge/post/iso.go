// SPDX-License-Identifier: GPL-2.0-only

package post

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"oblikovati.org/cam/bridge/gcode"
)

// isoOptions are the knobs shared by the O-number ISO posts (Fanuc, Haas): a "%" tape wrapper,
// an O-number header, N-sequence numbers, comments, units, and numeric precision. Each post
// supplies its own program-header and footer blocks around this common body.
type isoOptions struct {
	Dialect         string // "fanuc" | "haas"
	OutputComments  bool
	SequenceNumbers bool
	Precision       int
	ProgramNumber   int
	Inches          bool
	WorkOffset      string // active work coordinate system (G54..G59); empty → G54
	UseTLO          bool   // emit G43 H<n> (tool-length offset) after each tool change
}

// workOffsetOr returns a valid G54..G59 work-offset word, defaulting blanks/garbage to G54.
func workOffsetOr(s string) string {
	switch s {
	case "G54", "G55", "G56", "G57", "G58", "G59":
		return s
	default:
		return "G54"
	}
}

// parseISOArgs applies the common ISO flags onto the given defaults.
func parseISOArgs(argstring string, o isoOptions) isoOptions {
	precisionSet := false
	for _, tok := range shlexSplit(argstring) {
		switch {
		case tok == "--no-comments":
			o.OutputComments = false
		case tok == "--no-sequence-numbers":
			o.SequenceNumbers = false
		case tok == "--inches":
			o.Inches = true
		case strings.HasPrefix(tok, "--precision="):
			if p, err := strconv.Atoi(strings.TrimPrefix(tok, "--precision=")); err == nil {
				o.Precision = p
				precisionSet = true
			}
		case strings.HasPrefix(tok, "--program-number="):
			if n, err := strconv.Atoi(strings.TrimPrefix(tok, "--program-number=")); err == nil {
				o.ProgramNumber = n
			}
		case strings.HasPrefix(tok, "--work-offset="):
			o.WorkOffset = workOffsetOr(strings.TrimPrefix(tok, "--work-offset="))
		case tok == "--no-tlo":
			o.UseTLO = false
		}
	}
	if o.Inches && !precisionSet {
		o.Precision = 4
	}
	return o
}

// isoRenderer carries the shared ISO export state (options + running sequence number + pending
// tool-length offset to merge onto the first Z move) and the common formatting/body methods.
type isoRenderer struct {
	opts       isoOptions
	seq        int
	pendingTLO int
}

// isoParams is the ISO address output order (shared by Fanuc and Haas).
var isoParams = []string{"X", "Y", "Z", "A", "B", "C", "I", "J", "K", "R", "Q", "F", "S", "T", "H", "D", "P", "L"}

// line writes one block with an optional N-sequence prefix, advancing the counter.
func (r *isoRenderer) line(b *strings.Builder, text string) {
	if r.opts.SequenceNumbers {
		b.WriteString("N" + strconv.Itoa(r.seq) + " ")
		r.seq += 10
	}
	b.WriteString(text + "\n")
}

// programLine builds the "O<number> (comment)" header line for the given O-number width.
func (r *isoRenderer) programLine(width int) string {
	prog := fmt.Sprintf("O%0*d", width, r.opts.ProgramNumber)
	if r.opts.OutputComments {
		prog += " (Exported by Oblikovati)"
	}
	return prog
}

// unitCode returns the active length-unit G-code.
func (r *isoRenderer) unitCode() string {
	if r.opts.Inches {
		return "G20"
	}
	return "G21"
}

// writeOperation emits an operation's comment and its path blocks.
func (r *isoRenderer) writeOperation(b *strings.Builder, obj Object) {
	if r.opts.OutputComments {
		r.line(b, "("+sanitizeComment(obj.Label)+")")
	}
	for _, c := range obj.Path.Commands {
		r.writeCommand(b, c)
	}
	if r.pendingTLO > 0 {
		r.line(b, "G43 H"+strconv.Itoa(r.pendingTLO))
		r.pendingTLO = 0
	}
}

// writeCommand renders one ISO block, handling safe Z retracts before M6, merged G43 Hn on the
// first Z move, and Fanuc M29 / Haas G94 rigid tapping (#141).
func (r *isoRenderer) writeCommand(b *strings.Builder, c gcode.Command) {
	if c.Name == "G95" && r.opts.Dialect == "haas" {
		return // Haas mills tap in G94 (feed-per-minute); F is converted below
	}
	if c.Name == "M6" || c.Name == "M06" {
		r.line(b, "M5")
		r.writeSafeZRetract(b)
	}
	if c.Name == "G84" || c.Name == "G74" {
		c = r.prepareRigidTap(b, c)
	}
	if tokens := r.commandTokens(c); len(tokens) > 0 {
		if r.pendingTLO > 0 && isZLinearMove(c) {
			tokens = append(tokens, "G43", "H"+strconv.Itoa(r.pendingTLO))
			r.pendingTLO = 0
		}
		r.line(b, formatOutstring(tokens))
	}
	r.queueToolLengthOffset(c)
}

// writeSafeZRetract emits a controller-appropriate machine-home Z retract before M6 or M30.
func (r *isoRenderer) writeSafeZRetract(b *strings.Builder) {
	if r.opts.Dialect == "haas" {
		r.line(b, "G53 G0 Z0.")
		return
	}
	r.line(b, "G28 G91 Z0.")
	r.line(b, "G90")
}

// prepareRigidTap emits M29 S<rpm> ahead of G84/G74 on Fanuc, or converts per-rev F to
// per-minute F = pitch * rpm on Haas.
func (r *isoRenderer) prepareRigidTap(b *strings.Builder, c gcode.Command) gcode.Command {
	params := make(map[string]float64, len(c.Params))
	for k, v := range c.Params {
		params[k] = v
	}
	s := params["S"]
	if r.opts.Dialect == "fanuc" && s > 0 {
		r.line(b, "M29 S"+strconv.Itoa(int(math.Round(s))))
		delete(params, "S")
	} else if r.opts.Dialect == "haas" && s > 0 && params["F"] > 0 {
		params["F"] = params["F"] * s
	}
	return gcode.NewCommand(c.Name, params)
}

// queueToolLengthOffset records the tool number for G43 H<n> so it merges onto the next Z move
// (preventing standalone G43 H<n> Z+ overtravel alarms on Fanuc/Haas) (#141).
func (r *isoRenderer) queueToolLengthOffset(c gcode.Command) {
	if !r.opts.UseTLO || (c.Name != "M6" && c.Name != "M06") {
		return
	}
	if t, ok := c.Params["T"]; ok && t > 0 {
		r.pendingTLO = int(math.Round(t))
	}
}

// isZLinearMove reports whether c is a G0/G1 motion command carrying a Z coordinate.
func isZLinearMove(c gcode.Command) bool {
	if c.Name != "G0" && c.Name != "G00" && c.Name != "G1" && c.Name != "G01" {
		return false
	}
	_, hasZ := c.Params["Z"]
	return hasZ
}

// commandTokens builds the address tokens for one command (name + parameters in isoParams order).
// A whole-line comment passes through sanitized (or is dropped when comments are off).
func (r *isoRenderer) commandTokens(c gcode.Command) []string {
	if strings.HasPrefix(c.Name, "(") {
		if r.opts.OutputComments {
			return []string{sanitizeWrappedComment(c.Name)}
		}
		return nil
	}
	tokens := []string{c.Name}
	for _, p := range isoParams {
		if v, ok := c.Params[p]; ok {
			if tok, emit := r.formatParam(c.Name, p, v); emit {
				tokens = append(tokens, tok)
			}
		}
	}
	return tokens
}

// formatParam formats one address value: feeds suppressed on rapids, dwells in milliseconds on
// G4/G82, integer registers for S/T/H/D/L, and unit-converted fixed-precision lengths (#141).
func (r *isoRenderer) formatParam(name, p string, v float64) (string, bool) {
	switch p {
	case "F":
		if name == "G0" || name == "G00" || v <= 0 {
			return "", false
		}
		return "F" + r.fixed(r.toUnit(v)), true
	case "S", "T", "H", "D", "L":
		return p + strconv.Itoa(int(math.Round(v))), true
	case "P":
		if name == "G4" || name == "G04" || name == "G82" {
			return "P" + strconv.Itoa(int(math.Round(v*1000))), true
		}
		return "P" + strconv.Itoa(int(math.Round(v))), true
	case "A", "B", "C":
		return p + r.fixed(v), true
	case "K":
		if name == "G2" || name == "G02" || name == "G3" || name == "G03" {
			return "", false // XY-plane G17 arcs reject K on Fanuc/Haas
		}
		return "K" + r.fixed(r.toUnit(v)), true
	default: // X Y Z I J R Q (lengths)
		return p + r.fixed(r.toUnit(v)), true
	}
}

// toUnit converts mm to the output unit.
func (r *isoRenderer) toUnit(mm float64) float64 {
	if r.opts.Inches {
		return mm / 25.4
	}
	return mm
}

// fixed formats with the options' precision.
func (r *isoRenderer) fixed(v float64) string {
	return fmt.Sprintf("%.*f", r.opts.Precision, v)
}
