# 18 — Analysis backends and plugins

A backend turns an audio file into rekordbox's analysis: the beat grid, key, phrases, auto cues,
waveforms and loudness. `analyze.File` picks one by name and converts its answer into the one
`analyze.Result`. Three backends ship with DEADBEA7, and all go through the same interface, so the
interface is tested by the backends we rely on before anyone else writes one:

| Name        | Runs as                                                    | Implementation |
|-------------|------------------------------------------------------------|----------------|
| `go`        | in-process (default), or the plugin `deadbea7-backend-go`  | `pipeline.DefaultBackend()` |
| `rekordbox` | the plugin `deadbea7-backend-rekordbox` only               | `rekordbox.Backend()` (`13-full-harness.md`) |
| `ml`        | the plugin `deadbea7-backend-ml` only                      | `ml.New()`, below |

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
`contract/backend.proto` (package `deadbea7.backend.v1`): whole-track `Analyze` and the per-stage
calls below. go-plugin and gRPC are linked only by
`backend/plugin` and the programs that use it; the stage packages and `backend` don't depend on them.

**Discovery** (`plugin.Find`, `plugin.List`): the first executable `deadbea7-backend-<name>` (or
`.exe`) in, in order, the directories of `$DEADBEA7_PLUGIN_PATH`, the directory of the running
program, then `$PATH`. Names containing a path separator are rejected. `deadbea7 backends` lists
`go` and every plugin found, with each one's `Info` or the error starting it.

**Process model**:

- The host starts a plugin on first use and keeps it for the life of the host process. Calls are
  concurrent: gRPC multiplexes them over one connection, and `deadbea7 analyze -j N` sends N at once.
  A plugin that can't analyze concurrently must serialize internally.
- The plugin exits when the host kills it (`Close`). On Unix it also exits on its own within a
  second of its parent process dying (`plugin.Serve` polls the parent pid, which changes when the
  parent dies); on Windows the parent pid never changes, so an orphaned plugin there keeps running.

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
- When the backend serves every per-stage call, the same 16 tracks through `Compose(b, nil, nil)`.

`TestConformance` runs the suite on `go` in-process, the `go` plugin and the `rekordbox` plugin, plus
the mixed composition above. All of them pass all 16 tracks. [V] `backendtest.Plugins` builds this checkout's plugins into `.cache/plugins`
and puts them first on `$DEADBEA7_PLUGIN_PATH`, so tests always run the plugins of the code under
test. The `analyze` tests reach `rekordbox` the same way. CI (`-short`, no rekordbox, no audio) runs
the transport tests in `backend/plugin`:

- A fake backend served by the test binary itself.
- Round trips of every result field, including infinities, a subnormal float32 and an empty map.
- Request fields, errors, deadlines, cancellation while other calls continue, eight concurrent
  calls, an 8 MiB response, and discovery.

A third-party plugin is checked with `deadbea7 compare -a go -b <name> FILE...`, or with a Go test
that calls `backendtest.Run` on `plugin.Open(path)`.

## Per-stage calls

Besides whole-track `Analyze`, a backend can serve each stage as its own call
(`backend.Stager`, the RPCs `Decode`, `Beats`, `Key`, `Phrase`, `Cues`, `Waveform`, `Loudness`,
`Release`). `Info.Calls` lists the ones it implements (`STAGE_DECODE` for `Decode`); the others
answer gRPC `Unimplemented`, which the client turns into `backend.ErrUnimplemented`.

| Call       | Input                                   | Output |
|------------|-----------------------------------------|--------|
| `Decode`   | audio path, directory for the PCM file  | `Audio`: PCM file path, source path |
| `Beats`    | `Audio`, BPM range                      | `Grid`: BPM×100, beats |
| `Key`      | `Audio`, `Grid`                         | key code or none |
| `Phrase`   | `Audio`, `Grid`, prior key              | `PSSI` tag or none |
| `Cues`     | `Audio`, `Grid`, `PSSI`                 | auto cues |
| `Waveform` | `Audio`                                 | waveform tags |
| `Loudness` | `Audio`                                 | loudness |
| `Release`  | `Audio`                                 | (the backend drops what it kept for it) |

Each stage takes exactly the upstream results rekordbox's own stage uses, so stages from different
backends compose. Cues need only the mood and each phrase's beat and kind, which `PSSI` holds
(`cue.Input.UsePhrases`). The Go backend serves every call; `rekordbox` serves none, because
`fullh` runs the app's whole analysis and can't take a grid from outside.

**Shared PCM**: `Decode` writes the decoded track to a file. Every backend's stage calls read that
file, so all of them analyze the same bits whoever decoded:

- The file is in the DEADBEA7 PCM format (`pipeline.WritePCM`/`ReadPCM`), all little-endian:

  ```
  "DB7PCM\0\x01"   magic, 8 bytes
  u32 reader_sr      the reader's own rate (WaveCreator's, 13-aac.md §6)
  u32 flags          bit 0: the ML reader is the legacy reader
  stream legacy      the reader of CBeatAnalyzeThread (legacy beats, key, phrase, cue, waveforms, loudness)
  stream ml          madmom's reader, absent when flag bit 0 is set

  stream: u32 channels (1|2), u32 sr, u32 frames, u32 right (0 none, 1 same as left, 2 follows),
          f32[frames] left, f32[frames] right if right == 2
  ```

- Samples are the decoder's float32 values, bit for bit.
- The Go backend keeps the tracks it decoded or read, by PCM path, until `Release`, so the stage
  calls of one analysis read the file at most once per backend.

