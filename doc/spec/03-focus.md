# 03 — Focus stage (`BALibWrapper::CalcBeatPos_Focus`) and its legacy dependencies

Implementation: `engines/go/beat/focus` (`focus.go` path A, `adjust.go` UnitBeatAdjust::analyze,
`tail.go` the tail) and `engines/go/beat/uba` (envelopes, integrals, GetOffsetCalc). Sub-specs: `03b-uba-envelope.md` (UnitBeatAdjust envelope, integrals,
GetOffsetCalc), `03c-uba-adjust.md` (UnitBeatAdjust::analyze), `03d-focus-tail.md`
(the end of path A after UnitBeatAdjust::analyze).
All addresses are in the arm64 slice of 7.2.14. Notation: `f32` = IEEE single, `f64` = double,
`frinta` = round half away from zero, `fcvtzs` = truncate + saturate to int32,
`fcvtas` = round half away to int32, `fma(a,b,c)` = fused a·b+c (single rounding).

## 0. Version / object selection (§a)

* `CBeatAnalyzeThread::analyze` @0x100150a70 creates `BALibWrapper(1)` and calls
  `SetVersion(2)` when the analysis mode `+0x38d0 ∈ {2,3,4}` (settings: 4 → hendou=1, 3 → hendou=0,
  2 → GetBpmHendou verdict). So high-precision always uses **BeatAnalyzer_2_0** (only 2_0 has the
  `*_Focus` entry points; `BALibWrapper::CalcBeatPos_Focus` @0x101f79128 is a no-op unless
  `[wrapper+0x14]==2`).
* `BALibWrapper::Create(bool varied, ulong sr, int total, int b, bool c, bool d, bool e)` @0x101f78d7c:
  varied=`mode==1||mode==4`; `sr==44100 → BA_Create*44k` else `*48k`; `Const` vs `Varied` →
  `Analyzer::create(sr, total, b, varied, c, d, e)` @0x10116fe04. Call site: `Create(varied, sr,
  totalSamples, b = (+0x3900||+0x3906||+0x3907) ? 0x20 : 0, +0x279, +0x27a, 0)`.
  - `create` accepts only sr ∈ {44100, 48000} (the caller must resample other rates).
  - `+0x14` = sr (int), `+0x18` = sr/100 (block length, 441/480), `+0x1c` = total samples,
    `+0xb` = (b≠0) — **the Focus gate**, `+0x2c` = varied, `+0xc/+0xd/+0xe` = c/d/e, `+0xf` = !e.
  - Constant mode creates `UnitBeatAdjust` at `+0x650` (create(sr,total) @0x10113da98).
* `SetSample(float* L, float* R, int n)` → `Analyzer::setSample` @0x1011700ac, per block of
  `sr/100` frames:
  - mono (`+0x30`, f32) = `(L+R) * 2^-16` (0x37800000) — only for BeatSensor/LoudView;
  - int16 interleaved (`+0x38`) = `(int16)fcvtzs(L)`, `(int16)fcvtzs(R)` — fcvtzs to int32 then
    `strh`/`xtn` **wraps** (32768.0 → −32768). ⇒ the floats are expected in **int16 scale**.
    OPEN: the coordinator reports the app PCM is `int16/32768`; then the thread must rescale
    by 32768 before `SetSample` (not yet located) — otherwise every int16 sample would be 0.
  - block → `BeatSensor::put(mono)` (if +0xb), `UnitEnvelopeMaker::putSample(int16)`,
    `UnitBeatAdjust::putSample(int16, n)` (if +0xb and !varied), Zoom view (if +0xd).
  - when `+0x40 (samples consumed) >= +0x1c (total)` the last partial block is flushed and
    `Analyzer::analyze` @0x10117045c (legacy) runs: `bpm(+0x48) = BeatInfoAnalyzer::analyze(...)`,
    legacy beats → `+0x58`.

## 1. Call into Focus (`highPrecisionBeatAnalyze` @0x10234a064, disasm 0x10234a4a4)

