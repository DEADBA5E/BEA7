# 15 — Mono waveforms: PWAV, PWV2, PWV3

rekordbox 7.2.20 macOS arm64. Implementation: `engines/go/waveform/mono.go`, `mono_loud.go`, `mono_zoom.go`,
`mono_filter.go`. Notation as in 05: `fcvtzs` truncates and saturates, `fma` is fused, `f32`/`f64`.

Legend: **[V]** read from the code instruction by instruction and confirmed bit for bit against the app
(fullh, 16 Wired tracks, 25 library tracks in FLAC/MP3/M4A including the HE-AAC 110633200, 131314975,
190272684, and two synthetic FLACs at 44.1 kHz stereo with partial final blocks and 48 kHz mono).
**[A]** assumption.

| tag | entries | producer (BeatAnalyzer_2_0) | conversion (CBeatAnalyzeThread) |
|---|---|---|---|
| PWAV | 400 | LoudViewMaker, loud wave | notifyLoud: `V_Devide(h) \| color << 5` |
| PWV2 | 100 | LoudViewMaker, dots wave | notifyDots: threshold ladder on `(long)h` |
| PWV3 | ceil(total / (sr/150)) | ZoomViewMaker | notifyZoom: `(int)h \| color << 5` |

## 1. Feed [V]

`BALibWrapper::Create(varied = 0, sr, total, 0x20, c = 1, d = 1, 0)` makes the legacy Analyzer (05 §1,
§3). Only `Analyzer::setSample` @1011700ac feeds the makers. It reblocks the `SetSample` floats into
blocks of `blk = sr/75` frames (588 or 640), the last one partial, and for each block:

* `mono[i] = (R + L) · 2^-16` (f32, exact), `i16 = (int16)fcvtzs(L), (int16)fcvtzs(R)`;
* `+0xa == 0 && +0xb` holds, so it calls `BeatSensor::put(mono, n, &LoudViewMaker)`. `put` runs its band
  filters (05 §5.2) and then `LoudViewMaker::analyzePeak(mono, NULL, |band2|, |band3|, n)`
  (`|MidB(283, 7900)|` and `|HP7900|`). The direct `analyzePeak` calls at 0x1011702c4/0x1011703d4 are on
  the `+0xb == 0` path and never run;
* `ZoomViewMaker::putSample(i16, n)` @10115b044.

Only 44100 and 48000 Hz reach the legacy analyzer (BA_CreateConst44k/48k); other rates are resampled
by the reader first.

The getters: `GetLoudWave(info, 0)` → `Analyzer::getLoudWave` @101186c70 runs
`analyzeLoudColor(+0xa0, num)` and copies `num = LoudViewMaker+0x12a8` entries of `{f32 h; u32 color}`
from `LoudViewMaker+0x2dc`. `GetDotsWave` copies `+0x12b0` entries from `+0xf5c` (`analyzeDotsColor` is an
empty function). `GetZoomWave` returns `ZoomViewMaker+0x3c` entries of `{i16 h; i16 color}` from `+0x40`
as `{(f32)h, (i32)color}`. Entries past `num` stay zero in the app's calloc'd array, so they become
PWAV byte 2 and PWV2 byte 1.

## 2. ZoomViewMaker (Analyzer+0x3af0) [V]

`create(sr, total, 150, normalize = 1)` @10115ae88: `+0x8 total`, `+0x14 sr`, `+0x18 blk = sr/150`,
`+0x20 i16[2·blk]` interleaved block, `+0x28 i16[blk + 2]` mono with 2 samples of history, `+0x30
f64[blk + 2]` filtered with history, `+0x40 {i16 h, i16 color}[(total + blk − 1)/blk]` (zeroed),
`+0x38 i16` track peak, `+0x3c` entry count, `+0x48` normalize flag.

Filter: `k = tan(0x407d73d286bfe4d8 / sr)` (150π/sr, Apple libm `tan`: 0x3f85e29787b1e27b at 44100,
0x3f841b59cc829474 at 48000), `ks = k·√2` (0x3ff6a09e667f3bcd), `inv = 1/((ks + 1) + k²)`,
`a1 = (2k² − 2)·inv`, `a2 = ((1 − ks) + k²)·inv`, `b0 = b2 = k²·inv`, `b1 = 2k²·inv` (no fusion).

