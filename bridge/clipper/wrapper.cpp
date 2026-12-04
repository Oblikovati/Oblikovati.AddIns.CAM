// SPDX-License-Identifier: GPL-2.0-only

// C-ABI wrapper over the vendored Clipper2 integer polygon-clipping engine (BSL-1.0, see
// COPYING.clipper / NOTICE.md), built with -DUSINGZ so 64-bit Z tags survive booleans and
// offsets with Z-callbacks (#145).

#include "wrapper.h"

#include "clipper2/clipper.h"

#include <cstdlib>
#include <vector>

using namespace Clipper2Lib;

namespace
{
ClipType mapClipType(int v)
{
    switch (v) {
    case 0:
        return ClipType::Intersection;
    case 1:
        return ClipType::Union;
    case 2:
        return ClipType::Difference;
    case 3:
        return ClipType::Xor;
    default:
        return ClipType::NoClip;
    }
}

FillRule mapFillRule(int v)
{
    switch (v) {
    case 0:
        return FillRule::EvenOdd;
    case 1:
        return FillRule::NonZero;
    case 2:
        return FillRule::Positive;
    case 3:
        return FillRule::Negative;
    default:
        return FillRule::EvenOdd;
    }
}

JoinType mapJoinType(int v)
{
    switch (v) {
    case 0:
        return JoinType::Square;
    case 1:
        return JoinType::Round;
    case 2:
        return JoinType::Miter;
    default:
        return JoinType::Round;
    }
}

EndType mapEndType(int v)
{
    switch (v) {
    case 0:
        return EndType::Polygon;
    case 1:
        return EndType::Joined;
    case 2:
        return EndType::Butt;
    case 3:
        return EndType::Square;
    case 4:
        return EndType::Round;
    default:
        return EndType::Polygon;
    }
}

Paths64 toPaths(const long long *coords, const int *counts, int npaths)
{
    Paths64 out(npaths);
    const long long *c = coords;
    for (int i = 0; i < npaths; ++i) {
        out[i].reserve(counts[i]);
        for (int j = 0; j < counts[i]; ++j) {
            out[i].push_back(Point64(static_cast<int64_t>(c[0]), static_cast<int64_t>(c[1]), static_cast<int64_t>(c[2])));
            c += 3;
        }
    }
    return out;
}

int emit(const Paths64 &paths, int **out_counts, long long **out_coords)
{
    int npaths = static_cast<int>(paths.size());
    size_t totalPts = 0;
    for (const Path64 &p : paths) {
        totalPts += p.size();
    }
    int *oc = static_cast<int *>(std::malloc((npaths ? npaths : 1) * sizeof(int)));
    long long *ox = static_cast<long long *>(std::malloc((totalPts ? totalPts * 3 : 1) * sizeof(long long)));
    if (!oc || !ox) {
        std::free(oc);
        std::free(ox);
        return -1;
    }
    long long *x = ox;
    for (int i = 0; i < npaths; ++i) {
        oc[i] = static_cast<int>(paths[i].size());
        for (const Point64 &pt : paths[i]) {
            *x++ = static_cast<long long>(pt.x);
            *x++ = static_cast<long long>(pt.y);
            *x++ = static_cast<long long>(pt.z);
        }
    }
    *out_counts = oc;
    *out_coords = ox;
    return npaths;
}

void zPropagateOne(const Point64 &e1b, const Point64 &e1t,
                   const Point64 &e2b, const Point64 &e2t, Point64 &pt)
{
    if (e1b.z == 1 || e1t.z == 1 || e2b.z == 1 || e2t.z == 1) {
        pt.z = 1;
    }
}

void orderFill(const Point64 &e1b, const Point64 &e1t,
               const Point64 &e2b, const Point64 &e2t, Point64 &p)
{
    // Preserve exact vertex Z when an intersection coincides with a subject vertex (#145).
    if (e1b.z != 0 && e1b.x == p.x && e1b.y == p.y) {
        p.z = e1b.z;
    } else if (e1t.z != 0 && e1t.x == p.x && e1t.y == p.y) {
        p.z = e1t.z;
    } else if (e2b.z != 0 && e2b.x == p.x && e2b.y == p.y) {
        p.z = e2b.z;
    } else if (e2t.z != 0 && e2t.x == p.x && e2t.y == p.y) {
        p.z = e2t.z;
    } else if (e1b.z != 0 && e1t.z != 0) {
        p.z = (e1b.z + e1t.z) / 2;
    } else if (e2b.z != 0 && e2t.z != 0) {
        p.z = (e2b.z + e2t.z) / 2;
    }
}

bool sameEdgeReversed(const Path64 &p, const Path64 &subject)
{
    if (p.size() < 2) {
        return false;
    }
    int64_t edgeIdx = (p[0].z / 2) - 1;
    if (edgeIdx < 0 || static_cast<size_t>(edgeIdx + 1) >= subject.size()) {
        return false;
    }
    double sx = static_cast<double>(subject[edgeIdx + 1].x - subject[edgeIdx].x);
    double sy = static_cast<double>(subject[edgeIdx + 1].y - subject[edgeIdx].y);
    double px = static_cast<double>(p[1].x - p[0].x);
    double py = static_cast<double>(p[1].y - p[0].y);
    return (sx * px + sy * py) < 0;
}
}  // namespace

