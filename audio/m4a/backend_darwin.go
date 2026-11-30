//go:build darwin && cgo

package m4a

/*
#cgo LDFLAGS: -framework AudioToolbox -framework CoreFoundation
#include <AudioToolbox/AudioToolbox.h>
#include <stdlib.h>
#include <string.h>
#include <signal.h>
#include <pthread.h>
#include <pthread/qos.h>

// State mirrors FileReadMp4 +0x120 (converter), +0x128.. (callback context), +0x160 (packet
// description), +0xb8 (0x800-byte packet buffer), +0x170 (AudioFileID).
typedef struct {
	AudioFileID file;
	AudioConverterRef conv;
	AudioStreamBasicDescription src, dst;
	unsigned long long packet;  // +0x130
	unsigned int fpp;           // +0x14c: src mFramesPerPacket
	unsigned int srcCh;         // +0x15c... (dfmt mChannelsPerFrame)
	unsigned int ch;            // +0x6c
	AudioStreamPacketDescription desc[64];
	unsigned char pbuf[0x40000];
	unsigned *durs;              // frame map Dur (callback: packet size estimate)
	unsigned long long npackets;  // frame map size (callback end test)
	short *out; unsigned int outCap;
} m4a_t;

// m4a_cb is FileReadMp4::converterCallback @0x10284513c. ioNumBytes starts at bytesPerFrame * dur
// and the packet cursor advances by one whatever *ioN came back as. The app's buffers (0x800 bytes,
// one packet description) are enlarged here; AAC asks for one packet per call, so it makes no difference.
static OSStatus m4a_cb(AudioConverterRef c, UInt32 *ioN, AudioBufferList *io, AudioStreamPacketDescription **desc, void *ud) {
	m4a_t *s = ud;
	if (s->packet >= s->npackets) {
		io->mBuffers[0].mDataByteSize = 0; io->mBuffers[0].mData = NULL;
		if (desc) *desc = NULL;
		return 1;
	}
	unsigned dur = s->durs[s->packet];
	if (dur < 2) dur = s->fpp;
	UInt32 bpf = s->ch * 2;
	UInt32 bytes = bpf * dur;
	if (bytes > sizeof s->pbuf) bytes = sizeof s->pbuf;
	if (ioN) {
		UInt32 lim = bpf ? 0x800 / bpf : 0;
		if (lim < *ioN) *ioN = lim;
		if (*ioN > 64) *ioN = 64;
	}
	OSStatus e = AudioFileReadPacketData(s->file, true, &bytes, s->desc, (SInt64)s->packet, ioN, s->pbuf);
	if (e == 0) {
		io->mBuffers[0].mData = s->pbuf;
		io->mBuffers[0].mNumberChannels = s->srcCh;
		io->mBuffers[0].mDataByteSize = bytes;
		if (desc) *desc = s->desc;
		s->packet++;
		return 0;
	}
	io->mBuffers[0].mDataByteSize = 0; io->mBuffers[0].mData = NULL;
	if (desc) *desc = NULL;
	return e;
}

static int m4a_open(const char *path, m4a_t **out, double *rate, unsigned *fpp, unsigned *ch, unsigned *fmt) {
	m4a_t *s = calloc(1, sizeof *s);
	CFURLRef u = CFURLCreateFromFileSystemRepresentation(NULL, (const UInt8 *)path, strlen(path), false);
	OSStatus e = AudioFileOpenURL(u, kAudioFileReadPermission, 0, &s->file);
	CFRelease(u);
	if (e) { free(s); return (int)e; }
	UInt32 sz = sizeof s->src;
	e = AudioFileGetProperty(s->file, kAudioFilePropertyDataFormat, &sz, &s->src);
	if (e) { AudioFileClose(s->file); free(s); return (int)e; }
	*rate = s->src.mSampleRate; *fpp = s->src.mFramesPerPacket; *ch = s->src.mChannelsPerFrame; *fmt = s->src.mFormatID;
	s->fpp = s->src.mFramesPerPacket; s->srcCh = s->src.mChannelsPerFrame;
	*out = s;
	return 0;
}

// m4a_converter is the second half of FileReadMp4::decoderOpen(true) @0x102844c44.
static int m4a_converter(m4a_t *s, int rate, unsigned ch, unsigned bits) {
	s->ch = ch;
	AudioStreamBasicDescription d = {0};
	d.mSampleRate = rate;
	d.mFormatID = kAudioFormatLinearPCM;
	d.mFormatFlags = 0xc; // kAudioFormatFlagIsSignedInteger | kAudioFormatFlagIsPacked (@0x1038f8530)
	d.mBytesPerPacket = ch * 2;
	d.mFramesPerPacket = 1;
	d.mBytesPerFrame = ch * 2;
	d.mChannelsPerFrame = ch;
	d.mBitsPerChannel = bits;
	s->dst = d;
	OSStatus e = AudioConverterNew(&s->src, &s->dst, &s->conv);
	if (e) return (int)e;
	UInt32 csz = 0; UInt32 w = 4;
	AudioFileGetPropertyInfo(s->file, kAudioFilePropertyMagicCookieData, &csz, &w);
	if (csz) {
		void *c = malloc(csz);
		e = AudioFileGetProperty(s->file, kAudioFilePropertyMagicCookieData, &csz, c);
		if (e == 0) e = AudioConverterSetProperty(s->conv, kAudioConverterDecompressionMagicCookie, csz, c);
		free(c);
		if (e) return (int)e;
	}
	AudioFilePacketTableInfo pti; UInt32 psz = sizeof pti;
	if (AudioFileGetProperty(s->file, kAudioFilePropertyPacketTableInfo, &psz, &pti) == 0) {
		AudioConverterPrimeInfo pi = {0, 0};
		e = AudioConverterSetProperty(s->conv, kAudioConverterPrimeInfo, sizeof pi, &pi);
		if (e) return (int)e;
	}
	return 0;
}

static void m4a_reset(m4a_t *s, unsigned long long packet) { AudioConverterReset(s->conv); s->packet = packet; }

// m4a_decode is one FillComplexBuffer call of FileReadMp4::decode; returns int16 samples written.
static int m4a_decode(m4a_t *s, unsigned frames) {
	unsigned need = frames * s->ch;
	if (s->outCap < need) { s->out = realloc(s->out, need * 2); s->outCap = need; }
	AudioBufferList bl;
	bl.mNumberBuffers = 1;
	bl.mBuffers[0].mNumberChannels = 1; // the app passes 1 here (auStack_80 = {1, 1, size, data})
	bl.mBuffers[0].mDataByteSize = need * 2;
	bl.mBuffers[0].mData = s->out;
	UInt32 n = frames;
	OSStatus e = AudioConverterFillComplexBuffer(s->conv, m4a_cb, s, &n, &bl, NULL);
	if (e || n == 0) return 0;
	return (int)(bl.mBuffers[0].mDataByteSize / 2);
}

// m4a_decode_all runs Reset(start) + one m4a_decode(dur) per frame from start until a call yields
// nothing, in a single C call with signals blocked, like the app's reader thread. (Per-packet cgo
// calls from Go gave occasional 1-LSB differences under CPU load; see the note on AudioToolbox.)
static long m4a_decode_all(m4a_t *s, unsigned long long start, short **pcm, int **counts) {
	sigset_t all, old;
	sigfillset(&all);
	pthread_sigmask(SIG_BLOCK, &all, &old);

	m4a_reset(s, start);
	unsigned long long n = s->npackets > start ? s->npackets - start : 0;
	int *cnt = calloc(n + 1, sizeof *cnt);
	size_t cap = 1 << 20, used = 0;
	short *buf = malloc(cap * 2);
	for (unsigned long long j = 0; j < n; j++) {
		unsigned dur = s->durs[start + j];
		if (dur < 2) dur = s->fpp;
		int k = m4a_decode(s, dur);
		if (k <= 0) break;
		if (used + k > cap) { while (used + k > cap) cap *= 2; buf = realloc(buf, cap * 2); }
		memcpy(buf + used, s->out, (size_t)k * 2);
		used += k;
		cnt[j] = k;
	}
	pthread_sigmask(SIG_SETMASK, &old, NULL);
	*pcm = buf; *counts = cnt;
	return (long)n;
}

static void m4a_close(m4a_t *s) {
	if (s->conv) AudioConverterDispose(s->conv);
	if (s->file) AudioFileClose(s->file);
	free(s->out); free(s->durs); free(s);
}

static int m4a_qos_bg(void) { int q = qos_class_self(); pthread_set_qos_class_self_np(QOS_CLASS_BACKGROUND, 0); return q; }
static void m4a_qos_restore(int q) { pthread_set_qos_class_self_np((qos_class_t)q, 0); }
*/
import "C"

