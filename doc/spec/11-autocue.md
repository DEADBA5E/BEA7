# 11 — Auto cue ("Cue (Auto)" / Intelligent Cue; internal/cue)

Output: 4 hot cues per analysis run in `djmdCue` (Comment `CUE(Auto)`, Kind 1,2,3,5 = A–D on a
fresh track). Go: `internal/cue` (`cue.Analyze`), with the two networks evaluated in pure Go by
`internal/cue/model` (§12). Tags: [V] verified (static analysis + bit-exact runtime match),
[A] assumed / default-only.

## 1. Dependencies

The cue path runs inside `analyzer::CBeatAnalyzeThread::analyze()` @0x100150a70, after the beat
grid and **after the phrase analysis** (`analyzer::SongStructureAnalyze`, the legacy DSP that
writes ANLZ EXT `PSSI`). Inputs:

| input | source | in Go (`cue.Input`) |
|---|---|---|
| fed PCM | same int16-valued L/R blocks as `BALibWrapper::SetSample`: samples `[0, length-1)` of the reader's PCM through `PcmReaderTemplate<Float2>::getStreamAt` | `L`, `R` = `cue.Fed` of the decoded PCM (`frontend.ToInt16Scale`) |
| beat grid | `DetailedBeatInfo` array = PQTZ (beatNumInBar, ms) | `Grid` |
| phrases | `SongStructureAnalyzeResult` (+0 count, +8 mood, +0x18 end beat, +0x20 `int beat[]` 1-based, +0x28 `int kind[]`) — copied verbatim into PSSI by `CMusicAnalyzeFile::set_pmai_ext_song_struct_data` @0x100f37470 [V] | `Mood`, `Phrases` from `internal/phrase` (`Input.UsePhrases`, `Input.ComputePhrases`) or an ANLZ PSSI |
| personal trend | `~/Library/Application Support/Pioneer/rekordbox6/cue_personal_trend.json` (`DatabaseMediator::GetCuePersonalTrendFile` @0x10149df78) | `Personal`, default empty (§6) |

The phrase analysis is `internal/phrase` (doc/spec/10-phrase.md); on the 16 Wired tracks its
mood and phrases equal the ANLZ PSSI the cue references used.

## 2. Call chain (arm64)

```
db::DatabaseMediator::execAnalyze                       0x10149b524
  getDetectCueParam (settings -> AnalyzeListener)       0x1014a4bdc
  PersonalTrendAnalyzer / cue_personal_trend.json       0x10149c7ac..0x10149c99c
  analyzer::DetectCue::DetectCue(ds_xgb, ds_cnn, trend vvv<float>, posdist vector<float>, bool) 0x1014a9bdc
CBeatAnalyzeThread::analyze                             0x100150a70
  CuePointPredictor::CuePointPredictor(xgb, cnn, sr, arena=false)   0x101b62a84 (call 0x100151e30)
  main read loop: mono = (R+L)*0.5f, CuePointPredictor::setData     0x101b65598 (call 0x1001536dc)
  SongStructureAnalyze ... -> SongStructureAnalyzeResult
  beats: vector<long long> (fmadd rounding, §5)          0x100154194
  CuePointPredictor::getScores(sr, beats, ssr)          0x101b63c2c (call 0x100154474)
    onnx_get_features(window)                           0x101b65178
  pairs (reverse phrase order) + std::sort $_3          0x10015dc5c
  ScoreCalculator::getTotalScores                       0x10192a0a0 (call 0x100154574)
    getPersonalTrendScoreMap 0x10192aa2c, minMaxNormalization 0x10192ad5c,
    adjustScoreNearBeat 0x10192aec4, introsort 0x10192c1b0
  -> juce::Array<BeatInfo> (beat = grid[idx])            0x10015460c
db::DatabaseMediator::analyze_complete -> createDetectCue  0x1014a0d38
  CueManager::Initialize(CreateData) 0x100054b78, SetBeatList 0x1000565d0,
  SetFirstBeatPosition 0x10005658c / AnalyzeFirstBeat 0x10005622c,
  IntelligentCueCreation 0x100055ba0 -> create 0x1000558ec (findEmpty 0x100056b58)
  CueManagerMpegListener -> DatabaseMediator::MpegFrameOffset 0x1014a19cc
    -> getMpegFrameOffset 0x10180bf38 -> GetMpegFrmOfst 0x10180bc20 (§8)
```

