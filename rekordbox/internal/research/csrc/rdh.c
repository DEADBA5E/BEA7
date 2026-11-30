// rdh <file> <decodeSR> <out.f32> [start count] : PcmReaderTemplate<Float2>(path, sr, -1, 0xd55, 0, nullptr) as
// madmom::analyze does; getStreamAt(pos, L, R, <=512) loop; writes interleaved float32 L,R.
#include <dlfcn.h>
#include <mach-o/dyld.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <unistd.h>
#include <malloc/malloc.h>
static uintptr_t base;
#define F(addr) ((void*)(base + ((uintptr_t)(addr) - 0x100000000ULL)))
int main(int argc, char **argv) {
  void *h = dlopen(getenv("LIBRB") ? getenv("LIBRB") : "@executable_path/librb.dylib", RTLD_NOW | RTLD_LOCAL);
  if (!h) { fprintf(stderr, "dlopen: %s\n", dlerror()); return 1; }
  for (uint32_t i = 0; i < _dyld_image_count(); i++)
    if (strstr(_dyld_get_image_name(i), "/librb")) base = (uintptr_t)_dyld_get_image_header(i);
  if (argc >= 2 && !strcmp(argv[1], "srctab")) { // rdh srctab <in> <out> <file> : SamplingFunctionSRC<Float2>::init coefficient dump
    char *o = calloc(1, 0x40);
    ((void (*)(void*))F(0x1028b00d0))(o);
    int ok = ((int (*)(void*, int, int))F(0x1028b02a4))(o, atoi(argv[2]), atoi(argv[3]));
    char *d = *(char**)(o + 8);
    int up = *(int*)(d + 0x900), down = *(int*)(d + 0x904);
    fprintf(stderr, "init=%d up=%d down=%d\n", ok, up, down);
    FILE *f = fopen(argv[4], "wb");
    fwrite(*(void**)(d + 0x10), 4, up, f);
    fwrite(*(void**)(d + 0x18), 8, (long)up * 29, f);
    fclose(f);
    return 0;
  }
  if (argc >= 2 && !strcmp(argv[1], "srccalc")) { // rdh srccalc <in> <out> n... : calcOutputNum / calcInputNum on a fresh instance
    char *o = calloc(1, 0x40);
    ((void (*)(void*))F(0x1028b00d0))(o);
    ((int (*)(void*, int, int))F(0x1028b02a4))(o, atoi(argv[2]), atoi(argv[3]));
    void **vt = *(void***)o;
    for (int i = 4; i < argc; i++) {
      int n = atoi(argv[i]);
      int co = ((int (*)(void*, int))vt[7])(o, n), ci = ((int (*)(void*, int))vt[5])(o, n);
      printf("n=%d calcOutputNum=%d calcInputNum=%d\n", n, co, ci);
    }
    return 0;
  }
  if (argc >= 2 && !strcmp(argv[1], "srcconv")) { // rdh srcconv <in> <out> <nin> <nout> : convertSpecifyingOutputNum on zeros, print consumed + state
    char *o = calloc(1, 0x40);
    ((void (*)(void*))F(0x1028b00d0))(o);
    ((int (*)(void*, int, int))F(0x1028b02a4))(o, atoi(argv[2]), atoi(argv[3]));
    void **vt = *(void***)o;
    int nin = atoi(argv[4]), nout = atoi(argv[5]);
    float *in = calloc(2 * nin + 64, 4), *out = calloc(2 * nout + 64, 4);
    char *d = *(char**)(o + 8);
    printf("before p=%d base=%d w=%d\n", *(int*)(d+0x908), *(int*)(d+0x90c), *(int*)(d+0x910));
    int got = ((int (*)(void*, float*, float*, int))vt[4])(o, in, out, nout);
    printf("consumed=%d p=%d base=%d w=%d\n", got, *(int*)(d+0x908), *(int*)(d+0x90c), *(int*)(d+0x910));
    return 0;
  }
  if (argc < 4) return 2;
  int sr = atoi(argv[2]);
  void *js[2] = {0};
  ((void (*)(void*, const char*))F(0x1024d75f8))(js, argv[1]); // String(CharPointer_UTF8)
  char *r = calloc(1, 0x2a8 + 64);
  ((void (*)(void*, void*, int, int, int, int, void*))F(0x1028746cc))(r, js, sr, -1, 0xd55, 0, 0);
  int len = *(int*)(r + 0x1f8);
  void *own = r + 0x1d8;
  int ch = ((int (*)(void*))F(0x10287cc30))(own);
  int fsr = ((int (*)(void*))F(0x10287c75c))(own);
  int br = ((int (*)(void*))F(0x10287caf0))(own);
  int bs = ((int (*)(void*))F(0x10287c9b0))(own);
  if (getenv("RDH_SCAN")) { // which reader does the default factory chain pick?
    void *fac = ((void *(*)(void))F(0x102872084))();
    uintptr_t *o = ((uintptr_t *(*)(void*, void*, int))F(0x102871e84))(fac, js, 1);
    static const struct { unsigned long vt; const char *n; } V[] = {
      {0x10534fad0,"FileReadAac"},{0x10534f9e8,"FileReadMp3"},{0x10534fd08,"FileReadMp4"},{0x10534f900,"FileReadAlac"},
      {0x10534f7d0,"FileReadFMP4"},{0x10534f690,"FileReadFlac"},{0x1053501c0,"FileReadWav"},{0x10534f4d0,"FileReadAiff"},
      {0x1053500e0,"FileReadRbsc"},{0x1053502a0,"iPodReader"},{0x105352f48,"DummyReader"},{0x105351970,"PcmAudioFormatReader"},{0x10534ffa0,"FileReadOgg"}};
    const char *nm = "?";
    if (o) for (unsigned k = 0; k < sizeof V / sizeof *V; k++) if (o[0] == (uintptr_t)F(V[k].vt + 0x10)) nm = V[k].n;
    fprintf(stderr, "factory reader: %p vt=%#lx %s\n", (void*)o, o ? (unsigned long)(o[0] - base + 0x100000000ULL) : 0, nm);
  }
  long start = 0, count = len;
  if (argc >= 6) { start = atol(argv[4]); count = atol(argv[5]); }
  fprintf(stderr, "len=%d ch=%d fileSR=%d bitrate=%d bits=%d\n", len, ch, fsr, br, bs);
  float *L = calloc(count + 1, 4), *R = calloc(count + 1, 4), *bl = calloc(512, 4), *brr = calloc(512, 4);
  long got = 0;
  while (got < count) {
    int k = count - got < 512 ? (int)(count - got) : 512;
    int n = ((int (*)(void*, int, float*, float*, int))F(0x102877edc))(r, (int)(start + got), bl, brr, k);
    if (n < 1) break;
    memcpy(L + got, bl, 4 * n); memcpy(R + got, brr, 4 * n); got += n;
  }
  fprintf(stderr, "read=%ld\n", got);
  FILE *f = fopen(argv[3], "wb");
  for (long i = 0; i < got; i++) { fwrite(L + i, 4, 1, f); fwrite(R + i, 4, 1, f); }
  fclose(f);
  printf("%d %d %d %d %d %ld\n", len, ch, fsr, br, bs, got);
  fflush(stdout); _exit(0);
}