```
bpmL   = GetBpm()      // int, = fcvtzs(fmadd_s(+0x48, 100.0f, 0.5f))     @0x10118667c
numL   = GetBeatNum()  // legacy beat count; Focus skipped if <= 0
offset = GetOffsetCalc()  // Analyzer::getOffsetCalc @0x1011866c4, also writes Analyzer+0x50
SetBpmHendou(hendou)   // Analyzer+0x2d
json   = madmom::analyze(..., mode, offset, hendou)    // window starts at `offset`
ml[i]  = {pos=json.beatList[i].pos, numBar=.numBar, bpm=.bpm};  mlBpm = json.bpm
CalcBeatPos_Focus(nullptr, numL, bpmL, ml, n, mlBpm)   // x1 forced 0, x7 = &wrapper+0x10 (bool out)
bpmF   = GetBpm_Focus()                                // fcvtzs(fmadd_s(+0x4c, 100.0f, 0.5f))
beats  = GetBeatPos_Focus()  // {pos, numBar, bpm = fcvtzs(f32(6e6f / interval) + 0.5f)}
```
`fmadd_s` is a fused single-precision FMA (exact via f64 for these magnitudes).
ML `pos` = samples at `sr`, **relative to `offset`** (Focus adds `Analyzer+0x50` back, §A16).

## 2. analyzeFocus @0x101170614 — gate and dispatch

* `*out = 0`; return unless `+8 (created) && !+9 && !+0x11 && numL && bpmL && n && mlBpm && +0x14 && +0xb`;
  sets `+0x11 = 1` (runs once).
* `mx = max(0, numBar[0..min(n,4)-1])`.
* `+0x48 (f32) = f32(bpmL) * 0.01f` (0x3c23d70a). **The legacy BPM enters only as the rounded
  int ×100.**
* ML beats appended to `+0x70` (vector<peakss::BeatInfo>, 24 B: `pos, i4=0, f32 interval_ms,
  numBar, i10=-1, u8=0`), interval = `f32(6000000.0 / bpm_i)` (f64 divide, stale previous value
  if bpm_i==0). (Debug CSVs `interval*.csv` are written under `PropertyPath()/…`; irrelevant.)
* **Path A** iff `!hendou && mx == 4` (the default constant-BPM 4/4 case) → 0x101170a40/0x10117df30.
  Path B (0x101170a84..0x10117df2c: hendou or odd meters) is not specified here.
* End (0x101184cf4): `+0x88 = copy(+0x70)`, `+0x4c = +0x48`.

## 3. Path A

### A4 times — 0x10117df30
`t[i] = frinta(f64(pos_i) * 1000.0 * (1.0/sr)) * 0.001` (f64; vector and scalar lanes compute the
same expression). `ms[i] = t[i] * 1000.0` (not re-rounded).

### A5 intervals — 0x10117e0e0 / 0x10117ead0
`d[i] = frintz(fma(t[i+1]-t[i], 1000.0, 0.5))` for i<n-1 (integral ms, f64), `d[n-1]=0`.

### A6 stable-run mean interval — 0x10117e104..0x10117e770
`m = min(n,37)`; `cnt = n-21 if n>21 else (1 if n>1 else n-1)`; `dd[j] = |d[j+1]-d[j]|`, j<cnt.
For thresholds 11.0, 20.0, 30.0 (f64) in turn: scan j: if `dd[j] <= T` → `s = d[j]+s; run++;
start = start<0 ? j : start`; else if `run >= m` → success (end=j−1), else reset.
A run still open when the scan ends is **not** accepted. If no threshold succeeds:
`s = Σ d[0..max(m,1)-1]` (2-lane vector sum + faddp + tail), run=m, start=0, end=m−1.
`mean = s / run` (ms). (`run==0` → median of d, unreachable.) `runStart = max(start,0)` →
**sp+0xe0** (0x10117e754/58), `runEnd = max(end,0)` → w19 → **sp+0xdc** (0x10117e760, 0x10117f064).
**Caution:** r2 labels *both* slots `var_dch`; use `objdump -d` raw `[sp, #0x..]` offsets here.

