# 06 — Legacy BPM / beat decision: `BeatAnalyzer_2_0::peakss::BeatInfoAnalyzer`

Implementation: `engines/go/beat/ba2` (`beatinfo*.go`). arm64 addresses, rekordbox 7.2.14.
Notation as in 03-focus.md: `trunc`=fcvtzs, `frinta`=round half away, `fma(a,b,c)`=a·b+c single
rounding; ARM `FMSUB d=a−n·m`, `FNMSUB d=n·m−a`. f32 / f64 as stated. Tags: **[V]** read from asm,
**[A]** assumption.

## 0. Call contract (Analyzer::analyze(bool&) @0x10117045c) [V]

```
BeatInfoAnalyzer bia;                       // ctor @0x1011a0860: +0 = 1024, +4 = 48000, rest 0
bia.+4 = sr                                 // (written by the caller over the default)
info = { +0: int Analyzer+0x100, +8: vector<BeatInfo>* = local copy of Analyzer+0xe8 }
n  = Analyzer+0x28                          // = b param of create (0x20 = 32) when b is a power of 4·2^k
w5 = n>7 ? n>>1 : 0  (16);  w6 = n>7 ? (n>>1)-4 : 0  (12)
bpm = bia.analyze(&info, Analyzer+0x58 /*out beats*/, total = Analyzer+0x1c, 4, w5, w6,
                  varied = Analyzer+0x2c /*unused*/, UnitBeatAdjust::get_pdata_low(),
                  &Analyzer+0x2d /*hendou*/, &outer_bool /*"other"*/)
Analyzer+0x48 = bpm                          // f32
if Analyzer+0xa: +0x48 = SimpleEnvelopeMaker::analyze(...)      (not set in the HP path [A])
UnitEnvelopeMaker::analyze(bpm, Analyzer+0x58, varied)         // MODIFIES the beat list, see §5
```
Inside: `[sp,0xfc]=total, [sp,0x100]=4 (w4), [sp,0x104]=w5, x26=w6, [sp,0x54]=NB=w4+w5+w6=32`.
**r2's `var_XXh` names in this function are not sp offsets — use raw offsets (`asm.var=false`).**

`BIA` fields: +0 1024, +4 sr, +8 FILE* debug (NULL → all fprintf/printBeatList blocks dead),
+0x10 vector<BeatInfo> = pristine copy of the input, +0x28 f32 path-1 BPM, +0x2c total, +0x30 short* pdata_low.

**BeatInfo** (24 B) as consumed here [V]: `+0 int pos` (samples @sr), `+4 f32` (copied, unused),
`+8 f32 iv` (interval ms, bpm = 60000/iv), `+0xc int c` = `(cat<<8) | prio` on input
(`cat=c>>8` asr, `prio=c&0xff`), on output = beat-in-bar number 1..4, `+0x10 int band` (0..5
detector band → latency table §P1.8; −1 = none), `+0x14 u8 flag` (1 = anchor). The producer is the
BeatSensor/BeatListSignal front end (05-ba2-frontend.md).

## Overall structure [V]
```
copy input → BIA+0x10 and sp+0x418 (pristine);  *other = 0
PATH 1 (0x1011a0c94..0x1011a3ec8): constant-tempo analysis on info->vec (modified in place)
        → beats B1 (sp+0x448), bpm1 (s15 → BIA+0x28, spilled [sp,0x34])
        any failure → return 0.0f, out and *hendou NOT written
judge = judgeHendouDynamicPeak()            (0x1011a3ee8)
PATH 2 (0x1011a3eec..0x1011a79f4): multi-segment (variable tempo) analysis on the pristine copy
        → beats B2 (sp+0x430), bpm2 ([sp,0x38])         (§P2)
guard: |bpm1|>FLT_EPS && |bpm2|>FLT_EPS && !B2.empty() && sr!=0, else return 0.0f (out untouched)
DECISION (0x1011a7a34..0x1011acf90) → hendou flag, maybe-corrected bpm1/bpm2      (§D)
out = hendou ? B2 : B1;  *hendou_out = hendou;  return hendou ? bpm2 : bpm1
```
No BPM-range (70–180 setting) constants are used; the only tempo constants are the 180/70/90/140
octave rules in §D6 (they only affect `other` / the drift grid, not the returned value).

## P1 — Path 1 (constant tempo)

### P1.2 Representative interval (0x1011a0cc4..0x1011a1064) [V]
Histograms over the list from index j (=0) while `pos_i − pos_j <= limit` (limit = total):
* h1[400] (1 BPM bins): `v = trunc(600000.0·exp10(0) / f64(iv) + 5.0)`, bin `v/10` (C division).
  First element unchecked; others only if `−9 <= v <= 3999`, bin `(int16)v / 10`.
* argmax i1 over 0..399, strict `>`, seed 0 (first max wins; all-zero → fail → return 0).
* h2[4000] (0.1 BPM): same with `6e6` (= 600000·exp10(1)), accept `−9 <= v <= 39999`.
* argmax i2 over `[max(trunc(i1·10−10),0), min(trunc(i1·10+10),4000))`, strict, seed 0.
* `R = f32(600000.0 / f64(i2))` (ms).

### P1.3 Erase non-matching intervals (0x1011a1068..0x1011a1184) [V]
`tol(x) = f32(fminnm(f64(x)·0.04, 20.0))`, band(x) = `(x−tol, x+tol)` f32, open interval.
`prev` seeded with `tol(R)` (quirk). For each element (iterator not advanced after an erase):
`p=prev; cur=iv; prev=cur;` keep iff any of `cur, f32(cur+cur), f32(cur·0.5f)` ∈ band(R) or ∈ band(p);
else erase. Empty → return 0.

### P1.4 Segment A (0x1011a1254..0x1011a1858) [V]
`A = [L[0] with iv=R]` — only one segment ever exists in path 1. Per segment (generic loop):
j = index of `A[k].pos` in L, limit = total (last seg) else `A[k+1].pos−A[k].pos`; redo P1.2 from j
→ `A[k].iv = f32(600000/i2)`, `+4 = 0`, `+0xc = 4`. (Merging with A[k−1] when iv/2iv/iv/2 lie in
band(A[k−1].iv) — never with one segment.) Also builds the 48-byte per-segment band-offset table
(§P1.8).

### P1.5 Near-duplicate removal (0x1011a1998..0x1011a1bc8) [V]
`bandval[cat]` = first non-zero `prio` seen for that cat (vector<int>, grown on demand).
`tolN = trunc(f64(f32(A.iv · f32(sr))) · 0.000125)` (= ⅛ beat in samples). prev = L[0]; scan p=1..
while `L[p].pos < end`: if `|prev.pos − L[p].pos| < tolN`: if `bandval[prev.cat] < bandval[cur.cat]`
erase prev (prev := cur, p unchanged) else erase cur; otherwise prev := cur, p++.

### P1.7 segAdjust @0x1011ad878 [V]
For each segment k (path 1: lo=0, hi=total):
```
best=0, d20=-1 (d16,d17,d18 persist across segments); first=true
for delta in (0, +1, -1, +2, -2) ms:
  L = (sr·0.001)·(delta + f64(A.iv));  t8 = trunc(L·0.125);  tol = max(sr/20, t8)  (int, C div)
  hi = total (last seg) else clamp(P[i−1]+t8 or P[0]−t8, A[k].pos, A[k+1].pos)≥0   (i = last P <= A[k+1].pos)
  lo = 0 (k==0) else same with A[k−1].pos/A[k].pos
  thr = (tol · (0.5·(hi−lo))) / L
  for mult in (4, 2, 1):
     for ph = lo; ph < min(mult·L+lo, hi); ph += 96.0:     (if ph >= hi: score 0)
        score=0, fm=-1; for g = ph; g < hi; g += mult·L:
            i = findNearPos(P, trunc(g), tol); if i>=0 && P[i]>=0: score += tol−|P[i]−trunc(g)|; fm = first such P[i]
            ... and on a match g = f64(P[i]) (0x1011add68 `scvtf d12, w13` re-anchors the probe on the
            matched onset; the next probe is P[i] + mult·L). Missing this cost 3/16 tracks (found by tracing).
        if score > best (strict):  x = fm>=0 ? fm : ph
            d16 = frintz((x−lo)·(1/L)); d20 = fmsub(L,d16,x) = x − L·d16; d17 = mult·4; d18 = L/srms(iv'); best = score
     if first && d20>=0 && best·mult > thr: stop all (accept)          // early exit only during delta 0
     mult/=2; best*=2
  first=false; best /= 8 (re-scale back to mult 4)
if d20 >= 0: A.pos=trunc(d20); A.iv=f32(delta+iv); A.c=trunc(d17) (G = quarter steps per snap group: 16/8/4);
             A.band=trunc(d16) (= beats from A.pos to the first matched onset)
```
### findNearPos @0x1011a087c (also inlined 3×) [V]
`a = max(last i: P[i] <= key, 0)`, `b = last i: P[i] <= key+tol` (none → 0, else n−1 if… see code);
scan i from a to b: candidates with `|key−P[i]| <= tol`; keep strict-min distance (ties → earlier);
stop after the first in-tolerance candidate with `P[i] > key`. Returns index (or −1).

### P1.8 Beat generation (0x1011a1e9c..0x1011a3838) [V]
Per-band latency table (ms), 6 doubles per segment, literal pool 0x1037e7c60: **{−30, −20, −3, −3,
−20, −3}** for bands 0..5; `maxoff = max = −3` (fmaxnm seeded with −DBL_MAX).
Sliding window of NB = 32 beats = 128 quarter steps, snap groups of G quarter steps (A.c):
```
srms = sr·0.001; L = srms·f64(A.iv); d11 = A.pos (+L repeated A.band times while < end) ; d10 = d11
r = findNearPos(P, trunc(d11), tolS = max(sr/20, trunc(L/8)))   // returns P[idx]; caller tests the POSITION's sign (tbnz w0 @0x1011a20e8)
r>=0: idx[0]=band(r); d11 = P[r]; d10 = P[r] + off[band]·srms   else d10 += maxoff·srms
quarter = L/4 (fixed for the segment)
loop beats: 4× { d11 += quarter; q++; idx[q] = -1;
                 if q % G == 0: snap d11 to findNearPos(trunc(d11), tolS) (if found, idx[q] = its band) }
  when q == 128 (window full):
     off = off[idx[128]] (maxoff if not 0..5);  Lw = fma(off, srms, d11−d10) · (1/32);  iv = f32(Lw·1000·(1/sr))
     first window only: back-fill beats d10 − Lw·(A.band+1 .. 1) (fmsub, trunc; skipped if < last out pos),
                        push d10 (flag 1, band idx[0]); push 16 beats d10 += Lw (band idx[4i] on group boundaries)
     out[last].iv = iv; push 4 beats from f64(out[last].pos) += Lw
     d10 = out[n−17].pos;  q -= 16;  idx[64..q] = idx[80..q+16]
  at segment end (d11 >= end): partial window with Lw = fma(off,srms,d11−d10)·4/q, same pushes
     for remaining beats; then fill d10 += Lw while < end.
```
Exact counters (`[sp,0x128]` bookkeeping, emission conditions) are in the code (`path1`).
w27 = index of the first pushed beat with a valid band 0..5 at a group boundary (or the anchor),
`[sp,0x190]` = the last such beat (−1 if none after the first).
Finally `out[last].iv = f32(Lw / srms)`.

