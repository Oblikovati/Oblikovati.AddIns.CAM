// SPDX-License-Identifier: GPL-2.0-only

package post

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"oblikovati.org/cam/bridge/gcode"
)

// LinuxCNCOptions are the LinuxCNC post's knobs, parsed from the argstring. Defaults match
// the legacy-dialect globals (comments + header on, line numbers off, precision 3,
// metric, tool-length offsets on).
type LinuxCNCOptions struct {
	OutputHeader      bool
	OutputComments    bool
	OutputLineNumbers bool
	Precision         int
	Inches            bool
	Modal             bool // suppress a repeated command name
	OutputDoubles     bool // when false, suppress an axis value equal to the previous (axis-modal)
	UseTLO            bool // emit G43 Hn after a tool change
	Preamble          string
	Postamble         string
}

// defaultLinuxCNCOptions returns the legacy defaults (PREAMBLE/POSTAMBLE included).
func defaultLinuxCNCOptions() LinuxCNCOptions {
	return LinuxCNCOptions{
		OutputHeader:   true,
		OutputComments: true,
		Precision:      3,
		OutputDoubles:  true,
		UseTLO:         true,
		Preamble:       "G17 G54 G40 G49 G80 G90\n",
		Postamble:      "M05\nG17 G54 G90 G80 G40\nM2\n",
	}
}

// parseLinuxCNCArgs applies the argstring flags onto the defaults (the subset supported
// processArguments. Unknown flags are ignored (e.g. --no-show-editor is a GUI-only no-op
// here). Inches forces precision 4.
func parseLinuxCNCArgs(argstring string) LinuxCNCOptions {
	o := defaultLinuxCNCOptions()
	workOffset := "G54"
	precisionSet := false
	for _, tok := range shlexSplit(argstring) {
		switch {
		case strings.HasPrefix(tok, "--work-offset="):
			workOffset = workOffsetOr(strings.TrimPrefix(tok, "--work-offset="))
		case tok == "--no-header":
			o.OutputHeader = false
		case tok == "--no-comments":
			o.OutputComments = false
		case tok == "--line-numbers":
			o.OutputLineNumbers = true
		case tok == "--modal":
			o.Modal = true
		case tok == "--axis-modal":
			o.OutputDoubles = false
		case tok == "--no-tlo":
			o.UseTLO = false
		case tok == "--inches":
			o.Inches = true
		case strings.HasPrefix(tok, "--precision="):
			if p, err := strconv.Atoi(strings.TrimPrefix(tok, "--precision=")); err == nil {
				o.Precision = p
				precisionSet = true
			}
		case strings.HasPrefix(tok, "--preamble="):
			o.Preamble = strings.ReplaceAll(strings.TrimPrefix(tok, "--preamble="), `\n`, "\n")
		case strings.HasPrefix(tok, "--postamble="):
			o.Postamble = strings.ReplaceAll(strings.TrimPrefix(tok, "--postamble="), `\n`, "\n")
		}
	}
	if o.Inches && !precisionSet {
		o.Precision = 4
	}
	if workOffset != "G54" { // swap the WCS into the preamble/postamble; append if custom preamble lacks G54
		if strings.Contains(o.Preamble, "G54") {
			o.Preamble = strings.ReplaceAll(o.Preamble, "G54", workOffset)
		} else {
			o.Preamble = strings.TrimRight(o.Preamble, "\n") + "\n" + workOffset + "\n"
		}
		o.Postamble = strings.ReplaceAll(o.Postamble, "G54", workOffset)
	}
	return o
}

// unit returns the active length unit code, label, and speed label for the options.
func (o LinuxCNCOptions) unit() (code, format, speed string) {
	if o.Inches {
		return "G20", "in", "in/min"
	}
	return "G21", "mm", "mm/min"
}

// lncRenderer carries the export state: the options and the running line-number counter
// (which spans the whole program, unlike per-path currLocation/lastcommand).
type lncRenderer struct {
	opts   LinuxCNCOptions
	lineNR int
}

// ExportLinuxCNC renders the objects to LinuxCNC-dialect G-code, applying the argstring
// flags. It is validated line-for-line against a reference exact-string oracle.
func ExportLinuxCNC(objects []Object, argstring string) string {
	r := &lncRenderer{opts: parseLinuxCNCArgs(argstring), lineNR: 100}
	var b strings.Builder
	r.writeHeaderAndPreamble(&b)
	for _, obj := range objects {
		r.writeOperation(&b, obj)
	}
	r.writePostamble(&b)
	return b.String()
}

