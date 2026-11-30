// ! SPDX-License-Identifier: LGPL-2.1-only

package main

// ! Offsets in struct mpg123_handle_struct of a 1.15.3 --with-cpu=generic build, which the bundled
// ! arm64 library shares (doc/spec/08-mpg123.md §6).
const (
	handleDecwin     = 0x2470
	handleGainpow2   = 0x2aec
	handleMuls       = 0x30d4
	handleShortLimit = 0x28f4
)

// ! unsorted: the order of tables.bin
var staticTables = []struct {
	name  string
	count int
}{
	{"ispow", 8207}, {"aa_ca", 8}, {"aa_cs", 8}, {"win", 4 * 36}, {"win1", 4 * 36},
	{"COS9", 9}, {"COS6_1", 1}, {"COS6_2", 1}, {"tfcos36", 9}, {"tfcos12", 3},
	{"cos9", 3}, {"cos18", 3}, {"tan1_1", 16}, {"tan2_1", 16}, {"tan1_2", 16}, {"tan2_2", 16},
	{"pow1_1", 32}, {"pow2_1", 32}, {"pow1_2", 32}, {"pow2_2", 32},
	{"cos64", 16}, {"cos32", 8}, {"cos16", 4}, {"cos8", 2}, {"cos4", 1},
}

func silentStream() []byte {
	const frame = 417
	var s []byte
	for range 32 {
		f := make([]byte, frame)
		copy(f, []byte{0xff, 0xfb, 0x90, 0x00})
		s = append(s, f...)
	}
	return s
}
