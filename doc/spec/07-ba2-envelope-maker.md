# 07 — `BeatAnalyzer_2_0::UnitEnvelopeMaker` (Analyzer+0x5e8): envelope + legacy beat-list post-processing

rekordbox 7.2.14 macOS arm64. Static analysis only. Implementation: `engines/go/beat/ba2/envmaker.go`.

| method | addr |
|---|---|
| ctor `UnitEnvelopeMaker()` | 1011af3a4 |
| `release()` | 1011af3cc |
| dtors (D1/D0) | 1011af498 / 1011af4c8 |
| `create(int sr, int total)` | 1011af4f8 (called from Analyzer::create @101170034 with Analyzer+0x14, +0x1c) |
| `putSample(short*, int)` | 1011af704 (called from Analyzer::setSample @1011703ec, if Analyzer+0xb) |
| `analyze(float bpm, vector<peakss::BeatInfo>&, bool varied)` | 1011afa1c..1011b1df4 (2294 insns; called from Analyzer::analyze @101170570 with s0 = the BIA bpm, x1 = Analyzer+0x58, w2 = Analyzer+0x2c) |

`BeatAnalyzer_1_0::UnitEnvelopeMaker::analyze` @10113b45c is **instruction-identical** (2294 insns,
0 differences after normalising addresses) — anything known about BA1 applies.

**03-focus.md §4 is wrong** to list UnitEnvelopeMaker as "not needed": its analyze rewrites the
legacy beat list Analyzer+0x58, which is what `BA_GetBeatList`/`GetBeatNum` return and what
`getOffsetCalc` (03b §8) consumes.

Notation: `trunc` = `fcvtzs` (toward zero, saturating, NaN→0). `fma(a,b,c)` = `fmadd`, one rounding.
`C/` = C integer division. All float maths in binary64 unless stated. Integer arithmetic is int32.

## 1. Object layout (sizeof 0x68)

| off | type | meaning |
|---|---|---|
| 0x08 | i32 | total (frames, create arg 2) |
| 0x0c | i32 | frames consumed by putSample |
| 0x10 | i32 | current block fill |
| 0x14 | i32 | sr |
| 0x18 | i32 | blk = 128 |
| 0x20/0x28/0x30 | f64[128] | x / LP1 out / LP2 out work buffers (`new`, not initialised) |
| 0x38, 0x40 | LowPathFilter2D* | fc 150.0 (0x4062c00000000000), fs = (f64)sr |
| 0x48 | LowPathFilter2D* | fc 5.0, fs = (f64)sr / (f64)128 |
| 0x50 | HighPathFilter1D* | fc 0.5, fs = (f64)sr / (f64)128 |
| 0x58 | i16[nblk] | envelope E (zeroed) |
| 0x60 | i16[nblk] | peak map M (zeroed; written by analyze) |

`nblk = (total + 127) C/ 128`. Filter maths (biquad / 1-pole HP, `TWO_PI = 0x401921fb54442d11`):
03b §3–4. ctor zeroes 0x08..0x67 except it writes the vtable; `release` deletes the three buffers,
the four filters (virtual dtor) and both i16 arrays.

## 2. putSample(short* buf, int n) — interleaved stereo int16, n frames

```
j = 0
while j < n:
    w9  = n - j + fill ; w3 = min(blk, w9) ; cnt = w3 - fill
    for k < cnt: buf20[fill+k] = ((f64)buf[2(j+k)+1] + (f64)buf[2(j+k)]) * 0.5      // R + L, exact
    consumed += cnt ; fill = w3
    if blk <= w9 || consumed >= total:                               // full block or final partial block
        LP150a.operate(buf20 → buf28, fill) ; LP150b.operate(buf28 → buf30, fill)
        e = LP5.op(|buf30[0]|) ; h = HP1D.op(e)                     // ONLY the first sample of the block
        E[(consumed - fill) C/ blk] = (int16)trunc(h)               // strh: low 16 bits, wraps
        fill = 0
    j += cnt
    if consumed >= total: return
```
No NULL / n<1 guard beyond the loop. The block phase is continuous across calls (unlike
UnitBeatAdjust), so E is independent of the caller's block size: E[b] = f(y[128·b]) where y is the
150 Hz-LP² of the full-rate mono. `envelope()` in the module (and `ba2_frontend.uem_envelope`) does it
in one pass; the self-check asserts equality with the streaming version fed 441-frame calls.

## 3. analyze(bpm, beats, varied)

Constants (hex-exact): `0.0009000000000000001`=0x3f4d7dbf487fcb93, `0.001`=0x3f50624dd2f1a9fc,
`0.11`=0x3fbc28f5c28f5c29, `1.35`=0x3ff599999999999a, `1.6500000000000001`=0x3ffa666666666667,
`0.9`=0x3feccccccccccccd, `1.1`=0x3ff199999999999a, `1.8`=0x3ffccccccccccccd, `2.2`=0x400199999999999a,
`2.25`, `2.75`, `1.5`, `7.0`, `0.25`, `0.5` (fmov imm), `0.45`=0x3fdccccccccccccd, `0.6`=0x3fe3333333333333,
`983.04`=0x408eb851eb851eb8.

