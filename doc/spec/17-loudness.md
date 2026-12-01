# 17 — Loudness and auto gain (loudness)

Output: `djmdMixerParam` Gain (`GainHigh`/`GainLow`) and Peak (`PeakHigh`/`PeakLow`) in
master.db, each the bits of a float32 split into two 16-bit halves. Go: `loudness.Analyze`
(`loudness.Result`: `LUFS`, `SamplePeak`, `AutoGainDB` as doubles, `Gain`, `Peak` as the stored
float32). Addresses are rekordbox 7.2.20 arm64. Tags: [V] verified (static analysis +
bit-exact runtime match), [A] assumed.

## 1. Call chain

```
CBeatAnalyzeThread::analyze                                     0x100150a70
  new LoudnessAnalyzer (0x28 B), ctor                           0x1013613d4 (call 0x100151b38)
  LoudnessAnalyzer::init(this, 2, sr)                           0x10136143c (call 0x100151b58)
    ebur128_init(2, sr, 5 = EBUR128_MODE_I)       -> this+0x00
    ebur128_init(2, sr, 0x11 = EBUR128_MODE_SAMPLE_PEAK) -> this+0x08
  main read loop, per block of 2*sr frames (after SetSample, WaveCreator::readWaveData):
    if block % stride == 0: LoudnessAnalyzer::addBuffer(fl, fr, n, 0x8000)  0x101361498 (call 0x100153764)
  LoudnessAnalyzer::calcLoudness(&lufs)                         0x101361694 (call 0x100154f44)
    -> ebur128_loudness_global(this+0x00)                       0x101ee3e34
  LoudnessAnalyzer::calcSamplePeak(&peak)                       0x1013616ec (call 0x100154f58)
    -> fmaxnm over channels of ebur128_sample_peak(this+0x08, c), starting at 0.0
  if both return 0:
    autoGaindB = Loudness2AutoGainConverter::trackLoudness2AutoGaindB(lufs) = -10.0 - lufs  0x1013617a8
    gain = (float)__exp10(autoGaindB * 0.05); peak = (float)peak               0x100154f78..0x100154f98
```

`stride = min(total / sr / 30 + 1, 16)` in uint32, `total` = reader length − 1 (the fed length),
block index from 0 [V]. The fed blocks are the int16-valued floats of `SetSample` (the same
`cue.Fed` PCM). A mono file is fed with the left channel duplicated into the right (checked with a
mono FLAC through fullh) [V].

`LoudnessAnalyzer` layout: +0x00 `ebur128_state*` (I), +0x08 `ebur128_state*` (peak), +0x10 bool
initialised, +0x14 uint32 addBuffer count (not cleared by the ctor), +0x18 double lufs, +0x20 double peak (the ctor stores
−1.0 in both). `calcLoudness` and `calcSamplePeak` return −1 when no buffer was added; Go returns
`ErrEmpty`.

## 2. addBuffer

`addBuffer(L, R, n, 0x8000)` allocates `2n` floats, interleaves `L[i] * (1.0f / 32768.0f)` and
`R[i] * (1.0f / 32768.0f)` (exact: a power of two times an int16) and passes all `n` frames to
`ebur128_add_frames_float` on both states [V].

## 3. libebur128

Statically linked, symbols `_ebur128_*` 0x101ee2dfc..0x101ee424c. The code is libebur128 1.0.x
(single `ebur128_calc_gating_block`, a `block_list` SLIST, `histogram_energy_boundaries[0]` as
the absolute gate, channel_map index − 1 as filter-state row), built with fast-math
contractions [V].

`ebur128_state.d` (0x1b0 B): +0x00 `audio_data`, +0x08 `audio_data_frames`, +0x10
`audio_data_index` (samples), +0x18 `needed_frames`, +0x20 `channel_map`, +0x28
`samples_in_100ms = (sr + 5) / 10`, +0x30 `b[5]`, +0x58 `a[5]`, +0x80 `v[5][5]`, +0x148
`block_list`, +0x150 short-term list, +0x158 `use_histogram`, +0x178 `sample_peak[ch]`.
Mode I without S: `audio_data_frames = 4 * samples_in_100ms`, `needed_frames` starts there [V].
Channel map for 2 channels: LEFT, RIGHT (weight 1) [V].

### 3.1 Filter design (ebur128_init)

```
K  = tan(0x1.4a4141dbaf1bap+12 / sr)            (pi * 1681.974450955533 / sr)
kq = K * 0x1.6a00eda24c22cp+0                   (K / Q, folded)
k2 = K * K;  inv = 1 / ((kq + 1) + k2)
kv = K * 0x1.c7a95abe25cafp+0                   (Vb * K / Q, folded)
pb0 = ((kv + Vh) + k2) * inv,  Vh = 0x1.95b9b16bf11c6p+0
pb1 = ((k2 + k2) - 2 Vh) * inv
pb2 = ((Vh - kv) + k2) * inv
pa1 = ((k2 + k2) - 2) * inv
pa2 = ((1 - kq) + k2) * inv
H  = tan(0x1.df39763fa798bp+6 / sr)             (pi * 38.13547087602444 / sr)
hq = H * 0x1.ffaa533e0bf11p+0;  h2 = H * H;  den = (hq + 1) + h2
ra1 = ((h2 + h2) - 2) / den;  ra2 = ((1 - hq) + h2) / den
b = {pb0, pb1 - (pb0 + pb0), (pb2 + pb0) - (pb1 + pb1), pb1 - (pb2 + pb2), pb2}
a = {1, ra1 + pa1, fma(ra1, pa1, ra2 + pa2), fma(ra2, pa1, ra1 * pa2), ra2 * pa2}
```

