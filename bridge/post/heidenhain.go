// SPDX-License-Identifier: GPL-2.0-only

package post

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"oblikovati.org/cam/bridge/gcode"
)

// HeidenhainOptions are the Heidenhain conversational (Klartext) post's knobs. Klartext is not
// ISO G-code: blocks are numbered and motion is written as L / CC / C blocks with signed
// coordinates, FMAX rapids, and TOOL CALL tool changes. This post emits the milling core and
// expands canned drill cycles to explicit moves (Klartext fixed cycles — CYCL DEF — are a
// follow-up). Targets TNC 320/620-class controls.
type HeidenhainOptions struct {
	OutputComments bool
	Precision      int
	Inches         bool
	ProgramName    string
	WorkOffset     string
}

// parseHeidenhainArgs reads the shared scalar flags plus --program= and --work-offset=.
func parseHeidenhainArgs(argstring string) HeidenhainOptions {
	comments, inches, precision := parseScalarPostArgs(argstring, 3)
	o := HeidenhainOptions{OutputComments: comments, Inches: inches, Precision: precision, ProgramName: "OBLIKOVATI"}
	for _, tok := range shlexSplit(argstring) {
		switch {
		case strings.HasPrefix(tok, "--program="):
			o.ProgramName = strings.TrimPrefix(tok, "--program=")
		case strings.HasPrefix(tok, "--work-offset="):
			o.WorkOffset = workOffsetOr(strings.TrimPrefix(tok, "--work-offset="))
		}
	}
	return o
}

// heidenhainRenderer carries the Klartext export state: the running block number, the current
// tool position (for arc centres), pending tool-call state, spindle state, and retract mode.
type heidenhainRenderer struct {
	opts             HeidenhainOptions
	block            int
	curX, curY, curZ float64
	pendingTool      int
	hasPendingTool   bool
	spindleRunning   bool
	drillRetract     string
}

// ExportHeidenhain renders objects to Heidenhain Klartext: a numbered BEGIN PGM … END PGM program
// with TOOL CALL changes, L linear moves (FMAX rapids), CC/C/CP circular/helical moves, and comments.
func ExportHeidenhain(objects []Object, argstring string) string {
	r := &heidenhainRenderer{opts: parseHeidenhainArgs(argstring), drillRetract: "G98"}
	var b strings.Builder
	r.line(&b, "BEGIN PGM "+r.opts.ProgramName+" "+r.unit())
	if r.opts.WorkOffset != "" && r.opts.WorkOffset != "G54" {
		r.writeDatum(&b, r.opts.WorkOffset)
	}
	for _, obj := range objects {
		r.comment(&b, obj.Label)
		for _, c := range obj.Path.Commands {
			r.writeCommand(&b, c)
		}
	}
	if r.spindleRunning {
		r.line(&b, "M5")
		r.spindleRunning = false
	}
	r.line(&b, "END PGM "+r.opts.ProgramName+" "+r.unit())
	return b.String()
}

// unit returns the Klartext program unit word.
func (r *heidenhainRenderer) unit() string {
	if r.opts.Inches {
		return "INCH"
	}
	return "MM"
}

// line writes one numbered Klartext block and advances the block counter.
func (r *heidenhainRenderer) line(b *strings.Builder, text string) {
	b.WriteString(strconv.Itoa(r.block) + " " + text + "\n")
	r.block++
}

// comment writes a numbered ";text" comment block when comments are enabled.
func (r *heidenhainRenderer) comment(b *strings.Builder, text string) {
	if r.opts.OutputComments {
		r.line(b, "; "+text)
	}
}