### 3.1 Guards and beat → block conversion (0x1011afa5c..0x1011b0090)
```
if !(bpm > 0): return            // b.le, NaN returns too
N = beats.size(); if N < 2: return
ib  = 1.0 / (f64)blk
d15 = (f64)beats[0].pos * ib
d10 = (((f64)sr * 0.0009) * (f64)beats[0].iv) * ib       // 0.9 beat, in blocks
p(b)  = trunc((f64)b.pos / (f64)blk + 0.5)
iv(b) = (((f64)b.iv * 0.001) * (f64)sr) / (f64)blk        // beat interval in blocks
early = d15 > d10
early:  P = [1, p(b0), p(b1), …, p(b_{N-2})]   IV = [iv(b0), iv(b0), iv(b1), …, iv(b_{N-2})]
else:   P = [p(b0) … p(b_{N-1})]                IV = [iv(b0) … iv(b_{N-1})]
if P[0] < 1: P[0] = 1 ;  P0 = P[0]
```
(early: a virtual beat at block 1 is prepended and the last beat is dropped; |P| = |IV| = N always.)

Two inlined binary searches over P (int32, `mid = lo + (hi-lo) C/ 2`, loop while `hi >= lo`):
* `last_le(key)`: `P[mid] > key ? hi = mid-1 : lo = mid+1`; result `max(hi, 0)`.
* `nearest(key)`: if mid == 0: `P[0] > key ? hi = -1 : lo = 1`; else `m2 = (P[mid-1]+P[mid]) C/ 2`,
  `key < m2 ? hi = mid-1 : lo = mid+1`; result `max(hi, 0)` (nearest element, midpoint ties go up).

### 3.2 Envelope peak picking (0x1011b00a8..0x1011b07ec), only if nblk > 1
```
m = 0; idx = 0; flag = 0; sum = 0 (i64); cnt = 0
for i in 0 .. nblk-2:
    a = E[i]; b = E[i+1]                                  // signed
    if flag:  if m < b: idx = i+1 ;  m = max(m, b) ; v = m
    else:     t = (a > b) ? b : m
              if t >= b: m = t; flag = 0; continue
              m = b; idx = i+1; v = b
    if b != 0 && !((f64)v / (f64)b > 1.5): flag = 1; continue
    // emit (also when b == 0)
    flag = 0 ; M[idx] = m ; if v > 0: sum += v, cnt++ ; m = b
thr = (int16)(cnt > 0 ? sum C/ cnt : 0)
Q = []
for j in 1 .. nblk-1: if thr > M[j]: M[j] = 0 else Q.push(j)          // note thr <= 0 keeps every j
```
Q = envelope-peak block indices (ascending). If nblk <= 1, Q is empty.

### 3.3 Interval-pattern counters (0x1011b01c0..0x1011b06a4), only if |Q| >= 3
`T(c) = trunc(iv * c)` (plain multiply, no +0.5) with `iv = IV[last_le(Q[i])]` (unshifted P).
```
c1 = c2 = 0 ; A = [] ; B = []
for i in 0 .. |Q|-3:
    d1 = Q[i+1]-Q[i] ; d2 = Q[i+2]-Q[i+1]
    if T(2.25) < d1 <= T(2.75) and (T(1.35) < d2 <= T(1.65) or T(1.8) < d2 <= T(2.2)):
        c2++ ; B.push(Q[i])
    if T(1.35) < d1 <= T(1.65):            c1++ ; A.push(Q[i])
    elif T(0.9) < d1 <= T(1.1) and T(0.9) < d2 <= T(1.1):   c1--
```
`W = trunc(fma((f64)sr * 0.11, ib, 0.5))` — 110 ms in blocks (38 at 44.1 kHz and at 48 kHz: 41).

### 3.4 Half-beat shift (0x1011b083c..0x1011b0cd4), only if !varied
```
spb = ((f64)sr * 60.0) / ((f64)blk * (f64)bpm)          // beat period in blocks
L   = c2 >= 11 ? B : c1 >= 81 ? A : Q
far = #{x in L : |P[nearest(x-W)] - (x-W)| > trunc(spb * 0.25)}
if far > |L| C/ 2:
    half = trunc(spb*0.5 + 0.5)                          // fmul + fadd, not fused
    if spb*0.45 + 0.5 >= (f64)P0:  P[k] += half  (all k)  else  P[k] -= half
    if P[0] <= 0: P[0] = 1
    shifted = 1
```

