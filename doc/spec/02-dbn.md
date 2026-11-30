# 02 — DBN / HMM downbeat tracker (C++ madmom port)

Scope: `madmom::downbeat_tracking` and helpers in rekordbox 7.2.14 (arm64, unstripped). Everything below
comes from static analysis (r2/r2ghidra). Implementation: `internal/beat/dbn`; the static tables are read
from the app by `internal/assets` (01-input-and-model.md §8). v0 also had a Python reference
(`rbbeat/dbn.py`), against which the self-check in §8 was run; it is not ported.

Upstream reference: madmom git master (`features/downbeats.py`
`DBNDownBeatTrackingProcessor`, `features/beats_hmm.py`, `features/beats.py:threshold_activations`,
`ml/hmm.pyx`).

## 1. Call site and parameters (confidence: high)

`madmom::analyze(juce::String, juce::String, float*, float*, int, long long, bool)` @ `0x10232a1a0` calls
`downbeat_tracking` at four sites: `0x10232a754`, `0x10232af6c`, `0x10232b504`, `0x10232bc5c`. All four use
the same literal arguments (e.g. `0x10232a6fc..0x10232a750`):

| param | value | how it is set |
|---|---|---|
| `beats_per_bar` | `std::vector<int>{4}` (one element) | `mov w9,4; str w9,[x8],4` |
| `min_bpm` (d0) | `70.0` | `0x4051800000000000` |
| `max_bpm` (d1) | `180.0` | `0x4066800000000000` |
| `num_tempi` (w2) | `60` | `mov w2,0x3c` |
| `transition_lambda` (w3) | `100` (int) | `mov w3,0x64` |
| `observation_lambda` (w4) | `16` (int) | `mov w4,0x10` |
| `threshold` (s2) | `0.05f` = `0x3d4ccccd` (float32) | `movk w8,0x3d4c` |
| `correct` (w5) | `true` | `mov w5,1` |
| `fps` (d3) | `100.0` | `0x4059000000000000` |

These are madmom's `DBNDownBeatTrackingProcessor` defaults, except `beats_per_bar=[4]` (upstream examples
use `[3,4]`) and `min_bpm/max_bpm = 70/180` (upstream 55/215).

**The user "BPM Range" setting does not reach the DBN.** Every argument is an immediate constant. Also, the
transition model is a static table built for exactly 4 beats/bar, 70–180 BPM, λ=100 (§3), so passing other
values would not work anyway. If the BPM Range setting does anything, it happens downstream (legacy
refinement or BPM post-processing).

Only one HMM is built (vector size 1, element stride `0x1b8`). The multi-HMM loop and the "best HMM"
selection still exist (`0x10232337c`, `0x102323500`; argmax over `double` log-probabilities at `0x10232370c`,
first maximum wins), but with one element they do nothing.

Caller note (outside this scope; confidence medium): the four call sites are different paths in
`analyze`. When its last `bool` is set, the audio is split into 60 s chunks (`sr*60`; a remainder shorter
than 30 s is merged by halving the last two chunks), and model + `downbeat_tracking` run once per chunk.
The per-chunk results are then stitched together (see the `ABS(...) <= ABS(...)` logic near
`analyze_10232a1a0.c:1213`). Whoever owns `analyze` should confirm this.

## 2. State space (confidence: high)

`downbeat_tracking`: `min_interval = (fps*60) / max_bpm`, `max_interval = (fps*60) / min_bpm`, both
double (`fmul d9,d1,d0` @ `0x102323278`, then `nc::operator/(scalar, NdArray)`). That gives 33.333… and 85.714….

`BeatStateSpace(double min_iv, double max_iv, int num)` @ `0x10232ee8c` is the same as upstream:
- `intervals = arange(round(min_iv), round(max_iv)+1)`. `nc::round` uses `frinti`, i.e. round half to even
  like `np.round` (`NdArray<double>::round` @ `0x102330c90`). Result: **33..86, 54 intervals**.
- The log-spacing branch runs only if `num < len(intervals)`. Here 60 ≥ 54, so it is **not taken**: tempo
  states are linear. (If it were taken, the app uses `exp2(nc::linspace(log2 a, log2 b, n, true))`, and
  NumCpp's linspace computes `fma(delta*i, 1/div, start)`, see `0x1008c0f28`. That can differ from
  `np.logspace` by 1 ulp before rounding.)
