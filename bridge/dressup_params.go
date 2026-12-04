// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"math"

	"oblikovati.org/cam/bridge/dressup"
)

// DressupEditable is implemented by dress-ups whose parameters can be inspected and modified
// inline inside the unified CAM Inspector.
type DressupEditable interface {
	Dressup
	Parameters() []OpParam
	WithParameter(id, value string) Dressup
}

func radToDeg(rad float64) float64 { return rad * 180 / math.Pi }

func degToRad(deg float64) float64 { return deg * math.Pi / 180 }

// Parameters lists the editable holding-tab parameters with explicit mm units.
//
//	params := tags.Parameters()
func (d TagsDressup) Parameters() []OpParam {
	return []OpParam{
		numberParam("count", "Tabs", float64(d.Params.Count)),
		unitParam("width", "Width", "mm", d.Params.Width),
		unitParam("height", "Height", "mm", d.Params.Height),
	}
}

// WithParameter returns a copy of d with one holding-tab parameter updated.
//
//	next := tags.WithParameter("width", "5")
func (d TagsDressup) WithParameter(id, value string) Dressup {
	switch id {
	case "count":
		d.Params.Count = int(panelNum(value, float64(d.Params.Count)))
	case "width":
		d.Params.Width = panelNum(value, d.Params.Width)
	case "height":
		d.Params.Height = panelNum(value, d.Params.Height)
	}
	return d
}

// Parameters lists the editable dogbone relief parameters with explicit mm and deg units.
//
//	params := bone.Parameters()
func (d DogboneDressup) Parameters() []OpParam {
	return []OpParam{
		choiceParam("style", "Style", d.Params.Style,
			dressup.StyleDogbone, dressup.StyleTBoneLong, dressup.StyleTBoneShrt),
		unitParam("length", "Bone length", "mm", d.Params.Length),
		unitParam("minAngle", "Min angle", "deg", radToDeg(d.Params.MinAngle)),
		choiceParam("side", "Side", d.Params.Side, dressup.SideLeft, dressup.SideRight),
	}
}

// WithParameter returns a copy of d with one dogbone parameter updated.
//
//	next := bone.WithParameter("length", "3")
func (d DogboneDressup) WithParameter(id, value string) Dressup {
	switch id {
	case "style":
		d.Params.Style = value
	case "length":
		d.Params.Length = panelNum(value, d.Params.Length)
	case "minAngle":
		d.Params.MinAngle = degToRad(panelNum(value, radToDeg(d.Params.MinAngle)))
	case "side":
		d.Params.Side = value
	}
	return d
}

// Parameters lists the editable linear ramp parameters with explicit mm and deg units.
//
//	params := ramp.Parameters()
func (d RampDressup) Parameters() []OpParam {
	return []OpParam{
		unitParam("length", "Run length", "mm", d.Params.Length),
		unitParam("angle", "Descent angle", "deg", radToDeg(d.Params.Angle)),
	}
}

// WithParameter returns a copy of d with one ramp parameter updated.
//
//	next := ramp.WithParameter("angle", "10")
func (d RampDressup) WithParameter(id, value string) Dressup {
	switch id {
	case "length":
		d.Params.Length = panelNum(value, d.Params.Length)
	case "angle":
		d.Params.Angle = degToRad(panelNum(value, radToDeg(d.Params.Angle)))
	}
	return d
}

// Parameters lists the editable helical ramp parameters with explicit mm units.
//
//	params := helix.Parameters()
func (d HelicalRampDressup) Parameters() []OpParam {
	return []OpParam{
		unitParam("radius", "Helix radius", "mm", d.Params.Radius),
		unitParam("pitch", "Pitch", "mm", d.Params.Pitch),
	}
}

// WithParameter returns a copy of d with one helical ramp parameter updated.
//
//	next := helix.WithParameter("radius", "4")
func (d HelicalRampDressup) WithParameter(id, value string) Dressup {
	switch id {
	case "radius":
		d.Params.Radius = panelNum(value, d.Params.Radius)
	case "pitch":
		d.Params.Pitch = panelNum(value, d.Params.Pitch)
	}
	return d
}

// Parameters lists the editable tangential lead-in/out parameters with explicit mm units.
//
//	params := lead.Parameters()
func (d LeadInOutDressup) Parameters() []OpParam {
	return []OpParam{
		unitParam("radius", "Lead radius", "mm", d.Params.Radius),
		choiceParam("side", "Side", d.Params.Side, dressup.SideLeft, dressup.SideRight),
	}
}

// WithParameter returns a copy of d with one lead-in/out parameter updated.
//
//	next := lead.WithParameter("radius", "2.5")
func (d LeadInOutDressup) WithParameter(id, value string) Dressup {
	switch id {
	case "radius":
		d.Params.Radius = panelNum(value, d.Params.Radius)
	case "side":
		d.Params.Side = value
	}
	return d
}
