//go:build darwin && arm64 && cgo

// ! SPDX-License-Identifier: LGPL-2.1-only

package main

/*
#include <dlfcn.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

static void *lib;

static const char *gen_open(const char *path) {
	lib = dlopen(path, RTLD_NOW | RTLD_LOCAL);
	return lib ? NULL : dlerror();
}

static uintptr_t gen_init(void) {
	int (*init)(void) = (int (*)(void))dlsym(lib, "mpg123_init");
	if (!init) return 0;
	init();
	return (uintptr_t)init;
}

static uintptr_t gen_handle(const unsigned char *in, size_t n) {
	void *(*create)(const char *, int *) = (void *(*)(const char *, int *))dlsym(lib, "mpg123_new");
	int (*feed)(void *) = (int (*)(void *))dlsym(lib, "mpg123_open_feed");
	int (*decode)(void *, const unsigned char *, size_t, unsigned char *, size_t, size_t *) =
		(int (*)(void *, const unsigned char *, size_t, unsigned char *, size_t, size_t *))dlsym(lib, "mpg123_decode");
	static unsigned char out[1 << 20];
	size_t got;
	int r, it = 0;
	if (!create || !feed || !decode) return 0;
	void *m = create(NULL, NULL);
	feed(m);
	r = decode(m, in, n, out, sizeof out, &got);
	while (r != -1 && r != -10 && it++ < 50) r = decode(m, NULL, 0, out, sizeof out, &got);
	return (uintptr_t)m;
}

static void gen_read(uintptr_t addr, void *dst, size_t n) { memcpy(dst, (const void *)addr, n); }
*/
import "C"

import (
	"encoding/binary"
	"strconv"
	"unsafe"

	"github.com/cockroachdb/errors"
)

func dumpTables(lib, nm string) ([]byte, error) {
	cpath := C.CString(lib)
	defer C.free(unsafe.Pointer(cpath))
	if e := C.gen_open(cpath); e != nil {
		return nil, errors.Newf("gen: dlopen: %s", C.GoString(e))
	}
	syms := map[string]uint64{}
	for _, s := range parseSymbols(nm) {
		syms[s.name] = s.addr
	}
	initAddr := uint64(C.gen_init())
	if initAddr == 0 || syms["_mpg123_init"] == 0 {
		return nil, errors.New("gen: mpg123_init not found")
	}
	base := initAddr - syms["_mpg123_init"]
	find := func(name string) (uint64, bool) {
		for _, v := range []string{name, "_" + name, "INT123_" + name, "_INT123_" + name} {
			if a, ok := syms[v]; ok {
				return a, true
			}
		}
		return 0, false
	}
	read := func(addr uint64, n int) []byte {
		b := make([]byte, n)
		C.gen_read(C.uintptr_t(addr), unsafe.Pointer(&b[0]), C.size_t(n))
		return b
	}
	var out []byte
	for _, t := range staticTables {
		if a, ok := find(t.name); ok {
			out = append(out, read(base+a, 4*t.count)...)
			continue
		}
		for k := range t.count {
			a, ok := find(t.name + "." + strconv.Itoa(k))
			if !ok {
				return nil, errors.Newf("gen: table %s not found", t.name)
			}
			out = append(out, read(base+a, 4)...)
		}
	}
	stream := silentStream()
	h := uint64(C.gen_handle((*C.uchar)(unsafe.Pointer(&stream[0])), C.size_t(len(stream))))
	if h == 0 {
		return nil, errors.New("gen: mpg123_new failed")
	}
	decwin := binary.LittleEndian.Uint64(read(h+handleDecwin, 8))
	if decwin == 0 {
		return nil, errors.New("gen: no decwin: handle layout mismatch")
	}
	out = append(out, read(decwin, 4*(512+32))...)
	out = append(out, read(h+handleGainpow2, 4*(256+118+4))...)
	out = append(out, read(h+handleMuls, 4*27*64)...)
	out = append(out, read(h+handleShortLimit, 4*9*14)...)
	return out, nil
}
