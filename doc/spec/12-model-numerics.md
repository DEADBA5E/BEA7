# 12 — detect_beat model numerics: pure-Go TF 2.16.1 (internal/beat/beatnet)

Scope: `serving_default` of `models/detect_beat/model7` and `model8` (the call described in
01-input-and-model.md §3) evaluated in pure Go with the exact float32 arithmetic of TensorFlow
2.16.1 CPU on Apple Silicon macOS as rekordbox runs it (bundled C library, intra = inter =
`hardware_concurrency()`, soft placement; = pip `tensorflow==2.16.1` macOS arm64 wheel, bit for bit).
Implementation: `internal/beat/beatnet` (no cgo). The TF references were generated in v0 with pip TF
(`re/beatnet/tf_reference.py` in DEADBEA7-v0) and are pinned here as digests (§8).

Legend as elsewhere: **[V]** read from code (TF/Eigen/DUCC sources, the compiled wheel), **[E]**
confirmed against TF output, **[A]** assumption.

## 1. Graph as executed (post-grappler)

Input `x` = `fltp[0, :]`, `L = len(x)` samples, `T = L/441 + 1` frames. Every kernel runs with
flush-to-zero (`tsl::port::ScopedFlushDenormal`, AArch64 FPCR.FZ = 1) in the executor and every
pool thread **[V][E]**: subnormal inputs read as ±0 and tiny results become ±0 (`ftz.go`).