`putSample` keeps a fill across calls, and for every frame updates
`peak = max(peak, min(|fcvtzs((f64 R + f64 L)·0.5)|, 0x7fff))`. When the fill reaches `blk`, or the frame
count reaches `total`, it runs `analyzeZV` @10115b3d8 on the fill:
```
m[i] = (i16)fcvtzs((f64 R + f64 L)·0.5);  hp = max min(|m[i]|, 0x7fff)
y = b0·m[i];  y = fma(b1, m[i−1], y);  y = fma(b2, m[i−2], y);  y = y − y[i−1]·a1 (fused);  y = y − y[i−2]·a2 (fused)
lp = max min(|fcvtzs32(y)|, 0x7fff)            (unsigned min, so INT_MIN → 0x7fff)
entry = {h = hp, color = hp == 0 ? 7 : first c with lp/hp ≥ {.875, .75, .625, .5, .375, .25, .125}[c], else 7}
```
The NEON path for 16+ frames computes the same values.

Normalization, when the frame count reaches `total` (normalize = 1): if `peak == 0` every height is 0.
Otherwise the first `n − (n&3 ? n&3 : 4)` entries (only when `n > 4`) go through the NEON loop
`a = (i32)fcvtzs64(h · (32767.0/peak))`, and the rest through the scalar loop
`a = trunc((h · 32767.0) · (1.0/peak))`. Both then store `h = fcvtzs(a² · 0x3e5f7d77e9c776bd)` (≈ 2^-25, so
h ≤ 31). The two roundings differ, for example `peak = 23405, h = 20855` gives 24 and 25.

PWV3 byte `i = (int)(f32)h | color << 5`.

## 3. LoudViewMaker (Analyzer+0x700) [V]

### 3.1 create @10119d354 and reset @10119d644

| off | type | value |
|---|---|---|
| 0x08 | IirPassFilter[3] | `createBandPathFilterQ(150, f32 sr, 0.9)`, `MidB(283, 6000)`, `HP(6000)`. Only the first runs (arg 3 is NULL) |
| 0x10 | f32*[3] | scratch for those filters |
| 0x18 | i64 | block counter `frame` (reset 0) |
| 0x20 | i64 | peak capacity 36000 |
| 0x28 / 0x30 / 0x38 / 0x40 | f32[blk] | `x·32768` of mono, low (`\|BPQ150\|`), high (band 3), mid (band 2) |
| 0x48 / 0x50 / 0x58 | peak[36000] | `{f32 v; f32 v900; i64 a; i64 b}` for low, mid, high. Entry 0 = {0.01, 0.01, 0, 0}, the rest 0 |
| 0x60..0x88 | i64 | envelope cursors (+0x60/0x70/0x80) and PeakDetect counts (+0x68/0x78/0x88) |
| 0xa0..0xb8 | i64 | dots cursors (+0xa0/0xb0) and PeakDetect900 counts (+0xa8/0xb8) |
| 0xc0..0x138 | | PeakDetect(900) state: sample counters, peak index (i32), call counters, done flags (+0x128/0x12c/0x130, +0x134/0x138) |
| 0x140 | f32* | mean level |
| 0x158, 0x164, 0x2d0 | | mean emitted flag, \|x\| sum, block count |
| 0x16c, 0x250, 0x258 | | level index, `f32[400]` level, last level |
| 0x190 / 0x1a8 / 0x1c0 | f32[400] | band envelopes, with index/acc/time at +0x198/0x19c/0x1a4 etc. and last frame +0x2a8/0x2b0/0x2b8 |
| 0x1d8 / 0x200 | i64[100] | dots tracks, index/carry at +0x1e0/0x1e8, +0x208/0x210 |
| 0x234, 0x238 / 0x244, 0x248 | i32 | loud / dots render limit and done count |
| 0x270 | f32 | 32768 |
| 0x290, 0x298 | i32, i64 | onset flag and position (PeakDetect type 0) |
| 0x2a0, 0x2d4, 0x2d8 | i32 | late mean-level flag, pending flag, index |
| 0x2dc | {f32, u32}[400] | loud wave (reset {0, 5}) |
| 0xf5c | {f32, u32}[100] | dots wave |
| 0x1280 | f64 | sr |
| 0x1288 | i32 | blk = sr/75 |
| 0x1290, 0x1298 | f64 | `sr·0x3ffb6c8b43958106` (≈1.714 s) and `sr·0.32` |
| 0x12a0 | i64 | total |
| 0x12a8, 0x12b0 | i32 | loud / dots entry counts |
| 0x12b8 | {i32 ×5}[400] | per loud entry: two V_Devide levels, low/mid/high dB |
| 0x3388 | f32[24] + f32 | the V_Devide table (0x103771ce0) and 917.5 |