### P1.11 gapCorrect(vec, total, first=w27, last=[0x190]) @0x1011ade6c, numbering [V]
```
f=max(first,0); l = last<0 ? n−1 : last; step = (pos_l − pos_f)/(l−f)  (f64)
k = trunc(pos_f/step); x = pos_f − step·frintz(pos_f/step) (fmsub)
iv = f32(step / (sr·0.001));  vector cleared, then pushed: k+1 beats, l−f beats, trunc((total−pos_l)/step)
beats, each trunc(x), x += step (f64 accumulation); [k].flag=1,[k].band=band_f; [k+l−f].band=band_l
```
**⇒ the path-1 grid is a pure arithmetic progression through the first and last valid beats.**
`bpm1 = f32(60000.0f / iv)` (stored BIA+0x28). Beat-in-bar: `a` = last index with pos <= (pre-
gapCorrect out[w27].pos) (or 0); `c = ((4 + (a/4)·4 − a + i) % 4) + 1` → beat a is "1".
Beats with `pos < 0 || pos > total` are erased afterwards.

## P2 — Path 2 (variable tempo), 0x1011a3eec..0x1011a79f4
Note: segAdjust in path 2 is passed the BeatInfoAnalyzeInfo, i.e. it scores against the *path-1-filtered*
info list, while the beat walk snaps to path 2's own list (sp+0x418) [V call args].

Source: static disasm only (ba2r.s = raw `[sp,#]` operands; line numbers ~3 below ba2c.s).
Tags: [V] read directly from the asm; [A] assumed or inferred.
All `fprintf`/`fwrite` debug blocks are guarded by `*(FILE**)[sp,0x80] != NULL`. They are skipped and not described,
with one exception: 0x1011a7960..79e4 always prints "区間情報" plus every entry of C to **stdout**
(puts + fprintf(stdout)). That is output only and has no side effects on the data.
The `nanosleep({0,0})` calls inside the loops are just thread yields. Ignore them.

### P2.0. Conventions / helpers

```
k      = [sp,0xb0]  = f64(sr) * 0.001                 (f64; set in path 1 @0x1011a0dc8)        [V]
SR     = [sp,0x40]  = f64(sr)                          (path 1 @0x1011a1080)                    [V]
TOTAL  = [sp,0xfc]  = w3 (total samples, int)
W4=[sp,0x100]=w4 (4)   W5=[sp,0x104]=w5 (16)   K=[sp,0x54]=w4+w5+w6 (32)
L      = vector<BeatInfo> at sp+0x418/0x420/0x428  (pristine input copy; path 2 MODIFIES it in place)
C      = vector<BeatInfo> at sp+0x3e8/0x3f0/0x3f8  (segment list; starts empty)
OUT2   = vector<BeatInfo> at sp+0x430/0x438/0x440  (path-2 beat list; starts empty)  [A: empty at entry; nothing in path 2 clears it]

tol(r: f32) -> f32 = f32( fminnm( f64(r) * 0.04 /*0x3fa47ae147ae147b*/, 20.0 ) )
in(x, r)  = (r - tol(r)) < x  &&  x < (r + tol(r))         # f32 sub/add, both STRICT   [V] (fcmp/fccmp ...,0,gt ; b.lt)
near3(v, r) = in(v, r) || in(v+v, r) || in(v*0.5f, r)       # tested in exactly this order, f32
erase(it) = memmove + end -= 24; the loop iterator does NOT advance after an erase   [V everywhere below]
bin400(iv)  = fcvtzs_i32( 600000.0 / f64(iv) + 5.0 ) / 10   # C signed division (trunc). 600000 = 0x41224f8000000000
bin4000(iv) = fcvtzs_i32( 6000000.0 / f64(iv) + 5.0 ) / 10  # 6e6 = 10^1 * 600000 via __exp10(1.0) [A: exp10(1)==10.0 exactly]
```
Every `fcvtzs` truncates toward zero. Every histogram argmax is "first max": the scan runs upward, updates only on a
strictly greater count, starts from best=0 and idx=-1, so an all-zero histogram gives -1.  [V]

BeatInfo layout (24 B): +0 i32 pos, +4 f32, +8 f32 interval_ms, +0xc i32, +0x10 i32, +0x14 u8, +0x15..0x17 padding.
Path 2 copies stack garbage from sp+0x3e2/0x3e4 into the padding bytes, which is irrelevant.

Entry: 0x1011a3edc requires `[sp,0x38] (64-bit) >= 1`. If that fails, the code jumps to the return at 0x1011a46d8 with s8 = 0.
Otherwise it calls `judgeHendouDynamicPeak(this)` with x0 = this and no other arguments.  [V]

### P2.1. Band reference intervals (0x1011a3eec..0x1011a4040)  [V]
`band(b) = b.+0xc >> 8` (arithmetic shift).
```
if L empty: return 0.0f                      # 0x1011a3f04 -> 0x1011a46d4 (s8=0). NOTE [sp,0x70] is NOT written in this case
[sp,0x70] = judgeHendouDynamicPeak return (w0, int)      # 0x1011a3f08, read later by the decision region @0x1011a95ec
bandIv = vector<f32>()  (at sp+0xa60, reused scratch)
for b in L (in order):
    s = band(b)
    if s >= size(bandIv) (signed 32-bit compare):  resize(bandIv, s+1, 0.0f); bandIv[s] = b.iv
    elif bandIv[s] == 0.0f:
        find the first j in (s, size-1] with bandIv[j] != 0      # scans upward; no store if none is found
        if found and near3(b.iv, bandIv[j]): bandIv[s] = b.iv
    # else: the slot is already set, so the first interval stays
```

### P2.2. Drop leading empty bands (0x1011a4044..0x1011a4108)  [V]
```
nb = size(bandIv)
i0 = 0
while i0 < nb and bandIv[i0] == 0:  erase every b in L with band(b)==i0;  i0++
if i0+1 >= nb: goto 4      # only one band remains (or none); go free bandIv
```

### P2.3. "連続しないBPM区間削除" band-run filter (0x1011a410c..0x1011a443c)  [V]
State: `st` = run start band (w22), `ref` = s12, `cnt` = w26, `pref` = s11 (starts 0.0f), `pcnt` = w23 (starts 0).
`eraseBands(a,b)` erases every beat of L whose band is in [a,b), one band at a time with a full rescan of L each time.
```
st = i0; ref = bandIv[st]; cnt = 0; pref = 0; pcnt = 0; i = st+1
loop while i < nb:
    v = bandIv[i]
    if v == 0:  eraseBands(i, i+1); i++; continue
    if near3(v, ref):               # MATCH
        cnt++; ref = v; i++; continue
    # NO MATCH
    if cnt >= 2 and (cnt >= 8 or not near3(v, pref)):     # ACCEPT the run
        pref = ref; pcnt = cnt; st = i; ref = v; cnt = 0; i++; continue
    # REJECT the run (cnt <= 1, or 2..7 and v is near pref)
    if st < i: eraseBands(st, i)
    st = i
    if pcnt != 0:  ref = pref; cnt = pcnt           # resume the previous accepted run (pref, pcnt kept)
    else:          ref = bandIv[i]; cnt = 0
    # re-test the SAME i (no i++); restart case: v matches itself, so cnt becomes 1   (quirk)
end: if pcnt != 0 and cnt <= 0 and st < i_end: eraseBands(st, i_end)
```
(`cnt>=2` is `cmp w26,1; b.gt`, and `cnt>=8` is `cmp w26,7; b.hi`.)  Then bandIv is freed (0x1011a443c).

### P2.4. "8個以上連続しない値を消去" beat-run filter on L (0x1011a4510..0x1011a4790)  [V]
This uses the same scheme on individual beats, with thresholds 8 and 32:
```
if L empty: return 0.0f                       # 0x1011a451c
if size(L)==1: skip
rs = 0 (run start index), cur = 1, ref = L[0].iv, cnt = 0, pref = 0.0f, pcnt = 0
while cur < size(L):
    v = L[cur].iv
    if near3(v, ref): cur++; cnt++; ref = v; continue
    if cnt >= 8 and (cnt >= 32 or not near3(v, pref)):   # ACCEPT
        rs = cur; cur++; pref = ref; pcnt = cnt; cnt = 0; ref = v; continue
    # REJECT: erase L[rs:cur) in one range (memmove), then cur = rs
    if pcnt != 0: ref = pref; cnt = pcnt                 # re-test L[rs] against pref
    else:         ref = L[rs].iv; cnt = 0                # re-test L[rs] against itself, so cnt becomes 1 (quirk)
end: if pcnt != 0 and cnt <= 7 and rs != cur: erase L[rs:end)
```
(`cnt>=8` is `cmp w23,7; b.gt`, and `cnt>=32` is `cmp w23,0x1f; b.hi`.)

### P2.5. Change-point list C (0x1011a4854..0x1011a4ea0)  [V]
`hist` is int[400] (new[] 0x640). n = |L| (fixed). `s13` = previous bin interval (starts 0.0f).
```
i = 0
while i < n:            # loop-head test is (i == max(i,n)) -> stop
    prev = s13 = s12                    # s12 from the previous iteration (0.0f at start)
    zero hist
    hist[bin400(L[i].iv)]++             # NO range check on this first one
    for j in i+1 .. n-1:
        if L[j].pos - L[i].pos > 8*sr: break           # i32, strict >
        v = trunc(600000/f64(L[j].iv)+5.0); if (u32)(v+9) < 4009: hist[v/10]++
    kbin = argmax400(hist)             # first max
    if kbin == -1: i++; continue       # (this does not update prev)
    s12 = (kbin==0) ? prev : f32(60000.0f / f32(kbin))       # f32 division (scvtf + fdiv s)
    if near3(s12, prev): i++; continue                        # same tempo as the previous window
    # new tempo found
    first = first j in [i, n) with bin400(L[j].iv) == kbin    (bin without range check), else -1
    best = first
    t = tol(s12)
    for c in [0.5f*s12, s12, s12+s12]:                        # in this order
        bHi = fcvtzs(60000.0f / ((t + 0.5f) + c)); bLo = fcvtzs(60000.0f / ((0.5f - t) + c))   # f32, this exact op order
        if bHi < bLo and i < n:
            for b in [bHi, bLo):
                jb = first j in [i, n) with bin400(L[j].iv) == b, else -1
                if best > jb and jb != -1: best = jb          # can only decrease; stays -1 if first == -1
    if best < 0 or first < 0: i = best + 1; continue          # practically unreachable; i becomes 0 if best = -1
    e = copy of L[best];  e.iv(+8) = L[first].iv               # +0,+4,+0xc,+0x10,+0x14 come from L[best]
    C.push_back(e)
    i = best + 1
```

