# 03c — UnitBeatAdjust::analyze (BPM fine-tune + beat-position adjust)

rekordbox 7.2.14 macOS arm64, `BeatAnalyzer_2_0::UnitBeatAdjust`. Static analysis only.
Implementation: `engines/go/beat/focus/adjust.go` (`Adjust(u, bpm, &beats) float32`).
Envelope front-end (create / putSample / filters): `03b-uba-envelope.md`, `engines/go/beat/uba`.

Called from `Analyzer::analyzeFocus` (constant-BPM mode only) as
`uba(Analyzer+0x650).analyze(bpm = Analyzer+0x48, beats = Analyzer+0x70)`.

## 0. Call graph (from the disassembly; complete)

```
analyze                          @10113df14
 ├ bpmAdjust                     @10113dfd4   (.cold.1 @1034e14bc: catch bad_alloc → return)
 │  ├ vector<vector<int>>::reserve(this+0x58, 53)       (no semantic effect)
 │  ├ getPeakBpm                 @10113f004   (called 2..N times)
 │  │  ├ createBeatData          @10113f9b4   (×1632 per call)
 │  │  ├ manageWave              @10113fe3c   (×1632 per call)
 │  │  └ findpeaks_x             @10116cb88
 │  └ reflectBeatData            @10113f64c
 └ beatPositionAdjust            @10113e7b0   (tail call)
    ├ findBeatPositionForBeat    @101140168
    │  ├ findBeatPositionForBeatSubAll  @101140bd8 → findpeaks_x
    │  └ findBeatPositionForBeatSubEach @101141514 ×4 → findpeaks_x
    └ offsetBeatPosition         @1011402e0
```
`calcLowInteg`, `calcAllInteg`, `get_pdata_low` are **not reachable** from here. Only the
"high" envelope `f_70` is read. `nanosleep(0)` calls (every 4th candidate, once in
beatPositionAdjust) are yields with no effect.

## 1. Members used

| off | type | role here |
|---|---|---|
| 0x08 | int | total frames (full rate) — end limit for beat tables and offsetBeatPosition |
| 0x0c | int | sr4 = sr/4 (all internal positions are in sr/4 samples) |
| 0x18 | int | **global candidate counter**: index into `f_58` of the table just pushed. Set to 0 by `create` only |
| 0x1c | int | f1c = min(total/4, sr4·900): last valid envelope index |
| 0x20 | int | beat count; analyze sets it = `beats.size()`; reflect/offset update it |
| 0x28 | double | max of `f_30` — written by SubAll, read by SubEach |
| 0x30 | double[W] | scratch: manageWave accumulator; then all-beats window sum (beatPositionAdjust) |
| 0x38/40/48/50 | double[W] | window sums of beats with index i&3 = 1/2/3/0 |
| 0x58 | vector<vector<int>> | one beat table pushed per candidate (never cleared by create/release) |
| 0x70 | int16[f1c+1] | high-band envelope, clip(LP1000(|HP2000(x)|)) at sr4 |

`h = fcvtzs((double)sr4 · 0x3FA999999999999A(0.05))` (50 ms, sr4 samples), `W = 2h`
(44.1k: h=551, W=1102; 48k: h=600, W=1200).

**Units**: `BeatInfo.pos` = full-rate samples. Tables in `f_58`, envelopes, h, W, `shift` are
sr/4 samples. Conversions are `pos/4` (C truncating division) and `4·table[j]`.

## 2. analyze @10113df14

```
if !(bpm > 0) || beats.empty(): return
f_20 = n = beats.size()
len = n                  # w3 = mul(size/8, 0xaaaaaaab) @0x10113df4c, also stored to f_20
lim = sr4*900 (int32 mul)
if f_1c >= lim:      # track ≥ 15 min (cap hit); f_1c is only compared (w11 @0x10113df54)
   len = fcvtzs( ((double)bpm * 0x3F91111111111111 /*1/60*/) * fma(pos0, -0.25, (double)lim) / (double)sr4 )
                     # fmul, fmul, fdiv;  fma = fmadd (fused);  = #beats in the first 900 s
bpmAdjust(bpm, beats, len); beatPositionAdjust(beats)
```
`len` is the max number of beats manageWave looks at: **the Focus beat count** (for tracks
shorter than 15 min). Each candidate's table (§5) extends to the end of the track, so at a BPM
below the Focus BPM it has more than n entries; only the first n are scored.