import (
	"runtime"
	"unsafe"

	"github.com/cockroachdb/errors"
)

type AudioToolbox struct{}

func DefaultBackend() Backend { return AudioToolbox{} }

type atDecoder struct {
	s    *C.m4a_t
	info *Info
	rate float64
	fpp  int
	ch   int

	pcm  []int16
	cnt  []int
	next int
	off  int
	qos  C.int
}

func aacFormat(id uint32) bool {
	switch id - 0x61616368 {
	case 0, 4, 8, 11:
		return true
	}
	return id == 0x61616320
}

// ! The decoder runs from Open to Close at background QoS on one locked OS thread: AudioToolbox's
// ! AAC decoder has two deterministic output variants (1 LSB apart on ~0.2% of the samples) and
// ! under load on performance cores sometimes gives the second (doc/spec/13-aac.md §8).
func (AudioToolbox) Open(path string, _ []byte, info *Info) (Decoder, error) {
	runtime.LockOSThread()
	q := C.m4a_qos_bg()
	d, err := atOpen(path, info)
	if err != nil {
		C.m4a_qos_restore(q)
		runtime.UnlockOSThread()
		return nil, err
	}
	d.qos = q
	return d, nil
}

func atOpen(path string, info *Info) (*atDecoder, error) {
	cp := C.CString(path)
	defer C.free(unsafe.Pointer(cp))
	var s *C.m4a_t
	var rate C.double
	var fpp, ch, fmtID C.uint
	if e := C.m4a_open(cp, &s, &rate, &fpp, &ch, &fmtID); e != 0 {
		return nil, errors.Newf("m4a: AudioFileOpenURL: OSStatus %d", int32(e))
	}
	if !aacFormat(uint32(fmtID)) {
		C.m4a_close(s)
		return nil, errors.Newf("m4a: source format %08x is not AAC", uint32(fmtID))
	}
	s.npackets = C.ulonglong(len(info.Frames))
	return &atDecoder{s: s, info: info, rate: float64(rate), fpp: int(fpp), ch: int(ch)}, nil
}

