// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

const (
	// LeadOverlayID is the persistent client-graphics id for plunge/ramp lead moves.
	LeadOverlayID = "com.oblikovati.cam.leads"

	// RetractOverlayID is the persistent client-graphics id for Z-retract lift moves.
	RetractOverlayID = "com.oblikovati.cam.retracts"

	// StockOverlayID is the persistent client-graphics id for the raw stock wireframe box.
	StockOverlayID = "com.oblikovati.cam.stock"
)

// feedFallbackColor returns #22C55E (Emerald) with alpha for OverlayRoleToolpathFeed.
func feedFallbackColor(alpha float32) []float32 {
	return []float32{float32(0x22) / 255.0, float32(0xC5) / 255.0, float32(0x5E) / 255.0, alpha}
}

// leadFallbackColor returns #F59E0B (Amber) with alpha for OverlayRoleToolpathLead.
func leadFallbackColor(alpha float32) []float32 {
	return []float32{float32(0xF5) / 255.0, float32(0x9E) / 255.0, float32(0x0B) / 255.0, alpha}
}

// retractFallbackColor returns #38BDF8 (Sky Blue) with alpha for OverlayRoleToolpathRetract.
func retractFallbackColor(alpha float32) []float32 {
	return []float32{float32(0x38) / 255.0, float32(0xBD) / 255.0, float32(0xF8) / 255.0, alpha}
}

// rapidFallbackColor returns #F43F5E (Rose) with alpha for OverlayRoleToolpathRapid.
func rapidFallbackColor(alpha float32) []float32 {
	return []float32{float32(0xF4) / 255.0, float32(0x3F) / 255.0, float32(0x5E) / 255.0, alpha}
}

// stockFallbackColor returns #F59E0B (Amber) with alpha for OverlayRoleStock.
func stockFallbackColor(alpha float32) []float32 {
	return []float32{float32(0xF5) / 255.0, float32(0x9E) / 255.0, float32(0x0B) / 255.0, alpha}
}

func roleLinePrimitive(coords []float64, indices []int, role types.OverlayColorRole, color []float32, lineType types.GraphicsLineType, onTop bool) wire.GraphicsPrimitive {
	return wire.GraphicsPrimitive{
		Kind:        string(types.GraphicsLines),
		Coordinates: coords,
		Indices:     indices,
		ColorRole:   role,
		Color:       color,
		LineType:    string(lineType),
		OnTop:       onTop,
	}
}

func (e *Engine) setRoleLines(clientID string, coords []float64, indices []int, role types.OverlayColorRole, color []float32, lineType types.GraphicsLineType, onTop bool) error {
	prim := roleLinePrimitive(coords, indices, role, color, lineType, onTop)
	_, err := e.api.Graphics().Set(wire.SetClientGraphicsArgs{
		ClientId: clientID,
		Lane:     string(types.GraphicsLanePersistent),
		Nodes:    []wire.GraphicsNode{{Primitives: []wire.GraphicsPrimitive{prim}}},
	})
	return err
}

func (e *Engine) setOrDeleteRoleLines(clientID string, lines PreviewLines, role types.OverlayColorRole, color []float32, lineType types.GraphicsLineType) error {
	if len(lines.Indices) == 0 {
		return e.api.Graphics().Delete(clientID)
	}
	return e.setRoleLines(clientID, lines.Coords, lines.Indices, role, color, lineType, true)
}

func (e *Engine) setRoleMesh(clientID string, coords []float64, indices []int, role types.OverlayColorRole, color []float32) error {
	prim := wire.GraphicsPrimitive{
		Kind:        string(types.GraphicsTriangles),
		Coordinates: coords,
		Indices:     indices,
		ColorRole:   role,
		Color:       color,
	}
	_, err := e.api.Graphics().Set(wire.SetClientGraphicsArgs{
		ClientId: clientID,
		Lane:     string(types.GraphicsLanePersistent),
		Nodes:    []wire.GraphicsNode{{Primitives: []wire.GraphicsPrimitive{prim}}},
	})
	return err
}

// stockBoxWireframe builds the 12-edge bounding box wireframe of stock in host centimetres.
func stockBoxWireframe(stock Stock) PreviewLines {
	if stock.Max.X <= stock.Min.X && stock.Max.Y <= stock.Min.Y && stock.Max.Z <= stock.Min.Z {
		return PreviewLines{}
	}
	x0, y0, z0 := stock.Min.X/cmToMM, stock.Min.Y/cmToMM, stock.Min.Z/cmToMM
	x1, y1, z1 := stock.Max.X/cmToMM, stock.Max.Y/cmToMM, stock.Max.Z/cmToMM
	coords := []float64{
		x0, y0, z0, x1, y0, z0, x1, y1, z0, x0, y1, z0,
		x0, y0, z1, x1, y0, z1, x1, y1, z1, x0, y1, z1,
	}
	indices := []int{
		0, 1, 1, 2, 2, 3, 3, 0,
		4, 5, 5, 6, 6, 7, 7, 4,
		0, 4, 1, 5, 2, 6, 3, 7,
	}
	return PreviewLines{Coords: coords, Indices: indices}
}

func (e *Engine) pushStockWireframe(stock Stock) {
	e.mu.Lock()
	visible := e.stockVisible
	e.mu.Unlock()
	if !visible {
		_ = e.api.Graphics().Delete(StockOverlayID)
		return
	}
	wireframe := stockBoxWireframe(stock)
	if len(wireframe.Indices) == 0 {
		return
	}
	_ = e.setRoleLines(
		StockOverlayID, wireframe.Coords, wireframe.Indices,
		types.OverlayRoleStock, stockFallbackColor(1), types.GraphicsLineDashed, true,
	)
}

func (e *Engine) syncStockWireframeVisibility(stock Stock, visible bool) {
	if !visible {
		_ = e.api.Graphics().Delete(StockOverlayID)
		return
	}
	e.pushStockWireframe(stock)
}
