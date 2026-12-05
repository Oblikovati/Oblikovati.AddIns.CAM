// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"
	"time"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
	"oblikovati.org/cam/bridge/gcode"
)

const (
	// SimPanelID is the single Bottom Dock Toolpath Simulator window identifier.
	SimPanelID = "com.oblikovati.cam.sim.panel"

	// SimulatorTitle is the caption of the Bottom Dock Toolpath Simulator.
	SimulatorTitle = "Toolpath Simulator"

	// SimulatorPreferredHeight is the compact logical height (px) of the Bottom Dock Simulator.
	SimulatorPreferredHeight = 110

	SimFeedDoneID  = "com.oblikovati.cam.sim.feed.done"
	SimRapidDoneID = "com.oblikovati.cam.sim.rapid.done"
	SimFeedTodoID  = "com.oblikovati.cam.sim.feed.todo"
	SimRapidTodoID = "com.oblikovati.cam.sim.rapid.todo"
	SimToolID      = "com.oblikovati.cam.sim.tool"
	SimStockID     = "com.oblikovati.cam.sim.stock"
)

type pathOverlay struct {
	id       string
	feed     bool
	done     bool
	role     types.OverlayColorRole
	color    []float32
	lineType types.GraphicsLineType
}

var pathOverlays = []pathOverlay{
	{SimFeedDoneID, true, true, types.OverlayRoleToolpathFeed, feedFallbackColor(1.0), types.GraphicsLineContinuous},
	{SimRapidDoneID, false, true, types.OverlayRoleToolpathRapid, rapidFallbackColor(1.0), types.GraphicsLineDashed},
	{SimFeedTodoID, true, false, types.OverlayRoleToolpathFeed, feedFallbackColor(0.35), types.GraphicsLineContinuous},
	{SimRapidTodoID, false, false, types.OverlayRoleToolpathRapid, rapidFallbackColor(0.35), types.GraphicsLineDashed},
}

func pathOverlayIDs() []string {
	ids := make([]string, len(pathOverlays))
	for i, o := range pathOverlays {
		ids[i] = o.id
	}
	return ids
}

const simTickInterval = 40 * time.Millisecond

func (e *Engine) simulateAction() (*JobResult, error) {
	if !e.prepareSim() {
		return nil, fmt.Errorf("no toolpath to simulate — generate and post a job first")
	}
	n, material, res := e.resetSimPlaybackState()
	e.syncBodyVisibility(material)
	e.drawSimFrame()
	if _, err := e.showSimPanel(); err != nil {
		return nil, err
	}
	return &JobResult{Summary: simSummary(n, material, res)}, nil
}

func (e *Engine) resetSimPlaybackState() (int, bool, float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.simRunning = false
	if e.simSpeed == 0 {
		e.simSpeed = speedValue("Normal")
	}
	e.simGen++
	return len(e.simPath), e.simMaterial, e.voxelRes
}

func simSummary(moves int, material bool, res float64) string {
	if material {
		return fmt.Sprintf("CAM: simulating %d moves (Material, %.2f mm voxels).", moves, res)
	}
	return fmt.Sprintf("CAM: simulating %d moves (Path).", moves)
}

func (e *Engine) prepareSim() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.buildMaterialSim() {
		e.simMaterial = true
		return true
	}
	e.simMaterial, e.voxel = false, nil
	e.simPath, e.simFeed = motionWithKinds(e.lastGCode)
	e.simIdx = 0
	return len(e.simPath) >= 2
}

func (e *Engine) simPlayPauseAction() (*JobResult, error) {
	e.mu.Lock()
	e.simRunning = !e.simRunning
	if e.simRunning && e.simIdx >= len(e.simPath)-1 {
		e.simIdx = 0
	}
	running, gen := e.simRunning, e.simGen
	e.mu.Unlock()
	if running {
		go e.simTick(gen)
	}
	e.drawSimFrame()
	_, _ = e.showSimPanel()
	return &JobResult{Summary: "CAM: simulator " + playWord(running) + "."}, nil
}

