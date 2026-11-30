# DEADBEA7

Beat Grid, BPM, Cue, Key and Phrase detection for dance music: a headless, bit-exact re-implementation of rekordbox 7.2.14's track analysis in pure Go, for macOS and Linux.

## Status

Being ported from the proof of concept, [DEADBEA7-v0](https://github.com/DEADBA5E/DEADBEA7-v0), which matches rekordbox exactly on beat grid, BPM, key, phrase and auto cue across a 1038-track collection.

## How it works

The `analyze` package returns one result for an audio file, from either of two backends:

- `go`: the pure-Go implementation, and the default. Runs anywhere.
- `rekordbox`: runs the installed app's own analysis code headlessly, without its GUI or database (macOS arm64 only). Used to compare against and to test the `go` backend.

rekordbox's model weights and lookup tables are read from a local install; this repository contains no rekordbox code, binaries or weights.

## Setup

Install Go (the version in `go.mod` or newer), then:

```sh
go install tool   # installs god, which rebuilds itself from cmd/god here
god hooks install
god test -short
```

`god test` runs everything, including exactness tests that need a rekordbox 7.2.14 install and the test audio, and skip without them. See [DEADBA5E/tools](https://github.com/DEADBA5E/tools) for the god workflow: hooks, reviews and contract approvals.
