// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"
	"sync"

	"oblikovati.org/api/client"
	"oblikovati.org/cam/bridge/gcode"
)

// HostCaller is the transport the engine talks to the host through — matching the
// api/client Caller contract, supplied by the cgo or wasm shell at Activate (or a fake in tests).
type HostCaller interface {
	Call(method string, req []byte) ([]byte, error)
}

// InspectorMode identifies which editing view currently occupies the single Right Dock CAM Inspector.
type InspectorMode string

const (
	// InspectorModeJob shows Job Setup, Stock, Cutting Feeds & Speeds, and WCS Output accordions.
	InspectorModeJob InspectorMode = "job"
	// InspectorModeOperation shows the selected operation's parameters, depths, and dress-ups.
	InspectorModeOperation InspectorMode = "operation"
	// InspectorModeModel shows the solid-body checklist for selecting the job's target model.
	InspectorModeModel InspectorMode = "model"
	// InspectorModeToolController shows spindle speed, direction, and feed rates for one tool controller.
	InspectorModeToolController InspectorMode = "tool"
)

// Engine runs CAM jobs against a live host: it reads part geometry over the API, generates
// toolpaths, posts G-code, renders semantic toolpath/stock overlays, and drives the 1+1+1 UI.
type Engine struct {
	host HostCaller
	api  *client.Client

	mu                sync.Mutex
	running           bool
	postName          string
	plungFeed         float64
	spindleSpeed      float64
	material          string
	flutes            int
	spinUpSecs        float64
	workOffset        int
	lastJob           *Job
	lastGCode         string
	lastEstimate      float64
	targetBody        int
	editingOp         int
	sectionSource     string
	cut               cutSettings
	library           ToolLibrary
	surfacer          Surfacer
	njTemplate        string
	njUnits           string
	njModel           map[int]bool
	msModel           map[int]bool
	editingTool       int
	toolEdits         map[int]ToolController
	outputFile        string
	postArguments     string
	wcs               map[int]bool
	orderBy           string
	splitOutput       bool
	lastPrograms      []namedProgram
	stockMethod       string
	stockBoxL         float64
	stockBoxW         float64
	stockBoxH         float64
	stockCylR         float64
	stockCylH         float64
	stockExisting     int
	inspectorMode     InspectorMode
	inspectorParentOp int
	jobDirty          bool
	stockVisible      bool
	toolsModalOpen    bool
	simPath           []gcode.Vector3
	simFeed           []bool
	simIdx            int
	simRunning        bool
	simSpeed          int
	simGen            int
	simMaterial       bool
	simCuts           []voxelMove
	simStock          Stock
	voxel             *VoxelGrid
	voxelRes          float64
	voxelCursor       int
	simHiddenBodies   []int
}

const (
	defaultPlungeFeed   = 100.0
	defaultSpindleSpeed = 5000.0
	feedsFluteCount     = 2
	defaultMaterial     = "aluminium"
)

// NewEngine binds a new CAM engine to host with default LinuxCNC post, aluminium feeds, and 1+1+1 UI state.
//
//	eng := bridge.NewEngine(caller)
func NewEngine(host HostCaller) *Engine {
	return &Engine{
		host:              host,
		api:               client.New(host),
		postName:          "linuxcnc",
		plungFeed:         defaultPlungeFeed,
		spindleSpeed:      defaultSpindleSpeed,
		material:          defaultMaterial,
		flutes:            feedsFluteCount,
		cut:               defaultCutSettings(),
		library:           DefaultToolLibrary(),
		surfacer:          oclSurfacer{},
		inspectorMode:     InspectorModeJob,
		inspectorParentOp: -1,
		stockVisible:      true,
	}
}

// RegisterCommands registers every CAM command (ribbon buttons, popup menus, popup items, and panel actions).
//
//	err := eng.RegisterCommands()
func (e *Engine) RegisterCommands() error {
	for _, c := range camCommands {
		if _, err := e.api.Commands().Create(commandArgs(c.id, c.name, c.tip)); err != nil {
			return fmt.Errorf("create command %s: %w", c.id, err)
		}
	}
	return nil
}

// Setup registers the CAM Parallel Environment, ribbon commands, left browser tree, and inactive
// Right/Bottom dock windows (Visible=false so cold startup opens zero unsolicited panels).
//
//	go func() { _ = eng.Setup() }()
func (e *Engine) Setup() error {
	if err := e.RegisterEnvironment(); err != nil {
		return err
	}
	if err := e.RegisterCommands(); err != nil {
		return err
	}
	if _, err := e.ShowBrowserTree(); err != nil {
		return err
	}
	if _, err := e.registerInspector(false); err != nil {
		return err
	}
	_, err := e.registerSimulator(false)
	return err
}

