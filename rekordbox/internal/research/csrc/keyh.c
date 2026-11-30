// keyh: drive rekordbox's key analysis (BeatAnalyzer_2_0) in-process. See doc/spec/09-key.md.
//   keyh consts                                         : dump rbxfrm::IKeyInfo::KeyCode statics
//   keyh full <pcm_s16_stereo> <sr> <beats.bin> <bpm100> <outprefix>   ($KEYH_MONO: mono source, L only)
//        replicates CBeatAnalyzeThread::analyze's key feed (2*sr chunks, L/R blend, BALibWrapper::Resample)
//        then AnalyzeJobKey::getKey; writes <outprefix>.keypcm.f32 and prints the key code
//   keyh getkey <keypcm.f32> <sr> <total> <beats.bin> <bpm100>   : getKey on a given decimated buffer
//   keyh resample <in.f32> <sr> <out.f32>               : one resample2 call (chunk = whole input)
//   keyh cut <in.f32> <sr8(float)> <out.f32>            : BeatAnalyzer_2_0::CutBeats(out, in, n, sr8, 8, 1)
//   keyh pitch <in.f32> <sr8>                           : BeatAnalyzer_2_0::PitchDetect(in, n, sr8, 8, 1)
//   keyh kcs <in.f32> <sr8> <pitch> <w6> <w10> <out>    : Analyzer::keyCodeScale, dumps the 4 arrays + ints
//   keyh judge <k0> <k1> <nseg> <flag> <segs.i32> <bpm>  : Key_judge_with_keys
// beats.bin = DetailedBeatInfo[] (12 B: u16 beatInBar, u16 tempo, u32 ms, u32 0)
#include <dlfcn.h>
#include <mach-o/dyld.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#include <math.h>
void probe_init(uintptr_t); void probe_fini(void);
static uintptr_t base;
#define F(addr) ((void*)(base + ((uintptr_t)(addr) - 0x100000000ULL)))
static void *slurp(const char *p, long *n) { FILE *f = fopen(p, "rb"); if (!f) { perror(p); exit(1); }
  fseek(f, 0, SEEK_END); *n = ftell(f); rewind(f);
  void *d = malloc(*n + 16); fread(d, 1, *n, f); fclose(f); return d; }
static void dump(const char *pre, const char *suf, const void *d, long n) { char p[1024]; snprintf(p, sizeof p, "%s%s", pre, suf);
  FILE *f = fopen(p, "wb"); fwrite(d, 1, n, f); fclose(f); }
typedef struct { void *data; int numAllocated, numUsed; } jarr;
typedef struct { void *p, *c; } sptr;

static void *mkwrapper(int sr, int total) {
  void *w = calloc(1, 256);
  ((void (*)(void*, int))F(0x101f78d40))(w, 1);
  ((int (*)(void*, int))F(0x101f78d60))(w, 2);
  ((void (*)(void*, int, unsigned long, int, int, int, int, int))F(0x101f78d7c))(w, 0, sr, total, 0x20, 1, 1, 0);
  return w;
}
static int getkey(void *w, float *kp, unsigned n, const char *beatsf, int bpm100, int sr, int total) {
  long nb; void *beats = slurp(beatsf, &nb);
  jarr arr = { beats, (int)(nb / 12), (int)(nb / 12) };
  struct { void *w, *c; } info = { w, 0 };
  char *self = calloc(1, 0x100); *(void**)(self + 0x60) = &info;
  sptr pcm = { kp, 0 };
  float bpm = (float)bpm100 * 0.01f;
  return ((int (*)(void*, jarr*, float, sptr*, unsigned, int, unsigned long, unsigned long))F(0x101b22bf4))
      (self, &arr, bpm, &pcm, n, arr.numUsed > 0, (unsigned)sr, (unsigned)total);
}

