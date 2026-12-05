// SPDX-License-Identifier: GPL-2.0-only

//go:build cgo

package ocl

/*
// cgo links the C++ standard library automatically because this package contains C++ (.cpp)
// sources, so LDFLAGS need not name it (which would be libstdc++ on Linux/MinGW but libc++ on
// macOS) — keeping the build portable across the CI matrix.
// -DNDEBUG compiles out OpenCAMLib's internal assert()s: a bad input (e.g. a degenerate
// triangle) must degrade gracefully, never abort() the whole host process. cassert is still
// force-included so the (now no-op) assert macro is declared.
#cgo CXXFLAGS: -std=c++14 -O2 -DNDEBUG -include cassert -I${SRCDIR}/shim
#include <stdlib.h>
#include "wrapper.h"
*/
import "C"

import (
	"fmt"
	"unsafe"
)

// DropCutter drops a ball-nose cutter along the given XY scan lines over the triangle mesh.
func DropCutter(tris []Triangle, diameter, length, minZ, sampling float64, lines []ScanLine) ([][]Point3, error) {
	return DropCutterWithSpec(tris, CutterSpec{Kind: CutterBall, Diameter: diameter, Length: length}, minZ, sampling, 0, lines)
}

// DropCutterWithSpec drops the specified cutter (ball, cylindrical, bull-nose, or cone) along
// the XY scan lines over the triangle mesh, optionally reducing colinear points via LineCLFilter
// when filterTol > 0 (#152, #153).
func DropCutterWithSpec(tris []Triangle, spec CutterSpec, minZ, sampling, filterTol float64, lines []ScanLine) ([][]Point3, error) {
	if len(tris) == 0 {
		return nil, fmt.Errorf("ocl: empty mesh (no triangles)")
	}
	if len(lines) == 0 {
		return nil, fmt.Errorf("ocl: no scan lines to drop")
	}
	if spec.Diameter <= 0 || sampling <= 0 {
		return nil, fmt.Errorf("ocl: diameter %g and sampling %g must be positive", spec.Diameter, sampling)
	}
	flatT := flattenTriangles(tris)
	flatS := flattenLines(lines)

	var outXYZ *C.double
	var outCounts *C.int
	n := C.obk_ocl_drop_lines_cutter(
		(*C.double)(&flatT[0]), C.int(len(tris)),
		C.int(spec.Kind), C.double(spec.Diameter), C.double(spec.CornerRadius), C.double(spec.AngleDeg), C.double(spec.Length),
		C.double(minZ), C.double(sampling), C.double(filterTol),
		(*C.double)(&flatS[0]), C.int(len(lines)),
		&outXYZ, &outCounts)
	if n < 0 {
		return nil, fmt.Errorf("ocl: drop-cutter failed for %d triangles / %d scan lines", len(tris), len(lines))
	}
	defer C.obk_ocl_free_d(outXYZ)
	defer C.obk_ocl_free_i(outCounts)
	return groupRows(outXYZ, outCounts, int(n), len(lines)), nil
}

// flattenTriangles packs triangles into the 9-doubles-per-triangle layout the C side expects.
func flattenTriangles(tris []Triangle) []C.double {
	flat := make([]C.double, len(tris)*9)
	for i, t := range tris {
		base := i * 9
		for k := 0; k < 3; k++ {
			flat[base+k] = C.double(t.A[k])
			flat[base+3+k] = C.double(t.B[k])
			flat[base+6+k] = C.double(t.C[k])
		}
	}
	return flat
}

// flattenLines packs scan lines into the 4-doubles-per-line layout the C side expects.
func flattenLines(lines []ScanLine) []C.double {
	flat := make([]C.double, len(lines)*4)
	for i, l := range lines {
		flat[i*4], flat[i*4+1], flat[i*4+2], flat[i*4+3] = C.double(l.X0), C.double(l.Y0), C.double(l.X1), C.double(l.Y1)
	}
	return flat
}

// groupRows slices the flat xyz output into per-scan-line point rows using the counts array.
func groupRows(outXYZ *C.double, outCounts *C.int, total, nlines int) [][]Point3 {
	xyz := unsafe.Slice((*float64)(unsafe.Pointer(outXYZ)), total*3)
	counts := unsafe.Slice((*int32)(unsafe.Pointer(outCounts)), nlines)
	rows := make([][]Point3, nlines)
	idx := 0
	for i := 0; i < nlines; i++ {
		c := int(counts[i])
		row := make([]Point3, c)
		for j := 0; j < c; j++ {
			row[j] = Point3{X: xyz[idx*3], Y: xyz[idx*3+1], Z: xyz[idx*3+2]}
			idx++
		}
		rows[i] = row
	}
	return rows
}
