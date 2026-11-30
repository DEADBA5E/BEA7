//go:build cgo && (linux || darwin)

package m4a

/*
#cgo linux LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <stdio.h>

// FFmpeg is loaded at run time; only long-stable entry points and struct prefixes are used:
// AVCodecParameters {codec_type, codec_id, codec_tag, extradata, extradata_size},
// AVPacket {buf, pts, dts, data, size}, AVFrame {data[8], linesize[8], extended_data, width, height,
// nb_samples, format}.
static void *(*f_find_decoder_by_name)(const char *);
static void *(*f_alloc_context3)(const void *);
static int (*f_open2)(void *, const void *, void *);
static void *(*f_parameters_alloc)(void);
static int (*f_parameters_to_context)(void *, const void *);
static void (*f_parameters_free)(void **);
static int (*f_send_packet)(void *, const void *);
static int (*f_receive_frame)(void *, void *);
static void (*f_free_context)(void **);
static void (*f_flush_buffers)(void *);
static void *(*f_packet_alloc)(void);
static void (*f_packet_free)(void **);
static void *(*f_frame_alloc)(void);
static void (*f_frame_free)(void **);
static void *(*f_mallocz)(size_t);
static int (*f_opt_set_int)(void *, const char *, int64_t, int);
static void (*f_log_set_level)(int);

static int ff_load(const char *codec, const char *util, char *err, size_t n) {
	void *c = dlopen(codec, RTLD_NOW | RTLD_LOCAL), *u = dlopen(util, RTLD_NOW | RTLD_LOCAL);
	if (!c || !u) { snprintf(err, n, "%s", dlerror()); return -1; }
#define S(h, v, s) if (!(*(void **)&v = dlsym(h, s))) { snprintf(err, n, "missing %s", s); return -1; }
	S(c, f_find_decoder_by_name, "avcodec_find_decoder_by_name") S(c, f_alloc_context3, "avcodec_alloc_context3")
	S(c, f_open2, "avcodec_open2") S(c, f_parameters_alloc, "avcodec_parameters_alloc")
	S(c, f_parameters_to_context, "avcodec_parameters_to_context") S(c, f_parameters_free, "avcodec_parameters_free")
	S(c, f_send_packet, "avcodec_send_packet") S(c, f_receive_frame, "avcodec_receive_frame")
	S(c, f_free_context, "avcodec_free_context") S(c, f_flush_buffers, "avcodec_flush_buffers")
	S(c, f_packet_alloc, "av_packet_alloc") S(c, f_packet_free, "av_packet_free")
	S(u, f_frame_alloc, "av_frame_alloc") S(u, f_frame_free, "av_frame_free") S(u, f_mallocz, "av_mallocz")
	S(u, f_opt_set_int, "av_opt_set_int") S(u, f_log_set_level, "av_log_set_level")
	f_log_set_level(-8); // AV_LOG_QUIET
	return 0;
}

typedef struct { void *ctx, *pkt, *frm; unsigned char *pbuf; int pcap; } ff_t;

static int ff_open(ff_t *f, const char *decoder, const unsigned char *asc, int ascn) {
	const void *codec = f_find_decoder_by_name(decoder);
	if (!codec) return -1;
	f->ctx = f_alloc_context3(codec);
	void *par = f_parameters_alloc();
	*(int *)par = 1;                 // AVMEDIA_TYPE_AUDIO
	*((int *)par + 1) = 86018;       // AV_CODEC_ID_AAC
	unsigned char *ex = f_mallocz(ascn + 64);
	memcpy(ex, asc, ascn);
	*(unsigned char **)((char *)par + 16) = ex;
	*(int *)((char *)par + 24) = ascn;
	int e = f_parameters_to_context(f->ctx, par);
	f_parameters_free(&par);
	if (e < 0) return e;
	if ((e = f_open2(f->ctx, codec, NULL)) < 0) return e;
	f->pkt = f_packet_alloc();
	f->frm = f_frame_alloc();
	return 0;
}

// ff_decode sends one packet (NULL = flush) and appends all frames as interleaved float to out.
// format: 8 = AV_SAMPLE_FMT_FLTP, 3 = FLT, 7 = S32P (aac_fixed), 1 = S16, 6 = S16P.
static int ff_decode(ff_t *f, const unsigned char *data, int size, float *out, int cap, int ch, int *fmt) {
	if (data) {
		if (f->pcap < size + 64) { f->pbuf = realloc(f->pbuf, size + 64); f->pcap = size + 64; }
		memcpy(f->pbuf, data, size); memset(f->pbuf + size, 0, 64);
		*(unsigned char **)((char *)f->pkt + 24) = f->pbuf;
		*(int *)((char *)f->pkt + 32) = size;
	}
	int e = f_send_packet(f->ctx, data ? f->pkt : NULL);
	if (e < 0 && e != -541478725) return e; // AVERROR_EOF
	int n = 0;
	for (;;) {
		e = f_receive_frame(f->ctx, f->frm);
		if (e < 0) break;
		int ns = *(int *)((char *)f->frm + 112), fm = *(int *)((char *)f->frm + 116);
		unsigned char **ext = *(unsigned char ***)((char *)f->frm + 96);
		*fmt = fm;
		for (int i = 0; i < ns && n < cap; i++, n++)
			for (int c = 0; c < ch; c++) {
				float v = 0;
				switch (fm) {
				case 8: v = ((float *)ext[c])[i]; break;
				case 3: v = ((float *)ext[0])[i * ch + c]; break;
				case 7: v = (float)((int32_t *)ext[c])[i] / 2147483648.0f; break;
				case 6: v = (float)((int16_t *)ext[c])[i] / 32768.0f; break;
				case 1: v = (float)((int16_t *)ext[0])[i * ch + c] / 32768.0f; break;
				}
				out[n * ch + c] = v;
			}
	}
	return n;
}

static void ff_close(ff_t *f) {
	if (f->frm) f_frame_free(&f->frm);
	if (f->pkt) f_packet_free(&f->pkt);
	if (f->ctx) f_free_context(&f->ctx);
	free(f->pbuf);
}
*/
import "C"

