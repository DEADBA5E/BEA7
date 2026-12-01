# 03b — UnitBeatAdjust envelope front-end + Analyzer::getOffsetCalc

rekordbox 7.2.14 macOS arm64, `BeatAnalyzer_2_0`. Static analysis only. Implementation:
`engines/go/beat/uba` (fields are named after the object offsets, `F08` = +0x08, …).

Notation: `fcvtzs` = truncate toward zero and saturate to int32, NaN -> 0. `fma(a,b,c)` = fused,
rounded once. `fmsub d,n,m,a` = `a - n*m`, fused. `C/` = C integer division (truncates toward zero).
All filter arithmetic uses binary64 (`d` registers).

## 1. Object layout (sizeof 0xb0)

The ctor `UnitBeatAdjust()` @10113d834 sets the vtable, then zeroes 0x08..0x1f and 0x20 (4 bytes),
plus 0x28..0xaf. Bytes 0x24..0x27 are not written.

| off | type | written by | meaning |
|---|---|---|---|
| 0x08 | int32 | create | `total`: the full-rate frame count (arg 2) |
| 0x0c | int32 | create | `sr4 = sr C/ 4` |
| 0x10 | int32 | create=0, putSample | number of decimated samples written so far (write index); = frames consumed / 4 |
| 0x14 | int32 | create=0 | (`str xzr,[x19,0x10]`) |
| 0x18 | int32 | create=0 | used by getPeakBpm as a counter and as the `idx` for manageWave |
| 0x1c | int32 | create | `cap = min(total C/ 4, sr4*900)` (int32 mul) |
| 0x30,0x38,0x40,0x48,0x50 | double* | create | `new double[2*half]`, `half = fcvtzs((double)sr4 * 0.05)`; left uninitialised |
| 0x58/0x60/0x68 | vector<vector<int>> | createBeatData (not covered here) | beat tables; read by manageWave |
| 0x70 | int16* [cap+1] | create, putSample | envelope H: abs(HP2000(x)), then LP1000 |
| 0x78 | int16* [cap+1] | create, putSample | envelope L: abs(LP100(x)), then LP25. `get_pdata_low` returns this |
| 0x80 | int16* [cap+1] | create, putSample | envelope A: abs(x), then LP1000 |
| 0x88 | HighPathFilter2D* | create | fc 2000, fs sr4 |
| 0x90 | LowPathFilter2D* | create | fc 1000 |
| 0x98 | LowPathFilter2D* | create | fc 100 |
| 0xa0 | LowPathFilter2D* | create | fc 25 |
| 0xa8 | LowPathFilter2D* | create | fc 1000 |

The int16 arrays are `operator new[]` and are not initialised. Reads past `f_10`, which
calcLowInteg can do (up to index `cap`), see heap contents. The implementation zero-fills them,
which matches the fresh zero pages macOS gives large allocations.

`release()` @10113d874 deletes the five filters (virtual dtor), then the arrays at 0x30..0x50 and
0x70..0x80, and nulls each pointer. It does not touch the scalars or 0x58.

## 2. create(int sr, int total) @10113da98 -> returns 1 (0 on bad_alloc)

```
release(); *(int64*)(this+0x10) = 0
f_0c = sr C/ 4 ; f_08 = total
f_18 = 0 ; f_1c = min(total C/ 4, f_0c*900)
f_70,f_78,f_80 = new int16[f_1c+1]
half = fcvtzs((double)f_0c * 0.05)            // 0x3fa999999999999a
f_30..f_50 = new double[2*half]
f_88 = HighPathFilter2D.create(2000.0 /*0x409f400000000000*/, (double)f_0c)
f_90 = LowPathFilter2D.create(1000.0 /*0x408f400000000000*/, (double)f_0c)
f_98 = LowPathFilter2D.create(100.0  /*0x4059000000000000*/, (double)f_0c)
f_a0 = LowPathFilter2D.create(25.0, (double)f_0c)
f_a8 = LowPathFilter2D.create(1000.0, (double)f_0c)
```

## 3. Biquads: HighPathFilter2D and LowPathFilter2D (sizeof 0x58, identical layout)

Layout: +0x08 b0, +0x10 b1, +0x18 b2, +0x20 a0 (always 1.0, never read), +0x28 a1, +0x30 a2,
+0x38 x[n-2], +0x40 x[n-1], +0x48 y[n-2], +0x50 y[n-1].
The ctors @101147238 and @101147014 set b0=1, b1=b2=0, a0=1 and all other fields to 0.