// writeCommand emits the Klartext block(s) for one G-code command (#142).
func (r *heidenhainRenderer) writeCommand(b *strings.Builder, c gcode.Command) {
	switch c.Name {
	case "G0", "G00":
		r.flushPendingTool(b)
		r.move(b, c, true)
		r.track(c)
	case "G1", "G01":
		r.flushPendingTool(b)
		r.move(b, c, false)
		r.track(c)
	case "G2", "G02":
		r.flushPendingTool(b)
		r.arc(b, c, true)
		r.track(c)
	case "G3", "G03":
		r.flushPendingTool(b)
		r.arc(b, c, false)
		r.track(c)
	case "G81", "G82", "G83", "G73", "G84", "G74", "G85":
		r.flushPendingTool(b)
		r.drill(b, c)
	case "G98", "G99":
		r.drillRetract = c.Name
	case "G4", "G04":
		if p, ok := c.Params["P"]; ok && p > 0 {
			r.writeDwell(b, p)
		}
	case "G54", "G55", "G56", "G57", "G58", "G59":
		r.writeDatum(b, c.Name)
	case "M6", "M06":
		if r.spindleRunning {
			r.line(b, "M5")
			r.spindleRunning = false
		}
		if t, ok := c.Params["T"]; ok {
			r.pendingTool = int(math.Round(t))
			r.hasPendingTool = true
		}
	case "M3", "M03":
		r.toolCall(b, c, false)
	case "M4", "M04":
		r.toolCall(b, c, true)
	case "M5", "M05":
		r.line(b, "M5")
		r.spindleRunning = false
	case "M0", "M00":
		r.line(b, "M0")
	case "M1", "M01":
		r.line(b, "M1")
	case "M7", "M8", "M9":
		r.line(b, c.Name) // coolant on/off — M7/M8/M9 are valid Klartext M-functions
	default:
		if strings.HasPrefix(c.Name, "(") {
			r.comment(b, strings.Trim(c.Name, "()"))
		}
	}
}

// writeDatum maps G54..G59 to Heidenhain CYCL DEF 247 DATUM SETTING (preset 1..6).
func (r *heidenhainRenderer) writeDatum(b *strings.Builder, wcs string) {
	num := 1
	if len(wcs) == 3 && wcs[0] == 'G' && wcs[1] == '5' && wcs[2] >= '4' && wcs[2] <= '9' {
		num = int(wcs[2]-'4') + 1
	}
	r.line(b, "CYCL DEF 247 DATUM SETTING ~")
	r.line(b, fmt.Sprintf("Q339=+%d ;DATUM NUMBER", num))
}

// writeDwell emits Heidenhain CYCL DEF 9 dwell time in seconds.
func (r *heidenhainRenderer) writeDwell(b *strings.Builder, secs float64) {
	r.line(b, "CYCL DEF 9.0 DWELL TIME")
	r.line(b, "CYCL DEF 9.1 DWELL "+strconv.FormatFloat(secs, 'g', -1, 64))
}

// flushPendingTool emits TOOL CALL without spindle start when motion occurs after M6 without M3/M4.
func (r *heidenhainRenderer) flushPendingTool(b *strings.Builder) {
	if !r.hasPendingTool {
		return
	}
	r.line(b, fmt.Sprintf("TOOL CALL %d Z", r.pendingTool))
	r.hasPendingTool = false
}

// move emits an L block for a linear move: the present axes as signed coordinates, no radius
// compensation (R0), and either FMAX for a rapid or the feed for a cut (omitted when modal).
func (r *heidenhainRenderer) move(b *strings.Builder, c gcode.Command, rapid bool) {
	parts := append([]string{"L"}, r.axisWords(c)...)
	parts = append(parts, "R0")
	if rapid {
		parts = append(parts, "FMAX")
	} else if f, ok := c.Params["F"]; ok && f > 0 {
		parts = append(parts, "F"+r.feedValue(f))
	}
	r.line(b, strings.Join(parts, " "))
}

// arc emits a CC (circle centre) then either a planar C block (with R0) or, when Z changes, a
// helical CP IPA... IZ... block (Heidenhain forbids Z in C blocks) (#142).
func (r *heidenhainRenderer) arc(b *strings.Builder, c gcode.Command, clockwise bool) {
	cx, cy := r.curX+c.Params["I"], r.curY+c.Params["J"]
	r.line(b, "CC X"+r.coord(cx)+" Y"+r.coord(cy))
	dir := "DR+"
	if clockwise {
		dir = "DR-"
	}
	if z, hasZ := c.Params["Z"]; hasZ && math.Abs(z-r.curZ) > 1e-6 {
		r.helicalArc(b, c, cx, cy, z, dir, clockwise)
		return
	}
	ex, ey := coordOr(c, "X", r.curX), coordOr(c, "Y", r.curY)
	parts := []string{"C", "X" + r.coord(ex), "Y" + r.coord(ey), dir, "R0"}
	if f, ok := c.Params["F"]; ok && f > 0 {
		parts = append(parts, "F"+r.feedValue(f))
	}
	r.line(b, strings.Join(parts, " "))
}

