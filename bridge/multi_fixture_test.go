// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"strings"
	"testing"
)

// TestMultiFixtureRepeatsProgram checks that selecting two work coordinate systems posts the
// program in each — more G-code than a single fixture, and the second fixture's offset (G55) is
// present.
func TestMultiFixtureRepeatsProgram(t *testing.T) {
	base, err := NewEngine(&recordingHost{}).RunDrillingJobOnHost(0)
	if err != nil {
		t.Fatalf("single-fixture job: %v", err)
	}
	e := NewEngine(&recordingHost{})
	e.applyPanelEdit("wcs_1", "true") // G54
	e.applyPanelEdit("wcs_2", "true") // G55
	multi, err := e.RunDrillingJobOnHost(0)
	if err != nil {
		t.Fatalf("multi-fixture job: %v", err)
	}
	if multi.GCodeLines <= base.GCodeLines {
		t.Errorf("two fixtures should produce more G-code: %d vs %d lines", multi.GCodeLines, base.GCodeLines)
	}
	if !strings.Contains(multi.GCode, "G55") {
		t.Errorf("second fixture (G55) missing from the multi-fixture program:\n%s", multi.GCode)
	}
}

// TestGroupResultsByTool checks results batch only contiguous same-tool runs, preserving machining
// dependency order (#140).
func TestGroupResultsByTool(t *testing.T) {
	results := []OperationResult{
		{Controller: ToolController{ToolNumber: 1}},
		{Controller: ToolController{ToolNumber: 1}},
		{Controller: ToolController{ToolNumber: 2}},
		{Controller: ToolController{ToolNumber: 1}},
	}
	groups := groupResultsByTool(results)
	if len(groups) != 3 || len(groups[0].results) != 2 || groups[1].suffix != "T2" || groups[2].suffix != "T1_2" {
		t.Errorf("contiguous tool grouping = %+v", groups)
	}
}

// TestMultiFixtureSingleProgramNoMidFileEnd verifies non-split multi-fixture output emits one
// program with a single M2/M30/END PGM footer and inline G55 switch (#140).
func TestMultiFixtureSingleProgramNoMidFileEnd(t *testing.T) {
	for _, tc := range []struct {
		dialect string
		endTok  string
		wcsTok  string
	}{
		{"linuxcnc", "\nM2\n", "G55"},
		{"fanuc", "M30\n", "G55"},
		{"haas", "M30\n", "G55"},
		{"grbl", "\nM2\n", "G55"},
		{"heidenhain", "END PGM", "Q339=+2"},
	} {
		e := NewEngine(&recordingHost{}).SetPost(tc.dialect)
		e.applyPanelEdit("wcs_1", "true")
		e.applyPanelEdit("wcs_2", "true")
		res, err := e.RunDrillingJobOnHost(0)
		if err != nil {
			t.Fatalf("%s multi-fixture: %v", tc.dialect, err)
		}
		if got := strings.Count(res.GCode, tc.endTok); got != 1 {
			t.Errorf("%s non-split multi-fixture emitted %d %q footers, want 1:\n%s", tc.dialect, got, tc.endTok, res.GCode)
		}
		if !strings.Contains(res.GCode, tc.wcsTok) {
			t.Errorf("%s multi-fixture missing %q:\n%s", tc.dialect, tc.wcsTok, res.GCode)
		}
	}
}

// TestSplitOutputProducesFilePerFixture checks split output records one program unit per fixture,
// named by its work coordinate system.
func TestSplitOutputProducesFilePerFixture(t *testing.T) {
	e := NewEngine(&recordingHost{})
	e.applyPanelEdit("wcs_1", "true") // G54
	e.applyPanelEdit("wcs_2", "true") // G55
	e.applyPanelEdit("split_output", "true")
	if _, err := e.RunDrillingJobOnHost(0); err != nil {
		t.Fatalf("job: %v", err)
	}
	if len(e.lastPrograms) != 2 {
		t.Fatalf("split should record 2 programs, got %d", len(e.lastPrograms))
	}
	if e.lastPrograms[0].Suffix != "G54" || e.lastPrograms[1].Suffix != "G55" {
		t.Errorf("suffixes = %q, %q", e.lastPrograms[0].Suffix, e.lastPrograms[1].Suffix)
	}
}

// TestNoSplitWhenOff checks split units are not recorded with split output off.
func TestNoSplitWhenOff(t *testing.T) {
	e := NewEngine(&recordingHost{})
	e.applyPanelEdit("wcs_1", "true")
	e.applyPanelEdit("wcs_2", "true") // multiple fixtures, but split is off
	if _, err := e.RunDrillingJobOnHost(0); err != nil {
		t.Fatalf("job: %v", err)
	}
	if e.lastPrograms != nil {
		t.Errorf("no split units expected with split off, got %d", len(e.lastPrograms))
	}
}
