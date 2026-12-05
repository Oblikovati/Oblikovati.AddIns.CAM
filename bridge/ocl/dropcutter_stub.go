// SPDX-License-Identifier: GPL-2.0-only

//go:build !cgo

package ocl

import "fmt"

// DropCutter is the non-cgo stub.
func DropCutter(tris []Triangle, diameter, length, minZ, sampling float64, lines []ScanLine) ([][]Point3, error) {
	return DropCutterWithSpec(tris, CutterSpec{Kind: CutterBall, Diameter: diameter, Length: length}, minZ, sampling, 0, lines)
}

// DropCutterWithSpec is the non-cgo stub for multi-cutter 3D surfacing.
func DropCutterWithSpec(tris []Triangle, spec CutterSpec, minZ, sampling, filterTol float64, lines []ScanLine) ([][]Point3, error) {
	return nil, fmt.Errorf("ocl: 3D surface finishing requires the cgo build (vendored OpenCAMLib); this binary was built with CGO disabled")
}