func (e *Engine) simStepAction() (*JobResult, error) {
	e.mu.Lock()
	e.simRunning = false
	if e.simIdx < len(e.simPath)-1 {
		e.simIdx++
	}
	e.mu.Unlock()
	e.drawSimFrame()
	_, _ = e.showSimPanel()
	return &JobResult{Summary: "CAM: stepped."}, nil
}

func (e *Engine) simResetAction() (*JobResult, error) {
	e.mu.Lock()
	e.simRunning, e.simIdx = false, 0
	e.mu.Unlock()
	e.drawSimFrame()
	_, _ = e.showSimPanel()
	return &JobResult{Summary: "CAM: simulator reset."}, nil
}

func (e *Engine) closeSimAction() (*JobResult, error) {
	e.mu.Lock()
	e.simRunning = false
	e.simGen++
	e.voxel = nil
	e.mu.Unlock()
	e.restoreModelBodies()
	for _, id := range append(pathOverlayIDs(), SimStockID, SimToolID) {
		_ = e.api.Graphics().Delete(id)
	}
	if _, err := e.api.DockableWindows().SetVisible(SimPanelID, false); err != nil {
		return nil, err
	}
	return &JobResult{Summary: "CAM: simulator closed."}, nil
}

// Shutdown stops any active simulator playback goroutine when the add-in deactivates (#157).
func (e *Engine) Shutdown() {
	e.mu.Lock()
	e.simRunning = false
	e.simGen++
	e.mu.Unlock()
}

func (e *Engine) simTick(gen int) {
	ticker := time.NewTicker(simTickInterval)
	defer ticker.Stop()
	for range ticker.C {
		active, done := e.advanceSimTickLocked(gen)
		if !active {
			return
		}
		e.drawSimFrame()
		if done {
			_, _ = e.showSimPanel()
			return
		}
	}
}

func (e *Engine) advanceSimTickLocked(gen int) (active, done bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.simGen != gen || !e.simRunning {
		return false, false
	}
	e.simIdx += e.simSpeed
	done = e.simIdx >= len(e.simPath)-1
	if done {
		e.simIdx, e.simRunning = len(e.simPath)-1, false
	}
	return true, done
}

func (e *Engine) drawSimFrame() {
	e.mu.Lock()
	material := e.simMaterial
	e.mu.Unlock()
	if material {
		e.drawVoxelFrame()
		return
	}
	e.drawPathFrame()
}

func (e *Engine) drawPathFrame() {
	e.mu.Lock()
	idx, path, feed := e.simIdx, e.simPath, e.simFeed
	e.mu.Unlock()
	if len(path) < 2 {
		return
	}
	for _, o := range pathOverlays {
		e.drawPathOverlay(o, path, feed, idx)
	}
	e.drawToolMarker(path[idx])
}

func (e *Engine) drawPathOverlay(o pathOverlay, path []gcode.Vector3, feed []bool, idx int) {
	coords, indices := segmentLines(path, func(i int) bool {
		return segmentIsFeed(feed, i) == o.feed && (i < idx) == o.done
	})
	if len(indices) == 0 {
		_ = e.api.Graphics().Delete(o.id)
		return
	}
	_ = e.setRoleLines(o.id, coords, indices, o.role, o.color, o.lineType, true)
}

func segmentIsFeed(feed []bool, i int) bool {
	return i+1 < len(feed) && feed[i+1]
}

func (e *Engine) drawToolMarker(p gcode.Vector3) {
	tool := []float64{p.X / cmToMM, p.Y / cmToMM, p.Z / cmToMM}
	_, _ = e.api.Graphics().AddPoints(SimToolID, tool, types.GraphicsPointSquare, rapidFallbackColor(1))
}

func (e *Engine) showSimPanel() (wire.OKResult, error) {
	return e.registerSimulator(true)
}

