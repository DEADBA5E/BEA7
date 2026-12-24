# 13 — The rekordbox backend: full headless analysis in-process (`rekordbox`)

The `rekordbox` backend runs rekordbox's complete default analysis on one audio file inside a plain
process, using only the app's code: its decoder (`rbxfrm::PcmReaderTemplate`), its legacy beat
library, its TensorFlow beat models through `madmom::analyze`, and its key, phrase and auto-cue
code. We supply no decoded PCM, beats or model outputs. It is the independent reference the `go`
backend is checked against.

Go: `rekordbox` (runtime setup, the `fullh` driver, result parsing),
`engines/rekordbox/internal/research` (the stage drivers and in-process probe/trace tools, §8). In v0 this was
`re/harness/` (`make_dylib.py`, `fullh.c`, `ba2h.c`, …) built by hand with Python and lief.

Markers: [V] verified bit-exact against the app's own output (golden ANLZ + DB rows).

Version: the addresses below are those of `CFBundleShortVersionString` **7.2.20.0354**, on which the v0
spike and this backend were first run (the rest of doc/spec names 7.2.14, the version the stages were
reverse-engineered on; the analysis output matches the same goldens). `fullh` does not use them: `Setup`
looks up every function by its symbol in the app's own symbol table (`csrc/symbols.txt`), so a build that
only moves code needs no change. Names say nothing about struct sizes and offsets, which `fullh.c` still
assumes, so `Setup` refuses versions that are not in `rekordbox.VerifiedVersions`.

To add a version: put it in `VerifiedVersions`, run `go test ./analyze ./engines/rekordbox` with the
Wired audio, and keep it only if every track passes. `Setup` names any symbol the new build lacks.
**7.2.19.0342** was added this way. The research drivers (§8) still use fixed 7.2.20.0354 addresses.

## 0. The runtime harness

The arm64 slice of the rekordbox binary can be turned into a dylib (filetype DYLIB, LC_MAIN and
LC_LOAD_DYLINKER removed, LC_ID_DYLIB added) and loaded in a plain process next to copies of the
bundle's dylibs and `Frameworks/`. Static initializers run harmlessly, and no GUI, database or licence
check is involved. A driver `dlopen`s it as `@executable_path/librb.dylib`, finds its load address
with `_dyld_get_image_header`, and calls functions by their file vmaddr
(`base + addr − 0x100000000`).

## 1. Setup and use from Go

`rekordbox.Setup(ctx, Config{App, CacheDir})` builds the runtime directory; `rekordbox.Default`
memoizes it per process with the defaults (`$RB_APP` or `/Applications/rekordbox 7/rekordbox.app`;
`$RB_RUNTIME_DIR` or `os.UserCacheDir()/deadbea7`). Steps, all in Go plus three system tools:

1. Read the version from `Contents/Info.plist` (`plutil -extract CFBundleShortVersionString raw`).
2. Runtime dir = `<cache>/rekordbox-<version>-<hash>`, where `<hash>` is the first 12 hex digits of
   SHA-256 over the embedded C sources (`go:embed csrc/*.c`) and the build recipe. A `stamp.json`
   records the binary's path, size and mtime, the version and the hash; the dir is reused only when
   the stamp matches, so an updated app or edited driver rebuilds it. The cache directory may not be
   inside a `.app` bundle (§6).
