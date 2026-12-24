# DEADBEA7

Beat Grid, BPM, Cue, Key and Phrase detection for dance music: a headless, bit-exact re-implementation of rekordbox 7.2.14's track analysis in pure Go, for macOS and Linux.

## Analyze a file

```sh
go install github.com/DEADBA5E/DEADBEA7/cmd/deadbea7@latest
deadbea7 analyze -json Spoon_-_05_-_Revenge.mp3
```

It prints one JSON object per file, on one line (formatted and shortened here; the full track has 310 beats, and the ANLZ tags with the grid, phrases and waveforms, `pqtz` to `pwvc` in base64, are left out):

```json
{
  "bpm": 125.84,
  "beats": [[2, 12584, 470, 470748], [3, 12584, 947, 947573], [4, 12584, 1424, 1424399], [1, 12584, 1901, 1901224], ...],
  "cues": [
    {"InFrame": 285, "InMpegAbs": 18491, "InMpegFrame": 142, "InMsec": 1901, "Kind": 1},
    {"InFrame": 70, "InMpegAbs": 2372, "InMpegFrame": 35, "InMsec": 470, "Kind": 2},
    {"InFrame": 13445, "InMpegAbs": 1289785, "InMpegFrame": 6722, "InMsec": 89634, "Kind": 3},
    {"InFrame": 14589, "InMpegAbs": 1432422, "InMpegFrame": 7294, "InMsec": 97263, "Kind": 5}
  ],
  "key": {"code": 3, "name": "C"},
  "loudness": {"auto_gain_db": 1.679740954681039, "gain": 1.2133527, "lufs": -11.679740954681039, "peak": 1, "sample_peak": 1},
  "path": "Spoon_-_05_-_Revenge.mp3",
  "phrase": {
    "end_beat": 307,
    "entries": [{"beat": 1, "kind": 1}, {"beat": 16, "kind": 2}, {"beat": 36, "kind": 3}, {"beat": 56, "kind": 8},
                {"beat": 104, "kind": 4}, {"beat": 144, "kind": 9}, {"beat": 152, "kind": 9}, {"beat": 168, "kind": 2},
                {"beat": 188, "kind": 5}, {"beat": 204, "kind": 2}, {"beat": 276, "kind": 10}],
    "mood": 2
  }
}
```

These are the values rekordbox shows and stores for the track:

- `bpm`: the track's BPM, as in rekordbox's collection.
- `beats`: the beat grid, one `[beat in bar 1-4, BPM×100, ms, µs]` per beat. This is the ANLZ `PQTZ` tag; here the first downbeat is at 1.901 s.
- `key`: rekordbox's key `code` (0-23) and its `name`.
- `phrase`: the song structure (ANLZ `PSSI`). `mood` is 1 high, 2 mid or 3 low, and each entry starts a phrase at a beat number; `end_beat` closes the last one. The `kind` numbers depend on the mood: for mid, 1 is Intro, 2-7 Verse 1-6, 8 Bridge, 9 Chorus and 10 Outro, so this track goes Intro, Verse 1, Verse 2, Bridge, Verse 3, Chorus, … Outro. See [Deep Symmetry's ANLZ notes](https://djl-analysis.deepsymmetry.org/rekordbox-export-analysis/anlz.html#song-structure-tag) for the high and low names.
- `cues`: the auto cues, as rekordbox's `CUE(Auto)` hot cues. `Kind` is the hot cue slot (1, 2, 3, 5 = A-D), `InMsec` its position, and `InFrame`, `InMpegFrame`, `InMpegAbs` the frame and MPEG offsets rekordbox stores with it. The fields rekordbox stores identically for every auto cue (`OutMsec` -1, `Color` 255, `ColorTableIndex` 0, `Comment` `CUE(Auto)`) are left out.
- `loudness`: rekordbox's loudness analysis and auto gain. `lufs` is the integrated loudness (EBU R128 over rekordbox's sampling of the track: every 2 s block on tracks under 30 s, fewer on longer ones), `sample_peak` the sample peak, and `auto_gain_db` the gain rekordbox applies for its -10 LUFS target. `gain` (10^(auto_gain_db/20)) and `peak` are the float32 values rekordbox stores in master.db (`djmdMixerParam`).

## The command line

```sh
deadbea7 analyze ~/Music                       # analyze what is new or changed, into the folder's library
deadbea7 analyze -engine rekordbox ~/Music     # add a second engine's results
deadbea7 compare ~/Music                       # tagged BPM and key against every engine's results
deadbea7 use rekordbox ~/Music/track.mp3       # make another engine's result the current one
deadbea7 analyze -json track.mp3               # print the result above instead of saving it
```