**Bug fixed (2026-11):** this used to say `len = f_1c` (envelope length, i.e. unlimited), which
scores the extra table entries too. [V] runtime harness (`ba2h focus`, probes at getPeakBpm entry
0x10113f004 / exit 0x10113f530 and reflectBeatData 0x10113f64c) on collection tracks 92411257
and 70942706 with our PCM and ML beats: the app calls getPeakBpm with `len` = 354 resp. 96 (=
beats.size()); ours passed 1832648 / 841014 and picked another candidate (127.830 vs the app's
127.785, 76.022 vs 75.487: DB BPM 127.79 / 75.49). With `len = n` every getPeakBpm call (b0,
score, idx, flag) and reflectBeatData's (newBpm, idx) match the app and both tracks are
bit-exact. Wired is unaffected (16/16), as is the rest of the collection (1038/1038 non-M4A
tracks bit-exact); 8 of the perturbed recorded adjust cases (few-beat variants) change.

## 3. bpmAdjust @10113dfd4

Guards: `len < 1`, `bpm <= 0x3D4CCCCD (0.05f)`, `beats.empty()` → return.

`start(shift)`: first beat k (scan k=0.. while `pos_k+shift <= -4` and k+1 < n) →
`(pos_k + shift)/4` (C trunc). Stage 1 uses shift=0.

A **scan** (`S(b0, ±0.05)`): `do { st.score=0; getPeakBpm(b, 51, start, len, &st.bpm, &st.score, &st.idx, &st.flag); b += step; if (best < st.score) {sel=st.bpm; idx=st.idx}; best=fmaxnm(best, st.score) } while (st.flag)`.
`st.bpm`/`st.idx` are **not** reset between calls (only `st.score`); `sel,best,idx` start at 0.
`step` constants: +0x3FA999999999999A / −0xBFA999999999999A, plain `fadd`.

**Stage 1** (centre = bpm, float):
- `frac = bpm - floorf(bpm)` (float32).
- frac > 0.5: one scan upward from `b0 = (double)bpm + (-0.05)`.
- frac < 0.5: one scan downward from the same b0.
- frac == 0.5: up-scan from b0 (state A), then a down-scan with its own state B
  (`b = (double)bpm; do { b += -0.05; call(b) … }` — first call also at bpm−0.05);
  `if best_up < best_down: sel,idx = down's` else up's; `best = max`.
- **refine** (uses `last` = st.bpm after the final call of the (up) scan, NOT the selection):
  `r = frinta(last)`; if `last != r && last >= r*0x3FEFFBE76C8B4396 (0.9995) && last <= r*0x3FF0020C49BA5E35 (1.0005)`:
  `st.score=0; getPeakBpm(r + -0.05, …, st)`; `if !(best >= st.score): sel=st.bpm, idx=st.idx, best=st.score`.
- Result `(d8 = sel, w23 = idx, d11 = best)`.

**Stage 2** (half-beat-shifted grid):
- `shift = |d8| > 2^-52 ? fcvtzs((double)sr4*30.0/d8 + 0.5) : 0` — half a beat **in sr/4 samples**,
  but added to **full-rate** `pos` (so it is really 1/8 beat at full rate). Binary quirk, reproduced.
- `start2 = start(shift)`; same procedure as stage 1 with centre d8 (frac now in **double**:
  `d8 - floor(d8)`), first call at `d8 + (-0.05)`; separate state (sp+0x38/40/34/33), refine on
  its own `last`. Result `(d10, w27, d14)`.

**Decision**: `if best1 >= best2 * 0x3FEEB851EB851EB8 (0.96)`: `reflectBeatData(d8, bpm, beats, w23)`;
else: every `pos += shift` (int32), then `reflectBeatData(d10, bpm, beats, w27)`.

Hazard (binary): if getPeakBpm early-returns (e.g. `start >= f_1c`, first beat after 15 min)
the flag stays true → infinite loop in rekordbox. The implementation returns `ErrScanHang` after
100000 calls.

## 4. getPeakBpm @10113f004 (b0, w1=51, start, len, &bpm, &score, &idx, &flag)

Guards: `start < 0`, `b0 <= 0`, `w1 ∉ [1,51]`, `len < 1`, `f_1c <= start` → return (outs untouched).