### A7 BPM decision — 0x10117e8d8..0x10117ea3c, 0x101180b64
```
L = +0x48 (f32);  R = frinta_s(L)
if f64(R)*0.9995 <= f64(L) <= f64(R)*1.0005:  L = R          # integer snap (92.00, 113.00 …)
M = 60000.0 / mean                                             # ML tempo, f64
if 1.98L <= M <= 2.02L:     if !(L > 90.0f):  L = L+L
elif 0.495L <= M <= 0.505L: if !(L < 140.0f): L = L*0.5f
elif 0.8L <= M <= 1.25L:    keep
elif M >= 70.0:             L = f32(M); if M > 180.0: L *= 0.5f, *out = 1
else:                       L = f32(M) + f32(M)
```
(constants: 0x3feffbe76c8b4396=0.9995, 0x3ff0020c49ba5e35=1.0005, 1.98, 2.02, 0.495, 0.505, 0.8,
1.25, 70.0, 180.0, 90.0f, 140.0f). **So the final BPM is the legacy BPM (×100-rounded, snapped
to an integer when within ±0.05 %) unless ML disagrees by more than the octave/±20 % bands.**
UnitBeatAdjust::analyze (A17) may still refine it (see 03c).
`spb = (f64(sr)*60.0) / f64(L)` (samples per beat).

### A8–A10 grid repair (bad-interval segments) — 0x10117ea40..0x10117feac
* `e[i] = |d[i] - mean|` (i<n−1), `e[n-1] = e[n-2]`.
* Segments (≤128) with threshold T (0x10117ef50): `i=0`; if `e[i]>T && e[i+1]>T`: `S[k]=i+2`,
  scan `j` from i+2 while `e[j]>T && j<n−2` (exit j), `E[k]=j+1`, `i=j+1`; else `i++`; stop at
  `i>=n−2` or k=128. T=10 → (A,B). Coverage `Σ(B−A+1)/n >= 0.5` → use (A,B); else T=20 → (C,D)
  (only if n>=3).
* Rebuild `P` (seconds): `P=[t0]`; per segment k (C=S[k]>0, D=E[k]): `lo = ms[0] if C==1 else
  ms[C−2]`; if D<n: `nb=fcvtas((ms[D]−lo)*(1/mean))`, `F=nb−1, step=(ms[D]−lo)/nb` (nb≠0) or
  `F=−1, step=mean`; else `F=fcvtas((ms[n−1]−lo)/mean)`, step=mean. Copy `t[E[k−1]+1 .. C−2]`
  (k>0) or `t[1..C−2]` (k=0, C>=3); if F>0: append `frinta(fma(step, r, ms[C−2]))*0.001`,
  r=1..F; then `t[D]` if D<n−1 (k=0 & C==1: only `t[D]` if F>=1 and D<n−1; C==2 & F<=0: nothing).
  Tail: `t[E_last+1 .. n−1]` (or `t[1..]` when no segments). For the T=20 variant also
  `Elen[k]=D−C+1`, `F[k]` are kept (index shift `F−Elen`).
* Beat vector resized to |P| (filler = copy of last ML beat).

### A12 half-beat check — 0x1011800b0..0x101180e44
Good-region centres `mid[0]=S0/2, mid[k]=(S[k]+E[k−1])/2`; for all pairs `x=|Δpos·(1/spb)|`,
`frac = x−trunc x`, vote +1 if 0.4<frac<0.6 else −1; flag = `0.25·(#all) < #(+1)` (done for
T=10 and T=20 segment sets). If any flag: per beat `low[i] = calcLowInteg(L, pos_i+offset)`
(negative → previous), normalised by max (if > 2^-52), `df=|Δlow|`; anchor = first i with
`low>0.6` or (`i>0`, `low>0.2`, `df>0.1`); window = the good region containing it (else
[anchor, anchor+16]). Otherwise anchor = ML beat **`runStart`** (0x10118083c reads sp+0xe0;
corrected 2026-11, was `runEnd`).
Anchor ML pos/numBar are captured **before** positions are rewritten.
**Votes read past the resized vector.** A9 can end with a segment `S=E=n−1` (i = n−3), so
`mid[k] = (S[k]+E[k−1])/2` can be ≥ |P| when A11 shrank the vector (p < n). The vote loop
(0x10118024c..0x101180260: `ldr w3, [x10, mid·24]`, x10 = `[Analyzer+0x70]` data pointer) has
no bound check; the shrinking resize (0x101180004..0x10118002c) only moves the end pointer, so
the read returns the **stale original ML beat** `ml[mid].pos` (mid ≤ n−1 < capacity, so it is
deterministic). [V] harness probes at 0x10118025c/0x101180264 on collection tracks 58790853
(n=113, p=110, reads [111]), 43193276 (120/117, [117]) and 9215957 (95/92, [93]): all 38
past-end reads return ML pos (e.g. beats[111] = 2619981 = ml[111].pos); both flags 0 in the app
(probe 0x101180784, w27/w19). v0 used to raise IndexError here; with the stale read the
pre-UBA grid (probe 0x1011820e4) and the final PQTZ are bit-exact. Regression data:
`engines/go/beat/focus/testdata/collection.tar.gz` (focus.json: ML beats, legacy scalars, app grid / Focus
output; from v0 `tests/golden/collection/`).

