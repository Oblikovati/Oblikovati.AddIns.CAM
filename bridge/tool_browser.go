// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"
	"strconv"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// ToolsBrowserID is the stable centered modal dialog id for the CAM Tool Library Manager.
const ToolsBrowserID = "com.oblikovati.cam.tools"

func (e *Engine) showToolLibraryAction() (*JobResult, error) {
	tools := e.jobTools()
	if _, err := e.showToolLibrary(tools); err != nil {
		return nil, err
	}
	return &JobResult{Summary: fmt.Sprintf("CAM: tool library open (%d tool(s)).", len(tools))}, nil
}

// ShowToolLibraryModal opens the centered Tool Library Manager modal with a PanelTable of tools.
//
//	_, err := eng.ShowToolLibraryModal()
func (e *Engine) ShowToolLibraryModal() (wire.OKResult, error) {
	return e.showToolLibrary(e.jobTools())
}

func (e *Engine) showToolLibrary(tools []ToolController) (wire.OKResult, error) {
	e.mu.Lock()
	e.toolsModalOpen = true
	sel := e.editingTool
	e.mu.Unlock()
	return e.api.Dialogs().ShowModal(toolLibraryModalSpec(tools, sel))
}

func (e *Engine) refreshOpenToolLibraryModal(tools []ToolController) (wire.OKResult, error) {
	e.mu.Lock()
	open, sel := e.toolsModalOpen, e.editingTool
	e.mu.Unlock()
	if open {
		return e.api.Dialogs().UpdateModal(toolLibraryModalSpec(tools, sel))
	}
	return e.showToolLibrary(tools)
}

func toolLibraryModalSpec(tools []ToolController, selectedIdx int) wire.ModalDialogSpec {
	if selectedIdx < 0 || selectedIdx >= len(tools) {
		selectedIdx = 0
	}
	selectedKey := fmt.Sprintf("tool:%d", selectedIdx)
	return wire.ModalDialogSpec{
		ID:          ToolsBrowserID,
		Title:       "Tool Library Manager",
		OKLabel:     "Apply Library",
		CancelLabel: "Close",
		WidthPx:     620,
		HeightPx:    420,
		Controls: []wire.PanelControlSpec{
			toolLibraryTable(tools, selectedKey),
			toolLibraryActionsGrid(),
		},
	}
}

func toolLibraryTable(tools []ToolController, selectedKey string) wire.PanelControlSpec {
	cols := []string{"#", "Description", "Shape", "Ø (mm)", "Flutes", "RPM", "Feed (mm/min)"}
	rows := make([]wire.TableRow, 0, len(tools))
	for i, tc := range tools {
		rows = append(rows, wire.TableRow{
			Key: fmt.Sprintf("tool:%d", i),
			Cells: []string{
				fmt.Sprintf("T%d", tc.ToolNumber),
				tc.Label,
				tc.Tool.ShapeType,
				num(tc.Tool.Diameter),
				strconv.Itoa(tc.Tool.Flutes),
				num(tc.SpindleSpeed),
				num(tc.HorizFeed),
			},
		})
	}
	return client.PanelTable("tool_table", cols, rows, selectedKey)
}

func toolLibraryActionsGrid() wire.PanelControlSpec {
	thirds := []types.GridTrack{client.TrackFr(1), client.TrackFr(1), client.TrackFr(1)}
	return client.PanelGrid("tool_actions", thirds, 6, 6,
		client.PanelButton("add_em", "Add End Mill", AddEndmillCommandID),
		client.PanelButton("add_dr", "Add Drill", AddDrillCommandID),
		client.PanelButton("add_bn", "Add Ball-nose", AddBallnoseCommandID),
		client.PanelButton("rm", "Remove Tool", RemoveToolCommandID),
		client.PanelButton("import", "Import JSON…", ImportToolsCommandID),
		client.PanelButton("export", "Export JSON…", ExportToolsCommandID),
	)
}

func (e *Engine) applyToolLibraryModalEdit(controlID, value string) {
	if controlID == "tool_table" && isToolNode(value) {
		e.setEditingTool(toolIndexOf(value))
	}
}

func (e *Engine) onToolLibraryModalClosed(accepted bool) {
	e.mu.Lock()
	e.toolsModalOpen = false
	e.mu.Unlock()
	if accepted {
		e.launchRun(func() (*JobResult, error) {
			e.syncJobTools()
			_, _ = e.ShowBrowserTree()
			return &JobResult{Summary: "CAM: tool library applied."}, nil
		})
	}
}

func (e *Engine) syncJobTools() {
	tools := e.jobTools()
	e.mu.Lock()
	if e.lastJob != nil {
		e.lastJob.Tools = tools
		e.jobDirty = true
	}
	e.mu.Unlock()
}

func (e *Engine) addToolAction(shape string) (*JobResult, error) {
	e.mu.Lock()
	e.library.add(newTool(shape))
	e.mu.Unlock()
	e.syncJobTools()
	_ = e.SaveToolLibrary()
	tools := e.jobTools()
	if _, err := e.refreshOpenToolLibraryModal(tools); err != nil {
		return nil, err
	}
	_, _ = e.ShowBrowserTree()
	return &JobResult{Summary: fmt.Sprintf("CAM: added a %s; library has %d tool(s).", shape, len(tools))}, nil
}

func (e *Engine) removeToolAction() (*JobResult, error) {
	e.mu.Lock()
	removedIdx := len(e.library.Tools) - 1
	removed := e.library.removeLast()
	if removed && e.toolEdits != nil {
		delete(e.toolEdits, removedIdx)
	}
	e.mu.Unlock()
	if !removed {
		return &JobResult{Summary: "CAM: tool library is empty (the primary end mill always stays)."}, nil
	}
	e.syncJobTools()
	_ = e.SaveToolLibrary()
	tools := e.jobTools()
	if _, err := e.refreshOpenToolLibraryModal(tools); err != nil {
		return nil, err
	}
	_, _ = e.ShowBrowserTree()
	return &JobResult{Summary: fmt.Sprintf("CAM: removed a tool; library has %d tool(s).", len(tools))}, nil
}

func newTool(shape string) ToolController {
	switch shape {
	case "drill":
		return ToolController{
			Label: "Drill 3mm", SpindleSpeed: 2500, SpindleDir: "Forward",
			VertFeed: 90, HorizFeed: 90,
			Tool: ToolBit{Name: "Drill 3mm", ShapeType: "drill", Diameter: 3, Flutes: 2},
		}
	case "ballend":
		return ToolController{
			Label: "Ball-nose 3mm", SpindleSpeed: 8000, SpindleDir: "Forward",
			VertFeed: 80, HorizFeed: 240,
			Tool: ToolBit{Name: "Ball-nose 3mm", ShapeType: "ballend", Diameter: 3, Flutes: 2},
		}
	default:
		return ToolController{
			Label: "End mill 4mm", SpindleSpeed: 7000, SpindleDir: "Forward",
			VertFeed: 90, HorizFeed: 270,
			Tool: ToolBit{Name: "End mill 4mm", ShapeType: "endmill", Diameter: 4, Flutes: 4},
		}
	}
}
