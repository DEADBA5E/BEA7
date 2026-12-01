# AGENTS

DEADBEA7 reproduces rekordbox 7.2.14's track analysis (beat grid, BPM, key, phrase, auto cue) bit for bit. The `analyze` package has three backends with the same result type, each engine under `engines/`: `go` (`engines/go`), pure Go and the default; `rekordbox` (`engines/rekordbox`), which runs the installed app's own code headlessly (macOS arm64 only) for comparison; and `ml` (`backend/ml`), which runs csquared's ML engine (`engines/ml`, its own module) and is not held to the goldens. All implement the `backend` interface; `rekordbox` and `ml` run only as plugins over `contract/backend.proto` (doc/spec/18-backends.md).

Every stage is documented in `doc/spec/` (start at `00-overview.md`). Changes must keep both backends matching the goldens in `internal/golden` exactly.

Never commit rekordbox binaries, model weights, decompiled code or audio (test audio under `engines/ml` is the exception). Tests that need them skip with a reason when they're missing; run the full `god test` on a Mac with rekordbox installed before pushing.

Numerics must give identical bits on every platform (doc/spec/14-fp.md): block implicit fused multiply-add with an explicit conversion, `float64(x*y)`, and call `fp.FMA`/`fp.FMA32` where rekordbox fuses; never use `math.Log`, `Exp`, `Sin`, `Pow` and other standard-library transcendentals outside tests (use `fp` or embedded Apple-libm tables); convert floats to ints with `fp.Fcvtzs32`/`Fcvtzs64`, never a bare `int32(x)` on values that may be out of range or NaN. `god vet` rejects the transcendentals and `god test` rejects implicit fusion.

<!-- god -->
Write idiomatic Go.

Write self-documenting code. Don't add verbose code comments or additional documentation.

Comments are rejected by `god vet`. When a comment is truly necessary, prefix it with `// !`.

Commit titles are `area: summary`, where area is a changed package path (enforced by the commit-msg hook). Write commit messages like user-facing release notes: what changes for people using the code and why, not a description of the code changes, which the diff already shows.

Push with `god push`, not `git push`, so reviews reach CI.

When `contract/` or the trust files change, run `god review diff`. If it saves a diff, show the user the diff and its approval id, and ask; only on their yes run `god review approve -diff <id>`, which prompts them to touch their key.
<!-- /god -->