func (d *atDecoder) Format() (float64, int, int) { return d.rate, d.fpp, d.ch }

func (d *atDecoder) SetOutputRate(rate int) error {
	fr := d.info.Frames
	d.s.durs = (*C.uint)(C.malloc(C.size_t(4 * len(fr))))
	ds := unsafe.Slice((*C.uint)(d.s.durs), len(fr))
	for i, f := range fr {
		ds[i] = C.uint(f.Dur)
	}
	if e := C.m4a_converter(d.s, C.int(rate), C.uint(d.info.Channels), C.uint(d.info.Bits)); e != 0 {
		return errors.Newf("m4a: AudioConverter setup: OSStatus %d", int32(e))
	}
	return nil
}

func (d *atDecoder) Reset(packet int) {
	var pcm *C.short
	var cnt *C.int
	n := int(C.m4a_decode_all(d.s, C.ulonglong(packet), &pcm, &cnt))
	cs := unsafe.Slice((*C.int)(cnt), n+1)
	d.cnt = make([]int, n)
	total := 0
	for i := range n {
		d.cnt[i] = int(cs[i])
		total += d.cnt[i]
	}
	d.pcm = append([]int16(nil), unsafe.Slice((*int16)(unsafe.Pointer(pcm)), total)...)
	C.free(unsafe.Pointer(pcm))
	C.free(unsafe.Pointer(cnt))
	d.next, d.off = 0, 0
}

func (d *atDecoder) Decode(frames int) []int16 {
	if d.next >= len(d.cnt) || d.cnt[d.next] == 0 {
		return nil
	}
	k := d.cnt[d.next]
	out := d.pcm[d.off : d.off+k : d.off+k]
	d.next++
	d.off += k
	return out
}

func (d *atDecoder) Close() {
	C.m4a_close(d.s)
	C.m4a_qos_restore(d.qos)
	runtime.UnlockOSThread()
}
