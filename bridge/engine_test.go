// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"strings"
	"testing"

	"oblikovati.org/api/wire"
)

// TestEngineRunDrillingJob runs the full host flow and checks the queries issued, the hole
// count, and that the toolpath overlay was pushed.
func TestEngineRunDrillingJob(t *testing.T) {
	h := &recordingHost{}
	res, err := NewEngine(h).RunDrillingJobOnHost(0)
	if err != nil {
		t.Fatalf("RunDrillingJobOnHost: %v", err)
	}
	if res.HoleCount != 2 {
		t.Errorf("hole count = %d, want 2", res.HoleCount)
	}
	if res.GCodeLines == 0 || !strings.Contains(res.GCode, "G81") {
		t.Errorf("G-code looks empty / has no cycle:\n%s", res.GCode)
	}
	for _, m := range []string{wire.MethodModelReferenceKeys, wire.MethodBodyRangeBox, wire.MethodClientGraphicsSet} {
		if !h.called(m) {
			t.Errorf("expected host method %q to be called; got %v", m, h.methods)
		}
	}
}

// TestEngineGRBLPost confirms the post selection flows through to GRBL output (cycles
// translated to G0/G1, no G81 left).
func TestEngineGRBLPost(t *testing.T) {
	res, err := NewEngine(&recordingHost{}).SetPost("grbl").RunDrillingJobOnHost(0)
	if err != nil {
		t.Fatalf("RunDrillingJobOnHost: %v", err)
	}
	for _, line := range strings.Split(res.GCode, "\n") {
		if strings.HasPrefix(line, "G81") {
			t.Errorf("GRBL output left an active G81 cycle line %q:\n%s", line, res.GCode)
		}
	}
	if !strings.Contains(res.GCode, "G1 Z0.000 F100.00") {
		t.Errorf("GRBL output missing translated plunge:\n%s", res.GCode)
	}
}

// TestEngineRunProfileJob runs the contour flow: sections the body, posts a profile, and
// overlays the contour.
func TestEngineRunProfileJob(t *testing.T) {
	h := &recordingHost{}
	res, err := NewEngine(h).RunProfileJobOnHost(0)
	if err != nil {
		t.Fatalf("RunProfileJobOnHost: %v", err)
	}
	if !strings.Contains(res.Summary, "profiled") || !strings.Contains(res.GCode, "G1 ") {
		t.Errorf("profile job summary/gcode unexpected: %q\n%s", res.Summary, res.GCode)
	}
	for _, m := range []string{wire.MethodBrepSectionWithPlane, wire.MethodClientGraphicsSet} {
		if !h.called(m) {
			t.Errorf("expected host method %q; got %v", m, h.methods)
		}
	}
}

// TestEngineRunPocketJob runs the area-clearing flow and checks several ring passes.
func TestEngineRunPocketJob(t *testing.T) {
	res, err := NewEngine(&recordingHost{}).SetPost("grbl").RunPocketJobOnHost(0)
	if err != nil {
		t.Fatalf("RunPocketJobOnHost: %v", err)
	}
	if !strings.Contains(res.Summary, "pocketed") {
		t.Errorf("summary = %q, want it to mention pocketed", res.Summary)
	}
	if plunges := strings.Count(res.GCode, "G1 Z"); plunges < 2 {
		t.Errorf("pocket should clear with multiple rings, got %d plunge moves", plunges)
	}
}

