// fullh: rekordbox 7.2.14's complete track analysis in-process, from an audio file path.
//   fullh <audio> [out.json]            (see doc/spec/13-full-harness.md; built and run by the Go package rekordbox)
// Everything is the app's own code: rbxfrm::PcmReaderTemplate decodes, the legacy BALibWrapper
// (BeatAnalyzer_2_0) is fed like CBeatAnalyzeThread::analyze, then the real
// AnalyzeJobBeatDetector::highPrecisionBeatAnalyze runs on a hand-built detector object
// (madmom::analyze(path) -> its own reader + TensorFlow model7/8 + DBN -> CalcBeatPos_Focus ->
// convertToMicrosec). Key (AnalyzeJobKey::getKey), phrase (SongStructureAnalyze) and auto cue
// (CuePointPredictor + ScoreCalculator) are chained on the same PCM and beat grid, in the order
// CBeatAnalyzeThread::analyze runs them.
// Env: FULLH_NOKEY / FULLH_NOPHRASE / FULLH_NOCUE skip stages; FULLH_PRIORKEY = key code the
// track had before analysis (PSSI byte 0x1d; default -1 = fresh import); FULLH_FZ=0 disables
// FPCR.FZ (the app's analysis threads run with flush-to-zero); FULLH_APP = the app bundle's Contents directory
// (models are read from there; default the standard install).
#include <dlfcn.h>
#include <mach-o/dyld.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <strings.h>
#include <stdint.h>
#include <stdbool.h>
#include <math.h>
#include <time.h>
#include <unistd.h>

static uintptr_t base;
#define F(addr) ((void*)(base + ((uintptr_t)(addr) - 0x100000000ULL)))
#define APP_DEFAULT "/Applications/rekordbox 7/rekordbox.app/Contents"
typedef struct { void *b, *e, *c; } vec;
typedef struct { char *p; size_t n; size_t cap; } lstr;   // libc++ long-mode std::string (arm64)
typedef struct { void *data; int numAllocated, numUsed; } jarr;
typedef struct { uint16_t num, bpm; uint32_t ms; uint16_t us, pad; } DBI;   // analyzer::DetailedBeatInfo (12 B)

static char *appath(const char *rel) {   // FULLH_APP (or the default Contents dir) + "/" + rel
  const char *a = getenv("FULLH_APP") && *getenv("FULLH_APP") ? getenv("FULLH_APP") : APP_DEFAULT;
  size_t n = strlen(a) + strlen(rel) + 2; char *p = malloc(n); snprintf(p, n, "%s/%s", a, rel); return p;
}
static double now(void) { struct timespec t; clock_gettime(CLOCK_MONOTONIC, &t); return t.tv_sec + t.tv_nsec * 1e-9; }
static lstr mkstr(const char *s) { size_t n = strlen(s); char *p = malloc(n + 1); memcpy(p, s, n + 1);
  lstr r = { p, n, (n + 1) | (1ULL << 63) }; return r; }
static vec mkvec(void *d, size_t bytes) { vec v = { d, (char*)d + bytes, (char*)d + bytes }; return v; }
static void jstr(void *out, const char *s) { ((void (*)(void*, const char*))F(0x1024d75f8))(out, s); } // String(CharPointer_UTF8)

// ---- fake collaborators of AnalyzeJobBeatDetector
static int64_t stub_log(void *self, int64_t status, void *fn, int line) { (void)self; (void)fn; (void)line; return status; }
static void stub_notify(void *self, int what, void *arr) { (void)self; (void)what; (void)arr; }
static void *g_path;   // juce::String
static void *ds_path(void *self) { (void)self; return &g_path; }
static void *det_vt[16], *cb_vt[8], *ds_vt[8];

static void *open_reader(void *js, int sr) {
  char *r = calloc(1, 0x2a8 + 64);
  ((void (*)(void*, void*, int, int, int, int, void*))F(0x1028746cc))(r, js, sr, -1, 0xd55, 0, 0);
  return r;
}
#define OWN(r) ((char*)(r) + 0x1d8)
static int rd_len(void *r) { return *(int*)((char*)r + 0x1f8); }
static int rd_ch(void *r) { return ((int (*)(void*))F(0x10287cc30))(OWN(r)); }
static int rd_fsr(void *r) { return ((int (*)(void*))F(0x10287c75c))(OWN(r)); }
static int rd_br(void *r) { return ((int (*)(void*))F(0x10287caf0))(OWN(r)); }

