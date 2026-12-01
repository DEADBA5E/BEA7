# 05 — BeatAnalyzer_2_0 front end: PCM → `peakss::BeatInfoAnalyzer::analyze` inputs

rekordbox 7.2.14 macOS arm64, static analysis only. Implementation: `engines/go/beat/ba2`
(`frontend.go`, `sensor.go`, `envmaker.go`). Disassembly was read with `asm.sub.var=false`: r2's
`var_Nh` operand names are **not** `sp+N`, so never read stack offsets from listings that use them.

Legend: **[V]** read from the code instruction by instruction, **[A]** assumption or only partly traced.
Notation is the same as 03: `fcvtzs` truncates and saturates, `fma` is fused, `f32`/`f64`.
Every float comparison is written the way the branch behaves on NaN (`!(a >= b)` and `a < b` differ).

The `peakss::BeatInfoAnalyzer` contract is in **§7**. That section is self-contained, so the
BeatInfoAnalyzer owner can read it alone.

## 1. Call chain and the default `Create` arguments

```
CBeatAnalyzeThread::analyze                      0x100150a70
  BALibWrapper(1); if mode(+0x38d0) in {2,3,4}: SetVersion(2)                 (0x10015189c)
  BALibWrapper::Create(varied, sr, total, b, c, d, e)            0x101f78d7c
     -> BA_Create{Const,Varied}{44k,48k} -> new Analyzer(0x3b70) ; Analyzer::create(sr, total, b, varied, c, d, e) 0x10116fe04
  loop: CBeatAnalyzeThread::getStreamAt(reader, pos, s16L, s16R, 512, fL, fR, cnt)   0x1001570b4
        BALibWrapper::SetSample(fL, fR, cnt)  0x101f78edc -> BA_SetSample 0x1011aed78 -> Analyzer::setSample 0x1011700ac
           ... when all `total` frames are in: Analyzer::analyze(bool&) 0x10117045c
```

| arg | source (cbat_analyze decompile ~l.830–847) | default (HP on, Normal, 44.1 kHz MP3) |
|---|---|---|
| varied | `mode==1 \|\| mode==4` | **false** (mode 3) [V] |
| sr | `uStack_ee8` = decode rate (`+0x3930`) | **44100** [V] |
| total | `uStack_ec8 = reader length − 1` (0 if the length is 0) | **len−1** [V] |
| b | `(+0x3900 \|\| +0x3906 \|\| +0x3907) ? 0x20 : 0` | **0x20** [A: b=0 clears `Analyzer+0xb`, which disables BeatSensor, UnitEnvelopeMaker and UnitBeatAdjust and makes `analyze` a no-op, so every beat analysis needs b≠0] |
| c | `+0x279` (=1 if `+0x270`, else `+0x271`) | 1 [A]. It only enables LoudViewMaker (it reads the band buffers and never writes them, see §5.5) |
| d | `+0x27a` | 1 [A]. ZoomViewMaker only |
| e | literal 0 | 0 → `Analyzer+0xe=0`, `+0xf=1` (setSample requires +0xf) [V] |

After `Create`: mode 3 → `SetBpmHendou(0)`, mode 4 → `SetBpmHendou(1)` (Analyzer+0x2d) [V].

The `SetSample` feed reads `min(2·sr, total−pos)` frames per call (float buffers of `2·sr`), and
getStreamAt reads them in 512-frame pieces. All later stages re-block internally and are
block-size independent [V].

## 2. Sample scaling: the open question from 03 §0, resolved [V]

`CBeatAnalyzeThread::getStreamAt` @1001570b4 does **not** use the float `getStreamAt`. It calls
`PcmReaderTemplate<Float2>::getStreamAt(int, short*, short*, int)` @102877c80:
```
v = x * 32768.0f (movi 0x47000000)          per channel, L -> first short*, R -> second
v = (v > 32767.0f /*0x46fffe00*/) ? 32767.0f : (v < -32768.0f) ? -32768.0f : v   (b.le / b.ge; NaN -> -32768)
s16 = fcvtzs(v)
```
It then converts back with `scvtf` (int16 → f32, no scale; 8-lane NEON and scalar paths are
identical). **The floats that reach SetSample are therefore integers in int16 scale.** For MP3
input the reader's floats are `int16/32768`, so this round trip is exact and gives back the
decoder's int16 samples. Mono files have L = R.
`pcm.Sample` / `pcm.Interleave` (`engines/go/audio/pcm`, shared with key and cue) and `ba2.FrontEnd`
implement this. Only samples `[0, total)`,
with `total = len−1`, are ever fed.

## 2b. The legacy PCM feed is the same timeline as the ML reader (audit, 2026-11) [V]+[E]

Audited instruction by instruction, because the legacy verdicts flip under a 1-sample shift (06 §6).
Result: **no legacy-specific seek, priming, decoder-delay compensation or other reader. Do not
look for the remaining legacy errors here.**