## 3. ONNX Runtime

`Contents/Frameworks/libonnxruntime.1.18.0.dylib` through the C++ wrapper. OrtApi slots used
(byte offset / index; names checked with `dladdr` on the bundled library) [V]:

| slot | call |
|---|---|
| 0x018 / 3 | `CreateEnv(ORT_LOGGING_LEVEL_WARNING, "")` |
| 0x488 / 145 | `SetLanguageProjection(env, ORT_PROJECTION_CPLUSPLUS)` |
| 0x050 / 10 | `CreateSessionOptions` |
| 0x098 / 19 | `DisableCpuMemArena` (ctor arg `false` at the only call site) |
| 0x0b8 / 23 | `SetSessionGraphOptimizationLevel(ORT_ENABLE_EXTENDED = 2)` |
| 0x038 / 7 | `CreateSession(env, path, opts)`, then 0x320/100 `ReleaseSessionOptions` |
| 0x228 / 69 | `CreateCpuMemoryInfo(OrtDeviceAllocator, OrtMemTypeCPU)` |
| 0x188 / 49 | `CreateTensorWithDataAsOrtValue` |
| 0x138 / 39, 0x048 / 9 | `CreateRunOptions`, `Run` (one input, one output) |

No intra-/inter-op thread counts and no execution mode are set, so ORT defaults apply: the
macOS build has no cpuinfo, so the intra-op pool is `PosixEnv::DefaultNumCores()` =
`hardware_concurrency()/2` (6 on the 12-core reference Mac: 5 worker threads appear when the
session is created). The thread count does change the SampleCNN bits (MLAS's K blocking, §12.2):
every pool size 1..6 gives the app's result, 7 and more do not, i.e. Macs with ≥ 14 logical cores
compute slightly different features (§12.5). Sessions are process-wide statics guarded by `analyzer::lock`
(`initilaize_session` @0x101b63390).

Models (`Resources/models/detect_cue_model/`); `embed_model/*` is not used by this path:
* `samplecnn.onnx` (pytorch export): `waveform` [B, 59049] f32 → `features` [B, 512] (also
  `tags` [B, 50], not requested).
* `cue_prediction_model_no_abs_position.onnx` (OnnxMLTools, XGBoost tree ensemble):
  `input` [N, W] f64 → `variable` [N, 1] f32.

## 4. PCM → 22.05 kHz mono (`CuePointPredictor::setData`) [V]

* Blocks: `min(remaining, 2*sr)` samples of the fed range `[0, length-1)`; mono
  `(R[i] + L[i]) * 0.5f` (memcpy for mono files).
* Per block: `nout = fcvtzs(n * 22050.0 / sr)`; `x = block * 3.0517578e-05f`.
* `juce::GenericInterpolator<LagrangeTraits, 5>` state (this+0x50): `float hist[5]`, `int idx`,
  `double pos` = 1.0, ratio `sr * 4.5351473922902495e-05`. For every output: `while pos >= 1:
  hist[idx] = x[j++]; idx = (idx+1)%5; pos -= 1`, then
  `out = LagrangeTraits::valueAtOffset(hist, (float)pos, idx)` @0x10245e85c (emulated op by op,
  two fmadd/one fmsub), `pos += ratio`.
* `j` restarts at 0 in every block and is not bounded by `n`. At 44.1 kHz the ratio is 2.0 and
  the offset always 0, so `out[k]` is an exact copy of a sample (a 2-sample history delay). The
  first block consumes n-1 samples and every later block n, so the last sample of block 1 is
  never used. Rates other than 44.1/48 kHz read past the block (not reached on the corpus).
* The output is appended to `this+0x80`. The harness dump of that buffer (§9) is bit-identical
  to `cue`'s resampler on all 16 Wired tracks. The mono mix is `frontend.MonoMix`.

## 5. getScores [V]

* Early outs (empty result): `sr < 1`, no beats, no phrases, no PCM, mood ∉ {1,2,3}, a phrase
  beat outside `[1, len(beats)]`.
* Beat samples (analyze @0x100154194): `fmadd((double)sr*0.001, (double)ms, 0x1.8p52)`, low 32
  bits sign-extended, i.e. round-half-even of the fused product.
* Phrase → json object keyed by the 22.05 kHz position string (`ordered_map`: insertion order,
  a duplicate position keeps its first slot and takes the later kind):
  `pos22 = fcvtas(beats[beat-1] * 22050.0 * (1.0/sr))`. **fcvtas = ties away; the decompiler
  shows a truncation** (that gave 11/16 before the fix).
* Window: `p = fcvtzs((float)pos22 + 178605.02f)` (float32!). The PCM is padded with 178605
  zeros on both sides. Half-width 177147 (6 × 59049) if `[p-177147, p+177147)` lies inside and
  `end < size`, else 118098 (4 chunks), else 59049 (2), else empty. With the 178605-sample pad,
  6 chunks always fit for phrases inside the track.
* `samplecnn`: one Run per phrase, shape [rows, 59049].
* Row (double): `onehot10(kind)` (kinds 1..10; any other kind contributes nothing) ++
  `onehot3(mood)` ++ features. Tensor shape [n_phrases, len(last row)]; W = 3085.
* `scores = out - min(out)` (fminnm scan, float32).

## 6. ScoreCalculator::getTotalScores [V]

```
pairs  = [(beat[i]-1, scores[i]) for i = last phrase .. first]; std::sort(desc score)
P      = adjustScoreNearBeat(minMaxNormalization(getPersonalTrendScoreMap(...)))
M      = minMaxNormalization({key: score}  first occurrence of a key wins)
T      = M;  for k in P: T[k] = M.at(k) + P[k] if k in M else P[k]
result = std::sort(T items, score desc)[:16]
```
* minMaxNormalization: `mn`/`mx` = fminnm/fmaxnm over `(0, values)`; `d = mx - mn`;
  if `d > 0`: `v = (v - mn) * (1.0f/d)`. (Ghidra shows `mx` as "last value"; the asm has
  fmaxnm.)
* adjustScoreNearBeat: greedy NMS in beat units: take the first maximum in key order and emit
  it; for every remaining key with |Δ| < 5 set 0, with |Δ| < 9 halve (this includes the emitted
  key itself), then erase it. A single remaining entry is copied as is.
* getPersonalTrendScoreMap inserts only entries with
  `trend[mood-1][map[prev_kind]*nOff + o][map[cur_kind]] + 0.5*posdist[third] > 0`
  (globals @0x10574e970 / 0x10574e988). This user's `cue_personal_trend.json` (3×36×6 matrix
  and a 3-entry position distribution) is **all zeros**, so P = {} and the trend term drops
  out. The non-zero case is not ported (open issue).