Constants derived per call: `C = ceil(f32 total / f32 blk)` (frintp), `step = C · 0x3ba3d70a` (0.005),
`inv = 1/C`, `q100 = (total/blk)/100`, or 1 when `total/blk ∈ [−99, 99]`,
`decayN = fcvtzs32(sr · 0x3f87c6f8c751f177)` (512 at 44.1 kHz).

### 3.2 analyzePeak(in, NULL, mid, high, n) @10119d9c0

The low band is the maker's own `|BPQ150(in)|` (two identical stages, coefficients as 05 §5.3 with
`alpha = s/(2Q)`, `b0 = alpha·inv`, `b1 = 0`, `b2 = −alpha·inv`, `a1 = (c·−2)·inv`, `a2 = inv − alpha·inv`).
The sub-block loop runs once per call because `n ≤ blk`:
```
frame++
x, lo, md, hi = 32768·(in, low, mid, high)                    (f32, exact)
cnt0 = PeakDetect(lo, peaks0, type 0);   c900_0 = PeakDetect900(lo, peaks0, type 0)
sum = sumAbs(x, sum)          (NEON: lanes a[0] = sum, 4 accumulators × 4 lanes per 16 frames,
                               t = d + (c + (b + a)), (t0 + t1) + (t2 + t3), then a scalar tail)
if ++count > 8 or onset == 1:
    mean = sum / f32(i32(blk·count))
    if pending: late = 1, pending = 0;  if onset: pending = 1
    count = onset = 0;  sum = 0;  emitted
cnt1 = PeakDetect(md, peaks1, type 1);   c900_1 = PeakDetect900(md, peaks1, type 1)
cnt2 = PeakDetect(hi, peaks2, type 2)
level update (3.5), three envelope updates (3.6), loud render (3.7), two dots updates (3.8), dots render
```

### 3.3 PeakDetect(x, p, state, type, n) @10119f368

`k = type == 2 ? 0.66f (0x3f28f5c3) : 0.75f`. `cur = p[idx].v` (`p[0].v` if idx < 1, 0.75 if idx ≥ cap).
Per sample (`c` counts samples since the last peak, `dec` counts samples in the decay region):
```
c++
if p[0].v == 0.01f:                           # nothing seen yet
    if f64 v > 0.01: p[0] = {v, a = c, b = 0}; c = 0; onset if type 0; idx = 1; cur = v
elif (f64 cur > 0.01 && v >= cur·k) || (f64 cur <= 0.01 && f64 v >= 0.01):
    if !(0.32 s <= c):  if v > cur: p[idx].b = c; cur = v
    else:               p[idx].a = c; onset if type 0; if idx < 1: return 0
                        p[idx−1].v = cur (idx ≤ cap); c = dec = 0; idx++; cur = v
elif 1.714 s >= c: dec = 0
elif ++dec >= decayN: dec = 0; cur = cur·0.9938303f (0x3f7e6baa); if !(f64 cur > 0.01): cur = 0.01f
if the sample is the track's last (blk == n && calls·n + j == total−1, or blk > n && calls·blk + j == total−1):
    p[idx] = {v = cur, a = c}; idx++; done = 1
```
At the end `p[idx].v = cur`, the counters are stored and the call counter is incremented. The return
value is `idx`. Writes are guarded by `idx < cap`.

### 3.4 PeakDetect900 @10119f69c