// TestEngineRunAdaptiveJob runs the high-speed clearing flow and checks it stays down.
func TestEngineRunAdaptiveJob(t *testing.T) {
	res, err := NewEngine(&recordingHost{}).SetPost("grbl").RunAdaptiveJobOnHost(0)
	if err != nil {
		t.Fatalf("RunAdaptiveJobOnHost: %v", err)
	}
	if !strings.Contains(res.Summary, "adaptively cleared") {
		t.Errorf("summary = %q, want it to mention adaptively cleared", res.Summary)
	}
	if cuts := strings.Count(res.GCode, "G1 X"); cuts < 10 {
		t.Errorf("adaptive should lay down many low-engagement passes, got %d cut moves", cuts)
	}
	pocket, err := NewEngine(&recordingHost{}).SetPost("grbl").RunPocketJobOnHost(0)
	if err != nil {
		t.Fatalf("RunPocketJobOnHost: %v", err)
	}
	if a, p := strings.Count(res.GCode, "G1 Z"), strings.Count(pocket.GCode, "G1 Z"); a >= p {
		t.Errorf("adaptive should stay down (fewer plunges) vs pocket: adaptive=%d pocket=%d", a, p)
	}
}

// TestEngineRunRestJob runs the rest-machining flow and checks it clears fewer rings than full pocket.
func TestEngineRunRestJob(t *testing.T) {
	res, err := NewEngine(&recordingHost{}).SetPost("grbl").RunRestJobOnHost(0)
	if err != nil {
		t.Fatalf("RunRestJobOnHost: %v", err)
	}
	if !strings.Contains(res.Summary, "rest-cleared") {
		t.Errorf("summary = %q, want it to mention rest-cleared", res.Summary)
	}
	pocket, err := NewEngine(&recordingHost{}).SetPost("grbl").RunPocketJobOnHost(0)
	if err != nil {
		t.Fatalf("RunPocketJobOnHost: %v", err)
	}
	if r, p := strings.Count(res.GCode, "G1 Z"), strings.Count(pocket.GCode, "G1 Z"); r >= p {
		t.Errorf("rest should cut fewer rings than the full pocket: rest=%d pocket=%d", r, p)
	}
}

// TestEngineRunThreadMillJob runs the thread-milling flow and checks helical arcs.
func TestEngineRunThreadMillJob(t *testing.T) {
	res, err := NewEngine(&recordingHost{}).SetPost("grbl").RunThreadMillJobOnHost(0)
	if err != nil {
		t.Fatalf("RunThreadMillJobOnHost: %v", err)
	}
	if !strings.Contains(res.Summary, "thread-milled") {
		t.Errorf("summary = %q, want it to mention thread-milled", res.Summary)
	}
	if arcs := strings.Count(res.GCode, "G3") + strings.Count(res.GCode, "G2"); arcs == 0 {
		t.Error("thread milling should emit helical arc moves")
	}
}

// TestEngineRunChamferJob runs the chamfer flow and checks it bevels the outline.
func TestEngineRunChamferJob(t *testing.T) {
	res, err := NewEngine(&recordingHost{}).SetPost("grbl").RunChamferJobOnHost(0)
	if err != nil {
		t.Fatalf("RunChamferJobOnHost: %v", err)
	}
	if !strings.Contains(res.Summary, "chamfered") {
		t.Errorf("summary = %q, want it to mention chamfered", res.Summary)
	}
	if !strings.Contains(res.GCode, "G1") {
		t.Error("chamfer should emit a cutting pass")
	}
}

// TestEngineRunTrochoidalJob runs the trochoidal flow and checks it mills with arc loops.
func TestEngineRunTrochoidalJob(t *testing.T) {
	res, err := NewEngine(&recordingHost{}).SetPost("grbl").RunTrochoidalJobOnHost(0)
	if err != nil {
		t.Fatalf("RunTrochoidalJobOnHost: %v", err)
	}
	if !strings.Contains(res.Summary, "trochoidally milled") {
		t.Errorf("summary = %q, want it to mention trochoidally milled", res.Summary)
	}
	if arcs := strings.Count(res.GCode, "G2") + strings.Count(res.GCode, "G3"); arcs < 10 {
		t.Errorf("trochoidal should emit many loop arcs, got %d", arcs)
	}
}

