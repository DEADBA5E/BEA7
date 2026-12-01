// ba2h run <pcm_s16_stereo> <sr> <dumpprefix> <npdata>  : full BALibWrapper run + dump internals
// ba2h focus <pcm_s16_stereo> <sr> <ml.bin> <mlBpm> <out.json> : legacy run + CalcBeatPos_Focus on given ML beats
// ba2h bia <beats.bin> <pdata.bin> <sr> <total>        : BeatInfoAnalyzer::analyze on given inputs
#include <dlfcn.h>
#include <mach-o/dyld.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
void probe_init(uintptr_t); void probe_fini(void);
typedef struct { int pos, numBar, bpm; } BA_BeatInfo;
typedef struct { void *b, *e, *c; } vec;
static uintptr_t base;
#define F(addr) ((void*)(base + ((uintptr_t)(addr) - 0x100000000ULL)))
static void *slurp(const char *p, long *n) { FILE *f = fopen(p, "rb"); fseek(f, 0, SEEK_END); *n = ftell(f); rewind(f);
  void *d = malloc(*n + 16); fread(d, 1, *n, f); fclose(f); return d; }
static void dump(const char *pre, const char *suf, const void *d, long n) { char p[1024]; snprintf(p, sizeof p, "%s%s", pre, suf);
  FILE *f = fopen(p, "wb"); fwrite(d, 1, n, f); fclose(f); }
