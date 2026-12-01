# 03d — analyzeFocus path A tail: downbeat (numBar) re-selection

Binary: rekordbox 7.2.14 macOS arm64. Function `BeatAnalyzer_2_0::Analyzer::analyzeFocus` @0x101170614.
Range: 0x1011820ec (right after `UnitBeatAdjust::analyze`) → epilogue 0x101184cf4, plus the
out-of-line blocks 0x101183fd4–0x101184d84 and 0x101184d84–0x101185768 that range branches to.
(0x1011849c4–0x101184a18 belongs to an earlier part of the function; it is not reached from here.)
Implementation: `engines/go/beat/focus/tail.go` (`Tail(beats, bpm, sr, u)`).
Audit status (2026-11): not re-audited in the Focus-phase pass (it only rotates numBar). After the
sr/75 UBA-feeding fix numBar matches golden on 15/16 tracks; the exception, 64852368, also has the
wrong BPM/phase upstream, so the tail is not implicated. No changes.

## 0. Result

* **Only `numBar` (+0xc) of the beats changes.** Every beat gets the same cyclic rotation
  `new = old − (t−1)` wrapped to 1..4 (so phase `t` becomes the downbeat), or nothing changes.
  pos / +4 / interval / +0x10 / +0x14, the beat count, `this->bpm` (+0x48) and the `bool&` out
  param (x7 → x23) are **not written** in this range (x23 is only reused as a scratch register).
* The epilogue at 0x101184cf4: `this+0x88 = assign(this+0x70)` (copy of the beat vector),
  `this+0x4c = this+0x48` (bpm copied, unchanged), then a normal return.

## 1. State inherited from before 0x1011820d0

