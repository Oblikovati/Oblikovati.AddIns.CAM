// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"math"

	"oblikovati.org/cam/bridge/gcode"
)

// defaultRapidRate is the rapid (G0) traverse rate (mm/min) assumed when a tool controller does
// not specify one — only used to estimate cycle time, never emitted.
const defaultRapidRate = 3000.0

// toolChangeSeconds is the fixed time charged per operation for the tool change + spindle
// spin-up the post injects before it.
const toolChangeSeconds = 6.0

// EstimateMinutes estimates a program's cycle time (minutes) from the generated operation
// toolpaths: each move's length divided by its feed (rapids at the controller's rapid rate),
// plus a fixed tool-change allowance per operation. An estimate, not a guarantee — it ignores
// acceleration and dwell, like a quick CAM cycle-time readout.
func EstimateMinutes(results []OperationResult) float64 {
	total := 0.0
	changes := toolChangeAt(results)
	for i, r := range results {
		if changes[i] {
			total += toolChangeSeconds / 60
		}
		total += pathMinutes(r.Path, r.Controller)
	}
	return total
}

// pathMinutes sums the feed time of one operation's toolpath, expanding canned cycles, measuring
// true G2/G3 arc lengths, and scaling G95 per-revolution feeds by SpindleSpeed (#158).
func pathMinutes(path gcode.Path, tc ToolController) float64 {
	var px, py, pz float64
	have := false
	feedPerRev := false
	minutes := 0.0
	for _, c := range gcode.ExpandCannedCycles(path).Commands {
		if c.Name == "G95" {
			feedPerRev = true
		} else if c.Name == "G94" {
			feedPerRev = false
		}
		nx, ny, nz, moved := nextPosition(c, px, py, pz)
		if moved && have {
			rate := moveRate(c, tc)
			if feedPerRev && c.Name != "G0" && tc.SpindleSpeed > 0 {
				rate *= tc.SpindleSpeed
			}
			if rate > 0 {
				minutes += moveLength(c, px, py, pz, nx, ny, nz) / rate
			}
		}
		if moved {
			px, py, pz, have = nx, ny, nz, true
		}
	}
	return minutes
}

// moveLength returns the true path length (mm): helical arc length for G2/G3, Euclidean distance otherwise (#158).
func moveLength(c gcode.Command, x0, y0, z0, x1, y1, z1 float64) float64 {
	if c.Name != "G2" && c.Name != "G3" && c.Name != "G02" && c.Name != "G03" {
		return dist3(x0, y0, z0, x1, y1, z1)
	}
	iOff, hasI := c.Params["I"]
	jOff, hasJ := c.Params["J"]
	if !hasI && !hasJ {
		return dist3(x0, y0, z0, x1, y1, z1)
	}
	cx, cy := x0+iOff, y0+jOff
	r := math.Hypot(iOff, jOff)
	if r < 1e-9 {
		return dist3(x0, y0, z0, x1, y1, z1)
	}
	a0 := math.Atan2(y0-cy, x0-cx)
	a1 := math.Atan2(y1-cy, x1-cx)
	ccw := c.Name == "G3" || c.Name == "G03"
	var sweep float64
	if math.Hypot(x1-x0, y1-y0) < 1e-6 {
		sweep = 2 * math.Pi
	} else if ccw {
		sweep = a1 - a0
		for sweep <= 0 {
			sweep += 2 * math.Pi
		}
	} else {
		sweep = a0 - a1
		for sweep <= 0 {
			sweep += 2 * math.Pi
		}
	}
	return math.Hypot(r*sweep, z1-z0)
}

// moveRate returns the feed rate (mm/min) for a move: the rapid rate for G0, the move's own F
// when present, else the controller's cutting feed.
func moveRate(c gcode.Command, tc ToolController) float64 {
	if c.Name == "G0" {
		if tc.HorizRapid > 0 {
			return tc.HorizRapid
		}
		return defaultRapidRate
	}
	if f, ok := c.Params["F"]; ok && f > 0 {
		return f
	}
	if tc.HorizFeed > 0 {
		return tc.HorizFeed
	}
	return defaultRapidRate
}

// dist3 is the Euclidean distance between two points.
func dist3(x0, y0, z0, x1, y1, z1 float64) float64 {
	return math.Sqrt((x1-x0)*(x1-x0) + (y1-y0)*(y1-y0) + (z1-z0)*(z1-z0))
}