* Both sorts are libc++ 15 `std::sort` (introsort, insertion sort ≤ 30, not stable).
  `cue`'s `libcxxSort` ports it, so tie order matches. Its depth-limit fallback
  (`__partial_sort`) needs more than 2·log2(n) bad partitions, unreachable for phrase counts;
  a stable sort stands in for it.

## 7. CueManager → djmdCue rows

`IntelligentCueCreation` with the default settings (count 4, set-first-beat on, HotCueOrder 0)
[V for the code paths, A for the default values]:
1. First-beat cue: the first grid beat with `beatNumInBar == 1` (CueManager+0x88 list). It
   becomes hot cue A.
2. The first candidate whose ms equals the first-beat cue's ms is removed.
3. The first `limit - 1 = 3` remaining candidates (score order) are sorted by time and created
   → B, C, D. Kinds come from `findEmpty`: the next free hot-cue slots in Kind numbering 1, 2,
   3, 5, 6, 7, … (Kind 4 is unused). Re-analysing a track appends a new generation (E–H =
   6..9, I–L = 10..13) instead of replacing the old one, as seen in the collection.
4. Row (`create`): `InMsec = ms`; `InFrame = fcvtzu(ms * 0.15)`; `OutMsec = -1`; Color 255;
   ColorTableIndex 0; Comment `CUE(Auto)`. `InMpegFrame = InFrame >> 1` and InMpegAbs (§8)
   are set only when CueManager+0x18 (FileType == MP3) and CueManager+0x14 == 0. +0x14 is the
   track's DB BitRate, which is 0 for VBR files. CBR MP3s and all FLAC/M4A get 0. The
   condition is [V]; "BitRate == 0 ⇔ file_analyze VBR flag" is [A], but it holds on the 10
   collection MP3s and 16 Wired MP3s.