### P2.6. Refine C (0x1011a4ea0..0x1011a5370)  [V]
`h4` = int[400], `h40` = int[4000] (new[] 0x3e80).
```
c = 0
while c < |C|:
    m = |C|
    win = (c == m-1) ? TOTAL : C[c+1].pos - C[c].pos         # last window = TOTAL itself (not TOTAL-pos)
    j = first index in L with L[j].pos == C[c].pos  (exact)
    if not found: (hist arrays keep stale data, which is UB; assume it never happens) [A]
    zero h4; h4[bin400(L[j].iv)]++ (unchecked)
    for q in j+1..|L|-1: if L[q].pos - L[j].pos > win: break; v=...; if (u32)(v+9)<4009: h4[v/10]++
    kb = argmax(h4); if kb < 0: c++; continue
    zero h40; h40[bin4000(L[j].iv)]++ (unchecked)
    for q in j+1..: same window break; v = trunc(6e6/f64(iv)+5.0); if (u32)(v+9) < 40009 /*0x9c49*/: h40[v/10]++
    lo = max(fcvtzs((f64(kb)*10 - 10)/1.0), 0)    # fnmsub d = kb*10 - 10
    hi = min(fcvtzs((10 + f64(kb)*10)/1.0), 4000)  # fmadd
    if lo >= hi: c++; continue
    k2 = argmax(h40[lo:hi]) (first max, absolute index); if k2 < 0: c++; continue
    C[c].iv = f32(600000.0 / f64(k2)); C[c].+4 = 0; C[c].+0xc = 4
    if c >= 1 and near3(C[c].iv, C[c-1].iv)     # in(new, prev) uses lo<new && new<hi (fcmp lo,new; fccmp hi,new,4,lt; b.gt)
        erase C[c]; c = c-1; continue            # re-process the PREVIOUS entry (no increment)
    c++
```

### P2.7. Per-segment offset table (0x1011a5380..0x1011a54b0)  [V]
vector of m = |C| elements, 48 B each, at sp+0xa60. Each element holds f64[6] = { -30.0, -20.0, -3.0, -3.0, -20.0, -3.0 }
(constants from 0x1037e7c60/0x1037e7c70 plus `fmov v0.2d,-3.0`). **Nothing in path 2 writes the table after this**
(segAdjust does not receive it), so it is a per-band offset in ms indexed by band id 0..5. Max over it = -3.0.
The decision region frees it at 0x1011a79f0, but the pointer stays in [sp,0xa60].

### P2.8. bandval (0x1011a54b4..0x1011a5574)  [V]
`bandval` = vector<int> at sp+0x860. For each b in L: s = band(b); grow to s+1 (fill 0); if bandval[s]==0: bandval[s] = (u8)(b.+0xc).

### P2.9. "近い値調整" near-duplicate removal in L (0x1011a5578..0x1011a56ec)  [V]
```
p = 1 (index into L, persistent across c); prevPos = L[0].pos; prevC = L[0].+0xc
for c in 0..|C|-1:
    end_c = (c == |C|-1) ? TOTAL : C[c+1].pos
    thr = fcvtzs( f64( C[c].iv * f32(sr) ) * 0.000125 )     # f32 mul, then f64 mul; 0x3f20624dd2f1a9fc = 0.000125 (1/8 beat)
    while p < |L| and L[p].pos < end_c:
        if |prevPos - L[p].pos| >= thr:  prevPos=L[p].pos; prevC=L[p].+0xc; p++
        elif bandval[prevC>>8] < bandval[L[p].+0xc>>8]:   # strict <
            erase L[p-1]; prevPos=L[p-1].pos; prevC=L[p-1].+0xc     # p now refers to the old p+1
        else: erase L[p]                                        # prev unchanged
```
bandval is freed afterwards.

### P2.10. Representative BPM s8 (0x1011a57ac..0x1011a5818 and loop 0x1011a7464)  [V]
```
mC = |C|
if mC < 1: s8 = 0 -> (0x1011a593c) -> 0x1011a7458: return 0.0f   # PATH 2 EMPTY: analyze returns 0, the path-1 result is dropped
best = (mC==1) ? TOTAL : C[1].pos           # quirk: segment 0 length is NOT minus C[0].pos
if best < 1: best = 0; s8 = 0.0f  else: s8 = 60000.0f / C[0].iv
for i in 1..mC-1: len = ((i==mC-1)?TOTAL:C[i+1].pos) - C[i].pos; if len > best: best=len; s8 = 60000.0f/C[i].iv   # strict >, first max
```
At 0x1011a5948: `stp s15, s8, [sp,0x34]` stores **[sp,0x34] = s15 (path-1 BPM, from 0x1011a397c)** and **[sp,0x38] = s8**.
These are reloaded at 0x1011a726c as `ldp s11, s10, [sp,0x34]`. So s11 = path-1 BPM and s10 = path-2 representative BPM.
s10 is computed from C **before** segAdjust.

### P2.11. segAdjust call (0x1011a5948..0x1011a598c)  [V]
```
arr = new int[4K+1]            # (K<<2)|1 ints, x27 / [sp,0x158]
mC0 = |C| (saved in [sp,0x78]; this is the segment-loop bound even if segAdjust changes |C|)
segAdjust(this, info=[sp,0x68], &C, TOTAL)
```
segAdjust writes C[i].pos, .iv (f32), .+0xc and .+0x10 (stp at 0x1011ade38). In the loop below:
**C[c].+0xc = "snap modulus" Q (quarter-steps)** and **C[c].+0x10 = S = beat-skip/backfill count**. Step 6 had set +0xc=4.

### P2.12. Segment beat generation (0x1011a5990..0x1011a7240)  [V unless noted]
Constants: tolS = sr/20 (i32 signed: smull 0x66666667 >>35), invK = 1.0/f64(K), invSR = 1.0/SR.
Pushed BeatInfo: `{pos=trunc(x), +4=0, +8=s13, +0xc=0, +0x10=band, +0x14=flag}`. Backfill and tail beats are pushed
with band=-1 (d15 = 0xffffffff00000000 stored at +0xc).
`fidx` = [sp,0x190] starts at -1. It is set once, to |OUT2|-1 right after the first push of a beat with band in 0..5
(anchor or forward beats only).
```
segFirst = 0 (w26)
for c in 0..mC0-1:
    segEnd = f64( (c==mC0-1) ? TOTAL : C[c+1].pos )
    base   = |OUT2|                                   # [sp,0x130]
    lastP  = |OUT2| ? OUT2.back().pos : 0             # [sp,0x11c] (int; via f64 then trunc)
    s13 = C[c].iv;  d10 = k * f64(C[c].iv)            # beat interval in samples
    x = f64(C[c].pos)
    S = C[c].+0x10; if S >= 1: n=1; do { x += d10; cont = (x < segEnd) && (n < S); n++ } while cont    # adds 1..S steps
    off = offs[c]; offMax = max(off[0..5]) (= -3.0, fmaxnm from -DBL_MAX)
    Q = C[c].+0xc
    arr[0] = -1
    q8 = fcvtzs(d10 * 0.125)                          # [sp,0x160]
    tol = max(tolS, q8)                               # csel gt
    r = findNearPos(this, L, fcvtzs(x), tol, &idx)    # returns L[idx].pos or -1 (findNearPos itself is specified separately)
    if r >= 0:  arr[0] = L[idx].+0x10;  cur = f64(r);  start = off[L[idx].+0x10]*k + f64(r)   # band index NOT range-checked here
    else:       cur = x;                start = x + offMax*k
    if c == 0: segFirst = fcvtzs(start)
    qstep = d10 * 0.25                                 # fixed for the whole segment
    qi = 0                                             # quarter index (w19 / x24)
    if cur >= segEnd: continue                         # segment emits NOTHING
    loop:
      repeat 4 times:                                  # one beat = 4 quarters
        cur += qstep; qi++; arr[qi] = -1
        if qi % Q == 0:                                # (sdiv/msub; Q==0 -> remainder = qi)
            SNAP: t = fcvtzs(cur)
               lo = last index with L.pos <= t (binary search, mid = lo+(hi-lo)/2 trunc), -1 -> 0
               hi = last index with L.pos <= t+tol, -1 -> |L|-1
               if lo > hi: no snap
               scan i = lo..hi: d=|t-L[i].pos|; skip if d>tol; take i if d < best (strict); stop after the first L[i].pos > t
               if found and L[i].pos >= 0: cur = f64(L[i].pos); arr[qi] = L[i].+0x10
        # qi%4==0 && qi%Q!=0: the code runs the same search but discards it (writes only [sp,0x660])
      if qi % (4K) == 0:  BLOCK_END(); (see below)
      if cur >= segEnd: SEG_END(); break
```
**BLOCK_END** (0x1011a6060), with qi = 4K:
```
o = (arr[qi] in 0..5) ? off[arr[qi]] : offMax
d10 = ((cur - start) + o*k) * invK                  # fmadd d0 = o*k + (cur-start)
s13 = f32(d10 * 1000.0 * invSR)                     # 0x408f400000000000 = 1000
if base + S >= |OUT2|:                              # anchor not yet emitted
    if S >= 0:  for m = S+1 down to 1: p = fcvtzs(start - d10*f64(m)) (fmsub); if p >= lastP: push(p, band=-1, flag 0)
                base = base + P - S   where P = number of pushed backfill beats   (exact asm: w23 += first?(pushed?1:0):(pushed?0:-1))
    push(fcvtzs(start), band=arr[0], flag=1);  if arr[0] in 0..5 and fidx<0: fidx=|OUT2|-1        # ANCHOR
if not (base + W5 + S < |OUT2|) and W5 >= 1:        # forward beats not yet emitted
    x = start; for j in 1..W5: x += d10; if x >= segEnd: break
        bnd = ((4j) % Q == 0) ? arr[4j] : -1; push(fcvtzs(x), bnd, 0); if (4j)%Q==0 && bnd in 0..5 && fidx<0: fidx=|OUT2|-1
OUT2.back().iv = s13                                 # overwrite the interval of the last beat
if W4 >= 1:
    x = f64(OUT2.back().pos); qq = 4*W5+4
    repeat W4: x += d10; if x >= segEnd: break; bnd = (qq%Q==0)?arr[qq]:-1; push(...same fidx rule...); qq += 4
start = f64(OUT2[|OUT2| - W5 - 1].pos)               # window slides by W4 beats
qi = qi - 4*W4
if 4*W5 <= qi:  for j in 4*W5 .. qi (inclusive, ascending): arr[j] = arr[j + 4*W4]
```
**SEG_END** (0x1011a68e4), reached when cur >= segEnd with qi not at a block end:
```
if qi % (4K) == 0 or qi in [-3..3]: goto TAIL (using the current start/d10/s13)
q4 = qi/4 (trunc)
if base + S >= |OUT2|:                       # anchor missing
    o = (arr[qi] in 0..5)? off[arr[qi]] : [sp,0x108](=offMax unless changed below)
    d10 = ((cur-start) + o*k) * 4.0 / f64(qi);  s13 = f32(d10*1000*invSR)
    backfill + anchor exactly as in BLOCK_END (same lastP, same base update, same fidx rule)
if not (base + W5 + S < |OUT2|):
    if arr[qi] in 0..5: [sp,0x108] = off[arr[qi]]
    d10 = ((cur-start) + [sp,0x108]*k) * 4.0 / f64(qi); s13 = ...
    if W5 >= 1: forward loop exactly as in BLOCK_END (j=1..W5 from start, Q/arr[4j] bands, fidx rule)
x = f64(OUT2.back().pos)                     # note: NO OUT2.back().iv overwrite here
repeat (q4 - W5) times (if > 0), qq from 4*W5+4 step 4: x += d10; if x>=segEnd: break; push(fcvtzs(x), (qq%Q==0)?arr[qq]:-1, 0) + fidx rule
TAIL: x continues as above (or x=start for the direct TAIL entry): while x < segEnd: x += d10; if x >= segEnd: break; push(fcvtzs(x), -1, 0)
```
(For the direct TAIL entry, the start position itself is not pushed.)
After all segments (0x1011a7240): `if OUT2 nonempty: OUT2.back().iv = f32(d10 / k)`. This is an f64 division,
different from the `d10*1000*invSR` used for s13. Then `delete[] arr`.