import (
	"math"
	"os"
	"runtime"
	"sync"
	"unsafe"

	"github.com/cockroachdb/errors"
)

var (
	ffOnce sync.Once
	ffErr  error
)

func ffCandidates(env string, names []string) []string {
	if p := os.Getenv(env); p != "" {
		return []string{p}
	}
	return names
}

func ffLoad(codec, util string) error {
	ffOnce.Do(func() {
		cs, us := []string{codec}, []string{util}
		if codec == "" {
			cs = ffCandidates("RB_LIBAVCODEC", []string{"libavcodec.so.62", "libavcodec.so.61", "libavcodec.so.60",
				"libavcodec.so.59", "libavcodec.so.58", "libavcodec.so", "/opt/homebrew/lib/libavcodec.dylib", "libavcodec.dylib"})
		}
		if util == "" {
			us = ffCandidates("RB_LIBAVUTIL", []string{"libavutil.so.60", "libavutil.so.59", "libavutil.so.58",
				"libavutil.so.57", "libavutil.so.56", "libavutil.so", "/opt/homebrew/lib/libavutil.dylib", "libavutil.dylib"})
		}
		ffErr = errors.New("m4a: no usable libavcodec/libavutil (set RB_LIBAVCODEC, RB_LIBAVUTIL)")
		var buf [512]C.char
		for i, c := range cs {
			u := us[min(i, len(us)-1)]
			cc, cu := C.CString(c), C.CString(u)
			r := C.ff_load(cc, cu, &buf[0], C.size_t(len(buf)))
			C.free(unsafe.Pointer(cc))
			C.free(unsafe.Pointer(cu))
			if r == 0 {
				ffErr = nil
				return
			}
		}
	})
	return ffErr
}

type ffDecoder struct {
	f      C.ff_t
	info   *Info
	data   []byte
	asc    []byte
	name   string
	ch     int
	rate   float64
	pkt    int
	fifo   []float32
	outbuf []float32
	fmt    C.int
}

func (b FFmpeg) Open(path string, data []byte, info *Info) (Decoder, error) {
	if err := ffLoad(b.Codec, b.Util); err != nil {
		return nil, err
	}
	c := parseASC(info.ASC)
	if c.aot != 2 {
		return nil, errors.Newf("m4a/ffmpeg: AAC object type %d (only LC cores are decoded)", c.aot)
	}
	name := b.Decoder
	if name == "" {
		name = "aac"
	}
	d := &ffDecoder{info: info, data: data, asc: coreASC(info.ASC), name: name, ch: c.ch, rate: float64(c.sr)}
	if d.ch < 1 || d.ch > 2 {
		d.ch = info.Channels
	}
	return d, nil
}

func (d *ffDecoder) Format() (float64, int, int) { return d.rate, 1024, d.ch }

func (d *ffDecoder) SetOutputRate(rate int) error {
	if float64(rate) != d.rate {
		return errors.Newf("m4a/ffmpeg: output rate %d != core rate %g", rate, d.rate)
	}
	return nil
}

func (d *ffDecoder) Reset(packet int) {
	if d.f.ctx != nil {
		C.ff_close(&d.f)
		d.f = C.ff_t{}
	}
	cn := C.CString(d.name)
	defer C.free(unsafe.Pointer(cn))
	if e := C.ff_open(&d.f, cn, (*C.uchar)(unsafe.Pointer(&d.asc[0])), C.int(len(d.asc))); e < 0 {
		d.f = C.ff_t{}
	}
	d.pkt = packet
	d.fifo = d.fifo[:0]
}

func (d *ffDecoder) Decode(frames int) []int16 {
	if d.f.ctx == nil {
		return nil
	}
	need := frames * d.ch
	for len(d.fifo) < need && d.pkt < len(d.info.Frames) {
		fr := d.info.Frames[d.pkt]
		d.pkt++
		if fr.Offset < 0 || fr.Offset+int64(fr.Size) > int64(len(d.data)) || fr.Size == 0 {
			continue
		}
		if cap(d.outbuf) < 8192*d.ch {
			d.outbuf = make([]float32, 8192*d.ch)
		}
		p := d.data[fr.Offset : fr.Offset+int64(fr.Size)]
		n := int(C.ff_decode(&d.f, (*C.uchar)(unsafe.Pointer(&p[0])), C.int(len(p)),
			(*C.float)(unsafe.Pointer(&d.outbuf[0])), 8192, C.int(d.ch), &d.fmt))
		if n > 0 {
			d.fifo = append(d.fifo, d.outbuf[:n*d.ch]...)
		}
	}
	k := min(need, len(d.fifo))
	if k == 0 {
		return nil
	}
	out := make([]int16, k)
	for i, v := range d.fifo[:k] {
		out[i] = toS16(v)
	}
	d.fifo = d.fifo[k:]
	return out
}

func toS16(v float32) int16 {
	// ! Half away from zero is closest to AudioConverter: 0.147% of samples off, 0.159% with half-even.
	x := math.Round(float64(v) * 32768)
	switch {
	case x > 32767:
		return 32767
	case x < -32768:
		return -32768
	}
	return int16(x)
}

func (d *ffDecoder) Close() {
	if d.f.ctx != nil {
		C.ff_close(&d.f)
	}
	runtime.KeepAlive(d.data)
}