// registerSimulator declares or updates the Bottom Dock Toolpath Simulator window.
func (e *Engine) registerSimulator(visible bool) (wire.OKResult, error) {
	progressText, frac, running, material, speed := e.simulatorPanelSnapshot()
	return e.api.DockableWindows().Set(wire.DockableWindowSpec{
		ID:        SimPanelID,
		Title:     SimulatorTitle,
		IconSVG:   iconSVG("cmd-cam-simulate-32"),
		Dock:      types.DockBottom,
		Visible:   visible,
		Placement: simulatorPlacement(),
		Controls: []wire.PanelControlSpec{
			{Kind: types.PanelProgressBar, ID: "sim_bar", Text: progressText, Progress: frac},
			client.PanelLabel("sim_progress", progressText),
			simulatorControlStrip(running, material, speed),
		},
	})
}

func simulatorPlacement() *wire.DockPlacementSpec {
	return &wire.DockPlacementSpec{
		Slot:            types.DockBottom,
		PreferredHeight: SimulatorPreferredHeight,
		Startup:         types.StartupOnDemand,
		EnvironmentID:   CAMEnvironmentID,
	}
}

func (e *Engine) simulatorPanelSnapshot() (string, float64, bool, bool, int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	idx, total := e.simIdx, len(e.simPath)
	status := ""
	if e.simMaterial {
		status = e.materialStatus()
	}
	text := fmt.Sprintf("Move %d / %d%s", min(idx+1, max(total, 1)), total, status)
	frac := 0.0
	if total > 1 {
		frac = float64(idx) / float64(total-1)
	}
	return text, frac, e.simRunning, e.simMaterial, e.simSpeed
}

func simulatorControlStrip(running, material bool, speed int) wire.PanelControlSpec {
	tracks := []types.GridTrack{
		client.TrackFr(1), client.TrackFr(1), client.TrackFr(1),
		client.TrackFr(1), client.TrackFr(1), client.TrackFr(1),
	}
	return client.PanelGrid("sim_btns", tracks, 6, 4,
		client.PanelButton("sim_reset", "Reset", SimResetCommandID),
		client.PanelButton("sim_play", playButton(running), SimPlayPauseCommandID),
		client.PanelButton("sim_step", "Step", SimStepCommandID),
		client.PanelDropdown("sim_view", "View", simViewOptions(), simViewLabel(material)),
		client.PanelDropdown("sim_speed", "Speed", speedOptions(), speedLabel(speed)),
		client.PanelButton("sim_close", "Close", SimCloseCommandID),
	)
}

func (e *Engine) applySimEdit(controlID, value string) {
	switch controlID {
	case "sim_speed":
		e.mu.Lock()
		e.simSpeed = speedValue(value)
		e.mu.Unlock()
	case "sim_view":
		material := value == "Material"
		e.launchRun(func() (*JobResult, error) {
			e.switchSimView(material)
			return &JobResult{Summary: "CAM: simulator view → " + value}, nil
		})
	}
}

func (e *Engine) switchSimView(material bool) {
	e.mu.Lock()
	if material && e.buildMaterialSim() {
		e.simMaterial = true
	} else {
		e.simMaterial, e.voxel = false, nil
		e.simPath, e.simFeed = motionWithKinds(e.lastGCode)
		e.simIdx = 0
	}
	e.simGen++
	active := e.simMaterial
	e.mu.Unlock()
	e.syncBodyVisibility(active)
	e.clearSimOverlays()
	e.drawSimFrame()
	_, _ = e.showSimPanel()
}

func (e *Engine) clearSimOverlays() {
	for _, id := range append(pathOverlayIDs(), SimStockID) {
		_ = e.api.Graphics().Delete(id)
	}
}

func simViewOptions() []string { return []string{"Material", "Path"} }

func simViewLabel(material bool) string {
	if material {
		return "Material"
	}
	return "Path"
}

func playWord(running bool) string {
	if running {
		return "playing"
	}
	return "paused"
}

func playButton(running bool) string {
	if running {
		return "Pause"
	}
	return "Play"
}

func speedOptions() []string { return []string{"Slow", "Normal", "Fast"} }

func speedValue(label string) int {
	switch label {
	case "Slow":
		return 1
	case "Fast":
		return 12
	default:
		return 4
	}
}

func speedLabel(value int) string {
	switch {
	case value <= 1:
		return "Slow"
	case value >= 12:
		return "Fast"
	default:
		return "Normal"
	}
}
