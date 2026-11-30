// ssah: drive the app's own analyzer::SongStructureAnalyze (phrase analysis) on raw PCM.
//   ssah <pcm_s16_stereo> <sr> <total> <bpm100> <firstms> <beatpos> <key> <flagC1> <flagC2> <out.bin>
// Mirrors CBeatAnalyzeThread::analyze @0x100153bd8..0x1001540ac (see doc/spec/10-phrase.md):
//   new(0x1d78) + ctor @0x100441730; Initialize @0x100441dc8(total, sr, bpm100, firstms, beatpos, key,
//   beatOnly=0, b0, b1, &shared_ptr<Result>); chunks of floor(sr*128/75) through Analyze_AB @0x100441fe8
//   until state>2, then the whole file again through Analyze_CD @0x100442340 until state>4.
// out.bin: i32 state, i32 n, then result header ints [0x00..0x1c], then 11 arrays of n int32
// (+0x20 .. +0x70), then the raw 0x1d78-byte object.
#include <dlfcn.h>
#include <mach-o/dyld.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <stdbool.h>
#include <unistd.h>
#include <malloc/malloc.h>
void probe_init(uintptr_t); void probe_fini(void); void trace_init(uintptr_t); void trace_fini(void);
static uintptr_t base;
#define F(addr) ((void*)(base + ((uintptr_t)(addr) - 0x100000000ULL)))
static void *slurp(const char *p, long *n) { FILE *f = fopen(p, "rb"); if (!f) { perror(p); exit(1); }
  fseek(f, 0, SEEK_END); *n = ftell(f); rewind(f);
  void *d = malloc(*n + 16); fread(d, 1, *n, f); fclose(f); return d; }
typedef bool (*init_t)(void*, int, int, int, int, int, int, bool, bool, bool, void*);
// SSA_SNAP=<file>: after every Analyze_* call that changes the state (and at the end) append
//   u32 magic 'SNAP', i32 state, i32 call#, obj[0x1d78], u32 nblk, nblk x (u32 off, u32 size, bytes)
// where blocks are the malloc blocks pointed to by 8-aligned words of the object (malloc_size > 0).
static FILE *snapf;
static void snap(char *ss, int call) {
  if (!snapf) return;
  uint32_t m = 0x50414e53; int st = *(int*)(ss + 0xa0);
  fwrite(&m, 4, 1, snapf); fwrite(&st, 4, 1, snapf); fwrite(&call, 4, 1, snapf); fwrite(ss, 1, 0x1d78, snapf);
  uint32_t nblk = 0;
  for (int o = 0; o + 8 <= 0x1d78; o += 8) { void *p = *(void**)(ss + o); if (p && malloc_size(p)) nblk++; }
  fwrite(&nblk, 4, 1, snapf);
  for (uint32_t o = 0; o + 8 <= 0x1d78; o += 8) { void *p = *(void**)(ss + o); size_t z;
    if (p && (z = malloc_size(p))) { uint32_t zz = (uint32_t)z; fwrite(&o, 4, 1, snapf); fwrite(&zz, 4, 1, snapf); fwrite(p, 1, z, snapf); } }
  fflush(snapf);
}
typedef int (*ana_t)(void*, const float*, const float*, int);
int main(int argc, char **argv) {
  void *h = dlopen(getenv("LIBRB") ? getenv("LIBRB") : "@executable_path/librb.dylib", RTLD_NOW | RTLD_LOCAL);
  if (!h) { fprintf(stderr, "dlopen: %s\n", dlerror()); return 1; }
  for (uint32_t i = 0; i < _dyld_image_count(); i++)
    if (strstr(_dyld_get_image_name(i), "/librb")) base = (uintptr_t)_dyld_get_image_header(i);
  if (getenv("TRACE")) trace_init(base); else probe_init(base);
  if (argc < 11) { fprintf(stderr, "usage\n"); return 2; }
  long nb; int16_t *pcm = slurp(argv[1], &nb);
  int sr = atoi(argv[2]), total = atoi(argv[3]), bpm = atoi(argv[4]), firstms = atoi(argv[5]),
      beatpos = atoi(argv[6]), key = atoi(argv[7]), c1 = atoi(argv[8]), c2 = atoi(argv[9]);
  long avail = nb / 4;
  char *ss = calloc(1, 0x1d78 + 64);
  ((void (*)(void*))F(0x100441730))(ss);
  char *res = calloc(1, 0x78 + 64);
  struct { void *p, *c; } sp = { res, 0 };
  bool ok = ((init_t)F(0x100441dc8))(ss, total, sr, bpm, firstms, beatpos, key, 0, c1, c2, &sp);
  fprintf(stderr, "init=%d block=%d\n", ok, *(int*)(ss + 0xbc));
  if (!ok) return 3;
  int chunk = (int)(((long)sr * 128) / 75);
  float *fl = malloc(4L * chunk), *fr = malloc(4L * chunk);
  int ncall = 0;
  if (getenv("SSA_SNAP")) { snapf = fopen(getenv("SSA_SNAP"), "wb"); snap(ss, 0); }
  for (int pass = 0; pass < 2; pass++) {
    ana_t fn = (ana_t)F(pass ? 0x100442340 : 0x100441fe8);
    if (pass && !(*(int*)(ss + 0xa0) >= 3 && ss[0xc0])) break;
    int lim = pass ? 4 : 2;
    for (long pos = 0; pos < total;) {
      long n = total - pos < chunk ? total - pos : chunk;
      for (long i = 0; i < n; i++) {
        long j = pos + i; fl[i] = j < avail ? pcm[2 * j] : 0; fr[i] = j < avail ? pcm[2 * j + 1] : 0; }
      int st0 = *(int*)(ss + 0xa0);
      fn(ss, fl, fr, (int)n); ncall++;
      pos += n;
      int st = *(int*)(ss + 0xa0);
      if (st != st0 || (getenv("SSA_SNAP_ALL") && atoi(getenv("SSA_SNAP_ALL")) == ncall)) snap(ss, ncall);
      if (st > lim || st < 0) break;
    }
    fprintf(stderr, "pass %d state=%d\n", pass, *(int*)(ss + 0xa0));
  }
  FILE *f = fopen(argv[10], "wb");
  int st = *(int*)(ss + 0xa0), n = *(int*)res;
  fwrite(&st, 4, 1, f); fwrite(&n, 4, 1, f); fwrite(res, 4, 8, f);
  for (int k = 0; k < 11; k++) {
    int *a = *(int**)(res + 0x20 + 8 * k);
    for (int i = 0; i < n; i++) { int v = a ? a[i] : -1; fwrite(&v, 4, 1, f); } }
  fwrite(ss, 1, 0x1d78, f);
  fclose(f);
  snap(ss, -1); if (snapf) fclose(snapf);
  probe_fini(); trace_fini(); fflush(0); _exit(0);   // skip the app's static destructors
}