static void *mkwrapper(int sr, int total) {
  void *w = calloc(1, 256);
  ((void (*)(void*, int))F(0x101f78d40))(w, 1);                                   // BALibWrapper(1)
  ((int (*)(void*, int))F(0x101f78d60))(w, 2);                                    // SetVersion(2)
  ((void (*)(void*, int, unsigned long, int, int, int, int, int))F(0x101f78d7c))(w, 0, sr, total, 0x20, 1, 1, 0);
  return w;
}

int main(int argc, char **argv) {
  if (argc < 2) { fprintf(stderr, "usage: fullh <audio> [out.json]\n"); return 2; }
  double t0 = now();
  // the app's libraries chat on stdout (static initializers too): move fd 1 to stderr before dlopen and
  // keep the original stdout for the JSON
  FILE *out = argc > 2 ? fopen(argv[2], "w") : fdopen(dup(1), "w");
  if (!out) { perror(argv[2]); return 2; }
  dup2(2, 1);
  void *h = dlopen(getenv("LIBRB") ? getenv("LIBRB") : "@executable_path/librb.dylib", RTLD_NOW | RTLD_LOCAL);
  if (!h) { fprintf(stderr, "dlopen: %s\n", dlerror()); return 1; }
  for (uint32_t i = 0; i < _dyld_image_count(); i++)
    if (strstr(_dyld_get_image_name(i), "/librb")) base = (uintptr_t)_dyld_get_image_header(i);
  // juce::Thread::threadEntryPoint enables flush-to-zero before run(): all analysis threads have FPCR.FZ = 1
  if (!getenv("FULLH_FZ") || atoi(getenv("FULLH_FZ"))) {
    uint64_t r; __asm__ volatile("mrs %0, fpcr" : "=r"(r)); r |= 1u << 24; __asm__ volatile("msr fpcr, %0" :: "r"(r)); }
  double t1 = now();
  const char *path = argv[1];

  // ---- 1. CBeatAnalyzeThread's reader: PcmReaderTemplate(path, 0) (no SRC); keep it if the file rate is
  //         44100/48000, else reopen at 48000 (multiples of 8000) or 44100.  (13-aac §7)
  jstr(&g_path, path);
  void *rd = open_reader(&g_path, 0);
  int fsr = rd_fsr(rd), sr = fsr;
  if (fsr != 44100 && fsr != 48000) { sr = fsr % 8000 == 0 ? 48000 : 44100; rd = open_reader(&g_path, sr); }
  int len = rd_len(rd), ch = rd_ch(rd), br = rd_br(rd);
  if (len < 2) { fprintf(stderr, "reader: no samples (len=%d)\n", len); return 3; }
  unsigned total = (unsigned)len - 1;
  // whole fed range [0, total) as int16 (CBeatAnalyzeThread::getStreamAt @1001570b4: int16 reader in
  // pieces of <= 512, zero-fill on a short read)
  int16_t *s16l = calloc(total + 512, 2), *s16r = calloc(total + 512, 2);
  for (unsigned pos = 0; pos < total;) {
    int k = total - pos < 512 ? (int)(total - pos) : 512;
    int n = ((int (*)(void*, int, short*, short*, int))F(0x102877c80))(rd, (int)pos, s16l + pos, s16r + pos, k);
    if (n < 1) break;   // rest stays zero
    pos += n;
  }
  double t2 = now();

  // ---- 2. main read loop: legacy SetSample, key feed (blend + Resample), cue setData, per 2*sr block
  int dokey = !getenv("FULLH_NOKEY"), dophr = !getenv("FULLH_NOPHRASE"), docue = !getenv("FULLH_NOCUE");
  void *w = mkwrapper(sr, (int)total);
  ((void (*)(void*, int))F(0x101f790e4))(w, 0);   // SetBpmHendou(0)
  int dec = 8;
  if (sr == 88200 || sr == 96000) dec = 16; else if (sr == 176400 || sr == 192000) dec = 32;
  unsigned nkey = total / dec; if (nkey > 10800000u) nkey = 3600000u;
  float *kp = malloc(4ul * nkey + 16);
  float s9, s10;   // R, L blend weights (0x100151bfc)
  if (total < 30u * sr) { s9 = *(float*)&(uint32_t){0x3a831200}; s10 = *(float*)&(uint32_t){0x3f7fbe77}; }
  else { s9 = *(float*)&(uint32_t){0x3c23d700}; s10 = *(float*)&(uint32_t){0x3f7d70a4}; }
  char *cp = NULL;
  if (docue) {   // CuePointPredictor(xgb, cnn, sr, arena=false) @0x101b62a84
    cp = calloc(1, 0x200);
    lstr sx = mkstr(appath("Resources/models/detect_cue_model/cue_prediction_model_no_abs_position.onnx"));
    lstr sc = mkstr(appath("Resources/models/detect_cue_model/samplecnn.onnx"));
    ((void* (*)(void*, lstr*, lstr*, int, int))F(0x101b62a84))(cp, &sx, &sc, sr, 0);
  }
  int chunk = 2 * sr; float *fl = malloc(4 * chunk), *fr = malloc(4 * chunk), *scr = malloc(8ul * sr), *mono = malloc(4 * chunk);
  float ratio = (float)sr / (float)dec;
  unsigned koff = 0;
  for (unsigned pos = 0; pos < total;) {
    int n = total - pos < (unsigned)chunk ? (int)(total - pos) : chunk;
    for (int i = 0; i < n; i++) { fl[i] = s16l[pos + i]; fr[i] = s16r[pos + i]; }
    ((void (*)(void*, float*, float*, int))F(0x101f78edc))(w, fl, fr, n);        // BALibWrapper::SetSample
    if (cp) {
      if (ch == 1) memcpy(mono, fl, 4l * n); else for (int i = 0; i < n; i++) mono[i] = (fr[i] + fl[i]) * 0.5f;
      ((void (*)(void*, float*, int))F(0x101b65598))(cp, mono, n);               // CuePointPredictor::setData
    }
    if (dokey) {
      if (ch != 1) for (int i = 0; i < n; i++) fl[i] = fmaf(fr[i], s9, fl[i] * s10);
      if (nkey > koff) {
        unsigned q = (unsigned)n / dec, o2 = koff + q;
        int outn = o2 < nkey ? (int)q : (int)(nkey - koff);
        ((int (*)(void*, float*, int, float*, int, float, int, int, float*))F(0x101f78f40))(w, kp + koff, outn, fl, n, ratio, dec, sr, scr);
        koff = o2;
      }
    }
    pos += n;
  }
  double t3 = now();

  // ---- 3. AnalyzeJobBeatDetector::highPrecisionBeatAnalyze @0x10234a064 on a hand-built detector
  det_vt[0x40 / 8] = (void*)stub_log; cb_vt[0x10 / 8] = (void*)stub_notify; ds_vt[0x28 / 8] = (void*)ds_path;
  char *det = calloc(1, 0x200), *cb = calloc(1, 0x40), *par = calloc(1, 0x100), *jm = calloc(1, 0x40),
       *ctx = calloc(1, 0x80), *ds = calloc(1, 0x40);
  *(void**)cb = cb_vt; *(void**)ds = ds_vt;
  *(int*)(par + 0x70) = 3;   // beat mode: 2..4 = high precision (4: dynamic/hendou, 2: GetBpmHendou, 3: constant)
  *(int*)(par + 0x7c) = getenv("FULLH_RANGE") ? atoi(getenv("FULLH_RANGE")) : 1;   // BPM range index (0,1 = 70-180)
  *(void**)(ctx + 0x10) = ds; *(int*)(ctx + 0x20) = sr; *(long long*)(ctx + 0x28) = len;
  void *dirs[2]; jstr(&dirs[0], appath("Resources/models/detect_beat/model7/")); jstr(&dirs[1], appath("Resources/models/detect_beat/model8/"));
  *(void**)det = det_vt;
  *(void**)(det + 0x10) = cb; *(void**)(det + 0x18) = par; *(void**)(det + 0x20) = jm; *(void**)(det + 0x28) = ctx;
  *(void**)(det + 0x30) = dirs; *(void**)(det + 0x98) = w;
  int legBpm = ((int (*)(void*))F(0x101f79000))(w), legN = ((int (*)(void*))F(0x101f79030))(w);
  int st = ((int (*)(void*))F(0x10234a064))(det);
  DBI *beats = *(DBI**)(det + 0x58); int nb = *(int*)(det + 0x64), bpm = *(int*)(det + 0x68);
  double t4 = now();
  fprintf(stderr, "decode sr=%d fileSR=%d len=%d ch=%d bitrate=%d | legacy bpm=%d n=%d | hp status=%d bpm=%d beats=%d\n",
          sr, fsr, len, ch, br, legBpm, legN, st, bpm, nb);
  if (nb < 1) { fprintf(stderr, "no beat grid\n"); return 4; }

  // ---- 4. key: AnalyzeJobKey::getKey @0x101b22bf4 (this+0x60 -> {BALibWrapper*}) on the decimated feed
  int key = -1;
  if (dokey) {
    jarr arr = { beats, nb, nb };
    struct { void *w, *c; } info = { w, 0 };
    char *self = calloc(1, 0x100); *(void**)(self + 0x60) = &info;
    struct { void *p, *c; } pcm = { kp, 0 };
    key = ((int (*)(void*, jarr*, float, void*, unsigned, int, unsigned long, unsigned long))F(0x101b22bf4))
        (self, &arr, (float)bpm * 0.01f, &pcm, nkey, nb > 0, (unsigned)sr, total);
  }
  double t5 = now();

  // ---- 5. phrase: SongStructureAnalyze (0x1d78) as CBeatAnalyzeThread::analyze @0x100153bd8.. (10-phrase §2)
  static const int convFirstBar[4] = { 1, 4, 3, 2 };
  int firstms = beats[0].ms, bn = beats[0].num, beatpos = bn >= 1 && bn <= 4 ? convFirstBar[bn - 1] : 1;
  { double period = 60000.0 / ((double)bpm * 0.01);   // first beat at a different tempo: step back one beat
    if (beats[0].bpm != bpm && period < firstms && firstms < 2 * period) { firstms -= (int)period; beatpos = beatpos == 1 ? 4 : beatpos - 1; } }
  int prior = getenv("FULLH_PRIORKEY") ? atoi(getenv("FULLH_PRIORKEY")) : -1;
  char *res = NULL; int pstate = -1;
  if (dophr || docue) {
    char *ss = calloc(1, 0x1d78 + 64);
    ((void (*)(void*))F(0x100441730))(ss);
    res = calloc(1, 0x78 + 64);
    struct { void *p, *c; } sp = { res, 0 };
    bool ok = ((bool (*)(void*, int, int, int, int, int, int, bool, bool, bool, void*))F(0x100441dc8))
        (ss, (int)total, sr, bpm, firstms, beatpos, prior < 0 ? 0 : prior, 0, 1, 1, &sp);
    if (ok) {
      int pchunk = (int)(((long)sr * 128) / 75);
      float *pl = malloc(4L * pchunk), *pr = malloc(4L * pchunk);
      for (int pass = 0; pass < 2; pass++) {
        int (*fn)(void*, const float*, const float*, int) = F(pass ? 0x100442340 : 0x100441fe8);
        if (pass && !(*(int*)(ss + 0xa0) >= 3 && ss[0xc0])) break;
        int lim = pass ? 4 : 2;
        for (unsigned pos = 0; pos < total;) {
          int n = total - pos < (unsigned)pchunk ? (int)(total - pos) : pchunk;
          for (int i = 0; i < n; i++) { pl[i] = s16l[pos + i]; pr[i] = s16r[pos + i]; }
          fn(ss, pl, pr, n); pos += n;
          int s = *(int*)(ss + 0xa0);
          if (s > lim || s < 0) break;
        }
      }
    }
    pstate = *(int*)(ss + 0xa0);
    if (pstate <= 4) res = NULL;   // Analyze_CD did not finish: the app writes no PSSI and runs no cue
  }
  double t6 = now();

  // ---- 6. auto cue: getScores + getTotalScores (zero personal trend), then CueManager's selection
  int ncue = 0; struct { int kind, ms; } cues[4];
  if (docue && res && cp) {
    int nphr = *(int*)res; int32_t *pb = *(int32_t**)(res + 0x20);
    long long *bs = malloc(8L * nb); int32_t *bms = malloc(4L * nb);
    for (int i = 0; i < nb; i++) {   // fmadd((double)sr*0.001, ms, 0x1.8p52) low 32 bits (11 §5)
      double v = fma((double)sr * 0.001, (double)beats[i].ms, 6755399441055744.0);
      bs[i] = (int32_t)(uint32_t)*(uint64_t*)&v; bms[i] = beats[i].ms; }
    vec bv = mkvec(bs, 8L * nb);
    vec (*gs)(void*, int, vec*, void*) = F(0x101b63c2c);
    vec sc = gs(cp, sr, &bv, res);
    long ns = ((char*)sc.e - (char*)sc.b) / 4;
    if (ns == nphr && ns > 0) {
      // pairs (beat-1, score) in reverse phrase order, then the app's own libc++ introsort instantiation for
      // analyze()::$_3 (score desc; the empty comparator is elided: (first, last, depth = 2*floor(log2 n)))
      struct pr { int32_t k; float s; } *pp = malloc(8 * ns);
      for (long i = 0; i < ns; i++) { pp[i].k = pb[ns - 1 - i] - 1; pp[i].s = ((float*)sc.b)[ns - 1 - i]; }
      ((void (*)(struct pr*, struct pr*, long))F(0x10015dc5c))(pp, pp + ns, 126 - 2 * __builtin_clzll((unsigned long long)ns));
      vec pairs = mkvec(pp, 8 * ns);
      vec m1[3];
      for (int a = 0; a < 3; a++) { vec *rows = calloc(36, sizeof(vec));
        for (int r = 0; r < 36; r++) rows[r] = mkvec(calloc(6, 4), 24);
        m1[a] = mkvec(rows, 36 * sizeof(vec)); }
      vec trend = mkvec(m1, sizeof m1), posd = mkvec(calloc(3, 4), 12), ms = mkvec(bms, 4L * nb);
      char *calc = calloc(1, 16);
      int len_s = (int)((long)len / sr);
      vec (*gt)(void*, vec*, vec*, vec*, int, void*, vec*) = F(0x10192a0a0);
      vec tot = gt(calc, &trend, &posd, &ms, len_s, res, &pairs);
      struct pr *tp = tot.b; long nt = ((char*)tot.e - (char*)tot.b) / 8;
      // CueManager::IntelligentCueCreation (defaults): A = first beat with num 1; drop the first candidate at
      // the same ms; next 3 candidates by score, sorted by time -> Kinds 2,3,5
      int fb = -1; for (int i = 0; i < nb; i++) if (beats[i].num == 1) { fb = i; break; }
      int kinds[4] = { 1, 2, 3, 5 }, picked[3], np = 0, dropped = 0;
      if (fb >= 0) { cues[ncue].kind = kinds[ncue]; cues[ncue].ms = beats[fb].ms; ncue++; }
      for (long i = 0; i < nt && np < 3; i++) {
        int b = tp[i].k; if (b < 0 || b >= nb) continue;
        if (!dropped && fb >= 0 && beats[b].ms == beats[fb].ms) { dropped = 1; continue; }
        picked[np++] = beats[b].ms;
      }
      for (int i = 0; i < np; i++) for (int j = i + 1; j < np; j++) if (picked[j] < picked[i]) { int t = picked[i]; picked[i] = picked[j]; picked[j] = t; }
      for (int i = 0; i < np; i++) { cues[ncue].kind = kinds[ncue]; cues[ncue].ms = picked[i]; ncue++; }
    }
  }
  double t7 = now();

  // ---- output
  // (the path is not echoed: it would need JSON escaping, and the caller knows it)
  fprintf(out, "{\"sr\": %d, \"file_sr\": %d, \"length\": %d, \"channels\": %d, \"bitrate\": %d,\n", sr, fsr, len, ch, br);
  static const char *KN[24] = { "A","Bb","B","C","Db","D","Eb","E","F","F#","G","Ab",
                                 "Am","Bbm","Bm","Cm","Dbm","Dm","Ebm","Em","Fm","F#m","Gm","Abm" };   // root + 12*minor
  fprintf(out, " \"legacy_bpm\": %d, \"bpm\": %d, \"key\": %d, \"key_name\": \"%s\",\n \"beats\": [",
          legBpm, bpm, key, key >= 0 && key < 24 ? KN[key] : "");
  for (int i = 0; i < nb; i++) fprintf(out, "%s[%d,%d,%u,%d]", i ? "," : "", beats[i].num, beats[i].bpm, beats[i].ms, beats[i].us);   // PQTZ + PQT2's µs remainder
  fprintf(out, "],\n \"phrase_state\": %d, \"pssi\": \"", pstate);
  if (res && dophr) {   // CMusicAnalyzeFile::set_pmai_ext_song_struct_data @0x100f37470 layout (10 §6), unmasked
    int n = *(int*)res; int L = 0x20 + 24 * n; uint8_t *t = calloc(1, L);
#define BE32(o, v) do { t[o] = (v) >> 24; t[(o)+1] = (v) >> 16; t[(o)+2] = (v) >> 8; t[(o)+3] = (v); } while (0)
#define BE16(o, v) do { t[o] = (uint8_t)((v) >> 8); t[(o)+1] = (uint8_t)(v); } while (0)
    memcpy(t, "PSSI", 4); BE32(4, 0x20); BE32(8, L); BE32(0xc, 24); BE16(0x10, n); BE16(0x12, *(int*)(res + 8));
    BE16(0x1a, *(int*)(res + 0x18)); t[0x1c] = (uint8_t)*(int*)(res + 0x10); t[0x1d] = (uint8_t)*(int*)(res + 0x14);
    for (int k = 0; k < n; k++) {
      BE16(0x20 + 24 * k, k + 1);
      for (int f = 0; f < 11; f++) { int *a = *(int**)(res + 0x20 + 8 * f); BE16(0x20 + 24 * k + 2 + 2 * f, a ? a[k] : 0); }
    }
    for (int i = 0; i < L; i++) fprintf(out, "%02x", t[i]);
  }
  fprintf(out, "\",\n \"cues\": [");
  // CueManager::create (11 §7/§8): InFrame = fcvtzu(ms*0.15); MPEG fields only for VBR MP3 (DB BitRate 0, taken
  // here as the reader's getBitRate() == 0): InMpegFrame = InFrame >> 1, InMpegAbs = getMpegFrameOffset(ms, path,
  // PVBR table, total) with the table from analyzeMpegFrameOffset (the app's own MP3 frame scan)
  const char *ext = strrchr(path, '.');
  int mpeg = ext && !strcasecmp(ext, ".mp3") && br == 0 && ncue;
  uint32_t *vbr = calloc(4096, 4), vtotal = 0;
  if (mpeg) ((int (*)(void*, uint32_t*, uint32_t*))F(0x10180becc))(&g_path, vbr, &vtotal);
  for (int i = 0; i < ncue; i++) {
    unsigned inf = (unsigned)(cues[i].ms * 0.15), mf = 0, abs_ = 0;
    if (mpeg) { mf = inf >> 1; abs_ = ((unsigned (*)(unsigned, void*, uint32_t*, uint32_t))F(0x10180bf38))((unsigned)cues[i].ms, &g_path, vbr, vtotal); }
    fprintf(out, "%s{\"Kind\": %d, \"InMsec\": %d, \"InFrame\": %u, \"InMpegFrame\": %u, \"InMpegAbs\": %u}",
            i ? ", " : "", cues[i].kind, cues[i].ms, inf, mf, abs_);
  }
  fprintf(out, "],\n \"time\": {\"load\": %.3f, \"decode\": %.3f, \"feed\": %.3f, \"beat\": %.3f, \"key\": %.3f, \"phrase\": %.3f, \"cue\": %.3f, \"total\": %.3f}}\n",
          t1 - t0, t2 - t1, t3 - t2, t4 - t3, t5 - t4, t6 - t5, t7 - t6, t7 - t0);
  if (out != stdout) fclose(out);
  fflush(0); _exit(0);   // skip the app's static destructors
}
