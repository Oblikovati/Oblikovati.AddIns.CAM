// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"math"

	"oblikovati.org/cam/bridge/gcode"
)

// PreviewLines is one indexed line list for a toolpath overlay: flat xyz coordinates (cm)
// and index pairs.
type PreviewLines struct {
	Coords  []float64
	Indices []int
}

// ClassifiedToolpath buckets a CNC path into semantic move classes for theme-aware rendering.
type ClassifiedToolpath struct {
	Feed    PreviewLines
	Lead    PreviewLines
	Retract PreviewLines
	Rapid   PreviewLines
}

// ToolpathPreview splits a toolpath into rapid (G0) and cutting (G1/G2/G3) line segments
// converted from millimetres to host centimetres.
//
//	rapids, cuts := bridge.ToolpathPreview(path)
func ToolpathPreview(path gcode.Path) (rapids, cuts PreviewLines) {
	var px, py, pz float64
	have := false
	for _, c := range path.Commands {
		nx, ny, nz, moved := nextPosition(c, px, py, pz)
		if moved && have {
			appendPreviewSegment(&rapids, &cuts, c.Name, px, py, pz, nx, ny, nz)
		}
		if moved {
			px, py, pz, have = nx, ny, nz, true
		}
	}
	return rapids, cuts
}

func appendPreviewSegment(rapids, cuts *PreviewLines, name string, x0, y0, z0, x1, y1, z1 float64) {
	if name == "G0" || name == "G00" {
		addSegment(rapids, x0, y0, z0, x1, y1, z1)
	} else if isCut(name) {
		addSegment(cuts, x0, y0, z0, x1, y1, z1)
	}
}

// ClassifyToolpath expands canned cycles and classifies every motion move into Feed, Lead,
// Retract, or Rapid line lists in host centimetres.
//
//	classified := bridge.ClassifyToolpath(path)
func ClassifyToolpath(path gcode.Path) ClassifiedToolpath {
	var out ClassifiedToolpath
	var px, py, pz float64
	have := false
	for _, c := range gcode.ExpandCannedCycles(path).Commands {
		nx, ny, nz, moved := nextPosition(c, px, py, pz)
		if moved && have {
			bucket := selectMoveBucket(&out, c.Name, px, py, pz, nx, ny, nz)
			if bucket != nil {
				addSegment(bucket, px, py, pz, nx, ny, nz)
			}
		}
		if moved {
			px, py, pz, have = nx, ny, nz, true
		}
	}
	return out
}

func selectMoveBucket(out *ClassifiedToolpath, name string, x0, y0, z0, x1, y1, z1 float64) *PreviewLines {
	sameXY := math.Abs(x1-x0) <= 1e-9 && math.Abs(y1-y0) <= 1e-9
	if sameXY && z1 > z0+1e-9 && (name == "G0" || name == "G00" || isCutOrProbe(name)) {
		return &out.Retract
	}
	if name == "G0" || name == "G00" {
		return &out.Rapid
	}
	if !isCutOrProbe(name) {
		return nil
	}
	if z1 < z0-1e-9 && (sameXY || isArcMove(name)) {
		return &out.Lead
	}
	return &out.Feed
}

func nextPosition(c gcode.Command, px, py, pz float64) (x, y, z float64, moved bool) {
	x, y, z = px, py, pz
	if v, ok := c.Params["X"]; ok {
		x, moved = v, true
	}
	if v, ok := c.Params["Y"]; ok {
		y, moved = v, true
	}
	if v, ok := c.Params["Z"]; ok {
		z, moved = v, true
	}
	return x, y, z, moved
}

func isCut(name string) bool {
	return name == "G1" || name == "G2" || name == "G3" || name == "G01" || name == "G02" || name == "G03"
}

func isArcMove(name string) bool {
	return name == "G2" || name == "G3" || name == "G02" || name == "G03"
}

func isCutOrProbe(name string) bool {
	return isCut(name) || name == "G38.2" || name == "G38.3" || name == "G38.4" || name == "G38.5"
}

func addSegment(lines *PreviewLines, x0, y0, z0, x1, y1, z1 float64) {
	base := len(lines.Coords) / 3
	lines.Coords = append(lines.Coords,
		x0/cmToMM, y0/cmToMM, z0/cmToMM,
		x1/cmToMM, y1/cmToMM, z1/cmToMM,
	)
	lines.Indices = append(lines.Indices, base, base+1)
}