// helicalArc emits a Klartext CP (polar incremental angle + incremental Z) helical block.
func (r *heidenhainRenderer) helicalArc(b *strings.Builder, c gcode.Command, cx, cy, z float64, dir string, clockwise bool) {
	ex, ey := coordOr(c, "X", r.curX), coordOr(c, "Y", r.curY)
	a0 := math.Atan2(r.curY-cy, r.curX-cx)
	a1 := math.Atan2(ey-cy, ex-cx)
	sweep := a1 - a0
	if clockwise {
		for sweep >= 0 {
			sweep -= 2 * math.Pi
		}
	} else {
		for sweep <= 0 {
			sweep += 2 * math.Pi
		}
	}
	deg := sweep * 180 / math.Pi
	parts := []string{"CP", fmt.Sprintf("IPA%+.3f", deg), "IZ" + r.coord(z-r.curZ), dir, "R0"}
	if f, ok := c.Params["F"]; ok && f > 0 {
		parts = append(parts, "F"+r.feedValue(f))
	}
	r.line(b, strings.Join(parts, " "))
}

// axisWords formats the present X/Y/Z of a command as signed Klartext coordinate words.
func (r *heidenhainRenderer) axisWords(c gcode.Command) []string {
	var words []string
	for _, ax := range []string{"X", "Y", "Z"} {
		if v, ok := c.Params[ax]; ok {
			words = append(words, ax+r.coord(v))
		}
	}
	return words
}

// toolCall emits a TOOL CALL block when a tool change is pending (or updates spindle speed without
// calling tool 0) followed by M3/M4 (#142).
func (r *heidenhainRenderer) toolCall(b *strings.Builder, c gcode.Command, reverse bool) {
	if r.hasPendingTool {
		call := fmt.Sprintf("TOOL CALL %d Z", r.pendingTool)
		if s, ok := c.Params["S"]; ok && s > 0 {
			call += " S" + strconv.Itoa(int(math.Round(s)))
		}
		r.line(b, call)
		r.hasPendingTool = false
	} else if s, ok := c.Params["S"]; ok && s > 0 {
		r.line(b, "TOOL CALL S"+strconv.Itoa(int(math.Round(s))))
	}
	if reverse {
		r.line(b, "M4")
	} else {
		r.line(b, "M3")
	}
	r.spindleRunning = true
}

// drill expands G81/G82/G83/G73/G84/G74/G85 into explicit L moves, lifting Z before XY when
// below R, scaling tap feed by spindle S, reversing spindle on tap retract, and updating position (#142).
func (r *heidenhainRenderer) drill(b *strings.Builder, c gcode.Command) {
	x, y := coordOr(c, "X", r.curX), coordOr(c, "Y", r.curY)
	z, rp := c.Params["Z"], c.Params["R"]
	if rp < z {
		r.comment(b, "drill cycle error: R below Z")
		return
	}
	r.comment(b, c.Name+" cycle expanded to moves")
	clearZ := r.clearanceZ(rp)
	rawFeed := c.Params["F"]
	if (c.Name == "G84" || c.Name == "G74") && c.Params["S"] > 0 {
		rawFeed *= c.Params["S"]
	}
	feed := r.feedValue(rawFeed)
	for rep := 0; rep < cycleRepeatCount(c); rep++ {
		r.positionOverHole(b, x, y, rp)
		switch c.Name {
		case "G83":
			r.peck(b, z, rp, c.Params["Q"], feed, false)
		case "G73":
			r.peck(b, z, rp, c.Params["Q"], feed, true)
		default:
			r.line(b, "L Z"+r.coord(z)+" R0 F"+feed)
			if c.Name == "G82" && c.Params["P"] > 0 {
				r.writeDwell(b, c.Params["P"])
			}
		}
		r.retractFromDrill(b, c, rp, clearZ, feed)
		r.curX, r.curY, r.curZ = x, y, clearZ
	}
}