- `state_positions = linspace(0,1,i,endpoint=False)`. NumCpp: `fma((1-0)*i, 1.0/i, 0.0)`, which is exactly
  `np.arange(i)*(1/i)`, the same as numpy. Stored as double. `state_intervals` and first/last states are as
  upstream.

`BarStateSpace(int nb, double, double, int)` @ `0x10232e384` is the same as upstream:
`positions = hstack(bss.positions + b)` with double `+ (double)b`. The first/last states are stored as
`vector<vector<uint>>`. **num_states = 4 × 3213 = 12852.** No off-by-one relative to madmom.

## 3. Transition model: static tables (confidence: high)

`BarTransitionModel(BarStateSpace const&, int λ)` @ `0x10233295c` computes the madmom model in full:
- `setdiff1d(arange(N), first_states)`, `prev = states - 1`.
- `exponential_transition(from, to, λ, threshold = 0x3cb0000000000000 = 2^-52 = np.spacing(1), norm=true)`
  @ `0x1023209d0` (call @ `0x102332e9c`).
- `nonzero`, column-stack, then `TransitionModel::make_sparse` @ `0x102333ee4`.

**`make_sparse` ignores the computed arrays.** It runs `nc::bincount<int>` and `nc::allclose<int>`
(`0x102333f88`, `0x102334040`, with the probabilities cast to int), never looks at the result, and then
returns `memcpy` copies of three static tables (`0x1023340b8`, `0x1023340e4`, `0x102334118`):

| symbol | addr | bytes | dtype | shape (NdArray) | meaning |
|---|---|---|---|---|---|
| `madmom::param_states` | `0x103851c9c` | 0x13910 | uint32 | (1, 20036) | CSR column = previous state |
| `madmom::param_pointers` | `0x1038655ac` | 0xc8d4 | uint32 | (1, 12853) | CSR row pointers (num_states+1) |
| `madmom::param_probabilities` | `0x103871e80` | 0x27220 | float64 | (1, 20036) | linear probabilities |

The shape constants are at `0x103851c40/50` (`{1, 0x4e44, 0x4e44}`, `{1, 0x3235, 0x3235}`). The tables
are used **every time, for any parameters**. The CSR rows have sorted column indices (scipy canonical order).

Verified: the tables are **bit-identical** to madmom/numpy
`BarTransitionModel(BarStateSpace(4, 6000/180, 6000/70, 60), 100)` (states, pointers and all 20036 doubles;
checked in v0 against madmom/numpy). The table is therefore a dump from Python madmom.
`num_tempi` ∈ {54, 60, None} all give the same result. As a consequence:
- The app's numerics here equal numpy's (pairwise `np.sum` and numpy `exp`). NumCpp's own
  `exponential_transition` (sequential sum) is dead code.
- `internal/beat/dbn` uses the app's tables as they are (`assets.Tables`, SHA-256 pinned by
  `assets.TablesDigest`), so it shares the app's behaviour, including the same table for any bar length.
  The double log of the 20036 probabilities and of `1/N` is `fp.LogFixed` plus `log_exceptions.go`, the 21
  inputs where it differs from Apple libm `log`; the darwin test `TestFixedLogs/apple` proves equality on
  every one, and `TestTracker/tables` pins the digest of the resulting log tables on every platform.
- Latent app bug: a `beats_per_bar` or BPM range different from 4 / 70–180 would mix an N-state
  observation model with the 12852-state table, which means out-of-bounds reads. It is not reachable
  because the arguments are constants.

`HiddenMarkovModel(tm, om, initial)` @ `0x10233e848`: the initial distribution is empty, so the ctor
builds `ones(N) * (1.0/N)` with `N = pointers.size - 1 = 12852` (`fdiv` @ `0x10233ea1c` followed by
multiplies). That equals numpy's `1/N`. The sum check (`allclose<double>` @ `0x10233ec24`) is ignored.

## 4. Observation model (confidence: high)

ctor @ `0x102338b64`, the same as upstream:
`border = 1.0/λ` (double, `fdiv d8` @ `0x102338c78`, = 0.0625 exactly);
`ptr[fmod(pos,1.0) < border] = 1; ptr[pos < border] = 2`; uint32. Verified equal to madmom's
`om.pointers` for this state space.