### P2.13. gapCorrect(OUT2) (0x1011a73cc) and bar numbering
The call passes x1=&OUT2. x0 and w2 are not set before the call (x0 is stale after `operator delete[]`), and the callee reads only x1. [V]
Post-processing (0x1011a73d0..0x1011a75d4) [V]:
```
M = max(W4, 4)                              # csel gt
n = |OUT2|
if n == 0: kk = -1 else: kk = last index with OUT2.pos <= segFirst (binary search as above); if kk == -1: kk = 0
if n >= 1 and kk >= 0:  r = kk % M (C); for i in 0..n-1: OUT2[i].+0xc = ((M - r + i) % M) + 1     # beat-in-bar 1..M, OUT2[kk] gets 1
erase every OUT2 beat with pos < 0 or pos > TOTAL (strict >), in place, no advance after an erase   # this runs AFTER the numbering
```
The block that counts OUT2 by .+0x10 (0..5) at 0x1011a7690 is debug-only (inside `cbz x3`).

### gapCorrect(vector<BeatInfo>& v, int) @0x1011ae74c — full semantics [V]
Works on pointers p0..p3 (consecutive). Each is advanced only while != end, and the loop runs while all four are != end (needs >= 4 beats).
```
loop:
  a,b,c,d = p0.pos,p1.pos,p2.pos,p3.pos (i32)
  g0=f64(b-a), g1=f64(c-b), g2=f64(d-c); mx=fmaxnm(g0,g2); mn=fminnm(g2,g0)
  if g1/mx > 1.1:                                            # middle gap too long
     if mx==g0 and (g1-mx)/(mx-mn) < 4.0:  p2.pos = b + fcvtzs(mx)
     elif mn==g0 and (g1 + mx*3.0 /*fmadd*/) > mn*5.0:       # insert one beat
         p2.pos = b + fcvtzs(mn); if p2.pos + fcvtzs(2*mn) < d:  v.insert(p2, copy of *p2 with pos = b + fcvtzs(mn+mn))
     else: T=f64(d-a); s=(g1+g0+g2)/mx      # fadd order: (g1+g0)+g2
         if s < 3.3: p1.pos=a+fcvtzs(T*(1/3)); p2.pos=a+fcvtzs(T*(2/3))     # 0x3fd5555555555555 / 0x3fe5555555555555
         else: p1.pos=a+fcvtzs(T*0.25); p2.pos=a+fcvtzs(T*0.5); v.insert(p2, copy of *p2 with pos=a+fcvtzs(T*0.75))
  elif g1/mn < 0.9:                                          # middle gap too short (0x3feccccccccccccd)
     if mn==g0 and (mn-g1)/(mx-mn) < 4.0:  p2.pos = b + fcvtzs(mn)
     elif mx==g0 and (g1 + mn*4.0) < mx*4.0:  q=b+fcvtzs(mx); if q < d: p2.pos=q else erase(p2)
     else: s=(g1+g0+g2)/mn
         if s <= 2.7 /*0x400599999999999a*/: p1.pos = (a+d)/2 (C trunc); erase(p2)
         else: T=f64(d-a); p1.pos=a+fcvtzs(T*(1/3)); p2.pos=a+fcvtzs(T*(2/3))
  # else (1.1 >= ratio and ratio2 >= 0.9): nothing
  p0 = p0+1 (if != end); recompute p1..p3 from p0
```
Comparison details: `> 1.1` is b.le (else branch); `>= 0.9` means no change; `< 4.0` is b.ge (else); `> 5mn` is fccmp ...,4,eq and b.gt; `< 4mx` is fccmp ...,0,eq and b.lt;
`< 3.3` is b.lt; `<= 2.7` is b.le. All of this is f64. The integer adds are i32.
Quirks [V]: (1) `insert` (0x1011421f4, `insert(const_iterator, const T&)`) puts the new beat **before p2**, even though its pos is larger than p2's,
so the order breaks. (2) After an insert p0 is not reloaded, so if the vector reallocates p0 dangles (UB). The non-reallocating behaviour is
"next p0 = old p1 (by index)" [A]. (3) After erase(p2), p0 = p2-2 (= old p0), then +1.
The function is equivalent to BA1 gapCorrect(vec,int) (0x10119c6xx): same constants, and the instruction diff is only extraction artefacts. [A, high confidence]

### P2.14. State at 0x1011a79f4 (handoff)
- **OUT2 (sp+0x430)** = path-2 beat list. Fields: +0 pos, +4 = 0, +8 interval ms, +0xc = beat-in-bar 1..M, +0x10 = band (0..5) or -1, +0x14 = 1 for segment anchors. [V]
- **s10 = [sp,0x38]** = representative BPM (step 10). **s11 = [sp,0x34]** = path-1 s15. [V]
- **[sp,0x70]** = judgeHendouDynamicPeak return (written only when L was non-empty, but empty L returns earlier anyway). [V]
- **[sp,0x190]** = index in OUT2 of the first anchor/forward beat with a valid band, or -1. It is computed BEFORE gapCorrect and the erase, so it can be stale. The decision region reads it at 0x1011aa02c/0x1011aa0e4, but it also writes it at 0x1011a7da0 (check whether that write is conditional). [V store, A use]
- C (sp+0x3e8) is still alive (post-segAdjust segments). L (sp+0x418) was modified by steps 2, 3, 4 and 9. [sp,0xa60] holds a freed pointer.
- Registers: the unconditional stdout print loop leaves x19=stdout, x20=C.end, w21=0x476a6000, x22=fmt (then reloaded = this @0x1011a7a04).
  Nothing else in path 2 is intended for the decision region [A]. d8 is zeroed at 0x1011a79f8.
- The early returns from path 2 all return **0.0f**: L empty (0x1011a3f04 / 0x1011a451c), or C empty (0x1011a7458). In each case analyze returns 0 even if path 1 succeeded. [V]

### P2.15. BeatInfo field semantics found here
- +0xc in L: `>>8` = band group (steps 1-4, 8), low byte = priority value (bandval: the beat in the group with the larger bandval wins near-duplicates, step 9).
  In C: set to 4 by step 6, then by segAdjust; used as the snap modulus Q. In OUT2: beat-in-bar.
- +0x10 in L: band id 0..5 (indexes the 6-entry offset table; debug "band%d"). In C (after segAdjust): skip/backfill beat count S.
- +0x14: 1 = segment anchor in OUT2 (copied through from L in C).
- +4: OUT2 and C (step 6) set it to 0; step 5 copies it from L.

### P2.16. Differences vs BA1 (0x1011987ac..0x10119beac)
- BA1 works on the info list **in place**. BA2 path 2 works on the pristine copy at sp+0x418 (path 1 already consumed the in-place list).
- BA1 enters this code only when a bool flag argument (arg8) is set, otherwise it runs the histogram path (≈ BA2 path 1). BA2 runs path 1 first,
  then runs path 2 when [sp,0x38] >= 1, and calls judgeHendouDynamicPeak first.
- Same in both: thresholds (1/7 for bands, 7/31 for beats), 8·sr window, 4009/40009 bin guards, 0.000125 dedupe factor, the offset table at
  0x1037e7c60, 0.125/0.25/4.0/1000 constants, segAdjust/findNearPos/gapCorrect(vec,int) call pattern. BA1 has the same "segment 0 length = C[1].pos" quirk.
  Normalized diff similarity is 0.81; I found no constant changes. A line-by-line semantic diff of the segment loop was NOT done [A].


## D — Decision region 0x1011a79f4..0x1011acf90 and judgeHendouDynamicPeak @0x1011ae2fc

Source: a raw-operand disassembly (`[sp,0x..]` operands) of this region. All stack slots below are RAW sp
offsets (verified against it; in this region r2's var names happen to equal sp offsets except
var_34h8=0x348, var_e0h0=0xe00, var_d8h0=0xd80, var_c8h0=0xc80).
Tags: [V] verified from asm, [A] assumed/inferred.

Notation
- `this` = BIA (x22, reloaded from [sp,0x1a0]; NOTE [sp,0x1a0] is overwritten as scratch at 0x1011aadcc,
  0x1011ab2f8, 0x1011ac9ec — `this` is not needed after 0x1011aa920 except via those reloads, which happen
  before the overwrite [V]).
- B2 = path-2 beat vector (sp+0x430/0x438), B1 = path-1 beat vector (sp+0x448/0x450).
- bpm1 = f32 slot [sp,0x34] (= s11), bpm2 = f32 slot [sp,0x38] (= s10). Spilled by `stp s15,s8,[sp,0x34]`
  @0x1011a5948, reloaded `ldp s11,s10,[sp,0x34]` @0x1011a726c / 0x1011a8800 / 0x1011a8bb8 / 0x1011ab240 /
  0x1011aabe4 / 0x1011acf28 [V].
- sr = this->+4 (int). N = |B2| (int, `[sp,0x168]`).
- trunc = fcvtzs, rnd = fcvtas/frinta (round half away from zero), DBL_EPS = 0x3cb0000000000000 = 2.220446049250313e-16,
  FLT_EPS = 0x34000000 = 1.1920929e-07.
- ARM fused: FMADD d=a+n*m, FMSUB d=a-n*m, FNMSUB d=n*m-a.
- "4x2 sum" = the clang reduction used for every vectorised f64 sum here: when count>=8, 4 accumulators of 2
  lanes; element e goes to acc[(e%8)/2] lane e%2; after the main loop
  `t = ((acc0+acc1)+acc2)+acc3` (lane-wise; fadd is commutative so operand order is irrelevant),
  then `faddp` = lane0+lane1, then the scalar tail (elements floor(count/8)*8..count-1) added sequentially
  `s = s + x`. When count<8 the whole sum is sequential from 0.0. Only matters where the summands are
  non-integers (flagged "ORDER MATTERS" below); sums of ints converted to double are exact.

------------------------------------------------------------------------------------------------
### D.0. Entry guard  @0x1011a79f4  [V]
```
s8 = 0.0f
if !(|bpm1| > FLT_EPS) || !(|bpm2| > FLT_EPS) || B2.empty() || sr == 0:   // fcmp ... b.le  (NaN -> fail)
    goto 0x1011a46d8      // frees locals, returns s8 = 0.0f
```
0x1011a46d8 only deletes sp+0x3e8/0x400/0x418/0x430/0x448 and returns `fmov s0,s8` [V]. `out` and `*hendou`
are NOT written on this path [V]. (`*other` was already cleared at 0x1011a0b78.)

------------------------------------------------------------------------------------------------
### D.1. Setup  @0x1011a7a34..0x1011a7d90  [V]
```
v3c8 = copy(B2)                         // vector<BeatInfo> sp+0x3c8
v3b0 = []                               // vector<BeatInfo> sp+0x3b0
for i in 0..N-1: v3b0.push({pos=B2[i].pos, f4=0(int 0 bits), f8=B2[i].f8, i0c=B2[i].i0c, i10=-1, u14=0})
lastPos = B2[N-1].pos  -> [sp,0x190];  lastF8 = B2[N-1].f8 (s12);  lastI0c (w28)   // (0 if N<1)
```
v3b0 is a scratch copy, never output (only resized in §8 and freed). [V]

**t[] = v390 (vector<double> N), beat time in seconds rounded to ms:** [V]
```
if N <= 2: all elements scalar formula
else:      first K = N - (N odd ? 1 : 2) elements via SIMD formula, remaining 1 or 2 via scalar formula
SIMD  : t[i] = frinta( (double)pos * (1000.0 / (double)sr) ) * 0.001
scalar: t[i] = frinta( ((double)pos * 1000.0) * (1.0 / (double)sr) ) * 0.001
```
(1000.0 = 0x408f400000000000, 0.001 = 0x3f50624dd2f1a9fc.) The two formulas can differ by 1 ulp before
frinta; only matters on exact .5 ms ties.

