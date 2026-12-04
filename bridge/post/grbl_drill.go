// SPDX-License-Identifier: GPL-2.0-only

package post

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"oblikovati.org/cam/bridge/gcode"
)

// drillTranslate expands a canned drilling/boring cycle (G81/G82/G83/G73/G85) into explicit
// G0/G1 moves GRBL understands, honoring modal XY fallback, G98/G99 retract height, L repeat,
// and updating tracked tool position after expansion (#142).
func (r *grblRenderer) drillTranslate(tokens []string, c gcode.Command) string {
	var b strings.Builder
	if r.opts.OutputComments && len(tokens) > 0 {
		commented := append([]string(nil), tokens...)
		commented[0] = "(" + commented[0]
		commented[len(commented)-1] += ")"
		b.WriteString(r.lineNumber() + formatOutstring(commented) + "\n")
	}

	x, y := coordOr(c, "X", r.curX), coordOr(c, "Y", r.curY)
	z, rPlane := c.Params["Z"], c.Params["R"]
	if rPlane < z {
		b.WriteString(r.lineNumber() + "(drill cycle error: R less than Z )\n")
		return b.String()
	}

	clearZ := r.clearanceZ(rPlane)
	feed := r.drillFeed(c.Params["F"])
	repeats := cycleRepeatCount(c)

	for rep := 0; rep < repeats; rep++ {
		r.positionOverHole(&b, x, y, rPlane)
		r.emitDrillBody(&b, c, z, rPlane, clearZ, feed)
		r.curX, r.curY, r.curZ = x, y, clearZ
	}
	return b.String()
}

// positionOverHole lifts to R if below, rapids to XY, and drops to R if above.
func (r *grblRenderer) positionOverHole(b *strings.Builder, x, y, rPlane float64) {
	if r.curZ < rPlane {
		b.WriteString(r.lineNumber() + "G0 Z" + r.fixed(r.toUnit(rPlane)) + "\n")
	}
	b.WriteString(r.lineNumber() + "G0 X" + r.fixed(r.toUnit(x)) + " Y" + r.fixed(r.toUnit(y)) + "\n")
	if r.curZ > rPlane {
		b.WriteString(r.lineNumber() + "G0 Z" + r.fixed(r.toUnit(rPlane)) + "\n")
	}
}

// emitDrillBody emits the plunge, dwell/peck, and retract moves for G81/G82/G83/G73/G85.
func (r *grblRenderer) emitDrillBody(b *strings.Builder, c gcode.Command, z, rPlane, clearZ float64, feed string) {
	switch c.Name {
	case "G81", "G82":
		b.WriteString(r.lineNumber() + "G1 Z" + r.fixed(r.toUnit(z)) + feed)
		if c.Name == "G82" && c.Params["P"] > 0 {
			b.WriteString(r.lineNumber() + "G4 P" + strconv.FormatFloat(c.Params["P"], 'g', -1, 64) + "\n")
		}
		b.WriteString(r.lineNumber() + "G0 Z" + r.fixed(r.toUnit(clearZ)) + "\n")
	case "G85":
		b.WriteString(r.lineNumber() + "G1 Z" + r.fixed(r.toUnit(z)) + feed)
		b.WriteString(r.lineNumber() + "G1 Z" + r.fixed(r.toUnit(rPlane)) + feed)
		if clearZ > rPlane {
			b.WriteString(r.lineNumber() + "G0 Z" + r.fixed(r.toUnit(clearZ)) + "\n")
		}
	case "G83":
		r.peck(b, z, rPlane, clearZ, c.Params["Q"], feed, false)
	case "G73":
		r.peck(b, z, rPlane, clearZ, c.Params["Q"], feed, true)
	}
}

// cycleRepeatCount returns the canned cycle L repeat count, defaulting to 1.
func cycleRepeatCount(c gcode.Command) int {
	if n := int(math.Round(c.Params["L"])); n > 1 {
		return n
	}
	return 1
}

