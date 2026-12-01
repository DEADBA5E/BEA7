// cueh: drive the app's own auto-cue code in-process (see doc/spec/11-autocue.md §8).
//   cueh <pcm_s16_stereo> <sr> <case.bin> <outprefix>
// case.bin (little endian): i32 mood, i32 nphr, i32 nbeats, i32 len_s,
//                           i32 beat[nphr], i32 kind[nphr], i64 beat_samples[nbeats], i32 beat_ms[nbeats]
// Runs analyzer::CuePointPredictor exactly like CBeatAnalyzeThread::analyze @0x100150a70:
//   ctor(xgb path, samplecnn path, sr, arena=false); setData((R+L)*0.5f, n) per min(rem, 2*sr) block of
//   samples [0, len-1); getScores(sr, beats, SongStructureAnalyzeResult) -> <outprefix>.scores.f32
//   then ScoreCalculator::getTotalScores(zero trend 3x36x6, zero posdist[3], beat_ms, len_s, ssr, pairs)
//   on pairs built like analyze() (reverse phrase order + std::sort $_3 is replaced by passing the
//   pairs file written by the caller: <case.bin>.pairs, i32 n, n x {i32 key, f32 score})
//   -> <outprefix>.total.bin (n x {i32, f32}).
#include <dlfcn.h>
#include <mach-o/dyld.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
typedef struct { void *b, *e, *c; } vec;
typedef struct { char *p; size_t n; size_t cap; } lstr;   // libc++ long-mode std::string (arm64)
static uintptr_t base;
#define F(addr) ((void*)(base + ((uintptr_t)(addr) - 0x100000000ULL)))
static void *slurp(const char *p, long *n) { FILE *f = fopen(p, "rb"); if (!f) { perror(p); exit(2); }
  fseek(f, 0, SEEK_END); *n = ftell(f); rewind(f); void *d = malloc(*n + 16); fread(d, 1, *n, f); fclose(f); return d; }
static void dump(const char *pre, const char *suf, const void *d, long n) { char p[1024]; snprintf(p, sizeof p, "%s%s", pre, suf);
  FILE *f = fopen(p, "wb"); fwrite(d, 1, n, f); fclose(f); }
static lstr mkstr(const char *s) { size_t n = strlen(s); char *p = malloc(n + 1); memcpy(p, s, n + 1);
  lstr r = { p, n, (n + 1) | (1ULL << 63) }; return r; }