### A13 positions from P — 0x101180e48
`pos = fcvtzs(frinta(P·1000) · (sr·0.001))` for the first `p&~1` beats (vector),
`fcvtzs((frinta(P·1000)·0.001)·sr)` for an odd last one. numBar: nearest rewritten beat to
the anchor gets the anchor's ML numBar; `numBar[i] = ((base+i) mod 4)+1`.
`interval = f32(f64(pos[i+1]−pos[i])·1000/sr)`, last copies previous.

### A14 phase offset (non-half-beat path) — 0x1011812cc..0x101181628
`shift = Σ_{k: runStart>=D[k]} (F[k]−Elen[k])` (T=20 set only, gated by `C[0]>=1`; 0x101181300
compares **runStart** (sp+0xe0) with **D[k]** = segment end @sp+0x1070, loop continues while
`C[k+1]>0` @sp+0x1274, k<=127; F @sp+0xc70, Elen @sp+0xe70). Window (0x101181340):
`lo = w27 = shift + runStart`, `hi = w24 = shift + runEnd`, `mid = (lo+hi)/2` (C division);
bar anchor `w = mid` if numBar[mid]==1 else `mid−numBar+1`. For every beat i outside [lo,hi],
compare its deviation from `pos[w]+spb·(i−w)` with the min |deviation| of beats in a ±5 window
(left part limited to [0,lo), right part to (hi,n)); accept self if `1.25·min > |self|`.
`cnt = lo + n − hi − 1` (0x1011815c0); `Σ|dev|/cnt > 0.3·spb` and `cnt/n > 0.5` →
`d8 = ±0.5·spb` (sign of Σdev, `<=0 → −`). See code for exact operand order.

### A15 regular grid — 0x10118162c..0x101181944
`meandev` = mean of `pos[i] − fma(spb, i−w, pos[w])` over [lo,hi] (non-half-beat: the **whole
stable run** [shift+runStart, shift+runEnd]; half-beat: the good-region window of A12b;
4×2-lane vector sum when count>=9). `base = (meandev + d8) + pos[w]`;
`grid[i] = fma(spb, i−w, base)`, `pos = fcvtzs(grid+0.5)`, numBar as A13,
`interval = f32((grid[i+1]−grid[i])·1000/sr)`.
**⇒ the Focus grid is an exact arithmetic progression with step spb = sr·60/L (f64) whose phase is
the mean phase of the stable run** (least-squares offset with fixed slope), so it is in general
*not* integral on any beat.

### A16 offset and extension — 0x101181af4..0x1011820cc
`pos += offset` (Analyzer+0x50). Head: `k = fcvtzs(pos0/spb)` beats inserted before:
`max(fcvtzs(fma(−spb,r,0.5)+pos0),0)`, numBar `((nb0−1−r) mod 4)+1`. Tail:
`k = fcvtzs((total−posL)/spb)` beats appended: `min(fcvtzs(fma(spb,r,0.5)+posL), total)`,
numBar `((nbL+r−1) mod 4)+1`. Inserted interval `= 60000.0f / L`, i10 = 0xffffff00
(OPEN, harmless: the runtime harness shows i10 = −1 on every beat at the UnitBeatAdjust call; the
field is never read).

### A17 refinement — 0x1011820d0..0x101184cf0
Constant mode: `UnitBeatAdjust::analyze(L, beats)` @0x10113df14 (03c) — works on the
decimated-by-4 envelope (11025 Hz at 44.1 k), which is consistent with the golden observation that
final positions are multiples of 4. Then the tail heuristics (03d): per-beat low/all-band
integrals choose the first downbeat / intro handling.

