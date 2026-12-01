# 04 — beat list, BPM, post-Focus glue, PQTZ/PQT2 grid

Scope: everything between the DBN output (`vector<pair<float,int>>`) and the bytes in
ANLZ `PQTZ` (DAT) / `PQT2` (EXT) + DB BPM, **except** the Focus stage
(`BALibWrapper::CalcBeatPos_Focus`, see `03-focus.md`).
Implementation: `engines/go/beat/grid`. Golden check: `engines/go/beat/grid` `TestWired` (all 16 pass:
beat list and BPM from the tracker's beats, grid and BPM from the Focus beats, PQTZ and PQT2 against the
digests of rekordbox's ANLZ tags); `TestCases` replays 250 beat-list and 243 convert cases that reach the
branches the golden tracks do not (BPM-range folding, extrapolation edges, `getFirstBeatPos`, tiny lists).

Notation: `f32()` = IEEE single rounding; `trunc` = arm64 `fcvtzs` (toward zero, saturating);
`rna` = `fcvtas` (nearest, ties away from zero); C `/` and `%` truncate toward zero.

---------------------------------------------------------------------------------------------

## 1. Context inside `madmom::analyze(String,String,string const&,int sr,int off,bool hendou,json&)` @0x10232ca34

Caller `highPrecisionBeatAnalyze` @0x10234a064 passes
`sr = CommonSettings(+0x20)`, `off = BALibWrapper::GetOffsetCalc()`, `hendou = CommonSettings+0x30`
where `hendou` was set just before from `AnalyzeParametorManager+0x70` (analysis mode):
`mode==4 → 1`, `mode==2 → BALibWrapper::GetBpmHendou()`, otherwise `0`.

**Analysis window** (0x10232cbfc–0x10232cc44). `L = PcmReader length (+0x1f8)`, `W = sr*60` (int32):

| case | start | count |
|---|---|---|
| `hendou` | 0 | `L-1` |
| `!hendou && (u64)(L-1-off) > W` | `off` | `W` |
| `!hendou && L-1 <= W` | 0 | `L-1` |
| `!hendou` otherwise | `L-1-W` | `W` |
| `L == 0` | `off` | 0 |

So in Normal (constant-tempo) mode **madmom only sees 60 s of audio**, starting at the legacy
offset; beat times (and therefore `pos`) are relative to that window start. `count` is the
`long long` passed to `get_beat_list`. (Who re-bases by `off` is a Focus question.)

Before `get_beat_list` analyze also (i) multiplies all beat times by `44100/sr` (float) if
`sr != 44100` (check @0x10232cdd8; golden is all 44.1 kHz), and (ii) in `hendou` mode stitches
60-s chunks and inserts interpolated beats into gaps (IBI-ratio test against 1.8) — out of scope here, belongs to `02-dbn.md`.

Call site 0x10232d920: `get_beat_list(beats, count, sr, 4)`, then `get_bpm(beatList, true)`;
JSON written: `"bpm" = trunc(get_bpm)` (int, BPM×100, 0x10232db9c), `"beatList"`, plus
`numChannels, decodeSampleRate, bitRate, ..., decodeSamples` (= count).

## 2. `madmom::get_beat_list(beats, long long nSamples, int sr, int bpb)` @0x102327b1c

Returns a JSON array; element keys in this order: `index` (unsigned), `bpm`, `pos`, `msec`, `numBar`.

1. **Backward fill** (needs ≥2 beats): `d = f32(t0 - t1)` (negative IBI), `t = f32(t0 + d)`,
   `bar = beats[0].bar`; `while t >= 0: bar = (bar < 2) ? bpb : bar-1; insert (t,bar) at front; t = f32(t + d)`.
2. For each element `i` (after the fill, `n` total):
   - `msec = rna(f32(t * 1000.0f))` (int64)
   - `pos  = trunc32( f32( f32((float)(msec*sr)) * 0.001f ) )` — **float32 of an int64 ~1e10**, so pos
     is quantised to ~±1 sample (`0x3a83126f = 0.001f`).
   - if `i>0`: `b = f32(60000.0f / (float)(msec - msec[i-1]))` (`0x476a6000`);
     `elem[i-1].bpm = trunc32(f32(b * 100.0f))` (BPM×100, truncated). If `i == n-1`: `b = (float)elem[i-1].bpm`.
     If `i==0`: `b = 0`. `elem[i].bpm = trunc32(b)` (placeholder, overwritten next iteration
     except for the last element, which therefore copies the previous element's bpm×100).
   - `index=i, numBar=bar`.
3. **Forward fill** (if array size ≥ 2): from the last element (`index, bpm, pos, numBar`) and
   `step = pos - elem[n-2].pos`: `p = pos + step; idx = index+1;`
   `while p < nSamples: append {index: idx, bpm, pos: p, msec: rna(p*100.0*(1.0/sr)), numBar: (bar % bpb) + 1}; idx++; bar++; p += step`.
   Note the **`100.0`** (0x102328414 `0x4059000000000000`): `msec` of filled beats is 10× too small.
   Unused downstream (`highPrecisionBeatAnalyze` only reads `pos`, `numBar`, `bpm`).

Units: `pos` = samples at the decode rate relative to the analysis window; `msec` = ms; `bpm` = BPM×100.

## 3. `madmom::get_bpm(json const&, bool median)` @0x102328d48 → double

Collects every element's `bpm` (`from_json<int>`). `median==true` (the only call):
`nc::percentile<int>(v, 50.0, Axis::NONE, "linear")` @0x102329370 (NumCpp), i.e. sort as double;
`p = 50*0.01`; `i = floor(p*(n-1))` (u32), `i = min(i, n-2)` (unsigned);
`lo = i/(n-1)`, `hi = (i+1)/(n-1)`; `result = ((a[i+1]-a[i])*(p-lo))/(hi-lo) + a[i]` (double, that order).
Else arithmetic mean (sum as double / n). Empty array → 0.0. analyze stores `trunc(result)`.

## 4. `highPrecisionBeatAnalyze` glue @0x10234a064

`json.bpm → this+0x68`; beatList → `BA_BeatInfo[n]` (12 B: `int pos, int numBar, int bpm`, from
`from_json<int>`); `SetUrahaku(false)`; `CalcBeatPos_Focus(0, legacyBeatNum, legacyBpm, beats, n, json.bpm)`;
`this+0x68 = GetBpm_Focus()`; `m = GetBeatNum_Focus()` (≤0 → fail); `GetBeatPos_Focus(BA_BeatInfo[m])`;
`getFirstBeatPos()`; `convertToMicrosec(beats, m, sr=cfg+0x20, len=cfg+0x28, this+0x68, this+0x58)`;
callback `(*(this+0x10))->vt[0x10](3, &result@this+0x50)`; `this+0x6c=sr, this+0x70=len`.

Result struct (`GetResult()` = `this+0x50`): `+0x08 Array<DetailedBeatInfo>` (data 0x58, alloc 0x60,
count 0x64), `+0x18 bpm` (0x68), `+0x1c sr`, `+0x20 len`, `+0x38 firstBeatMs` (0x88, i64), `+0x40 firstBar` (0x90).

### 4.1 `getFirstBeatPos()` @0x10234ac14

Only if `count ≥ 8`: `t = arr[0].ms`, `bar = convFirstBar[arr[0].num-1]` for num∈1..4 else 1,
`convFirstBar @0x10389928c = {1,4,3,2}`. If `arr[0].bpm != this.bpm`: `ibi = 6000000.0/bpm` (ms, double);
if `ibi < t < 2*ibi`: `t -= trunc(ibi)`, `bar = (bar-1==0) ? 4 : bar-1`. Stores 0x88/0x90.
**In the HP path it runs *before* convertToMicrosec**, so for a fresh job (`count==0`) it leaves the
ctor defaults `0x88 = -1, 0x90 = -1` (in `legacyBeatAnalyze` it runs after). Not part of PQTZ.

### 4.2 `convertToMicrosec(shared_ptr<BA_BeatInfo[]>, n, sr, len, int& bpm, Array& out)` @0x10234ad34

`DetailedBeatInfo` (12 B): `u16 num @0, u16 bpm @2, u32 ms @4, u16 usFrac @8, u16 extra @10`.
Per beat: `us = (i64)pos * 1000000 / sr` (sdiv), `ms = us/1000`, `frac = us - ms*1000`, `num = BA.numBar`, `bpm = BA.bpm`.

BPM-range folding, only when `cfg+0x30 (hendou) == 0`:
`b = bpm > 0 ? bpm : beats[0].bpm`; `idx = params+0x7c`, if `idx ∉ 1..10` → `SetBpmRange(1,0)`, `idx = 1`;
`lo = bpmRangeList[idx].lo*100`, `hi = .hi*100` (inclusive). `bpmRangeList @0x10389929c`
(also @0x103805128), index → BPM: `0:70-180, 1:70-180, 2:48-95, 3:58-115, 4:68-135, 5:78-155,
6:88-175, 7:98-195, 8:108-215, 9:118-235, 10:128-255`; UI strings `_bpmRangeString @0x1053d0d60`
list them from index 1 (`"70-180"` = idx 1 = the golden setting → `[7000, 18000]`).

- `b < lo`: loop `bpmToDouble(tmp, n, sr, len, out); b *= 2; if b >= lo break; tmp = copy(out); out.clear()`.
  The count passed stays the **original `n`** on every pass (x21), so a 2nd doubling only processes
  the first `n` entries (sic). The copy writes `+0,+2,+4,+8` only.
- then `b > hi`: same loop with `bpmToHalf`, `b /= 2` (C), break when `b <= hi`. If entered right after
  doubling, `out` is not cleared and `tmp` is the doubling loop's last input (sic; reachable only for
  ranges with `2*lo > hi`, e.g. 48-95).
- `bpm = b`. If `out` is empty afterwards (always for in-range), fill it 1:1 from the beats.

For 70–180 a folded result needs Focus BPM < 70.00 or > 180.00; none of the golden tracks fold.

### 4.3 `bpmToDouble(in, n, sr, len, out)` @0x10234b274

`endUs = trunc64(len*1e6/sr)` (double). First-number map `{1→1, 2→3, 3→1, 4→3, else → self}`
(table @0x103899400 = `{1,3,1}`). For `i in 0..n-1`: append `in[i]` with `bpm<<1` (u16), then a midpoint
`t_i + d/2` (C `/`, in µs) with `num = in[i].num`, `bpm<<1`, `extra = in[i].extra`, where
`d = t_{i+1}-t_i` if `i+1<n`, else `t_i - t_{i-1}`; for `n==1`: `d = endUs - t_0`.
Then pop trailing entries with `us > endUs`, then `renumberBeat(out, mappedFirst, endUs)` (tail call).

### 4.4 `bpmToHalf(in, n, sr, len, out)` @0x10234b890

Map `{1→1, 2→4, 3→4, 4→1}` (@0x103899410). Append `in[0], in[2], in[4], …` with `bpm >> 1` (u16).
`renumberBeat(out, mapped, trunc64(len*1e6/sr))`.

### 4.5 `renumberBeat(Array& a, int first, long long endUs)` @0x10234ba10

1. `v = first-1; for each e: v = (v % 4) + 1; e.num = v`.
2. Prepend one beat: `d = (n==1) ? -t0 : t1 - t0` (µs); `t = t0 - d`; if `t >= 0` insert at front
   `{num: ((a[0].num+2)&3)+1, bpm: a[0].bpm, ms: t/1000, frac: t%1000}`. (`n==1` ⇒ new beat at `2*t0`, sic.)
   (`n==0` ⇒ inserts `{3,0,0,0}`.)
3. Append one beat: `tl = last.us`; return if `tl > endUs`; `d = tl - (count≥2 ? a[-2].us : 0)`;
   if `endUs - tl >= 1 && endUs - tl >= d`: append `{num: (last.num&3)+1, bpm: last.bpm,
   ms: last.ms + d/1000, frac: (last.frac + d%1000) & 0xffff}` — **no carry into ms** (frac may be ≥1000).

## 5. DetailedBeatInfo → ANLZ (`CBeatAnalyzeThread::notifyBeat` @0x100157774)

Builds two arrays from the result: 8 B `{u16 num, u16 bpm, u32 ms}` → `vt+0x38` (beat info → **PQTZ**),
and 12 B `{num, bpm, ms, u16 frac}` → `vt+0x40(..., type)` (→ `CAnalyzerIF::setBeatInfoWithExtBeat`
→ `CMusicAnalyzeFile::set_pmai_ext_ext_beat_position` @0x100f37070 → **PQT2**).
`type = (mode@+0x38d0 == 2) ? 1 + (flag@+0x3940 != 0) : ((mode == 4 || mode == 1) ? 2 : 1)`; golden: 1.

So **PQTZ is a verbatim copy**: `beat_number = num`, `tempo = bpm` (BPM×100), `time = ms = floor(pos*1000/sr)`
(via `floor(floor(pos*1e6/sr)/1000)`, identical for pos ≥ 0). No re-gridding from BPM anywhere in
this glue; positions come straight from `GetBeatPos_Focus`.

PQTZ tag (unchanged from djl-analysis): header 0x18: `u32 0, u32 0x00080000, u32 count`, entries `>HHI`.

### PQT2 (EXT) layout (writer `write_pmai_ext_quantize_ext` @0x1013db604, init @0x1013d8260)

| off | type | value |
|---|---|---|
| 0x00 | `PQT2`, u32 len_header = 0x38, u32 len_tag = 0x38 + 2n | |
| 0x0c | u32 | 0 |
| 0x10 | u8 | beat analysis type (`get_pmai_ext_beat_analysis_type`; golden 1) |
| 0x11 | u8 | 0 |
| 0x12 | u16 | bytes per entry = 2 |
| 0x14 | s16 | beat adjust offset (0) |
| 0x16 | u16 | 0 |
| 0x18 | u16,u16,u32 | first beat (num, bpm, ms) |
| 0x20 | u16,u16,u32 | last beat (num, bpm, ms) |
| 0x28 | u32 | n |
| 0x2c | u32 | checksum = Σ (num + bpm + ms) over all beats (u32 wrap) |
| 0x30 | u32 | beat_num_offset (`set_pmai_ext_beat_num_offset`; 0) |
| 0x34 | u32 | 0 |
| 0x38 | u16 × n | `usFrac` per beat → exact beat time `us = ms*1000 + frac` |

All fields verified on the 16 golden tracks (R2), and `PQTZTag`/`PQT2Tag` reproduce both tags
byte-for-byte from recovered Focus positions (R4).

### DB BPM

DB `BPM` (int ×100) == PQTZ tempo == `result.bpm` (`this+0x68` after folding) on all 16 tracks.

## 6. What the golden grids look like (Focus output, for `03-focus.md`)

From `us = ms*1000+frac` the integer sample position is recovered uniquely (`pos = ceil(us*sr/1e6)`,
R3), i.e. beats are integer sample positions at 44.1 kHz.

- **Not** `first + k*60000/bpm`: the naive rule fails on 15/16 tracks (D1).
- 13/16 tracks: every `pos` is a multiple of **4** (Focus works at `sr/4 = 11025 Hz`), and
  `q_k = pos_k/4` is *exactly* `floor(a + k*Q)` for a real `Q` (a ≈ q₀+0.5, i.e. rounding), with `Q`
  pinned to ~1e-5 samples. The implied tempo `60*11025/Q` is **not** the stored BPM; the stored
  BPM is `round(60*11025/Q * 100)` (e.g. 136.40893→13641, 91.99975→9200 — rounding, not truncation).
- 17765000 (135.00): granularity 1, exactly `pos0 + 19600k`.
- 76160460 (113.00), 75837571 (85.00): granularity 1, near-integer BPM but not a single linear grid
  (≤1 sample jitter, slight drift) — **open**: likely an integer-BPM snapping path in Focus.

## 7. Open questions / confidence

| item | confidence |
|---|---|
| get_beat_list (incl. fills, float32 pos, 100.0 bug) | high (read from asm) |
| get_bpm / NumCpp linear median, trunc | high |
| convertToMicrosec us/ms/frac, range table, fold loops | high; fold paths untested on golden |
| bpmToDouble / bpmToHalf / renumberBeat | high on asm reading; untested on data |
| getFirstBeatPos (stale in HP path → -1/-1) | high on order; effect on output: none on PQTZ |
| PQTZ = DetailedBeatInfo verbatim; PQT2 layout & checksum | verified on 16/16 |
| mode → hendou mapping for "Normal" (which `+0x70` value) | medium: golden consistent with hendou=0 (60-s window) |
| window-relative `pos` re-based by GetOffsetCalc — where? | open (Focus) |
| Focus grid generation (×4 quantisation, Q, integer-BPM tracks) | open (Focus) |
| `extra` (+10) field semantics | unknown, never reaches ANLZ |