3. Build into a temporary sibling `.build-*` and rename it into place (concurrent builders: the
   loser keeps the winner's dir):
   * `cp -c -R Contents/Frameworks` and `cp -c Contents/MacOS/*.dylib` (APFS clones, plain copies if
     cloning fails);
   * `Arm64Slice`: the arm64 slice of the universal binary (`debug/macho` fat header, 135 MB);
   * `PatchDylib` edits the load commands directly on the bytes: filetype MH_EXECUTE → MH_DYLIB, drop
     LC_MAIN and LC_LOAD_DYLINKER, insert LC_ID_DYLIB `@executable_path/librb.dylib` (timestamp 0,
     current/compat version 1.0.0) where the first removed command was, rewrite `ncmds` /
     `sizeofcmds` and zero the freed tail. The new commands must end before the first section's
     file offset, which is checked; no section data moves. On the rekordbox binary the edit is size
     neutral (LC_MAIN 24 + LC_LOAD_DYLINKER 32 bytes out, LC_ID_DYLIB 56 bytes in);
   * `codesign -f -s - librb.dylib` (ad-hoc; replaces the app's signature);
   * `symbols.h`: the address of every symbol in `csrc/symbols.txt`;
   * `clang -O1 -o MacOS/fullh fullh.c`.

`(*Runtime).Analyze(ctx, path, Options)` (and the package-level `rekordbox.Analyze`) runs
`MacOS/fullh <abs path>` as a subprocess, one process per track, and parses its JSON stdout into a
`Result`. `Options`: `BPMRange` (index, 0 = default 1), `NoKey`, `NoPhrase`, `NoCue`, `PriorKey`. The
environment passed to the driver: `FULLH_APP` (the bundle's `Contents`, where the models are read),
`FULLH_RANGE`, `FULLH_PRIORKEY`, `FULLH_NOKEY` / `FULLH_NOPHRASE` / `FULLH_NOCUE` / `FULLH_NOWAVE`; inherited
`FULLH_*` and `LIBRB` are dropped. `FULLH_FZ=0` (flush-to-zero off) is still read by the driver for
experiments but is not exposed.

The app's libraries print to stdout (static initializers, the BeatInfoAnalyzer debug text, TF
logging), so fullh moves fd 1 to stderr before `dlopen` and writes the JSON to a dup of the original
stdout. Go keeps stderr only for error messages.

Driver output: `sr, file_sr, length, channels, bitrate, legacy_bpm, bpm` (×100), `key` (balib code,
root + 12·minor; −1 when disabled), `key_name`, `beats` = `[[beatInBar, bpm×100, ms, µs remainder], …]`
(PQTZ plus PQT2's µs), `phrase_state`, `pssi` (hex of the whole unmasked PSSI tag, empty when there is
none), `cues` (djmdCue Kind / InMsec / InFrame / InMpegFrame / InMpegAbs), and `time` (seconds per
stage). The path is not echoed (it would need JSON escaping).

`Result` versus the `go` backend's types:

| field | representation |
|---|---|
| `BPM`, `LegacyBPM` | int32 tempo × 100, as v0 `pipeline.Result.BPM` / `LegacyBPM` |
| `Beats` | `[]grid.DetailedBeatInfo` (Num, BPM×100, Ms, Frac = µs remainder, Extra = 0): the same type `ConvertToMicrosec` returns; `PQTZ()` packs the ANLZ tag with `grid.PQTZTag` |
| `Key`, `KeyName` | the code of `key.Result.Key` (0..23) and its name; −1 / "" when off |
| `PSSI` | the tag bytes; `Phrase()` / `ParsePSSI` unpack them into a `phrase.Result` (Mood, EndBeat, Header1C/1D, Phrases). `BeatPos` and `FirstMs` are not in the tag and stay 0 |
| `Cues` | `[]Cue{Kind, InMsec, InFrame, InMpegFrame, InMpegAbs}`. v0's `cue.Row` also carries OutMsec −1, Color 255, ColorTableIndex 0, Comment "CUE(Auto)", which are constant for auto cues and not produced by the driver |
| `Timings` | per stage, `time.Duration` (load, decode, feed, beat, key, phrase, cue, total); no Go-backend counterpart |
| `SampleRate`, `FileSampleRate`, `Length`, `Channels`, `BitRate`, `PhraseState` | reader facts and the SongStructureAnalyze state (> 4 = finished) |

On other platforms `Setup` returns `rekordbox.ErrUnsupported`.

## 2. Call sequence (arm64 vmaddrs)

The process follows `CBeatAnalyzeThread::analyze` @0x100150a70 step by step. The thread object
itself is not used: it needs the DB, a DataSource, the job manager and a juce thread.

1. **FPCR.FZ = 1** on the calling thread, because `juce::Thread::threadEntryPoint` @102502a98
   enables flush-to-zero before `run()` (as in keyh).
2. **Reader** (13-aac §7): `PcmReaderTemplate<Float2>(String path, sr=0, Priority −1, 0xd55, 0,
   nullptr)` @0x1028746cc (0x2a8 bytes). If `getFileSampleRate()` @0x10287c75c is not 44100 or
   48000, the reader is reopened at 48000 (rates that are multiples of 8000) or 44100. `len =
   *(int*)(reader+0x1f8)`, `total = len−1`. The fed range `[0,total)` is read with the **int16**
   `getStreamAt(int, short*, short*, int)` @0x102877c80 in pieces of ≤ 512 frames; a short read is
   zero-filled (as `CBeatAnalyzeThread::getStreamAt` @0x1001570b4 does). The app uses
   Priority 0 here. −1 (synchronous, as madmom uses) gives the same samples (05 §2b).
3. **Main read loop**, in blocks of `min(2·sr, total−pos)`, int16 values as float:
   * `BALibWrapper::SetSample` @0x101f78edc. The wrapper is built with `BALibWrapper(1)`
     @0x101f78d40, `SetVersion(2)` @0x101f78d60, `Create(0, sr, total, 0x20, 1, 1, 0)` @0x101f78d7c
     and `SetBpmHendou(0)` @0x101f790e4.
   * cue: mono `(R+L)·0.5f` (memcpy for mono) → `CuePointPredictor::setData` @0x101b65598. The
     predictor is constructed first with `CuePointPredictor(xgb, cnn, sr, false)` @0x101b62a84, and
     the two model paths are libc++ long-mode `std::string`s that point into the app bundle.
   * waveform: `WaveCreator::readWaveData(L, R, n)` @0x100d64a4c on the same blocks, right after
     `SetSample` (analyze @0x100153728). The creator is built before the loop as
     `WaveCreator(reader, 2·sr)` @0x100d62df4 (0x8560 bytes; analyze @0x100151eb4).
   * loudness: `LoudnessAnalyzer::addBuffer(L, R, n, 0x8000)` @0x101361498 on every `stride`-th block
     (block index from 0), `stride = min(total/sr/30 + 1, 16)` (analyze @0x10015206c, @0x100153744).
     The analyzer is `LoudnessAnalyzer()` @0x1013613d4 (0x28 bytes) + `init(2, sr)` @0x10136143c.
   * key: L/R blend `fmaf(R, s9, L·s10)` (09 §2), then `BALibWrapper::Resample` @0x101f78f40 into the
     decimated key buffer.
3b. **Waveforms and loudness**, as analyze does after the loop (@0x1001533b0, @0x100153a48,
   @0x100154bb4, @0x100154f44). The `notify*` conversions are re-stated in C; the tag layouts are
   `CMusicAnalyzeFile`'s (15-waveform-mono, 16-waveform-color):
   * PWAV: `GetLoudWave` @0x101f7928c → 400 `BA_WaveInfo {float height; u32 color}`; byte =
     `(u64)(float)V_Devide(height) | color<<5` with `CBeatAnalyzeLib::V_Devide` @0x10015a338 on the
     singleton (`SingletonHolder::get` @0x10015d478, holder @0x105749698) (`notifyLoud` @0x100157478).
   * PWV2: `GetDotsWave` @0x101f792bc → 100 entries; byte = 1 if `(long)height` is 0, else the first
     of 15..3 whose threshold (0x50c2 … 0x517) it exceeds, else 2 (`notifyDots` @0x100157580).
   * PWV3: `GetZoomWave(NULL)` @0x101f792ec gives the count, a second call the entries; byte =
     `(int)height | color<<5` (`notifyZoom` @0x1001579b8).
   * `WaveCreator::createWave(1, 1, 1, 1)` @0x100d62efc, then PWV4 from `getWholeWaveData`
     @0x100d65abc (1200 × 6 floats; byte = `(int)((float)(v·128)·(1/32768))`, `notifyWhole`
     @0x100159328 with scale 32768); PWV5 from the colour-zoom buffer (count +0x670, pointer +0x678;
     raw little-endian `r | g<<3 | b<<6 | h<<9` → big-endian `r<<13 | g<<10 | b<<7 | h<<2`); PWV6 =
     the 3600 bytes at +0x7738; PWV7 = the 3-byte entries at +0x8558 (count +0x8550); PWVC = the three
     u16 at +0x8548 (`getWaveNormalizeCoef`), big-endian.
   * Loudness: `calcLoudness(&lufs)` @0x101361694 and `calcSamplePeak(&peak)` @0x1013616ec (0 = ok),
     `auto_gain_db = trackLoudness2AutoGaindB(lufs)` @0x1013617a8 (= −10 − lufs), master.db's
     `gain = (float)__exp10(auto_gain_db·0.05)` and `peak = (float)peak` (17-loudness).
4. **Beat**: the real `AnalyzeJobBeatDetector::highPrecisionBeatAnalyze` @0x10234a064 on a
   hand-built detector (§3). Internally it calls `GetBpm/GetBeatNum/GetOffsetCalc` on the legacy
   wrapper and `SetBpmHendou`. Then `madmom::analyze(dir7, dir8, std::string path, sr, offset,
   hendou, json&)` @0x10232ca34, which opens its **own** reader, cuts the 60 s window, and runs
   TF model7/8 + the DBN + `get_beat_list` + `get_bpm`. After that come the json → `BA_BeatInfo[]`
   conversion, `CalcBeatPos_Focus` @0x101f79128, `GetBpm_Focus/GetBeatNum_Focus/GetBeatPos_Focus`,
   `getFirstBeatPos` @0x10234ac14, and `convertToMicrosec` @0x10234ad34 (with `bpmToDouble` /
   `bpmToHalf` / `renumberBeat`). Results: `DetailedBeatInfo*` at det+0x58, count at det+0x64,
   BPM×100 at det+0x68.
5. **Key**: `AnalyzeJobKey::getKey` @0x101b22bf4 on a fake `this` whose +0x60 points to
   `{BALibWrapper*}` (the same legacy wrapper). Arguments: `juce::Array<DetailedBeatInfo>` = the
   grid from step 4, `bpm×0.01f`, `shared_ptr` to the key buffer, its length, `nb>0`, `sr`, `total`.
6. **Phrase** (10 §2): `SongStructureAnalyze` ctor @0x100441730 (0x1d78 bytes). firstms / beatpos
   come from the first grid beat (`convFirstBar` = 1,4,3,2; back up one beat if that beat's tempo is
   not the result BPM and `period < ms < 2·period`). Then `Initialize(total, sr, bpm, firstms,
   beatpos, max(prior,0), 0, 1, 1, &shared_ptr<Result>)` @0x100441dc8. Pass 1 feeds blocks of
   `floor(sr·128/75)` to `Analyze_AB` @0x100441fe8 until state > 2. Pass 2 feeds the whole file again
   to `Analyze_CD` @0x100442340 until state > 4 (only if state ≥ 3 and ss+0xc0). If state ≤ 4 at
   the end there is no PSSI and no cue. PSSI is packed from `SongStructureAnalyzeResult` with the
   `set_pmai_ext_song_struct_data` layout (10 §6). That packing (≈20 lines) is the one piece
   written in C rather than called.
7. **Cue** (11 §5–8): beat samples = low 32 bits of `fma(sr·0.001, ms, 0x1.8p52)`, then
   `CuePointPredictor::getScores` @0x101b63c2c (ONNX Runtime 1.18.0 in-process). Pairs
   `(beat−1, score)` in reverse phrase order are sorted with the app's own
   `std::__introsort<…, analyze()::$_3&, pair<int,float>*>` @0x10015dc5c. The empty comparator is
   elided, so the call is `(first, last, depth = 2·floor(log2 n))`. Then
   `ScoreCalculator::getTotalScores` @0x10192a0a0 with a zero 3×36×6 personal trend and a zero
   posdist. CueManager's selection is re-stated in C (11 §7): A = first beat with beatInBar 1, the
   first candidate at the same ms is dropped, the next 3 candidates are sorted by time and become
   Kinds 2, 3, 5. `InFrame = (unsigned)(ms·0.15)`. For VBR MP3 (reader `getBitRate()` = 0, standing
   in for DB BitRate 0), `InMpegFrame = InFrame>>1` and `InMpegAbs = getMpegFrameOffset(ms, path,
   tbl, total)` @0x10180bf38. The table and total come from the app's own frame scan
   `analyzeMpegFrameOffset(path, tbl, &total)` @0x10180becc.

## 3. The hand-built AnalyzeJobBeatDetector

Only the fields that `highPrecisionBeatAnalyze`, `getFirstBeatPos` and `convertToMicrosec` touch:

| offset | contents |
|---|---|
| +0x00 | vtable; slot 0x40 = log(this, status, String fn, line) → returns `status` (the real one does too; HP returns status 0 on success) |
| +0x10 | callback object; vtable slot 0x10 = notify(this, 3, Array*) → no-op stub |
| +0x18 | `AnalyzeParametorManager`: +0x70 beat mode (2..4 = high precision; 4 → hendou 1, 2 → `GetBpmHendou()`, 3 → 0; fullh uses 3), +0x7c BPM range index (table @0x10389929c, {min,max}: 0,1 = 70–180, 2 = 48–95, … 10 = 128–255; out of 0..10 → `SetBpmRange(1)`) |
| +0x20 | `AnalyzeJobManager` (only `SetUrahaku` → byte +0x10) |
| +0x28 | content: +0x10 DataSource* (vtable slot 0x28 returns `const juce::String*` = path), +0x18 its shared_ptr control (may be null), +0x20 int decodeSR, +0x28 long long len (full reader length; becomes convertToMicrosec's length argument), +0x30 byte hendou (written) |
| +0x30 | `juce::String[2]` = model7 dir, model8 dir (`…/Resources/models/detect_beat/model7/`, `…/model8/`, as `GetBeatDetectModelNo{7,8}DirectoryPath`) |
| +0x58/+0x60/+0x64 | out: `juce::Array<DetailedBeatInfo>` data / allocated / used |
| +0x68 | out: BPM×100 (focus BPM, possibly halved/doubled by convertToMicrosec) |
| +0x6c/+0x70/+0x74, +0x78/+0x80, +0x88/+0x90 | out: sr/len copies, shared_ptr<BA_BeatInfo[]> (cleared), first-beat pos / bar code |
| +0x98 | `BALibWrapper*`, legacy run already complete |

`DetailedBeatInfo` (12 B) = `u16 beatInBar, u16 bpm×100, u32 ms, u16 µs remainder, u16 pad`.
`Detect()` @0x102349e94 would do the same after two virtual calls (vt+0x48 = "has legacy result").
Calling `highPrecisionBeatAnalyze` directly skips them.


## 4. Results [V]

`go test ./analyze -run TestWired/rekordbox` (this backend through `analyze.File`), 2026-11-30,
Mac16,11 (12 logical cores → ORT DOP 6 as on the reference Mac), against `internal/golden` (taken from
v0 `tests/golden/wired`: DB BPM, the ANLZ PQTZ, PQT2 and PSSI tags, the DB key name and the auto-cue
rows). `TestWired/compare` finds the `go` backend's `analyze.Result` identical on all 16 tracks:

| set | grid (PQTZ, all beats) | DB BPM | key | PSSI (byte 0x1d masked) | auto cues (Kind, InMsec, InFrame, InMpegFrame, InMpegAbs) |
|---|---|---|---|---|---|
| Wired, 16 MP3 | **16/16** (PQT2 too) | **16/16** | **16/16** (*) | **16/16** | **16/16** |

(*) 241389004: the analysis gives Dm, which the test expects. The DB holds D, a cloud-downloaded key
rather than this machine's analysis, so the golden records Dm.

Waveforms and loudness (§2 step 3b), against the app's own files: on 25 library tracks (4 M4A, 6 MP3,
15 FLAC) and the 16 Wired MP3s, every waveform tag equals the app's ANLZ `.DAT`/`.EXT`/`.2EX` tag byte
for byte, and gain and peak equal master.db's `djmdMixerParam`, except two tracks whose library
analysis differs in a few entries: 172106815 (FLAC; 2 PWAV and 2 PWV5 entries) and 241389004 (Wired;
2 PWV5 and 1 PWV7 entries, each off by one level). The harness gives the same with FPCR.FZ off; the
cause is open. `internal/golden/wave.json` records the harness's output.

The v0 spike (same driver, built by `make_dylib.py`) also matched 5/5 collection FLAC grids and DB BPMs,
including 70942706 (legacy BPM 143.50 → final 75.49, 96 beats, so convertToMicrosec halves it) and
the 44.1 kHz FLACs. FLAC cues have no MPEG fields (bitrate ≠ 0 / not MP3).

## 5. Runtime

Per track, sequential, one process per track: dylib load + static init ≈ 0.6–0.9 s warm. The **first**
load after building the dylib takes ≈ 18–20 s (dyld / code-signature validation of the 135 MB image),
and later loads are cached. Building the runtime directory takes ≈ 0.5 s (clones, patch, codesign,
clang). Wired, 2026-11-30, with other analysis jobs running on the machine:

| stage | typical |
|---|---|
| decode (reader, int16) | 0.1–0.8 s (3.7 s worst under load) |
| feed (SetSample + key resample + cue setData) | 0.5–1.8 s |
| beat (`highPrecisionBeatAnalyze`: TF SavedModel load ≈ 0.2 s, 60 s window inference, DBN, Focus) | 1.9–4.4 s; 8.8 s on 110014017 and 9.6 s on 64852368 (repeatable, track-dependent) |
| key | 0.1–0.35 s |
| phrase | 0.5–1.3 s |
| cue (samplecnn + xgb via ORT) | 0.5–3.1 s |
| **total** | **4.6–9.5 s**, 13–15 s worst case; 130 s for all 16 |

A long-running process would avoid the load and the TF model reload, but that is untested.
The TF SavedModel is reloaded by every `madmom::analyze` call.

## 6. Pitfalls

* Static initializers and the library print to **stdout**. Redirect before `dlopen`.
* Never build or run the runtime inside a `.app` bundle copy: macOS bundle protection stalls the
  launch. `Config` rejects a cache directory under a `.app`.
* `vt+0x28` of the DataSource returns a **pointer** to a `juce::String` in x0, not an sret.
  `highPrecisionBeatAnalyze` immediately calls `toStdString()` on it.
* The introsort instantiation takes no comparator argument (the empty lambda is elided). Passing
  `(first, last, &cmp, depth)` would put a pointer into the depth slot.
* `analyzeMpegFrameOffset` / `getMpegFrameOffset` take `juce::String` **by value**. On arm64 that
  means a pointer to a String the caller owns (`&g_path` works because the callee copies it).
* `juce::String` construction: `String(CharPointer_UTF8)` @0x1024d75f8 for paths (non-ASCII
  names), `String(const char*)` @0x1024d1720 is ASCII only.
* Exit with `_exit` after flushing. The app's static destructors (TF, ORT, juce) are not safe to
  run in this host.
* The reader at Priority 0 starts a background fill thread. Priority −1 reads synchronously and
  gives the same samples.
* Mode +0x70 = 3 is our stand-in for "HighPrecisionBeatAnalyze=1, trackAnalysisMode=0" (hendou 0,
  verified by the 16/16 match). Mapping the settings file to 2/3/4 is [A]. Dynamic mode (4) is
  untested.
* VBR detection uses the reader's `getBitRate()==0` as a proxy for DB BitRate 0. It holds on the
  16 Wired MP3s. A CBR MP3 would wrongly get no MPEG fields if the reader reported 0 for it
  (untested).
* PSSI byte 0x1d depends on the key the track had **before** analysis (`Options.PriorKey`). It cannot
  be derived from audio.
* Non-default personal trend (`cue_personal_trend.json`) is passed as zeros, as in cueh.

## 7. Not yet covered

* `CBeatAnalyzeThread::analyze` itself, including the DB write, PVBR/PVB2 and vocal
  detection (the `vd_param.pb` model). fullh re-sequences the thread's steps around the app's
  functions instead.
* M4A/AAC (the two-reader split in 13-aac §7 is handled by the app's readers, but no AAC golden was
  run here). Sample rates other than 44.1/48 kHz were not exercised.
* Second-generation cue Kinds (re-analysis appends 6..9) and non-default auto-cue settings.

## 8. Research drivers (`engines/rekordbox/internal/research`)

The stage drivers of the reverse-engineering work, embedded the same way and compiled into a runtime
dir by `research.Build(ctx, rt)` (binaries land next to `librb.dylib`; `TestBuild` builds them all and
checks that `ba2h` loads the dylib):

| tool | sources | use |
|---|---|---|
| `ba2h` | ba2h.c, probe.c | `analyzer::BALibWrapper` (BeatAnalyzer_2_0) on raw PCM, or `BeatInfoAnalyzer::analyze` directly. `ba2h focus <pcm_s16_stereo> <sr> <ml.bin> <mlBpm> <out.json>` runs steps 1 and 3 of highPrecisionBeatAnalyze in the app's code with a given ML beat list (int32 triples pos/numBar/bpm), separating "our ML beats differ" from "our Focus differs" |
| `keyh` | keyh.c, probe.c | key analysis pieces (doc/spec/09-key.md) |
| `ssah` | ssah.c, probe.c, trace.c | `SongStructureAnalyze` on raw PCM, with state snapshots (10-phrase) |
| `cueh` | cueh.c | `CuePointPredictor` + `ScoreCalculator` on given inputs (doc/spec/11-autocue.md) |
| `rdh` | rdh.c | the app's `PcmReaderTemplate` decode and SRC coefficient dumps (13-aac) |
| `wch` | wch.c | `analyzer::WaveCreator` alone on the legacy reader: reader facts, filter coefficients and every intermediate buffer (16-waveform-color) |

`probe.c` is an in-process breakpoint tool for when lldb isn't available: `brk #1` is patched into a
copy of the dylib (re-signed), and a SIGTRAP handler logs GPRs/SIMD regs/stack and selected
std::vectors, then resumes through a MAP_JIT trampoline (orig insn; brk #2). Probe sites must not be
PC-relative instructions. Vector specs in `$PROBES`: `x<r>` vector at x[r], `s<off>` at sp+off,
`p<r>+<off>` vector pointer stored at x[r]+off, `r<r>+<off>` vector at x[r]+off, `m<r>+<off>` 64 raw
bytes at x[r]+off. `trace.c` is a function I/O tracer on the same brk/trampoline idea. v0's
`probe.py`, which patched the copy and parsed the records, was Python and is not ported; with the
v0 harness, all 16 Wired tracks matched the real legacy library (BPM, beat positions, GetOffsetCalc).
