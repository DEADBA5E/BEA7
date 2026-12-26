# 01 — Audio file → PCM → model activations (rekordbox 7.2.14, arm64)

Scope: everything inside `madmom::analyze` up to the `madmom::downbeat_tracking` call, plus the
decoder (`rbxfrm::PcmReaderTemplate<Float2>` → `rbxfrm::FileReadMp3` → bundled libmpg123).
Implementation: `engines/go/beat/frontend` (analysis window, mono mix, chunk plan),
`engines/go/audio/pcm` (the reader's int16 stream, shared with the legacy beat analysis and key),
`engines/go/beat/beatnet` (the model, 12-model-numerics.md), `assets` (model files, §8);
decoding lives in `audio` (08-mpg123.md, 13-aac.md).

Legend: **[V]** read directly from code, **[E]** confirmed empirically with the bundled
libmpg123 / SavedModel, **[A]** assumption / not fully traced.

## 1. Call chain and arguments

```
AnalyzeJobBeatDetector::Detect                                   0x102349e94
  mode = *(AnalyzeParametorManager+0x70); mode-2 < 3 → highPrecisionBeatAnalyze, else legacy   [V]
AnalyzeJobBeatDetector::highPrecisionBeatAnalyze                 0x10234a064
  hendou = (mode==4) ? 1 : (mode==2) ? BALibWrapper::GetBpmHendou() : 0     (mode 3 → 0)       [V]
  madmom::analyze(dir7, dir8, path, decodeSR, BALibWrapper::GetOffsetCalc(), hendou, json)  @0x10234a250 [V]
```

* `dir7`, `dir8` = `*(job+0x30)` / `+8`, filled in `db::DatabaseMediator::execAnalyze`
  (0x10149cec0 / 0x10149cee4) from `GetBeatDetectModelNo7DirectoryPath()` (0x10149e698,
  string `models/detect_beat/model7/` @0x104fe83d1) and `...No8...` (0x10149e74c,
  `models/detect_beat/model8/` @0x104fe83ec). **[V]**
* `decodeSR` = `AnalyzerContentManager+0x20` = `CBeatAnalyzeThread+0x3930`, written in
  `CBeatAnalyzeThread::analyze` (0x100150a70): file SR if 44100 or 48000; else 48000 if
  `sr % 8000 == 0` (the `*0x26e978d5 ror 6 < 0x83127` test) else 44100. **[V]**
  `+0x28` = `length-1` (sample count used by legacy). **[V]**
* `offset` = `BALibWrapper::GetOffsetCalc()` — start sample of the 60 s excerpt, comes from the
  *legacy* DSP beat analyzer that ran before (needed for constant-tempo mode; not covered here).

## 2. Outer `madmom::analyze(String,String,std::string const&,int sr,int offset,bool hendou,json&)` 0x10232ca34

1. `~` in path expanded with `getenv("HOME")`. **[V]**
2. `new PcmReaderTemplate<Float2>(path, sr, Priority -1, 0xd55, 0, factory=nullptr)` (0x10232cbf4).
   2nd ctor arg = decode sample rate (resampler target; `ReaderImpl::loadFile(..., sr)`). **[V]**
3. Window (0x10232cbf8–0x10232cc44), `len = *(int*)(reader+0x1f8)` (= `getLengthInternal`), `m = sr*60`: **[V]**
   ```
   if len == 0:         start = offset, count = 0
   elif hendou:         start = 0,      count = len-1            # whole track minus last sample
   elif (len-1)-offset > m:  start = offset, count = m           # 60 s from legacy offset
   elif len-1 <= m:     start = 0,      count = len-1
   else:                start = len-1-m, count = m               # last 60 s
   ```
4. Reads `getChannelNum/getFileSampleRate/getBitRate/getBitSize` (→ json `numChannels`,
   `sampleRate`, `bitRate`, `bitDepth`; `decodeSampleRate`=sr; `decodeSamples`=count). **[V]**
5. `L = new float[count]`, `R = new float[count]`; loop `getStreamAt(start+i, bufL, bufR, min(512, count-i))`
   (0x102877edc: calls virtual `getStreamAt(int, Float2*, int)` then de-interleaves). Stereo: L←bufL,
   R←bufR; **channels != 2: both L and R ← bufL** (0x10232ccd4). Stops when a read returns < 1. **[V]**
6. Inner analyze (below) → `vector<pair<float,int>>` (time in "44.1k seconds", int).
7. If `sr != 44100`: times rescaled (0x10232cdd8): elements `[0, N-r)` (r = N&3, or 4 if N&3==0, when N>4;
   all elements if N<=4 go to the tail loop) as `t * (44100f/sr)`, the last r as `(t*44100f) * (1f/sr)`. **[V]**
8. If `hendou`: chunk-boundary repair on the beat list (0x10232ced0–0x10232dc80), **[V] structure, [A] exact booleans**:
   - for each boundary `T = b*60.0` s, b=1..k-1 (k = count/(60 sr)), and the pen/last boundary
     `(iVar5+iVar2)/sr` (see §4): find first beat i with `t[i] >= T`; need i>=2 and i+1<N;
     `d = t[i]-t[i-1]`, `r1 = d/(t[i-1]-t[i-2])` (0 if denom<=1.1920929e-07), `r2 = (t[i+1]-t[i])/d` (0 if d<=eps);
     - n1=int(r1+.5): if n1>1 and 1.35<=r1<=3.5 and 0.25<=r2<=0.75 → insert n1-1 beats in (t[i-1],t[i]);
     - else n2=int(r2+.5): if n2>1 and 0.9<=r1<=1.1 and 1.35<=r2<=3.5 → insert n2-1 beats in (t[i],t[i+1]);
     - else if r1<0.3 → erase t[i]; else if r2<0.3 → erase t[i+1].
   - final pass i=1..N-2: `q=(t[i+1]-t[i])/(t[i]-t[i-1])`, `q2=(t[i+1]-t[i])/(t[i+2]-t[i+1])`; if
     int(q+.5)>1 and q>=1.8 and q2>=1.8 (q2 skipped for the last interval) → insert int(q+.5)-1 beats.
   - inserted value = `fmaf(Δ*float(j), 1f/float(n), t_prev)` (0x10232d0d4), pair.second = 1.
   (Belongs to the beat-list spec owner; transcribe from `dec/analyze_10232ca34.c` / asm.)
9. `get_beat_list(beats, count, sr, 4)` (0x102327b1c), `get_bpm(json, true)` (0x102328d48) → json `beatList`, `bpm`. **[V]**

## 3. Inner `madmom::analyze(String dir7, String dir8, float* L, float* R, int sr, long long n, bool hendou)` 0x10232a1a0

* `R==nullptr → R=L` (0x10232a214). L or n == 0 → empty result. Model dir missing → cerr "models not found". **[V]**
* Model: **hendou → dir7 (model7), else dir8 (model8)** (bool test 0x10232a1e8; x1 kept = 2nd String). **[V]**
  `TFWrapper::Model(dir, false, std::thread::hardware_concurrency(), true)` (0x10232a280):
  `LoadSavedModel` tag `serve`, default RunOptions, `SavedModelBundleLite` (0x1034216b0);
  `TFWrapper::defaultSessionOptions(false, hw, true)` (0x1034211bc). Field offsets resolved by poking a
  real `SessionOptions` built by the bundled libtensorflow_framework and serializing it:
  +0x118 intra_op = max(1,hw), +0x120 inter_op = max(1,hw), +0x124 use_per_session_threads = false,
  +0x125 allow_soft_placement = true → **ConfigProto bytes `10 0c 28 0c 38 01`** (hw=12). **[V]+[E]**
  The GPU branch (`device_count["GPU"]=0`, since 3rd arg = true; the GPUOptions 0.3 / OptimizerOptions
  writes are on the 3rd-arg=false path) only runs if `TFWrapper::gpu_available()` finds a
  `/physical_device:GPU`; the bundled macOS build has only CPU:0 → dead. No graph/optimizer/JIT options.
  `Model::run` = `Session::Run(inputs, outputs, {}, &out)` (no RunOptions). **[V]**
  Bundled C API with this config is **bit-identical** to pip TF 2.16.1 `saved_model.load` signatures
  (16/16 Wired 60 s windows, model7/model8, odd lengths; intra/inter 1 vs 12; reruns) — 0 ULP. **[E]**
  This repository evaluates the SavedModel in pure Go only (`engines/go/beat/beatnet`, 12-model-numerics.md);
  v0's TensorFlow C backend was the reference it was proven against and is not ported.
* Input per call: tensor DT_FLOAT shape `[1, len]`, data `x[i] = (R[i] + L[i]) * 0.5f` (float32,
  `fadd` then `fmul`; NEON and scalar paths identical) — **no gain, normalisation, resampling,
  padding or trimming**. **[V]**
* `Session::Run` feed `"serving_default_fltp:0"` (string @0x1050158f8), fetch
  `"StatefulPartitionedCall:1"` (@0x10501590f) = signature output **`output_2`, shape (frames, 2)**
  (StatefulPartitionedCall:0 = `output_1` (frames, 314) is not fetched). **[V]+[E]**
* Output wrapped as `nc::NdArray<float>(dim0=frames, dim1=2)` view over tensor data, columns in
  model order (col0, col1) → `downbeat_tracking(act, beats_per_bar={4}, 70.0, 180.0, 60, 100, 16, 0.05f, true, 100.0)`
  (0x10232a754 etc.; 02-dbn owner). Frame rate is "100 fps" only at 44.1 kHz: hop 441 samples at
  the decode rate, which is why the outer function rescales by 44100/sr. **[V]**
* Frames per call: `len//441 + 1` (6001 for 60 s @44.1k) **[E]**.

## 4. Chunking (hendou only; 0x10232a2bc–0x10232c01c) **[V]**

```
m = 60*sr; k = n / m (int)
if k < 1:  one call on [0,n) (no time offset)
rem = n - k*m
if rem < 1 or rem >= 30*sr:  pen = [(k-1)m, +m),  last = [k m, +rem)
else:                        h = (n-(k-1)m)/2 (trunc);  pen = [(k-1)m, +h),  last = [(k-1)m+h, n)
for i in 0..k-2:  call on [i m, +m); times += (float(sr)*0x3ab2544a /*60/44100f*/) * float(i); row_stack (no dedup)
pen, last (if length>=1): call; times += float(start) * 0x37be37c6 /*1/44100f*/;
   if start>=1 and accumulated non-empty: t_last = last accumulated time;
      j = first index of the new chunk where |t_last - t_new| stops decreasing (scan from 0);
      append new[j+1:] (drop new[0..j])
   else accumulated = new
result → madmom::to_vector → vector<pair<float,int>>
```
Constant-tempo mode (`hendou=0`): exactly one model8 call on the 60 s window, no offset, no dedup
(0x10232aa44–0x10232af6c). Times are relative to `start` (offset is applied later by the caller).

## 5. Decoder: `rbxfrm::PcmReaderTemplate<Float2>` → `rbxfrm::FileReadMp3` → libmpg123

* Reader selection: `AudioReaderFactory` default chain; `FileReadMp3Factory::createReaderFor`
  (0x102872268) accepts `*.MP3` (case-insensitive) → `FileReadMp3` (0x1308 bytes). Not AVFoundation. **[V]**
* libmpg123 = `Contents/MacOS/libmpg123.0.dylib` loaded dynamically
  (`Mpg123DynamicLibraryHandle`, 0x10283cd78), symbols resolved by name. **[V]**
  It is mpg123 1.15.3 (generic decoder, `-ffast-math`); its pure-Go port is in 08-mpg123.md.
* `FileReadMp3::decoderOpen` (0x10283dafc): `mpg123_new(NULL)`, `mpg123_param(VERBOSE,0)`,
  **`mpg123_param(MPG123_FLAGS, 0x300 = SEEKBUFFER|FUZZY)`** (replaces defaults → **GAPLESS off**:
  no encoder-delay / padding / decoder-delay removal), `mpg123_param(INDEX_SIZE,-1)`,
  `format_none`, `mpg123_format(rate, channels, MPG123_ENC_SIGNED_16)`, `open_feed`; then feeds
  frames until `decode_frame != NEED_MORE`. **[V]**
* Own frame table, `FileReadMp3::FrameAnalyzer::analyze` (0x10283d140) **[V]**: skips ID3v2
  (v2.0/3.0/3.1/4.0, syncsafe size+10, anywhere), sync = `b0==FF && b1>=F0` (MPEG1/2 only),
  layer≠0, bitrate idx∉{0,15}, sr idx≠3; size = `(spf/8 * kbps*1000)/sr + pad`, spf 1152/576;
  first frame must pass `checkContinuousMpegSync` (0x10283ed4c, next 2 headers equal under mask
  `FF FE 0C C0`) and `checkXingVbri` (0x10283eb48: "Xing" with frames flag / "Info" / "VBRI").
  **The Xing/Info frame stays in the table** and `first_fed = spf` (FileReadMp3+0x100): it is never
  fed to mpg123 and is rendered as `spf` zero samples. Xing frame count is ignored for length.
  Length = Σ spf over all table frames (incl. the Xing frame). No LAME-tag parsing at all.
* `FileReadMp3::decode(pos, startFrame, reopen)` (0x10283e510) + `AbstractFileReadDec::fileRead`
  (0x1028313c0): feeds one frame (`min(size,0x2000)` bytes) per `mpg123_decode_frame`; NEED_MORE
  lag compensated via `+0xfc`; decoded buffers shorter than a full frame are dropped; seek →
  reopen at `frame-5` (5-frame preroll). Output float = `float(int16) * 0x38000000 (1/32768)` per
  channel; R = sample[ch-1] (mono: L=R). **[V]**, emulated 1:1 in `engines/go/audio/mp3`.
* Net result **[E]** (Spoon – Revenge, bundled lib, block sizes 512/1024/1152/4096 identical):
  `app_pcm[t] == mpg123_no_gapless_int16[t - 1152] / 32768` exactly, `app_pcm[0:1152] = 0`
  (Xing frame), length = ng + 1152. I.e. **app PCM = 1 silent Xing frame + non-gapless libmpg123
  16-bit decode**. vs. libmpg123 gapless: +1681 samples (1152 + 529 decoder delay; this file has
  no LAME delay), vs ffmpeg: +1152 (ffmpeg float decoder is not bit-identical).
* Sample rates other than 44.1/48 k are resampled by the reader (`rbxfrm::SampleRateConverter`,
  `f2dsp::c_src` Kaiser, `Float2_SamplingFunctionSRC.cpp`): bit-exact port in `engines/go/audio/resample`, see
  13-aac.md §6. Which reader is resampled (the CBeatAnalyzeThread reader vs madmom's): 13-aac.md §7.
* FLAC: `engines/go/audio/flac` (FileReadFlac). M4A/MP4 AAC: `engines/go/audio/m4a` (FileReadMp4), 13-aac.md.
  ALAC: `engines/go/audio/alac` through `engines/go/audio/m4a`, reader not traced (13-aac.md §1).
  WAV/AIFF/.aac: not traced.

## 6. Self-check (`Spoon_-_05_-_Revenge.mp3`, 44.1 kHz stereo, 5662 frames incl. Xing)

| decoder | samples |
|---|---|
| app emulation (`engines/go/audio/mp3`) | 6 522 624 (= 5662·1152) |
| libmpg123 no gapless | 6 521 472 |
| libmpg123 gapless | 6 520 943 |
| ffmpeg (default) | 6 521 472 |

hendou=1: window count 6 522 623 → chunks [0,2 646 000) (6001 frames), pen [2 646 000,+1 938 311)
(4396 frames, t_off 60.0), last [4 584 311,+1 938 312) (4396 frames, t_off 103.95263) — model7.
hendou=0 (offset 0 assumed): 2 646 000 samples → (6001, 2) — model8.

## 7. Open questions

1. `GetOffsetCalc()` (legacy BALib) value — required for constant-tempo window start. **Blocking for mode 3.**
2. Which `TrackBeatAnalyzeMode` values map to 2/3/4 (`AnalyzeParametorManager+0x70`, `SetBeatAnalyzeMode`).
3. TF numerics: C++ Session with N intra-op threads vs Python TF 2.16.1 — bit-identity of
   `output_2` not proven (OptimizerOptions bytes at +0x10/+0x17/+0x20 unresolved; possibly JIT level).
4. ~~Ring-buffer block size assumed 512~~ resolved: `updateWritePoint` @10287598c reads FileReadMp3
   forwards in `min(0x2800, len−1−pos)` = 10240-frame pieces. Emulation output is bit-identical for 512 and
   10240 on all 16 Wired files. See 05 §2b for the full legacy-feed audit: same reader, same timeline.
   Still open for the **ML** path: madmom reads from `start = offset` without `setPosition`. If the ring
   buffer repositions there (`updateReadPoint` @1028756b0, not traced), FileReadMp3 seeks with a 5-frame
   preroll. The window samples could then differ slightly from the sequential decode we use. Activations
   have been insensitive so far.
7. Our emulation differs from a plain libmpg123 non-gapless decode (+1152) only inside the final frame
   (4 of 16 Wired files, at most about 1150 samples). Which one matches the app is unverified, and it does not
   matter for beats.
5. `checkContinuousMpegSync` return codes (1 = retry at +1, 2 = abort) only approximated.
6. ~~SRC path~~ (13-aac.md §6) and WAV/AIFF/.aac readers unimplemented; the ALAC reader is untraced.

## 8. Model files and tables (`assets`)

The beat models, the tracker's transition tables (02-dbn.md §3) and the auto-cue models are
AlphaTheta's and are never committed. `assets.Open` finds them, first match wins:

1. embedded: a binary built with `-tags embedassets` after `go run ./cmd/assets assets/files` filled
   `assets/files/` (git-ignored);
2. `$RB_ASSETS`: a directory with the pack layout (also written by `go run ./cmd/assets DIR`),
   for Linux and other machines without the app;
3. the installed app: `$RB_APP`, default `/Applications/rekordbox 7/rekordbox.app`.

Pack layout: `model8/`, `model7/` (SavedModels from `Contents/Resources/models/detect_beat`),
`detect_cue_model/*.onnx` (`Contents/Resources/models/detect_cue_model`), `dbn_tables.bin` (the
three madmom tables read from the arm64 slice of `Contents/MacOS/rekordbox` by symbol, in a small
`RBDBNTB1` container), and `MANIFEST` (`sha256  path` per file, checked by `Pack.Verify`).
`go run ./cmd/assets` checks every file against the digests of rekordbox 7.2.14 (`assets.Pinned`,
identical in 7.2.20) and fails on a mismatch; the tables are additionally pinned by
`assets.TablesDigest`, since the tracker's log of them is only proven equal to Apple libm on
exactly those values.

v0 also read `$RB_DBN_TABLES` (a tables file) and `$RB_MODELS`/`$RB_MODEL8` (model directories);
`$RB_ASSETS` covers both.