**Composition** (`backend.Compose(def, use, cache)`): an `analyze.Backend` that runs:

- the decode and the stages listed in `use` on the backends given there (`use[Decode]` picks the
  decoder);
- everything else on `def`.

It checks every needed call against `Info.Calls` before decoding. The first stage to fail
cancels the others, and its error is the one reported. Cache writes are best effort: a cache that
can't be written doesn't fail the analysis. The decode happens lazily, into
a fresh temp directory that is removed after the analysis, and every backend that touched the
`Audio` gets `Release`. The order matches `pipeline.Engine.Analyze`: waveform and loudness from the
start, beats, then key alongside phrase, then cues. Phrases are analyzed when cues are wanted, even
if phrases are not.

Composed runs are bit-identical to whole-track runs. On all 16 Wired tracks:

- the `go` backend through its own per-stage calls, in-process and as a plugin, matches the goldens
  exactly; [V]
- a mix where the `go` plugin decodes and runs phrase and waveform while the in-process `go`
  backend runs beats, key, cues and loudness on the plugin's PCM file also matches exactly. [V]

**Stage cache** (`backend.Cache`): with a cache, composed runs store each stage's result under
sha256 of:

- the cache format;
- the audio file's sha256;
- the decoder's name and version, since every stage reads its PCM;
- the stage backend's name and version;
- the stage;
- the stage's inputs (BPM range, grid, prior key, `PSSI`).

Values are gob files under `<user cache>/deadbea7/stages/`. They hold no pointers, and presence is
explicit, because gob drops zero values: key code 0 and an all-zero loudness must come back as
values, not as absent. A track whose stages are all cached is not decoded.

Results of development builds are never cached: version empty or containing `(devel)` or
`+dirty`, because their code changes without their version changing. The `go`
backend's version ends in ` assets <id>`, where `assets.Pack.ID` hashes each pinned asset file's
name, size and modification time. A different or upgraded rekordbox install or asset export
therefore misses the cache, and assets that can't be identified (` assets (devel) unidentified`)
are never cached. The module version is DEADBEA7's own, looked up in the running
program's build info, so a program that uses `analyze` as a library also misses the cache when it
upgrades DEADBEA7. A `replace` by a local path counts as a development build.

The cache works through per-stage calls, so it needs a backend that has them. With `rekordbox`,
`-cache` fails before decoding with "rekordbox has no per-stage call for decode".

**Use**:

- `deadbea7 analyze -stage key=NAME` runs one stage on another backend; it's repeatable, and
  `-stage decode=NAME` picks the decoder.
- `-cache` turns on the stage cache.
- Either flag makes the analysis run stage by stage.
- From Go: `analyze.Options.Stages` and `analyze.Options.Cache`.

## Next

- Stages for `rekordbox`: `fullh` entry points that start from a given grid (key, phrase, cue on
  the app's code) would let `rekordbox` serve stage calls and be mixed with others.
- The `rekordbox` plugin is a persistent process, but it still starts one `fullh` per track, which
  loads the app's analysis code each time (`13-full-harness.md`). Keeping one rekordbox runtime
  loaded across tracks needs the app's static analysis state reset between tracks.

## The `ml` backend (`backend/ml`)

`ml` runs csquared's ML engine (`engines/ml`, grafted from
[csquared/DEADBEA7](https://github.com/csquared/DEADBEA7) with its history): BeatNet and Beat This
arbitrated into a grid, and a madmom CNN key. It answers `Beats` and `Key`, whole-track and as
per-stage calls, so `-stage beats=ml` runs every other stage on `go` against the ML grid. It is a
different analyzer, so it does not match the goldens and is not in `TestConformance`; compare it
with `deadbea7 compare -a go -b ml`.

- **Runtime**: the engine's GitHub release, never rebuilt here. On first use the plugin fetches the
  release's `manifest.json`, downloads its platform's archive (`darwin/arm64`, `linux/amd64`, about
  1.7 GB), checks the sha256 and extracts it under `$DEADBEA7_ML_DIR` (default
  `<user cache>/deadbea7/ml/<version>`). The release is pinned (`ml.Release`, with its archives'
  sha256 compiled in); `$DEADBEA7_ML_RELEASE` picks another tag or `latest`, and
  `$DEADCA7_BUNDLE` uses an extracted bundle as is. A pinned release must answer its own tag
  with the compiled-in sha256; versions with path separators or `..` are refused, and so are
  archive entries under a symlink the archive made, hard links to anything but a file already
  extracted, and symlinks that do not resolve inside the bundle. Under `latest` the version is
  the installed bundle's, and empty (not cacheable) until it is installed; a `$DEADCA7_BUNDLE`
  version gets `+dirty`, so its stages are not cached.
- **Client**: the engine's Go client comes from csquared's published module
  (`github.com/csquared/deadalyze`) at the commit grafted under `engines/ml`, not a local
  `replace`, so `go install …@latest` keeps working; bump both together.
- **Request**: the BPM range becomes the engine's `min_bpm`/`max_bpm` (`grid.BPMRangeList`).
  Per-stage calls read `Audio.Source`, not the shared PCM: the engine decodes with its own ffmpeg.
- **Result**: BPM×100 is the engine's BPM rounded; beats keep their number in the bar and whole
  milliseconds (µs remainder 0) on the rekordbox timeline; beats before 0 ms are dropped. The
  Camelot key becomes the key code (8B is C, 8A is A minor).
- **Concurrency**: one engine process at a time; it loads the models on the device itself.
