# 16 — Colour and 3-band waveforms (analyzer::WaveCreator; waveform)

Output: the ANLZ tags PWV4 (colour preview, 1200 × 6 B), PWV5 (colour detail, 2 B per entry), PWV6
(3-band preview, 1200 × 3 B), PWV7 (3-band detail, 3 B per entry) and PWVC (3 × u16 normalize
coefficients). Go: `waveform` (`color`, engines/go/waveform/color.go; Apple libm in `fp.Cos` / `fp.Sincos`).
Tags: **[V]** read from the disassembly and matched bit for bit at run time, **[E]** confirmed
experimentally, **[A]** assumed.

## 1. Where it runs and what it reads

`CBeatAnalyzeThread::analyze` @0x100150a70 constructs `analyzer::WaveCreator(reader, 2*sr)`
@0x100d621f8 (C1 @0x100d62df4 branches to it; object 0x8560 B, created at 0x100151eb4) on its own
`PcmReaderTemplate<Float2>`, the legacy reader of doc/spec/13-aac.md §7. Per block of `2*sr` fed
frames, right after `BALibWrapper::SetSample`, it calls `readWaveData(L, R, n)` @0x100d64a4c with the
same int16-valued float blocks (`pipeline.Decoded.Fed`). After the feed,
`createWave(1, 1, 1, 1)` @0x100d62efc runs `createWholeWaveData` @0x100d62f84,
`createColorWaveData` @0x100d631f8, `create3BandsWholeWaveData` @0x100d63798 and
`create3BandsZoomWaveData` @0x100d64544 in that order. [V]

The constructor reads two reader fields directly (no virtual calls) [V]:

| field | meaning |
|---|---|
| reader+0x1f8 | length in frames, `len` (the fed range is `len − 1` frames) |
| reader+0x1e8 | the reader's own sample rate; `0` means 44100 |

**+0x1e8 is the rate the reader decodes at**, which is not always the fed rate [E] (wch, §10):

| file | fed rate (`decodeSR`) | +0x1e8 |
|---|---|---|
| MP3/FLAC/WAV/LC AAC at 44.1/48 kHz | file rate | file rate |
| other rates (reader reopened with SRC) | 44100/48000 | the same |
| HE-AAC with a 44.1/48 kHz timescale (FileReadMp4 decodes the 22.05/24 kHz core) | 44100/48000 (the core, treated as that rate) | 22050/24000 |

So for those HE-AAC files WaveCreator works at 22050 Hz over the "44.1 kHz" feed: its millisecond
grid and counts follow the real duration, which is why PWV5/PWV7 hold twice as many entries as
PWV3 (110633200, 131314975, 190272684, 206113548 in the test library). The block length stays
`2*decodeSR` frames, i.e. 4000 WaveCreator milliseconds. In Go the rate is the second argument
of `colorAt`: `decodeFile`'s `sr` when the file's nominal rate is 44.1/48 kHz, else the
resampled rate (equal to `Legacy.SR` for everything but those HE-AAC files).

## 2. Constructor

With `sr` = reader+0x1e8 (or 44100) and `len` = reader+0x1f8 (int32): [V]

| offset | value |
|---|---|
| +0x8..+0x28 | five `calloc(blockFrames, 8)` work buffers buf0..buf4 |
| +0x30 + 0x58·k | BandPassFilter k = 0..17 {vtable, b0, b1, b2, a0 = 1, a1, a2, x[n−2], x[n−1], y[n−2], y[n−1]} |
| +0x660, +0x664 | `a = 1000/g`, `b = sr/g`, `g = gcd(sr, 1000)` |
| +0x668 | ms written so far, `cur` |
| +0x670 | `ncz = fcvtpu(double(len)·150.0 / sr)`: colour/3-band detail entry count |
| +0x678, +0x680 | colour detail u16 array, height scratch |
| +0x688 | `nms = (len·1000 + sr − 1) / sr` (int64) |
| +0x690 | `sr` |
| +0x698 | `blockFrames` |
| +0x6a0, +0x6a8, +0x6b0 | per-ms arrays: `nms` × 12 B, × 10 B, × 6 B (§3) |
| +0x6b8 | whole wave: 1200 × 6 floats (`getWholeWaveData`) |
| +0x7738 | 3-band whole: 1200 × 3 B, the PWV6 body |
| +0x8548 | normalize coefficients 3 × u16, initialised to 100 |
| +0x8550, +0x8558 | 3-band detail count (= `ncz`) and 3 B per entry array, the PWV7 body |