// lineNumber returns the "Nxxx " prefix when line numbers are enabled (incrementing the
// counter), else the empty string.
func (r *lncRenderer) lineNumber() string {
	if !r.opts.OutputLineNumbers {
		return ""
	}
	r.lineNR += 10
	return "N" + strconv.Itoa(r.lineNR) + " "
}

// writeHeaderAndPreamble emits the optional timestamped header, the preamble block, and the
// units line.
func (r *lncRenderer) writeHeaderAndPreamble(b *strings.Builder) {
	if r.opts.OutputHeader {
		b.WriteString(r.lineNumber() + "(Exported by Oblikovati)\n")
		b.WriteString(r.lineNumber() + "(Post Processor: linuxcnc)\n")
		b.WriteString(r.lineNumber() + "(Output Time: generated)\n")
	}
	if r.opts.OutputComments {
		b.WriteString(r.lineNumber() + "(begin preamble)\n")
	}
	for _, line := range strings.Split(strings.TrimRight(r.opts.Preamble, "\n"), "\n") {
		b.WriteString(r.lineNumber() + line + "\n")
	}
	code, _, _ := r.opts.unit()
	b.WriteString(r.lineNumber() + code + "\n")
}

// writeOperation emits one operation's comment framing and its parsed path.
func (r *lncRenderer) writeOperation(b *strings.Builder, obj Object) {
	_, _, speed := r.opts.unit()
	label := sanitizeComment(obj.Label)
	if r.opts.OutputComments {
		b.WriteString(r.lineNumber() + "(begin operation: " + label + ")\n")
		b.WriteString(r.lineNumber() + "(machine units: " + speed + ")\n")
	}
	b.WriteString(r.parsePath(obj.Path))
	if r.opts.OutputComments {
		b.WriteString(r.lineNumber() + "(finish operation: " + label + ")\n")
	}
}

// writePostamble emits the (non-line-numbered) begin-postamble comment and the postamble
// block, where "(begin postamble)" carries no line number.
func (r *lncRenderer) writePostamble(b *strings.Builder) {
	if r.opts.OutputComments {
		b.WriteString("(begin postamble)\n")
	}
	for _, line := range strings.Split(strings.TrimRight(r.opts.Postamble, "\n"), "\n") {
		b.WriteString(r.lineNumber() + line + "\n")
	}
}

// lncParams is the LinuxCNC address output order (K is emitted only on G33.1 or non-G17 arcs).
var lncParams = []string{"X", "Y", "Z", "A", "B", "C", "I", "J", "K", "F", "S", "T", "Q", "R", "L", "H", "D", "P"}

// parsePath renders one path's commands with per-path modal state tracking.
func (r *lncRenderer) parsePath(path gcode.Path) string {
	var out strings.Builder
	lastCommand := ""
	currLocation := map[string]float64{}

	for _, c := range path.Commands {
		if strings.HasPrefix(c.Name, "(") {
			if !r.opts.OutputComments {
				continue
			}
			c = gcode.NewCommand(sanitizeWrappedComment(c.Name), nil)
		}
		if c.Name == "G84" || c.Name == "G74" {
			r.writeRigidTap(&out, c, currLocation)
			lastCommand = ""
			continue
		}
		tokens := r.commandTokens(c, lastCommand, currLocation)
		r.updateModalState(c, &lastCommand, currLocation)
		r.writeCommandWithToolChange(&out, c, tokens)
	}
	return out.String()
}

// updateModalState updates lastCommand and currLocation, resetting modal state across barriers.
func (r *lncRenderer) updateModalState(c gcode.Command, lastCommand *string, currLocation map[string]float64) {
	if c.Name == "M6" || c.Name == "M06" || c.Name == "G80" || isWorkOffset(c.Name) {
		*lastCommand = ""
		clear(currLocation)
		return
	}
	if isModalCommand(c.Name) {
		*lastCommand = c.Name
	} else {
		*lastCommand = ""
	}
	for k, v := range c.Params {
		if isAxisModalParam(k) {
			currLocation[k] = v
		}
	}
}

// writeCommandWithToolChange emits a command line, wrapping M6/M06 with M5 before and G43 Hn
// on its own line after (#141).
func (r *lncRenderer) writeCommandWithToolChange(out *strings.Builder, c gcode.Command, tokens []string) {
	isTC := c.Name == "M6" || c.Name == "M06"
	if isTC {
		out.WriteString(r.lineNumber() + "M5\n")
	}
	if len(tokens) >= 1 {
		line := strings.Join(tokens, " ") + " \n"
		if r.opts.OutputLineNumbers {
			line = r.lineNumber() + " " + line
		}
		out.WriteString(line)
	}
	if isTC && r.opts.UseTLO {
		if t, ok := c.Params["T"]; ok {
			tlo := "G43 H" + strconv.Itoa(int(math.Round(t))) + " \n"
			if r.opts.OutputLineNumbers {
				tlo = r.lineNumber() + " " + tlo
			}
			out.WriteString(tlo)
		}
	}
}

