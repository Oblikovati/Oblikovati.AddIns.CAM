// SPDX-License-Identifier: GPL-2.0-only

package bridge

import "oblikovati.org/cam/bridge/ocl"

// Surfacer drops a ball-nose cutter over a triangle mesh along parallel scan lines, returning
// the surface-following cutter-location rows. It is the seam between the engine and the 3D
// drop-cutter engine: the default implementation is OpenCAMLib (bridge/ocl), and tests inject a
// fake so the engine's mesh-gathering and toolpath assembly are testable without cgo.
type Surfacer interface {
	DropCutter(tris []ocl.Triangle, diameter, length, minZ, sampling float64, lines []ocl.ScanLine) ([][]ocl.Point3, error)
}

// SpecSurfacer is an optional extension of Surfacer supporting full CutterSpec (ball, cyl, bull,
// cone) and collinear LineCLFilter tolerance (#153).
type SpecSurfacer interface {
	DropCutterWithSpec(tris []ocl.Triangle, spec ocl.CutterSpec, minZ, sampling, filterTol float64, lines []ocl.ScanLine) ([][]ocl.Point3, error)
}

// oclSurfacer is the production Surfacer backed by the vendored OpenCAMLib drop-cutter.
type oclSurfacer struct{}

// DropCutter forwards to OpenCAMLib (or its non-cgo stub error).
func (oclSurfacer) DropCutter(tris []ocl.Triangle, diameter, length, minZ, sampling float64, lines []ocl.ScanLine) ([][]ocl.Point3, error) {
	return ocl.DropCutter(tris, diameter, length, minZ, sampling, lines)
}

// DropCutterWithSpec forwards a full CutterSpec and optional LineCLFilter tolerance to OpenCAMLib (#153).
func (oclSurfacer) DropCutterWithSpec(tris []ocl.Triangle, spec ocl.CutterSpec, minZ, sampling, filterTol float64, lines []ocl.ScanLine) ([][]ocl.Point3, error) {
	return ocl.DropCutterWithSpec(tris, spec, minZ, sampling, filterTol, lines)
}

// toolBitToCutterSpec maps a ToolBit's ShapeType and dimensions to an OpenCAMLib CutterSpec (#153).
func toolBitToCutterSpec(tb ToolBit) ocl.CutterSpec {
	length := tb.CuttingEdgeHeight
	if length <= 0 {
		length = ballCutterLength
	}
	spec := ocl.CutterSpec{Diameter: tb.Diameter, Length: length}
	switch tb.ShapeType {
	case "ballend":
		spec.Kind = ocl.CutterBall
	case "bullnose", "torus":
		spec.Kind = ocl.CutterBull
		spec.CornerRadius = tb.CornerRadius
		if spec.CornerRadius <= 0 {
			spec.CornerRadius = tb.Diameter / 4
		}
	case "vbit", "chamfer", "engraver":
		spec.Kind = ocl.CutterCone
		spec.AngleDeg = tb.TipAngle
		if spec.AngleDeg <= 0 {
			spec.AngleDeg = 90
		}
	default:
		spec.Kind = ocl.CutterCyl
	}
	return spec
}

// dropCutterWithTool dispatches to SpecSurfacer when available, or falls back to Surfacer.DropCutter.
func (e *Engine) dropCutterWithTool(tris []ocl.Triangle, tb ToolBit, minZ, sampling, filterTol float64, lines []ocl.ScanLine) ([][]ocl.Point3, error) {
	spec := toolBitToCutterSpec(tb)
	if ss, ok := e.surfacer.(SpecSurfacer); ok {
		return ss.DropCutterWithSpec(tris, spec, minZ, sampling, filterTol, lines)
	}
	return e.surfacer.DropCutter(tris, spec.Diameter, spec.Length, minZ, sampling, lines)
}

// WithSurfacer overrides the engine's drop-cutter backend (used by tests). Returns the engine
// for chaining.
func (e *Engine) WithSurfacer(s Surfacer) *Engine {
	e.surfacer = s
	return e
}
