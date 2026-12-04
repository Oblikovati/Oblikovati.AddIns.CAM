/* SPDX-License-Identifier: GPL-2.0-only */
/* C ABI over the vendored Clipper2 integer polygon-clipping engine (BSL-1.0, see COPYING.clipper
   and NOTICE.md). Polygon sets cross the boundary flattened: `coords` holds 3 int64 per point
   (x,y,z interleaved — compiled with USINGZ), `counts` holds the point count of each of `npaths`
   paths. Every out array is malloc'd and freed by the caller with obk_clipper_free_i /
   obk_clipper_free_ll. */
#ifndef OBK_CLIPPER_WRAPPER_H
#define OBK_CLIPPER_WRAPPER_H

#ifdef __cplusplus
extern "C" {
#endif

/* obk_clipper_boolean clips a subject path set against a clip path set.
     clip_type   : 0=intersection 1=union 2=difference 3=xor
     fill_type   : 0=evenOdd 1=nonZero 2=positive 3=negative
     subj_closed : 1=closed polygons, 0=open polylines
     return_open : 0=closed solution, 1=open solution
     z_mode      : 0=default (new intersections Z=0), 1=propagate Z=1 if any incident edge has Z=1
   Returns result path count (>=0), or -1 on failure. */
int obk_clipper_boolean(int clip_type, int fill_type,
                        const long long *subj, const int *subj_counts, int n_subj, int subj_closed,
                        const long long *clip, const int *clip_counts, int n_clip,
                        int return_open, int z_mode,
                        int **out_counts, long long **out_coords);

/* obk_clipper_offset insets/outsets a path set by `delta` integer units.
     join_type  : 0=square 1=round 2=miter
     end_type   : 0=closedPolygon 1=closedLine 2=openButt 3=openSquare 4=openRound
     preserve_z : 1=preserve collinear vertices & propagate Z=1 across offset corners
   Returns result path count (>=0), or -1 on failure. */
int obk_clipper_offset(const long long *paths, const int *counts, int npaths,
                       int join_type, int end_type, double delta,
                       double miter_limit, double arc_tolerance, int preserve_z,
                       int **out_counts, long long **out_coords);

/* obk_clipper_simplify resolves self-intersections in a closed polygon set via Union. */
int obk_clipper_simplify(const long long *paths, const int *counts, int npaths, int fill_type,
                         int **out_counts, long long **out_coords);

/* obk_clipper_simplify_path simplifies a single open or closed polyline via Clipper2 SimplifyPath. */
int obk_clipper_simplify_path(const long long *path, int count, double epsilon, int is_closed,
                              int **out_counts, long long **out_coords);

/* obk_clipper_path_intersect_area intersects ONE subject path (open or closed per is_closed) with
   a closed-area path set, returning open sub-paths inside the area preserving traversal direction
   and rejoining closed-seam splits. */
int obk_clipper_path_intersect_area(const long long *subj, int subj_count, int is_closed,
                                    const long long *obj, const int *obj_counts, int n_obj,
                                    int **out_counts, long long **out_coords);

void obk_clipper_free_i(int *p);
void obk_clipper_free_ll(long long *p);

#ifdef __cplusplus
}
#endif

#endif /* OBK_CLIPPER_WRAPPER_H */