The create(fc, fs) common part:
```
w = (fc * TWO_PI) / fs        TWO_PI = 0x401921fb54442d11 = 6.28318530717958 (not 2π, which is ...2d18)
(s, c) = __sincos_stret(w)    (libm sin, cos)
alpha = s * 0x3fe6a09e667f3bcd (0.7071067811865476)
inv = 1.0 / (alpha + 1.0)
a1 = (c * -2.0) * inv ; a2 = fmsub(alpha, inv, inv) = inv - alpha*inv ; a0 = 1.0
```
- HP @10114726c: `b0 = b2 = fma(c,0.5,0.5) * inv`; `b1 = (-(c + 1.0)) * inv`.
- LP @101147048: `b0 = b2 = fmsub(c,0.5,0.5) * inv` (`0.5 - c*0.5`); `b1 = fmsub(c,inv,inv)` (`inv - c*inv`).

operate(const double* x, double* y, int n) @101147308 (HP) and @1011470dc (LP) are byte-identical
apart from branch targets. The n==1 path, the n==2 path and the n>=3 loop all compute the same
sequential recurrence:
```
t = x*b0 ; t = fma(x1, b1, t) ; t = fma(x2, b2, t)
u = y1*a1 ; u = fma(y2, a2, u)
y = t - u
x2 = x1 ; x1 = x ; y2 = y1 ; y1 = y
```
putSample always calls it with n = 1.

Coefficients as computed by `engines/go/beat/uba`, listed as (b0, b1, b2, a1, a2) in hex. Use them to
check a reimplementation.

```
sr4=11025  HP2000  0x1.b9f658048bf39p-2 -0x1.b9f658048bf39p-1 0x1.b9f658048bf39p-2 -0x1.04769fb43ae06p-1 0x1.bdd84153741b1p-3
           LP1000  0x1.d495e02a06517p-5  0x1.d495e02a06517p-4 0x1.d495e02a06517p-5 -0x1.380879e7cdd1cp+0 0x1.ca6cd7b43a6fcp-2
           LP100   0x1.991d9ee66ff09p-11 0x1.991d9ee66ff09p-10 0x1.991d9ee66ff09p-11 -0x1.eb60b82d2bb56p+0 0x1.d85a8df93ddabp-1
           LP25    0x1.a574a2639dee8p-15 0x1.a574a2639dee8p-14 0x1.a574a2639dee8p-15 -0x1.fad78cfa08c98p+0 0x1.f5c9713e37ccfp-1
sr4=12000  HP2000  0x1.dc5116983b064p-2 -0x1.dc5116983b064p-1 0x1.dc5116983b064p-2 -0x1.3d8b64657caf4p-1 0x1.ec5b232be574fp-3
           LP1000  0x1.956bf5f4f1277p-5  0x1.956bf5f4f1277p-4 0x1.956bf5f4f1277p-5 -0x1.4795fd98444abp+0 0x1.e90df15b89be9p-2
           LP100   0x1.5a7044ef2a505p-11 0x1.5a7044ef2a505p-10 0x1.5a7044ef2a505p-11 -0x1.ed0d49129e636p+0 0x1.db75026a2bf12p-1
           LP25    0x1.640a7065659c8p-15 0x1.640a7065659c8p-14 0x1.640a7065659c8p-15 -0x1.fb42d4b82cfd3p+0 0x1.f69bea176050cp-1
```

## 4. HighPathFilter1D (sizeof 0x38) — not used by putSample

This filter is used by UnitEnvelopeMaker::putSample. Layout: +0x08 b0, +0x10 b1, +0x18 a0 (1.0),
+0x20 a1, +0x28 x[n-1], +0x30 y[n-1]. The ctor @101147464 loads the 16 bytes at 0x1037e60e0, which
are {1.0, 0.0}, into 0x08/0x10. It then sets 0x18 = 1.0 and 0x20..0x37 = 0.

- create @101147494: `w = fc*TWO_PI/fs ; d = w + 2.0 ; b0 = 2.0/d ; b1 = -b0 ; a0 = 1.0 ; a1 = (w + -2.0)/d`.
- operate @1011474e0, for any n: `y = fmsub(y1, a1, fma(x1, b1, x*b0))`, which is `t - y1*a1` fused. Then `x1 = x ; y1 = y`.