int main(int argc, char **argv) {
  void *h = dlopen(getenv("LIBRB") ? getenv("LIBRB") : "@executable_path/librb.dylib", RTLD_NOW | RTLD_LOCAL);
  if (!h) { fprintf(stderr, "dlopen: %s\n", dlerror()); return 1; }
  for (uint32_t i = 0; i < _dyld_image_count(); i++)
    if (strstr(_dyld_get_image_name(i), "/librb")) base = (uintptr_t)_dyld_get_image_header(i);
  probe_init(base); atexit(probe_fini);
  if (argc < 2) return 0;
  if (!strcmp(argv[1], "bia")) {
    long nb, np; void *beats = slurp(argv[2], &nb); short *pd = slurp(argv[3], &np);
    int sr = atoi(argv[4]), total = atoi(argv[5]);
    char *bia = calloc(1, 4096);
    ((void (*)(void*))F(0x1011a0860))(bia); *(int*)(bia + 4) = sr;
    vec in = { beats, (char*)beats + nb, (char*)beats + nb }, out = {0};
    struct { int nb; int pad; vec *v; int sr; int pad2; } info = { 6, 0, &in, sr, 0 };
    char hendou = 0, other = 0;
    float bpm = ((float (*)(void*, void*, vec*, int, int, int, int, int, short*, char*, char*))F(0x1011a0a34))
        (bia, &info, &out, total, 4, 16, 12, 0, pd, &hendou, &other);
    fprintf(stderr, "BIA bpm=%.6f (%08x) hendou=%d other=%d nout=%ld\n", bpm, *(uint32_t*)&bpm, hendou, other,
            ((char*)out.e - (char*)out.b) / 24);
    dump(argv[2], ".out", out.b, (char*)out.e - (char*)out.b);
    return 0;
  }
  if (!strcmp(argv[1], "focus")) {   // highPrecisionBeatAnalyze steps 1+3 with the ML beat list from a file
    long nb, nm; int16_t *pcm = slurp(argv[2], &nb); BA_BeatInfo *ml = slurp(argv[4], &nm);
    int sr = atoi(argv[3]), mlBpm = atoi(argv[5]), n = (int)(nm / sizeof *ml); long len = nb / 4; int total = (int)len - 1;
    void *w = calloc(1, 256);
    ((void (*)(void*, int))F(0x101f78d40))(w, 1);
    ((int (*)(void*, int))F(0x101f78d60))(w, 2);
    ((void (*)(void*, int, unsigned long, int, int, int, int, int))F(0x101f78d7c))(w, 0, sr, total, 0x20, 1, 1, 0);
    ((void (*)(void*, int))F(0x101f790e4))(w, 0);
    int chunk = 2 * sr; float *fl = malloc(4 * chunk), *fr = malloc(4 * chunk);
    for (int pos = 0; pos < total;) {
      int k = total - pos < chunk ? total - pos : chunk;
      for (int i = 0; i < k; i++) { fl[i] = pcm[2 * (pos + i)]; fr[i] = pcm[2 * (pos + i) + 1]; }
      ((void (*)(void*, float*, float*, int))F(0x101f78edc))(w, fl, fr, k);
      pos += k;
    }
    char *A = *(char**)((char*)w + 8);
    int bpm = ((int (*)(void*))F(0x101f79000))(w);
    int nbeat = ((int (*)(void*))F(0x101f79030))(w);
    float bpmf = *(float*)(A + 0x48);
    int off = ((int (*)(void*))F(0x101f790c0))(w);
    ((void (*)(void*, int))F(0x101f790e4))(w, 0);
    ((char (*)(void*, BA_BeatInfo*, int, int, BA_BeatInfo*, int, int))F(0x101f79128))(w, 0, nbeat, bpm, ml, n, mlBpm);
    int bpmF = ((int (*)(void*))F(0x101f7916c))(w);
    int nf = ((int (*)(void*))F(0x101f79190))(w);
    BA_BeatInfo *fb = calloc(nf + 8, sizeof *fb);
    ((void (*)(void*, BA_BeatInfo*))F(0x101f791b4))(w, fb);
    FILE *f = fopen(argv[6], "w");
    fprintf(f, "{\"bpm\": %d, \"bpm_f\": %.9g, \"nbeat\": %d, \"offset\": %d, \"focusBpm\": %d, \"flag\": %d, \"focus\": [",
            bpm, bpmf, nbeat, off, bpmF, *((char*)w + 0x10));
    for (int i = 0; i < nf; i++) fprintf(f, "%s[%d,%d,%d]", i ? "," : "", fb[i].pos, fb[i].numBar, fb[i].bpm);
    fprintf(f, "]}\n"); fclose(f);
    return 0;
  }
  long nb; int16_t *pcm = slurp(argv[2], &nb);
  int sr = atoi(argv[3]); long len = nb / 4; int total = (int)len - 1; const char *pre = argv[4]; long npd = atol(argv[5]);
  void *w = calloc(1, 256);
  ((void (*)(void*, int))F(0x101f78d40))(w, 1);
  ((int (*)(void*, int))F(0x101f78d60))(w, 2);
  ((void (*)(void*, int, unsigned long, int, int, int, int, int))F(0x101f78d7c))(w, 0, sr, total, 0x20, 1, 1, 0);
  ((void (*)(void*, int))F(0x101f790e4))(w, 0);
  char *A = *(char**)((char*)w + 8);
  int chunk = 2 * sr; float *fl = malloc(4 * chunk), *fr = malloc(4 * chunk);
  for (int pos = 0; pos < total;) {
    int n = total - pos < chunk ? total - pos : chunk;
    for (int i = 0; i < n; i++) { fl[i] = pcm[2 * (pos + i)]; fr[i] = pcm[2 * (pos + i) + 1]; }
    if (pos + n >= total) {   // snapshot internals right before the final block triggers analyze
      ((void (*)(void*, float*, float*, int))F(0x101f78edc))(w, fl, fr, n - 1);
      vec *c = (vec*)(A + 0xe8); dump(pre, ".cand.bin", c->b, (char*)c->e - (char*)c->b);
      short *pl = *(short**)(A + 0x650 + 0x78); dump(pre, ".pdata_pre.bin", pl, npd * 2);
      fl[0] = fl[n - 1]; fr[0] = fr[n - 1]; pos += n - 1; n = 1;
    }
    ((void (*)(void*, float*, float*, int))F(0x101f78edc))(w, fl, fr, n);
    pos += n;
  }
  vec *c = (vec*)(A + 0xe8); dump(pre, ".cand_post.bin", c->b, (char*)c->e - (char*)c->b);
  short *pl = *(short**)(A + 0x650 + 0x78); dump(pre, ".pdata.bin", pl, npd * 2);
  int bpm = ((int (*)(void*))F(0x101f79000))(w);
  int nbeat = ((int (*)(void*))F(0x101f79030))(w);
  int off = ((int (*)(void*))F(0x101f790c0))(w);
  BA_BeatInfo *bl = calloc(nbeat + 8, sizeof *bl);
  ((void (*)(void*, BA_BeatInfo*))F(0x101f79060))(w, bl);
  FILE *f; char p[1024]; snprintf(p, sizeof p, "%s.json", pre); f = fopen(p, "w");
  fprintf(f, "{\"bpm\": %d, \"bpm_f\": %.9g, \"offset\": %d, \"beats\": [", bpm, *(float*)(A + 0x48), off);
  for (int i = 0; i < nbeat; i++) fprintf(f, "%s[%d,%d,%d]", i ? "," : "", bl[i].pos, bl[i].numBar, bl[i].bpm);
  fprintf(f, "]}\n"); fclose(f);
  return 0;
}
