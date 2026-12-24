# 10 — Phrase analysis (song structure, ANLZ `.EXT` `PSSI`; phrase)

rekordbox 7.2.14, arm64 vmaddrs. **[V]** verified bit-exact against the app, **[A]** assumption /
not yet verified. Go: `phrase` (`phrase.Analyze`).

## 1. Summary

Phrase analysis is a classic hand-written DSP + rule system (`analyzer::SongStructureAnalyze`,
~170 member functions, ~54k arm64 instructions, Matlab-port style on `MatArray*` containers).
**No ML model is involved** (no TF/ONNX call is reachable from it). Inputs are the decoded PCM
(the same int16-scale float stream the beat analysis gets), the *constant* tempo and first-beat
position of the finished beat grid, and the track's pre-existing musical key (only used for one
header byte). Data-dependent transcendentals: `log10`, `__exp10` (UtaUmuAnalyze_a), plus
fixed-input `tan` (filter prewarp) / `cos` / `sin` / `sincos` / `exp2` (windows, kernels).

## 2. Call chain [V]

```
CBeatAnalyzeThread::analyze()                           0x100150a70
  (after the beat job: result BPM x100 [sp+0x6ac], DetailedBeatInfo list [sp+0x698])
  first-beat ms, beat number -> beatpos = convFirstBar[bn-1] = (1,4,3,2)[bn-1]   @0x103771f10
  if the first beat's tempo != result BPM and period < ms < 2*period: ms -= (int)period,
     beatpos = beatpos==1 ? 4 : beatpos-1                    @0x1001538e4
  key = T[DB key] (table @0x103771eb0) if the track already has a key (DB/cloud), else -1 -> 0;
     the key job runs *after* the phrase job                  @0x100151910 / 0x100152528
  new SongStructureAnalyze (0x1d78 bytes)  ctor              0x100441730
  Initialize(total, sr, bpm100, firstms, beatpos, key, beatOnly=0, b0, b1, &shared_ptr<Result>)
                                                            0x100441dc8
     b0 = b1 = (settings+0xc0 == 0); with the defaults they are 1 (see 5.) [V: 16/16 golden]
  pass 1: chunks of floor(sr*128/75) samples -> Analyze_AB  0x100441fe8  until state > 2
            Sub_Main_A (per 75264-sample block)              0x101c3b000
            Sub_Main_B (once, on <= 210 s at sr/8)           0x100b8de7c
            Sub_Main_C_init(+0x200 firstms, +0x204 beatpos)  0x1007da700
  pass 2: whole file again -> Analyze_CD                     0x100442340  until state > 4
            Sub_Main_C (per block, streaming per beat)       0x1007daca0
            Set_Sub_Main_C_Out                               0x1007dbb6c
            Sub_Main_D (structure judgement)                 0x10239ca70
              DataFortmatConvert -> SongStructureAnalyzeResult  0x10184c9d0
  notifySongStruct -> CAnalyzerIF::notify_song_struct -> CMusicAnalyzeFile::set_pmai_ext_song_struct_data
                                                            0x100f37470  (PSSI writer, section 6)
```

A runtime harness that drives this sequence of the app's own code on raw PCM packed to the golden
PSSI byte for byte on **16/16 Wired** tracks (the key argument for the two tracks whose header byte
0x1d is 0 must be >= 12, see 5.).

Go: `Analyze` = `gridInputs` (the first-beat / beatpos derivation above) → `extract` (stages A–C,
returns the Sub_Main_D inputs, `features`) → `judge` (Sub_Main_D, returns `Result`);
`Result.PSSI` packs the tag. `extract` returns nil, and `Analyze` a nil `Result`, when the app
writes no PSSI (7.).

## 3. Inputs and stage A [V]

* PCM: the decoder's int16-scale floats, L/R (`Analyze(L, R, …)`, R nil for mono).
* Mono mix (Analyze_AB/CD): `x = fma(R, 0.01/32768, L * (0.99/32768))` in double
  (constants 0x3e947ae147ae147b, 0x3effae147ae147ae).
