// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"encoding/json"
	"sync"
	"testing"
	"time"

	"oblikovati.org/api/wire"
	"oblikovati.org/cam/bridge/gcode"
)

// NewJobPath builds a Path from G-code lines, for tests.
func NewJobPath(lines ...string) gcode.Path {
	cmds := make([]gcode.Command, len(lines))
	for i, l := range lines {
		cmds[i] = gcode.ParseCommand(l)
	}
	return gcode.NewPath(cmds)
}

// commandNames returns the command names of a slice in order.
func commandNames(cmds []gcode.Command) []string {
	names := make([]string, len(cmds))
	for i, c := range cmds {
		names[i] = c.Name
	}
	return names
}

// recordingHost is a named fake HostCaller that records every method called and answers the
// engine's geometry queries with a fixed two-hole plate. Unknown methods return "{}".
type recordingHost struct {
	mu              sync.Mutex
	methods         []string
	failOn          string
	sectionWires    []wire.WirePolyline
	graphicsArgs    []wire.SetClientGraphicsArgs
	deletedGraphics []string
	createdCmds     []wire.CreateCommandArgs
	dockWindows     []wire.DockableWindowSpec
	registeredEnvs  []wire.EnvironmentSpec
	exitedEnv       int
	browserPanes    []wire.BrowserPaneSpec
	modals          []wire.ModalDialogSpec
	closedModals    []string
	bodies          []wire.BodyInfo
	minDistanceCm   float64
	bodyVisible     map[int]bool
}

func (h *recordingHost) Call(method string, payload []byte) ([]byte, error) {
	h.mu.Lock()
	h.methods = append(h.methods, method)
	h.recordPayloadLocked(method, payload)
	h.mu.Unlock()
	if method == h.failOn {
		return nil, &hostError{method}
	}
	return h.replyForMethod(method)
}

func (h *recordingHost) recordPayloadLocked(method string, payload []byte) {
	switch method {
	case wire.MethodClientGraphicsSet:
		var a wire.SetClientGraphicsArgs
		if json.Unmarshal(payload, &a) == nil {
			h.graphicsArgs = append(h.graphicsArgs, a)
		}
	case wire.MethodClientGraphicsDelete:
		var a wire.DeleteClientGraphicsArgs
		if json.Unmarshal(payload, &a) == nil {
			h.deletedGraphics = append(h.deletedGraphics, a.ClientId)
		}
	case wire.MethodCommandsCreate:
		var a wire.CreateCommandArgs
		if json.Unmarshal(payload, &a) == nil {
			h.createdCmds = append(h.createdCmds, a)
		}
	case wire.MethodDockableWindowsSet:
		var a wire.SetDockableWindowArgs
		if json.Unmarshal(payload, &a) == nil {
			h.dockWindows = append(h.dockWindows, a.Window)
		}
	default:
		h.recordUIPayloadLocked(method, payload)
	}
}

func (h *recordingHost) recordUIPayloadLocked(method string, payload []byte) {
	switch method {
	case wire.MethodUIRegisterParallelEnvironment:
		var a wire.RegisterParallelEnvironmentArgs
		if json.Unmarshal(payload, &a) == nil {
			h.registeredEnvs = append(h.registeredEnvs, a.Environment)
		}
	case wire.MethodUIExitParallelEnvironment:
		h.exitedEnv++
	case wire.MethodBrowserSetPane:
		var a wire.SetBrowserPaneArgs
		if json.Unmarshal(payload, &a) == nil {
			h.browserPanes = append(h.browserPanes, a.Pane)
		}
	case wire.MethodDialogsShowModal:
		var a wire.ShowModalDialogArgs
		if json.Unmarshal(payload, &a) == nil {
			h.modals = append(h.modals, a.Dialog)
		}
	case wire.MethodDialogsUpdateModal:
		var a wire.UpdateModalDialogArgs
		if json.Unmarshal(payload, &a) == nil {
			h.modals = append(h.modals, a.Dialog)
		}
	case wire.MethodDialogsCloseModal:
		var a wire.CloseModalDialogArgs
		if json.Unmarshal(payload, &a) == nil {
			h.closedModals = append(h.closedModals, a.ID)
		}
	case wire.MethodBodySetVisible:
		var a wire.BodySetVisibleArgs
		if json.Unmarshal(payload, &a) == nil {
			if h.bodyVisible == nil {
				h.bodyVisible = map[int]bool{}
			}
			h.bodyVisible[a.BodyIndex] = a.Visible
		}
	}
}

func (h *recordingHost) replyForMethod(method string) ([]byte, error) {
	switch method {
	case wire.MethodBodyList:
		if h.bodies != nil {
			return json.Marshal(wire.BodyListResult{Bodies: h.bodies})
		}
		return json.Marshal(wire.BodyListResult{Bodies: []wire.BodyInfo{{Index: 0, Name: "Body1", Solid: true, Visible: true}}})
	case wire.MethodModelReferenceKeys:
		return json.Marshal(wire.ReferenceKeysResult{Bodies: []wire.BodyTopology{{Faces: []wire.TopologyRef{
			{Key: "f0", Kind: "plane", Point: []float64{2, 2, 1}},
			{Key: "f1", Kind: "cylinder", Point: []float64{1, 1, 0.5}},
			{Key: "f2", Kind: "cylinder", Point: []float64{3, 3, 0.5}},
		}}}})
	case wire.MethodBrepOffsetFaces:
		return json.Marshal(wire.BrepHandleResult{Handle: 11, Stats: wire.BrepBodyStats{Faces: 3}})
	case wire.MethodBodyRangeBox:
		return json.Marshal(wire.BodyRangeBoxResult{Min: []float64{0, 0, 0}, Max: []float64{4, 4, 1}})
	case wire.MethodBodyMinimumDistance:
		return json.Marshal(wire.MinimumDistanceResult{Distance: h.minDistanceCm})
	case wire.MethodBrepSectionWithPlane:
		if h.sectionWires != nil {
			return json.Marshal(wire.BrepWiresResult{Wires: h.sectionWires})
		}
		return json.Marshal(wire.BrepWiresResult{Wires: []wire.WirePolyline{{
			Points: []float64{0, 0, 0.5, 4, 0, 0.5, 4, 4, 0.5, 0, 4, 0.5, 0, 0, 0.5}, Closed: true,
		}}})
	default:
		return []byte("{}"), nil
	}
}

func (h *recordingHost) called(method string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, m := range h.methods {
		if m == method {
			return true
		}
	}
	return false
}

func (h *recordingHost) callCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.methods)
}

func (h *recordingHost) waitForCall(t *testing.T, method string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if h.called(method) {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for host method %q; got %v", method, h.methods)
}

type hostError struct{ method string }

func (e *hostError) Error() string { return "host error on " + e.method }