ANLZ: the local DAT/EXT `PCOB`/`PCO2` tags hold **zero** cues (count 0) for these tracks. Auto
cues live only in the DB (`re/anlz.py` now parses PCOB/PCO2/PSSI).

## 8. InMpegAbs (MP3) [V]

`getMpegFrameOffset(ms)`: `t = fcvtps(frintz(ms * 0.075) * 13.333333333333334)` (75 fps
quantisation). `GetMpegFrmOfst(t, path, PVBR table, total)`:
`n = fcvtzu(t*0.001*SampleRate[code])`, `f = n / spf` (1152 MPEG1, 576 MPEG2). If `f < 8` the
result is 0; otherwise it is the byte offset, relative to the first audio frame, of MPEG frame
`f - 8`. The frames are counted with `frm_ck` from a 400-entry VBR table (= ANLZ `PVBR`,
`vbr_tbl_create` @0x10224d2dc, entries = offsets of frames `i*F/400 - 8`), so the result equals
a full frame scan. `file_analyze`/`mp3_analyze`: ID3v1 trim, ID3v2 skip (v2.0/3.0/3.1/4.0),
`mp3_sync_chk` (3 chained frames → header template, start), VBR flag = `Xing` at
+0xb/0xd/0x13/0x15/0x22/0x24 or `VBRI` at +0x24, else a bitrate change in ≤ 50 frames at the
start or the middle (`vbr_chk`). `frm_ck`: template match except the protection bit and mode
extension, length 24..1441. PVBR tables: 16/16 Wired equal the golden ANLZ.

This legacy MPEG library is separate from `FileReadMp3`, the reader that decodes the PCM
(`internal/audio/mp3` `FrameTable`): its sync search, header validity mask, ID3 handling and
frame length arithmetic (`(br*144000/fr) & 0xFFFF`, layer I `(br*12000/fr + pad) * 4`) differ,
so `cue.ScanMpeg` keeps its own scan.

## 9. Runtime verification (DEADBEA7-v0 `re/harness/cueh.c`)

`cueh` loads the dylib'd app (`make_dylib.py`) and drives the real objects in-process:
`CuePointPredictor` ctor (libc++ long-mode `std::string` built by hand), `setData` per block
exactly as analyze() does, then `getScores` with a hand-built `SongStructureAnalyzeResult`, then
`ScoreCalculator::getTotalScores` (zero 3×36×6 trend). It dumps the 22 kHz buffer, scores, and
totals; `CUE_FEAT_AT` runs `onnx_get_features` on a chosen window.

Results: all 16 Wired tracks have the 22 kHz PCM, getScores scores, and getTotalScores
candidate lists **bit-identical** to the proof of concept's Python reference and to `cue`.

The Wired cue stage dumps (`$RB_STAGES/cue/wired/<id>/`: `meta.json` with grid, phrases, mood,
positions, pairs, totals, PVBR and the DB rows; `fed.s16`, `pcm22.f32`, `beats.i64`,
`features.f32`, `xgb_in.f64`, `xgb_out.f32`, `scores.f32`) were written by v0's
`re/dump_cue.py`, whose model outputs equal the harness's in-process getScores.

## 10. Results