`log_densities(NdArray<float>)` @ `0x102339470` produces a **float32** (N,3) array:
- `s = sum(obs, axis=1)` in float32 (2 terms).
- col0 = `logf( (1.0f - s) * (1.0f / ((float)λ - 1.0f)) )`: a **reciprocal multiply** (`fdiv s0,s1,s0` @
  `0x1023395a8`, `fmul` @ `0x1023395b0`; vectorised at `0x102339568..`). Upstream divides, `(1-s)/15`, also
  in float32 because of numpy<2 scalar casting. In the self-check about 7% of col0 values differ by 1 float32
  ulp.
- col1 = `logf(obs[:,0])` (beat), col2 = `logf(obs[:,1])` (downbeat). `nc::log<float>` calls
  `sym.imp.logf` (`0x102339d5c`). On macOS arm64, numpy's float32 `np.log` gave the same bits as libSystem
  `logf` for all 38k test values. libSystem `logf` is *not* correctly rounded (it differs from
  `f32(log(f64))` on about 0.003%); `fp.Logf` transcribes it (14-fp.md).

## 5. Viterbi (confidence: high)

`HiddenMarkovModel<...>::viterbi(NdArray<float>)` @ `0x1023257d8`:
- `log_tp = nc::log<double>(probabilities)` (libm `log`; on macOS it equals numpy's `np.log`).
- `prev = log(initial)`.
- Back-pointers are a uint32 (frames × N) array from `operator new`, uninitialised, like `np.empty` in madmom.
- Per frame, per state: `cur = -inf`; `d = (double)dens_f32[frame, om_ptr[state]]` (`fcvt d0,s0` @
  `0x1023259a4`); for each pointer `p` in `[ptr[s], ptr[s+1])`:
  `cand = (prev[tm_states[p]] + d) + log_tp[p]` (`fadd d2,d2,d0; fadd d2,d2,d3` @ `0x1023259dc/e0`).
  **The addition order differs from madmom**, which does `(prev + tp) + density`. The update is
  `if (cand > cur)` (`fcmp; b.le` @ `0x1023259e4`): strict, so the **first** maximum in CSR order (lowest
  previous-state index) wins, and NaN never wins. Same tie-breaking as madmom.
- The last frame uses `NdArray<double>::argmax` (`fcmp; csel lt`, i.e. first maximum; `0x10233c224`). The
  log-probability is `cur[best]`.
- Backtracking is identical to madmom (`0x102325ba4` loop).
- **There is no `-inf` check.** madmom returns an empty path when the best log-probability is -inf. The app
  backtracks anyway, through uninitialised pointers.
- `std::chrono::system_clock::now()` is called twice (`0x102325904/14`) and the result is never used.

## 6. downbeat_tracking post-processing (confidence: high)

`0x102322f80`:
1. If `threshold != 0.0f` (`fcmp s8,0.0` @ `0x102323454`), call `threshold_activations<float>` @
   `0x102325114`: `idx = nonzero(acts >= 0.05f).rows`; `if idx.any()` gives `first = max(0, min)`,
   `last = min(N, max+1)` and a slice. Otherwise it returns **`zeros_like(acts)`** with `first = 0`
   (upstream returns an empty slice). Either way the next step yields no beats. The comparison is in
   float32, as in numpy.
2. `if !acts.any()` → empty output (`0x1023234ac`).
3. Viterbi, best HMM, then `beat_numbers = (int)state_positions[path] + 1` (truncation).
4. `correct = true` branch (as in madmom master): `beat_range = om_ptr[path] >= 1`; return empty if there is
   none; `idx = nonzero(diff(beat_range.astype(int))) + 1`. **App-only:** if `idx` is empty, return empty
   (madmom would still emit one beat when the whole path is in a beat range). Prepend 0 / append N as
   upstream; `if idx.any()`, then for each `(left, right)` in `idx.reshape(-1,2)`:
   `peak = argmax(acts[left:right, :] flattened) / 2 + left` (`NdArray<float>::argmax` @ `0x102323d08`, first
   maximum; `lsr w10,w10,1` @ `0x102323d9c`).
5. `time = (double)(beat + first) * (1.0 / fps)`: **a reciprocal multiply** (`fdiv` @ `0x1023243d0`, `fmul` @
   `0x1023243d8`, vectorised at `0x10232438c`). Upstream divides by fps. Number column =
   `(double)beat_numbers[beat]`.
6. `row_stack` → transpose → **`astype<float>`**. The output is an `NdArray<float>` of shape (K, 2), i.e.
   **float32** seconds (madmom returns float64).

The non-`correct` branch (not used) is `nonzero(diff(beat_numbers)) + 1`, as upstream.

## 7. Deviations from upstream madmom (summary)

| # | item | app | madmom | effect |
|---|---|---|---|---|
| 1 | params | `[4]`, 70–180 BPM, all hard-coded | `[3,4]`, 55–215 typical | different tempo range; no 3/4 |
| 2 | transition model | static table (bit-equal to madmom 4/70/180/λ100) | computed | none for these params; bug for others |
| 3 | log density col0 | `(1-s)*(1f/15f)` f32 | `(1-s)/15` f32 | ~7% of values ±1 ulp (f32) |
| 4 | Viterbi sum order | `(prev+dens)+logtp` | `(prev+logtp)+dens` | log-prob differs ~1e-3 at the end; path identical on test tracks |
| 5 | -inf path | no check | empty result | only for degenerate input |
| 6 | threshold, no hit | zeros_like | empty slice | none (both give no beats) |
| 7 | correct, empty diff | early return, empty | may emit one beat | degenerate only |
| 8 | times | `x*(1/fps)`, cast to **float32** | `x/fps` float64 | <1e-5 s; consumers must use the float32 values |
| 9 | uninitialised bt pointers / NaN | as madmom | | none |

Float precision at each step: activations f32 → threshold compare f32 → log densities **f32** → Viterbi
accumulation **f64** (density widened per state) → log-probability f64 → positions f64 → beat numbers
int32 → times f64 → output f32.

The many reciprocal multiplies (fps, λ-1, `round`'s `/factor`, the HMM init) suggest NumCpp/madmom was
compiled with `-ffast-math`/`-freciprocal-math`. No FMA contraction was seen in the hot paths that matter.

## 8. Self-check (v0's Python reference vs stock madmom)

Run in v0 with its Python reference; activations from model7/model8. Upstream comparison uses
`DBNDownBeatTrackingProcessor(beats_per_bar=[4], min_bpm=70, max_bpm=180, fps=100)`.

| track | frames | upstream-compatible mode vs madmom | app mode vs madmom |
|---|---|---|---|
| Demo Track 1, model7 | 17244 | om pointers, log densities, Viterbi path **and log-prob bit-identical** | 3625/49770 density values differ; path identical; Δlogp = +8.2e-4; same 354 beats, numbers, frames |
| Demo Track 1, model8 | 17244 | identical | path identical; Δlogp = +8.0e-4; 355 beats identical |
| Demo Track 2, model7 | 12806 | identical | path identical; Δlogp = +6.0e-4; 255 beats identical |

Stock madmom with defaults (`[3,4]`, 55–215) gave the same beats on these tracks (they are 4/4 at
120/128 BPM). Differences would show up on tracks outside 70–180 BPM or in 3/4. App mode runs in about
2 s for 17k frames; the back-pointers are stored as uint16 (states < 65536).

Deviations 3 and 4 only change the decoded path on near-ties. That is rare but possible, and
`internal/beat/dbn` reproduces the app order exactly.

Go verification (`internal/beat/dbn`): `TestWired/track` decodes rekordbox's own activations of the 16
Wired tracks (60 s windows, model8) to the app's beats bit for bit (16/16, recorded digests in
`testdata/wired.json`; activations from the v0 stage dumps, `$RB_STAGES`), and `TestTracker/synthetic*`
replays 29 degenerate and short random activation sets (`testdata/cases.bin`). Speed: about 0.2 s per 6000
frames on an M-series Mac.

## 9. Open questions

- The chunked analyze path (60 s chunks): exactly how the per-chunk results are merged belongs to the
  analyze/JSON owner. It changes `first` and the output times per chunk.
- Whether `activations` given to `downbeat_tracking` is exactly the TF `output_2` tensor (column 0 = beat,
  column 1 = downbeat), or the mean of the model7/model8 outputs. This is decided in `analyze`; the shape
  set-up at `0x10232a6d8` wraps `Tensor::data()` directly in an NdArray. To confirm.