`tan` is Apple libm; the two values per rate are tabulated (`kTan`, 44100 and 48000 Hz, the only
rates the analysis pipeline produces) and rechecked against Apple `tan` on darwin [V]. At 48 kHz
the cascade equals the ITU-R BS.1770 biquads to 1e-12.

### 3.2 ebur128_filter_float

Per channel `c` (state row `v[map[c] − 1]`), per frame, in double [V]:

```
t  = a1*v1;  t = fma(v2, a2, t);  t = fma(v3, a3, t);  t = fma(v4, a4, t)
v0 = (double)x - t
y  = b0*v0;  y = fma(b1, v1, y);  y = fma(b2, v2, y);  y = fma(b3, v3, y);  y = fma(b4, v4, y)
audio_data[audio_data_index + i*2 + c] = y;  v4 = v3; v3 = v2; v2 = v1; v1 = v0
```

After each call (not each frame) `v1..v4` with `|v| < DBL_MIN` become 0. The SAMPLE_PEAK state
also keeps `sample_peak[c] = max(sample_peak[c], max |x|)` (as double of the float sample); with
int16 input that is `max |int16| / 32768`.

The analysis threads run with FPCR.FZ = 1. Go does not flush double subnormals per operation;
values that differ are below 2^-1022 in magnitude, while every block that passes the gate sums
squares of at least `1.17e-7 * frames` and every non-zero input is at least 2^-15, so no
retained sum can change except through an exact rounding tie [A]. No track or synthetic signal
showed a difference.

### 3.3 ebur128_add_frames_float

```
while frames > 0:
  if frames >= needed_frames:
    filter(needed_frames); audio_data_index += 2 * needed_frames; frames -= needed_frames
    calc_gating_block(4 * samples_in_100ms)       (mode I)
    needed_frames = samples_in_100ms
    if audio_data_index == 2 * audio_data_frames: audio_data_index = 0
  else:
    filter(frames); audio_data_index += 2 * frames; needed_frames -= frames; frames = 0
```

The state carries across addBuffer calls, so a gating block can span two fed (non-adjacent)
2-second blocks [V].

### 3.4 ebur128_calc_gating_block

The block length equals `audio_data_frames`, so both branches sum the whole ring buffer in index
order `0 .. frames−1`. Per channel `cs = fma(y, y, cs)` sequentially (the NEON path is taken only
for 1 channel); `sum = cs + sum` over channels; `energy = sum / frames`. If `energy >=
histogram_energy_boundaries[0] = 0x1.f791ec6e1d5b7p-24` (10^((−70 + 0.691)/10)) a block
`{energy}` is pushed at the head of `block_list` [V].

### 3.5 ebur128_loudness_global (ebur128_gated_loudness, 1 state)

```
walk block_list head first (newest block first):  sum = e + sum;  n++
n == 0: -inf
rel = (0.1 * sum) / n
walk again: e < rel ? (adds -0.0) : (gated = e + gated; m++)
m == 0: -inf
lufs = fma(log(gated / m), 0x1.15f2ced384f28p+2, -0x1.61cac083126e9p-1)   (10/ln 10, -0.691)
```

`log` is Apple libm `log`, ported as `fp.Log` (doc/spec/14-fp.md) [V]. The histogram binary
search done before the second walk only feeds histogram states and is skipped.

## 4. Result

`AutoGainDB = -10.0 - LUFS` (constant at 0x1053d38d0), `Gain = (float)fp.Exp10(AutoGainDB *
0.05)` (Apple `__exp10`, `fp.Exp10`), `Peak = (float)SamplePeak`; float conversion flushes a
subnormal float32 to zero (FZ). No gated block gives LUFS −inf, AutoGainDB and Gain +Inf [V for
Go; rekordbox needs a beat grid to report, so silence was not run through fullh].

## 5. Verification

* fullh (engines/rekordbox/csrc/fullh.c §2b) is the reference; its gain and peak equal master.db.
* Bit-identical LUFS, SamplePeak, AutoGainDB, Gain and Peak to fullh on the 16 Wired CD MP3s,
  43 library tracks (12 M4A including the HE-AAC ones, 14 MP3, 17 FLAC) and four synthetic
  signals (stereo 44.1 kHz with gated silence and a relative-gated section, mono 48 kHz, loud
  48 kHz, quiet 44.1 kHz at −56.6 LUFS), 2026-11-30.
* Gain and Peak equal master.db for 1046 of 1050 library tracks; for the other 4 master.db
  disagrees with fullh as well (Go equals fullh), so those entries predate the files' contents.
* Tests: `loudness` `TestAnalyze` (synthetic, fullh values), `TestWired`, `TestLibrary`
  (`RB_LIBRARY_TSV`, `RB_LIBRARY_MIXER`; master.db, falling back to live fullh on a mismatch,
  `RB_LIBRARY_FULLH=1` for live fullh on every track), `TestKWeighting`, `TestKTanApple`.
