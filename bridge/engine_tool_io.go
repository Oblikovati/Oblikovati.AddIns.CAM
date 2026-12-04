// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"encoding/json"
	"fmt"
	"os"

	"oblikovati.org/api/wire"
)

// Dialog ids for tool-library JSON import/export via Dialogs().ShowFileDialog.
const (
	ToolsExportDialogID = "com.oblikovati.cam.exporttools"
	ToolsImportDialogID = "com.oblikovati.cam.importtools"
)

func (e *Engine) exportToolsAction() (*JobResult, error) {
	if _, err := e.api.Dialogs().ShowFileDialog(wire.ShowFileDialogArgs{
		ID: ToolsExportDialogID, Save: true, Title: "Export tool library", Filter: "Tool library (*.json)|*.json",
	}); err != nil {
		return nil, err
	}
	return &JobResult{Summary: "CAM: choose where to export the tool library…"}, nil
}

func (e *Engine) importToolsAction() (*JobResult, error) {
	if _, err := e.api.Dialogs().ShowFileDialog(wire.ShowFileDialogArgs{
		ID: ToolsImportDialogID, Title: "Import tool library", Filter: "Tool library (*.json)|*.json",
	}); err != nil {
		return nil, err
	}
	return &JobResult{Summary: "CAM: choose a tool library to import…"}, nil
}

func (e *Engine) exportTools(path string) {
	e.mu.Lock()
	lib := e.library
	e.mu.Unlock()
	payload, err := json.MarshalIndent(lib, "", "  ")
	if err != nil {
		e.reportStatus("CAM: failed to encode tool library: " + err.Error())
		return
	}
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		e.reportStatus("CAM: failed to export tool library: " + err.Error())
		return
	}
	e.reportStatus(fmt.Sprintf("CAM: exported %d tool(s) to %s", len(lib.Tools), path))
}

func (e *Engine) importTools(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		e.reportStatus("CAM: failed to read tool library: " + err.Error())
		return
	}
	lib, err := parseToolLibrary(data)
	if err != nil {
		e.reportStatus("CAM: " + err.Error())
		return
	}
	e.applyImportedLibrary(lib, path)
}

func (e *Engine) applyImportedLibrary(lib ToolLibrary, path string) {
	e.mu.Lock()
	e.library = lib
	e.toolEdits = nil
	e.mu.Unlock()
	e.syncJobTools()
	if _, err := e.refreshOpenToolLibraryModal(e.jobTools()); err != nil {
		e.reportStatus("CAM: imported tools but failed to refresh: " + err.Error())
		return
	}
	_, _ = e.ShowBrowserTree()
	e.reportStatus(fmt.Sprintf("CAM: imported %d tool(s) from %s", len(lib.Tools), path))
}

func parseToolLibrary(data []byte) (ToolLibrary, error) {
	var lib ToolLibrary
	if err := json.Unmarshal(data, &lib); err != nil {
		return ToolLibrary{}, fmt.Errorf("tool library is not valid JSON: %w", err)
	}
	if len(lib.Tools) == 0 {
		return ToolLibrary{}, fmt.Errorf("tool library file has no tools")
	}
	return lib, nil
}