**Trim sizes** [V]
```
T  = N > 21 ? 20 : (N > 1 ? N-2 : 0)                 // w19
W  = N > 52 ? 36 : max(N,16) - 17                    // w20 -> [sp,0x124]
```
**Interval arrays** (all vector<double>(N), zero-init): v378=IV (working), v360=IV0 (pristine copy), v348=MA,
v330, v318=DD.
```
for i in 0..N-2 (if N>=2):  IV[i] = IV0[i] = fmadd(|t[i+1]-t[i]|, 1000.0, 0.5)  // fabd then FMADD (fused) ; SIMD uses fmla, same
                            MA[i] = 0
n2 = N - T                       // [sp,0x180]
w25 = n2 - 1                     // number of 2nd differences
if w25 >= 1: for i in 0..w25-1: DD[i] = |IV[i+1] - IV[i]|
```

------------------------------------------------------------------------------------------------
### D.2. Unstable-run detection on DD (threshold 11 ms)  @0x1011a7ee8..0x1011a7fe4  [V]
int arrays RS[32] @sp+0xdf0 (run start), RE[32] @sp+0xd70 (run end), CM[33] double @sp+0xc60 — all zeroed.
```
if w25 <= 0: w24 = 0; goto §5 (0x1011a907c)
nr = 0; prev = false
for i in 0..w25-1:
    hi = DD[i] > 11.0                       // strict, NaN -> false
    if hi:  if !prev: RS[nr] = i
            RE[nr] = i
    else if prev:
            if nr > 30: nr = 32 (nr+1 with nr==31); break     // stops scanning
            nr += 1
    prev = hi
// a run still open at the end is NOT counted (but RS/RE[nr] were written)
if nr < 1: w24 = 0; goto §5
```
[sp,0x158]=nr, [sp,0x128]=N-2, [sp,0x138]=N.

### D.3. Per-segment normalisation of IV  @0x1011a7fe8..0x1011a85e0  [V]
Segments between runs: seg0=[0,RS[0]-1], segk=[RE[k-1]+1, RS[k]-1], last=[RE[nr-1]+1, w25-1].
```
// seg 0
if RS[0] < 1: CM[0] = IV[0]
else: CM[0] = sum4x2(IV[0..RS[0]-1]) / (double)RS[0]           // ORDER MATTERS
      if |CM[0]| > DBL_EPS: r = 1.0/CM[0]; IV[0..RS[0]-1] *= r     // multiply by reciprocal, not divide
if RE[0] >= RS[0]: IV[RS[0]..RE[0]] = 1.0                      // memset_pattern16 with {1.0,1.0} @0x1037aef00
prevE = RE[0]
for k in 1..nr-1:
    s = RS[k]
    if s <= prevE+1: CM[k] = IV[prevE+1]
    else: c = s-prevE-1; CM[k] = sum4x2(IV[prevE+1 .. s-1]) / (double)c      // start value 0.0; ORDER MATTERS
          if |CM[k]|>DBL_EPS: IV[prevE+1..s-1] *= (1.0/CM[k])
    prevE = RE[k]; if RE[k] >= s: IV[s..RE[k]] = 1.0
// last segment
a = RE[nr-1]+1
if w25 <= a: CM[nr] = IV[a]
else: CM[nr] = sum4x2(IV[a..w25-1]) / (double)(w25 - RE[nr-1] - 1); if |CM[nr]|>DBL_EPS: IV[a..w25-1] *= 1/CM[nr]
Clast = CM[nr]   // [sp,0x140] holds it as a q temp; later overwritten by the w10 flag
```
**Segment stats** (vector<float> SD sp+0xa60, vector<int> SL sp+0x860, size nr+1): [V]
```
SD[0] = (float)(t[RS[0]] - t[1]);  SL[0] = RS[0]-1          // NOTE t[1], not t[0] (literal)
for j in 0..nr-2: SL[j+1] = RS[j+1]-RE[j]-1; SD[j+1] = (float)(t[RS[j+1]] - t[RE[j]+1])
SL[nr] = w25-RE[nr-1]-1;  SD[nr] = (float)(t[w25] - t[RE[nr-1]+1])
ref = argmax_j SL[j]  (first max wins over 0..nr-1; then ref = nr iff SL[nr] > max(SL[0..nr-1]) strictly); ref=max(ref,0)
Cref = CM[ref]
```
### D.4. Octave-aware de-normalisation of IV  @0x1011a86e8..0x1011a8c5c  [V]
Window test win(x) = (x>Cref*0.485 && x<Cref*0.515) || (x>Cref*0.6466666666666666 && x<Cref*0.6866666666666666)
 || (x>Cref*1.455 && x<Cref*1.52) || (x>Cref*1.94 && x<Cref*2.06)    (all strict; products f64 fmul)
consts: 0.485=0x3fdf0a3d70a3d70a, 0.515=0x3fe07ae147ae147b, 0.64666=0x3fe4b17e4b17e4b1, 0.68666=0x3fe5f92c5f92c5f9,
1.455=0x3ff747ae147ae148, 1.52=0x3ff851eb851eb852, 1.94=0x3fff0a3d70a3d70a, 2.06=0x40007ae147ae147b.
```
f = win(CM[0]) ? Cref : CM[0];       IV[0 .. RE[0]] *= f            // includes the run (now 1.0)
prevE = RE[0]
for k in 1..nr-1: f = win(CM[k]) ? Cref : CM[k];  if prevE < RE[k]: IV[prevE+1 .. RE[k]] *= f;  prevE = RE[k]
f = win(CM[nr]) ? Cref : CM[nr];  if w25 > RE[nr-1]+1: IV[RE[nr-1]+1 .. w25-1] *= f
```
(i.e. segments at ~1/2, ~2/3, ~3/2, ~2x of the reference segment's mean interval are mapped to the reference
scale; others restored. Unstable runs become 1.0*f.)

### D.4b. Multi-tempo-segment flag w24  @0x1011a8c60..0x1011a9060  [V]
vectors (size nr+1): SB f32 sp+0x660, SBR int sp+0x460, SE f32 sp+0x300, SS f32 sp+0x2e8.
```
tot = t[w25]; inv = 1.0/tot
for j in 0..nr:
    c = (float)CM[j]
    if |c| <= FLT_EPS: SB[j]=120.0f (0x42f00000); SBR[j]=120
    else:             SB[j]=60000.0f/c (0x476a6000, f32 div); SBR[j]=fcvtas(SB[j])
    SE[j] = |SB[j] - (float)SBR[j]|                       // f32
    SS[j] = (|tot| > DBL_EPS) ? (float)((double)SD[j] * inv) : 0.5f
maxE = max(SE[0..nr]); maxS = max(SS[0..nr])               // fmaxnm
minS = min(1.0f, min{SS[j] : SL[j] >= 17})                 // strict < update
distinct = exists i in [0,nr-1], j in (i,nr] with SL[i]>=17 && SS[i]>0.075f && SL[j]>=17 && SS[j]>0.075f && SBR[i]!=SBR[j]
w24 = (maxE < 0.2f) && (maxS < 0.65f) && (minS > 0.075f) && ((maxS-minS) < 0.55f) && distinct
```
f32 consts: 0.075f=0x3d99999a, 0.2f=0x3e4ccccd, 0.65f=0x3f266666, 0.55f=0x3f0ccccd. SD/SL/SB.. freed.

------------------------------------------------------------------------------------------------
### D.5. Stable-tempo estimate  @0x1011a907c..0x1011a9480  [V]
(entered from §2 shortcuts with w24=0 and IV un-normalised, or from §4b)
```
d8 = (double)bpm2; d13 = 60.0 / d8            // spb2 (s)
M  = N - W - 1                                 // w19
for i in 0..M-1:  cnt = (i+16 < N) ? 16 : N-i-1
                  if cnt>=1: MA[i] = (0.0 + IV[i] + IV[i+1] + ... sequential) / (double)cnt
minLen = min(N,37);  L = max(w25,1)
// longest run (strictly longer wins; first on ties) of consecutive j in [0,L) with NOT(DD[j] > thr), length >= minLen
for thr in (11.0, 20.0, 30.0):
    if n2 <= 1: (thr=11,20 -> len=0); for thr=30 -> goto FALLBACK_SPB
    best = longest_stable_run(thr);  if best.len != 0: mean = best.sum / best.len; goto HAVE_MEAN
    // best.sum = sequential IV sum over the run (fadd d2 = IV + d2)
if none found -> FALLBACK_MEDIAN
FALLBACK_SPB (n2<=1 at thr30, 0x1011a9b70): mean = d13 * 1000.0
FALLBACK_MEDIAN (0x1011a96c8): a = IV[0..max(w25,1)-1] copied into vector of size w25; sort descending
    (selection-swap: for i<j, if a[i] < a[j] swap; only if n2>=3);
    mean = (w25 odd && w25>0) ? a[w25/2] : (a[w25/2-1] + a[w25/2]) * 0.5     // w25/2 truncates to 0
HAVE_MEAN (0x1011a9280): mstab = mean  (f64, ms)  -> [sp,0x170]
```
**Deviation & irregularity flag w10** [V]
```
if M >= 1:
   dev[i] = |MA[i] - mstab| -> v330;  S = sum4x2(dev)                 // ORDER MATTERS
   den = ((double)N - (double)W) + (-1.0)
   mad = S / den
   inv = 1.0/mstab; cnt=0; Sin=0.0
   for i in 0..M-1:
      x = MA[i]
      if |x| <= DBL_EPS: Sin += dev[i]; cnt++
      else: r = (mstab/x < 1.0) ? x*inv : mstab/x ; if r < 1.05 (0x3ff0cccccccccccd): Sin += dev[i]; cnt++
   pct = (cnt*100.0)/den
   if cnt != 0 && pct > 70.0: mad = Sin / cnt
else: mad = 0
// long stable runs fraction
lsum = 0; run = 0
if n2 > 1: for j in 0..L-1: if DD[j] > 11.0: { if run > 23: lsum += run; run = 0 } else run++
                                  // trailing run never counted
r = (double)lsum / (double)N
w10 = (mad >= 2.25 && r <= 0.19) || (mad > 1.56 && r < 0.057)     // [sp,0x140] = w10
```
(0.19=0x3fc851eb851eb852, 1.56=0x3ff8f5c28f5c28f6, 0.057=0x3fad2f1a9fbe76c9; NaN mad -> goes to r test of
first clause.) **This w10 is the "var_140h" of the final OR. The value written at 0x1011a1f78 is dead
(overwritten at 0x1011a82a8 as q 1.0 temp, later as CM temp, finally `str w10,[sp,0x140]` @0x1011a97ec).**