### 3.5 Bar-phase scoring (0x1011b0cd8..0x1011b16b4) — uses the shifted P
`score[4] = 0`. Q must be non-empty: `Q[0]` is read unconditionally (NULL deref in the app if empty).
```
q0 = Q[0] ; m0 = min(q0, W) ; iv0 = IV[last_le(q0)]
t09,t11,t18,t22 = trunc(fma(iv0, c, 0.5)) for c = 0.9, 1.1, 1.8, 2.2
v0 = 2.0 * (f64)M[q0]   (exact) ; s = nearest(q0 - m0) & 3
d = |Q|>=2 ? Q[1]-q0 : 0 ;  if t09 <= d <= t11: score[s] = v0 ;  if t18 <= d <= t22: score[s] = v0
d = |Q|>=3 ? Q[2]-q0 : 0 ;  if t09 <= d <= t11: score[s] = v0          // assignments, not +=
mx = max_k (f64)M[Q[k]]                                                 // fmaxnm over all of Q
if |Q| >= 3:
  for k in 1 .. |Q|-2:
    q = Q[k] ; iv = IV[last_le(q)]
    if (f64)q - (f64)Q[k-1] > iv * 7.0:                                 // long gap before q
        dd = Q[k+1]-q ; v = (f64)M[q]
        if trunc(fma(iv,1.8,0.5)) <= dd <= trunc(fma(iv,2.2,0.5))  or  v > mx * 0.6:
            score[nearest(q - W) & 3] += v
if c2 >= 11:   for x in B: score[nearest(x - W) & 3] += 983.04
elif c1 >= 81: for x in A: score[nearest(x - W) & 3] += 983.04
best: x = fmaxnm(score0, 0); best = 0; for i = 1..3: if x < score[i]: best = i; x = max(x, score[i])   // first max wins
if x == 0.0: best = nearest(q0) & 3
```

### 3.6 Apply (0x1011b16b8..0x1011b17f0)
```
R = 4 - best ; off = 0
if shifted: off = early ? blk*P[2] - beats[1].pos : blk*P[1] - beats[1].pos      (int32)
if early:   R = (1 - best) & 3
for k: beats[k].pos += off ; beats[k].c (+0xc) = ((R + k) & 3) + 1
```
So the beat whose P index ≡ best (mod 4) becomes beat-in-bar 1; the whole list moves by `off`
(≈ ±half·128 samples, a half-beat; 0 when not shifted). BPM / iv / band / flag are untouched.

### 3.7 Edge beats (0x1011b17f4..0x1011b19a4)
```
last = beats.back()
if last.pos < total:
    nxt = last.pos + trunc(fma((f64)last.iv, 0.001*(f64)sr, 0.5))
    if nxt < total: push_back(copy of last with pos = nxt, c = (last.c C% 4) + 1)
else: pop_back()
first = beats.front()
if first.pos < 0: erase(begin)
else:
    d = trunc(fma((f64)sr*0.001, (f64)first.iv, 0.5))
    if first.pos >= d: insert(begin, copy of first with pos = first.pos - d, c = ((first.c+2) C% 4) + 1)
```
Copies keep +4 (f4), +8 (iv) and +0x10..+0x17 (band, flag, padding). At most one beat is added or
removed at each end. All work vectors are freed; nothing else is written (the object state is
unchanged except M = +0x60).

## 4. Self-check

* Streaming putSample (441-frame calls) == one-pass envelope, bit for bit.
* Synthetic 120 BPM click track with accents every 4th beat: beats placed on the clicks are not
  shifted and the accents get c = 1; beats placed half a beat off are shifted back by
  −11068 samples (half = 86 blocks) and the accents again get c = 1.
* Wired set (ba2_frontend → ba2_beatinfo → UEM): runs on all 16 tracks. 4/16 are shifted
  (230060979, 64852368, 15495181, 258455905), 2 get a beat appended, 1 a beat prepended. There is no
  ground truth for the post-UEM legacy list (the golden grid is post-Focus), so this is only a smoke test.
  Rough phase check against the golden first beat: 258455905 and 64852368 move onto the golden phase,
  230060979 moves half a beat away from it.

## 5. Open questions / edge cases
1. Empty Q (silent or very short tracks, or nblk <= 1): the app dereferences NULL at 0x1011b0ce4.
   The implementation returns `ErrNoPeaks`.
2. `thr <= 0` (no positive emitted peak) puts every block index into Q. This is reproduced literally.
3. Envelope values beyond ±32767 wrap (strh). This is reproduced.
4. How Focus uses the post-UEM list beyond getOffsetCalc (numBar from +0xc) is not covered here.

## Confidence
High for create/putSample, every branch and constant of analyze, the search semantics and the
edge-beat logic. Every block of the asm was read, and the decompile was used only as a guide. The
self-checks only cover plausibility. No app-side intermediate data exists to confirm bit-exactness.