Results are saved in a [CDB](https://github.com/DEADBA5E/CDB) library, a `.cdb` file, with the beat grid, key, cues, phrases, loudness, waveforms and rekordbox's ANLZ files. Give `analyze` a music folder, an audio file or a `.cdb`:

- A `.cdb` is updated in place.
- A folder uses the library in it, or one in a folder above it that covers it, and otherwise gets a new `main.cdb`.
- An audio file outside a library gets a sidecar next to it, `track.mp3.cdb`.

Each run first picks up files and playlists that were added, changed or moved, then analyzes only the tracks that need it, so it can be stopped and run again at any time. Several tracks are analyzed at once. Each engine's results are kept side by side; the first is current until `use` picks another or the file changes. Analyses imported from a rekordbox device are never replaced.

Every command's help is in [contract/cli.txt](contract/cli.txt), and the JSON schema in [contract/analyze.schema.json](contract/analyze.schema.json).

Two tools for working on the engines run from this repository: `go run ./cmd/corpus` scores the `go` engine against every analyzed track of your rekordbox collection as TSV (it decrypts `master.db`, read-only, into a temporary copy with the key every rekordbox install shares), and `go run ./cmd/assets DIR` exports rekordbox's weights and tables for `RB_ASSETS`.

From Go:

```go
r, err := analyze.File(ctx, "track.mp3", analyze.Options{})          // pure Go
r, err = analyze.File(ctx, "track.mp3", analyze.Options{Backend: analyze.Rekordbox, NoCue: true})
fmt.Println(r.BPM, r.Key.Name, len(r.Beats), r.Cues)
```

## How it works

The `analyze` package returns one `Result` for an audio file from a backend:

- `go`: the pure-Go implementation, and the default. Runs anywhere, in-process.
- `rekordbox`: runs the installed app's own analysis code headlessly, without its GUI or database (macOS arm64 only). Used to compare against and to test the `go` backend. It runs as a plugin, `deadbea7-backend-rekordbox`: `go install github.com/DEADBA5E/DEADBEA7/cmd/deadbea7-backend-rekordbox@latest`.
- Plugins: any executable `deadbea7-backend-NAME` in `$DEADBEA7_PLUGIN_PATH`, next to `deadbea7` or on `$PATH` is the backend `NAME`. Plugins speak the gRPC protocol in [contract/backend.proto](contract/backend.proto) through [hashicorp/go-plugin](https://github.com/hashicorp/go-plugin), so they can be written in any language. A Go plugin is a `main` that calls `plugin.Serve` with a `backend.Backend`, and `backendtest.Run` checks it against the goldens. See [doc/spec/18-backends.md](doc/spec/18-backends.md).

rekordbox's model weights and lookup tables are read from a local install (`/Applications/rekordbox 7/rekordbox.app`, or `RB_APP`), from a pack exported with `go run ./cmd/assets DIR` (`RB_ASSETS`), or embedded with `-tags embedassets`; this repository contains no rekordbox code, binaries or weights. [doc/spec/00-overview.md](doc/spec/00-overview.md) walks through the pipeline and links the reverse-engineering notes for every stage.

The goldens are rekordbox 7.2.14's output. The rekordbox backend finds the app's functions by symbol name and runs only on versions whose analysis has matched those goldens exactly: 7.2.19.0342 and 7.2.20.0354.

## Setup

Install Go (the version in `go.mod` or newer), then:

```sh
go install tool   # installs god, which rebuilds itself from cmd/god here
god hooks install
god test -short
```

`god test -short` needs no data and is what CI runs. `god test` adds the heavy exactness tests, which skip with a reason when their data is missing:

- a rekordbox 7 install (weights and tables) for every whole-track test, and rekordbox 7.2.19.0342 or 7.2.20.0354 on macOS arm64 for the rekordbox backend;
- the WIRED CD audio: `RB_WIRED`, `~/Downloads/The_WIRED_CD_Rip_Sample_Mash_Share-2769`, or a download from the [Internet Archive](https://archive.org/details/The_WIRED_CD_Rip_Sample_Mash_Share-2769) into your cache directory (made only when a test needs it and rekordbox is installed, or with `RB_WIRED_DOWNLOAD=1`);
- optionally recorded dumps of rekordbox's intermediate stages (`RB_STAGES`, or `.cache/stages`) for the deepest per-stage comparisons.

With rekordbox and the audio, any Mac can verify exactness on its own: the expected results are committed in `internal/golden` and listed in [contract/golden.txt](contract/golden.txt). See [doc/spec/00-overview.md](doc/spec/00-overview.md#test-tiers-and-the-data-they-need) for every tier. See [DEADBA5E/C0DE](https://github.com/DEADBA5E/C0DE) for the god workflow: hooks, reviews and contract approvals.

## License

`engines/go/audio/mpg123` is a Go port of libmpg123 1.15.3 and is licensed under the LGPL-2.1 (its [LICENSE](engines/go/audio/mpg123/LICENSE) and [AUTHORS](engines/go/audio/mpg123/AUTHORS.mpg123)); a program that links it must let its users replace that part. The WIRED CD tracks used by the tests are Creative Commons licensed and are downloaded, never committed.