`N = w1*32 = 1632`. `tmp` (fp−0x70) = 0 once per call.
```
for k in 0..N-1:
   b = fminnm(fmaxnm(fma(k, 0x3F10624DD2F1A9FC /*6.25e-05*/, b0), 70.0), 180.0)   # fmadd fused
   createBeatData(b, start)          # pushes table at index f_18
   manageWave(len, f_18, &tmp)       # tmp = score of this candidate
   bpms[k]=b; scores[k]=tmp
   if !(*score >= tmp): *score=tmp; *bpm=b; *idx=f_18
   f_18++
```
So one call scans **[b0, b0 + 0.1019375] BPM in 6.25e-5 steps**; successive calls move the window
by 0.05 (half overlap).

Then `findpeaks_x(N, scores) → locs(1-based), pks, prom` (width unused). `np` = index of the first
0 in `locs` (none ⇒ flag=1, skip).
```
flag = 1
if np >= 21 (unsigned):
   if any(prom[j] > *score * 0x3FB3333333333333 (0.075) for j in 10..np-11):
       flag = 0
       j* = first argmax of prom[0..np-1] (strict >, from 0.0); *bpm = bpms[locs[j*]-1]
       if count(pks[0..np-1] > *score*0.75) / (double)np > 0.5: flag = 1
r = frinta(b0 + 0.05)
if b0 <= r <= b0 + 0x3FB999999999999A (0.1): flag = 0          # integer BPM reached
if !(*bpm > 0x40518072B020C49C (70.007) && *bpm < 0x40667F6C8B439581 (179.982)): flag = 0
```
Notes: when a prominent peak stops the scan, `*bpm` = argmax-**prominence** BPM while `*idx`
(and `*score`) still belong to the argmax-**score** candidate; reflectBeatData later combines them.
`flag=1` means "keep scanning".

## 5. createBeatData @10113f9b4 (bpm, start)

Guards: `bpm <= 0`, `start < 0`, `f_1c <= start`, `f_20 < 1` → return (no push).
```
period = ((double)sr4 * 60.0) / bpm               # fmul, fdiv
lim    = floor((double)f_08 * 0.25)               # frintm
for k in 0..f_20-1:  d12 = fma(period, k, start)  # fmadd; if d12 < lim: push fcvtzs(d12 + 0.5)
d9 = d12_last + period; while d9 < lim: push fcvtzs(d9+0.5); d9 += period     # plain fadd chain
f_58.push_back(table)
```
(k loop keeps iterating after d12 ≥ lim; the extension starts from k = f_20−1 regardless.)
The extension is a sequential `fadd` chain. Memory: the implementation stores each table's
createBeatData parameters per object and regenerates the table on demand (deterministic) instead of
keeping 1632 tables per getPeakBpm call.

## 6. manageWave @10113fe3c (len, idx, double& out)

Guards: `len < 1`, `idx < 0`, `f_58.size() <= idx` → return (out untouched).
```
g = f_58[idx]; m = min(g.size(), len)
if h >= 1: f_30[0:max(W,1)] = 0
for i in 1..m-2: s = g[i]-h; e = g[i]+h
    valid iff s >= 0 && e-s > 0 && f_1c >= e && 1 <= e-s <= W && e-s <= f_1c
    f_30[j] += (double)f_70[s+j]  for j < W
if h >= 1: out = fmaxnm-reduce(f_30[0:W], init 0)
```
All values are integers < 2^53 → summation order irrelevant.

## 7. findpeaks_x @10116cb88 (N, y, locs, pks, prom, width) — MATLAB-findpeaks port

Outputs are written into the first N slots (caller vectors ≥ N) after zero-filling.
- Peaks: state machine over `d_i = y[i]-y[i+1]`, i=0..N-2: `d<0` (or NaN) → state 1 (rising);
  else state 2 (d>0) / 0 (d==0); record a peak at i when the previous state was 1
  (plateaus → first sample). `loc = i+1` (1-based), `pk = y[i]`.
- Prominence (q = loc−1): `lg` = nearest j<q with y[j] > pk, `rg` = nearest r>q with y[r] > pk.
  `leftMin = min(y[(lg≥0?lg:0) .. q+1])` (**includes y[q+1]**),
  `rightMin = min(y[q .. (rg≥0 ? min(rg+1, N-1) : N-1)])` (**one past the higher sample**),
  `prom = pk − fmaxnm(leftMin, rightMin)`.
