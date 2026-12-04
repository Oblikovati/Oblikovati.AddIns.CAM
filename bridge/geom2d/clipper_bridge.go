// SPDX-License-Identifier: GPL-2.0-only

package geom2d

import (
	"math"

	"oblikovati.org/cam/bridge/clipper"
)

// clipperScale maps millimetre coordinates into Clipper2's 64-bit integer plane (0.1 µm resolution).
const clipperScale = 10000.0

// OffsetMany offsets one or more closed polygons by dist (mm) using Clipper2 (round joins on
// outward corners, self-intersection cleanup, island merging). Returns nil when the offset
// collapses completely, or falls back to pure-Go miter offset when cgo is disabled (#145).
func OffsetMany(polys []Polygon, dist float64) []Polygon {
	if len(polys) == 0 {
		return nil
	}
	paths := polygonsToPaths(polys)
	res, err := clipper.Offset(paths, clipper.Round, clipper.ClosedPolygon, dist*clipperScale, 0, 0.05*clipperScale)
	if err == nil {
		return pathsToPolygons(res)
	}
	// Non-cgo fallback: offset each polygon individually with miter offset.
	var out []Polygon
	for _, p := range polys {
		if off, ok := miterOffset(p, dist); ok {
			out = append(out, off)
		}
	}
	return out
}

// SubtractPolygons returns subjects minus clips via Clipper2 (EvenOdd fill) (#145).
// Returns ok=false when the cgo boolean engine is unavailable.
func SubtractPolygons(subjects, clips []Polygon) ([]Polygon, bool) {
	res, err := clipper.Subtract(polygonsToPaths(subjects), polygonsToPaths(clips))
	if err != nil {
		return nil, false
	}
	return pathsToPolygons(res), true
}

// IntersectPolygons returns the overlap of subjects and clips via Clipper2 (EvenOdd fill) (#145).
func IntersectPolygons(subjects, clips []Polygon) ([]Polygon, bool) {
	res, err := clipper.Intersect(polygonsToPaths(subjects), polygonsToPaths(clips))
	if err != nil {
		return nil, false
	}
	return pathsToPolygons(res), true
}

// UnionPolygons merges closed polygons via Clipper2 (EvenOdd fill) (#145).
func UnionPolygons(subjects, clips []Polygon) ([]Polygon, bool) {
	res, err := clipper.Unite(polygonsToPaths(subjects), polygonsToPaths(clips))
	if err != nil {
		return nil, false
	}
	return pathsToPolygons(res), true
}

// polygonsToPaths scales a slice of float64 polygons into Clipper2 integer paths (preserving winding).
func polygonsToPaths(polys []Polygon) clipper.Paths {
	paths := make(clipper.Paths, 0, len(polys))
	for _, poly := range polys {
		if len(poly) < 3 {
			continue
		}
		p := make(clipper.Path, len(poly))
		for i, pt := range poly {
			p[i] = clipper.IntPoint{
				X: int64(math.Round(pt.X * clipperScale)),
				Y: int64(math.Round(pt.Y * clipperScale)),
			}
		}
		paths = append(paths, p)
	}
	return paths
}

// pathsToPolygons converts Clipper2 integer paths back to float64 polygons (mm), dropping <3-point paths.
func pathsToPolygons(paths clipper.Paths) []Polygon {
	out := make([]Polygon, 0, len(paths))
	for _, path := range paths {
		if len(path) < 3 {
			continue
		}
		poly := make(Polygon, len(path))
		for i, pt := range path {
			poly[i] = Point2{X: float64(pt.X) / clipperScale, Y: float64(pt.Y) / clipperScale}
		}
		out = append(out, poly)
	}
	return out
}
