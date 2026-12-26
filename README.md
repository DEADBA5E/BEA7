# DEADBEA7

Finds the BPM, beat grid, key, cues and phrases of dance music. It gives the same results as rekordbox 7.2.14, bit for bit, in pure Go on macOS and Linux.

![A track's phrases, 3-band waveform, cues and beat grid, as found by deadbea7](doc/analysis.svg)

*Spoon, "Revenge", from [The WIRED CD](https://archive.org/details/The_WIRED_CD_Rip_Sample_Mash_Share-2769) ([CC Sampling Plus 1.0](http://creativecommons.org/licenses/sampling+/1.0/)), drawn from deadbea7's own results.*

## Motivation

CDJs need a beat grid, waveforms and cues to sync and show a track, and rekordbox is the usual way to make them. It is a desktop app, so a script or a server can't use it. DEADBEA7 does the same analysis from the command line and saves it in an open [CDB](https://github.com/DEADBA5E/CDB) library.

## How it works

```sh
go install github.com/DEADBA5E/DEADBEA7/cmd/deadbea7@latest

deadbea7 analyze ~/Music                    # analyze what is new or changed, into ~/Music/main.cdb
deadbea7 analyze -json track.mp3            # print one track's results instead
deadbea7 analyze -engine rekordbox ~/Music  # add a second engine's results
deadbea7 analyze -fill ~/Music/main.cdb     # only add what the library lacks, replacing nothing
deadbea7 compare ~/Music                    # compare BPM and key across tags and engines
deadbea7 use rekordbox ~/Music/track.mp3    # choose which engine's result is current
```

It needs rekordbox's model weights, which this repository doesn't include. It reads them from rekordbox 7 in `/Applications`, or from a folder named by `RB_ASSETS`; make one on a machine that has rekordbox with `go run ./cmd/assets DIR` in a clone of this repository. Without them, `analyze` still measures loudness and draws the waveforms, and a later run with the weights adds the rest.

Each track goes through these steps:

1. **Decode.** Turn the MP3, FLAC or M4A/MP4 (AAC) file into raw samples.
2. **Beats.** A neural network finds where the beats and bar starts are. From those come the BPM and the *beat grid*, a list of when every beat happens.
3. **Key.** Work out the musical key, so tracks that sound good together are easy to find.
4. **Phrases.** Split the song into parts such as intro, verse, chorus and outro.
5. **Cues.** Put jump points at the useful places, such as the first beat and the chorus.
6. **Loudness and waveforms.** Measure how much to turn the track up or down, and draw the waveforms a CDJ shows.

The code that does this is an *engine*. `go` is the default and runs anywhere. `rekordbox` runs the analysis code of an installed rekordbox (7.2.19.0342 or 7.2.20.0354, on Apple silicon) to check `go` against. Install it with `go install github.com/DEADBA5E/DEADBEA7/cmd/deadbea7-backend-rekordbox@latest`. You can [write your own](doc/spec/18-backends.md) in any language.

[doc/spec/00-overview.md](doc/spec/00-overview.md) explains every step in depth, and [contract/analyze.schema.json](contract/analyze.schema.json) describes the JSON.

### Use it from Go

```go
r, err := analyze.File(ctx, "track.mp3", analyze.Options{})
fmt.Println(r.BPM, r.Key.Name, len(r.Beats), r.Cues)
```

## Development

```sh
go install tool     # god: checks, tests and reviews
god hooks install
god vet
god test -short     # needs no data
god test            # also compares whole tracks with rekordbox's results
```

The full tests need rekordbox 7 and download the WIRED CD; without them they skip and say why. See [the test tiers](doc/spec/00-overview.md#test-tiers-and-the-data-they-need).

## License

[MIT](LICENSE), except the parts listed in [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES). One of them, `engines/go/audio/mpg123`, is a Go port of libmpg123 1.15.3 under the LGPL-2.1; a program that links it must let its users replace that part. This repository contains no rekordbox code, binaries or weights. The WIRED CD tracks used by the tests are Creative Commons licensed and are downloaded, never committed.
