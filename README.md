# DEADBEA7

Beat Grid, BPM, Cue, Key and Phrase detection for dance music: a headless, bit-exact re-implementation of rekordbox 7.2.14's track analysis in pure Go, for macOS and Linux.

## Status

Ported from the proof of concept, [DEADBEA7-v0](https://github.com/DEADBA5E/DEADBEA7-v0), and complete: every stage of rekordbox's default analysis (beat grid and BPM, key, phrase / song structure, auto cues) for MP3, FLAC and M4A/MP4 input.

On the 16 tracks of the Creative Commons WIRED CD, the pure-Go backend reproduces rekordbox exactly: grid (every beat), BPM, PQT2, key, PSSI and auto-cue rows, 16/16 each, and its result is identical to the rekordbox backend's on all 16. The proof of concept matched a 1038-track collection the same way.

## Usage

```sh
go install github.com/DEADBA5E/DEADBEA7/cmd/deadbea7@latest

deadbea7 analyze track.mp3 other.flac        # one JSON object per file
deadbea7 analyze -tags -range 2 track.m4a    # add the ANLZ tags; BPM range 48-95
deadbea7 analyze -backend rekordbox track.mp3
deadbea7 compare track.mp3                   # both backends, per-field match
deadbea7 corpus -n 100                       # score against your rekordbox collection
deadbea7 assets -out assets                  # export the weights and tables from rekordbox
```

`analyze` flags: `-backend go|rekordbox`, `-range N` (rekordbox's BPM range setting, 1 = 70-180 by default ... 10 = 128-255), `-tags` (base64 `pqtz`, `pqt2`, `pssi`), `-no-key`, `-no-phrase`, `-no-cue`, `-prior-key K` (the key code a re-analyzed track already had, which rekordbox writes into PSSI). The output, whose JSON schema is [contract/analyze.schema.json](contract/analyze.schema.json):

```json
{"bpm":125.84,"beats":[[2,12584,470,470748],[3,12584,947,947573],...],
 "cues":[{"InFrame":285,"InMpegAbs":18491,"InMpegFrame":142,"InMsec":1901,"Kind":1},...],
 "key":{"code":3,"name":"C"},"path":"Spoon_-_05_-_Revenge.mp3",
 "phrase":{"end_beat":307,"entries":[{"beat":1,"kind":1},...],"mood":2}}
```

`beats` are `[beat in bar, BPM×100, ms, µs]`. `cues` are the auto cues' `djmdCue` fields; the others are the same for every auto cue (`OutMsec` -1, `Color` 255, `ColorTableIndex` 0, `Comment` `CUE(Auto)`), so they are left out.

`compare` exits non-zero when the backends disagree. `corpus` walks rekordbox's analysis files (`~/Library/Pioneer/rekordbox/share/PIONEER/USBANLZ`, `-share`), finds each track's audio by its file name under `-music` (default `~/Music`; ANLZ files only record the name, and the full path is in the encrypted database, so tracks whose name isn't unique are skipped) and scores the `go` backend's grid (exact, exact under another BPM range, or different) and phrase against them, as TSV. Key and cues live only in rekordbox's encrypted database, so `corpus` does not score them.

From Go:

```go
r, err := analyze.File(ctx, "track.mp3", analyze.Options{})          // pure Go
r, err := analyze.File(ctx, "track.mp3", analyze.Options{Backend: analyze.Rekordbox, NoCue: true})
fmt.Println(r.BPM, r.Key.Name, len(r.Beats), r.Cues)
```

## How it works

The `analyze` package returns one `Result` for an audio file from either of two backends:

- `go`: the pure-Go implementation, and the default. Runs anywhere.
- `rekordbox`: runs the installed app's own analysis code headlessly, without its GUI or database (macOS arm64 only). Used to compare against and to test the `go` backend.

rekordbox's model weights and lookup tables are read from a local install (`/Applications/rekordbox 7/rekordbox.app`, or `RB_APP`), from a pack exported with `deadbea7 assets` (`RB_ASSETS`), or embedded with `-tags embedassets`; this repository contains no rekordbox code, binaries or weights. [doc/spec/00-overview.md](doc/spec/00-overview.md) walks through the pipeline and links the reverse-engineering notes for every stage.

The goldens are rekordbox 7.2.14's output. The rekordbox backend verifies its addresses against 7.2.20.0354, the version installed on the reference Mac, whose analysis still matches the 7.2.14 goldens exactly.

## Setup

Install Go (the version in `go.mod` or newer), then:

```sh
go install tool   # installs god, which rebuilds itself from cmd/god here
god hooks install
god test -short
```

`god test -short` needs no data and is what CI runs. `god test` adds the heavy exactness tests, which skip with a reason when their data is missing:

- a rekordbox 7 install (weights and tables) for every whole-track test, and rekordbox 7.2.20.0354 on macOS arm64 for the rekordbox backend;
- the WIRED CD audio: `RB_WIRED`, `~/Downloads/The_WIRED_CD_Rip_Sample_Mash_Share-2769`, or a download from the [Internet Archive](https://archive.org/details/The_WIRED_CD_Rip_Sample_Mash_Share-2769) into your cache directory (made only when a test needs it and rekordbox is installed, or with `RB_WIRED_DOWNLOAD=1`);
- optionally the proof of concept's stage dumps (`RB_STAGES`, or `.cache/stages`) for the deepest per-stage comparisons.

With rekordbox and the audio, any Mac can verify exactness on its own: the expected results are committed in `internal/golden` and listed in [contract/golden.txt](contract/golden.txt). See [doc/spec/00-overview.md](doc/spec/00-overview.md#test-tiers-and-the-data-they-need) for every tier. See [DEADBA5E/tools](https://github.com/DEADBA5E/tools) for the god workflow: hooks, reviews and contract approvals.

## License

`internal/audio/mpg123` is a Go port of libmpg123 1.15.3 and is licensed under the LGPL-2.1 (its [LICENSE](internal/audio/mpg123/LICENSE) and [AUTHORS](internal/audio/mpg123/AUTHORS.mpg123)); a program that links it must let its users replace that part. The WIRED CD tracks used by the tests are Creative Commons licensed and are downloaded, never committed.
