# 09 — key analysis (DB KeyID / ScaleName)

rekordbox 7.2.14's musical-key detection, as run by `CBeatAnalyzeThread::analyze` →
`analyzer::AnalyzeJobKey::Detect` → `AnalyzeJobKey::getKey` @101b22bf4 → BeatAnalyzer_2_0
(`CutBeats`, `PitchDetect`, `KeyCodeScale`, `Key_judge_with_keys`). Go: `internal/key`
(`feed.go` key feed, `cutbeats.go`, `pitch.go`, `hann.go`, `kcs.go` KeyCodeScale DSP, `decide.go`
KeyCodeScale decision, `judge.go` KeyJudge, `key.go` getKey and the API; FZ arithmetic in `fz.go`;
tables in `tables.go` and `libm_tables.go`). The reader's int16 stream and file decoding are
`internal/audio/pcm`.

Status: **bit-exact**. The Go port equals the app's own library on every track tried (1038/1038
collection, 16/16 Wired, every intermediate on Wired; DEADBEA7-v0 established this with a Python
reference and an in-process harness running the library's getKey / KeyCodeScale / judge, §10), on
macOS arm64 and Linux amd64 v1/v3. Against the DB: every locally analysed track matches (1009/1009
+ 15/15 Wired); the only miss is a track whose key rekordbox downloaded from its cloud analysis (§10).

Markers: [V] verified against the app (harness or DB), [A] assumption.

## 1. Data flow and inputs

`CBeatAnalyzeThread::analyze` (0x100150a70..; disassembly lines quoted by address):

1. The reader (`rbxfrm::ReaderOwnerTmpl<Float2>`) delivers float PCM; `getStreamAt` converts it
   to int16-valued floats (×32768, clamp, `fcvtzs`, `scvtf`) — the same PCM the legacy beat
   library gets. `getChannelNum()` is stored at [sp+0x14c]. [V]
2. Key feed (§2), interleaved with the other consumers, per 2·sr chunk at 0x100153768..0x100153800:
   only when the job flag [cfg+0xb9] (key) is set.
3. The beat job (AnalyzeJobs 3, `AnalyzeJobBeatDetector`) runs; its result array
   (`juce::Array<DetailedBeatInfo>` at result+8, BPM×100 at result+0x18) is copied to
   [sp+0x698] / [sp+0x6ac] at 0x10015351c. This is the grid after `convertToMicrosec`, i.e. after
   the BPM-range doubling/halving — exactly what PQTZ stores. [V: PQTZ input reproduces the DB key]
4. 0x100154688: if key is enabled and no key is known yet ([sp+0x84] == −1), an
   `AnalyzeJobKeySpecialInfo` (72 bytes) is built: key PCM shared_ptr, the DetailedBeatInfo array,
   `bpm = (float)bpm100 * 0.01f` (`0x3c23d70a`), total (= reader length − 1), `beat count > 0`, sr
   and more; job 2 (`AnalyzeJobKey`) runs; its result (+8) becomes [sp+0x84].
5. [sp+0x84] has other sources, in which case no key is computed locally:
   * 0x100152528: cloud download (`[sp+0x5d0] == 2`, NetworkAnalyzeData from
     AnalyzeJobCloudDownload): the downloaded key index, mapped through `balibKeyIndex`
     (@0x103771eb0);
   * 0x100152e74: key not requested — the existing DB key (vtable+0xb0) is kept.

So the key depends on the beat grid and BPM only through the beat job's output (and therefore on
the BPM-range setting only through the grid it produces). Inputs of the reference and the port:
PCM (int16 interleaved, reader length), the PQTZ grid (beat in bar, BPM×100, ms), DB BPM×100.

## 2. Key feed (CBeatAnalyzeThread, 0x100151c58, 0x100151cbc, 0x100153768..0x100153800) [V]

* decimation `dec` = 8 (16 for 88.2/96 kHz, 32 for 176.4/192 kHz); `nkey = total / dec`
  (> 10 800 000 → 3 600 000); `total = length − 1`.
