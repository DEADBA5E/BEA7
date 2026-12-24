# 00 — Overview: rekordbox 7.2.14 track analysis, end to end

DEADBEA7 reproduces, bit for bit, what rekordbox 7.2.14 writes when it analyzes a track with its
default settings: the high-precision beat grid (ANLZ `PQTZ`/`PQT2`, DB `BPM`), the key (DB
`KeyID`/`ScaleName`), the song structure (ANLZ `.EXT` `PSSI`), the auto cues (`djmdCue` rows with
Comment `CUE(Auto)`), the waveforms (ANLZ `PWAV`, `PWV2` in `.DAT`; `PWV3`, `PWV4`, `PWV5` in `.EXT`;
`PWV6`, `PWV7`, `PWVC` in `.2EX`) and the loudness / auto gain (DB `djmdMixerParam` Gain and Peak). The public entry point is the `analyze` package (`analyze.File`); the
`deadbea7 analyze` command saves its result in a CDB library, or prints it as JSON with `-json`.

| Setting (rekordbox3.settings key)  | Default | Meaning |
|------------------------------------|---------|---------|
| `HighPrecisionBeatAnalyze`         | 1       | ML (madmom-style) path |
| `trackAnalysisMode`                | 0       | Normal (constant BPM), not Dynamic |
| `trackAnalysisBpmRange`            | 1       | 70–180 (`grid.BPMRangeList`; `analyze.Options.BPMRange`) |
| `trackHiPrecisionBeatAnalysisMode` | 0       | `TrackBeatAnalyzeMode` |
| key / phrase / auto cue            | on      | `09-key.md`, `10-phrase.md`, `11-autocue.md` |
| waveforms / auto gain              | on      | `15-waveform-mono.md`, `16-waveform-color.md`, `17-loudness.md` |

## Backends

`analyze.File` takes the result from a backend chosen by name (`18-backends.md`) and converts it
into the one `analyze.Result`:

- `go` (default): the pure-Go port, `pipeline` over the stage packages below, in-process. Runs on any
  platform; it reads rekordbox's model weights and tracker tables from a local install or an
  exported asset pack (`assets`, `go run ./cmd/assets DIR`). It also ships as the plugin
  `deadbea7-backend-go`.
- `rekordbox`: the installed app's own analysis code run headlessly (`rekordbox`,
  `13-full-harness.md`), macOS arm64 only, as the plugin `deadbea7-backend-rekordbox`. It is the
  reference the `go` backend is tested against.
- any other name: a third-party plugin `deadbea7-backend-<name>` speaking `contract/backend.proto`.