* Initialize: fs=sr, fs/2, fs/8, fs/32 (+0x80..+0x98), block = (int)fma(fs, 1.7066666666666668, 0.5)
  = 75264 @ 44.1 kHz; bpm = bpm100 * 0.01 (0x3F847AE147AE147B).
* Sub_Main_A: `SongStructureAnalyze_resample2` = 8th-order Butterworth LP at fs/8*0.4 as four
  `c_filter` biquads (bilinear `make2`, 2cos((2k+1)pi/16)), decimate by 8 keeping y[8k+7]
  (`filter_8th_ds::downsample` @0x100acc390; the Go decimator runs the four sections interleaved
  per sample, the same arithmetic as four passes); first min(210 s, total/8) samples are kept.

`c_filter` (0x38 bytes: b0 b1 b2 a1 a2, state s1 s2; `filter.go`): prewarp @0x100351250 =
tan(w / (fs+fs)) * (fs+fs); make2 @0x1003512bc = bilinear transform of
(x0 s² + x1 s + x2) / (x3 s² + x4 s + x5) with T = 1/fs; make1 @0x100351278 = (x0 s + x1) / (x2 s + x3);
filter2 @0x10035137c = transposed direct form II with fused multiply-adds,
`y = fma(x,b0,s1); s1 = fma(-y,a1, fma(x,b1,s2)); s2 = fma(x,b2,-(y*a2))`; filter1 @0x10035133c
the first-order analogue.

## 4. Stage B (Sub_Main_B) [V]

On the low-rate buffer (fs8 = 5512.5 Hz), `stageb.go`:
BeatsSamplesCalc @0x1008dcf40 (beat k at (int)fma(fs8*60/bpm, k, off+1.5)),
RhythmPatternAnalyze @0x1022515c8 (16 slots per bar onset grid from |LP200| smoothed by LP10,
differenced; phase search @0x102251830..0x102251c78; members +0x260 last, +0x268 shift, +0x270 gmax),
LowPowerAnalyze16 @0x1010d0614 (per-beat quarter energies of LP100, `square_sum` = 8 fused lanes;
x4 unless fs ≈ 5512.5; per-bar sums), Detect4KicksPopRockRhythm @0x101b134d4 (5 decoded 16-slot
templates), DetectSnarePositionsFilter @0x101310b60 (HP300 8th order, |.|, LP5, diff),
DetectSnarePositions @0x101310fb0 (only the first nb/8 bars — as in the binary; only the per-bar
sorted values are used), DetectSnarePositionsForGenre @0x1008e3f88 (positions +0x210, count +0x250,
first +0x254; the values +0x230 are never read by Sub_Main_D and are not computed),
BeatposCorrection2016 (only the "dotted" flag +0x208 is live), BarPositionJudge @0x1012fae18 (+0x258).
Outputs +0x200..+0x258 match the app on 16/16.

## 5. Configuration bools [V]

`Initialize` args 9/10 (stored +0xc2/+0xc3) are `settings+0xc0 == 0`. With 1 (default):
BeatposCorrection2016's first-beat/bar outputs are overridden by the input grid and
BarStartCorrection is skipped, so phrase analysis never re-aligns the grid
(CBeatAnalyzeThread would otherwise shift/renumber the PQTZ grid @0x100153df4).
With 0, 2/16 Wired tracks get a different (re-aligned) structure — the golden data says 1.
A consequence: the first-beat ms +0xa4 (input) and +0x200 (BeatposCorrection2016 output) are equal,
so DetectSlowTempo's shift of the snare positions by fs*0.001*(+0xa4 - +0x200) adds +0 and is
omitted in Go.

Key: header byte 0x1d = (key < 12). For a freshly imported track key = -1 -> 0 -> 1; tracks that
already had a key (e.g. from cloud metadata) get T[key]. The phrase content does not depend on it.

## 6. PSSI tag [V]

