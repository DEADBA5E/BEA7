// wch <audio> <outdir> : analyzer::WaveCreator alone on CBeatAnalyzeThread's reader and feed (doc/spec/16-waveform-color.md).
// Prints the reader facts and WaveCreator's constructor state, then writes its buffers to <outdir>:
// filt.bin (18 BandPassFilter {b0 b1 b2 a0 a1 a2} doubles), ms12.bin / ms10.bin / ms6.bin (per-ms entries before
// createWave), whole.bin (1200 x 6 floats), czoom.bin (u16 per entry), b3whole.bin (3600 B), coef.bin (3 x u16),
// b3zoom.bin (3 B per entry), meta.json (the facts above), pcm.bin (the fed int16 L,R interleaved).  WCH_FZ=0 disables FPCR.FZ.
#include <dlfcn.h>
#include <mach-o/dyld.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <unistd.h>

static uintptr_t base;
#define F(addr) ((void*)(base + ((uintptr_t)(addr) - 0x100000000ULL)))

static void *open_reader(void *js, int sr) {
  char *r = calloc(1, 0x2a8 + 64);
  ((void (*)(void*, void*, int, int, int, int, void*))F(0x1028746cc))(r, js, sr, -1, 0xd55, 0, 0);
  return r;
}
#define OWN(r) ((char*)(r) + 0x1d8)

static void put(const char *dir, const char *name, const void *p, size_t n) {
  char path[4096];
  snprintf(path, sizeof path, "%s/%s", dir, name);
  FILE *f = fopen(path, "wb");
  if (!f) { perror(path); exit(1); }
  if (n) fwrite(p, 1, n, f);
  fclose(f);
}

int main(int argc, char **argv) {
  if (argc < 3) { fprintf(stderr, "usage: wch <audio> <outdir>\n"); return 2; }
  dup2(2, 1);
  void *h = dlopen(getenv("LIBRB") ? getenv("LIBRB") : "@executable_path/librb.dylib", RTLD_NOW | RTLD_LOCAL);
  if (!h) { fprintf(stderr, "dlopen: %s\n", dlerror()); return 1; }
  for (uint32_t i = 0; i < _dyld_image_count(); i++)
    if (strstr(_dyld_get_image_name(i), "/librb")) base = (uintptr_t)_dyld_get_image_header(i);
  if (!getenv("WCH_FZ") || atoi(getenv("WCH_FZ"))) {
    uint64_t r; __asm__ volatile("mrs %0, fpcr" : "=r"(r)); r |= 1u << 24; __asm__ volatile("msr fpcr, %0" :: "r"(r)); }
  void *js[2] = {0};
  ((void (*)(void*, const char*))F(0x1024d75f8))(js, argv[1]);
  void *rd = open_reader(js, 0);
  int fsr = ((int (*)(void*))F(0x10287c75c))(OWN(rd)), sr = fsr;
  int rsr0 = *(int*)((char*)rd + 0x1e8);
  if (fsr != 44100 && fsr != 48000) { sr = fsr % 8000 == 0 ? 48000 : 44100; rd = open_reader(js, sr); }
  int len = *(int*)((char*)rd + 0x1f8), rsr = *(int*)((char*)rd + 0x1e8);
  if (len < 2) { fprintf(stderr, "reader: no samples\n"); return 3; }
  unsigned total = (unsigned)len - 1;
  int16_t *s16l = calloc(total + 512, 2), *s16r = calloc(total + 512, 2);
  for (unsigned pos = 0; pos < total;) {
    int k = total - pos < 512 ? (int)(total - pos) : 512;
    int n = ((int (*)(void*, int, short*, short*, int))F(0x102877c80))(rd, (int)pos, s16l + pos, s16r + pos, k);
    if (n < 1) break;
    pos += n;
  }
  char *wc = calloc(1, 0x8560 + 64);
  ((void (*)(void*, void*, unsigned long))F(0x100d62df4))(wc, rd, (unsigned long)(2 * sr));
  long nms = *(long*)(wc + 0x688);
  unsigned ncz = *(unsigned*)(wc + 0x670);
  char meta[1024];
  int ml = snprintf(meta, sizeof meta, "{\"file_sr\": %d, \"sr\": %d, \"reader_sr0\": %d, \"reader_sr\": %d, \"length\": %d, \"wc_sr\": %d, \"nms\": %ld, \"ncz\": %u, \"a\": %d, \"b\": %d}\n",
         fsr, sr, rsr0, rsr, len, *(int*)(wc + 0x690), nms, ncz, *(int*)(wc + 0x660), *(int*)(wc + 0x664));
  put(argv[2], "meta.json", meta, ml);
  int16_t *pcm = malloc(4L * total);
  for (unsigned i = 0; i < total; i++) { pcm[2 * i] = s16l[i]; pcm[2 * i + 1] = s16r[i]; }
  put(argv[2], "pcm.bin", pcm, 4L * total);
  double filt[18][6];
  for (int i = 0; i < 18; i++) memcpy(filt[i], wc + 0x30 + 0x58 * i + 8, 48);
  put(argv[2], "filt.bin", filt, sizeof filt);
  int chunk = 2 * sr;
  float *fl = malloc(4L * chunk), *fr = malloc(4L * chunk);
  for (unsigned pos = 0; pos < total;) {
    int n = total - pos < (unsigned)chunk ? (int)(total - pos) : chunk;
    for (int i = 0; i < n; i++) { fl[i] = s16l[pos + i]; fr[i] = s16r[pos + i]; }
    ((void (*)(void*, float*, float*, unsigned long))F(0x100d64a4c))(wc, fl, fr, (unsigned long)n);
    pos += n;
  }
  put(argv[2], "ms12.bin", *(void**)(wc + 0x6a0), 12 * nms);
  put(argv[2], "ms10.bin", *(void**)(wc + 0x6a8), 10 * nms);
  put(argv[2], "ms6.bin", *(void**)(wc + 0x6b0), 6 * nms);
  ((void (*)(void*, int, int, int, int))F(0x100d62efc))(wc, 1, 1, 1, 1);
  put(argv[2], "whole.bin", wc + 0x6b8, 1200 * 6 * 4);
  put(argv[2], "czoom.bin", *(void**)(wc + 0x678), 2L * ncz);
  put(argv[2], "b3whole.bin", wc + 0x7738, 3600);
  put(argv[2], "coef.bin", wc + 0x8548, 6);
  put(argv[2], "b3zoom.bin", *(void**)(wc + 0x8558), 3L * *(unsigned*)(wc + 0x8550));
  return 0;
}
