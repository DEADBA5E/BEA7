# 18 — Analysis backends and plugins

A backend turns an audio file into rekordbox's analysis: the beat grid, key, phrases, auto cues,
waveforms and loudness. `analyze.File` picks one by name and converts its answer into the one
`analyze.Result`. Two backends ship with DEADBEA7, and both go through the same interface, so the
interface is tested by the backends we rely on before anyone else writes one:

| Name        | Runs as                                                    | Implementation |
|-------------|------------------------------------------------------------|----------------|
| `go`        | in-process (default), or the plugin `deadbea7-backend-go`  | `pipeline.DefaultBackend()` |
| `rekordbox` | the plugin `deadbea7-backend-rekordbox` only               | `rekordbox.Backend()` (`13-full-harness.md`) |

Any other name is looked up as a plugin, so a third-party backend is an executable named
`deadbea7-backend-<name>`: `deadbea7 analyze -backend <name>`, `deadbea7 compare -a go -b <name>`.

## Go interface (`backend`)

```go
type Backend interface {
	Analyze(ctx context.Context, r *Request) (*Result, error)
	Close() error
	Info(ctx context.Context) (*Info, error)
}
```

- `Info`: name, version (the module version for `go`, the rekordbox build for `rekordbox`) and the
  stages the backend can analyze. `Beats` is required.
- `Request`: absolute path, BPM range (1–10), prior key, and the stages wanted. The beat grid is
  always analyzed (`Request.Wants(Beats)` is true); every other stage depends on it.
- `Result`: BPM×100, the grid as `grid.DetailedBeatInfo` (ms + µs remainder, beat in bar,
  BPM×100), key code or nil, the `PSSI` tag bytes, the auto cues, the waveform tags by name and the
  `loudness.Result`. These are the values rekordbox stores, not intermediate state; `analyze`
  derives `PQTZ`, `PQT2`, key names and phrase entries (`phrase.ParsePSSI`) itself, identically for
  every backend.
- A backend may return stages it was not asked for; `analyze` drops them.
- `Close` releases the backend; for a plugin it stops the process.

`analyze.Open(name)` returns the shared instance of a backend (starting a plugin on first use) and
`analyze.Close()` stops every started plugin. The CLI calls it on exit.

## Plugins (`backend/plugin`)

Plugins use [hashicorp/go-plugin](https://github.com/hashicorp/go-plugin) over gRPC; the service is
`contract/backend.proto` (package `deadbea7.backend.v1`). go-plugin and gRPC are linked only by
`backend/plugin` and the programs that use it; the stage packages and `backend` don't depend on them.

**Discovery** (`plugin.Find`, `plugin.List`): the first executable `deadbea7-backend-<name>` (or
`.exe`) in, in order, the directories of `$DEADBEA7_PLUGIN_PATH`, the directory of the running
program, then `$PATH`. Names containing a path separator are rejected. `deadbea7 backends` lists
`go` and every plugin found, with each one's `Info` or the error starting it.

**Process model**:

- The host starts a plugin on first use and keeps it for the life of the host process. Calls are
  concurrent: gRPC multiplexes them over one connection, and `deadbea7 analyze -j N` sends N at once.
  A plugin that can't analyze concurrently must serialize internally.
- The plugin exits when the host kills it (`Close`), and on its own within a second of its parent
  process dying (`plugin.Serve` polls the parent pid).

**Handshake**: go-plugin's. The host sets `DEADBEA7_BACKEND=a6f1e5c2-deadbea7-backend` in the
plugin's environment, and the plugin prints `1|1|unix|<socket path>|grpc` on stdout once it's
listening:

- The first field is the go-plugin core protocol version.
- The second is the DEADBEA7 protocol version (`plugin.ProtocolVersion`, 1).

A plugin started by hand, without the cookie, says so and exits. Go plugins call
`plugin.Serve(b)`. A plugin in another language generates code from `contract/backend.proto`,
checks the cookie, serves gRPC on a Unix socket (TCP on Windows) and prints the line. It should
also serve the standard `grpc.health.v1.Health` service for `plugin`, which go-plugin's client
uses to check that the plugin is alive.

**Data**: the request carries the file path, never audio samples. Each backend decodes the file
itself, so a backend's result covers its own decoder. Responses can be large (a two-hour mix's
`PWV5` and `PWV7` alone are about 5 MB), so the host accepts messages up to 1 GiB.