## 5. putSample(short* buf, int n) @10113dd34

`buf` is interleaved stereo int16 and `n` is a count of frames.
```
if buf == NULL || n < 1: return
rem   = f_08 - 4*f_10
nproc = (rem >= n) ? n : (rem C/ 4)*4
nproc = min(nproc, (f_0c*900 - f_10)*4)
for (j = 0; j < nproc; j += 4):                   // frames 0,4,8,...: no anti-alias filter
    x  = ((double)buf[2j+1] + (double)buf[2j]) * 0.5   // exact
    H  = f_90.op( |f_88.op(x)| )
    Lw = f_a0.op( |f_98.op(x)| )
    A  = f_a8.op( |x| )
    f_70[f_10] = clamp(H); f_78[f_10] = clamp(Lw); f_80[f_10] = clamp(A); f_10++
clamp(v) = v<0 ? 0 : v>32767.0 (0x40dfffc000000000) ? 0x7fff : (int16)fcvtzs(v)   // NaN -> 0
```

The decimation phase restarts at frame 0 on every call. Analyzer::setSample @1011700ac calls
`putSample(Analyzer+0x38, w27)` (0x10117040c) once per **full Analyzer block** (w27 = fill =
block length, branch 0x101170270 `b.le` when `blk <= remaining+fill`), and once more for the
partial last block when `+0x40 (frames consumed) >= +0x1c (total)` (0x101170278).

**CORRECTED 2026-11 (was: "sr/100 frames, envelope at 11100/s").** The block length
`Analyzer+0x18` is computed in Analyzer::create @10116fe04 at 0x10116ff18..0x10116ff34:
```
w8 = ((sr & 0xffff) * 0xb4e9) >> 16 ;  w9 = (sr - w8) & 0xfffe ;  w8 += w9 >> 1 ;  blk = ubfx(w8, 6, 10)
```
which equals `(sr & 0xffff) / 75` for every 16-bit sr (checked exhaustively): **588 frames at
44.1 kHz, 640 at 48 kHz** — not sr/100 = 441. Both are multiples of 4, so the per-call phase
restart is invisible: the envelope runs at exactly **sr/4 = 11025 /s**, decimated index k is
frame 4k, and the `rem` budget is exact. The "11100/s" drift was a port bug (callers fed
441-frame blocks); it made `getPeakBpm` score a grid that drifts 0.68 % against the envelope,
which is what moved the refined BPM by 0.02–0.5 BPM on 13/16 golden tracks (03c §16).
Helper: `uba_env.analyzer_block_len(sr)` and `UnitBeatAdjust.feed_analyzer_blocks(inter, total, sr)`.

Evidence (golden, oracle legacy + this feed): UnitBeatAdjust::analyze reproduces the golden
4-sample-lattice grid position-for-position on 230060979, 186220684, 72790926, 241389004,
258455905 (with the real legacy BPM 91.50), 209453219 (90.20), 110014017 (91.50); with the
441 feed none of them is within 0.01 BPM.

The arrays cannot overflow: f_10 never exceeds f_1c+1.

## 6. calcLowInteg(float bpm, int pos) @10114073c and calcAllInteg @101140988 -> double

The two functions are identical except for the constant K and the array:

| function | K | array |
|---|---|---|
| calcLowInteg | 30.0 | f_78 |
| calcAllInteg | 60.0 (0x404e000000000000) | f_80 |

```
if !(|bpm| > 2^-23 (0x34000000 as float)): return -1.0    // b.le, so NaN also returns -1
if pos < -3: return -1.0
n     = fcvtzs((double)f_0c * K / (double)bpm + 0.5)
start = fcvtzs(fma((double)pos, 0.25, 0.5))
if start + n - 1 > f_1c: return -1.0
if n < 1: return 0.0
return sum_{k=0}^{n-1} (double)arr[start+k]
```
The sum uses an 8-accumulator v2d loop with a scalar tail. Every term is an integer in
[0, 32767], so the sum is exact and the order of summation does not matter.

`get_pdata_low()` @1011424c0 returns `f_78`.

## 7. manageWave(int n, int idx, double& out) @10113fe3c (getPeakBpm path; implemented as a bonus)