// Re-statement of AnalyzeJobKey::getKey @101b22bf4 using the library's own BA functions; prints intermediates.
static int getkey2(void *w, float *kp, unsigned n, const char *beatsf, int bpm100, int sr, int total, FILE *log) {
  long nb; unsigned char *beats = slurp(beatsf, &nb); int nbeat = nb / 12;
  float bpm = (float)bpm100 * 0.01f, fsr = (float)(unsigned)sr, dur = (float)(unsigned)total / fsr;
  int step;
  if ((bpm > 75 && bpm < 90 && dur > 240 && dur < 501) || (bpm >= 90 && bpm < 95 && dur > 210 && dur < 501) ||
      (bpm >= 119 && bpm <= 125 && dur > 360 && dur < 501) || (bpm >= 125 && bpm <= 127 && dur > 405 && dur < 501) ||
      (bpm > 135 && bpm <= 140 && dur > 360 && dur < 501)) step = 4;
  else if (!(bpm > 141) && dur < 501) step = 2;
  else if (!(bpm < 151) && !(dur >= 180)) step = 2;
  else step = dur < 1200 ? 4 : 8;
  int *kb = calloc(nbeat + 1, 4); int cnt = 0;
  int first = 0;
  if (nbeat) { unsigned b0 = *(uint16_t*)beats; unsigned t = (b0 - 2) & 0xffffffffu; first = t > 2 ? 0 : 3 - (t & 0xffff); }
  for (int i = first; i < nbeat; i += step) kb[cnt++] = *(int*)(beats + 12 * i + 4) * (int)((unsigned)sr / 1000u);
  kb[0] = -1;
  int nseg1 = cnt > 2 ? cnt : 2;   // w21
  int flag = nbeat > 0;
  unsigned nbuf = n;
  float s1 = (float)n;
  float th = fsr * *(float*)&(uint32_t){0x3edb851f};
  if (th > s1) { flag = 0; float a = fsr * *(float*)&(uint32_t){0x3b99999a}; float v = a > s1 ? fsr * 0.1875f : th;
    nbuf = (unsigned)ceilf(v / s1) * n; }
  float *buf = calloc(nbuf ? nbuf : 1, 4);
  float sr8 = fsr * 0.125f;
  ((int (*)(void*, float*, float*, int, float, int, int))F(0x101f78fa0))(w, buf, kp, n, sr8, 8, 1);
  int nseg = nseg1 - 1;
  int **segs = calloc(nseg, sizeof(int*)); for (int i = 0; i < nseg; i++) segs[i] = calloc(2, 4);
  float *A = calloc(1500000, 4), *B = calloc(1500000, 4), *C = calloc(1500000, 4), *D = calloc(1500000, 4);
  float x5[16] = {0}; int k0 = 0, k1 = 0, i4 = 0, k0x = 0, k1x = 0; float pitch = 0;
  typedef int (*gk_t)(void*, float*, int, float, float, int, int, float*, int, int*, int*, int, int*, float*, float*, float*, float*);
  gk_t GK = (gk_t)F(0x101f791f0);
  fprintf(log, "step %d first %d cnt %d nseg %d flag %d nbuf %u\n", step, first, cnt, nseg, flag, nbuf);
  if (nbuf) {
    pitch = ((float (*)(void*, float*, int, float, int, int))F(0x101f78fd0))(w, buf, nbuf, sr8, 8, 1);
    if (getenv("KEYH_PITCH")) pitch = atof(getenv("KEYH_PITCH"));
    GK(w, buf, nbuf, sr8, pitch, 8, 1, x5, 0, &k1, &k0, 0, &i4, C, A, B, D);
    fprintf(log, "pitch %g full bc=%d b8=%d b4=%d\n", pitch, k1, k0, i4);
    if (!flag) { segs[0][0] = k1; segs[0][1] = k0; }
  }
  if (flag && nseg) {
    int prev = 0, off = 0;
    for (int k = 0; k < nseg; k++) {
      int cur = kb[k + 1]; int len = (cur - prev) / 8;
      if ((unsigned)nbuf < (unsigned)(len * 4 + off)) break;
      prev = cur;
      float *seg = malloc(4l * (len > 0 ? len : 1)); memcpy(seg, buf + off, 4l * len);
      float fl = (float)(unsigned)len; int bc = k1, b8 = k0;   // sp+0xbc/0xb8/0xb4 and x5 persist across calls
      float s12 = fsr * *(float*)&(uint32_t){0x3f09999a}, s13 = fsr * *(float*)&(uint32_t){0x3b99999a}, s11 = fsr * 0.1875f;
      if (!(s12 > fl)) GK(w, seg, len, sr8, pitch, 8, 1, x5, 1, &bc, &b8, k, &i4, C, A, B, D);
      else { int rep = (int)ceilf((s13 > fl ? s11 : s12) / fl); float *t = malloc(4l * len * rep);
        for (int r = 0; r < rep; r++) memcpy(t + r * len, seg, 4l * len);
        GK(w, t, len * rep, sr8, pitch, 8, 1, x5, 1, &bc, &b8, k, &i4, C, A, B, D); free(t); }
      off += len; segs[k][0] = bc; segs[k][1] = b8;
      fprintf(log, "seg %d len %d -> %d %d (%d)\n", k, len, bc, b8, i4); k1x = bc; k0x = b8;
      free(seg);
    }
  }
  int r = ((int (*)(void*, int, int, int, int, int**, float))F(0x101f7925c))(w, k1, k0, nseg, flag, segs, bpm);
  fprintf(log, "judge(%d,%d,%d,%d) -> %d\n", k1, k0, nseg, flag, r);
  return r;
}
int main(int argc, char **argv) {
  void *h = dlopen(getenv("LIBRB") ? getenv("LIBRB") : "@executable_path/librb.dylib", RTLD_NOW | RTLD_LOCAL);
  if (!h) { fprintf(stderr, "dlopen: %s\n", dlerror()); return 1; }
  for (uint32_t i = 0; i < _dyld_image_count(); i++)
    if (strstr(_dyld_get_image_name(i), "/librb")) base = (uintptr_t)_dyld_get_image_header(i);
  probe_init(base); atexit(probe_fini);
  if (argc < 2) return 0;
  // juce::Thread::threadEntryPoint @102502a98 calls FloatVectorOperations::enableFlushToZeroMode(true) before
  // run(): every analysis thread of the app runs with FPCR.FZ = 1.  KEYH_FZ=0 disables it here.
  if (!getenv("KEYH_FZ") || atoi(getenv("KEYH_FZ"))) { uint64_t r; __asm__ volatile("mrs %0, fpcr" : "=r"(r)); r |= 1u << 24; __asm__ volatile("msr fpcr, %0" :: "r"(r)); }
  const char *m = argv[1];
  if (!strcmp(m, "consts")) {
    short *k = F(0x10575c630);
    for (int i = 0; i < 0x31; i++) printf("%#x %d\n", 0x630 + 2 * i, k[i]);
    return 0;
  }
  if (!strcmp(m, "full")) {
    long nb; int16_t *pcm = slurp(argv[2], &nb);
    int sr = atoi(argv[3]); long len = nb / 4; unsigned total = (unsigned)(len - 1);
    const char *pre = argv[6];
    int dec = 8;
    if (sr <= 176399) { if (sr == 88200 || sr == 96000) dec = 16; }
    else if (sr == 176400 || sr == 192000) dec = 32;
    unsigned nkey = total / dec; if (nkey > 10800000u) nkey = 3600000u;
    float *kp = malloc(4ul * nkey);
    float s9, s10;   // R, L weights (0x100151bfc)
    if (total < 30u * sr) { s9 = *(float*)&(uint32_t){0x3a831200}; s10 = *(float*)&(uint32_t){0x3f7fbe77}; }
    else { s9 = *(float*)&(uint32_t){0x3c23d700}; s10 = *(float*)&(uint32_t){0x3f7d70a4}; }
    void *w = mkwrapper(sr, total);
    int mono = getenv("KEYH_MONO") != 0;   // 1-channel reader: the app skips the L/R blend (0x100153788)
    int chunk = 2 * sr; float *fl = malloc(4 * chunk), *fr = malloc(4 * chunk), *scr = malloc(8ul * sr);
    float ratio = (float)sr / (float)dec;
    unsigned off = 0;
    for (unsigned pos = 0; pos < total;) {
      int n = total - pos < (unsigned)chunk ? total - pos : chunk;
      for (int i = 0; i < n; i++) { fl[i] = pcm[2 * (pos + i)]; fr[i] = pcm[2 * (pos + i) + 1]; }
      if (getenv("KEYH_SETSAMPLE")) {   // feed the legacy beat library first, as CBeatAnalyzeThread does
        int chg = 0; float *cl = malloc(4l * n), *cr = malloc(4l * n); memcpy(cl, fl, 4l * n); memcpy(cr, fr, 4l * n);
        ((void (*)(void*, float*, float*, int))F(0x101f78edc))(w, fl, fr, n);
        for (int i = 0; i < n; i++) chg += (cl[i] != fl[i]) + (cr[i] != fr[i]);
        if (chg) fprintf(stderr, "SetSample modified %d samples at pos %u\n", chg, pos);
        free(cl); free(cr);
      }
      if (!mono) for (int i = 0; i < n; i++) fl[i] = fmaf(fr[i], s9, fl[i] * s10);   // fmul L*s10 ; fmadd R*s9 + that
      if (nkey > off) {
        unsigned left = nkey - off, q = (unsigned)n / dec;
        unsigned o2 = off + q;
        int outn = o2 < nkey ? q : left;
        ((int (*)(void*, float*, int, float*, int, float, int, int, float*))F(0x101f78f40))
            (w, kp + off, outn, fl, n, ratio, dec, sr, scr);
        off = o2;
      }
      pos += n;
    }
    dump(pre, ".keypcm.f32", kp, 4l * nkey);
    int code = getkey(w, kp, nkey, argv[4], atoi(argv[5]), sr, total);
    printf("%d\n", code);
    return 0;
  }
  if (!strcmp(m, "getkey")) {
    long nb; float *kp = slurp(argv[2], &nb);
    void *w = mkwrapper(atoi(argv[3]), atoi(argv[4]));
    printf("%d\n", getkey(w, kp, nb / 4, argv[5], atoi(argv[6]), atoi(argv[3]), atoi(argv[4])));
    return 0;
  }
  if (!strcmp(m, "getkey2")) {
    long nb; float *kp = slurp(argv[2], &nb);
    if (getenv("KEYH_FZKEY")) { uint64_t r; __asm__ volatile("mrs %0, fpcr" : "=r"(r)); r = atoi(getenv("KEYH_FZKEY")) ? (r | (1u << 24)) : (r & ~(uint64_t)(1u << 24)); __asm__ volatile("msr fpcr, %0" :: "r"(r)); }
    void *w = mkwrapper(atoi(argv[3]), atoi(argv[4]));
    int a = getkey2(w, kp, nb / 4, argv[5], atoi(argv[6]), atoi(argv[3]), atoi(argv[4]), stdout);
    int b = getkey(w, kp, nb / 4, argv[5], atoi(argv[6]), atoi(argv[3]), atoi(argv[4]));
    printf("getkey2 %d getkey %d %s\n", a, b, a == b ? "OK" : "MISMATCH");
    return 0;
  }
  if (!strcmp(m, "resample")) {
    long nb; float *in = slurp(argv[2], &nb); int n = nb / 4, sr = atoi(argv[3]);
    float *out = calloc(n / 8 + 1, 4), *scr = calloc(n + 8, 4);
    ((void (*)(float*, int, float*, int, float, int, int, float*))F(0x10116a048))(out, n / 8, in, n, sr / 8.0f, 8, sr, scr);
    dump(argv[4], "", out, 4l * (n / 8)); dump(argv[4], ".scr", scr, 4l * n);
    return 0;
  }
  if (!strcmp(m, "cut")) {
    long nb; float *in = slurp(argv[2], &nb); int n = nb / 4; float sr8 = atof(argv[3]);
    float *out = calloc(n + 16, 4);
    int r = ((int (*)(float*, float*, int, float, int, int))F(0x10118947c))(out, in, n, sr8, 8, 1);
    fprintf(stderr, "cut ret %d\n", r);
    dump(argv[4], "", out, 4l * n);
    return 0;
  }
  if (!strcmp(m, "pitch")) {
    long nb; float *in = slurp(argv[2], &nb);
    int r = ((int (*)(float*, int, float, int, int))F(0x10115b9b0))(in, nb / 4, atof(argv[3]), 8, 1);
    printf("%d\n", r);
    return 0;
  }
  if (!strcmp(m, "kcs")) {
    long nb; float *in = slurp(argv[2], &nb); int n = nb / 4;
    float sr8 = atof(argv[3]), pitch = atof(argv[4]); int w6 = atoi(argv[5]), w10 = atoi(argv[6]);
    float *A = calloc(1500000, 4), *B = calloc(1500000, 4), *C = calloc(1500000, 4), *D = calloc(1500000, 4);
    float x5[64] = {0}; int i7 = 0, i9 = 0, i11 = 0;
    int r = ((int (*)(void*, float*, int, float, float, int, int, float*, int, int*, int*, int, int*, float*, float*, float*, float*))
             F(0x101186d6c))(0, in, n, sr8, pitch, 8, 1, x5, w6, &i7, &i9, w10, &i11, C, A, B, D);
    printf("ret %d key %d scale %d i11 %d\n", r, i7, i9, i11);
    const char *pre = argv[7];
    dump(pre, ".x5", x5, sizeof x5); dump(pre, ".A", A, 6000000); dump(pre, ".B", B, 6000000);
    dump(pre, ".C", C, 6000000); dump(pre, ".D", D, 6000000);
    return 0;
  }
  if (!strcmp(m, "judge")) {
    int k0 = atoi(argv[2]), k1 = atoi(argv[3]), nseg = atoi(argv[4]), flag = atoi(argv[5]);
    long nb; int *sg = slurp(argv[6], &nb); float bpm = atof(argv[7]);
    int **segs = calloc(nseg + 1, sizeof(int*));
    for (int i = 0; i < nseg; i++) segs[i] = sg + 2 * i;
    void *w = mkwrapper(44100, 44100 * 10);
    int r = ((int (*)(void*, int, int, int, int, int**, float))F(0x101f7925c))(w, k0, k1, nseg, flag, segs, bpm);
    printf("%d\n", r);
    return 0;
  }
  if (!strcmp(m, "judgebatch")) {   // cases: int32 {k1, k0, nseg, flag, bpm_bits, segs[2*nseg]}...; out: {ret, globals[0x140/4]}
    long nb; int *c = slurp(argv[2], &nb); int *end = (int*)((char*)c + nb);
    FILE *fo = fopen(argv[3], "wb"); void *w = mkwrapper(44100, 44100 * 10);
    int **segs = calloc(1 << 16, sizeof(int*));
    while (c < end) {
      int k1 = c[0], k0 = c[1], nseg = c[2], flag = c[3]; float bpm = *(float*)&c[4]; c += 5;
      for (int i = 0; i < nseg; i++) segs[i] = c + 2 * i;
      int r = ((int (*)(void*, int, int, int, int, int**, float))F(0x101f7925c))(w, k1, k0, nseg, flag, segs, bpm);
      c += 2 * nseg;
      fwrite(&r, 4, 1, fo); fwrite(F(0x1057506d0), 1, 0x140, fo);
    }
    fclose(fo); return 0;
  }
  fprintf(stderr, "unknown mode\n"); return 1;
}