static vec mkvec(void *d, size_t bytes) { vec v = { d, (char*)d + bytes, (char*)d + bytes }; return v; }
#define APPM "/Applications/rekordbox 7/rekordbox.app/Contents/Resources/models/detect_cue_model/"
int main(int argc, char **argv) {
  void *h = dlopen("@executable_path/librb.dylib", RTLD_NOW | RTLD_LOCAL);
  if (!h) { fprintf(stderr, "dlopen: %s\n", dlerror()); return 1; }
  for (uint32_t i = 0; i < _dyld_image_count(); i++)
    if (strstr(_dyld_get_image_name(i), "/librb")) base = (uintptr_t)_dyld_get_image_header(i);
  if (argc < 5) return 0;
  long nb; int16_t *pcm = slurp(argv[1], &nb); int sr = atoi(argv[2]);
  long nc; int32_t *cs = slurp(argv[3], &nc); const char *pre = argv[4];
  int mood = cs[0], nphr = cs[1], nbeats = cs[2], len_s = cs[3];
  int32_t *pb = cs + 4, *pk = pb + nphr; int64_t *bs = (int64_t*)(pk + nphr); int32_t *bms = (int32_t*)(bs + nbeats);
  // --- CuePointPredictor (sizeof 0x98)
  char *cp = calloc(1, 0x200);
  lstr sx = mkstr(getenv("CUE_XGB") ? getenv("CUE_XGB") : APPM "cue_prediction_model_no_abs_position.onnx");
  lstr sc = mkstr(getenv("CUE_CNN") ? getenv("CUE_CNN") : APPM "samplecnn.onnx");
  ((void* (*)(void*, lstr*, lstr*, int, int))F(0x101b62a84))(cp, &sx, &sc, sr, 0);
  long len = nb / 4, total = len - 1, chunk = 2L * sr;
  float *mono = malloc(4 * chunk);
  for (long pos = 0; pos < total; pos += chunk) {
    long n = total - pos < chunk ? total - pos : chunk;
    for (long i = 0; i < n; i++) mono[i] = ((float)pcm[2 * (pos + i) + 1] + (float)pcm[2 * (pos + i)]) * 0.5f;
    ((void (*)(void*, float*, int))F(0x101b65598))(cp, mono, (int)n);
  }
  { vec *pv = (vec*)(cp + 0x80); dump(pre, ".pcm22.f32", pv->b, (char*)pv->e - (char*)pv->b); }
  if (getenv("CUE_FEAT_AT")) {   // onnx_get_features on pcm22[at : at+6*59049] (unpadded index)
    long at = atol(getenv("CUE_FEAT_AT")); vec *pv = (vec*)(cp + 0x80);
    float *w = malloc(4 * 354294); memcpy(w, (float*)pv->b + at, 4 * 354294);
    vec win = mkvec(w, 4 * 354294), fo = {0};
    vec (*gf)(void*, vec*) = F(0x101b65178);
    fo = gf(cp, &win);
    dump(pre, ".feat.f32", fo.b, (char*)fo.e - (char*)fo.b);
  }
  // --- SongStructureAnalyzeResult: +0 count, +8 mood, +0x18 end beat, +0x20 beat*, +0x28 kind*
  char *ssr = calloc(1, 0x200);
  *(int*)(ssr + 0) = nphr; *(int*)(ssr + 8) = mood; *(int*)(ssr + 0x18) = nbeats;
  *(int32_t**)(ssr + 0x20) = pb; *(int32_t**)(ssr + 0x28) = pk;
  vec beats = mkvec(bs, 8L * nbeats);
  vec out = {0};
  vec (*gs)(void*, int, vec*, void*) = F(0x101b63c2c);
  out = gs(cp, sr, &beats, ssr);
  long ns = ((char*)out.e - (char*)out.b) / 4;
  dump(pre, ".scores.f32", out.b, 4 * ns);
  fprintf(stderr, "scores: %ld\n", ns);
  // --- getTotalScores on the caller's pairs
  char pp[1024]; snprintf(pp, sizeof pp, "%s.pairs", argv[3]);
  FILE *pf = fopen(pp, "rb");
  if (pf) {
    fclose(pf); long np; int32_t *pr = slurp(pp, &np); int n = pr[0];
    vec pairs = mkvec(pr + 1, 8L * n);
    vec m2[36]; vec m1[3];
    for (int a = 0; a < 3; a++) {
      vec *rows = calloc(36, sizeof(vec));
      for (int r = 0; r < 36; r++) rows[r] = mkvec(calloc(6, 4), 24);
      m1[a] = mkvec(rows, 36 * sizeof(vec));
    }
    (void)m2;
    vec trend = mkvec(m1, sizeof m1);
    vec posd = mkvec(calloc(3, 4), 12);
    int32_t *msc = malloc(4L * nbeats); memcpy(msc, bms, 4L * nbeats);
    vec ms = mkvec(msc, 4L * nbeats);
    char *calc = calloc(1, 16);
    vec (*gt)(void*, vec*, vec*, vec*, int, void*, vec*) = F(0x10192a0a0);
    vec tot = gt(calc, &trend, &posd, &ms, len_s, ssr, &pairs);
    dump(pre, ".total.bin", tot.b, (char*)tot.e - (char*)tot.b);
    fprintf(stderr, "total: %ld\n", ((char*)tot.e - (char*)tot.b) / 8);
  }
  return 0;
}