## 4. Legacy state needed by Focus (§c) — minimal set

| Needed | Produced by | Used for |
|---|---|---|
| `GetBpm()` int ×100 | full legacy pipeline: BeatSensor (+0x100, put per block) → `BeatInfoAnalyzer::analyze` @0x1011a0a34 (≈52 KB) | starting BPM L (A2/A7) — final BPM in most cases |
| `GetBeatNum()>0`, legacy beats `+0x58` | same | gate; `getOffsetCalc` |
| `GetOffsetCalc()` / `+0x50` | `getOffsetCalc` @0x1011866c4 (03b): calcLowInteg on legacy beats | ML window start; added to positions |
| UnitBeatAdjust envelope (+0x650) | `UnitBeatAdjust::putSample` (int16 stereo, decimate ×4, HPF 2 kHz / LPF 1k/100/25 Hz) (03b) | calcLowInteg/calcAllInteg (A12, getOffsetCalc, tail), UnitBeatAdjust::analyze |
| sr (+0x14), total (+0x1c) | Create | spb, extension |

| legacy beat list post-processing | `UnitEnvelopeMaker::analyze` @1011afa1c (07), run at the end of `Analyzer::analyze` @101170570 | rewrites `+0x58` → GetBeatNum and **getOffsetCalc** (hence the ML window and the add-back offset) |

**Correction:** UnitEnvelopeMaker *is* needed (an earlier version of this table said it was not):
its `analyze` rewrites the legacy beats that getOffsetCalc reads (07-ba2-envelope-maker.md).
Note also getOffsetCalc uses the **raw** legacy f32 BPM at `+0x48` (before analyzeFocus overwrites
it with `bpmL*0.01`): `offset = max(0, fcvtzs(sr*60*(k-4)/bpm_raw))`, so the offset is not an
exact multiple of the Focus spb unless the legacy BPM is an exact integer.
Not needed: LoudViewMaker, ZoomViewMaker, SimpleEnvelopeMaker (only if +0xa), key detection.
So a bit-faithful Focus requires the **whole legacy BPM/beat tracker** (BeatSensor +
BeatInfoAnalyzer, still unspecified) plus the UnitBeatAdjust envelope path.

## 5. Open questions
1. Path B (hendou / non-4/4) unspecified.
2. Input scaling to `SetSample` (int16 scale expected; see §0).
3. Legacy `BeatInfoAnalyzer::analyze` / BeatSensor — required for L and getOffsetCalc.
4. ~~113.00 / 85.00 golden "jitter"~~ — solved (2026-11): golden = 3 exact-spb progressions (A16
   head, in-range grid, A16 tail) shifted by beatPositionAdjust; the in-range phase is the stable-run
   mean of A15 (window [runStart, runEnd], see §6 "Bug fixed").

## 6. Validation against the Wired golden set

Method (v0 tooling): per track, the GetOffsetCalc offset and model window, the ML beat list as fed
to analyzeFocus (pos relative to the window, numBar, bpm) with each beat's residual (pos+offset −
nearest golden beat), the path-A decisions (stable run, segments, half-beat flags, anchor, w20/e',
d8, meandev) and the Focus grid (`Options.StopAfterGrid`) vs the exact golden sample positions.

**The "clean" tracks are not Focus-only.** Earlier text claimed that on 76160460 / 75837571 /
17765000 the Focus grid goes straight to output because reflectBeatData is a no-op. That is wrong:
`UnitBeatAdjust::analyze` always ends in **beatPositionAdjust** (03c §9/§13), which moves the whole
grid by `4·(idx−h)` (±2204 samples) to the onset found in a ±50 ms beat-synchronous envelope
average, i.e. it largely *re-phases* the Focus output. Consequences, verified on the pipeline after
the sr/75 UBA-feeding fix (2026-11):
* 75837571 / 17765000: our Focus grid is −476 / −464 samples off golden, yet the final grid is
  ms-exact (beatPositionAdjust adds +476 / +464). 76160460: Focus +27, final −1..−2 samples
  (8/274 ms mismatches). The Focus *integer* phase error is therefore irrelevant on these tracks;
  only its **sub-sample fractional pattern** (which beat the grid is integral on) survives.