* **Reader** (`CBeatAnalyzeThread::analyze`, decompile ~l.292): `new PcmReaderTemplate<Float2>(path =
  DataSource vfn+0x28, sr = 0, Priority 0, 0xd55, 0, factory = nullptr)`. The madmom one is `(path, sr,
  Priority −1, 0xd55, 0, nullptr)`. Both use the default `AudioReaderFactory`, so both get the same `FileReadMp3`
  and the same mpg123 flags (01 §5). `ReaderImpl::setReader` @102879d30 (0x102879e7c): `if sr == 0: sr =
  fileSR; if sr != fileSR: new SampleRateConverter`. So sr = 0 and sr = 44100 give the same unresampled reader.
  For SR ∉ {44.1k, 48k} the reader is rebuilt with sr = 48000 or 44100 (01 §1).
* **Length / total**: `total = *(int*)(reader+0x1f8) − 1` (the same field madmom reads); `Create(…, total, …)`.
* **Start**: fresh analysis: `+0x288 = 0`. Then `setPosition(0 & ~0x1ff)` (vtable[5] = 0x102874dec), then
  `isReady(0, 2·sr)` polled every 10 ms (vtable[0xb] = 0x1028752d8, 3000 tries, then it throws "Timeout at
  BeatAnalyzeThread (1)"). The else branch, which resumes from a non-zero `+0x288`, only runs on a restart.
* **Loop** (0x100153580…): `while pos < total: n = getStreamAt(reader, pos, s16L, s16R, 512, fL, fR,
  min(2·sr, total−pos)); if n == 0 break; SetSample(fL, fR, n); pos += n`.
  `CBeatAnalyzeThread::getStreamAt` @1001570b4 reads in pieces of `min(512, cnt−done)`. For each piece it polls
  `isReady(pos+done, k)` (0xbb9 tries), calls the int16 reader @102877c80 at `pos+done`, and writes the result
  back to `fL/fR[done..]` with `scvtf` (§2). It advances by the count returned. If the reader returns 0, the
  rest of the request is **zero-filled** and the full `cnt` is still returned. In normal reads there is no overlap
  and no duplication.
* `BALibWrapper::SetSample` @101f78edc → `BA_SetSample` @1011aed78 → `Analyzer::setSample`: a plain pass-through
  (version 2). The `+0x3901` blend `fL = fR + a·fL·b` happens after `SetSample`, so the legacy lib never sees it.
* **Ring buffer** (shared by both paths): `updateWritePoint` @10287598c calls `readStream(start+written,
  min(0x2800, len−1−pos))`. FileReadMp3 is therefore read sequentially in 10240-frame pieces. Ring buffer
  `getStreamAt(int, Float2*, int)` @102874f3c is a plain copy with no in-point or delay offset. Our 512-frame
  emulation gives bit-identical PCM to 10240-frame reads on all 16 Wired files.
* `getFileDelayTimeSec` (decompile ~l.1857) is read only when the DataSource type (vfn+0x38) is 8
  (streaming/SoundCloud), and only on the beat-*result* side. The "fix misalignment … mp3 imported before 1.5.4"
  text is a Localize.cpp preference string (xref 0x101bae6cc). Nothing in the analyze thread references it, so
  it does not apply to new analyses.
* **Empirical check** (v0; legacy PCM changed, ML path unchanged; baseline 13/16):

  | legacy-feed variant | exact |
  |---|---|
  | as implemented (1152 zeros + non-gapless, total = len−1) | **13/16** |
  | total = len or len−2 | 13/16 (same set) |
  | delay ±1 / ±2 samples (raw or with positions compensated) | 2–3/16 |
  | ±529 (decoder delay) | 0/16 |
  | no Xing lead-in (−1152) | 0/16 |
  | gapless (−1681) | 0/16 |

  Every timeline shift breaks 10 or more of the 13 exact tracks. Each of them is chaotic under a 1-sample shift
  (for example 230060979: BPM 9200 → 9201/9199). This pins the legacy timeline to the implemented one, to the
  sample. +1 makes 69443345 exact only by chance (209453219 and 17765000 also stay exact under +1, and the other
  tracks break). The emulated PCM also equals a plain libmpg123 non-gapless decode delayed by 1152 on all 16
  files, except inside the final frame.

## 3. Analyzer (0x3b70) — fields used here

| off | type | value / meaning |
|---|---|---|
| 0x08 / 0x09 / 0x0a | u8 | created / ? / SimpleEnvelope enable (create zeroes it; no writer found → 0) |
| 0x0b | u8 | `b != 0` — beat path enable (also the Focus gate) |
| 0x0c, 0x0d | u8 | c (LoudView), d (Zoom) |
| 0x0f | u8 | `!e` (setSample enable) |
| 0x10 | u8 | analyze-done latch |
| 0x14 | i32 | sr |
| 0x18 | i32 | block = **sr/75** (u16 magic division @0x10116ff18: `q=(sr&0xffff)*0xb4e9>>16; blk=(q+((sr−q)&0xfffe)/2)>>6`) = 588 / 640 [V]. (Earlier drafts said sr/100 = 441 — wrong.) |
| 0x1c | i32 | total |
| 0x20, 0x24 | i32 | 0, total |
| 0x28 | i32 | 0x20 (stored by `*(u64*)(+0x24)=0x20<<32`). Replaced by b only if varied and b is a power of two ≥ 4 |
| 0x2c | u8 | varied |
| 0x2d | u8 | bpmHendou (SetBpmHendou; also written by BIA through a pointer) |
| 0x30 | f32[blk] | mono block |
| 0x38 | i16[2·blk] | interleaved int16 block |
| 0x40, 0x44 | i32 | frames consumed, block fill |
| 0x48 | f32 | BPM (BIA return value) |
| 0x50 | i32 | offset (getOffsetCalc) |
| 0x58 | vector<BeatInfo> | legacy beat list (BIA output) |
| 0xe8 | vector<BeatInfo> | **BeatSensor candidate list** (filled by BeatListSignal) |
| 0x100 | BeatSensor | §5 |
| 0x580 | BeatListSignal | vtbl 0x1052507e0; +8 BeatSensor*=this+0x100, +0x10 vector*=this+0xe8, +0x18 i32 sr, +0x1c u32 stat counter (0 from ctor) |
| 0x5a0 | SimpleEnvelopeMaker | not used (+0xa = 0) |
| 0x5e8 | UnitEnvelopeMaker | §6 |
| 0x650 | UnitBeatAdjust | 03b (created only if !varied) |
| 0x700 / 0x3af0 | LoudViewMaker / ZoomViewMaker | waveform only |

`create`: `BeatSensor::create(this+0x100, sr, 0, total, 8, 6)`, `+0x110 (BeatSensor+0x10) = this+0x580`,
then SimpleEnvelopeMaker/UnitEnvelopeMaker/UnitBeatAdjust(if !varied)/LoudView/Zoom create [V].

## 4. Analyzer::setSample(float* L, float* R, int n, bool&) @1011700ac [V]

The frames are re-blocked into `blk = sr/75` (588 @ 44.1 kHz, 640 @ 48 kHz; Analyzer+0x18). The fill is kept across calls. For each frame:
`mono = (R + L) * 2^-16` (f32, exact) and `i16 = (int16)fcvtzs(L), (int16)fcvtzs(R)`. When a block is
full, or when consumed ≥ total (the final partial block):
```
if +0xa == 0 and +0xb:  BeatSensor::put(mono, fill, +0xc ? &LoudViewMaker : NULL)
UnitEnvelopeMaker::putSample(i16, fill)          (if +0xb)
UnitBeatAdjust::putSample(i16, fill)             (if +0xb && !varied)   — 03b
ZoomViewMaker::putSample                         (if +0xd)
```
The loop exits when consumed ≥ total, and then `Analyzer::analyze` runs (§8).

## 5. peakss::BeatSensor (Analyzer+0x100)

### 5.1 Layout

| off | type | meaning |
|---|---|---|
| 0x00 | i32 | nBands = 6 (create arg 5) |
| 0x08 | f32*[nb] | band buffers, `sr/75` floats each |
| 0x10 | BeatListSignal* | listener |
| 0x18 | IirPassFilter[nb] (0x30 each) | band filters |
| 0x20 | BandDetector[nb] (0xa0 each) | peak pickers ("B" below) |
| 0x28 | PeakBuffer[nb] (0x50 each) | ("A" below) |
| 0x30 | f32[nb] | decimation accumulators |
| 0x38 | i32 | decimation = 8 (create arg 4) |
| 0x3c | i32 | decimation counter |
| 0x40/0x48/0x50 | f32/u64/f32 | last selected band iv / pos / val (not read by BIA) |
| 0x58 | i64 | `+= n` per put, reset on select (unused) |
| 0x60 | f32 | float(sr) |
| 0x64 | i32 | `sr/75` (588/640) put sub-block |
| 0x68 | i32 | frame counter (reset 0) |
| 0x6c, 0x70 | i32 | start = 0, total |
| 0x74 | i32[256] | tempo histogram (BPM int) |
| 0x474, 0x478 | i32 | histogram lo/hi, reset to {200, 40} (q @0x1037e5d08) |

**PeakBuffer A (0x50)**: +0 i32 band index, +4 f32 iv (ms), +8 `PeakInfo*` ring (0x180 bytes = 32 ×
`PeakInfo{i32 pos; f32 val; f32 iv}`, zeroed), +0x10 i32 write idx, +0x14 i32 count, +0x18 i32 cap = 32,
+0x20 u64 previous peak pos, +0x28 u64 `(u64)(sr·0.29)` and +0x30 `(u64)(sr·3.333)` (f64, q @0x1037e7c50;
unused in this path), +0x39 u8 hit flag, +0x3c f32 dev (FLT_MAX), +0x40 i32 count, +0x44 f32 val, +0x48 u64 pos.

**BandDetector B (0xa0)**: +0 i32 state, +8 u64 minInt `= fcvtzu(float(u64 sr)·0.29000002f)` (12789),
+0x10 f32 thr, +0x14 f32 step, +0x18 f32 dstep, +0x1c f32 minThr `= (f32)__exp10(-3.0)`,
+0x20 i32 phase, +0x24 i32 dur, +0x28/+0x2c/+0x30 f32 0.75/0.5/0.5 (q @0x1037e7c40 + 0x3f000000),
+0x38 u64 `fcvtzu(srf·1.7f)` (74970), +0x40 and +0x48 u64 `fcvtzu(srf·1.3f)` (57329), +0x50 u64 phase
start, +0x58 u64 sample counter (reset = start), +0x60 i32 decimation (= BeatSensor+0x38 = 8),
+0x64 f32 peak, +0x68/+0x70 u64 peak pos, +0x78 u64 sr, +0x80 i32 source band (−1 = filter),
+0x84 u8 moving-average enable, +0x88 i32 MA length, +0x8c i32 MA idx, +0x90 f32* MA ring,
+0x98 f32 MA sum. `reset()` @1011a0754 restores thr = minThr, state 0, step/dstep 0, counters 0, and
zeroes the histogram and MA rings.

### 5.2 Bands (create @10119fffc, nb = 6) [V]

`fs = (f32)sr`. Q = 0x3f3504f3 (0.70710677f).

| band | filter | then |
|---|---|---|
| 0 | `createLowPathFilter(283, fs, Q)` — 2 identical biquads | \|·\| |
| 1 | `createBandPathFilterW(150, fs, 1.5)` — 2 identical | \|·\| |
| 2 | `createMidPathFilterB(283, 7900, fs, Q)` — HP283, LP7900, HP283, LP7900 | \|·\| |
| 3 | `createHiPathFilter(7900, fs, Q)` — 2 identical | \|·\| |
| 4 | through filter (never run): **copy of band 0** after its \|·\| | MA subtract, L = max(fcvtzs(fma(f32 sr, 0x3a83126f, 0.5f)), 2) = 44 |
| 5 | through filter (never run): **copy of band 3** | MA subtract, L = max(fcvtzs(fma(f32 sr, 0x3951b718, 0.5f)), 2) = 9 |

(nb = 4: LP283, BPW150, MidB(283, 6000), HP6000; nb = 3: BPW150, MidB(283, 6000), HP6000 — not used.)

### 5.3 IirPassFilter (0x30) and its coefficients [V]

+8 i32 nStages, +0x10 `balib::IirFilter[]` (new[] with an elt-size-0x58 cookie; each stage has
b0 b1 b2 a0=1 a1 a2 at +8..+0x30 and state x2 x1 y2 y1 at +0x38..+0x50, zeroed), +0x18 i32 buffer
size, +0x20/+0x28 f64* ping-pong buffers.
All coefficients are f64, with `w = (f64(fc) * 0x401921fb54442d11) / f64(fs)` and
`(s, c) = __sincos_stret(w)`:
* LP @101146950: `alpha = s/(Q+Q)`; `inv = 1/(alpha+1)`; `b0 = b2 = fmsub(c,.5,.5)·inv` (= (0.5−c·0.5)·inv);
  `b1 = inv − c·inv` (fused); `a1 = (c·−2)·inv`; `a2 = inv − alpha·inv` (fused).
* HP @101146844: `b0 = b2 = fma(c,.5,.5)·inv`; `b1 = (−(c+1))·inv`; a1 and a2 as for LP.
* BPW @101146bf4: `x = ((f64(BW)·0x3fd62e42fefa39ef) · w) / s`; `alpha = sinh(x)·s` (libm sinh);
  `b0 = alpha·inv`, `b1 = 0`, `b2 = (−(sinh·s))·inv`, `a1 = (c·−2)·inv`, `a2 = inv − alpha·inv`.
* MidB @101146a54: 4 stages HP(f1), LP(f2), HP(f1), LP(f2), all with the same Q.

`operate(const float* in, float* out, int n)` @101146e30: `buf0 = (f64)in`; stage k runs
`buf[k&1] → buf[(k+1)&1]`; `out = (f32)buf[nStages&1]` (fcvtn, RNE). The stage recurrence
`balib::IirFilter::operate` @101146588 is the same as the 2D filters in 03b:
`t = x·b0; t = fma(x1,b1,t); t = fma(x2,b2,t); u = y1·a1; u = fma(y2,a2,u); y = t − u`.
Stage 0 coefficients (b0, b1, b2, a1, a2) for checking a reimplementation:
```
44100 LP283   0x1.9e50ae5d2b190p-12 0x1.9e50ae5d2b190p-11 0x1.9e50ae5d2b190p-12 -0x1.f167f968afb85p+0 0x1.e39f1b288e062p-1
      BPW150  0x1.784f0690d95dcp-7  0                    -0x1.784f0690d95dcp-7 -0x1.fa012d6df1740p+0 0x1.f43d87cb79352p-1
      HP283   0x1.f19bc37e7b5dap-1 -0x1.f19bc37e7b5dap+0 0x1.f19bc37e7b5dap-1 -0x1.f167f968afb85p+0 0x1.e39f1b288e062p-1
      HP7900  0x1.bf25d1a7f12d3p-2 -0x1.bf25d1a7f12d3p-1 0x1.bf25d1a7f12d3p-2 -0x1.0d352b865dc83p-1 0x1.c459df2612494p-3
48000 LP283   0x1.5e8535f9b91a9p-12 0x1.5e8535f9b91a9p-11 0x1.5e8535f9b91a9p-12 -0x1.f29763d38c19ap+0 0x1.e5de0a42150fcp-1
      BPW150  0x1.5a0e5fdf4223ap-7  0                    -0x1.5a0e5fdf4223ap-7 -0x1.fa7ec6df56759p+0 0x1.f52f8d0105eeep-1
      HP7900  0x1.e14cc68cc9f8ep-2 -0x1.e14cc68cc9f8ep-1 0x1.e14cc68cc9f8ep-2 -0x1.45a9746a31c62p-1 0x1.f3c062bd88ae5p-3
```

### 5.4 put(const float* in, int n, void* lv) @101187478 [V]

```
while n > 0:
  if lv == NULL && frame >= total: return
  m = min(sr/75, n)
  for b in bands:                                    # ascending, so band 0/3 are ready before 4/5
     if B.src >= 0: buf[b] = copy(buf[B.src], m)
     else:          buf[b] = |IirPassFilter[b].operate(in, m)|          (fabs, f32)
     if B.ma: for i: sum = sum + (x − ring[idx]);  y = fmaf(−sum, 1.0f/L, x) (fmsub);  y = fmaxnm(y, 0);
                     ring[idx] = x; idx = (idx+1) % L; buf[b][i] = y
  if lv: lv->analyzePeak(in, NULL, buf[2], buf[3], m)                    (vtbl+0x10; read-only for these buffers)
  n -= m
  for j < m:
     frame++ ; if frame < start: continue ; if frame >= total: break     # samples 0..total−2 are used
     acc[b] += buf[b][j]  (f32, all b)
     if ++dcnt < 8: continue
     dcnt = 0
     for b: cell(b, acc[b] / 8.0f); acc[b] = 0
     sel = selectBand()
     if sel: store sel iv/pos/val; for b with A[b].flag: listener->changeStat(A[b].iv, (i32)A[b].pos48, A[b].val44, &A[b])
  in += m
```
**cell(b, v)** (0x1011877a0–0x1011879f4). `pos = B.pos58 += 8` (u64), so cell d, which covers PCM
samples `[8d, 8d+8)`, gets **pos = 8(d+1)**:
```
A.flag = 0;  thr = B.thr = B.thr − B.dstep
if B.st == 1:
   if B.peak >= v: ref = B.ppos70
   else: B.ppos68 = B.ppos70 = pos; B.peak = v; B.thr = 0.75f·v; B.ph = 0; B.dur = (i32)B.d38;
         B.step = B.dstep = 0; B.t50 = pos; ref = pos
   if (u64)(pos − ref) < B.minInt: return
   B.st = 0;  prev = A.prev; A.prev = B.ppos68;  iv = 0
   if prev != 0: iv = (f32)(u64)(B.ppos68 − prev) * 1000.0f / (f32)(u64)sr;  A.iv = iv;  A.flag = calcBeat(A, iv)
   push A.ring {pos=(i32)B.ppos68, val=B.peak, iv}; A.cnt = min(cnt+1, 32); A.idx = (idx+1) % 32
   if A.flag: A.val44 = B.peak; A.pos48 = B.ppos68
   return
if B.st != 0: return
if !(thr >= B.minThr): thr = B.thr = B.minThr
if !(B.dur >= (i32)pos − (i32)B.t50):            # phase timeout
   ph 0: B.ph = 1; X = B.d40; B.dur = (i32)X; T = 0.5f·B.peak
   ph 1:           X = B.d48; B.dur = (i32)X; T = 0.5f·thr
   B.step = (thr − T) / (f32)(u64)X;  B.dstep = B.step · (f32)8;  B.t50 = pos
if thr > v: return
B.ppos68 = B.ppos70 = pos; B.peak = v; B.thr = 0.75f·v; B.dur = (i32)B.d38; B.ph = 0; B.step = B.dstep = 0;
B.t50 = pos; B.st = 1
```

### 5.5 PeakBuffer::calcBeat(f32 iv) @10119fa00 and calcBeat_s @10119faec [V]

Tables (12 bytes each: lo, hi, units). `s_BaseTbl` @0x1037e7da0 (9 entries) and `s_CompTbl` @0x1037e7e0c
(9 entries; the 10th slot is a typeinfo string and is never read):
```
Base: (500,1276,1.5) (468,1071,1.25) (923,2142,2.5) (290,638,.75) (320,860,1) (290,428,.5) (666,1714,2) (1500,3333,4) (1125,2580,3)
Comp: (1500,3333,4) (923,2142,2.5) (666,1714,2) (500,1276,1.5) (468,1071,1.25) (320,860,1) (290,638,.75) (290,428,.5) (1125,2580,3)
in(T,x) := !(T.lo >= x) && !(T.hi <= x)
tol(x)  := (f32)fminnm((f64)x * 0x3fa47ae147ae147b /*0.04*/, 20.0)
```
`calcBeat_s(iv, start, f=4.0f, &mean, &dev, &cnt)`: ring element `e(k) = ring[(idx+cap−1−k) % cap]`
(k = 0 is the most recent stored peak, i.e. the one *before* the current peak).
```
if start > 8: return −1
i = first i in [start, 8] with in(Base[i], iv), else return −1
loop over base entries:
  c = Base[i].u; s5 = iv/c; t = tol(s5); s7 = (c < f) ? f : f+f; sum = iv; k = 0; w2 = idx+cap−2
  repeat (element k):
     x = e(k).iv; find j ≥ 0 with in(Comp[j], x) and |x/Comp[j].u − s5| < t (on a tolerance miss, continue from j+1)
     none → FAIL
     sum = x + sum; c = Comp[j].u + c
     if c == s7: DONE
     if c > s7: if s7 <= f or 16.0 <= s7 or 16.0 <= c or k+2 >= cnt: FAIL;  s7 = s7+s7; if k >= 29: FAIL; k++; w2 = idx+cap−2−k
     else:      if c >= s7 or k > 28 or k+2 >= cnt: FAIL; k++; w2−−
  DONE: mean = sum/s7; dev = |mean − s5|; n = k+1; t1 = tol(mean); r = 1.0f/mean
        loop: x = ring[w2 % cap].iv; q = truncf(fmaf(x·4, r, .5f))·0.25f; q = q > 2.5f ? truncf(q+.5f) : q; q = fminnm(q, 4)
              if |x/q − mean| >= t1: cnt = n; return i+1
              if n > 28 or n+2 >= cnt: cnt = n+1; return i+1
              w2−−; n++
  FAIL: if i >= 8: return −1; i = next i' in (i, 8] with in(Base[i'], iv), else return −1
```
`calcBeat(iv)`: `r = calcBeat_s(iv, 0, …)`. While `r >= 0`: if `mean >= 332.0f && best < cnt` then
`A.iv = mean, A.dev = dev, A.c40 = cnt, best = cnt, found = 1`; reset `cnt = 0, dev = FLT_MAX`;
`r = calcBeat_s(iv, r, …)`. Return found. The accepted beat interval is therefore ≥ 332 ms, i.e. ≤ 180.7 BPM.

### 5.6 selectBand() @101187b1c [V]
```
best = NULL, bdev = FLT_MAX
for b with A.flag:
   bi = fcvtzs(60000.0f/A.iv + 0.5f);  w = max(fcvtzs(4.0f/(A.dev+1.0f)), 1)   (csinc)
   hist[bi] += w (no bounds check);  lo = min(lo, bi); hi = max(hi, bi)
   if !(A.dev >= bdev): bdev = A.dev, bidx = bi, biv = A.iv, best = &A
mode = first argmax of hist[lo..hi] with count > 0 (else −1)
if !best: return NULL
miv = 60000.0f / (f32)mode
if mode < 1: if mode < 0: return NULL; mode = 0; goto CONF
t = tol(biv)
if |miv − biv| <= t: goto CONF
loop:
   if !(|2miv − biv| > t && |0.5miv − biv| > t): goto CONF
   if hist[bidx] < 3: return NULL
   (olo, ohi) = (lo, hi); (lo, hi) = (200, 40); if olo > ohi: return NULL
   for i in [olo, ohi]: x = 60000.0f/i; if all of |x−biv|, |2x−biv|, |0.5x−biv| > t: hist[i] = 0
                        elif hist[i]: lo = min(lo, i); hi = max(hi, i)
   if lo > hi: return NULL; mode = argmax; miv = 60000.0f/mode
   if mode <= 0: (mode < 0 → NULL; else mode = 0 → CONF)
   if !(|miv − biv| > t): goto CONF
CONF: if hist[mode] < 3: return NULL
   for b with A.flag: t_b = tol(A.iv); if all of |miv−A.iv|, |2miv−A.iv|, |0.5miv−A.iv| > t_b: A.flag = 0
   return best
```
The histogram is never decayed. It persists for the whole track.

### 5.7 BeatListSignal::changeStat(f32 iv, i32 pos, f32 val, PeakBuffer* pb) @101186de4 [V]

`pos` and `val` are ignored. `ctr` = BeatListSignal+0x1c.
```
c = pb->c40; ctr += c + 2
if c < −1: goto END
b27 = fcvtzs(600000.0f/iv + 0.5f) (BPM×10), t = tol(iv), r = 1.0f/iv
for k = c+1 down to 0:                                     # c+2 peaks; k = 0 is the current peak
   e = pb->ring[((pb->idx + ~k) + cap) % cap]
   q = truncf(fmaf(e.iv·4.0f, r, 0.5f)) · 0.25f
   ub = upper_bound(vec, e.pos)  (first index with pos > e.pos)
   at = ub
   for j = ub−1 down to 0 while vec[j].pos == e.pos:
       b13 = fcvtzs(600000.0f/vec[j].iv + 0.5f)
       if b13 == b27 || 2·b13 == b27 || 2·b27 == b13 || (all of |s−iv|, |2s−iv|, |0.5s−iv| > t; s = vec[j].iv):
           if (ctr & 0xff) <= (vec[j].stat & 0xff) (unsigned): skip this k
           else: erase vec[j]; at = ub − 1
           break
       # a nearby but not octave-equal tempo: keep scanning older same-pos entries
   vec.insert(at, {pos=e.pos, q, iv, stat=ctr, band=pb->band, b14=0})
END: ctr = (ctr + 0x100) & 0xffffff00
```
So `stat & 0xff` = c+2 (the support count of the emitting run), and `stat >> 8` = the index of the
changeStat call.

## 6. UnitEnvelopeMaker envelope (Analyzer+0x5e8) [V]

create @1011af4f8: +8 total, +0xc/+0x10 = 0, +0x14 sr, +0x18 blk = 128, three 1 KiB buffers
+0x20/+0x28/+0x30 (f64[128]), +0x38/+0x40 `LowPathFilter2D(150.0, f64 sr)`, +0x48
`LowPathFilter2D(5.0, f64 sr / 128.0)`, +0x50 `HighPathFilter1D(0.5, f64 sr / 128.0)` (the filter math is in
03b), +0x58/+0x60 `int16[(total+127)/128]` zeroed.
putSample(short* i16, n) @1011af704 keeps a 128-frame fill across calls:
`buf20[i] = (f64(R) + f64(L)) * 0.5`. On a full block, or when the running count `+0xc >= total`:
`LP150a(buf20 → buf28, take)`, `LP150b(buf28 → buf30, take)`, then **only element 0**:
`e = |buf30[0]|`, `LP5(e)`, `HP1D(·)` (n = 1), and `out[(+0xc − take)/128] = (int16)fcvtzs(y)` (strh wraps).
`UnitEnvelopeMaker.PutSample` reproduces it for any call blocking.
This array is consumed by `UnitEnvelopeMaker::analyze` (§8), not by BIA.

## 7. BeatInfoAnalyzer input contract

`Analyzer::analyze(bool& r)` @10117045c (runs once: `+0x10` latch, requires `+8 && !+9 && +0xb`):
```
std::vector<BeatInfo> cand = Analyzer+0xe8;            // a copy (vector::assign)
BeatInfoAnalyzer bia;                                  // ctor @1011a0860 (local, sp+0x30)
BeatInfoAnalyzeInfo info;                              // local, sp+0x20
info.nBands = *(int*)(Analyzer+0x100);                 // = 6
info.beats  = &cand;
info.sr     = Analyzer+0x14;
x = Analyzer+0x28 (= 0x20);  a5 = x > 7 ? x>>1 : 0;  a6 = x > 7 ? (x>>1) − 4 : 0
float bpm = bia.analyze(&info, Analyzer+0x58 /*out*/, total=Analyzer+0x1c, 4, a5 /*16*/, a6 /*12*/,
                        varied=Analyzer+0x2c, UnitBeatAdjust::get_pdata_low() /*Analyzer+0x650+0x78*/,
                        (bool*)(Analyzer+0x2d), r);     // @0x101170544
Analyzer+0x48 = bpm
```
Register mapping: x0 = &bia, x1 = &info, x2 = &out, w3 = total, w4 = 4, w5 = 16, w6 = 12, w7 = varied,
[sp] = short* pdata_low, [sp+8] = bool* hendou, [sp+0x10] = bool& r (BALibWrapper+0x10 through
SetSample).

**BeatInfoAnalyzeInfo** (24 bytes on the stack; only these fields are written):

| off | type | value |
|---|---|---|
| 0x00 | i32 | nBands = 6 |
| 0x04 | — | uninitialised padding |
| 0x08 | vector<BeatInfo>* | → copy of the BeatSensor candidate list |
| 0x10 | i32 | sr (44100 / 48000) |
| 0x14 | — | uninitialised |

**peakss::BeatInfo** (24 bytes) as the front end fills it (`BEATINFO_DTYPE`):

| off | type | candidate semantics (§5.7) | Focus/legacy semantics (03) |
|---|---|---|---|
| 0x00 | i32 | peak position in samples at sr, = 8·(cell+1), on the fed-PCM timeline (index 0 = first decoded sample, incl. the 1152 Xing zeros for MP3) | pos |
| 0x04 | f32 | q = (interval before that peak) / iv, rounded to ¼ (`truncf(fmaf(e.iv·4, 1/iv, .5))·.25`) | 0 |
| 0x08 | f32 | iv = beat interval in ms of the emitting band (calcBeat mean, ≥ 332) | interval ms |
| 0x0c | i32 | stat = (call# << 8) \| (support c+2) | numBar |
| 0x10 | i32 | band 0..5 | −1 |
| 0x14 | u8 | 0 | 0 |
| 0x15–0x17 | — | padding (stack garbage in the app) | |

The list is sorted by pos (stable: equal positions in insertion order). Several entries may share
a pos, coming from different bands or calls with non-octave-related tempi.
Other inputs: `pdata_low` = UnitBeatAdjust envelope L (int16[cap+1], 11.1 kHz-ish index = pos/4; see
03b §5), created and fed only in constant mode. `*(bool*)(Analyzer+0x2d)` holds `SetBpmHendou`'s
value (0 in mode 3). `out` (Analyzer+0x58) is empty on entry.
Go: `ba2.FrontEnd(pcm, sr, opt)` → `*ba2.Inputs` (beats, pdata_low, UEM envelope, tempo histogram
and the scalar arguments).

## 8. After BeatInfoAnalyzer::analyze returns (@0x101170548 …)

1. `Analyzer+0x48 = bpm` (f32). `+0xa` is 0, so `SimpleEnvelopeMaker::analyze` is skipped [V].
2. **`UnitEnvelopeMaker::analyze(bpm, Analyzer+0x58, varied)` @1011afa1c** — it is not a no-op. It
   **edits the legacy beat list in place** (2.3k instructions). It returns void, and the BPM is not
   changed. Structure [A, from the decompile, not yet transcribed]:
   * Returns at once if `bpm <= 0` or fewer than 2 beats.
   * Uses the UEM envelope (§6, index = pos/128) to find envelope peaks near each beat.
   * Constant mode only (`!varied`, 0x1011b0???/decompile l.750–1001): counts the beats whose
     nearest envelope peak is more than ¼ beat (`sr·60/(128·bpm)·0.25`) away. If more than half
     are, it moves the peak set by ±½ beat (`fcvtzs(spb128·0.5+0.5)`). This is the "Urahaku"
     (off-beat) correction.
   * Picks a bar phase from 4 accumulators (+983.04 steps), then **renumbers `BeatInfo+0x0c`
     (numBar) = ((base+i) & 3) + 1**. If the off-beat correction fired, it also **shifts every
     pos** by `128·peak[1 or 2] − beats[1].pos` (decompile l.1504–1560).
   * Tail: if `last.pos < total`, it appends `last.pos + (int)(sr·0.001·last.iv + 0.5)` when that is
     below total, otherwise it pops the last beat. Head: if `beats[0].pos < 0` it erases it; else if
     `beats[0].pos >= sr·0.001·iv0 + 0.5` it inserts one beat before it (numBar decremented).
3. `getBpm()` @10118667c = `fcvtzs(fma_s(+0x48, 100.0f, 0.5f))`. `getBeatList()` = +0x58 (count
   = BA_GetBeatNum). `getOffsetCalc()` @1011866c4 (03b §8) runs on **+0x58 after step 2**. Its
   result is a beat *index*, `r−4`, times `sr·60/bpm`, so the head insertion and removal in step 2
   change the offset by whole beats. For a bit-exact GetOffsetCalc, step 2 must be transcribed
   (open item 1).

## 9. Self-check: Spoon – Revenge (44.1 kHz, 6 522 624 decoded samples)

Front end on the decoded MP3 (≈1 s):
```
Create(varied=0, sr=44100, total=6522623, b=0x20); BIA args: nBands=6 sr=44100 total=6522623 4 16 12 varied=0
sensor: peaks 932, calcBeat calls 926, selectBand hits 226, changeStat calls 235, hist range 123..142
candidates: 1845, pos 19432..5760912, sorted; per band [197, 441, 481, 133, 362, 231]
iv median 480.86 ms (124.8 BPM); top iv-BPM 125.7 (113), 125.9 (100), 124.4 (98)   — DB BPM 125.84
tempo hist: 126:6, 124:5, 125:2, 123:1, 127:1, 142:1
pdata_low int16[1630656] (1630655 written, max 9190); UEM env int16[50958] (−3020..4550)
```
All 16 Wired tracks: 415–12 438 candidates, except **3151758 Matmos – Action at a Distance: 18**
(479 peaks, only 17 of 473 calcBeat hits, 5 selectBand hits; the first candidate is at 58 s because
`hist[mode] >= 3` is reached late; the tempo family 77.2 BPM is present). Checks made: a synthetic
77.17 BPM click track gives 468 candidates at a median of 77.170 BPM, and 125.84 gives 697 at
125.844, so the low-tempo paths of calcBeat_s work. The scaling is int16 → mono ∈ [−1, 1] (§2).
The only absolute level in the sensor is minThr = 0.001, and this track is quiet (mean pdata_low
1341 vs 2551 for Spoon). The thresholds are a 1.7 s hold at 0.75·peak, then a decay over 1.3 s.
They are relative, so a dynamic, irregular track legitimately yields few peaks. No transcription
error was found. Treat as [A] until the app's legacy BPM/hendou for this track is confirmed.
There is no app-side ground truth for these intermediate structures. The check is that they are
plausible (tempo agrees with the DB BPM, the list is sorted, no histogram out-of-bounds).

## 10. Open questions and confidence

1. **UnitEnvelopeMaker::analyze** (§8.2) must be transcribed for a bit-exact `getOffsetCalc`
   (assigned to a separate agent; §6 here gives its envelope input).
2. b = 0x20 and c = d = 1 for a fresh analysis are inferred from the flag logic, not from runtime
   values. c and d do not affect the beat outputs.
3. Analyzer+0xa is never set by any BA2 entry point found, so SimpleEnvelopeMaker is assumed dead.
4. The BeatInfo padding bytes 0x15–0x17 are stack garbage in the app. A consumer must not depend on them.

| item | confidence |
|---|---|
| Sample scaling (§2), Create args except b/c/d | high [V] |
| Analyzer blocking / mono / int16 (§4) | high [V] |
| Filter coefficients and operate (§5.3) | high [V] (every constant decoded from its bits) |
| put / cell state machine (§5.4) | high for structure, medium-high for exactness (transcribed by hand, never run against the app) |
| calcBeat_s / calcBeat / selectBand / changeStat (§5.5–5.7) | medium-high (branch-level transcription; NaN paths mirrored but untestable) |
| UEM envelope (§6) | high [V] |
| BIA contract (§7) | high for layout/args [V] |
| UEM::analyze (§8.2) | low: structure only |
