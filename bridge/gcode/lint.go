// SPDX-License-Identifier: GPL-2.0-only

package gcode

import (
	"fmt"
	"math"
)

// LintRapids reports lateral rapid moves that travel below the program's clearance plane — a G0
// that changes X or Y while the tool sits under the height it retracts to. Such a move drags the
// tool through uncut stock at rapid speed, a classic cause of a broken cutter or a crash, where a
// safe program first retracts to clearance and only then rapids across.
//
// The clearance plane is inferred from the path itself: the highest Z reached by a pure-Z retract
// (a G0 lowering/raising only Z). A lateral rapid before any retract has established that plane is
// left alone — it is the program's initial positioning, made from a safe machine height.
//
// Example: a path that retracts to Z=15, rapids across, then plunges, cuts, and rapids to the next
// hole *without* retracting first yields one warning naming the offending move.
func LintRapids(path Path) []string {
	var warnings []string
	curZ := math.NaN() // current tool Z, unknown until the first motion Z appears
	clearance := math.Inf(-1)
	retractToInitial := true // RS-274 default G98
	incremental := false

	for i, c := range path.Commands {
		switch c.Name {
		case "G98":
			retractToInitial = true
			continue
		case "G99":
			retractToInitial = false
			continue
		case "G91":
			incremental = true
			continue
		case "G90":
			incremental = false
			continue
		}
		if incremental {
			continue
		}
		warnings = append(warnings, lintCommand(i, c, curZ, clearance)...)
		clearance, curZ = updateLintZ(c, curZ, clearance, retractToInitial)
	}
	return warnings
}

// lintCommand checks one rapid move for lateral traversal below clearance or diagonal rapid plunge
// below clearance (#143).
func lintCommand(i int, c Command, curZ, clearance float64) []string {
	if c.Name != "G0" && c.Name != "G00" {
		return nil
	}
	_, hasX := c.Params["X"]
	_, hasY := c.Params["Y"]
	z, hasZ := c.Params["Z"]
	if (!hasX && !hasY) || math.IsInf(clearance, -1) {
		return nil
	}
	if !math.IsNaN(curZ) && curZ < clearance-1e-9 {
		return []string{fmt.Sprintf("move %d: rapid across X/Y at Z=%g is below the clearance plane Z=%g (rapid through stock)", i, curZ, clearance)}
	}
	if hasZ && z < clearance-1e-9 {
		return []string{fmt.Sprintf("move %d: diagonal rapid plunge to Z=%g is below the clearance plane Z=%g (rapid through stock)", i, z, clearance)}
	}
	return nil
}

// updateLintZ advances clearance and curZ for motion and canned-cycle commands, ignoring non-motion
// Z parameters (such as G10) and tracking post-cycle G98/G99 retract height (#143).
func updateLintZ(c Command, curZ, clearance float64, retractToInitial bool) (float64, float64) {
	z, hasZ := c.Params["Z"]
	_, hasX := c.Params["X"]
	_, hasY := c.Params["Y"]
	switch c.Name {
	case "G0", "G00":
		if hasZ && !hasX && !hasY {
			clearance = math.Max(clearance, z)
		}
		if hasZ {
			curZ = z
		}
	case "G1", "G01", "G2", "G02", "G3", "G03":
		if hasZ {
			curZ = z
		}
	case "G81", "G82", "G83", "G73", "G84", "G74", "G85":
		rPlane, hasR := c.Params["R"]
		if !hasR {
			break
		}
		if retractToInitial && !math.IsNaN(curZ) && curZ >= rPlane {
			return clearance, curZ
		}
		curZ = rPlane
	}
	return clearance, curZ
}