// positionOverHole lifts to R before moving XY when curZ < R.
func (r *heidenhainRenderer) positionOverHole(b *strings.Builder, x, y, rp float64) {
	if r.curZ < rp {
		r.line(b, "L Z"+r.coord(rp)+" R0 FMAX")
	}
	r.line(b, "L X"+r.coord(x)+" Y"+r.coord(y)+" R0 FMAX")
	if r.curZ > rp {
		r.line(b, "L Z"+r.coord(rp)+" R0 FMAX")
	}
}

// clearanceZ returns the post-cycle retract height from G98/G99 and current Z.
func (r *heidenhainRenderer) clearanceZ(rp float64) float64 {
	if r.drillRetract == "G98" && r.curZ >= rp {
		return r.curZ
	}
	return rp
}

// retractFromDrill leaves the hole: tapping reverses spindle + feeds out + restores spindle,
// G85 feeds out, and plain/peck/dwell cycles rapid to clearZ.
func (r *heidenhainRenderer) retractFromDrill(b *strings.Builder, c gcode.Command, rp, clearZ float64, feed string) {
	switch c.Name {
	case "G84":
		r.line(b, "M4")
		r.line(b, "L Z"+r.coord(rp)+" R0 F"+feed)
		r.line(b, "M3")
		if clearZ > rp {
			r.line(b, "L Z"+r.coord(clearZ)+" R0 FMAX")
		}
	case "G74":
		r.line(b, "M3")
		r.line(b, "L Z"+r.coord(rp)+" R0 F"+feed)
		r.line(b, "M4")
		if clearZ > rp {
			r.line(b, "L Z"+r.coord(clearZ)+" R0 FMAX")
		}
	case "G85":
		r.line(b, "L Z"+r.coord(rp)+" R0 F"+feed)
		if clearZ > rp {
			r.line(b, "L Z"+r.coord(clearZ)+" R0 FMAX")
		}
	default:
		r.line(b, "L Z"+r.coord(clearZ)+" R0 FMAX")
	}
}

// peck feeds to depth in Q increments, retracting to R (G83) or chip-break (G73) between pecks.
func (r *heidenhainRenderer) peck(b *strings.Builder, z, rp, step float64, feed string, chipBreak bool) {
	if step <= 0 {
		r.line(b, "L Z"+r.coord(z)+" R0 F"+feed)
		return
	}
	aBit := math.Max(step*0.05, 0.5)
	depth := rp
	for depth > z {
		depth -= step
		if depth < z {
			depth = z
		}
		r.line(b, "L Z"+r.coord(depth)+" R0 F"+feed)
		if depth > z {
			retract := rp
			if chipBreak {
				retract = math.Min(rp, depth+aBit)
			}
			r.line(b, "L Z"+r.coord(retract)+" R0 FMAX")
		}
	}
}

// coord formats a length as a signed Klartext coordinate at the configured precision, normalizing
// -0.000 to +0.000.
func (r *heidenhainRenderer) coord(v float64) string {
	if r.opts.Inches {
		v /= 25.4
	}
	if v == 0 {
		v = 0 // eliminate negative zero
	}
	return fmt.Sprintf("%+.*f", r.opts.Precision, v)
}

// feedValue formats a feed rate in the active unit: integer mm/min in metric, fixed-precision
// in/min under --inches (#138).
func (r *heidenhainRenderer) feedValue(f float64) string {
	if r.opts.Inches {
		return fmt.Sprintf("%.*f", r.opts.Precision, f/25.4)
	}
	return strconv.Itoa(int(math.Round(f)))
}

// track updates the current tool position from a command's X/Y/Z so the next arc's centre is
// computed from the right point.
func (r *heidenhainRenderer) track(c gcode.Command) {
	if v, ok := c.Params["X"]; ok {
		r.curX = v
	}
	if v, ok := c.Params["Y"]; ok {
		r.curY = v
	}
	if v, ok := c.Params["Z"]; ok {
		r.curZ = v
	}
}
