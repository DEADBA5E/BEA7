# mpg123

A Go port of the parts of mpg123 1.15.3 that rekordbox's MP3 reader uses, with the arithmetic of
the libmpg123 build rekordbox bundles (doc/spec/08-mpg123.md).

This directory, including the generator in `gen/`, is a derivative work of mpg123 1.15.3
(copyright the mpg123 project, Michael Hipp, Thomas Orgis and contributors; see `AUTHORS.mpg123`)
and is licensed under the LGPL-2.1 (`LICENSE`); its tables are dumped from rekordbox's LGPL
libmpg123. The rest of the repository uses it only through the `mp3.Decoder` interface
(`mp3.Decode(data, mpg123.Open)`).

`go generate` here regenerates `dct_gen.go`, `synth_gen.go` and `tables.bin` from an installed
rekordbox 7.2.14 (macOS, cgo, Xcode command line tools).