### D.6. Refined BPM s8 (used only by §7)  @0x1011a94f4..0x1011a97d0  [V]
```
s9 = frinta(bpm2) (f32)
s8 = ((double)s9*1.0005 < (double)bpm2 || (double)s9*0.9995 > (double)bpm2) ? bpm2 : s9   // NaN -> bpm2
sb = 60000.0 / mstab   (f64);  b = (double)s8
if   b*1.98 <= sb <= b*2.02 : if !(s8 > 90.0f): s8 = s8+s8
elif b*0.495<= sb <= b*0.505: if !(s8 < 140.0f): s8 = s8*0.5f
elif b*0.8  <= sb <= b*1.25 : (keep)
elif sb < 70.0: s8 = (float)sb + (float)sb          // f32 add
else: s8 = (float)sb; if sb > 180.0: s8 *= 0.5f; *other = 1   // strb 1 via [sp,0x58] (= bool& other) @0x1011aa4c4
```
consts 0.9995=0x3feffbe76c8b4396, 1.0005=0x3ff0020c49ba5e35, 60000=0x40ed4c0000000000, 1.98=0x3fffae147ae147ae,
2.02=0x400028f5c28f5c29, 0.495=0x3fdfae147ae147ae, 0.505=0x3fe028f5c28f5c29, 0.8=0x3fe999999999999a,
70=0x4051800000000000, 180=0x4066800000000000, 90f=0x42b40000, 140f=0x430c0000. Windows are inclusive (fcmp ge/le).
**`other` meaning [V]: set iff the stable-run tempo is not octave/near-related to the refined path-2 BPM and
it is >180 BPM (so it was halved).** It is set even when the fast exit below then selects path 2.

### D.FAST EXIT  @0x1011a97d4  [V]
```
if ((w10 | judge | w24) & 1):   // judge = [sp,0x70] = judgeHendouDynamicPeak() result stored @0x1011a3f08
    w19 = 0; goto SELECT (0x1011acf94, uses register w10)    -> result 1 -> PATH 2, bpm2 unchanged
```

------------------------------------------------------------------------------------------------
### D.7. Slow path: grid-drift analysis (only when w10=judge=w24=0)  @0x1011a97ec..0x1011ace94  [V]
Here [sp,0x140]=0, [sp,0x158]=w24=0, so the final predicate reduces to **w19**.
```
TM = vector<double>(N) sp+0x300 (ms times), E = vector<double>(N) sp+0x2e8
TM[0] = t[0]*1000.0;  for i in 0..N-2: TM[i+1] = t[i+1]*1000.0; E[i] = IV0[i] - mstab;   E[N-1]=0
spb = ((double)sr * 60.0) / (double)s8                     // d8, samples/beat (f64)
int RA_S[128]@0xa60, RA_E[128]@0x860, RB_S[128]@0x660, RB_E[128]@0x460  (zeroed)
runs(thr, S, E): i=0;k=0; if N>=3 loop:
     if |E[i]|>thr && |E[i+1]|>thr:
         S[k] = i+2
         if i+1 >= N-2: f = i+1  else: f = i+2; while |E[f]|>thr && f < N-2: f++   // (f = first fail, or N-2)
         E[k] = f+1; k++; i = f+1
     else i = i+1
     stop when i >= N-2 or k >= 128
runs(10.0, RA_S, RA_E)
cov = sum_{k: RA_S[k]>0, in order, stop at first 0} (RA_E[k]-RA_S[k]+1);  dN = (double)N
(S,E) = (cov/dN >= 0.5) ? (RA_S,RA_E) : (N>=3 ? runs(20.0,RB_S,RB_E) : zeros)
```
**Correction (2026-11 audit) [V]:** the (S,E) selection above only feeds the M2 count below
(0x1011a9d48 uses RB, 0x1011a9e68 uses RA) and M2 only resizes the never-read v3b0. The
good-segment code (K' scan @0x1011aa1c4, Lb/Ub fill @0x1011aa24c) reads **RA (sp+0xa60/0x860,
the thr-10 runs) unconditionally**. The implementation does the same. (No effect on the
16 Wired tracks: cov = 0 on all of them.)
**New beat count M2** (identical code at 0x1011a9d48 / 0x1011a9e68) [V]
```
inv = 1.0/mstab; cnt = 1
for k in 0..127 while S[k] > 0:
    s=S[k]; e=E[k]
    if s == 1: a = 0;   b = (e<N) ? fcvtas((TM[e]-TM[0])*inv)-1 : fcvtas((TM[N-1]-TM[0])*inv)
    else:      a = b = (e<N) ? fcvtas((TM[e]-TM[s-2])*inv)-1 : fcvtas((TM[N-1]-TM[s-2])*inv)
    cnt += (k!=0) ? (s - E[k-1] - 2) : (s==1 ? 0 : s-2)
    if b >= 1: cnt += a; if e+1 < N: cnt += 1
M2 = (S[0]==0) ? cnt + N - 1 : cnt + ((E[K-1] < N) ? N - E[K-1] - 1 : 0)   // K = #runs (scan has no 128 bound)
[sp,0x180] = M2;  v3b0.resize(M2)  (appends {lastPos,0,lastF8,lastI0c,-1,0,+3 garbage pad bytes})
```
v3b0 entries >= N are never read afterwards (indices used below are < 0.8N) [V].

**Good segments** [V]
```
lo5  = trunc(dN*0.05 + 0.5);  hi80 = trunc(dN*0.8 + 0.5)                // 0x3fa999999999999a, 0x3fe999999999999a
if hi80 - lo5 < 65: w19 = 1; goto SELECT_noreload (0x1011acf70)
K' = first k in [0,128) with S[k]==0 || S[k] > hi80   (K'=0 if none)
Lb[0]=lo5; for k<K': Ub[k] = S[k]-2; Lb[k+1] = E[k]+2;   Ub[K'] = hi80         // int vectors sp+0x2d0/0x2b8
remove (in place, re-test same index) every j with Lb[j] > Ub[j]; nseg = remaining-1
if nseg < 0: w19=1; goto SELECT_noreload(0x1011acf40)
Z[j] = Ub[j]-Lb[j]+1 (sp+0x2a0); nD = sum Z;  if nD <= 0: w19=1; goto SELECT_noreload(0x1011acf40)
```
**Deviation sequence D (int, sp+0x288, size nD)** [V]
```
g(i) = trunc(fmadd(spb, (double)i, 0.5))            // FMADD: 0.5 + spb*i, then trunc
if Z[0] < 1: D stays all-zero (later segments are NOT processed — b.lt 0x1011aa608)
else:
   p0=v3b0[Lb[0]].pos; D[0]=0; D[i] = (pos[Lb0+i] + g(Lb0)) - (p0 + g(Lb0+i))  for i<Z[0]
   w = Z[0]
   for j in 1..nseg with Z[j]>=1:
       D[w] = D[w-1]
       base = D[w-1] - pos[Lb[j]] + g(Lb[j])
       for i in 1..Z[j]-1: D[w+i] = base + pos[Lb[j]+i] - g(Lb[j]+i)
       w += Z[j]
```
(int32 arithmetic; pos = v3b0[*].pos = B2 positions in samples.)

**Linear fit of D and tempo corrections** @0x1011aa608..0x1011aaaec [V]
```
Sx=Σi, Sy=ΣD[i], Sxx=Σ i*i (fused), Sxy=Σ D[i]*i (fused), i=0..nD-1     // all exact integers in f64
n=(double)nD; mx=Sx/n; a=mx*n; b=a*mx
if |Sxx - b| <= DBL_EPS: goto 7c
my=Sy/n; slope = fmsub(a,my, Sxy) / (Sxx - b)        // (Sxy - a*my) fused
for i: D[i] -= fcvtas(fmadd(((double)i - mx), slope, my))
if |spb - slope| <= DBL_EPS: goto 7c
cand = spb - slope                                   // NOTE sign: spb MINUS slope (literal)
srd=(double)sr; d5=srd*60.0; ds = slope/srd
c2 = 0.0f; if |d13 - ds| > DBL_EPS: c2 = (float)(60.0/(d13 - ds))          // corrected bpm2
c1 = 0.0f; d7=60.0/(double)bpm1; if |d7 - ds| > DBL_EPS: c1 = (float)(60.0/(d7 - ds))   // corrected bpm1
bA = d5/spb; bB = d5/cand
if rnd(bA)==rnd(bB) && |bA-rnd(bA)| > |bB-rnd(bB)|: spb = cand
if frinta(c2) == s9 (=frinta(original bpm2)): bpm2 = (|bpm2-s9| <= |c2-frinta(c2)|) ? bpm2 : c2      // f32
if frinta(bpm1) == frinta(c1) && |bpm1-frinta(bpm1)| > |c1-frinta(c1)|: bpm1 = c1                  // f32
// snap spb to 0.1 BPM
x = srd*600.0/spb; r=frinta(x); if r*0.999 <= x <= r*1.001: spb = srd*600.0/r      // 0x3feff7ced916872b, 0x3ff004189374bc6a
// snap both BPMs to 0.1 (f32)
for v in (bpm2, bpm1): r = frinta(v*10.0f); if r*0.0999f <= v <= r*0.1001f: v = r*0.1f   // 0x3dcc985f,0x3dcd013b,0x3dcccccd
store bpm1->[sp,0x34], bpm2->[sp,0x38]
```
**7c. Jump detection / merge** @0x1011aaaf0 [V]
```
if nD < 2: w19=1; goto SELECT (0x1011acf28, reloads bpm1/bpm2 from slots)
AD[i] = |D[i+1]-D[i]|, i<nD-1;  AD -= min(AD)
J = [i : (double)AD[i] > spb*0.0625]   (0x3fb0000000000000; strict)
nJ = |J|
if nJ >= 2: k=0
  while k < nJ-1:
     gap = J[k+1]-J[k]
     if gap > 19: k++ ; continue
     erase D[J[k]+1 .. J[k+1]] (shift left by gap, zero the tail; nD -= gap)
     for j in k..nJ-2: J[j] = J[j+1] - gap ; J[nJ-1]=0; nJ--         // k NOT advanced
```
**Baseline** [V]
```
if nJ == 0: mn = (nD<3) ? D[0] : min(D[0..nD-2])
else:
   mn = (J[0] < 7) ? D[0] : min(D[0..J[0]-6])
   for m in 0..nJ-2: if J[m]+5 < J[m+1]-5: mn = min(mn, D[m])     // NOTE literal bug: D[m], not D[i]
   if J[nJ-1]+5 < nD-1: mn = min(mn, D[J[nJ-1]+5 .. nD-2])
D[0..nD-1] -= mn ;  [sp,0x1a0] = nD-1
if nD - nJ <= 1: w19 = 1; goto SELECT(0x1011acf08)
```
**Phase-folded residuals P,Q (int, sp+0x240/0x228)** [V]
For a segment with element range [lo,hi) and per-segment mean, define
```
f-classify(mb): t=frintz(mb); f=mb-t
  c = t*spb (fmul)                 if  -0.1<f<0.1
      fmadd(t,spb,spb)=(t+1)spb    elif f > 0.9
      fnmsub(t,spb,spb)=t*spb-spb  elif f < -0.9
      ((t+0.5))*spb                elif 0.4<f<0.6
      ((t-0.5))*spb                elif -0.6<f<-0.4
      ((t+0.25))*spb               elif 0.15<f<0.35
      ((t-0.25))*spb               elif -0.35<f<-0.15
      ((t+0.75))*spb               elif 0.65<f<0.85
      ((t-0.75))*spb               elif -0.85<f<-0.65
      none                          else
  (t±k)*spb computed as fadd then fmul; all comparisons strict)
emit for i in [lo,hi): if c: P = trunc((double)D[i] + (0.5 - c)); Q = trunc(|(double)D[i] - c| + 0.5)
                       else: P = Q = D[i]
```
Segments & their mean `mb`:
```
nJ==0: one segment [0, nD-1): mb = Σ / (spb*(nD-1))
nJ>0 : first  [0, J[0]-5)      (only if J[0] >= 6):   mb = Σ / (spb*cnt)
       middle m=1..nJ-1: [J[m-1]+5, J[m]-5) (skip if empty): mb = (Σ / cnt) * (1.0/spb)   // reciprocal form!
       last  [J[nJ-1]+5, nD-1) (if non-empty): mb = Σ / (spb*cnt)
(Σ = sum of (double)D over the range, exact.)  nP = total emitted
```
(If nJ==0 and nD<2: w19=1 directly.)