- Width (computed, never read by any caller): ref `h = fma(prom, -0.5, pk)`; linear-interpolated
  crossings, `width = ((w20-1) - (fl + w21)) + fr` (see code).

## 8. reflectBeatData @10113f64c (newBpm double, float& bpm, beats, idx)

Guards: `newBpm <= 0`, `idx < 0`, `f_58.size() <= idx`, `bpm <= 0`, empty → return.
**No-op if `fcvtzs(newBpm*1000.0) == fcvtzs((double)bpm*1000.0)`** (BPM unchanged at 0.001,
truncated) — positions are then left as they were (incl. a stage-2 `+shift`).
```
g = f_58[idx]; M = g.size()
while f_20 > M: beats.pop_back(); f_20--
while f_20 < M: beats.push_back(copy of beats[f_20-1]); new.numBar = (nb==4 ? 1 : nb+1); new.b14 = 0; f_20++
mx = max numBar over beats[0..M-1] (from beats[0])
w10 = numBar(beat nearest to 4*g[0], |pos-4g0|, ties → earliest) - 1
ivl = (float)(60000.0 / newBpm)
beats[j].pos = 4*g[j]; .interval = ivl; .numBar = ((w10 + j) % mx) + 1      (C %)
bpm = (float)newBpm
```
i4 / i10 untouched (copied for new beats).

## 9. beatPositionAdjust @10113e7b0

```
zero f_30, f_38, f_40, f_48, f_50 [0:max(W,1)]   (if h >= 1)
for i in 1..n-2: c = pos_i/4 (C trunc); window [c-h, c+h) valid as in manageWave
   f_30 += f_70[c-h : c+h];   buf[i&3] += same   where 0→f_50, 1→f_38, 2→f_40, 3→f_48
   (jump table @1037e5dd1 = {00,0f,1e,2d})
findBeatPositionForBeat(W, &d, &idx)             (d=0, idx=0 initially)
offsetBeatPosition(h, idx, beats)
```
`idx` is the onset index inside the 2h window; the grid is moved by `(idx − h)·4` full-rate samples.

## 10. findBeatPositionForBeat @101140168 (W, &d, &i)

Guard `W < 1 || W > 2h`. `SubAll(W, d, i)`; then `SubEach(f_38)`, `(f_40)`, `(f_48)`, `(f_50)`
each with own (d,i,flag) = (0,0,false). `w8 = max(0, i_k for flag_k == false)`.
`if i <= w8 - 35: i = w8`.

## 11. SubAll @101140bd8 (W, &d, &i) — operates on f_30

Guard `W < 34 || W > 2h`. `M = W-32`.
- `sm[t] = ((…(f30[t]+f30[t+1])+…)+f30[t+31]) * 0.03125` (sequential), `maxSm`, `am` = first argmax (from 0).
- `D[t] = sm[t+1]-sm[t]` (t < W-33), `thrD = 0.25*max(0, max D)`.
- findpeaks_x(M, sm). If ≥1 peak: `k` = first peak with `pk > 0.65*maxPk && prom > 0.25*maxProm`;
  `w8 = loc_k`; `w9` = loc of the **earliest** j<k with `pk > 0.25*maxPk && prom > 0.25*maxProm` (else 0).
  No qualifying peak → w8 = w9 = 0.
- `amin` = first argmin of sm[0..am-1] (0 if am ≤ 1).
- `d = i = 0`; scan t = w9 .. w8-1: pass iff `D[t] > thrD && sm[t] > 0.4*maxSm && t > amin`;
  on the 8th consecutive pass: `i = t+8, d = f30[t+8]`, stop.
- `f_28 = mx = max(0, max f30[0:W])`, `amx` = first argmax; `any = ∃ f30[j] < 0.7*mx`.
- `if (i == 0 && d == 0) || !any: d = mx, i = amx`.

## 12. SubEach @101141514 (buf, W, &d, &i, &flag)