extern "C" int obk_clipper_boolean(int clip_type, int fill_type,
                                   const long long *subj, const int *subj_counts, int n_subj, int subj_closed,
                                   const long long *clip, const int *clip_counts, int n_clip,
                                   int return_open, int z_mode,
                                   int **out_counts, long long **out_coords)
{
    if (!out_counts || !out_coords || clip_type < 0 || clip_type > 3 || fill_type < 0 || fill_type > 3) {
        return -1;
    }
    if (n_subj <= 0 && n_clip <= 0) {
        return emit(Paths64(), out_counts, out_coords);
    }
    try {
        Clipper64 clpr;
        if (z_mode == 1) {
            clpr.SetZCallback(zPropagateOne);
        }
        if (n_subj > 0) {
            Paths64 sp = toPaths(subj, subj_counts, n_subj);
            if (subj_closed != 0) {
                clpr.AddSubject(sp);
            } else {
                clpr.AddOpenSubject(sp);
            }
        }
        if (n_clip > 0) {
            clpr.AddClip(toPaths(clip, clip_counts, n_clip));
        }
        Paths64 closedSol, openSol;
        if (!clpr.Execute(mapClipType(clip_type), mapFillRule(fill_type), closedSol, openSol)) {
            return -1;
        }
        return emit(return_open ? openSol : closedSol, out_counts, out_coords);
    } catch (...) {
        return -1;
    }
}

extern "C" int obk_clipper_offset(const long long *paths, const int *counts, int npaths,
                                  int join_type, int end_type, double delta,
                                  double miter_limit, double arc_tolerance, int preserve_z,
                                  int **out_counts, long long **out_coords)
{
    if (!out_counts || !out_coords || npaths < 0 || join_type < 0 || join_type > 2 || end_type < 0 || end_type > 4) {
        return -1;
    }
    try {
        double ml = miter_limit > 0 ? miter_limit : 2.0;
        double at = arc_tolerance > 0 ? arc_tolerance : 0.25;
        ClipperOffset co(ml, at, preserve_z != 0);
        if (preserve_z != 0) {
            co.SetZCallback(zPropagateOne);
        }
        if (npaths > 0) {
            co.AddPaths(toPaths(paths, counts, npaths), mapJoinType(join_type), mapEndType(end_type));
        }
        Paths64 result;
        co.Execute(delta, result);
        return emit(result, out_counts, out_coords);
    } catch (...) {
        return -1;
    }
}

extern "C" int obk_clipper_simplify(const long long *paths, const int *counts, int npaths, int fill_type,
                                    int **out_counts, long long **out_coords)
{
    if (!out_counts || !out_coords || npaths < 0 || fill_type < 0 || fill_type > 3) {
        return -1;
    }
    try {
        if (npaths == 0) {
            return emit(Paths64(), out_counts, out_coords);
        }
        Clipper64 clpr;
        clpr.AddSubject(toPaths(paths, counts, npaths));
        Paths64 result;
        if (!clpr.Execute(ClipType::Union, mapFillRule(fill_type), result)) {
            return -1;
        }
        return emit(result, out_counts, out_coords);
    } catch (...) {
        return -1;
    }
}

