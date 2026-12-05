// SPDX-License-Identifier: GPL-2.0-only

package gen

import "math"

// chainTol is the Euclidean endpoint-matching tolerance (mm) for chaining iso-contour segments.
const chainTol = 1e-3

// chainKey quantises a point to a coarse grid bucket; lookup searches the 3×3 neighbourhood so
// rounding-seam boundaries never split a chain (#152).
type chainKey struct{ x, y int64 }

func quantise(p [2]float64) chainKey {
	return chainKey{int64(math.Floor(p[0] / chainTol)), int64(math.Floor(p[1] / chainTol))}
}

func ptsClose2D(a, b [2]float64) bool {
	return math.Hypot(a[0]-b[0], a[1]-b[1]) <= chainTol
}

// chainSegments joins iso-line segments end-to-end into polylines/loops by matching shared
// endpoints in both forward (tail) and backward (head) directions using 3×3 bucket lookup (#152).
func chainSegments(segs [][2][2]float64) [][][2]float64 {
	adj := map[chainKey][]int{}
	for i, s := range segs {
		k0, k1 := quantise(s[0]), quantise(s[1])
		adj[k0] = append(adj[k0], i)
		if k1 != k0 {
			adj[k1] = append(adj[k1], i)
		}
	}
	used := make([]bool, len(segs))
	var loops [][][2]float64
	for start := range segs {
		if used[start] {
			continue
		}
		used[start] = true
		poly := [][2]float64{segs[start][0], segs[start][1]}
		// Extend forward from tail.
		for {
			cur := poly[len(poly)-1]
			next := nextSegment(adj, segs, used, cur)
			if next < 0 {
				break
			}
			used[next] = true
			cur = farEndpoint(segs[next], cur)
			poly = append(poly, cur)
			if ptsClose2D(cur, poly[0]) {
				break
			}
		}
		// If still open, extend backward from head so open contours are never split (#152).
		if !ptsClose2D(poly[0], poly[len(poly)-1]) {
			var prefix [][2]float64
			for {
				head := poly[0]
				if len(prefix) > 0 {
					head = prefix[len(prefix)-1]
				}
				next := nextSegment(adj, segs, used, head)
				if next < 0 {
					break
				}
				used[next] = true
				head = farEndpoint(segs[next], head)
				prefix = append(prefix, head)
				if ptsClose2D(head, poly[len(poly)-1]) {
					break
				}
			}
			if len(prefix) > 0 {
				combined := make([][2]float64, 0, len(prefix)+len(poly))
				for i := len(prefix) - 1; i >= 0; i-- {
					combined = append(combined, prefix[i])
				}
				poly = append(combined, poly...)
			}
		}
		loops = append(loops, poly)
	}
	return loops
}

// nextSegment returns an unused segment index with an endpoint within chainTol of cur, or -1.
func nextSegment(adj map[chainKey][]int, segs [][2][2]float64, used []bool, cur [2]float64) int {
	k := quantise(cur)
	for dx := int64(-1); dx <= 1; dx++ {
		for dy := int64(-1); dy <= 1; dy++ {
			for _, idx := range adj[chainKey{k.x + dx, k.y + dy}] {
				if !used[idx] && (ptsClose2D(segs[idx][0], cur) || ptsClose2D(segs[idx][1], cur)) {
					return idx
				}
			}
		}
	}
	return -1
}

// farEndpoint returns the segment endpoint farther from cur (the one to continue to).
func farEndpoint(seg [2][2]float64, cur [2]float64) [2]float64 {
	if math.Hypot(seg[0][0]-cur[0], seg[0][1]-cur[1]) <= math.Hypot(seg[1][0]-cur[0], seg[1][1]-cur[1]) {
		return seg[1]
	}
	return seg[0]
}