**Final drift tests** @0x1011ac7b8 [V]
**Correction (2026-11 objdump slot audit) [V]:** the count used here is NOT the number of emitted
P/Q values. `ldr x21,[sp,0x1a0]` @0x1011ac7b4 reloads `[sp,0x1a0] = nD-1` (written by
`subs w10,w22,1; str x10,[sp,0x1a0]` @0x1011ab2f4/ab2f8; no other store until 0x1011ac9ec).
P/Q are `vector<int>(nD-1-nJ)` (zero-filled ctor @0x1011ab3a0/ab3ac). So `nP := nD-1`; for
nJ == 0 this equals the emitted count, for nJ > 0 the unfilled tail is 0 and the last nJ reads are
past the end of both vectors (heap contents; modelled as 0 [A]). No effect on the 16 Wired tracks
(nJ = 0 on all).
```
if nP < 64: w19 = 1; goto SELECT(0x1011acee8)
nm=nP-31: MP[k] = (Σ_{j<32} (double)P[k+j]) * 0.03125 ; MQ[k] likewise from Q     (sequential, exact)
MQ -= min(MQ);  rngQ = max(0, max(MQ))
n1=nP-47: E1[k]=MP[k+16]-MP[k]; E2[k]=MQ[k+16]-MQ[k]; s1=ΣE1 (4x2); a2 = Σ|E2| (4x2)   (exact multiples of 1/32)
mE1 = s1/n1; v1 = Σ (E1[k]-mE1)^2 (fused, 4x2)                                         // ORDER MATTERS (slightly)
n3=nP-63: a3 = Σ|E2[k+16]-E2[k]| (4x2)
w19 =  (rngQ*dN        >  (spb*0.13)*nm)          // 0x3fc0a3d70a3d70a4
    && ((a2*dN)/n1     >  n1*380.0)               // 0x4077c00000000000
    && ((a3*dN)/n3     >  n3*130.0)               // 0x4060400000000000
    && ((v1*dN)/n1     >  (spb*6.4)*n1)           // 0x401999999999999a
(all strict f64 compares; dN = (double)N stored [sp,0x138])
```
Then free everything; `ldp s11,s10,[sp,0x34]` @0x1011acf28 (reload possibly-corrected bpm1/bpm2) unless entered at
0x1011acf40/0x1011acf70 (those early exits happen before any slot modification; s10 was restored from
[sp,0x38] at 0x1011a9a5c/0x1011a9b68 and s11 is never clobbered before them [V]).

------------------------------------------------------------------------------------------------
### D.SELECT  @0x1011acf90  [V]
```
sel = [sp,0x140](w10) | w19 | [sp,0x70](judge) | w24 ;  if sel == 1:
    out.assign(B2); ret = bpm2(s10); *hendou = 1        // via [sp,0x48] = bool& hendou
else:
    out.assign(B1); ret = bpm1(s11); *hendou = 0
```
All four terms are 0/1 (cset/bool) so `==1` == logical OR [V; judge is `cset w0, lt`].
**Predicate:** hendou = judgeHendouDynamicPeak || w10(irregular intervals) || w24(multi distinct-tempo segments)
|| (slow path) w19 where w19=1 on any degenerate early exit (too few beats: round(0.8N)-round(0.05N)<65,
no good segments, nD<2, nD-nJ<=1, nP<64) or when the 32-beat-smoothed phase residual shows sustained drift (4 tests).

**Modifications before selection [V]:** B1/B2 beat vectors are never written in the region (only copied).
bpm1/bpm2 are only modified in §7 linear-fit block (corrected-by-slope if same integer rounding and closer to an
integer, then 0.1-BPM snap); this happens only when the fast exit was not taken. The fast exit and the early slow
exits return the original values.

------------------------------------------------------------------------------------------------
### D.judgeHendouDynamicPeak()  @0x1011ae2fc  [V]
Reads this->+0x10 vector<BeatInfo> V (n=|V|), sr=this->+4, bpm=this->+0x28 (f32; written `str s15,[x22,0x28]`
@0x1011a3b1c, s15 = fdiv @0x1011a397c, the same s15 later spilled to [sp,0x34] = bpm1 — [A] that it is
still path-1 BPM), total=this->+0x2c, env=(short*)this->+0x30 (pdata_low).
```
S = vector<double>(n) zero
if n < 2: return true            // product 0 < 2e15
c = n-1
for i in 0..n-2:
   pos = V[i].pos
   if pos >= sr*900: c = i; break                       // int32 mul
   val = -1.0
   if |bpm| > FLT_EPS && pos >= -3:
       Lw = trunc((double)sr*7.5/(double)bpm + 0.5)     // half a beat in /4-decimated units
       st = trunc(fmadd((double)pos, 0.25, 0.5))        // = round(pos/4)  (index into decimated envelope)
       en = st + Lw - 1
       if en <= total/4 (C int div, toward 0) && en <= sr*225 && env != NULL:
           val = (Lw < 1) ? 0.0 : Σ_{k=0}^{Lw-1} (double)env[st+k]     // int16 signed; exact
   S[i] = val
   if i > 0 && val < 0: c = i; break                    // i==0 may keep -1
if c == 0: return true
mx = max(0.0, S[0..c-1]) (fmaxnm); mean = (ΣS[0..c-1]) / c      // exact integers
return ((double)n * (mx * mean)) < 2.0e15                // 0x431c6bf526340000, strict
```
So pdata_low IS indexed as pos/4 (round half up, via +0.5 trunc) — confirms decimation by 4 [V]. No pdata_low
access inside 0x1011a79f4..0x1011ad080 itself [V] (grep: no [x,0x30] loads / no calls except new/memmove/
memset_pattern16/bzero/delete/vector ctors/assign).

------------------------------------------------------------------------------------------------
### D.Clarifications (re-verified against ba2r.s)
1. **ref = argmax SL** @0x1011a8624..0x1011a86e4 [V]: best = SL[0] (= RS[0]-1, w10), idx = 0 (w12; also 0 when nr<2,
   0x1011a86b0). For j=1..nr-1: `idx = (best >= SL[j]) ? idx : j` (csinc ge), `best = max(best,SL[j])` → strictly greater
   wins, first max kept on ties. Last element: `ref = (best < SL[nr]) ? nr : idx` (strict), then `ref = ref>0 ? ref : 0`.
2. **longest_stable_run(thr)** @0x1011a913c (11), 0x1011a91d8 (20), 0x1011a962c (30) [V]:
   - scan j = 0..L-1, L = max(w25,1) (x13 = w20 = csinc(w25>1 ? w25 : 1)).
   - `if DD[j] > thr` (strict; NaN counts as stable): close run: `if len >= minLen && best < len: best=len, bestSum=sum`;
     then sum=0, len=0. else: `sum = IV[j] + sum` (fadd d2 = d3 + d2, sequential), len++.
   - after the loop the same close test is applied once → a run still open at the end IS accepted.
   - minLen = min(N,37), compare `>=` (cset ge); longer must be strictly longer (`best < len`), first wins ties.
   - summed elements: IV[j] for exactly the same j as the DD[j] <= thr entries (IV index == DD index, not +1).
   - IV is the §3/§4-normalised/de-normalised `v378` ([sp,0x378]), not IV0.
   - `best.len != 0` (cbnz w11) means some run had len >= minLen (best starts 0 and is only set by a qualifying run).
     For thr=20/30 the best/len/sum start fresh at 0 (w11 was 0, w12 reset, sum reset).
   - n2<=1 guard: thr11/thr20 loops are skipped (len 0) and at thr30 → FALLBACK_SPB.
3. **MA** uses IV (normalised v378): `ldr x9,[sp,0x378]` @0x1011a909c [V].
4. **§7 E[i] = IV0[i] - mstab**: `ldr x11,[sp,0x360]` @0x1011a9a50; v360 is written only in the §1 init loop and nowhere
   else in the region [V]. mstab = q[sp,0x170].
5. **runs()**: yes. When i+1 >= N-2 (0x1011a9b0c b.ge → 0x1011a9b38): f = i+1, E[k] = f+1 = i+2, next i = i+2 [V].
6. **7c baseline**: single element. `ldr w15,[x19,x15,lsl 2]` with x15 = m (loop counter) @0x1011ab0c8, then min(mn, w15)
   repeated (hi-lo) times (SIMD path dups the same scalar) → net `mn = min(mn, D[m])` iff J[m]+5 < J[m+1]-5 [V].
7. **frinta(c2) == s9**: s9 = frinta(s10) f32 @0x1011a94f4 with s10 = original bpm2 (unchanged since region entry);
   s9/v9/d9 not written again before 0x1011aa9d8 [V]. Test is `fcmp s9, s2; b.ne` = f32 equality (NaN → not equal).
   The keep-test then uses s5 = [sp,0x38] (still original bpm2 here): keep if |bpm2 - s9| <= |c2 - frinta(c2)| (f32).


## 5. Exposure to the app [V]
* `Analyzer::getBpm` @0x10118667c: `fcvtzs(fmadd_s(+0x48, 100.0f, 0.5f))` (int BPM×100).
  `BA_GetBpm` @0x1011aed84: null-check → getBpm. `BALibWrapper::GetBpm` @0x101f79000 dispatches on version.
* `getBeatList` @0x1011866b4 = `&Analyzer+0x58`; `BA_GetBeatNum` = its size;
  `BA_GetBeatList` @0x1011aedc0: `{pos, numBar = +0xc, bpm = fcvtzs(f32(6e6f / iv) + 0.5f)}`.
* **Caveat:** after BIA, `UnitEnvelopeMaker::analyze(bpm, beats, varied)` @0x1011afa1c (2.5 k insn,
  not specified here) shifts all beat positions by a computed offset, renumbers `+0xc`, and adds /
  removes edge beats. The BPM (+0x48) is not changed by it. So `GetBeatNum/GetBeatList` (and the
  legacy beats used by getOffsetCalc) are post-UnitEnvelopeMaker; `ba2.AnalyzeBeatInfo` returns the
  pre-UnitEnvelopeMaker list.

## 6. Validation (BeatInfoAnalyzer fed by the front end, Wired golden set)
Synthetic periodic onset trains (75.3–174 BPM, ±60-sample
jitter) → exact BPM, hendou=0. "needed L" = legacy BPM that makes the full pipeline bit-exact
(found by overriding only the BIA return value / hendou choice, 2026-11):

| id | ours ×100 (hendou) | needed | note |
|---|---|---|---|
| 230060979, 186220684, 209453219, 72790926, 241389004, 75837571, 17765000, 258455905, 110014017 | = needed | | bit-exact |
| 76160460 | 11300 (0) | ? | 266/274 ms, not an L issue |
| 79570927 | 14000 (0) | 13990 | bpm1 raw 139.9459, slope-corrected c1 = 139.9568 → snap 140.0; app must have bpm1 < 139.939 or path-2 slope < ~0.55 smp/beat (ours 1.47) |
| 69443345 | 9280 (**1**, w19) | **9300** | re-measured 2026-11-29 (see §6c): the old "9290 / hendou=0" entry is stale |
| 2905472 | 14770 (0) | **14800** | re-measured 2026-11-29 (see §6c): the old "14790 / hendou=1" entry is stale |
| 64852368 | 13640 (1) | 13640 (1) | L right; remaining error is the B2 beat phase / Focus start |
| 15495181 | 12570 (1, w10) | ? | no L in 125.7–125.9 fixes it |
| 3151758 | 7720 (0) | ? | no L in 77.1–77.3 fixes it (only 18 candidates from the front end) |