extern "C" int obk_clipper_simplify_path(const long long *path, int count, double epsilon, int is_closed,
                                         int **out_counts, long long **out_coords)
{
    if (!out_counts || !out_coords || count < 0) {
        return -1;
    }
    try {
        if (count == 0) {
            return emit(Paths64(), out_counts, out_coords);
        }
        Path64 in;
        in.reserve(count);
        const long long *c = path;
        for (int i = 0; i < count; ++i) {
            in.push_back(Point64(static_cast<int64_t>(c[0]), static_cast<int64_t>(c[1]), static_cast<int64_t>(c[2])));
            c += 3;
        }
        Path64 simplified = SimplifyPath(in, epsilon, is_closed != 0);
        Paths64 out;
        if (!simplified.empty()) {
            out.push_back(std::move(simplified));
        }
        return emit(out, out_counts, out_coords);
    } catch (...) {
        return -1;
    }
}

extern "C" int obk_clipper_path_intersect_area(const long long *subj, int subj_count, int is_closed,
                                               const long long *obj, const int *obj_counts, int n_obj,
                                               int **out_counts, long long **out_coords)
{
    if (!out_counts || !out_coords || subj_count < 1) {
        return -1;
    }
    try {
        Path64 subject;
        subject.reserve(subj_count + (is_closed ? 1 : 0));
        const long long *c = subj;
        for (int i = 0; i < subj_count; ++i) {
            subject.push_back(Point64(static_cast<int64_t>(c[0]), static_cast<int64_t>(c[1]), 0));
            c += 3;
        }
        if (is_closed) {
            subject.push_back(subject[0]);
        }
        for (size_t i = 0; i < subject.size(); ++i) {
            subject[i].z = static_cast<int64_t>(i * 2 + 1);
        }

        Paths64 objs = n_obj > 0 ? toPaths(obj, obj_counts, n_obj) : Paths64();
        for (Path64 &p : objs) {
            for (Point64 &pt : p) {
                pt.z = 0;
            }
        }

        Clipper64 clip;
        clip.SetZCallback(orderFill);
        clip.AddOpenSubject(Paths64{subject});
        if (!objs.empty()) {
            clip.AddClip(objs);
        }
        Paths64 closedSol, diff;
        if (!clip.Execute(ClipType::Intersection, FillRule::EvenOdd, closedSol, diff)) {
            return -1;
        }

        // Restore subject traversal direction on each fragment (#145).
        for (Path64 &p : diff) {
            bool fixed = false;
            for (size_t i = 0; i + 1 < p.size(); ++i) {
                if (p[i].z != 0 && p[i + 1].z != 0 && p[i].z != p[i + 1].z) {
                    if (p[i].z > p[i + 1].z) {
                        std::reverse(p.begin(), p.end());
                    }
                    fixed = true;
                    break;
                }
            }
            if (!fixed && p.size() >= 2 && p[0].z == p[1].z && p[0].z > 0 && sameEdgeReversed(p, subject)) {
                std::reverse(p.begin(), p.end());
            }
        }

        Paths64 result;
        if (is_closed) {
            const int64_t zstart = 1;
            const int64_t zend = static_cast<int64_t>(subject.size()) * 2 - 1;
            Path64 startPath, endPath;
            bool haveStart = false, haveEnd = false;
            for (Path64 &p : diff) {
                if (!p.empty() && p.front().z == zstart) {
                    startPath = std::move(p);
                    haveStart = true;
                } else if (!p.empty() && p.back().z == zend) {
                    endPath = std::move(p);
                    haveEnd = true;
                } else {
                    result.push_back(std::move(p));
                }
            }
            if (haveStart && haveEnd) {
                Path64 joined = std::move(endPath);
                for (size_t i = 1; i < startPath.size(); ++i) {
                    joined.push_back(startPath[i]);
                }
                result.push_back(std::move(joined));
            } else {
                if (haveStart) {
                    result.push_back(std::move(startPath));
                }
                if (haveEnd) {
                    result.push_back(std::move(endPath));
                }
            }
        } else {
            result = std::move(diff);
        }

        for (Path64 &p : result) {
            for (Point64 &pt : p) {
                pt.z = 0;
            }
        }
        return emit(result, out_counts, out_coords);
    } catch (...) {
        return -1;
    }
}

extern "C" void obk_clipper_free_i(int *p) { std::free(p); }
extern "C" void obk_clipper_free_ll(long long *p) { std::free(p); }