* weights: total < 30·sr → wR = `0x3a831200`, wL = `0x3f7fbe77`; else wR = `0x3c23d700`,
  wL = `0x3f7d70a4`.
* per chunk of 2·sr frames: stereo (channel count 2) `x = fma(R, wR, L*wL)`; otherwise `x = L`.
* `BALibWrapper::Resample` → `resample2` @10116a048 (`key.Feed`): 8th-order IIR low-pass in binary64 (state reset
  per call — i.e. per chunk), output rounded to float, then every dec-th sample starting at index
  7; chunk output count `n/dec`, clipped at nkey.

## 3. getKey (@101b22bf4) — segmentation

* `bpm = bpm100 * 0.01f`, `dur = total / sr` (float). Downbeats per segment `step`
  (`segment_step`, 0x101b22c94..0x101b22dd4 / 0x101b233b4): 4 for a few (bpm, dur) windows
  (75–90 & 240<dur<501, 90–95 & 210<dur<501, 119–125 & 360<dur<501, 125–127 & 405<dur<501,
  135–140 & 360<dur<501), else 2 if bpm ≤ 141 and dur < 501, else 2 if bpm ≥ 151 and dur < 180,
  else 4 (dur < 1200) / 8.
* first beat index: `t = beat_in_bar(beat 0) − 2` (unsigned); `first = 3 − t` if t ≤ 2 else 0
  (start on a downbeat); boundaries `kb = ms(beat i) * (sr/1000)` for i = first, first+step, …;
  `kb[0] = −1`; `nseg = max(len(kb), 2) − 1`; `flag = nbeat > 0`.
* short input: `n < sr*0x3edb851f` (~0.43 s of key PCM) → flag = 0 and the buffer is the input
  tiled to `ceil(v/n)·n`.
* `CutBeats` (§4) on the whole key PCM → buf; `PitchDetect` (§5) → pitch; `KeyCodeScale(buf, seg=0,
  segidx=0)` → (k1, k0) = full-track key and second.
* with flag: for k < nseg, segment `[off, off + (kb[k+1]−kb[k])/8)` of buf (stop when
  `4·len + off > nbuf`, unsigned); segments shorter than `sr*0x3f09999a` are tiled
  (`ceil(v/len)` copies, v = sr·0.1875 if shorter than sr·0x3b99999a); `KeyCodeScale(seg, seg=1, k)`.
* `Key_judge_with_keys(k1, k0, nseg, flag, segs, bpm)` (§8) → final key code.