`Result` holds what both backends can deliver identically: BPM×100, the beat grid (beat in bar,
BPM×100, ms, µs), key code and name, phrase mood / end beat / (beat, kind) entries, auto cues, the
loudness (LUFS, sample peak, auto-gain dB, master.db's gain and peak) and the `PQTZ`, `PQT2`, `PSSI`
and waveform tag bytes. Two things are left out on purpose:

- Auto-cue rows carry only `Kind`, `InMsec`, `InFrame`, `InMpegFrame` and `InMpegAbs`. The other
  `djmdCue` fields are the same for every auto cue (`OutMsec` −1, `Color` 255, `ColorTableIndex` 0,
  `Comment` `CUE(Auto)`, `11-autocue.md` §7) and the rekordbox driver does not report them.
- Phrases carry the `PSSI` fields only; `phrase.Result.BeatPos`/`FirstMs` are inputs of the phrase
  analysis that rekordbox never stores, so the `rekordbox` backend cannot report them. The full
  per-phrase fields are in the `PSSI` tag bytes.

`analyze.Compare` reports per field whether two results agree. `deadbea7 compare` reads the results
saved in a library and prints where the engines that were run, and the file's own tags, disagree.

## Bundle facts

- `Contents/MacOS/rekordbox`: universal (x86_64 + arm64), **not stripped** (full C++ symbols).
- Links `libtensorflow_cc 2.16.1`, `libonnxruntime 1.18.0`. No PyTorch.
- Beat models: `Resources/models/detect_beat/model7/` and `model8/`, Keras 2.12 SavedModels
  (`serving_default`: input `fltp` float32 `[batch, samples]`; outputs `output_2` `(frames, 2)`
  beat/downbeat activations at 100 fps, `output_1` `(frames, 314)` features). Graph: 3× STFT
  (1024/2048/4096, hop 441) → filterbank → log → positive spectral difference (madmom
  `RNNDownBeatProcessor` front end, 314-dim) → 3 stacked BiLSTM → Dense softmax. model7 and model8
  share the front end and differ in weights; the app uses model8. Pure-Go bit-exact evaluation:
  `12-model-numerics.md` (`engines/go/beat/beatnet`).
- Paths: `db::DatabaseMediator::GetBeatDetectModelNo{7,8}DirectoryPath()` @ 0x10149e698 / 0x10149e74c.
- `Resources/vd_param.pb` is encrypted (vocal detection). `models/detect_cue_model` holds the auto-cue
  networks (`11-autocue.md`, `engines/go/cue/model`); `models/embed_model` is unrelated.

## Pipeline (arm64 addresses)

```
CBeatAnalyzeThread::analyze()                         0x100150a70
 └ AnalyzeJobBeatDetector::Detect()                   0x102349e94
    └ highPrecisionBeatAnalyze()                      0x10234a064
       1. legacy BALibWrapper (this+0x98) already ran: GetBpm, GetBeatNum, GetOffsetCalc
          mode==4 → hendou=1; mode==2 → GetBpmHendou(); else 0  → SetBpmHendou()
       2. madmom::analyze(dir7, dir8, std::string path, int, int, bool hendou, json&)  0x10232ca34
            rbxfrm::PcmReaderTemplate<Float2> decode → L/R float
            madmom::analyze(dir7, dir8, float*L, float*R, int n, long long, bool)      0x10232a1a0  (TF)
            madmom::downbeat_tracking(...)                                              0x102322f80
            madmom::get_beat_list(vector<pair<float,int>>, long long, int, int)         0x102327b1c
            madmom::get_bpm(json, bool)                                                 0x102328d48
          → json {"bpm": int, "beatList": [{"pos": int, "numBar": int, "bpm": int}, ...]}
       3. BA_BeatInfo[] (12 B: pos, numBar, bpm) → BALibWrapper::CalcBeatPos_Focus(...)  0x101f79128
          GetBpm_Focus / GetBeatNum_Focus / GetBeatPos_Focus
       4. getFirstBeatPos() (static table convFirstBar)                                 0x10234ac14
          convertToMicrosec(...)                                                        0x10234ad34
          (bpmToDouble 0x10234b274 / bpmToHalf 0x10234b890 / renumberBeat 0x10234ba10)
 └ CBeatAnalyzeThread::notifyBeat → ANLZ PQTZ / PQT2
 then, on the same reader's PCM and the finished grid: key (09), phrase (10), auto cue (11)
 and, fed in the same read loop: legacy LoudViewMaker / ZoomViewMaker → PWAV, PWV2, PWV3 (15),
 analyzer::WaveCreator → PWV4–PWV7, PWVC (16), LoudnessAnalyzer (libebur128) → gain, peak (17)
```

"High precision" is a hybrid: the ML beats and downbeats are refined by the legacy DSP beat library
(`BeatAnalyzer_2_0`) "Focus" stage. Stock madmom on the model activations gets the BPM within ~0.03
but the beat phase off by ~16 ms and different downbeats, so the post-processing has to be
reproduced exactly.

`pipeline` mirrors this: `Decode` returns the two readers' PCM (`13-aac.md` §6; they differ
only for HE-AAC), the beat analysis feeds the legacy library the int16 round trip of the legacy
reader and model8 the 60 s window of madmom's reader, and key, phrase and cue all read the legacy
reader (`CBeatAnalyzeThread`'s). `Stages.Grid` redoes only `convertToMicrosec` for another BPM range:
the range does not enter any earlier stage.

## Specs and code

| Spec | Stage | Package |
|------|-------|---------|
| [01-input-and-model.md](01-input-and-model.md) | audio file → PCM → model input window and activations | `engines/go/beat/frontend`, `engines/go/pipeline` |
| [02-dbn.md](02-dbn.md) | DBN/HMM downbeat tracker | `engines/go/beat/dbn` |
| [03-focus.md](03-focus.md) | Focus stage and its legacy dependencies | `engines/go/beat/focus` |
| [03b-uba-envelope.md](03b-uba-envelope.md) | UnitBeatAdjust envelopes, `getOffsetCalc` | `engines/go/beat/uba` |
| [03c-uba-adjust.md](03c-uba-adjust.md) | UnitBeatAdjust BPM fine-tune and beat adjust | `engines/go/beat/focus` |
| [03d-focus-tail.md](03d-focus-tail.md) | Focus path A tail: downbeat re-selection | `engines/go/beat/focus` |
| [04-beatlist-bpm-grid.md](04-beatlist-bpm-grid.md) | beat list, BPM, `convertToMicrosec`, PQTZ/PQT2 | `engines/go/beat/grid` |
| [05-ba2-frontend.md](05-ba2-frontend.md) | BeatAnalyzer_2_0 front end | `engines/go/beat/ba2` |
| [06-ba2-beatinfo.md](06-ba2-beatinfo.md) | legacy BPM / beat decision | `engines/go/beat/ba2` |
| [07-ba2-envelope-maker.md](07-ba2-envelope-maker.md) | UnitEnvelopeMaker | `engines/go/beat/ba2` |
| [08-mpg123.md](08-mpg123.md) | MP3 input, libmpg123 1.15.3 | `engines/go/audio/mp3`, `engines/go/audio/mpg123` |
| [09-key.md](09-key.md) | key | `engines/go/key` |
| [10-phrase.md](10-phrase.md) | phrase / song structure (PSSI) | `engines/go/phrase` |
| [11-autocue.md](11-autocue.md) | auto cue | `engines/go/cue`, `engines/go/cue/model` |
| [12-model-numerics.md](12-model-numerics.md) | detect_beat model in pure Go (TF 2.16.1 arithmetic) | `engines/go/beat/beatnet` |
| [13-aac.md](13-aac.md) | M4A/MP4 AAC and FLAC input, reader-side resampling | `engines/go/audio/m4a`, `engines/go/audio/flac`, `engines/go/audio/resample` |
| [13-full-harness.md](13-full-harness.md) | the `rekordbox` backend | `engines/rekordbox` |
| [14-fp.md](14-fp.md) | floating-point semantics, Apple libm in portable Go | `fp` |
| [15-waveform-mono.md](15-waveform-mono.md) | mono waveforms PWAV, PWV2, PWV3 | `engines/go/waveform` |
| [16-waveform-color.md](16-waveform-color.md) | colour and 3-band waveforms PWV4–PWV7, PWVC | `engines/go/waveform` |
| [17-loudness.md](17-loudness.md) | loudness, auto gain (libebur128) | `engines/go/loudness` |
| [18-backends.md](18-backends.md) | backend interface, plugin protocol, conformance | `backend`, `backend/plugin`, `backend/backendtest` |

Supported input: MP3, FLAC and M4A/MP4 (AAC-LC and HE-AAC; AudioToolbox on macOS, FFmpeg on Linux).
Files at 44.1 or 48 kHz are analyzed at their own rate; other rates are resampled by rekordbox's
reader-side converter to 48 kHz (multiples of 8000) or 44.1 kHz (`resample.DecodeRate`).

## Ground truth

`internal/golden` embeds rekordbox 7.2.14's own output, copied from the proof of concept's
`tests/golden`:

- **Wired CD**: "The WIRED CD: Rip. Sample. Mash. Share." (Wired Magazine, November 2004; Creative
  Commons Sampling Plus / NC Sampling Plus), 16 VBR MP3s at 44.1 kHz from the Internet Archive item
  [`The_WIRED_CD_Rip_Sample_Mash_Share-2769`](https://archive.org/details/The_WIRED_CD_Rip_Sample_Mash_Share-2769)
  (mirrored from the Free Music Archive). Per track: the file name, its SHA-256 and size, the DB
  BPM, key and auto-cue rows, and the `PQTZ`, `PVBR` (from `ANLZ0000.DAT`), `PQT2` and `PSSI` (from
  `ANLZ0000.EXT`) tags. Track 241389004's DB key `D` came from rekordbox's cloud analysis, not
  from the app's own code, which gives `Dm` (`09-key.md` §10); the golden holds `Dm`.
- **Collection regression tracks**: 5 FLACs from a private collection that once exposed Focus and
  UnitBeatAdjust bugs (`03-focus.md` §A12, `03c-uba-adjust.md` §2). Only the audio's SHA-256 and
  size, the DB BPM and range, the `PQTZ` tag and the stage values the app's code produced for them
  (legacy BPM, `getOffsetCalc`, ML BPM, Focus BPM and beats) are stored, no paths.
- **Stage digests** (`stages.json`): per Wired track, SHA-256 digests of the decoded PCM, the model
  activations, the Focus beats and the auto-cue scores, plus the legacy BPM, offset, model window, ML
  BPM and Focus BPM. They were recorded from the `go` backend while `pipeline`'s test
  compared the same values with the app's own (the proof of concept's stage dumps), so they let any
  machine locate a divergence by stage without those dumps.
- **Waveforms and loudness** (`wave.json`): per Wired track, the SHA-256 of each waveform tag and
  the exact loudness values, recorded from the `rekordbox` backend (rekordbox 7.2.20), which matches
  the app's own ANLZ files and master.db on the Wired CD and on library tracks (13-full-harness §4).

`go run ./cmd/corpus` scores a whole rekordbox library the same way: `internal/masterdb` decrypts
`master.db` (SQLCipher 4 defaults: PBKDF2-HMAC-SHA512 with 256000 rounds, AES-256-CBC pages with an
HMAC-SHA512 in the 80 reserved bytes, under the passphrase every installation shares; committed WAL
frames are applied) and reads each track's path, DB BPM, key and auto cues; the grid and PSSI come
from the track's ANLZ files under `share/`.

`go run ./cmd/contract` prints the output JSON schema and these expectations into `contract/`, so a
change to either needs a human approval.

Version: the goldens are rekordbox **7.2.14**'s output. `rekordbox` runs only
on the versions in `rekordbox.VerifiedVersions`, **7.2.19.0342** and **7.2.20.0354**, whose analysis
matches the 7.2.14 goldens exactly (16/16 Wired tracks, every field).

## Test tiers and the data they need

`god test -short` (CI, every platform) uses only committed fixtures and must stay within 100 ms per
test and 5 s per package (`.config/god.jsonc`). `god test` adds the heavy tiers, each skipping with a reason when its data
is missing:

| Data | How tests find it | Used by |
|------|-------------------|---------|
| rekordbox 7 install (weights, tracker tables) | `/Applications/rekordbox 7/rekordbox.app`, or `RB_APP`; or an exported asset pack in `RB_ASSETS`, or a build with `-tags embedassets` | every whole-track test, `assets` |
| rekordbox 7.2.19.0342 or 7.2.20.0354 on macOS arm64 (the research drivers: 7.2.20.0354 only) | as above | the `rekordbox` backend (built as a plugin into `.cache/plugins`): `analyze` (`TestWired/rekordbox`, `compare`, `TestOptions`), `backend/backendtest`, `engines/rekordbox`, `engines/rekordbox/internal/research` |
| Wired CD audio | `RB_WIRED` (a directory with the 16 MP3s); else `~/Downloads/The_WIRED_CD_Rip_Sample_Mash_Share-2769`; else `os.UserCacheDir()/deadbea7/wired`, downloaded there from the Internet Archive (SHA-256 checked) only when a test needs it and the rekordbox assets are present, or `RB_WIRED_DOWNLOAD=1` | `analyze`, `backend/backendtest`, `engines/go/pipeline`, `engines/go/audio/mpg123`, `engines/rekordbox` |
| collection FLACs | found by size and SHA-256 under `RB_COLLECTION` (default `~/Music`) | `analyze` and `engines/go/pipeline` `TestCollection` |
| proof-of-concept stage dumps | `RB_STAGES`, else `.cache/stages` (a symlink to DEADBEA7-v0's `.cache`, gitignored) | deep per-stage comparisons in `engines/go/audio/pcm`, `engines/go/beat/*`, `engines/go/key`, `engines/go/phrase`, `engines/go/cue`, `engines/go/cue/model`, and the dump cross-check in `engines/go/pipeline` |
| other proof-of-concept recordings | `RB_BIA_CASES`/`RB_BIA_UNITS` (`.cache/ba2bia*`), `RB_FOCUS_CASES` (`.cache/focus_cases`), `RB_KEY_COLLECTION`, `RB_CUE_COLLECTION`, `RB_SRC_TABLES` | exhaustive legacy-BPM, Focus, key, cue and resampler case sets |
| opt-ins | `RB_EXHAUSTIVE` (2^32 sweeps), `RB_GEN`, `RB_GEN_LIBM`, `RB_DUMP`, `RB_LIBM_SCALE` | `fp`, `engines/go/beat/beatnet`, table generators |

Every analysis stage has a heavy end-to-end check that needs only the Wired audio, a rekordbox
install and the committed goldens: decode (`engines/go/audio/mpg123` and `pipeline`, PCM
digests), legacy beat analysis, offset, model, tracker and Focus (`pipeline` stage digests),
beat grid, key, phrase and auto cue (`analyze` against the app's tags and DB rows), and the
`rekordbox` backend against both. The stage-dump tests go deeper (every intermediate buffer) but
only run where the proof of concept's dumps exist.

The proof of concept's runtime harness (`re/harness/`, which drove `BALibWrapper` and probed the
binary with breakpoints) is replaced by `rekordbox` (the full analysis) and
`engines/rekordbox/internal/research` (stage-level probes); see `13-full-harness.md`.