```
if n<1 || idx<0 || idx >= f_58.size(): return
half = fcvtzs(f_0c*0.05) ; W = 2*half ; v = f_58[idx] ; m = min(v.size(), n)
if half>=1: zero f_30[0 : max(W,1)]
if m>=3: for j in 1..m-2:
    s=v[j]-half (skip if <0); e=v[j]+half; L=e-s (skip if <=0); skip if f_1c < e
    skip unless 1<=L<=W && L<=f_1c
    for k<W: f_30[k] += (double)f_70[s+k]
if half>=1: out = fmaxnm-reduce(0.0, f_30[0:W])      // otherwise out is unchanged
```

## 8. Analyzer::getOffsetCalc() @1011866c4 -> int (w0)

Inputs: `beats = Analyzer+0x58` (vector<BeatInfo>, 24 B each, `.pos` at +0), `bpm = float
Analyzer+0x48`, `sr = int Analyzer+0x14`, and `uba = Analyzer+0x650`.
Constants: 0.4 = 0x3fd999999999999a, 0.2 = 0x3fc999999999999a, -0.4 = 0xbfd999999999999a,
0.15 = 0x3fc3333333333333, eps = 0x3cb0000000000000 (2^-52).

```
N = beats.size(); if N == 0: return 0              // Analyzer+0x50 NOT written
A = double[N] zeros ; D = double[N] zeros ; M = N-1
for k in 0..M-1:                                   // A[N-1] stays 0
    A[k] = uba.calcLowInteg(bpm, beats[k].pos)
    if k>0 && A[k] < 0: A[k] = A[k-1]
mx = max(0.0, A[0..M-1])                           // fmaxnm
if |mx| > eps: A[k] = A[k] * (1.0/mx) for k<M      // a reciprocal multiply, not a division
D[0] = 0
if N < 3: r = -1  -> goto OUT
D[k] = A[k]-A[k-1], k=1..M-1                        // D[N-1] stays 0
res=-1 (w8); r1=-1 (w1); flag=0 (w2); c11=0 (w11); c12=0 (w12)
for i in 0..N-3:
  if i==0:
      if A[0] > 0.4: r1=0; res=0; goto HIT
      else goto TAIL
  elif flag:
      if A[i]>0.4 || (A[i]>0.2 && A[i+1]>0.2 && A[i+2]>0.2): goto HIT
      flag=1; goto TAIL
  else:
      if A[i]>0.2 && D[i]>0.15:                     // rising edge
          if c12>32 || r1<0: res=i
          c12=0; r1=i
          if c11>11: r=r1; goto OUT
          goto INC
      flag=0; goto TAIL
 HIT: if c11>11: r=r1; goto OUT
 INC: c11++; flag=1
 TAIL:
      if (A[i]<0.2 && A[i+1]<0.2 && A[i+2]<0.2) || (D[i]<-0.4 && D[i+1]<0.2 && D[i+2]<0.2):
          c11=0; flag=0; c12++                     // reset (0x1011869ac)
r = (c11>12) ? r1 : res
OUT:
  w = max(r,0) - 4
  off = fcvtzs(((double)sr*60.0) * (double)w / (double)bpm)
  off = max(off,0); Analyzer+0x50 = off; return off
```

Every comparison is a strict `>` or `<` in the direction shown. The ties go the other way:
`b.le` / `b.ge` fall through to the non-taken side.

The loop reads A[i+2] and D[i+2] up to index N-1. Those entries are the never-written zeros.

## Confidence

- Analyzer block length sr/75 (feeding of putSample): high (magic division decoded and
  verified exhaustively; golden grids reproduced bit-exactly only with this feed).
- Layout, create, putSample and the filters: high. Every instruction on these paths was read and
  each constant was decoded from its bits.
- calc*Integ: high.
- getOffsetCalc: high. The control flow was traced block by block from the asm.
- sin/cos: high. `__sincos_stret` disagrees with separate libm sin/cos on about 0.4 % of random
  inputs, so the filter design calls `fp.Sincos`, a transcription of `__sincos_stret` (14-fp), which
  `TestLibm` checks against the Mac's libm on every filter-design argument of 44100 and 48000 Hz.
  `sinh` is still tabulated (`libmtab.go`). For the ten (fc, fs) pairs actually used, separate
  sin/cos would give the same results.
- Exactness: the IIR loops use explicit `fp.FMA` where the binary fuses and `float64(x*y)` where it
  does not (doc/spec/14-fp.md). v0 checked this bit for bit against an independent exact-fma
  implementation; the envelopes match the stage dumps of all 16 Wired tracks.
