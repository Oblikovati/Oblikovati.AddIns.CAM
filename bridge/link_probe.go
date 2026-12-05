// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"math"

	"oblikovati.org/api/client"
	"oblikovati.org/api/wire"
	"oblikovati.org/cam/bridge/gcode"
	"oblikovati.org/cam/bridge/link"
)

// dbUnitMM is the host's database length unit in millimetres: the kernel works in centimetres, so a
// toolpath millimetre is 0.1 database unit. Coordinates and distances cross the host boundary by
// this factor.
const dbUnitMM = 10.0

// partProbe answers link.CollisionProbe over the host's body.minimumDistance for all model bodies
// in a job (#156).
type partProbe struct {
	api         *client.Client
	bodyIndex   int   // single body when bodyIndices is empty
	bodyIndices []int // all model bodies to clear when populated (#156)
}

// PartClearance returns the minimum distance (mm) from any model body to the travel polyline, the
// probe widened by the tool radius (#156).
func (p partProbe) PartClearance(pts []gcode.Vector3, toolRadius float64) (float64, error) {
	coords := make([]float64, 0, len(pts)*3)
	for _, q := range pts {
		coords = append(coords, q.X/dbUnitMM, q.Y/dbUnitMM, q.Z/dbUnitMM)
	}
	bodies := p.bodyIndices
	if len(bodies) == 0 {
		bodies = []int{p.bodyIndex}
	}
	minDist := math.Inf(1)
	for _, bi := range bodies {
		res, err := p.api.Body().MinimumDistance(wire.MinimumDistanceArgs{
			BodyIndex: bi,
			Points:    coords,
			Radius:    toolRadius / dbUnitMM,
		})
		if err != nil {
			return 0, err
		}
		if d := res.Distance * dbUnitMM; d < minDist {
			minDist = d
		}
	}
	return minDist, nil
}

// applyKeepToolDown lowers each operation's between-cut retracts to the lowest plane that clears
// all model bodies in the job (#156).
func (e *Engine) applyKeepToolDown(job *Job, results []OperationResult) []OperationResult {
	if len(job.ModelBodies) == 0 {
		return results
	}
	probe := partProbe{api: e.api, bodyIndices: job.ModelBodies}
	for i := range results {
		toolRadius := results[i].Controller.Tool.Diameter / 2
		optimized, err := link.OptimizeRetracts(
			results[i].Path, results[i].SafeZ, results[i].ClearanceZ, probe, toolRadius, link.DefaultClearance)
		if err != nil {
			continue
		}
		results[i].Path = optimized
	}
	return results
}