// TestEngineRunSlotJob runs the slot flow and checks it cuts the centred channel.
func TestEngineRunSlotJob(t *testing.T) {
	res, err := NewEngine(&recordingHost{}).SetPost("grbl").RunSlotJobOnHost(0)
	if err != nil {
		t.Fatalf("RunSlotJobOnHost: %v", err)
	}
	if !strings.Contains(res.Summary, "slotted") {
		t.Errorf("summary = %q, want it to mention slotted", res.Summary)
	}
	if !strings.Contains(res.GCode, "G1") {
		t.Error("slot should emit cutting passes")
	}
}

// TestEngineRunBoreProbeJob runs the bore-centre probing flow and checks four G38.2 touches per hole.
func TestEngineRunBoreProbeJob(t *testing.T) {
	res, err := NewEngine(&recordingHost{}).SetPost("grbl").RunBoreProbeJobOnHost(0)
	if err != nil {
		t.Fatalf("RunBoreProbeJobOnHost: %v", err)
	}
	if !strings.Contains(res.Summary, "bore-probed") {
		t.Errorf("summary = %q, want it to mention bore-probed", res.Summary)
	}
	if probes := strings.Count(res.GCode, "G38.2"); probes == 0 || probes%4 != 0 {
		t.Errorf("bore probing should emit four G38.2 moves per hole, got %d", probes)
	}
}

// TestEngineRunToolProbeJob runs the tool-length probing flow and checks G38.2 + G10 L1.
func TestEngineRunToolProbeJob(t *testing.T) {
	res, err := NewEngine(&recordingHost{}).SetPost("grbl").RunToolLengthProbeJobOnHost(0)
	if err != nil {
		t.Fatalf("RunToolLengthProbeJobOnHost: %v", err)
	}
	if !strings.Contains(res.Summary, "tool length") {
		t.Errorf("summary = %q, want it to mention the tool length", res.Summary)
	}
	if probes := strings.Count(res.GCode, "G38.2"); probes != 1 {
		t.Errorf("tool-length probing should emit one G38.2, got %d", probes)
	}
	if !strings.Contains(res.GCode, "G10") || !strings.Contains(res.GCode, "L1") {
		t.Errorf("tool-length probing should set a G10 L1 offset:\n%s", res.GCode)
	}
}

// TestEngineRunBossProbeJob runs the boss-centre probing flow and checks four inward G38.2 touches.
func TestEngineRunBossProbeJob(t *testing.T) {
	res, err := NewEngine(&recordingHost{}).SetPost("grbl").RunBossProbeJobOnHost(0)
	if err != nil {
		t.Fatalf("RunBossProbeJobOnHost: %v", err)
	}
	if !strings.Contains(res.Summary, "boss-probed") {
		t.Errorf("summary = %q, want it to mention boss-probed", res.Summary)
	}
	if probes := strings.Count(res.GCode, "G38.2"); probes != 4 {
		t.Errorf("boss probing should emit four G38.2 moves, got %d", probes)
	}
	if strings.Contains(res.GCode, "G10") {
		t.Errorf("boss probing should not set a work offset:\n%s", res.GCode)
	}
}

// TestEngineRunProbeJob runs the probing flow and checks three G38.2 touches and G10s.
func TestEngineRunProbeJob(t *testing.T) {
	res, err := NewEngine(&recordingHost{}).SetPost("grbl").RunProbeJobOnHost(0)
	if err != nil {
		t.Fatalf("RunProbeJobOnHost: %v", err)
	}
	if !strings.Contains(res.Summary, "probed") {
		t.Errorf("summary = %q, want it to mention probed", res.Summary)
	}
	if probes := strings.Count(res.GCode, "G38.2"); probes != 3 {
		t.Errorf("probe job should emit 3 G38.2 moves, got %d", probes)
	}
	if sets := strings.Count(res.GCode, "G10"); sets != 3 {
		t.Errorf("corner probe should set the work offset on all three axes, got %d G10s", sets)
	}
}