Each filter is an RBJ-cookbook biquad with Q = 1/√2, designed in double from Apple's
`__sincos_stret(w)`, `w = (1.0/sr)·Ω` (the product rounded once, `1.0/sr` first):

```
alpha = sin·0x3fe6a09e667f3bcc          inv = 1/(alpha + 1)
a1 = (cos·−2)·inv                         a2 = fmsub(alpha, inv, inv)  = inv − alpha·inv
low-pass : b0 = b2 = fmsub(cos, .5, .5)·inv     b1 = fmsub(cos, inv, inv)
high-pass: b0 = b2 = fmadd(cos, .5, .5)·inv     b1 = (−(cos + 1))·inv
```

| k | type | Ω (rad/s, the constant's bits) | f |
|---|---|---|---|
| 0 | LP | 0x40a3a28c59d5433b | 400 Hz |
| 1, 2 | LP | 0x4093a28c59d5433b | 200 Hz |
| 3, 4 | HP | 0x4093a28c59d5433b | 200 Hz |
| 5, 6 | LP | 0x40c88b2f704a9409 | 2 kHz |
| 7, 8 | HP | 0x40c88b2f704a9409 | 2 kHz |
| 9 | LP | 0x4083a28c59d5433b | 100 Hz |
| 10 | HP | 0x409d73d286bfe4d8 | 300 Hz |
| 11 | LP | 0x40d268639437ef07 | 3 kHz |
| 12 | HP | 0x40c268639437ef07 | 1.5 kHz |
| 13 | LP | 0x409d73d286bfe4d8 | 300 Hz |
| 14 | HP | 0x40988b2f704a9409 | 250 Hz |
| 15 | LP | 0x40bd73d286bfe4d8 | 1.2 kHz |
| 16 | HP | 0x40d268639437ef07 | 3 kHz |
| 17 | LP | 0x40eb9c955e53e68b | 9 kHz |

The sincos arguments depend only on `sr`, but rather than tabulating per rate, Go transcribes
Apple's `__sincos_stret` (§8), so any rate works; `TestLibmApple/sincos` checks 12 rates.

`BandPassFilter::Operate(in, out, n)` @0x100d65808 is direct form I [V]:

```
y[i] = fmadd(x[i−2], b2, fmadd(x[i−1], b1, x[i]·b0)) − fmadd(y[i−2], a2, y[i−1]·a1)
```

The app's analysis threads run with FPCR.FZ = 1, which also flushes double results below
2^-1022; a filter's state decays into that range during digital silence. Go flushes every
operation within two samples of an input or output below 2^-800 and runs unflushed elsewhere
(no result can be subnormal there). On the material tested the flush never changed an output byte
(wch with `WCH_FZ=0` gives the same buffers on the synthetic silence case), but it is kept.

## 3. readWaveData: per-millisecond entries

Returns −1 for a null buffer or `n > blockFrames`, and 0 without doing anything once
`cur == nms`. Then [V]:

1. **Mix** into buf0 (double): `l = double(L)·0x3f00002000400080` (1/32767), same for `r`;
   if `|(|l| − |r|)| < 0.001` (0x3f50624dd2f1a9fc) take the one with the larger magnitude
   (`|l| > |r| ? l : r`), else `(l + r)·0.5`. The rest of buf0 is zeroed.
2. **Milliseconds**: the block holds `perBlock = n·a / b` whole ms (the remainder is dropped).
   Millisecond `j` covers block samples `[s, s + c)` with `s = (a − 1 + j·b)/a` and
   `c = (j·b + a + b − 1 − s·a)/a`, i.e. `[⌈j·b/a⌉, ⌈(j+1)·b/a⌉)`. Entries `cur + j` for
   `j < min(perBlock, nms − cur)` are written when `n·a ≥ b`; then `cur += perBlock`.
3. Three sections, each running its filters over the whole block first (state carries across blocks).
   `sat(x)` = 32767 if `x ≥ 1`, `fcvtzs(x, #15)` (trunc(x·32768)) if `x ≥ −1`, else −32768;
   `clip(x)` = `x < 1 ? fcvtzs(x, #15) : 32767`. All maxima are exact, so the NEON lane order of
   the reductions does not matter.

| section | array | filters (in → out) | entry |
|---|---|---|---|
| A | +0x6a0, 6 × i16 | F1 buf0→buf1, F2 buf1→buf2; F3 buf0→buf1, F4 buf1→buf3, F5 buf3→buf1, F6 buf1→buf3; F7 buf0→buf1, F8 buf1→buf4; F0 buf0→buf1 | `sat(max buf0)`, `sat(min buf0)`, `clip(max|buf1|)`, then for buf2/3/4 `p·32768·cnt/c` truncated (32767 if `p ≥ 1`) |
| B | +0x6a8, 5 × i16 | F9 buf0→buf2; F10 buf0→buf1, F11 buf1→buf3; F12 buf0→buf4 | `sat(max buf0)`, `sat(min buf0)`, `clip(max|buf2|)`, `clip(max|buf3|)`, `clip(max|buf4|)` |
| C | +0x6b0, 3 × i16 | F13 buf0→buf2; F14 buf0→buf1, F15 buf1→buf3; F16 buf0→buf1, F17 buf1→buf4 | `clip(max|buf2|)`, `clip(max|buf3|)`, `clip(max|buf4|)` |

Section A's counts: per sample with signed `v2, v3, v4` (buf2, buf3, buf4)
`m = v2 < v3 ? fmaxnm(v3, v4) : fmaxnm(v2, v4)`; low if `m == v2`, else mid if `m ≠ v4`, else high.
Each band field is `fcvtzs(((p·32768)·double(cnt)) / double(c))` with `p` the band's max |·|,
three roundings. (A millisecond with no samples, only possible below 1 kHz, stores −32768, 32767
and zeros.)

## 4. createWholeWaveData → PWV4

Over the `nms` section-A entries `E`, a Bresenham walk to 1200 columns of 6 floats [V]:

```
acc = 0, o = 0, state reset
for ms i = 0, 1, …:
  window(f3, ±12)            # §4.1
  s4 = max(s4, E[i−1..i+1].f4)   (indices clipped to [0, nms))
  s2 = max(s2, f0[i]); s1 = min(s1, f1[i]); s0 = max(s0, f2[i]); s3 = max(s3, f5[i])
  col[o] = {s2, s1, s0, s5, s4, s3}
  if acc + 1200 < nms: acc += 1200; continue
  if o + 1 > 1199: stop
  acc += 1200 − nms; o++
  while acc − nms ≥ 0 and o < 1200: acc −= nms; col[o++] = same values
  reset: s2 = −FLT_MAX, s1 = FLT_MAX, s0 = s3 = s4 = s5 = 0, window index −1
```

### 4.1 The ±12 ms window

`(s5, at)` with `at = −1` after a reset. If `at ≥ 0` and `i ≤ at + 12`, only `E[i+12]` (if
`< nms`) is considered; otherwise `E[max(i−12, 0) .. i+12]` (clipped) is rescanned **without
clearing `s5`**. A value replaces the held one when `v ≥ s5` (`fmaxnm(s5, v) == v`), moving `at`
to the later index. createColorWaveData uses the same window.

PWV4 bytes: `CBeatAnalyzeThread::notifyWhole` @0x100159328 (scale 32768): per float
`(uint8)(int)((float)(v·128) · (1/32768))`, 7200 bytes in column order. [V]

## 5. createColorWaveData → PWV5

Over the section-B entries, `ncz` slots of five floats (max f0, min f1, the ±12 window over f2,
the 3-ms max over f3, the running max of f4), with the same walk as §4 (`acc += ncz`; the
repeat loop and reset as there). Before updating a slot at each ms, the walk tracks the peak
height `peak = max(peak, min(fcvtzs(max(|max[o]|, |min[o]|)), 32767))` of the slot as it stood
**before** this ms, so the last ms of the last slot never contributes. [V]

Then per slot `k`: `(r, g, b) = calcZoomWaveColour(low, mid, high)` @0x100d6595c (float):

```
top = low < mid ? fmaxnm(mid, high) : fmaxnm(low, high);   top == 0 → (255, 255, 255)
inv = 1/top
hb = clamp((high·255)·inv, 0, 255);  lo = (low·255)·inv;  md = (mid·255)·inv
if hb < 64: t = hb·−0.015625; u = (md·0x3aab5602)·lo; t = fmaf(t, u, u); lo −= t; md −= t
md = fmaf(md·0xbb19999a, min(max(lo, hb), 128), md)
r, g, b = fcvtzs(clamp(lo)), fcvtzs(clamp(md)), fcvtzs(clamp(hb·1.3f))   (juce::Colour)
```

`r3 = r>>5` etc.; if all of r, g, b ≤ 31, the component(s) equal to the maximum get 1 and the
others 0. Height `h = min(fcvtzs(max(|max|, |min|)), 32767)`; if `peak ≥ 1`, bits 9..13 are
`fcvtzs(trunc((h·32767.0)·(1/peak))² · 0x3e5f7d77e9c776bd) & 31` (h may exceed `peak`; the
`& 31` wraps). Raw `v = r3 | g3<<3 | b3<<6 | h5<<9`; the ANLZ entry is big-endian
`r3<<13 | g3<<10 | b3<<7 | h5<<2` (fullh 2b). [V]

## 6. create3BandsWholeWaveData → PWV6, PWVC

Over the section-C entries, radii `R = {nms/1000, 2·(nms/1000)/3, nms/3000}` for the low, mid
and high fields. Per band: count, exact integer sum and running max (never reset). At each ms
`i`: if the count is 0, it starts at `max(R − i, 0)` (phantom entries before the start) and
entries `max(i − R, 0) .. min(i, nms − 1)` are added; otherwise just `E[i]`. The slot's value
is `sum / count`. The walk to 1200 slots is §4's, except that the max is never reset and only
the counts and sums are (on leaving the repeat loop with slots still to fill). [V]

Normalisation, all double:

```
S_k = NEON sum of the 1200 averages: lanes j = o mod 8, then ((l2+l0)+l4)+l6 per half, then the pair
weights w: all S > 0: products P21 = S2·S1, P20 = S2·S0, P10 = S1·S0, d = P20 < P21 ? min(P10, P20) : min(P10, P21),
           w = (P21/d, P20/d, P10/d) (each ·(1/d));  only S0, S1 > 0: (S1/m, S0/m, 1) with m = min(S0, S1);
           only S0, S2 > 0: (S2/m, 1, S0/m);  else 1 except (S2/m, S1/m) for bands 1, 2 when S1, S2 > 0
M = max_o fmadd(A2, w2, fmadd(A1, w1, A0·w0));  gain_k = M > 0 ? (w_k·32768)·(1/M) : w_k
coef_k = fcvtzs(v < 0.8 ? 80 : min(v, cap_k)·100), cap = (3, 3, 5),
         v = min(gain_k, 32768/limit_k) when limit_k > 0, else gain_k,
         limit = (max low, max mid, fmsub(cos(max high · 2π/65536), 16384, 16384))
PWV6[o][k] = (uint8)fcvtzs64(A_k[o] · (min(max(gain_k, 0.8), cap_k) · 2^-8))
```

The `cos` argument is `max_high · 0x3f1921fb54442d18`, Apple's double `cos` (§8). PWVC is
`coef` as three big-endian u16 (the ANLZ default is 100, 100, 100 when this pass is skipped).

## 7. create3BandsZoomWaveData → PWV7

`ncz` entries of 3 B from the section-C entries and the coefficients:
`k0 = double(float(coef0·0.01f))·2^-8`, `k1` likewise, `k2 = double(float(coef2·0.01f))`. Three peak
followers (low: lookback 300 ms, decay 0x3fefae147ae147ae ≈ 0.99; mid: 200, 0.98; high: 100, 0.97):
when the follower's count is 0 it starts from `E[i − lookback]` (0 if negative) and replays
`i − lookback .. i`, else just `i`; each value `v`: `d < v → d = v`, `d > v → d = fmadd(d − v,
decay, v)` (both flushed under FZ). Bytes, after rounding each follower to float (FZ: below 2^-126
→ 0) and back:

```
b0 = fcvtzs(k0·d0), b1 = fcvtzs(k1·d1), b2 = fcvtzs(fmsub(cos(d2 · 2π/65536), 64, 64) · k2)    (low 8 bits)
```

with the same walk as §5 (repeats copy the 3 bytes; a reset zeroes the followers and counts). [V]

## 8. Apple libm: cos and __sincos_stret (macOS 26, arm64) [V][E]

Both are transcribed in fp/trig.go (`fp.Cos`, `fp.Sincos`; 14-fp). For `|x| ≤ π/4`, `hi = |x|` (cos) or `x` (sincos), `lo = 0`. Below
0x1.00013be57ap+19 (0x412000013be57a40): `n = rint(x·2/π)` (0x3fe45f306dc9c883),
`d0 = x − n·P1`, `hi = d0 − n·P2`, `lo = ((d0 − hi) − n·P2) − n·P3` with
P1/P2/P3 = 0x3ff921fb54440000 / 0x3d868c234c4c0000 / 0x3b298a2e03707345. Larger arguments use
a Payne-Hanek path that is not transcribed (never reached: the waveform arguments are ≤ π and
the filter arguments ≤ 2π·9000/sr).

```
cos kernel: z = fmadd(hi, hi, 2·(hi·lo)); Horner by fmadd over C0..C6, result fmadd(z, p, 1)
sin kernel: r = hi + lo; z = r·r; Horner over S0..S5; result (fmadd(r, z·p, lo)) + hi
C = bda8fa49a0861a9b 3e21ee9d7b4e3f05 be927e4f7eac4bc6 3efa01a019c844f5 bf56c16c16c14f91 3fa555555555554b bfe0000000000000
S = 3de5d8fd1fd19ccd be5ae5e5a9291f5d 3ec71de3567d48a1 bf2a01a019bfdf03 3f8111111110f7d0 bfc5555555555548
cos(x): n even → ±cos kernel, n odd → ±sin kernel; sign bit = (n ^ n>>1) & 1
sincos(x): n even → both kernels with sign (n>>1)&1; n odd → cos = ±sin kernel (sign (n ^ n>>1)&1), sin = cos kernel with the opposite sign
```

Checked against Apple's own `cos` on every float32 `v` in [0, 32768] as `float32(v)·2π/65536`
(all 1.07e9 inputs, `RB_EXHAUSTIVE=1 go test ./engines/go/waveform -run TestLibmAppleSweep`), plus a
digest and hand-picked bits on every platform (`TestLibm`).

## 9. Go

`colorAt(in, readerSR, r)` builds the creator (§2), runs the three sections concurrently over the
blocks (inside each, the filters run in lockstep, several to a loop, a chained filter taking the output
of the one before it for the same sample; `lanes_gen.go`), then §4–§7 sequentially. `color(in, r)` currently passes `in.SR`
as the reader rate, which is wrong only for the HE-AAC case of §1; the pipeline must provide
the reader rate (an `Input` field) for those files.

## 10. Verification

* **Stages** [E]: `engines/rekordbox/internal/research` `wch <audio> <dir>` runs the app's WaveCreator
  alone on the legacy reader and dumps the reader facts, the 18 filters' coefficients, the three
  per-ms arrays, the whole floats, the colour detail u16s, the 3-band whole bytes, the
  coefficients and the 3-band detail. `RB_WCH=<dir> go test ./engines/go/waveform -run TestColorStages`
  compares every stage (dumped: Wired 76160460, the HE-AAC 2× M4As 110633200 and 206113548, and
  a 48 kHz mono WAV with silence).
* **fullh** [E]: `TestColorWired` (16 Wired MP3s) and `TestColorLibrary` (24 library tracks:
  11 FLAC, 6 MP3, 7 M4A incl. 110633200, 131314975, 190272684, 206113548, LC and 22.05 kHz
  timescale AAC; `RB_LIBRARY_TSV`): all five tags equal fullh's byte for byte.
  `TestColorSynthetic` checks 44.1 and 48 kHz mono WAVs against fullh and records their digests
  for the short tier.
* All 1050 library tracks (2026-11-30): 1040 equal the app's stored ANLZ .EXT/.2EX tags; the
  other 10 have stale ANLZ files and equal fullh.