Audit status (2026-11, instruction by instruction): BeatSensor put/cell/calcBeat_s/calcBeat/
selectBand/changeStat/IIR/create/setSample (05), path 1 (all of P1), path 2 P2.1–P2.13 incl. the
separate path-2 generation copy, gapCorrect(vec,int), D.0–D.7 incl. final drift tests: no
discrepancy except the RA-runs item in D.7 (dead on these tracks). **Sensitivity:** the legacy
verdicts are chaotic in the 8-sample cell phase: delaying the PCM by 1 sample flips 69443345 to
hendou=0 (9300) and 2905472 to hendou=1 (14780), while dense ±1-LSB noise changes nothing. No
constant shift fixes all tracks at once. The divergence is therefore something that moves
candidate positions by a few samples (not amplitude noise) and is not in the transcribed code
paths; candidates: ~~the PCM timeline actually fed to SetSample~~ (excluded 2026-11, 05 §2b: same reader and
timeline as ML, sequential from 0. Every shift, including ±1, ±529, no-Xing and gapless, breaks 10+ of the
13 exact tracks; total ±1 changes nothing), or a runtime value assumed statically (Create args b/c/d,
BA version, mode).

## 6c. Path-2 objdump audit + re-measured targets (2026-11-29)
**Audit (Apple objdump, raw `[sp,#imm]`, registers tracked across each block) — no discrepancy:**
P2.1 bandIv 0x1011a3eec..a4040 (first-nonzero upward scan, near3 store into slot s); P2.2 a4044..a4108;
P2.3 a410c..a443c (st=w22, ref=s12, cnt=w26, pref=s11, pcnt=w23; reject re-tests the same i, x0 = st
or i, end-erase `pcnt && cnt<=0 && st<i_end`); P2.4 a4510..a4790 (pointer rs=x26/cur=x27, reject =
one-range memmove then cur=rs, tail erase = memmove(rs,cur,0) + end=rs); P2.5 a4854..a4ea0 (n fixed in
[sp,0x190]; kbin==-1 path keeps prev; L[i]'s own bin unchecked/no sxth; i = best+1 on both exits;
s13 is clobbered by `ldr s13,[x9,#4]` of the push but reset at a48c0 before use); P2.6 a4ea0..a5370
(exp10(0)=1 / exp10(1)=10 scaling; h40 filled only when j was found; erase → c-1); P2.7 table
a5380..a54b0 = {c60[0],c60[1],-3,-3,c70[0],c70[1]} = {-30,-20,-3,-3,-20,-3} (bytes read from the
binary); P2.8 a54b4..a5574; P2.9 a5578..a56ec; P2.10 a57ac..a5818 + a7464; segAdjust call a597c..a598c
(x1 = [sp,0x68] = info; [sp,0x68] is written only @a0aa0 and segAdjust reads `[x1,#8]` as vector* →
the path-1-filtered list; x0 = this restored @a56f4); generation a5990..a7240 (S walk with
ccmp, anchor findNearPos(&L2) @a5bbc + `tbnz w0` on the returned position, offMax → [sp,0x108],
segFirst csel on c==0, quarter loop a5ce4 with the inlined findNearPos twice (snap when qi%Q==0, discarded
search when qi%4==0), BLOCK_END a6060 (backfill base bookkeeping via `eor w8,w25,w26,asr#31` /
`lsr w8,w26,#31`, anchor flag 1, fidx csel), forward loop a6444, W4 loop a6644 with
`OUT2.back().iv=s13` @a6634, start = OUT2[n-W5-1] @a6828, arr shift a685c..a68dc (scalar and 16-wide
paths copy arr[4W5..qi-4W4] ← arr[+4W4]), SEG_END a68e4 (`(qi+3)<7` unsigned, [sp,0x168]=qi biased for
asr 2, offMax overwrite @a6cf0 only on the forward branch), TAIL a70f8); final iv a7240 (d10/d8, d8 = k
from a5c28); gapCorrect(vec,int) @0x1011ae74c re-read in full (insert copies *p2 after its update and
puts it before p2; erase → p0 = p2-2 then +1); numbering/erase a73d0..a75d4.
`gapCorrect(vec,int)` changes **nothing** on any of the 16 Wired tracks, and C after segAdjust equals
path 1's A for every single-segment track (pos is not used by segAdjust when there is one segment), so
B2 differs from B1 only through the snap list L2 (path-2 filtered, e.g. 160 vs 179 entries on
69443345) and the windowed Lw generation instead of gapCorrect4's straight line.

**Re-measured targets (v0 pipeline, forcing beats from path X and
the legacy BPM to v; the beat path does not matter on these three):**

| id | exact for legacy BPM v ∈ | not exact | ours |
|---|---|---|---|
| 69443345 | 92.98 … 93.1 (93.0) | 92.8, 92.9, 92.95 | 92.8 (w19=1, bpm2 uncorrected) |
| 2905472 | 147.95 … 148.05 (148.0) | 147.7–147.9, 148.1 | 147.7 (w19=0, c1 accepted) |
| 79570927 | 139.9 | 139.85, 139.92–140.0 | 140.0 (c1 = 139.9568 accepted) |

Only the slow path can produce these (the fast exit returns bpm2 = 92.8 / 147.7 / 140.0 unchanged).
Slope windows that produce them with everything else as ours (§D.7 c1/c2 formulas):
69443345 slope ∈ [7.7, 38.2] with hendou=0 (c1→93.0) or [46, 76.6] with hendou=1 (c2→93.0), ours −32.4;
2905472 slope ∈ [48.7, 60.8] (hendou=0) or [30.3, 42.3] (hendou=1), ours +19.46;
79570927 slope < 0.55 or > 14.6 (hendou=0), ours +1.47. A slope sweep confirms
these windows. The needed changes are tens of samples per beat on two tracks (0.1–0.35 % of the
beat). A uniform slope offset cannot be the explanation: sweeping Δslope ∈ [−40, +100] on all 16
110014017 (slope 90.66) breaks for |Δ| ≥ 5, 209453219/258455905 for Δ ≤ −10,
3151758 for Δ ≤ −40, while 69443345 needs Δ ≥ +80. The rest are insensitive (integer BPMs). So the
divergence is track-specific in the B2 positions (or in their inputs: the candidate list), not a
systematic error in path 2 or in the slope formula.

**Rejected experiments.** (a) segAdjust in path 2 scoring against L2 instead of the info list: gives
9290 / 14790 (the old, stale targets), not 9300 / 14800, so the full pipeline is not exact on either
(and it contradicts the call args above). (b) snapping path 2 to the info list: no target hit.
(c) segAdjust on the pristine list: no target hit and 3151758 breaks. (d) n_bands 16/24/64
(K = 16/24/64): no target hit.

## 6b. Objdump stack-slot audit (2026-11, raw `[sp,#imm]` from Apple objdump, not r2/ghidra)
Scripted table of every `[sp,#imm]` access in 0x1011a0a34..0x1011ad724 (writers/readers by address),
checked against the implementation. Slots reused with different meanings (all consistent with it):

| slot | path 1 | path 2 | decision |
|---|---|---|---|
| 0x34/0x38 | — | `stp s15,s8` @a5948 (bpm1, bpm2) | read @a726c/a8800/a8bb8/aa974/aa9e0/aabe4/ab240/acf28; written only @aa9f4, aaa20, aaaec (slope correction / 0.1 snap) |
| 0x38 (x) | nA @a1e58, tested @a3ec4 | | |
| 0x70 | nA copy @a1edc | judge `w0` @a3f08 | judge @a95ec/a97d4/acf98 |
| 0x108 | 4·w5 (x) | offMax `d14` @a5bc4 per segment, overwritten only in SEG_END @a6cf0 | — |
| 0x138 | 4·w5 (x) | | N (x) @a8000 → dN `d14` @aa610 (= scvtf N @a9c80), read by the 4 drift tests @acde4..ace60 |
| 0x140 | idx[] ptr | idx[] ptr | CM/q temps in §3/§4, then w10 @a97ec, read @acf90 |
| 0x158 | segment k | segment k | nr @a7fe8; w24 (=0) @a9c90, reloaded @aa1b8/acf2c for SELECT |
| 0x170 | misc | misc | int temp §3, q temps §4, mstab `q17` @a9474 / `q0` @aabd4 (median) |
| 0x180 | G (A.c) | G | n2 @a7d98, M2 @aa00c (read only @aa14c) |
| 0x190 | last valid (l) | fidx | lastPos @a7da0 (v3b0 pad only), D-pointer scratch @ab8ac |
| 0x1a0 | this | this | this until @aa920; D+0x20 scratch @aadcc; **nD-1 @ab2f8 = drift-test count**; rngQ q @ac9ec |

Register lifetimes checked across the decision region (writes grepped from objdump): s15 (bpm1) not
written between @a397c and the spill @a5948; d13 = 60/bpm2 only @a912c; s9 = frinta(bpm2) only
@a94f4; d8 = (double)bpm2 @a9080 → s8 refined (§6, incl. the out-of-line `sb ≥ 70` branch
@aa49c) → spb `fdiv d8` @a9c50 → cand/snap @aa9d0/aaa78; s10 clobbered by `ldr s10,[x22,4]` (sr)
@a97f0 and reloaded from [sp,0x38] @a9a5c/a9b68 before use; w21 = N on the nr = 0 path (only
§3/§4b, skipped when nr = 0, write w21). SELECT @acf90: w10|w19|judge|w24 with w24 reloaded from
[sp,0x158] only on the @acf28 entry (all slow-path w24 = 0).

Findings: (1) the drift-test count (§D.7, above) — v0 used len(P). (2) findNearPos returns the
POSITION and both anchor call sites (@a20e8 path 1, @a5bc8 path 2) test its sign; v0 tested the
index (latent: all candidate positions are ≥ 0). Everything else in §D (setup, runs, Lb/Ub, D,
linear fit, c1/c2, spb snap, 0.1 snap, jumps, baseline, classify, MP/MQ/E1/E2, the 4 tests),
gapCorrect @ade6c (bpm1 = 60000/out[0].iv), segAdjust @ad878 and findNearPos @a087c matches the
implementation. Neither finding changes any of the 16 tracks; the 3 remaining legacy mismatches are not
explained by a slot or register error in these functions.

## 7. Open questions
1. UnitEnvelopeMaker::analyze @0x1011afa1c post-processes the legacy beat list (shift / renumber / edge
   beats) — not specified; needed for bit-exact GetBeatList / getOffsetCalc.
2. gapCorrect(vec,int) insert with reallocation (dangling p0) — index semantics assumed.
3. `__exp10(0)/(1)` assumed exactly 1.0/10.0.
4. Edge cases with UB in the app (empty out before `out.back()`, `out[n−17]` with n<17, band index >5 at
   the first anchor) are not reproduced.
5. Hendou verdicts on golden tracks unverified (no app ground truth for Analyzer+0x2d).