Guard as SubAll (returns with flag=false). `M = W-32`, `M2 = W-33`.
- `sm` = 32-tap mean, **reassociated tree order** (fast-math; exact here since data are integers):
  `((((((C+E)+K)+Q)+W)+Z)+AA)·0.03125`, C=(e0+e1)+(e2+e3), E=(e4+e5)+e6, K=((e7+e8)+e9)+e10,
  Q=(((e11+e12)+e13)+e14)+e15, W=((((e16+e17)+e18)+e19)+e20)+e21,
  Z=(((((e22+e23)+e24)+e25)+e26)+e27)+e28, AA=(e29+e30)+e31.
- `D`, `maxD`, `mean = ΣD / M2` (8-lane order), `var = Σ (D-mean)²` (8 lanes, `fmla` fused, then
  `fmadd` tail; lanes combined (2,3)+(0,1), +(4,5), +(6,7), pairwise).
- `r1 = maxD / f_28`, `r2 = var / (f_28 * M2)` (0 if |f_28| ≤ 2^-52).
- Peak pick: first peak with `pk > 0.75*maxPk && prom > 0.25*maxProm` → `w8 = loc` (else 0).
- `amin, minV` = first argmin / min of sm[0..am-1] (am ≤ 1 → 0, sm[0]).
  `thr = 0.4*maxSm < minV ? fma(maxSm-minV, 0.4, minV) : 0.4*maxSm`.
- If `amin+1 < w8`: run A over t = amin+1 .. w8-1 (`D[t] > 0.25*maxD && sm[t] > thr`): 5th
  consecutive → `i = t+11, d = buf[i]`; run B (`sm[t] > thr`): 10th consecutive → `w9 = t+6` (else 0).
- On buf[0:W]: `mxb`, `amx` (first argmax), `mnb`; `rmin = mnb/mxb`, `rrng = (mxb-mnb)/mxb`;
  `minA = min(buf[amx:])`, `d6 = mxb - minA`; over buf[amx:] values `v = buf-minA` with `v > 0.25*d6`:
  count `c`, sum `s` (−0.0 for others, 8-lane order); `d5 = |d6|>eps ? d6 : 1`;
  `w10 = ∃ buf < 0.7*mxb`.
- **flag = 1** iff any of: `(i==0 && d==0) || !w10 || w9 < i-20`; `c <= 19 && s/d5 < 10`;
  `r1 < 0x3F589374BC6A7EFA (0.0015) && r2 < 0.1`; `rmin > 0.35 && !(rrng >= 0.65)`.

## 13. offsetBeatPosition @1011402e0 (h, idx, beats)

Guards: `h < 0`, `W < idx`, `idx < 0`, `W < h`, empty.
```
P = fcvtzs( (float)sr4 * (0x3B83126F (0.004f) * beats[0].interval) )   # float32 math; period in full-rate samples
delta = (idx - h) * 4
for b: b.pos += delta; neg += (b.pos < 0); over += (b.pos + delta > total)   # NB: +delta again (quirk)
erase first `neg`, last `over` beats
while beats[0].pos >= P: insert copy at front: pos -= P, numBar = (nb-1 == 0 ? 4 : nb-1), b14 = 0
if last.pos + P <= total: do { push copy of last: pos += P, numBar = (nb==4 ? 1 : nb+1), b14 = 0 } while (new.pos + P <= total)
f_20 = n
```
(If every beat was erased the binary reads `beats[0]` of an empty vector — UB; the implementation stops.)

## 14. How BPM and positions change (summary)

- BPM: candidates `b0 + k·6.25e-5` (fused), b0 = bpm − 0.05 ± m·0.05 (repeated `fadd`), walking
  **toward the nearest integer BPM** (frac < 0.5 down, > 0.5 up, == 0.5 both) and stopping at
  the first window with a distinct score peak, or the window that contains the integer, or
  when the chosen BPM leaves (70.007, 179.982). Plus one window at `round − 0.05` when the last
  result is within ±0.05 % of an integer. Result is a fine value such as 127.99987 or 136.40982
  (rounded to float32), exactly an integer only if the candidate grid hits it. No integer snapping.
- BPM is only written if it changes at the 0.001 level (truncation); then all positions are
  regenerated as `4·round_half_up(start + k·period)` (multiples of 4 samples) from the first
  beat's decimated position, the count follows the table (to end of track), numBar continues
  from the beat nearest to the new first beat.
- Stage 2 can move the grid start by `shift = round(sr4·30/bpm)` full-rate samples.
- beatPositionAdjust then shifts the whole grid by `(idx − h)·4` samples (onset detection in a
  ±50 ms beat-synchronous envelope average) and re-fills the head/tail with period P.