`CMusicAnalyzeFile::set_pmai_ext_song_struct_data` @0x100f37470 packs `SongStructureAnalyzeResult`
(Go `Result`, `result.go`):

| PSSI off | size | source | Go |
|---|---|---|---|
| 0x0c | u32 | 24 (entry size) | |
| 0x10 | u16 | n = result+0x00 | `len(Phrases)` |
| 0x12 | u16 | mood = result+0x08 (1 high, 2 mid, 3 low) | `Mood` |
| 0x14 | 6 | 0 | |
| 0x1a | u16 | end_beat = result+0x18 | `EndBeat` |
| 0x1c | u8 | result+0x10 | `Header1C` |
| 0x1d | u8 | result+0x14 = key < 12 | `Header1D` |
| 0x1e | u16 | 0 | |

result+0x04 (first ms) and +0x0c (beatpos) are not packed (`FirstMs`, `BeatPos`).
Entry k (12 x u16 BE, `Phrase`): k+1, beat (+0x20), kind = structure_name (+0x28), beat_4 (+0x30,
bool), moriage (+0x38, bool), moriage_pos_judge (+0x40), moriage_pos_4/8/16_pos_start
(+0x48/50/58), aori (+0x60, bool), fill_in (+0x68, bool), fill_in_pos_start (+0x70). The bool
columns are stored as (v != 0). Field names come from the binary's assertion strings
("!result->moriage_pos_judge" ...). Local `share/` files are not XOR-masked; exported files are.