// tapTranslate expands a tapping canned cycle (G84 right-hand / G74 left-hand) into explicit
// moves, reconstructing per-minute feed = pitch × rpm, honoring dwell P, G98/G99, and updating
// tracked position (#142).
func (r *grblRenderer) tapTranslate(tokens []string, c gcode.Command) string {
	var b strings.Builder
	if r.opts.OutputComments && len(tokens) > 0 {
		commented := append([]string(nil), tokens...)
		commented[0] = "(" + commented[0]
		commented[len(commented)-1] += ")"
		b.WriteString(r.lineNumber() + formatOutstring(commented) + "\n")
	}
	hand := "right-hand"
	if c.Name == "G74" {
		hand = "left-hand"
	}
	if r.opts.OutputComments {
		b.WriteString(r.lineNumber() + "(soft tap " + hand + ": feed in/out, spindle reverse by tapping head )\n")
	}

	x, y := coordOr(c, "X", r.curX), coordOr(c, "Y", r.curY)
	z, rPlane := c.Params["Z"], c.Params["R"]
	if rPlane < z {
		b.WriteString(r.lineNumber() + "(tap cycle error: R less than Z )\n")
		return b.String()
	}
	clearZ := r.clearanceZ(rPlane)
	feed := r.drillFeed(c.Params["F"] * c.Params["S"])
	for rep := 0; rep < cycleRepeatCount(c); rep++ {
		r.positionOverHole(&b, x, y, rPlane)
		b.WriteString(r.lineNumber() + "G1 Z" + r.fixed(r.toUnit(z)) + feed)
		if c.Params["P"] > 0 {
			b.WriteString(r.lineNumber() + "G4 P" + strconv.FormatFloat(c.Params["P"], 'g', -1, 64) + "\n")
		}
		b.WriteString(r.lineNumber() + "G1 Z" + r.fixed(r.toUnit(rPlane)) + feed)
		if clearZ > rPlane {
			b.WriteString(r.lineNumber() + "G0 Z" + r.fixed(r.toUnit(clearZ)) + "\n")
		}
		r.curX, r.curY, r.curZ = x, y, clearZ
	}
	return b.String()
}

// peck emits G83 (full retract to R between pecks) or G73 (short chip-break retract) peck moves,
// retracting to clearZ only after final depth. Guards step <= 0 to prevent infinite loops (#142).
func (r *grblRenderer) peck(b *strings.Builder, z, rPlane, clearZ, step float64, feed string, chipBreak bool) {
	if step <= 0 {
		return
	}
	aBit := step * 0.05
	lastStopZ := rPlane
	first := true
	for {
		if !first {
			b.WriteString(r.lineNumber() + "G0 Z" + r.fixed(r.toUnit(lastStopZ+aBit)) + "\n")
		}
		first = false
		nextStopZ := lastStopZ - step
		if nextStopZ > z {
			b.WriteString(r.lineNumber() + "G1 Z" + r.fixed(r.toUnit(nextStopZ)) + feed)
			retract := rPlane
			if chipBreak {
				retract = math.Min(rPlane, nextStopZ+math.Max(aBit, 0.5))
			}
			b.WriteString(r.lineNumber() + "G0 Z" + r.fixed(r.toUnit(retract)) + "\n")
			lastStopZ = nextStopZ
			continue
		}
		b.WriteString(r.lineNumber() + "G1 Z" + r.fixed(r.toUnit(z)) + feed)
		b.WriteString(r.lineNumber() + "G0 Z" + r.fixed(r.toUnit(clearZ)) + "\n")
		return
	}
}

// clearanceZ computes the cycle's retract level from the active G98/G99 mode and the
// current tool Z.
func (r *grblRenderer) clearanceZ(rPlane float64) float64 {
	if r.drillRetract == "G98" && r.curZ >= rPlane {
		return r.curZ
	}
	return rPlane
}

// drillFeed renders the plunge feed suffix (" F..\n") at 2 decimals in the active speed
// unit (mm/min, or in/min under inches).
func (r *grblRenderer) drillFeed(f float64) string {
	if r.opts.Inches {
		f /= 25.4
	}
	return fmt.Sprintf(" F%.2f\n", f)
}
