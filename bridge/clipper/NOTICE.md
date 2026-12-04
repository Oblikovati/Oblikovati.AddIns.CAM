# Vendored Clipper2 (integer polygon-clipping engine)

This package embeds the **Clipper2** library (`clipper2_engine.cpp`, `clipper2_offset.cpp`,
`clipper2_rectclip.cpp`, and `include/clipper2/*.h`) to drive integer polygon **boolean**
(union / difference / intersection / xor), **offset** (with Z-callbacks and collinear
preservation), and open/closed **path simplification** across the 2.5D milling generators and
the adaptive high-speed-clearing solver. Clipper2 is licensed under the **Boost Software
License 1.0** — see [`COPYING.clipper`](./COPYING.clipper).
Upstream: Angus Johnson, <http://www.angusj.com> (Clipper2 v1.5.4).

The vendored Clipper2 sources keep their original Boost license headers
(`SPDX-License-Identifier: BSL-1.0`). Only the project-owned C-ABI shim (`wrapper.h`,
`wrapper.cpp`) and the Go files carry this project's `GPL-2.0-only` header. The Boost
license is permissive and imposes no copyleft, so static linking into this GPL add-in
is unencumbered.

## Why vendored, and why cgo

The library is compiled directly by cgo (`-std=c++17 -DUSINGZ`), so `go build` needs no CMake
or prebuilt library and the build stays portable across the CI matrix. Compiling with `USINGZ`
adds a 64-bit `z` tag on every `Point64` so finishing-wall tags and open-path vertex ordering
survive boolean and offset operations via native Z-callbacks.

A non-cgo stub (`clipper_stub.go`) returns an error from the engine functions so the rest of
the add-in stays buildable and testable with `CGO_ENABLED=0` (and `js/wasm`); the standalone
predicates (`clipper.go`: Area, Orientation, PointInPolygon, ReversePath, CleanPolygon) are
pure Go and work in every build.