| check | result |
|---|---|
| Wired, every djmdCue field incl. InMpegAbs (`cue` `TestWired/models`, rows also pinned in the test) | **16/16** |
| model outputs vs the app's own getScores (harness dumps) | **bit-identical 16/16** (211 phrase windows) |
| Wired, replayed model outputs (`TestWired/replayed`): xgb input, scores, pairs, totals, rows; PCM22, beats, positions, PVBR | **bit-exact 16/16** |
| Wired, phrases computed by `internal/phrase` = ANLZ PSSI (`TestWired/phrases`) | **16/16** |
| collection, latest generation, 330 tracks (`TestCollection`, job list below) | **330/330** (FLAC + MP3) |
| proof of concept, collection `--collection 300 --seed 7` / `120 --seed 1` | 300/300; 118/120 before two scorer fixes (CBR MP3 → no MPEG fields; 3rd-generation Kinds 10..13), rows unchanged |
| pip onnxruntime 1.32 (macOS arm64), 1.18.0 Linux x86_64 (proof of concept) | features ≠ (≤ 1.4e-6), xgb bit-identical 16/16, cues 16/16 |
| feature-noise sensitivity (±2e-6 / ±1e-5 / ±1e-4, 320 trials each) | raw xgb changes 5 / 14 / 140; cue changes 0 / 0 / 0 |

The tree ensemble absorbs the ~1e-6 SampleCNN differences between ORT builds and CPUs. Bit-exact
cues across platforms are therefore expected but not guaranteed. In the noise test 1.6% of the
trials changed a raw score at the 2e-6 level, and none changed a cue.

`TestCollection` reads `$RB_CUE_COLLECTION`, a JSON list with one object per track: `id`,
`path` (MP3 or FLAC), `kbase` (hot-cue slots used by earlier generations), `grid` (PQTZ
`[num, ms]`), `mood` and `phrases` (`[beat, kind]`) from the ANLZ EXT PSSI, and `want`, the DB
rows of the latest generation. v0's `re/cue_collection_jobs.py --collection 330 --seed 7` writes
it from the local rekordbox database (read-only). The test decodes each file as the app's
reader does (MP3: `internal/audio/mp3` with `mpg123`; FLAC: `internal/audio/flac`; other rates
resampled to the decode rate), feeds `cue.Fed` of it and compares the rows.

## 11. Open issues

* The non-zero personal trend (user-specific learning from manual hot cues) is not ported.
* Non-default auto-cue settings (count, first-beat off, HotCueOrder ≠ 0, overwrite) are untested.
* Sample rates other than 44.1/48 kHz: the setData read-past-block behaviour is only emulated
  with zeros.
* M4A/AAC collection tracks are not in the collection check.

## 12. Pure-Go networks (`internal/cue/model`)

`model.Open(fsys, model.Dir)` (the `detect_cue_model` directory of the rekordbox install or an
exported asset directory, `internal/assets`) parses both ONNX files with a minimal protobuf reader
and implements `cue.Models` with ORT 1.18.0's CPU arithmetic, bit for bit. Sources read: MLAS
(`microsoft/mlas`, = ORT's `onnxruntime/core/mlas`, unchanged in the relevant files between ORT
1.16.3 and 1.19.2: `sgemm.cpp`, `convolve.cpp`, `activate.cpp`, `pooling.cpp`,
`aarch64/SgemmKernelNeon.S`), ORT 1.16.3 / 1.19.2 `providers/cpu/nn/conv.cc`, `pool.cc`,
`ml/tree_ensemble_*.h`, `common/threadpool.cc`, `platform/posix/env.cc` (Debian source tarballs;
the 1.18.0 tag itself was not reachable, the files are identical in both neighbours). Every
claim below is confirmed against the bundled library [E].

### 12.1 Graph as executed

`samplecnn.onnx` (opset 12, BatchNorm already folded): `Unsqueeze` → 11 × (`Conv` → `Relu` →
`MaxPool`) → `Squeeze` = `features`; the `tags` head (`Gemm`, `Sigmoid`) is never requested and
not evaluated. At `ORT_ENABLE_EXTENDED` the only rewrite that matters is ConvActivationFusion
(Conv + Relu → FusedConv, same arithmetic); the NCHWc transformer is level 3 (not enabled, and
unsupported on arm64). Per 59049-sample row:

| layer | Cout × (Cin·k) | conv out N | MLAS algorithm | K chunks (DOP 1..6) |
|---|---|---|---|---|
| 1 | 128 × 1·3, stride 3 | 19683 | ExpandThenGemmSegmented | 3 |
| 2, 3 | 128 × 128·3 | 19683, 6561 | Segmented | 128 ×3 |
| 4 | 256 × 128·3 | 2187 | Segmented | 128 ×3 |
| 5 | 256 × 256·3 | 729 | Segmented | 128 ×6 |
| 6, 7 | 256 × 256·3 | 243, 81 | ExpandThenGemm (M > N) | 128 ×6 |
| 8 | 256 × 256·3 | 27 | ExpandThenGemm | 512 + 256 |
| 9 | 256 × 256·3 | 9 | ExpandThenGemm | 768 |
| 10 | 512 × 256·3 | 3 | ExpandThenGemm | 768 |
| 11 | 512 × 512·1 | 1 | GemmDirect (pointwise) | 512 |

Each MaxPool has kernel = stride (3, or 1 after layers 1 and 11), no padding, floor.

### 12.2 Convolution = MLAS SGEMM summation order

* Element (m, n) of a conv output is `Σ_k W[m][k] · col[k][n]`, k = c·kw + t (im2col order).
  K is cut into chunks; each chunk is a **fused float32 chain from 0** in k order (the NEON
  kernel's `FMLA` per k, accumulators cleared with `movi`); the first chunk is stored
  (`× alpha = 1`), each later one added as `FMLA(C, acc, 1.0)` = one rounding of `C + acc`. Then
  `MlasActivation`: `+ bias` (one rounding), Relu = `FMAX(v, 0)`.
* Chunking: `MlasSgemmOperation(N, K)` uses StrideK = 128, halved (StrideN doubled) while
  `StrideK/2 ≥ K` if `N ≥ K`, else doubled (StrideN halved) while `StrideN > 16 && StrideN/2 ≥ N`.
  ExpandThenGemm / GemmDirect call it once over the whole K through `MlasGemmBatch`, whose
  thread split is along M when `N ≤ M` (always here), so N is the full output width.
  ExpandThenGemmSegmented (chosen when `Cout ≤ N` and not pointwise) first splits N into thread
  segments of `ThreadStrideN = roundup16(ceil(N / T))`, T = min(16, complexity/65536 + 1, DOP),
  and `MlasConvOperation` derives its own StrideK from the **segment** width with the same rule,
  calling `MlasSgemmOperation` once per chunk (`beta = 1` after the first). Hence the K blocking,
  and so the bits, depend on DOP = `ThreadPool::DegreeOfParallelism` (layer 5: DOP ≤ 6 → 6 × 128;
  8 → 128-chunks then 256-chunks in the last segment; 12 → 3 × 256 and 512 + 256; ...).
  `model`'s `convRanges` reproduces this per column range; `CNN.DOP` (default 6) selects it.
* MaxPool = `MlasPool1DKernel<MAXIMUM>`: `m = lowest(); m = std::max(m, x)` (a NaN is skipped,
  an all-NaN window gives `-FLT_MAX`).
* Go evaluation: implicit im2col (zero-padded rows, the stride-3 first layer de-interleaved into
  3 rows), a 4 × 16 micro-kernel computing the same fused chains: NEON `FMLA` (arm64) or
  `VFMADD231PS` (amd64 with AVX+FMA, CPUID-checked), else the portable `fp.FMA32` loop
  (`RB_GOMODEL_NOASM=1` forces it); IEEE fused single precision makes the three identical.
  AVX+FMA support comes from `golang.org/x/sys/cpu` (CPUID and OS YMM state).
  Goroutines split rows/columns only; the result never depends on `GOMAXPROCS`.

### 12.3 TreeEnsembleRegressor (xgb)

`TreeEnsembleCommon<double, double, float>` (double input → double thresholds and scores):
850 trees, 7966 `BRANCH_LT` nodes, no missing-value tracking, `base_values = [0.5]`,
`post_transform NONE`. A leaf's value is its first target weight (a leaf without weights would
keep its `nodes_values` entry); per row `score = Σ leaf` in double, trees in attribute order,
then `+ 0.5` and `(float)`. With more than 50 rows, DOP > 1 and more trees than DOP, ORT's
ComputeAgg section D sums per-thread tree partitions (`PartitionWork`) and merges them in thread
order; implemented, but it changed no output in any reference case (the double sum is absorbed
by the float cast).