The kind numbers depend on the mood. For mid, 1 is Intro, 2-7 Verse 1-6, 8 Bridge, 9 Chorus and 10
Outro. For high and low, see [Deep Symmetry's ANLZ notes](https://djl-analysis.deepsymmetry.org/rekordbox-export-analysis/anlz.html#song-structure-tag).

## 7. Stage C (Analyze_CD pass 2, Sub_Main_C) [V]

`stagec.go` (driver), `stagec_beats.go` (per-beat analysers), `stagec_rhythm.go`
(RhythmPattern*_HP), `constantq.go` (IntroEndFind_a), `fft.go` (FFT_calc_1/2).

* Analyze_CD refuses to run (state stays 3, **no PSSI**) unless nb - beatpos > 30 (+0xc0, set by
  Sub_Main_C_init); `extract` returns nil then.
* The whole file is fed again in blocks of +0xbc samples (75264 @ 44.1 kHz). Each block is resampled to
  fs/2 (8th-order Butterworth *high*-pass at 0.55 fs/2, every 2nd sample: the high band aliases down), fs/8
  and fs/32 (Butterworth low-pass 0.4 fs/M) and appended to +0xa78/+0xa98/+0xab8.
* BeatsSamplesCalcFX @0x101ecfeb8: beat sample positions at the three rates (nb+1 entries each),
  `(int)fma(per, i, frintz(fma(firstms*1e-3, fs, 0.5)) + 1.5)`, nb = min over the rates.
* Beats are processed in segments of ~35.11 s (+0xb6c bars of 4 beats, the first shortened by the
  first-beat offset). When the accumulated time passes the segment end every per-beat analyser runs on the
  segment buffers with segment-relative beats; the samples from the segment's last beat on are carried into
  the next segment (and filtered again — the analysers' filters keep running across segments).
* Per-beat analysers (outputs concatenated, then moved by Set_Sub_Main_C_Out to the Sub_Main_D inputs,
  section 8.1): LowPeakAnalyze @0x1010fca2c (|LP100| -> LP5, per-beat and quarter maxima, flags),
  LowLevelAnalyze_a @0x10043b2f0 (|LP150| -> LP5 sums, x4), LowPowerAnalyze16 / _40Hz @0x1003a51d4
  (quarter-beat energies; _40Hz uses the nominal period for the last beat only), MiddleLevelAnalyze_a
  @0x1020978c0 (|HP500| -> LP5 sums), MiddlePeakAnalyze @0x1019abb88 (|BP 400-1000|, LP10 max),
  AllLevelAnalyze_a @0x1000ed10c (max |x|), AllPowerAnalyze16 @0x100fd3db0 (quarter square sums, max |x|),
  HiHatAnalyze_a @0x100bb6e8c (onsets of a fast/slow envelope follower on the fs/2 high band, thinned,
  counted per beat), HighPeakAnalyze32 @0x101fc10ac (8 eighth-beat maxima of |BP 5-7 kHz|),
  DividedBandAnalyze @0x100256c10, RhythmPatternAnalyze_HP @0x1004bf178 / 2_HP @0x1014898e8 (16 slots per
  bar; phase search @0x1004bf3fc..0x1004bf828, envelope alignment @0x1004bf890..0x1004bf9c4; members
  +0x1598.. / +0x16f0..; LP200 depends on fs/8: 4th order for 5512.5/6000/4000 Hz, 2nd for
  1378.125/1500/1000 — for other rates (fs = 96 kHz, 22.05 kHz) the app reads an uninitialised buffer,
  not reproducible), IntroEndFind_a @0x100dbe340 (+_init @0x100dbdbb8, hanning_ex @0x1004b0e48, frame loop
  @0x100dbe4a8: 72-bin constant-Q magnitudes of the fs/8 signal, bins 27.5 Hz * 2^(k/12), hop 256, rows
  23..71 computed and 0..22 left 0, 8 fused lanes per sum; streamed per segment with a carry buffer
  +0x1990; first-beat frame +0x1a2c rounded up with fcvtps), FFT_calc_2 @0x1000ec97c / FFT_calc_1
  @0x101cbe34c (c_fft: init @0x100b94920, make_hanning_window @0x100b94d3c, window @0x100b94e98,
  fft @0x100b94c10; per bar the bar is copied into a zeroed buffer of N+1+4*ceil(P) samples and frames
  start at beats 0, 2 (N = 4096) or 0..3 (N = 2048); 20 log10|X| or -200 below 1e-10 per bin).
* Rounding traps: MiddleLevel/MiddlePeak/AllLevel end the last beat at the next beat of the global array;
  the constant-Q kernel squaring of rows 12-71 computes re*re - im*im with FMUL+FMLS for the vector pairs
  but FMUL+FNMSUB for an odd last element.

## 8. Stage D (Sub_Main_D @0x10239ca70) [V]

`staged.go` (glue) + `bars.go genre.go peaks.go segment.go introend.go versehook.go type1.go labels.go
structure.go genre1.go format.go`. Order (all function I/O verified with a tracer on Wired, the glue end
to end on Wired + collection):

### 8.1 Inputs

Set_Sub_Main_C_Out @0x1007dbb6c moves the stage-C outputs to the members Sub_Main_D reads (Go
`features`; the names in parentheses are the keys of the recorded stage dumps):

| member | Go | | member | Go |
|---|---|---|---|---|
| +0xe50 | `LP16` (lp16) | | +0x1018 | `Band2` (band2) |
| +0xe70 | `AllPow16` (allpow16) | | +0x1050 | `FFT2` (fft2) |
| +0xe98 | `Pow16b` (pow16b) | | +0x1070 | `LP16At40` (lp16_40) |
| +0xeb8 | `LowPeak` (lowpeak) | | +0x1090 | `IntroEnd` (introend) |
| +0xee0 | `FFT1` (fft1) | | +0x10b0 | `AllLevel` (alllevel) |
| +0xef8 | `MidPeak` (midpeak) | | +0x10d0 | `HighPeak32` (highpeak32) |
| +0xf18 | `LowPeak2` (lowpeak2) | | +0x10f8 | `Beats8` (beats8) |
| +0xf38 | `HiHat` (hihat) | | +0x210 | `SnarePos` (snare_pos) |
| +0xf58 | `RPHP` (rp_hp) | | +0xe90, +0x1068 | `NumBeats` (se90, s1068) |
| +0xf78 | `LowLevel` (lowlevel) | | +0x10a8 = +0xde0 | `IntroCols` (s10a8) |
| +0xf98 | `RP2HP` (rp2_hp) | | +0x10ac = +0xde4 | `IntroFirst` (s10ac) |
| +0xfb8 | `LowPeak4` (lowpeak4) | | +0x10f0 | `IntroFlag` (s10f0) |
| +0xfd8 | `MidLevel` (midlevel) | | +0x200 = +0xa4 | `FirstMs` (s200) |
| +0xff8 | `Band1` (band1) | | +0x204 | `BeatPos` (s204) |
| +0x208 | `Dotted` (s208) | | +0x250, +0x254 | `SnareCount`, `SnareFirst` |
| +0x258 | `BarPos` (s258) | | +0xb0, +0xb8 | `Key`, `Total` |
| +0xa8 | `BPM` (sa8) | | +0x80, +0x90 | `FS`, `FS8` |

+0x1038 (a 1x1 zero matrix), +0xed8, +0x230 (snare values), +0x88/+0x98 (fs/2, fs/32) and +0xb4
(beatpos input) are written but never read by Sub_Main_D; Go does not carry them.

### 8.2 Steps

1. **Bar features** (`bars.go`, `peaks.go`): IntroEndFind_b @0x100fcc110 (only if +0x10f0 == 1; normalises
   +0x1090 IN PLACE), LowLevel_b @0x101c9be68, MiddleLevel_b @0x101c76998, MiddlePeak_b @0x100b4f530
   (scales +0xef8 IN PLACE — later functions see the scaled copy), AllLevel_b @0x101274ab8, HiHat_b
   @0x10227a774, HighPeak32_b @0x1001bcfe4, UtaUmuAnalyze_a @0x101119164 (75 Hz biquad per FFT frame,
   findpeaks_ex @0x101bde8ec — its left/right search indices carry over from peak to peak exactly as in
   the binary —, __exp10/log10). The 75 Hz prewarp is fixed: Apple tan(75·2π/11025)·11025 =
   0x407d786ad68595cb.
2. **Genre** (= PSSI mood, `genre.go`): DetectComp, DetectFadeOut, CalcMaxLevelRatio, DetectBPM128,
   DetectTenkeiGenre1, DetectSlowrock, CalcTrackLowPowerRatio (lp16 and lp16_40 vs allpow16),
   DetectSlowTempo and Detect4KicksPopRockRhythm — both take CTLPR#1's **per-bar sums** (auStack_1c8),
   not its ratios —, GenreDevideOverall, Genre12FinalJudge, FindSecurePoint @0x1019949d8.
3. **Type**: genre 1 -> type 1; genre 3 -> type 2; genre 2: secure-point 8/16-bar segments (glue),
   BlockAverage @0x1004af320, UpSimpleloopAna @0x100eb9ac4, Up4_8_16Ana @0x100809804,
   SongStructureAna_Type_Genre_Judge @0x1005f4970 (may also set genre 1).
4. **Intro end** (`introend.go`): IntroEndJudge_main @0x100e639d8 (tiles the inputs to >= 28 bars) ->
   IntroEndJudge @0x102367a0c: four estimates (low-peak rise, vocal onset, low-level change, middle-peak
   change) and a vote. The change test of the B/C phases compares bars v and **v+2** (@0x10236b8f0:
   Xn[v] / Xn[v+2], Xn[v+2] guarded).
5. **Verse/hook candidates** (`versehook.go`, `type1.go`): VerseHookAnaData23 @0x100b93db0 (12 arrays),
   then
   * type 2/3: VerseHookJudge23 @0x10144b540 (+Sub @0x1005ad01c on 16-bar windows), VerseHookAdd_genre23
     @0x1013fcb9c (ShortBreakDetection, SouonChangeDet, SnareFillinDet, VocalInDetection,
     CandidatesAdjustment), drop candidates beyond min(nb, len(ie_level)), zero those <= bar0+3, insert
     bar0 (+0x258);
   * type 1: VerseHookJudge_LowPeak @0x102102288 (step table @0x103848eb8), BreakFind, BigChangeFind,
     IrregularJudge (or [ie]), secure-point merge, VerseHookJudge_All (RatioCalc_Verse; step switch
     @0x10382c182), CandidateAdjust, RhythmPatternReject (if more than 0.052 candidates per second),
     VerseHookJudge23, VerseHookAdd_genre1, secure-point insert/delete;
   * IntroEndJudge flag 0 -> [bar0]; a duplicated first candidate is dropped.
6. **Labelling**
   * genre 2/3: ABmeloAnalyze @0x100c0f0d0 (segment similarity from FFT2: 8-lane fused sum of squares,
     mean+sd threshold), HooksoloAnalyze @0x101927a4c (codes 10/40/50), TenkaimeiAnalyze @0x100542f60
     (A/B melody labels 61..), BlockAverage, SongStructureJudge @0x10025c178 (only for OutroFeatureAna's
     codes), YokuyoAnalyze @0x100f19d1c (header byte 0x1c), OutroFeatureAna @0x1007a4ac4 (outro start =
     end beat), FeatureLastAdjust @0x10107d558 (first two passes only);
   * genre 1 (`genre1.go`): BlockAverage, SongStructureJudge (codes 10/30/40/50/60; flag != 1 -> header
     byte 0x1c), IntroFeatureAna, UpSimpleloopAna, Up4_8_16Ana (build-ups 32/33), UpSimpleloopAna_b,
     UpFeatureAna, HookFeatureAna (fill-ins: FillinSnareAna, FillinCutAna, FillinSnareAnaEX; Beat4Ana
     @0x101c78494 +1 codes), OutroFeatureAna (OutroKickoutAna @0x100fd3b84), FillAdjustAna,
     FeatureLastAdjust (all passes);
   * DataFortmatConvert @0x10184c9d0 (`format.go`): genre 1 decodes the 3-digit codes (hundreds = kind
     1..6, tens/units = beat_4, moriage / judge / pos4/8/16, aori, fill_in); genre 2/3 maps
     10/40/50/60 -> kinds 1/9/8/10 and labels > 60 to kinds (7,2,3,4,5,6)[label# % 6] (table
     @0x103809a48) in order of first appearance.

In-place mutations matter: SongStructureJudge rewrites zeros of its BlockAverage inputs to 0.003 (and
OutroFeatureAna / FeatureLastAdjust later read them), several analysers guard 0 -> 0.003 in their copies.
Out-of-range reads of the binary that the ports guard surface as a Go panic, which `judge` turns into
an error.

## 9. Numerics

* MatArrayFloat::sum @0x100e094a8 / sum(i, j) @0x100e0954c / square_sum @0x100e09628 and every vectorised
  accumulation: 8 lanes (lane = i % 8, lane 0 starts at the carried value), combined
  (((l0+l2)+l4)+l6) + (((l1+l3)+l5)+l7), tail in order (`lane8`). Fused (fmla) where the binary squares
  (square_sum, ABmelo), unfused elsewhere. The MatArray library spans 0x100e08898..0x100e0ba10.
* Some loops are compiled with reassociation: FillAdjustAna's 4-value sums are (a2) + ((a0+a1)+a3) in the
  ld4 vector path but ((a0+a1)+a2)+a3 for an odd last element; DetectFadeOut / CalcTrackLowPowerRatio use
  unrolled 16-value trees (`tree16`, `tree16b`).
* fma at the asm's fmadd/fnmsub sites (BeatsSamplesCalc, findpeaks_ex heights, GenreDevideOverall, c_filter);
  everything else unfused (`float64(x*y)`, doc/spec/14-fp.md).
* `max_val` comparisons: stages B and C keep the last of equal maxima (`lastMax`), stage D the first
  (`firstMax`); they differ only on ±0 and NaN.
* Transcendentals: data-dependent `log10` (stage C dB, UtaUmu) and `__exp10` (UtaUmu) — Apple libm, which is
  NOT correctly rounded — use `fp.Log10` / `fp.Exp10` (14-fp). Fixed-input `tan` (prewarp),
  `cos/sin/sincos/exp2` (windows, constant-Q kernels, FFT twiddles) happen only in `buildConsts`, once per
  sample rate, always in the same order: their Apple results are embedded in call order
  (`libm_phrase.bin`).

### 9.1 `libm_phrase.bin`

Uncompressed little endian; per sample rate (44100, then 48000): u32 rate, u64 FNV-1a hash of the
argument sequence (each argument's bits XOR op << 60, op = tan 0, exp2 1, sin 2, cos 3, sincos 4),
u32 count, then count u64 result bits (sincos: sin, cos). `getConsts` replays the values while
`buildConsts` runs and refuses a table whose count or hash does not match the code's calls, so a code
change that alters the arguments cannot silently use stale values. 234,851 values at 44.1 kHz,
254,382 at 48 kHz (3.9 MB). On macOS the darwin test `TestAppleLibm/table` re-records the table from
Apple libm and compares it; `RB_DUMP=<path> go test ./internal/phrase -run TestAppleLibm/dump` writes
a new one. Only 44.1 and 48 kHz are supported (`Analyze` errors otherwise).

## 10. Verification and results

* App harness (v0): Wired **16/16** PSSI byte-identical from PCM (14 exact, 2 differ only in header byte
  0x1d = pre-analysis key); collection **275/275** distinct tracks (mp3/flac/wav/aiff; 8 differ only in
  byte 0x1d).
* Go, full tier (`TestRecorded`, recorded stage dumps of the app's inputs and outputs; directory
  `$RB_STAGES/phrase`, default `~/.t3/projects/deadbea7/.cache/stages/phrase`, `<set>/<id>/` with
  `meta.json`, `fed.s16`, `din.bin`, `pssi.bin`; skipped when absent): per case the recorded PSSI's
  SHA-256 is pinned in the test table, `judge` on the recorded Sub_Main_D inputs gives that PSSI,
  `gridInputs` reproduces the recorded first ms / beatpos, `extract` on the fed PCM reproduces every
  recorded Sub_Main_D input bit for bit, and `Analyze` end to end gives the PSSI: Wired 16/16,
  collection 30/30, 15–30 s with the cases in parallel on an M-series Mac.
* Go, short tier (CI): synthetic integer-generated tracks (`synth`, 7 s at 300 BPM) end to end and
  through `extract` (SHA-256 of all features), and generated Sub_Main_D inputs (`songPlan`, moods 1/2/3)
  through `judge`; the goldens were produced by the v0 code. The port was additionally checked against
  v0 on 300 random synthetic tracks (both rates, 70–180 BPM, 12–111 s) and 400 random song plans:
  identical features digests, PSSI and errors.

## 11. Auto-cue integration

v0's auto-cue predictor can take the computed phrases instead of an ANLZ PSSI (`Result.Phrases`: start
beat and kind per phrase): Wired 16/16 and collection 120/120 cue rows exact; computed phrases == ANLZ
phrases on all Wired dumps.

## 12. Open issues

* Header byte 0x1d needs the track's key *before* analysis (DB/cloud), not derivable from audio (default
  key 0 -> 1, a fresh import).
* fs/8 not in {5512.5, 6000, 4000, 1378.125, 1500, 1000} (e.g. 96 kHz, 22.05 kHz decode rates): the app's
  RhythmPattern*_HP read uninitialised memory.
* A few out-of-range reads of the binary are guarded by exceptions in the ports (OutroFeatureAna D1[-1],
  VerseHookJudge_LowPeak overflow, FillinSnareAnaEX runs > 8, an all-zero delete_consecutive0_from_first);
  never hit on the 275 + 16 tracks.