## 15. Open questions

1. Is the Analyzer / UnitBeatAdjust object fresh per track? `create` resets `f_18` but nothing
   clears `f_58`; a reused object would make manageWave/reflect read **stale tables from the
   previous track** (index f_18 < size). The implementation mirrors the binary (keeps existing `f_58`).
2. `shift` units mismatch (sr/4 added to full-rate) and `pos + delta > total` double-delta in
   offsetBeatPosition look like source bugs; reproduced as-is.
3. ~~Verified only on synthetic click tracks.~~ Now validated on the golden set (§16).

## 16. Golden validation and audit (2026-11)

Method (v0 harness): run oracle inputs up to the A17 call, then UnitBeatAdjust::analyze, trace every getPeakBpm call,
and derives the golden table BPM from PQTZ+PQT2: positions are `4·q_k`, `q_k = floor(a + k·Q)`,
BPM = sr4·60/Q, exact Fourier–Motzkin interval).

**Root cause of the "refined BPM drifts 0.02–0.5" symptom: not in this file.** The envelope
`f_70` was built from 441-frame putSample calls (11100 /s instead of 11025 /s); the Analyzer
block is really sr/75 = 588 frames (03b §5, Analyzer::create 0x10116ff18). With the correct feed
the candidate scores peak where rekordbox's do, e.g. 230060979: k = 799 of the first window
(91.9999375, golden 91.999933–91.999943) instead of k = 1329 (92.0330625).

Re-audit against `pdf` (bpmAdjust 0x10113dfd4–0x10113e798, getPeakBpm 0x10113f004–0x10113f550,
plus the other functions of §0): no discrepancy found. Points specifically re-checked:
* scan direction from `fcmp s0(frac),0.5; b.ne; b.le` (stage 1, float frac) and
  `fcmp d0,d1` (stage 2, double frac); steps ±0x3FA999999999999A applied with plain `fadd`
  *after* each call; the frac==0.5 down-scans start at centre−0.05 in both stages (stage 1
  pre-decrements from (double)bpm, stage 2 uses d9 = d8−0.05 directly — same value).
* selection `fcmp best,score; fcsel/csel lt` (strict: an equal later score never wins),
  `best = fmaxnm(best,score)`; refine condition `fcmp/fccmp #8,ne/fccmp #0,ge; b.gt` =
  `last != r && last >= 0.9995r && last <= 1.0005r`, refine wins only on `!(best >= score)`.
* refine uses the last `st.bpm` of the (up) scan, not the selected one (d10 / d12).
* stage-2 `shift` (sr4 units added to full-rate pos) and the decision `best1 >= 0.96·best2`.
* getPeakBpm candidate = `fmadd(scvtf(k), 6.25e-5, b0)` then `fmaxnm 70`, `fminnm 180`
  (double); score compare `fcmp *score,tmp; b.ge` (first max wins); flag logic exactly §4.
* candidate grid: every candidate is `b0 + k·6.25e-5` with `b0 = (double)L − 0.05 (+m·0.05)`,
  so **the legacy BPM L fixes the candidate lattice** (0.05 = 800 steps). Several golden table
  BPMs are only reachable from a legacy BPM ≠ DB BPM (64852368 needs 136.40, 258455905 and
  110014017 91.50, 79570927 139.90, 209453219 90.20); the oracle's "legacy := DB BPM" therefore
  cannot be bit-exact there. The real BeatInfoAnalyzer values (ba2) give exactly these
  (except 79570927, ba2 says 140.00).

Results: full pipeline run (legacy = BeatInfoAnalyzer), Focus BPM (float) before/after the feed fix:

| id | L (ba2) | golden table BPM | ours, 441 feed | ours, sr/75 feed | positions |
|---|---|---|---|---|---|
| 230060979 | 92.00 | 91.99994 | 92.03306 | 91.99994 | exact |
| 186220684 | 92.00 | 91.99975 | 91.95350 | 91.99975 | exact |
| 72790926 | 90.00 | 90.00456 | 90.02694 | 90.00456 | exact |
| 241389004 | 117.00 | 117.01738 | 116.95138 | 117.01738 | exact |
| 258455905 | 91.50 | 91.48369 | 91.73913 | 91.48369 | exact |
| 209453219 | 90.20 | 90.20925 | 90.03062 | 90.20925 | exact |
| 110014017 | 91.50 | 91.48725 | 91.47356 | 91.48725 | exact |
| 79570927 | 140.00 (139.90 needed) | 139.99043 | 140.03694 | 139.99044 (139.99043 with L=139.90) | 1 beat −4 (exact with 139.90) |
| 69443345 | 92.80 | 92.98338 | 93.01312 | 92.98344 | 296/311 ms equal; stage 2 vs refine window scores differ by 0.04 % |
| 64852368 | 136.40 | 136.40893 | 136.09161 | 136.15862 | exact when the input grid phase is golden's (`--input ideal`) ⇒ Focus phase (start) issue |
| 2905472 | 147.70 | 147.98437 | 147.67593 | 147.60356 | input (phase / legacy) dependent |
| 15495181 | 125.70 | 125.83562 | 125.99750 | 125.84750 | input dependent |
| 3151758 | 77.20 | 77.17368 | 77.14875 | 77.01469 | upstream (A7 / ML window) |

### 16.1 Re-audit of the position path (2026-11, second pass)

Instruction-level re-read against `pdf` of beatPositionAdjust 0x10113e7b0–0x10113f000,
offsetBeatPosition 0x1011402e0–0x101140738, findBeatPositionForBeat 0x101140168–0x1011402dc,
SubAll 0x101140bd8–0x101141444, SubEach 0x101141514–0x101142124 (post-findpeaks part),
reflectBeatData 0x10113f64c–0x10113f9a0, createBeatData 0x10113f9b4–, manageWave
0x10113fe3c–0x101140164, calcLowInteg 0x10114073c, findpeaks_x peak state machine / left base,
plus putSample 0x10113dd34 and the Analyzer::setSample feed (0x1011700ac). **No discrepancy.**
Points re-checked: delta is `lsl (idx−h), 2` (no rounding / ±2 term); `over` uses `pos+2·delta`;
P = fcvtzs(f32(sr4)·(0.004f·interval)) in float32; head/tail fill; SubAll run `i = t+8`, earlier
peak = earliest qualifying j; SubEach run A `i = t+11` (counter = t−1, `+12`), run B `w9 = t+6`
(`+7`), flag predicate exactly §12; findBeatPositionForBeat w8 selection and `i <= w8−35`;
reflect nearest-beat ties (strict `>` → earliest), C `%` numBar; putSample uses frames 4k of each
block (phase 0), int16 input = fcvtzs(float) then `strh`.

Every position change in UnitBeatAdjust is either a **uniform** shift (`4·(idx−h)`, stage-2
`+shift`) or a regeneration onto `4·table` (reflect). Hence a residual vs golden that varies
along the track and is not ≡ 0 (mod 4) can only come from the Focus grid fed in.

Golden residuals (pipeline, legacy=ba2):
* 76160460 (113.00): stage 1 wins (489972 ≥ 0.96·469074), reflect no-op (113000 == 113000),
  delta −28. ours−golden = −1 (215 beats) / −2 (59), **non-constant**: the 23415-sample short
  steps are at beats 3,11,25,…,110 in ours but 3,18,33,…,117 in golden (identical from 130 on).
  Not reproducible by any UBA shift ⇒ Focus lattice (03-focus §6), not UBA.
* 69443345 (92.98): stage-2 window b0=92.889370 best 92.9834329 (score 791697) beats the refine
  window b0=92.95 best 92.983375 (791359) by 0.043 %. Forcing the refine candidate gives a
  **bit-exact grid (311/311, idx 415)** ⇒ the whole position path is right; the BPM choice is a
  score-margin issue (envelope input). The score landscape over BPM is rough at the 1e-6 level, and
  does not depend on `start` or `total`. Decimation-phase sweep (envelope from frames 4k+p,
  p∈{0,±1,2}) over all 16 tracks: p=0 is the only phase that keeps the 8 UBA-exact tracks exact
  (p=±1 makes 69443345 exact but breaks 6 (p=+1) or 7 (p=−1) of the others) ⇒ phase 0 confirmed, no phase bug.
* 79570927 (139.99): ±4 on 27 beats = candidate lattice from legacy L=140.00; exact with
  L=139.90 (see table above) ⇒ legacy BeatInfoAnalyzer BPM, upstream.