### 12.4 Verification (2026-11-30)

References: the proof of concept's `re/cue_model_ref.py` ran the bundled
`libonnxruntime.1.18.0.dylib` with the app's session options on 64 SampleCNN inputs and 19
tree-ensemble inputs, every MaxPool output exposed as an extra graph output by a protobuf edit
(which leaves the fusion unchanged: the tapped model's `features` equal the plain model's), at
the default session and `SetIntraOpNumThreads` 1, 2, 4, 8, 12, 16. The recordings live in
`$RB_STAGES/cue/models/{cnn,xgb}/<case>/` (`in.f32`/`in.f64`, `feat_t<n>.f32`/`out_t<n>.f32`,
`tap_<node>.f32`); `model`'s `TestRecorded` pins the default-session outputs by SHA-256.

| test | macOS arm64 (M4 Pro) | nuc amd64 GOAMD64=v1 (v0) | v3 (v0) |
|---|---|---|---|
| `TestRecorded/taps`: 64 cases (48 Wired windows of 6 rows: first/middle/last phrase of each track; noise 1/2/4/6 rows, Gaussian, silence, ±1e-30, subnormal ±1e-40, ±1e3, int16-quantised, sweep, square, clicks, DC, NaN, ±Inf), all 11 layer outputs + features | **0 ULP, 64/64** | features 64/64 (taps not copied) | same |
| `TestRecorded/threads`: features vs ORT `SetIntraOpNumThreads` 1, 2, 4, 8, 12, 16 (Go DOP = n) and the default session (DOP 6) | **64/64 each** | 64/64 each | 64/64 each |
| `TestRecorded/xgb`: 19 cases (1..300 rows incl. 50/51/128/129 around the section switches, inputs on/next to split thresholds, NaNs, the Wired corpus) × the same 7 thread settings | **19/19 each** | 19/19 each | 19/19 each |
| `cue` `TestWired/models`: every phrase window of the 16 Wired tracks (211 phrases), features + xgb + rows vs the dump | **16/16** | 16/16 | 16/16 |
| `cue` `TestCollection` (330 tracks): rows vs DB | **330/330** (the proof of concept also matched ORT bit for bit on all 6108 phrase windows) | not run (collection audio is on the Mac) | |
| `RB_GOMODEL_NOASM=1` (portable kernel), `TestSynthetic`, `TestRecorded/taps` | identical | 6/6 (v0) | |

The fast tier (`TestKernel`, `TestMLAS`, `TestSynthetic`) needs no rekordbox install: it checks
the assembly kernels against the portable one, the MLAS K chunking of every samplecnn layer at
several DOPs, and a small synthetic SampleCNN-shaped network and tree ensemble built as ONNX
protobufs, against outputs recorded from the proof of concept.

Speed (samplecnn, one 6-row window): macOS Go 43 ms vs bundled ORT 42 ms (12 cores; Go single
core 0.32 s); nuc 0.10 s (AVX2+FMA, 12 threads), single core 0.42 s, portable kernel 5.4 s.

### 12.5 Open issues

* The app's features depend on the analysing Mac's logical core count (DOP = cores/2): the
  default `DefaultDOP = 6` covers Macs with ≤ 13 logical cores; reproduce another machine with
  `Models.SetDOP`. On the 16 Wired tracks DOP 7, 8, 12, 16 and 24
  change features in every track but leave every xgb output bit-identical (rows 16/16), so a
  visible effect is possible but rare.
* Windows / Linux builds of rekordbox (if any) would size the pool differently (Windows ORT also
  uses `hardware_concurrency()/2`); not checked.
* The portable kernel (no NEON / AVX+FMA) is ~50× slower than the assembly kernels.
