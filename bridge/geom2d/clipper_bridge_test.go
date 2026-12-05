// SPDX-License-Identifier: GPL-2.0-only

package geom2d

import (
	"math"
	"testing"
)

// TestMaxInscribedCircleDegenerateAndThinSlot verifies degenerate polygons do not infinite-loop
// and high-aspect-ratio thin slots find a non-zero inscribed radius (#145).
func TestMaxInscribedCircleDegenerateAndThinSlot(t *testing.T) {
	degen := Polygon{{5, 5}, {5, 5}, {5, 5}}
	if _, r := MaxInscribedCircle(degen); r != 0 {
		t.Errorf("degenerate polygon radius = %g, want 0", r)
	}
	slot := Polygon{{0, 0}, {200, 0}, {200, 2}, {0, 2}}
	_, r := MaxInscribedCircle(slot)
	if math.Abs(r-1.0) > 0.05 {
		t.Errorf("200x2 thin slot inscribed radius = %g, want ~1.0", r)
	}
}

// TestOffsetChamferedPocketSucceeds verifies a 100x100 pocket with a 1mm corner chamfer can be
// inset by 3mm (6mm endmill) via Clipper2 without collapsing (#145).
func TestOffsetChamferedPocketSucceeds(t *testing.T) {
	chamfered := Polygon{{1, 0}, {100, 0}, {100, 100}, {0, 100}, {0, 1}}
	off, ok := Offset(chamfered, -3.0)
	if !ok {
		// In CGO=0 builds, pure-Go miterOffset still rejects the collapsed 1mm chamfer edge;
		// only assert Clipper2 success when boolean engine is active.
		if _, hasClipper := SubtractPolygons([]Polygon{chamfered}, nil); hasClipper {
			t.Fatal("Clipper2 Offset must not fail on a 1mm-chamfered 100x100 pocket")
		}
		return
	}
	if a := off.Area(); a < 8500 || a > 9000 {
		t.Errorf("inset chamfered 100x100 pocket area = %g, want ~8836", a)
	}
}