The same state machine on a running maximum (`v = fmaxnm(x, acc)`), judged only when `c & 3 == 0` or on
the track's last sample in a partial block, with floor and threshold 327.68f (f32 comparisons),
`dec += 4`, decay `fmaxnm(cur·0.9938303f, 327.68f)`, and values in `p[].v900`. The first branch has no
onset flag and does not store `a`/`b`. `acc` resets after every judged sample.

### 3.5 Level (+0x250)

```
t = min(fcvtzs64(f32(f32(f32(frame)·400)·inv)), 399);  if done0: t = 400
A[k] = last
if t > k: A[k] = (last·15000)·inv;  zero A[k+1..t] (only up to 399);  k = t
if emitted && k < 400:
    if late: A[d] += (k == d) ? mean : (mean·15000)·inv
    else:    A[k] += mean; d = k
    late = 0
if k < 400: last = A[k]
```

### 3.6 Band envelopes (+0x190 low, +0x1a8 mid, +0x1c0 high)

Each new finished peak (cursor to `cnt − 1`, or to `cnt` once done) adds `trunc(p[j].v)` to `acc` and
stores `acc` at `E[k]`. On done the last peak is skipped. Before each peak, if the block time since the
last flush `tm = tm + f32(frame − last)` is at least `step`, it flushes: `E[k] = E[k+1] = (acc·7500)·inv`, then
`tm −= step` with zero pairs while `tm ≥ step`, then `E[k] = 0` and `acc = 0` at the new even `k`.
It stops at `k > 397`. At the start of an update `E[k] = acc`, so the open pair holds the raw sum.

### 3.7 Loud render

Entries `[n238, upto)` with `upto = 400` once all three PeakDetects are done, else
`min(level k, low k, mid k, high k)`:
```
db(x) = x > 0 ? fcvtzs32(clamp(f32(20·log10(f64 x · 2^-15)) + 30.5f, 0, 30)) : 0        (Apple log10)
rec = {lo = db(E0·0.5), mid = db(E1·0.25), hi = db(E2)}
h = fminnm(fma(E0·0.75, 1/32768, 0.25), 1) · A
```
analyzeLoudColor @10119f94c: `d = mid − hi`; `lo < 14` → `d < 4 ? 5 : 4`; else `d < 0` → `lo > hi ? 2 : 3`;
else `lo > mid ? 0 : 1`.

PWAV byte = `V_Devide(h) | color << 5`. V_Devide @10015a338: `h ≤ 0` → 2 (via `fmaxnm(h, 0)`), else 25 for
`h ≥ T[0]` down to 3 for `h ≥ T[22]`, else 2, with `T` = CBeatAnalyzeLib+0x8, the same 0x103771ce0 table as
LoudViewMaker+0x3388 (50790.4 … 2195.456).

### 3.8 Dots (+0x1d8 low, +0x200 mid)

```
t = min(frame / q100, 99);  if done900: t = 100
D[k] = carry
if t > k: D[k] = carry·75 / (2·q100);  zero D[k+1..t] (only up to 99);  k = t
if cursor != cnt && frame >= 51 && cnt > cursor && k < 100: D[k] += fcvtzs64(p[cursor].v900)
carry = D[k] (k < 100);  cursor = cnt
```
Only the first newly finished peak per block is counted. Render `[n248, upto)` (`upto = 100` once both
PeakDetect900 are done, else `min(k0, k1)`): `h = D0 ≠ 0 ? f32(D0) : D1 ≠ 0 ? 1 : 0`.

PWV2 byte: `x = fcvtzs64(h)`; `x == 0` → 1; else 15 − i for the first `x > {0x50c2, 0x4025, 0x32f4, 0x2879,
0x2025, 0x1989, 0x1448, 0x101c, 0xccb, 0xa29, 0x812, 0x669, 0x517}[i]`, else 2.

## 4. Notes

* FZ is irrelevant here: subnormal band values only meet thresholds ≥ 0.01, `trunc` and `fcvtzs`.
* Every early `return 0` in analyzePeak (index > 400 or > 100) is unreachable, so the port leaves them out.
* An out-of-range read at `peak index ≥ cap` (PeakDetect900 starts from an uninitialized register) needs
  36000 peaks, which a track never reaches [A].