* Lattice argument (exact): in the non-half-beat path the in-range grid passes exactly through the
  integer `O + floor(m·44.1)` (A13 rewrites every position to an integer-ms lattice) at beat e'.
  On golden, the in-range segment (separable from the A16 head/tail extensions, which are anchored on
  the first/last in-range beat — confirmed: 76160460 h=11, p=113; 75837571 h=0, p=85) is integral
  only at e' ≡ 1 or 15 (mod 113) for 76160460 and e' ≡ 13 (mod 17) for 75837571; ours are 50 and
  36. With our ML beats and an integer beatPositionAdjust shift `Δ ≡ 0 (mod 4)`, no anchor reproduces
  golden: `golden − (ml_e + O) ≡ 2 (mod 4)` for every admissible e. So either the app's ML beats
  differ from ours at the anchor (by ≡ ±2 frames mod 4 frames), or there is a +2 (mod 4) term in
  the UBA stage we do not model. **RESOLVED (2026-11):** the premise "integral at e'" was wrong —
  the A15 window is the whole stable run, so the in-range grid is not integral anywhere. Fitting
  golden's in-range segment with exact rationals (spb = 2646000/L): the only window near the stable
  run that reproduces it (mod 4, within the 1/113 resp. 1/17 phase tolerance) is exactly
  [runStart, runEnd] = [0,50] (76160460) and [0,36] (75837571).
* 17765000: for every window start tried (19600·k, k=86..108) our model+DBN locks on the
  off-beat (ML residual ≈ ±9600 ≈ spb/2). With the corrected offset (921200) the A12 half-beat flags
  fire and the final result is exact anyway.
* 64852368 (live drums): the ML beats follow a tempo drift (DBN intervals 43–47 frames, residual
  drifts ±9000 over the window), the stable run is 0..88 and the anchor beat 88 is −2079 off golden;
  the Focus grid is −1859 off, which makes bpmAdjust converge to 136.16 instead of 136.41. A Focus
  input with golden's phase gives an exact result. **Resolved by the runStart/runEnd fix below**
  (the single-beat anchor at 88 was the bug; the stable-run mean phase gives 136.41, exact).

### Audit (2026-11, instruction level vs `pdf`/af.s)
Checked and matching the implementation: call path (highPrecisionBeatAnalyze 0x10234a3f4–0x10234a4bc:
json keys `bpm`→+8, `pos`→+0, `numBar`→+4; CalcBeatPos_Focus(0, GetBeatNum, GetBpm, beats, n,
json.bpm)); getOffsetCalc store @0x101186b88; A6 stable run (0x10117e104–0x10117e770: thresholds
11/20/30, open run at scan end rejected, `end=j−1`, start/end −1 rules; `max(start,0)` @sp+0xe0
is the non-half anchor @0x10118083c, see bug fix below); A9 segments (0x10117ef50/0x10117f070,
x20 = n−2); A12 half-beat votes (0x1011800b0–0x1011803fc: only the `count` good regions *before*
each bad segment are used, the region after the last bad segment is not; vote +1 iff 0.4<frac<0.6;
flag = 0.25·total < #+1); A13 (0x101180e48: `fcvtzs(frinta(P·1000)·(sr·0.001))` vector,
`…·0.001·sr` scalar tail; +8 (interval) zeroed, not +4); nearest-beat numBar (unsigned |Δ|
compares, ties → earlier); A14 (window ±5, left part [0,lo), right (hi,n), 1.25 factor, 0.3·spb and
0.5 tests, `sum<=0 → −spb/2`); A15 (window [w27,w24]; 4×2-lane sum when count≥9); A16 (`+ [this+0x50]`,
tail anchored on `beats[min(cntb−1, len−1)]` read before head insertion).
**Bug fixed:** A14 shift loop compared `runEnd >= C[k]`; the binary compares with `D[k]`
(no golden track has runEnd inside a T=20 segment, so scores are unchanged).