Read in this range: `x26 = [sp+0x128]` = this; `x27` = &this->bpm (+0x48);
`[sp+0x138]` = &this->sr (+0x14), read once at 0x101182128 and then **overwritten** with `tailL`;
`[sp+0x160]` = &this->beats (+0x70); `q[sp+0x50]` = {1.0, 1.0} (vector reciprocal 1/max).
Every other slot used here (0x158, 0x130, 0x140, 0x120, 0x100, 0x108, 0x110, 0xb8, 0xc0, 0xc8,
0xd0, 0xdc, 0xe0, 0xe8, 0xf0, 0xf8, vectors at 0x168…0x318) is written inside the range before
it is read. (r2's `var_*` names in af.s do not map cleanly to sp offsets; raw offsets are used here.)

Notation: `N` = beats.size() (w19), `nb[i]` = beats[i].numBar, all math binary64 unless marked
f32. `next(x) = x>3 ? x−3 : x+1`; `prev(x) = x + (x<2 ? 3 : −1)` (signed compare, so prev(0)=3).

Constants (double): 0.7 = 0x3fe6666666666666, 0.005 = 0x3f747ae147ae147b,
0.35 = 0x3fd6666666666666, 0.2 = 0x3fc999999999999a, 0.1 = 0x3fb999999999999a,
EPS = 0x3cb0000000000000 = 2^-52, 60.0 = 0x404e000000000000, 120.0 = 0x405e000000000000,
1.5, −0.5, 0.5 (fmov immediates). 48 = 0x30. 5, 4, 10 = 0xa (ints).

## 2. Integrals (0x1011820ec–0x101182590)

Vectors of N+2 doubles `L` (sp+0x318), `A` (sp+0x2e8); `L[N+1] = A[N+1] = 0`.
```
d9 = ((double)bpm * (double)pos0) / ((double)sr * 60.0)       # beats before beat 0
pre = d9 >= 0.5                                                # b.lt => NaN -> no pre-beat
if pre:
    d10 = pos0==0 ? 120.0 : (sr*60.0)/pos0                     # double "bpm" of [0,pos0)
    s8  = f32(d10)
    L[0] = (calcLowInteg(f32(s8*0.5f), 0) * d10) / (double)bpm
    A[0] = (calcAllInteg(s8, 0)          * d10) / (double)bpm
else: L[0] = A[0] = 0
for i in 0..N-1:
    v = calcLowInteg(f32(bpm*0.5f), pos[i]);  if (v<0 || NaN) && i!=0: v = 0;  L[i+1] = v
for i in 0..N-1:
    v = calcAllInteg(bpm, pos[i]);            same clamp;                       A[i+1] = v
```
(clamp = `fcmp d0,0; ccmp x20,0,4,lt; fcsel ...,ne` — beat 0 keeps a negative value.)

## 3. Normalized increments (0x1011822e0–0x1011827a0)

For X in {L, A} → dX (dL = sp+0x300, dA = sp+0x2d0), N+2 entries:
```
d[0] = X[0];  d[i] = X[i] − X[i−1]  (i = 1..N+1)
mx = fmaxnm(d[0], +0.0);  mx = fmaxnm(mx, d[i]) for i = 1..N      # d[N+1] excluded
if |mx| > EPS:  d[0] = d[0]/mx;  r = 1.0/mx;  d[i] = d[i]*r  for i = 1..N
                                                    # d[N+1] = −X[N] stays UNnormalized
```
Index map used everywhere below: `d[k]` ↔ beat k−1 (`nb[k−1]`); k=0 ↔ pseudo beat `prev(nb[0])`;
k=N+1 ↔ virtual beat `next(nb[N−1])`.

## 4. Backward-max step flags (0x1011827a0–0x101182a6c)  → flagL (w20→w27), flagA (w23)

```
m[N+1] = |d[N+1]|;  m[i] = fmaxnm(m[i+1], |d[i]|)  for i = N..0
D[i] = m[i] − m[i+1]  for i = 0..N
j1 = (largest j in N+1..0 with m[j] > 0.7) + 1, or 0 if none
steps = [idx for idx in j1..N−1 if D[idx] > 0.005]    # first 4 stored, count continues
flag = 1 if len(steps) > 4 or any(steps[k+1]−steps[k] != 1) else 0
```

## 5. First strong onset (0x101182a70–0x101182f3c, 0x10118413c, 0x101184160, 0x101184980, 0x1011849a4, 0x101182c08, 0x101183fd4)

`W = min(N, 48)`.
* pre-beat case: `nbL35` = map(first i in 0..N with dL[i] > 0.35), else 0.
  Stats over `s = dA[0..W]` (W+1 values): `mean = vsum|s| / (W+1)`, `var = vsumsq(|s|−mean)`,
  `thr = fma(sqrt(var/(W+1)), 1.5, mean)`; `nbAthr` = map(first i in 0..N with dA[i] > thr), else 0.
* no pre-beat: `nbL35 = nb[j]` for first j in 0..N−1 with dL[j+1] > 0.35, else 0.
  Stats over `dA[1..W]` (W values, divisor W); `nbAthr = nb[j]` for first dA[j+1] > thr.
`nbL35` → sp+0x158, `nbAthr` → w24 → sp+0xf0.

Reductions (all sites): if count ≥ 8, the first `count & ~7` elements go into 4 accumulators × 2
lanes (`acc[k][l] += x[8b+2k+l]`), combined `t = acc1+acc0; t = acc2+t; t = acc3+t; s = t[0]+t[1]`
(faddp), then remaining elements added serially (`s = |x| + s`). Variance uses fused
`acc = fma(v, v, acc)` (fmla / fmadd), `v = |x| − mean` (rounded fsub).

## 6. End-of-track drop (0x101182f40–0x1011832e8, 0x1011837ac, 0x1011837dc, 0x101183ff0, 0x101184010)

For d in {dL, dA}: sequence `s = d[N+1], d[N], …, d[N+2−W]` (W values, **descending index**
order, same lane scheme), `mean = vsum|s|/W`, `var` as above,
`thr = sd*(−0.5) − mean` (fnmsub, fused; `sd = sqrt(var/W)`).
`tail = map(first k from N+1 down to 2 with d[k] < thr)` (k ≤ N → nb[k−1], k = N+1 → next(nb[N−1])), else 0.
tailL → sp+0x138, tailA → sp+0x130. Note d[N+1] = −X[N] unnormalized, so typically k = N+1 hits.

## 7. Peak lists (0x1011832ec–0x101183538, 0x10118380c, 0x101183cb0–0x101183d7c, 0x101184030–0x101184138)

`med = median(|dL[0..N+1]|)` (exchange sort descending `if !(a[i] >= a[j]) swap`; n = N+2 odd →
`s[n>>1]`, even → `(s[n/2] + s[n/2−1]) * 0.5`). Parity flag saved at sp+0x120.
```
P,Q = [k for k in 1..N+1 if dL[k] > med+0.2], numBar map(k)
if len(P) <= 4:  redo with med+0.1
accepted C = [Q[0]] + [Q[k] for k>=1 if P[k]−P[k−m] >= 5 for m=1..min(k,4)]   (sp+0x1c8)
e = histogram(C) over 1..4 if len(C) > 1 else 0,0,0,0      # e1..e4 = w20,w27,w28,w24
```

## 8. Votes

* **c** (0x10118353c–0x101183c9c): copy of L co-sorted (same exchange sort) with
  `nbext = nb[0..N−1], next(nb[N−1]), nb[N−1] + (nb[N−1]<=2 ? 2 : −2)` (note: L[k] is paired with
  nbext[k], i.e. NOT the d-index map). c = histogram of nbext[0..15] after sort. Stored
  c1→sp+0xe8, c2→0xe0, c3→0xdc, c4→0xd0. Reads 16 entries unconditionally (over-read if N+2 < 16;
  the implementation returns `ErrTailShort` for N < 14). Initial one-hot via tables 0x103790220/0x1037e7880/0x10377b2c0/0x1037d38b0.
* **d** (0x101183cd8–0x101183ea0): histogram of `nbL35, nbAthr`, plus `tailL` if flagL==0, plus
  `tailA` if flagA==0 (values outside 1..4 ignored). d1..d4 → sp+0xc8, 0xc0, 0xb8, 0xf8.
  `first` = first index of the max (strict `>` chain) → sp+0x100; `last` = last index of the max →
  sp+0x108; `mx3 = max(d1,d2,d3)` (w23).
* **e decisive?** (0x101183f28–0x101183fac): `top` = max(e1⁺,e2,e3,e4) with e1⁺ = max(e1,0),
  `arg` = first argmax (index 0 when all 0), `second` = max of the others (and 0).
  If `|top−second| <= 10 && second > 4` → ambiguous → **g**; else `w21 = arg + 1`.
* **g** (0x101183fb0–0x101184750): `mx = fmaxnm-max(0, L[0..N])`; if |mx| > EPS, `L[i] *= 1/mx`
  for i = 0..N. Median of |L[0..N+1]|, peaks on L (§7 with L instead of dL; same map, same
  0.2/0.1 and distance-5 rules) → histogram g; `w21 = 1 if g1>0 else 0`, then `k+1` whenever
  `g_k > running max` (k = 2..4). w21 = 0 if all g are 0.

## 9. Decision tree (0x10118478c–0x101185768)

`shift2: v + (v<2 ? 3 : −1)`; `shift3: v + (v<=2 ? 2 : −2)`; `shift4: v>=4 ? v−3 : v+1`;
`rot(k): u = v+k; u<1 ? u+4 : u`. Applied to every beat (loops unrolled ×4; identical per element).
```
if e1!=0 && e2==e3==e4==0                       : keep
if e1==0 && e2!=0 && e3==0 && e4==0             : shift2
if e1==e2==0 && e3!=0 && e4==0                  : shift3
if e1==e2==e3==0 && e4!=0                       : shift4
if first==0 && e1!=0 && e2<=1 && e3<=1 && e4<=1 : keep
if (first==1||last==1) && e1<=1 && e2!=0 && e3<=1 && e4<=1   : shift2
if (first==2||last==2) && e1<=1 && e2<=1 && e3!=0 && e4<=1   : shift3
if last==3 && e1<=1 && e2<=1 && e3<=10 && e4!=0              : shift4
if nbL35 != 1:
    if nbL35==nbAthr && nbL35 ∈ {tailL, prev(tailL)} && nbL35 ∈ {tailA, prev(tailA)}:
        rot(1−nbL35)          # (exact boolean form: see tail.go; equivalent)
if first==0 && last==0 && w21==1                : keep
if (first!=0 && first+1==w21) || (last>=1 && last+1==w21) : rot(1−w21)
if d1!=0 && c1!=0 && c2==c3==c4==0              : keep
if d2!=0 && c1==0 && c2!=0 && c3==c4==0         : shift2
if d3!=0 && c1==c2==0 && c3!=0 && c4==0         : shift3
if d4!=0 && c1==c2==c3==0 && c4!=0              : shift4
if first!=0 && first==last                      : rot(−first)
keep
```
Quirk: when nbL35 = nbAthr = tailL = tailA = 0 (no detector fired; prev(x) is never 0), the
J-branch fires `rot(1)` = `v+1` with no wrap, so numBar 4 becomes 5. Mirrored literally (rare in practice:
tailL/tailA almost always fire at k=N+1, see §6).

## 10. Open points

* The calcLowInteg/calcAllInteg window semantics are a black box here; the index pairings
  (d[k]↔beat k−1, but L[k]↔nbext[k] in vote c) are copied from the asm as-is.
* N < 14 (vote c over-read) is not modelled.