**Errors and cancellation**:

- An error from the backend reaches the host as the error text, prefixed with the plugin's path.
- Cancelling the host's context cancels the RPC, and the plugin's context with it. The host then
  returns `ctx.Err()`.
- The `rekordbox` plugin kills its `fullh` process when its context is cancelled.

**Stderr**: what a plugin writes to its `os.Stderr` reaches the host's stderr through go-plugin's
synced stdio. go-plugin's own log lines are shown from level warn up.

**Validation**: the host rejects beats out of range (beat in bar or BPM×100 above 0xffff, µs above
999) and key codes outside 0–23, rather than truncating them.

## Protocol rules

- `contract/backend.proto` is generated into `contract/` from `backend/plugin/pb/backend.proto` by
  `cmd/contract`. Like the other contract files, changing it needs a signed approval.
- Changes must stay wire-compatible within `v1`: add fields, enum values and RPCs; never renumber,
  retype or reuse them.
- A host calling an RPC that an older plugin lacks gets gRPC `Unimplemented`, which is how new
  RPCs are detected.
- An incompatible change is a new package (`deadbea7.backend.v2`) and a new handshake protocol
  version. go-plugin then refuses mismatched plugins at start with a clear error.
- Units are rekordbox's: BPM×100, positions as ms plus a 0–999 µs remainder, cue rows as in
  `djmdCue` (`11-autocue.md` §7), `gain` and `peak` as the float32 values in `djmdMixerParam`.
- Regenerate the Go code with `go generate ./backend/plugin/pb`. It needs `protoc`; the protoc-gen-go
  plugins are tools in `go.mod`.

## Conformance (`backend/backendtest`)

`backendtest.Run(t, b)` is the suite every backend passes:

- `Info` names the backend and version and lists `Beats`.
- Analyzing a missing file fails.
- Without `-short` and with the Wired CD audio (`internal/fixture`), all 16 tracks match the
  goldens exactly: BPM, `PQTZ`, `PQT2`, key, `PSSI` (prior-key byte masked), auto cues, all eight
  waveform tags and the loudness. [V]

`TestConformance` runs the suite on `go` in-process, the `go` plugin and the `rekordbox` plugin. All
three pass all 16 tracks. [V] `fixture.Plugins` builds this checkout's plugins into `.cache/plugins`
and puts them first on `$DEADBEA7_PLUGIN_PATH`, so tests always run the plugins of the code under
test. The `analyze` tests reach `rekordbox` the same way. CI (`-short`, no rekordbox, no audio) runs
the transport tests in `backend/plugin`:

- A fake backend served by the test binary itself.
- Round trips of every result field, including infinities, a subnormal float32 and an empty map.
- Request fields, errors, deadlines, cancellation while other calls continue, eight concurrent
  calls, an 8 MiB response, and discovery.

A third-party plugin is checked with `deadbea7 compare -a go -b <name> FILE...`, or with a Go test
that calls `backendtest.Run` on `plugin.Open(path)`.

## Next: per-stage calls

v1 analyzes whole tracks: the request names the stages, and the backend runs its own decoder and
every stage. The protocol will grow per-stage RPCs, added to `v1` under the rules above:

1. `Decode(path) → handle`: the backend decodes once and keeps the PCM. A handle refers to a
   memory-mapped temp file of float32 samples plus the decode facts (channels, rates, reader rate),
   so other backends in the same host can read the same PCM without copying it over gRPC.
2. `Beats(handle)`, `Key(handle, grid)`, `Phrase(handle, grid, prior key)`,
   `Cues(handle, grid, phrase)`, `Waveform(handle)`, `Loudness(handle)`: the `pipeline` stage
   interfaces (`Decoder`, `BeatAnalyzer`, …) as RPCs. They take the upstream results as messages,
   so a host can mix stages from different backends: for example the rekordbox key on the Go grid.
3. `Release(handle)`.

With per-stage calls, `pipeline.Engine` can take any stage from any backend, and a stage cache keyed
by (file hash, backend, version, stage, inputs) can skip work across runs. `Info` will list
per-stage support, and a missing RPC answers `Unimplemented`.

The `rekordbox` plugin is a persistent process, but it still starts one `fullh` per track, which loads
the app's analysis code each time (`13-full-harness.md`). Keeping one rekordbox runtime loaded across tracks needs the
app's static analysis state reset between tracks, and is the next step there.