// TestEngineRunCounterboreJob runs the counterbore flow and checks helical arcs.
func TestEngineRunCounterboreJob(t *testing.T) {
	res, err := NewEngine(&recordingHost{}).SetPost("grbl").RunCounterboreJobOnHost(0)
	if err != nil {
		t.Fatalf("RunCounterboreJobOnHost: %v", err)
	}
	if !strings.Contains(res.Summary, "counterbored") {
		t.Errorf("summary = %q, want it to mention counterbored", res.Summary)
	}
	if arcs := strings.Count(res.GCode, "G2") + strings.Count(res.GCode, "G3"); arcs == 0 {
		t.Error("counterbore should emit helical arc moves")
	}
}

// TestEngineRunTappingJobISO runs the tapping flow on Fanuc (ISO rigid tapping: M29 + G84/G80/G95/G94)
// and LinuxCNC (G33.1 K<pitch> rigid tapping) (#141).
func TestEngineRunTappingJobISO(t *testing.T) {
	res, err := NewEngine(&recordingHost{}).SetPost("fanuc").RunTappingJobOnHost(0)
	if err != nil {
		t.Fatalf("RunTappingJobOnHost(fanuc): %v", err)
	}
	if !strings.Contains(res.Summary, "tapped") {
		t.Errorf("summary = %q, want it to mention tapped", res.Summary)
	}
	for _, want := range []string{"M29 S", "G84", "G80", "G95", "G94"} {
		if !strings.Contains(res.GCode, want) {
			t.Errorf("Fanuc rigid tapping should contain %q:\n%s", want, res.GCode)
		}
	}

	lnc, err := NewEngine(&recordingHost{}).SetPost("linuxcnc").RunTappingJobOnHost(0)
	if err != nil {
		t.Fatalf("RunTappingJobOnHost(linuxcnc): %v", err)
	}
	if !strings.Contains(lnc.GCode, "G33.1") || strings.Contains(lnc.GCode, "G84") {
		t.Errorf("LinuxCNC rigid tapping should emit G33.1 (not G84):\n%s", lnc.GCode)
	}
}

// TestEngineRunTappingJobGRBL checks GRBL expands tapping into explicit G1 Z feed moves.
func TestEngineRunTappingJobGRBL(t *testing.T) {
	res, err := NewEngine(&recordingHost{}).SetPost("grbl").RunTappingJobOnHost(0)
	if err != nil {
		t.Fatalf("RunTappingJobOnHost: %v", err)
	}
	for _, line := range strings.Split(res.GCode, "\n") {
		code := strings.TrimSpace(line)
		if strings.HasPrefix(code, "G84") || strings.HasPrefix(code, "G74") {
			t.Errorf("GRBL has no rigid tapping; cycle must be expanded: %q", line)
		}
		if strings.HasPrefix(code, "G95") || strings.HasPrefix(code, "G94") {
			t.Errorf("GRBL cannot run feed-per-rev mode: %q", line)
		}
	}
	if !strings.Contains(res.GCode, "soft tap") {
		t.Error("the GRBL expansion should flag the soft tap in a comment")
	}
	if !strings.Contains(res.GCode, "G1 Z") {
		t.Error("the GRBL tap expansion should feed in and out with G1 Z moves")
	}
}

// TestEngineRunCountersinkJob runs the countersink flow and checks it cuts a conical recess.
func TestEngineRunCountersinkJob(t *testing.T) {
	res, err := NewEngine(&recordingHost{}).SetPost("grbl").RunCountersinkJobOnHost(0)
	if err != nil {
		t.Fatalf("RunCountersinkJobOnHost: %v", err)
	}
	if !strings.Contains(res.Summary, "countersank") {
		t.Errorf("summary = %q, want it to mention countersank", res.Summary)
	}
	if !strings.Contains(res.GCode, "G1") {
		t.Error("countersink should emit a cutting spiral")
	}
}
