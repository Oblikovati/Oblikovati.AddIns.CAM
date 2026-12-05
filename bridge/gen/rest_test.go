// SPDX-License-Identifier: GPL-2.0-only

package gen

import (
	"testing"

	"oblikovati.org/cam/bridge/geom2d"
)

// TestRestClearsOnlyWallBand checks rest machining cuts strictly less material than a full pocket
// of the same tool and stays inside the clearable region without recutting the interior (#148).
func TestRestClearsOnlyWallBand(t *testing.T) {
	rest, err := GenerateRest(square(20), []float64{0}, testFeeds, RestParams{ToolRadius: 1, PrevRadius: 3, StepOver: 0.5, Climb: true})
	if err != nil {
		t.Fatalf("GenerateRest: %v", err)
	}
	restRingCount := countPlunges(rest)
	pocket, err := GeneratePocket(square(20), []float64{0}, testFeeds, PocketParams{ToolRadius: 1, StepOver: 0.5, Climb: true})
	if err != nil {
		t.Fatalf("GeneratePocket: %v", err)
	}
	if restRingCount >= countPlunges(pocket) {
		t.Errorf("rest should cut fewer rings than a full pocket: rest=%d pocket=%d", restRingCount, countPlunges(pocket))
	}
	if restRingCount == 0 {
		t.Error("rest produced no rest-machining rings")
	}
	// Centre of the 20×20 square was already cleared by the R3 tool; rest must not cut there.
	centre := geom2d.Polygon{{X: 6, Y: 6}, {X: 14, Y: 6}, {X: 14, Y: 14}, {X: 6, Y: 14}}
	if cutsInside(rest, centre) > 0 {
		t.Error("rest machining must not recut the already-cleared pocket centre")
	}
}

// TestRestClearsIslandBand checks rest machining clears a narrow passage between an island and the
// outer wall that the previous larger tool could not enter (#148).
func TestRestClearsIslandBand(t *testing.T) {
	boundary := square(40)
	// Place island 4mm from the left wall (X=4..14): a R3 (⌀6) tool cannot fit in the 4mm gap,
	// whereas a R1 (⌀2) tool can enter and clear it.
	island := geom2d.Polygon{{X: 4, Y: 15}, {X: 14, Y: 15}, {X: 14, Y: 25}, {X: 4, Y: 25}}

	withIsland, err := GenerateRest(boundary, []float64{0}, testFeeds, RestParams{
		ToolRadius: 1, PrevRadius: 3, StepOver: 0.5, Climb: true,
		Islands: []geom2d.Polygon{island},
	})
	if err != nil {
		t.Fatalf("island rest: %v", err)
	}
	// The 4mm narrow channel (X=0..4, Y=13..27) must receive cutting moves.
	channel := geom2d.Polygon{{X: 0, Y: 13}, {X: 4, Y: 13}, {X: 4, Y: 27}, {X: 0, Y: 27}}
	if cutsInside(withIsland, channel) == 0 {
		t.Error("rest machining must clear the narrow gap between the island and the outer wall")
	}
}

// TestRestErrors covers the degenerate tool relationships.
func TestRestErrors(t *testing.T) {
	if _, err := GenerateRest(square(20), []float64{0}, testFeeds, RestParams{ToolRadius: 0, PrevRadius: 3}); err == nil {
		t.Error("a zero tool radius must error")
	}
	if _, err := GenerateRest(square(20), []float64{0}, testFeeds, RestParams{ToolRadius: 3, PrevRadius: 2}); err == nil {
		t.Error("a previous tool no larger than the current one must error")
	}
	if _, err := GenerateRest(square(2), []float64{0}, testFeeds, RestParams{ToolRadius: 2, PrevRadius: 5}); err == nil {
		t.Error("a tool too large to enter the region must error")
	}
}
