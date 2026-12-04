// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// PreviewNodeID is the transient toolpath-preview node identifier in the interaction overlay lane.
const PreviewNodeID = "com.oblikovati.cam.preview"

// updateToolpathPreview draws the generated toolpath into the transient interaction overlay lane
// with semantic ColorRoles and concrete fallback RGBs for Feed, Lead, Retract, and Rapid moves.
func (e *Engine) updateToolpathPreview(results []OperationResult) error {
	classified := mergeClassifiedResults(results)
	prims := previewPrimitives(classified)
	if len(prims) == 0 {
		return e.clearToolpathPreview()
	}
	node := wire.GraphicsNode{Id: PreviewNodeID, Primitives: prims}
	return e.api.Graphics().Interaction().Update(types.GraphicsLaneOverlay, []wire.GraphicsNode{node})
}

func mergeClassifiedResults(results []OperationResult) ClassifiedToolpath {
	var total ClassifiedToolpath
	for _, r := range results {
		part := ClassifyToolpath(r.Path)
		total.Feed = mergeLines(total.Feed, part.Feed)
		total.Lead = mergeLines(total.Lead, part.Lead)
		total.Retract = mergeLines(total.Retract, part.Retract)
		total.Rapid = mergeLines(total.Rapid, part.Rapid)
	}
	return total
}

func previewPrimitives(c ClassifiedToolpath) []wire.GraphicsPrimitive {
	var prims []wire.GraphicsPrimitive
	prims = appendPreviewLines(prims, c.Feed, types.OverlayRoleToolpathFeed, feedFallbackColor(1), types.GraphicsLineContinuous)
	prims = appendPreviewLines(prims, c.Lead, types.OverlayRoleToolpathLead, leadFallbackColor(1), types.GraphicsLineContinuous)
	prims = appendPreviewLines(prims, c.Retract, types.OverlayRoleToolpathRetract, retractFallbackColor(1), types.GraphicsLineContinuous)
	prims = appendPreviewLines(prims, c.Rapid, types.OverlayRoleToolpathRapid, rapidFallbackColor(1), types.GraphicsLineDashed)
	return prims
}

func appendPreviewLines(prims []wire.GraphicsPrimitive, lines PreviewLines, role types.OverlayColorRole, color []float32, lineType types.GraphicsLineType) []wire.GraphicsPrimitive {
	if len(lines.Indices) == 0 {
		return prims
	}
	return append(prims, roleLinePrimitive(lines.Coords, lines.Indices, role, color, lineType, true))
}

func (e *Engine) clearToolpathPreview() error {
	return e.api.Graphics().Interaction().Clear()
}

func (e *Engine) clearPreviewAction() (*JobResult, error) {
	if err := e.clearToolpathPreview(); err != nil {
		return nil, err
	}
	return &JobResult{Summary: "CAM: toolpath preview cleared."}, nil
}

// PreviewProfileOnHost generates a profile toolpath and renders it on the transient interaction
// overlay lane without posting G-code or committing persistent client graphics.
//
//	res, err := eng.PreviewProfileOnHost(0)
func (e *Engine) PreviewProfileOnHost(bodyIndex int) (*JobResult, error) {
	job, _, err := e.buildProfileJob(bodyIndex)
	if err != nil {
		return nil, err
	}
	results, err := job.GenerateAll()
	if err != nil {
		return nil, err
	}
	e.mu.Lock()
	job.PostProcessor = e.postName
	e.lastJob = job
	e.mu.Unlock()
	if err := e.updateToolpathPreview(results); err != nil {
		return nil, err
	}
	return &JobResult{Summary: "CAM: previewing the profile toolpath (not yet committed)."}, nil
}