// writeRigidTap translates G84/G74 into LinuxCNC's G33.1 rigid tapping cycle (LinuxCNC has no
// G84/G74 canned cycle; G33.1 takes Z depth and K pitch in active length units) (#141/#142).
func (r *lncRenderer) writeRigidTap(out *strings.Builder, c gcode.Command, currLocation map[string]float64) {
	x, y := coordOr(c, "X", currLocation["X"]), coordOr(c, "Y", currLocation["Y"])
	z, rp, pitch := c.Params["Z"], c.Params["R"], c.Params["F"]
	r.writeLncLine(out, "G0 X"+r.fixed(r.toUnit(x))+" Y"+r.fixed(r.toUnit(y)))
	r.writeLncLine(out, "G0 Z"+r.fixed(r.toUnit(rp)))
	r.writeLncLine(out, "G33.1 Z"+r.fixed(r.toUnit(z))+" K"+r.fixed(r.toUnit(pitch)))
	currLocation["X"], currLocation["Y"], currLocation["Z"] = x, y, rp
}

// writeLncLine emits a single formatted LinuxCNC command line with optional line number.
func (r *lncRenderer) writeLncLine(out *strings.Builder, body string) {
	line := body + " \n"
	if r.opts.OutputLineNumbers {
		line = r.lineNumber() + " " + line
	}
	out.WriteString(line)
}

// coordOr returns c.Params[addr] when present, else fallback.
func coordOr(c gcode.Command, addr string, fallback float64) float64 {
	if v, ok := c.Params[addr]; ok {
		return v
	}
	return fallback
}

// commandTokens builds the address tokens for one command (the name, suppressed under
// modal when repeated, followed by its parameters in lncParams order).
func (r *lncRenderer) commandTokens(c gcode.Command, lastCommand string, currLocation map[string]float64) []string {
	tokens := []string{c.Name}
	if r.opts.Modal && isModalCommand(c.Name) && c.Name == lastCommand {
		tokens = tokens[:0]
	}
	for _, p := range lncParams {
		v, ok := c.Params[p]
		if !ok {
			continue
		}
		if tok, emit := r.formatParam(c.Name, p, v, currLocation); emit {
			tokens = append(tokens, tok)
		}
	}
	return tokens
}

// formatParam renders one address=value token, returning emit=false when the value should
// be suppressed (a feed on a rapid, a non-positive feed, K on XY arcs, or an unchanged axis
// under axis-modal). Non-modal I/J/K/Q/R/P/L are never suppressed, and P/L are not length-scaled.
func (r *lncRenderer) formatParam(name, p string, v float64, currLocation map[string]float64) (string, bool) {
	switch p {
	case "F":
		if name == "G0" || name == "G00" || v <= 0 {
			return "", false
		}
		return "F" + r.fixed(r.toUnit(v)), true
	case "T", "H", "D", "S", "L":
		return p + strconv.Itoa(int(math.Round(v))), true
	case "P":
		if name == "G10" {
			return "P" + strconv.Itoa(int(math.Round(v))), true
		}
		return "P" + strconv.FormatFloat(v, 'g', -1, 64), true
	case "A", "B", "C":
		if !r.opts.OutputDoubles && !isCannedCycle(name) {
			if prev, ok := currLocation[p]; ok && prev == v {
				return "", false
			}
		}
		return p + r.fixed(v), true
	case "K":
		if name == "G2" || name == "G02" || name == "G3" || name == "G03" {
			return "", false // XY-plane G17 arcs reject K on LinuxCNC
		}
		return "K" + r.fixed(r.toUnit(v)), true
	default: // X Y Z I J Q R (lengths)
		if !r.opts.OutputDoubles && isAxisModalParam(p) && !isCannedCycle(name) {
			if prev, ok := currLocation[p]; ok && prev == v {
				return "", false
			}
		}
		return p + r.fixed(r.toUnit(v)), true
	}
}

// toUnit converts a millimetre length to the active output unit (identity for mm, /25.4
// for inches).
func (r *lncRenderer) toUnit(mm float64) float64 {
	if r.opts.Inches {
		return mm / 25.4
	}
	return mm
}

// fixed formats a value with the options' fixed decimal precision.
func (r *lncRenderer) fixed(v float64) string {
	return fmt.Sprintf("%.*f", r.opts.Precision, v)
}