func (e *Engine) activeEndmill() ToolController {
	e.mu.Lock()
	feed, dia, rpm, flutes, spinUp := e.plungFeed, e.cut.ToolDiameter, e.spindleSpeed, e.flutes, e.spinUpSecs
	e.mu.Unlock()
	return ToolController{
		Label: "End mill", ToolNumber: 1, SpindleSpeed: rpm, SpindleDir: "Forward", SpinUpSecs: spinUp,
		VertFeed: feed, HorizFeed: feed * 3,
		Tool: ToolBit{Name: "End mill", ShapeType: "endmill", Diameter: dia, Flutes: flutes},
	}
}

func (e *Engine) jobTools() []ToolController {
	e.mu.Lock()
	lib := e.library.snapshot()
	spinUp := e.spinUpSecs
	edits := e.toolEditsCopyLocked()
	e.mu.Unlock()
	for i := range lib {
		lib[i].SpinUpSecs = spinUp
	}
	tools := append([]ToolController{e.activeEndmill()}, lib...)
	return applyToolEdits(tools, edits)
}

func (e *Engine) toolEditsCopyLocked() map[int]ToolController {
	if len(e.toolEdits) == 0 {
		return nil
	}
	out := make(map[int]ToolController, len(e.toolEdits))
	for k, v := range e.toolEdits {
		out[k] = v
	}
	return out
}

func applyToolEdits(tools []ToolController, edits map[int]ToolController) []ToolController {
	for idx, edited := range edits {
		if idx >= 0 && idx < len(tools) {
			edited.Tool = tools[idx].Tool
			tools[idx] = edited
		}
	}
	return tools
}

// SetPost selects the post processor ("linuxcnc" | "grbl" | "fanuc" | "marlin" | "haas" | "heidenhain")
// and returns the engine for chaining.
//
//	eng.SetPost("grbl")
func (e *Engine) SetPost(name string) *Engine {
	if isSupportedPost(name) {
		e.mu.Lock()
		e.postName = name
		e.mu.Unlock()
	}
	return e
}

func isSupportedPost(name string) bool {
	switch name {
	case "linuxcnc", "grbl", "fanuc", "marlin", "haas", "heidenhain":
		return true
	default:
		return false
	}
}

func workOffsetOrOne(w int) int {
	if w < 1 || w > 6 {
		return 1
	}
	return w
}

func (e *Engine) postArgs() string {
	e.mu.Lock()
	wo, extra := e.workOffset, e.postArguments
	e.mu.Unlock()
	return postArgsFor(wo, extra)
}

func (e *Engine) body() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.targetBody
}

func (e *Engine) reportStatus(msg string) { _, _ = e.api.Status().SetText(msg) }

// JobResult summarizes one generated CAM job and its posted G-code.
type JobResult struct {
	GCode            string
	HoleCount        int
	GCodeLines       int
	OverlayID        string
	EstimatedMinutes float64
	Summary          string
}

func withEstimate(summary string, minutes float64) string {
	return fmt.Sprintf("%s ~%.1f min.", summary, minutes)
}

// RunDrillingJobOnHost detects holes on bodyIndex, generates a drilling job, posts G-code,
// and pushes semantic toolpath and stock overlays into the viewport.
//
//	res, err := eng.RunDrillingJobOnHost(0)
func (e *Engine) RunDrillingJobOnHost(bodyIndex int) (*JobResult, error) {
	job, holes, err := e.buildDrillingJob(bodyIndex)
	if err != nil {
		return nil, err
	}
	gcodeText, err := e.GenerateGCode(job)
	if err != nil {
		return nil, err
	}
	overlayID, _ := e.pushToolpathOverlay(holes)
	e.pushStockWireframe(job.Stock)
	return e.drillingResult(gcodeText, overlayID, len(holes)), nil
}

func (e *Engine) drillingResult(gcodeText, overlayID string, holeCount int) *JobResult {
	lines := countLines(gcodeText)
	e.mu.Lock()
	postName, estimate := e.postName, e.lastEstimate
	e.mu.Unlock()
	msg := fmt.Sprintf("CAM: drilled %d hole(s), %d G-code lines (%s).", holeCount, lines, postName)
	return &JobResult{
		GCode: gcodeText, HoleCount: holeCount, GCodeLines: lines,
		OverlayID: overlayID, EstimatedMinutes: estimate, Summary: withEstimate(msg, estimate),
	}
}

// GenerateGCode executes every active operation on job and posts machine G-code.
//
//	nc, err := eng.GenerateGCode(job)
func (e *Engine) GenerateGCode(job *Job) (string, error) {
	results, err := job.GenerateAll()
	if err != nil {
		return "", err
	}
	e.mu.Lock()
	job.PostProcessor = e.postName
	e.lastJob = job
	e.lastEstimate = EstimateMinutes(results)
	e.jobDirty = false
	e.mu.Unlock()
	gcodeText, err := e.postProgram(job.PostProcessor, results)
	if err == nil {
		e.rememberGCode(gcodeText)
	}
	return gcodeText, err
}

func countLines(s string) int {
	n := 0
	for _, r := range s {
		if r == '\n' {
			n++
		}
	}
	return n
}