| step | op(s) | Go |
|---|---|---|
| per scale s = 0,1,2 (N = 1024, 2048, 4096) | Pad N/2 zeros each side, frame (hop 441), multiply by the constant-folded periodic Hann window | `spectrum` (`hann_windows.bin` = TF's folded constants) |
| | RFFT (DUCC0 `pocketfft_r<float>`) | `fft.go`, §3 |
| | ComplexAbs = Apple `hypotf`, Nyquist bin dropped | `fp.Hypotf` |
| | Squeeze; filterbank Tensordot → MatMul [T, N/2]·[N/2, bands], bands = 21, 45, 91 | §4 |
| | `Mul 1.0`, `Add 1`, `Log` (one cwise op over T·bands), `Mul(1/ln 10)` (grappler's truediv→reciprocal) | `cwise(plogf, slogf)` |
| | spec diff, lag 1 (lag 2 for N = 4096); the first `lag` rows subtract a `Fill(inf)` row; result clipped to [0, ∞) (`d < 0 \|\| d == +Inf → 0`) | `features` |
| | concat [spec, diff] per scale → `output_1`, T × 314 | `Trace.Feat` |
| 3 × Bidirectional peephole LSTM, 25 units/direction | per step: `x_t·W` (MatMul, 1 row), `h·U`, AddV2, BiasAdd; i = σ(z_i + p_i∘c), f = σ(z_f + p_f∘c), g = tanh(z_g), c' = f∘c + i∘g, o = σ(z_o + p_o∘c'), h = o∘tanh(c'); backward direction via ReverseV2 in/out | `bilstm`, `gemvColMajor` |
| Dense 50 → 3 | `_FusedMatMul` with BiasAdd output kernel | §4 |
| Softmax | `SoftmaxEigenImpl`; Mean over the 1-element stack; Slice columns 1..2 → `output_2` | `softmax`, §5 |

**1-frame inputs fail in TF** (L < 441, including L = 0): the Squeeze after ComplexAbs drops the
frame axis and `tf_spec_diff`'s `strided_slice` is out of bounds ("slice index 1 of dimension 0
out of bounds") **[E]**. `beatnet.Run` returns `ErrTooShort` for them; the matrix-vector
(`evalGemv`) contraction path is therefore never reached by the filterbanks or the Dense layer and
is not modelled.

## 2. Element-wise math (`eigen.go`)

A vectorised Eigen `TensorExecutor` evaluates elements `[0, n − n%4)` with the `Packet4f` functor
and the last `n%4` with the scalar functor (the thread-pool block sizes are multiples of the packet
size, so only the global tail is scalar) **[V][E]**:

| op | packet (NEON) | scalar tail |
|---|---|---|
| Log | `plog_float`, fused pmadd | Apple `logf` (`fp.LogfFTZ`) |
| Exp | `pexp_float`, fused | Apple `expf` (`fp.ExpfFTZ`) |
| Sigmoid | generic `scalar_logistic_op`: e = exp(x); e == inf ? 1 : e/(1+e) | same with Apple `expf` |
| Tanh | `generic_fast_tanh_float`, fused | same, unfused pmadd, `std::min/max` |
| reciprocal (softmax) | FRECPE + 2 × FRECPS Newton steps (`precip`) | `1/x` |

Apple libm `logf`/`expf`/`hypotf` are not correctly rounded; `internal/fp` transcribes them
(exception table for `logf`) and the exhaustive tests prove equality on all 2^32 inputs on macOS
and pin a digest that every other platform re-checks. The packet functions are proven against TF
on all 2^32 inputs (`TestPacketMath/exhaustive`, digests of TF's outputs).

## 3. RFFT (`fft.go`)

Port of DUCC0 `pocketfft_r<float>` (TF 2.16's CPU RFFT, ducc commit 3d28aadf) as compiled into
the macOS arm64 wheel (clang -O2 `-ffp-contract=fast`); factorisation 4s with a single 2 moved to
the front, twiddles from DUCC's `UnityRoots<float>` (`ducc_roots.bin`, the float roots the library
computes). Fusions read from the compiled code **[V]**:

* `MULPM` (a = c·e + d·f, b = c·f − d·e) → `a = fma(c, e, round(d·f))`, `b = fma(c, f, −round(d·e))`;
* radf4 "ido even" block: `hsqt2·(x ± y)` fused into both PM adds that consume it;
* everything else rounds separately.

## 4. MatMul as Eigen contraction (`gebp.go`)

The filterbank MatMul ([T, N/2]·[N/2, bands]) goes through `LaunchBatchMatMul<CPU>` →
`ParallelMatMulKernel` (small_dim > 1, batch 1) → `Tensor::contract` on the intra-op
`ThreadPoolDevice`; the Dense layer is `_FusedMatMul` → the same contraction with the BiasAdd
output kernel **[V]**. In Eigen's ColMajor view: m = bands (or 3), n = T, k = N/2 (or 50).

`TensorContractionEvaluator<ThreadPoolDevice>::evalProductImpl` **[V]** (`planContraction`):

1. `shard_by_col = shardByCol(m, n, 2)`, blocking `(bk, bm, bn)` from
   `evaluateProductBlockingSizesHeuristic<float,float,1>` with **generic** gebp traits (mr = 12,
   nr = 4: the ODR-merged inline copy TF links) and Eigen's default caches (L1 16 KiB, L2 = L3 =
   512 KiB: non-x86 cannot query them; the single-thread path's `actual_l2` = 1.5 MiB).
2. `num_threads = TensorCostModel::numThreads(n·m, contractionCost(...), device threads)` with
   clang's contraction of `totalCost` into FMAs; `num_threads_by_k = numThreadsInnerDim(m, n, k)`.
3. If `shardByInnerDim(...)`: **EvalShardedByInnerDimContext** with `num_threads_by_k`:
   `block_size = min(k, max(48, roundup8(ceil(k / tk))))`, blocks `[b·bs, …)`; each block is an
   `evalGemmPartial` (zeroed buffer, blocking `TensorContractionBlocking<ShardByCol>(k_slice, m, n,
   num_blocks)`, kc-chunks from the block start, every chunk's micro-kernel sum added to the
   buffer). Aggregation over the ColMajor m×n buffers: l0 ranges of 4 blocks; a full range is
   `addAllToBuffer` = `(d + s0) + (s1 + s2)` on the packet part `[0, mn − mn%4)` and
   `d + ((s0 + s1) + s2)` on the scalar tail; a short last range adds one by one; then
   `aggregateL0Blocks` folds ranges 1.. into range 0 three at a time (`addAllToBuffer`) and then one
   at a time; the output kernel (bias) last. Taken for short inputs (e.g. T ≤ ~100 frames).
4. Otherwise one GEBP over the whole k with the blocking for `num_threads` (re-derived with
   `shardByCol(m, n, t)`; t = 1 → sequential heuristic). The parallel schedule changes nothing but
   the blocking.

GEBP element (i, j) (`gebpElem`): k in chunks of bk from the start; per chunk the NEON nr = 8
micro-kernel's accumulation order depends on where i falls in its mc-row block and j in its
nc-column block (`gebpPath`): rows of the 3/2-packet panels — sequential fused; the 1-packet and
half-packet rows — sequential fused, except in the 1pX4 column tail where even/odd k go to two
accumulators (C, D) over the 8-peeled depth; single rows — unfused sequential, except in the X4
column tail: 4 fused accumulators by k%4, `(c0+c1)+(c2+c3)`, rest fused. Zero weights are skipped
(exact for finite data; non-finite magnitudes switch to the dense rows so Inf·0 = NaN appears).

LSTM projections (`x_t·W`, `h·U`, one row) are `general_matrix_vector_product<ColMajor>` over Wᵀ:
column blocks of 16 when k ≥ 128 (lhsStride·4 = 400 < 32000), else one block; per output a fused
chain from 0 over the block, then `res += chain`. 100 outputs = whole packets, so the column split
of `SingleBatchParallelMatMulKernel` (multiples of 32) changes nothing **[V][E]**.

## 5. Softmax

`exp(logits − rowmax)` is evaluated by the tiled executor in blocks of 1317 rows (target block size
1/taskSize = 3951 coefficients for this expression's cost; independent of the thread count); each
block's last `size % 4` coefficients take the scalar exp. Row sums sequential from class 0; the
inverse is a cwise op over T (packet `precip`, scalar `1/x`), then multiply **[V][E]**.

## 6. Thread count

Only §4's planning depends on the TF thread count (`Model.Threads`): blocking, and the choice and
shape of inner-dimension sharding. Go's own parallelism (`GOMAXPROCS`) never changes a result: work
is split by frames/rows and every value is computed in its TF order.

* TF's intra-op pool is process-wide: the first Session's `intra_op_parallelism_threads` wins, so
  references for different thread counts must come from separate processes **[E]**.
* 60 s windows (T = 6001; also 6000, 4396, 3001, 2001 frames): **1 thread differs from all
  multi-thread counts; every count in 2..48 has the same contraction plan** (sufficient for equal
  output). Measured with pip TF on 3 Wired windows **[E]**: intra = inter ∈ {2, 8, 12, 48, 64}
  reproduce the app's activations, {1, 49} do not (64 differs in plan but happens to agree there).
  Go reproduces TF for all of {1, 2, 8, 12, 48, 49, 64}.
* Shorter inputs split more finely (plan classes for model8/model7 shapes, threads 1..128):
  T = 1361: 1 | 2–10 | 11 | … | 69–128;  T = 301: 1 | 2 | … | 11–12 | 13–15 | 16–128;
  T = 101: 1 | 2 | 3 | 4 | 5 | 6–7 | … | 16–128;  T = 2: 1–3 | 4–5 | 6–7 | 8–128.
* model7 variable-tempo chunks: the 60 s chunks are in the 2..48 class, but **tail chunks
  (~3200–3600 frames) differ between 12 and 32 threads** (5 of 72 Wired chunks: 2 = 12 ≠ 32), i.e.
  the app's hendou result depends on the user's core count. The Go model takes the count as
  `Model.Threads`; `DefaultThreads` = 12 = the reference Mac's `hardware_concurrency`, which
  produced the Wired activations.

## 7. Portability

All arithmetic is float32 with explicit rounding (`addz`, `mulz`, `fmaz` = `fp.FMA32` under FZ,
…); no implicit fusion (`internal/fp` `TestNoImplicitFusion` scans linux/arm64 and linux/amd64 v3
codegen of the whole module, 14-fp.md §1) and no standard-library transcendental (`god vet`'s
`fpmath`). Result: identical bits on every GOARCH.

## 8. Verification

### 8.1 v0 (2026-11-29)

References: rekordbox's own activations (the v0 stage dumps' `acts.f32`, 16 tracks) and pip TF
2.16.1 (`stages`: per-stage digests from the post-grappler partition graph, asserted equal to the
signature output; `synth`; `chunks`). Thread count 12 unless stated.

| test | macOS arm64 (M-series, 12 cores) | Linux amd64, GOAMD64=v1 | v3 | Linux arm64 (VM, 4 vCPU) |
|---|---|---|---|---|
| model8 vs app acts | 16/16 | 16/16 | 16/16 | 16/16 |
| model8 stages vs TF: rfft, abs, fb, spec (×3), feat, bi0–2, dense, softmax, out | 16/16 each | 16/16 each | 16/16 each | 16/16 each |
| model7 stages vs TF (full window + 1938311-sample prefix) | 32/32 each | 32/32 each | 32/32 each | 32/32 each |
| synthetic inputs vs TF (24 inputs × 2 models) at 1, 2, 4, 12, 32 threads | 48/48 each | 48/48 each | 48/48 each | 48/48 each |
| model7 hendou chunks of 16 whole tracks (72) vs TF at 1, 2, 12, 32 threads | 72/72 each | 72/72 each | 72/72 each | 72/72 each |
| scalar tail vs TF (84012 samples × 4 ops) | 0 mismatches | 0 | 0 | 0 |
| packet math (2^32 × 4 ops vs TF digests) | pass | pass | pass | pass |
| MP3 → PQTZ end to end vs ANLZ | 16/16 | 16/16 | 16/16 | n/a |

v0's synthetic inputs: uniform noise of 1, 440, 441, 442, 4410, 44100, 132317, 600123, 1323000,
1938311, 2645999, 2646000, 2646001 samples (non-multiples of the hop, 1–2 frame inputs: TF errors
on 1, 440 and so must Go); 60 s and 7 s silence; 60 s clipped square wave with dropouts; full-scale
clipped Gaussian noise; 120 bpm clicks; 45 s sweep; ±1e-30, ±1e-38 (subnormal after windowing)
and ±1e-42 (subnormal input, flushed) noise; ±1e3 noise; int16-quantised noise.

Speed (model only): macOS 0.44 s per 60 s window (model7 chunks 0.5 s per 6000 frames); Linux
amd64 (12 threads, AVX2) 0.83–0.89 s; arm64 VM (4 vCPU) 1.73 s.

### 8.2 This repository (`internal/beat/beatnet` tests)

The TF and rekordbox references above are pinned as SHA-256 digests; the inputs that cannot be
committed come from the v0 stage dumps (`$RB_STAGES`, each input checked against its recorded digest)
until `internal/audio` decodes the Wired files directly.

* Short tier (no weights): `TestKernels` pins RFFT outputs, every element-wise function on a stride
  of 65,536 inputs over all float32 patterns, the FZ helpers, `planContraction` for 100 shapes at
  1, 2, 4, 12, 32 threads, sparse contractions and the LSTM gemv against digests recorded from v0;
  `TestScalarMath/tf` replays the 84012 TF scalar-tail samples per op (`testdata/tf_scalar_*.bin`).
* Short tier (weights, skipped without assets): `TestModel` runs both models on 442–44100-sample
  inputs at 1, 2 and 12 threads, and checks the 440-sample input fails like TF.
* Slow tier: `TestSynth` (19 Go-generated signals: noise of 441 to 2646001 samples, silence,
  clicks, sweep, clipped square, ±1e-38 noise, subnormal input, ±1e3 noise, int16-quantised noise;
  both models; all at 1 and 12 threads, 7 also at 2, 4, 32) against digests recorded from v0;
  `TestWired/model8` against rekordbox's activations; `TestWired/stages` against the TF stage
  digests of model8 and model7; `TestWired/chunks` against the TF digests of the 72 model7 hendou
  chunks at 1, 2, 12, 32 threads; `TestPacketMath/exhaustive` (`RB_EXHAUSTIVE=1`) against TF's
  2^32-input digests.

v0's synthetic TF test read 24 Python-generated inputs (98 MB) and is not ported; v0's own results
on Go-generated inputs stand in for it, since v0 equals TF on the classes above.

## 9. Open issues

* Provenance of embedded data: `data/hann_windows.bin` holds TF's constant-folded periodic Hann
  windows and `data/ducc_roots.bin` DUCC0's `UnityRoots<float>` for N = 1024, 2048, 4096 (both TF's
  computed values, no rekordbox data); `testdata/tf_scalar_*.bin` are TF outputs on 3-element tensors.
  Their generators (v0 `re/beatnet/roots.cc`, `tf_cwise_digest.py`, `tf_scalar_samples.py`) were never
  committed; the data are pinned and verified but cannot be regenerated.
* Threads: hendou results genuinely depend on the analysing machine's core count (§6); the default (12)
  reproduces the reference Mac only.
* Not modelled (unreachable from these models): matrix-vector contractions (`evalGemv`, n = 1),
  non-power-of-two FFT sizes.