Key codes: root (A=0, Bb=1, …, Ab=11) + 12·minor. DB `djmdKey.ScaleName` = `key.Name`
(flats except F#/F#m); DB key index ↔ code via `balibKeyIndex` (Camelot order). [V]

## 4. CutBeats @10118947c (dec 8)

STFT with N = 512 (Okumura FFT: `make_sintbl`, `make_bitrev`, `fft_less_normalize`), Hann window
(§9), hop 64 (128 when ≥ 30 s). Per frame: magnitude `sqrt(fma(im, im, re*re))`, phase as
(sin, cos) via `calc_phase_sincos`; harmonic masking for bins ≥ 4: a bin is zeroed when below
`log10f(k+1)/(hi−lo)` times the sum of bins `[k·0x3f350565, k·0x3fb50481]`. The 20 lowest bins are
clamped to a one-pole smoothing (`make_lpf0`: b = exp(f0·−2π), f0 = (N/hop)·5/sr8; `filter1`).
Resynthesis: inverse FFT, overlap-add with `fma(hop·0x402aaaab·r·win, 1/N², out)`. [V: output
bit-exact on all Wired tracks]

## 5. PitchDetect @10115b9b0 (dec 8)

Tuning reference 434..446 Hz: for each candidate k (13; short inputs: k = 2, 4, …, 10), 25 bin
frequencies `semi24[j]·(434+k)` (@0x1037e6c10), windowed sin/cos kernels of length
`2·sr8 / (F·0x3d738fa0)` resp. `2·sr8/(F[j+1]−F[j])`, hop 384 (256 short); per hop the 24-bin
magnitude maximum is accumulated when its argmax is stable. Result `434 + argmax(acc)` (first
maximum, `fmaxnm`). [V: pitch and all 13 accumulators] The short-input branch (< 30 s of key
PCM, 0x10115c248..) refines further and is not ported: such tracks get pitch −1 (§11).

## 6. KeyCodeScale DSP @10114d07c (mode 1, dec 8)

* Kernels (built when segidx == 0, reused for all segments, together with the hop): 72 bins
  `F[i] = exp2f(i·0x3daaaaab)·pitch/16` (A0 at pitch/16, 6 octaves), F[72] = 4·pitch; window
  length `C[j] = trunc(2·sr8/(F[j+1]−F[j]))`, kernels `win·cos/sin(t·F·2π)` with Apple `sincosf`,
  scale `D[j] = C[0]/C[j]`.
* hop 2048 (≥ 30 s; 1024 if sr8 = 4000), short inputs 256 (segments: 512 at sr8 4000, else 2048).
* Spectrogram X[72][nfr] (`nfr = (n − C0)/hop`), centred frames, dot products in 4×4-lane FMLA
  blocks of 16 + FMADD tail (`dot16x2`), magnitude `sqrt(fma(c, c, s*s))·D[j]`; normalised by the
  global max, low-passed along time (`make_lpf1`: tanf(π/(sr8/hop)), `filter1_hat_mono`).
* chroma[p] = (Σ_k w_k·rowsum(p + 12k))², octave weights (0x3f266666, 0.5, 1, 1, 1, 1). [V]

## 7. KeyCodeScale decision (`decide.go`)

1. `global_decision` on the full chroma: QSort3 (descending, equal runs by index) of the 12 bins;
   maj/min scores for the 5 strongest roots (tables T1/T3/T4/T5, `tables.go`); best two → key1/key2;
   short-track parallel-key test; minor-evidence, Camelot-relation (`HMT` @0x1037e65b0),
   relative-minor and 2nd/3rd-root tests choose (best0, second0); 24-key rank-weighted template
   (`degW`) sorted; harmonic-mixing rescoring of the 5 best against the 12 best → top, top2.
2. 30 s windows (step 10 s) on the raw X2: the window variant of the same decision (`tables2`, two
   shortcuts, rescoring against the 5 best); a window votes `top` when it equals its second0 and
   its root is one of the two strongest chroma bins.
3. Arbitration (0x101159b54..0x10115a65c): vote histogram maximum M (first maximum), the
   rank-sum key k3, the triad set of {second0, best0, top, top2, k3, M}, then the stage A/B/C tree
   → (key, second = best0). [V: full-track 16/16, segments 60/60 in the harness, all segments on
   Wired]

## 8. KeyJudge (`Key_judge_with_keys` @101bfdb40 → step_1 @101bfe3e4 → step_2toFinal @101bff9a4)

All state in globals (0x1057506d0..0x10575080c, reset per call), ported block by block
(`internal/key/judge.go`; code-offset labels inside each function). nseg < 9 or flag == 0 → the full-track key (subject to
step 2's own checks). Else: histogram of the segment keys, 7 first-maxima; when the full-track key
is not the leader, leader and runner-up are merged with their relative keys; step 1 scores the top
3 + full-track key by fifth/relative relations (offset/threshold/weight tables @0x10382c5ec..),
counts run entries and 3-segment transitions, ratios top1/all, top12/all; step 2 is a decision tree
on those (double-precision thresholds 1.06 … 8.4, bpm-dependent branches). [V: 20 000 random cases
through the library's own judge (`keyh` judge batch) = Go (`TestJudge`)]

## 9. Floating-point environment

* **FZ**: analyses run on `juce::Thread`s whose `threadEntryPoint` @102502a98 sets FPCR.FZ: float
  and double results below the smallest normal flush to ±0 and subnormal inputs read as 0. Kept
  as in the binary (subnormals do occur in the CutBeats/IIR paths). The Go port performs each
  binary32 op through binary64 with an explicit flush (`internal/key/fz.go`: + − × ÷ √ are exact or
  innocuously double-rounded through binary64, tininess judged before rounding; denormal inputs
  never occur because every result is flushed). `fma32` uses the binary64 sum `a*b + c` (`a*b` is
  exact), which rounds correctly to binary32 unless it lies exactly on a binary32 midpoint (low 29
  mantissa bits = 1<<28); that case falls back to `fp.FMA32`. `fma32` is checked against
  `fp.FMA32` + FZ on random and near-tie operands (`TestFma32`). `dot16x2` inlines the same fast
  path for the FMLA lanes.
* libm: Apple `__sincosf_stret` → `fp.Sincosf` (all 2³² inputs equal, digest-pinned in
  `internal/fp`); `cos` (Hann windows) → fdlibm `cos64` (differs from Apple cos on 6 039 509 of
  the arguments, none of which change any float window for n ≤ 16384, `TestHanning`, darwin); the
  fixed-input transcendentals are tabulated from Apple libm in `libm_tables.go` (44.1 and 48 kHz
  only) and rechecked against it by `TestLibmTables` (darwin):

  | table | value |
  |---|---|
  | `log10fTab[k]` | `log10f(k+1)`, k < 256 (CutBeats band weights, N = 512) |
  | `sinPi512` | `(float)sin(π/512)` (`make_sintbl` s0) |
  | `exp2fTab[i]` | `exp2f((float)i · 0x3daaaaab)`, i < 72 (KeyCodeScale bin frequencies) |
  | `lpf0Tab{div, sr}` | `(float)exp((double)f0 · −2π)`, f0 = (float)div·5/sr8, div = N/hop ∈ {4, 8} (`make_lpf0`) |
  | `lpf1Tab{div, sr}` | `tanf((float)(π / (double)(sr8/hop)))`, hop ∈ {2048, 256} (`make_lpf1`) |

* No implicit FMA anywhere (`god test`), so results are identical on every GOARCH.

## 10. Verification

DEADBEA7-v0 verified the algorithm against the app with an in-process harness (`keyh`) that
replicates the key feed and calls the library's own resample / getKey / KeyCodeScale / judge on
given PCM + PQTZ grid (mono sources through a 1-channel feed), and scored a Python reference and
the library on the same inputs. Each track is tagged `src=local|cloud` from
`~/Library/Pioneer/rekordbox/networkAnalyze6.db` (read-only copy).

| set | reference == library | vs DB |
|---|---|---|
| Wired (16 MP3) | 16/16 | 15/16 (local 13/13, cloud 2/3) |
| collection, all decodable (1038: 1009 FLAC/MP3 local, 29 cloud) | 1038/1038 | 1037/1038 (local 1009/1009, cloud 28/29) |

12 `.m4a` tracks were not decodable by the references (open issue). Collection: all 1050 analysed
tracks with audio present (2026-11-29). The DB keys of the Wired set and most of the collection were
written by rekordbox **7.2.20.0354** (networkAnalyze6.db `RekordboxVersion`; the rest by
7.2.14.0323): the key algorithm did not change between the two versions on these tracks.

**The one mismatch (Wired 241389004, The Rapture "Sister Saviour", DB D, ours Dm).**
networkAnalyze6.db: `AnalyzeStatus = 1`, a cloud `TrackID`, `DateDownload 2026-11-29 12:19:33`,
`OSVersion "Windows 10"`, no `RekordboxVersion` — the analysis, key included, was downloaded from
rekordbox's cloud analysis (§1 step 5), computed on another user's Windows machine with an
unrecorded version. The app never ran its key code on this track, so the stored key is not a
statement about 7.2.14/7.2.20's algorithm. Running the app's own library on this track gives Dm
(= Go). Notes: the full-track KeyCodeScale is D/Dm and the segment votes are
Dm 185 / D 142; with no beat grid (flag 0) the result is D, the DB value; no single-segment change
flips our Dm, BPM ×2 / ÷2, half/double-time grids, downbeat shifts and BPM ±3 also give Dm, and
FZ off gives Dm. So the uploader's run must have differed in its input (e.g. no/other grid) or in
its code/arithmetic (x86 Windows build, other version) — not determinable from here. The other
28 cloud-downloaded tracks (Mac and Windows uploaders) match.

Go tests (`internal/key`):

* short tier (`god test -short`, no data needed): `TestFeed`, `TestCutBeats`, `TestPitchDetect`
  (short branch), `TestKeyCodeScale` (short and long hop, window votes), `TestAnalyze` (tiled input)
  pin SHA-256 digests of each stage on integer-synthesised audio (`synth_test.go`), identical to
  DEADBEA7-v0's code on the same inputs; `TestDecision` runs the KeyCodeScale decision and
  arbitration on the 16 Wired full-track chromas and window votes; `TestJudge/subset` replays
  `testdata/judge.bin` (133 of the 20 000 recorded judge cases, one per (newAlgoSkip, judgeType,
  preJudgeT, preFinal, final == full-track key) path; records as in `cases.bin` below, each
  followed by the int32 expected key); `TestTables`, `TestFma32/sample`, `TestLibmTables` (darwin).
* full tier: `TestWired/dump` (key PCM, CutBeats output, pitch + 13 accumulators, full-track
  chroma / decision / votes, every segment, final key vs the stage dumps; 16/16),
  `TestWired/file` (MP3 file → `pcm.DecodeFile` → key PCM = dump and the same checks; 16/16
  against the app's key codes), `TestJudge/recorded` (20 000 cases through the library's judge),
  `TestAnalyze/whole` and `TestPitchDetect/long` (synthetic whole tracks, digest-pinned),
  `TestFma32/random` (20M operands), `TestHanning` (darwin), and `TestCollection` (opt-in
  `RB_KEY_COLLECTION=<records>`: 1038/1038 equal to the library's key; about 12 min, `-timeout 0`).

Data: DEADBEA7-v0 stage dumps under `$RB_STAGES` (default `.cache/stages`): `wired/<id>/pcm.s16`
(the app reader's int16 PCM), `key/wired/<id>/{meta.json, keypcm.f32, cut.f32}`,
`key/judge/{cases.bin, out.bin}` (int32 key, second, nseg, flag, float32 bpm, then nseg × (key,
second); out = the library's result), and the collection records `key/collection.json` (path,
PQTZ grid, BPM, DB / reference / library keys). Wired audio: `internal/fixture.Wired` (`00-overview.md`, test data).

API: `key.File(path, beats, bpm100)`, or `pcm.DecodeFile` / `pcm.FromFloat` then
`key.Analyze(pcm, beats, bpm100)`, or `key.Feed` + `key.GetKey` on raw int16 PCM. The beat grid is
the PQTZ list (beat in bar, BPM×100, ms) and BPM×100 the result BPM. `Result.Key` is the code,
`key.Name` the DB ScaleName.

## 11. Open issues

* **PitchDetect short-input refinement** (< 30 s of key PCM, 0x10115c248..) not ported: pitch −1
  for such tracks [A: no such track in the sets; unverified there].
* Only 44.1 and 48 kHz (libm tables) and the dec-8 path are implemented; 88.2/96/176.4/192 kHz
  need dec 16/32 kernels and tables. The sample-rate converter in front of the reader (rbxfrm SRC)
  is not implemented.
* `pcm.DecodeFile` reads MP3 and FLAC only; M4A goes through `internal/audio/m4a` and the analysis
  driver, WAV/AIFF/ALAC have no reader yet.
* Mono sources: the feed takes L only (`getChannelNum() == 2` gate, 0x100153788) [V statically];
  no mono file in the test sets, so the end-to-end path is untested.
* Cloud-downloaded keys (networkAnalyze6.db AnalyzeStatus 1) are another machine's result and need
  not match; tracks whose key the user edited are likewise outside the scope.