**Bug fixed (2026-11, second pass, objdump raw offsets):** r2's `pdf`/af.s labels the two A6 slots
sp+0xe0 (`max(start,0)`, stored 0x10117e758) and sp+0xdc (`max(end,0)`, stored 0x10117f064) both
`var_dch`, so the earlier audit read every use as runEnd. Correct reads: 0x10118083c (non-half
anchor pos/numBar for the A13 nearest-beat numBar phase) = **runStart**; 0x1011812fc/0x10118133c
(A14 shift test vs D[k], `w27`) = **runStart**; 0x101181344 (`w24`) = **runEnd**. Hence the A14/A15
window is [shift+runStart, shift+runEnd], the bar anchor is its midpoint, A14 skips the whole run
and divides by `lo+n−hi−1`, and A15 `meandev` averages the whole stable run. Effect (full pipeline,
legacy=ba2): 9/16 → **13/16** bit-exact; newly exact 76160460 (266→274/274 ms; sample-exact, the
in-range short steps now at 18,33,…,117 like golden), 64852368 (2→731/731), 3151758 (1→211/211),
15495181 (0→310/310); 75837571 and 17765000 now sample-exact (were ms-exact with ±1-sample
residuals). 69443345 296→267/311 ms (still the UBA stage-2/refine score-margin case, 03c §16.1).
Other r2 `var_*` names in this function should be cross-checked with objdump before being relied on.

## 7. Implementation notes and tests

`engines/go/beat/focus` follows the binary where the reference would read out of range or never
terminate, and reports it as an error instead of crashing or hanging: `ErrPathB` (path B, hendou or
non-4/4, not implemented), `ErrTailShort` (tail with fewer than 14 beats reads past the numBar
vector), `ErrIndex` (another out-of-range read), `ErrScanHang` (bpmAdjust scan that never ends,
03c §3) and `ErrNeedUBA` (a step that needs the UnitBeatAdjust envelopes was called without them).
`engines/go/beat/ba2` follows the arm64 binary on inputs that make an exact reference crash: IEEE
inf/NaN for float division by zero, `sdiv` by 0 = 0, C `%` semantics; a negative list index wraps
from the end like the v0 reference did.

The tests of `engines/go/beat/uba`, `ba2` and `focus` have two tiers.

* **Short** (`god test -short`, committed data only): a deterministic integer click-track
  synthesizer (`internal/fixture.Click`) feeds each stage, and the results are compared with
  SHA-256 digests recorded from v0's code on the same input (front end candidates, envelopes and
  tempo histogram, BeatInfoAnalyzer, UnitEnvelopeMaker, GetOffsetCalc, analyzeFocus with
  UnitBeatAdjust::analyze and the tail, filter coefficients). Small subsets of the recorded cases
  below are committed under each package's `testdata/`: `ba2/testdata/beatinfo.tar.gz` and
  `units.json.gz`, `focus/testdata/cases.tar.gz` (findpeaks, findBeatPositionForBeat,
  offsetBeatPosition) and `focus/testdata/collection.tar.gz` (five collection tracks whose pre-UBA
  grid was probed in rekordbox at 0x1011820e4).
* **Full** (`god test`): every recorded case. The data was produced by v0 (its Python reference
  pipeline, which this repository does not contain) and is found under `.cache/` at the module
  root or through these variables; tests skip when it is missing.

| variable | default | contents |
|---|---|---|
| `RB_STAGES` | `.cache/stages` | per-track stage dumps of the 16 Wired tracks (`wired/<id>/`: PCM, envelopes, candidates, BeatInfoAnalyzer and UnitEnvelopeMaker beats, ML grid, Focus result) and 11 synthetic cases (`synth/`) |
| `RB_BIA_CASES` | `.cache/ba2bia` | BeatInfoAnalyzer cases with path 1 / path 2 / decision intermediates: synthetic lists and perturbed Wired candidate lists (v0 `re/dump_ba2_beatinfo.py`) |
| `RB_BIA_UNITS` | `.cache/ba2bia_units.json` | gapCorrect, findNearPos and decision vectors (v0 `re/dump_ba2_units.py`) |
| `RB_FOCUS_CASES` | `.cache/focus_cases` | perturbed analyzeFocus, UnitBeatAdjust::analyze, tail, findpeaks, findBeatPositionForBeat and offsetBeatPosition cases (v0 `re/focus_cases.py`) |

`engines/go/beat/uba` `TestLibm` (macOS only) checks the embedded `__sincos_stret` and `sinh`
values against the local Apple libm; `RB_GEN_LIBM=1` regenerates `libmtab.go`.
