# 13 — M4A/MP4 AAC and FLAC input, reader-side resampling (rekordbox 7.2.14, arm64)

Scope: what the app's readers deliver for `.m4a` / `.mp4` AAC files, up to the L/R float stream
that the analysis consumes (beat grid, key, phrase), plus the reader-side sample-rate converter.
That converter applies to every format whose reader rate is not the decode rate.

Go: `engines/go/audio/m4a` (FileReadMp4 + decoder backends), `engines/go/audio/resample`
(SampleRateConverter), `engines/go/audio/flac` (FileReadFlac, §1.1). The reader wiring of §7 is
`pipeline.Decode`. In v0 these were `internal/m4a`, `internal/src`,
`internal/flacread`, `pipeline` and the `tools/m4adump` comparison tool.

Legend as elsewhere: **[V]** read from the code, **[E]** confirmed empirically against the app's own
code in-process, **[A]** assumption.

Status: **bit-exact on macOS.** The PCM equals the app's `PcmReaderTemplate<Float2>` output on 12/12
collection m4a, 11/11 synthetic files and 29/29 sampled on-disk m4a (the only exception is the
app's never-written last sample, §5). End to end against the app's ANLZ and DB, on the 12 collection
tracks: grids 12/12, keys 12/12, PSSI 12/12. On Linux, FFmpeg's decoder gets within ±1 LSB on about
0.1% of samples. That still gives 12/12/12 on the collection, but it is not exact in general (§9).

## 1. Reader selection [V]

`AudioReaderFactory::addDefaultFactories` @0x102871cb4 registers the factories in this order
(the vtables map to typeinfos):

```
Streaming, AudioPart, Wav, Aiff, Mp3, Mp4 (.M4A/.MP4), Aac (.AAC), Flac, Alac (.M4A/.MP4), Rbsc, Juce, iPod
```

`ReaderImpl<Float2>::loadFile` calls `createReaderFor(path, true)` @0x102871e84. Each factory
tests the extension (`endsWithIgnoreCase`, not the content). The first reader whose `fileOpen(path)`
(vtable +0x10) also succeeds wins.

* `.m4a` / `.mp4` → **`FileReadMp4`** (0x1d8 bytes). Confirmed in-process: `createReaderFor`
  returns a FileReadMp4 for both LC and HE-AAC files, moov-first and mdat-first alike. [E]
* `FileReadMp4::decoderOpen` rejects non-AAC source formats (§3), so ALAC `.m4a` falls through to
  `FileReadAlac` (`Mp4AtomParser` + Apple's open-source `ALACDecoder`, 16/24-bit, scale 2^-31 at
  +0x78). Go: `engines/go/audio/alac`, a port of Apple's reference decoder (16, 20, 24 and 32-bit,
  1 to 8 channels), behind `m4a.Parse` / `m4a.DecodeFile` when the first audio track has an `alac`
  sample entry instead of `esds`. The reader side is **not traced** [A]: the rate is the magic
  cookie's 32-bit `sampleRate`, the frames come from the same stts/stsz/stsc/stco tables as §2, the
  length is the sum of the decoded packet lengths (= Σ stts for files that end in a partial frame),
  1–2 channels only, `L = s[0]`, `R = s[ch-1]`, each sample left-justified to 32 bits and scaled by
  2^-31. The integers equal FFmpeg's on every file tried (§10).
* `.aac` (ADTS) → `FileReadAac` (`juce::AudioFormatManager` + `juce::CoreAudioFormat`).
  **Not implemented / not traced.**

### 1.1 FileReadFlac [V]

`engines/go/audio/flac`. libFLAC stream decoder; FLAC is lossless, so any conforming decoder gives the
same integers (the Go port uses github.com/mewkiz/flac).

* length = STREAMINFO `total_samples` (FileReadFlac+0x40, metadata callback @0x102838c4c); a stream
  with `total_samples` = 0 is rejected.
* only 1 or 2 channels are accepted (`analyze` @0x1028384a0: `ch-3 >= -2` unsigned).
* sample scale = `1.0f / (float)ldexp(1.0, bits-1)` (`analyze` @0x102838594), an exact power of two.
* `fileRead` @0x102838774: `L = (float)s[ch0] * scale`, `R = (float)s[ch_last] * scale`; samples past
  the decoded data are 0.

## 2. FileReadMp4::analyze(bool) @0x1028446e8 [V]

1. **Atom map** (`getAtomMap(start, len, parent)` @0x10283fc08, table `s_atomTable` @0x1038e5648).
   Only these atoms are recorded as {type, payload size, payload offset}; others are skipped,
   not descended:

   | atom | parent | children at payload + |
   |---|---|---|
   | ftyp, mdat | any | leaf |
   | moov | any | 0 |
   | mvhd, trak | moov | leaf / 0 |
   | tkhd, mdia | trak | leaf / 0 |
   | mdhd, hdlr, minf | mdia | leaf, leaf, 0 |
   | smhd, stbl | minf | leaf / 0 |
   | stsd | stbl | 8 |
   | mp4a, alac, drms | stsd | 28 / leaf / leaf |
   | esds | mp4a | leaf |
   | stts, stsc, stsz, stco, co64 | stbl | leaf |

   Each type is recorded **once** (the first occurrence). After a `trak` is walked, if no `esds` has
   been recorded, the entries back to and including that `trak` are popped. So the first AAC track
   wins, and later traks are skipped because `trak` is already present. A 64-bit size (size field 1)
   is honoured.
2. `esds` and `mdat` must both be present, **anywhere** in the list (mdat-first files are fine; 11/12
   collection m4a are mdat-first). Otherwise analyze fails ("Atom取得失敗").
3. `getConfig` → the AudioSpecificConfig (esds DecoderSpecificInfo). Empty → fail.
4. `getFormat` @0x10284086c:
   * sample rate (+0x68) = **low 16 bits** of the mdhd timescale (v0: payload+0x0e, v1: +0x16),
     so rates ≥ 65536 would wrap (not handled, [A] irrelevant). If that is 0, the `mp4a` rate integer
     part (payload+0x18) is used. `getFileSampleRate()` (+0xd0) = this value, never doubled.
   * channels (+0x6c) = mp4a payload+0x10, bits (+0x6e) = mp4a payload+0x12.
   * if rate ≤ 24000: `readAudioSpecificConfig`, and if extensionSamplingFrequency / samplingFrequency
     == 2 (explicit SBR signalling), rate ×= 2 and the SBR flag is set (stts deltas are shifted
     left by 1).
5. Requires 1 ≤ channels ≤ 2 and samplesize == 16, else fail. Scale (+0x78) = `1/ldexpf(1,15)` for
   both channels; bytes per sample (+0x80) = 2.
6. `getFrameMap(&length, sbr)` @0x102840c90: FrameInfo {offset, pos, dur, size} per sample from
   stts (dur, `<< sbr`), stco/co64 (co64: low 32 bits), stsc, stsz (fixed or per-sample size);
   pos = Σ previous dur; **length (+0x40) = Σ dur.** No edit list, no iTunSMPB, no priming or padding
   removal of any kind. Max dur → +0xc8 (decode buffer size).
   **Extension**: rekordbox reads only these tables. When `stsz` is empty and the file has `moof` boxes
   (fragmented MP4, as TIDAL serves AAC), the Go port builds the same FrameInfo list from `trex`, `tfhd`
   and `trun` (`fragment.go`). TIDAL's HE-AAC has a timescale of 22050, so §7's double speed doesn't
   apply; remuxing with FFmpeg changes the timescale to 44100, which brings it back.
7. `decoderOpen(true)` (vtable +0xb8; the flag +0xce is 1 from the constructor).

## 3. FileReadMp4::decoderOpen(bool) @0x102844c44 [V]

* `AudioFileOpenURL(url, read, 0)` (in `fileOpen`), `kAudioFilePropertyDataFormat` ('dfmt').
* dfmt `mFormatID` must be 'aac ', 'aach', 'aacl', 'aacp' or 'aacs'. dfmt channels replace +0x6c and
  must be 1–2.
* **Halving**: unless the path is a Tidal URL, if `dfmt.mSampleRate * 2 == rate(+0x68)`, the rate,
  the length and every frame's pos/dur are halved (integer `/2`).
* Output ASBD: rate, 'lpcm', flags 0x0c (signed integer, packed, native-endian), bytesPerPacket =
  bytesPerFrame = ch·2, framesPerPacket 1, bits = +0x6e (16). `AudioConverterNew(dfmt, out)`.
* Magic cookie: `AudioFileGetPropertyInfo('mgic')`. If non-empty, the cookie is set as the
  converter's 'dmgc'.
* If `kAudioFilePropertyPacketTableInfo` ('pnfo') can be read: `kAudioConverterPrimeInfo` ('prim') =
  {leading 0, trailing 0}. **The converter's priming trim is switched off**, so encoder delay
  (e.g. Apple's 2112) stays in the stream, as do the padding frames.
* `converterCallback` @0x10284513c: `AudioFileReadPacketData(file, true, &bytes, &desc, packet,
  ioN, buf)` with bytes = ch·2·dur, ioN capped to 0x800/(ch·2), packet cursor (+0x130) += 1 per
  call. The buffer is 0x800 bytes with a single packet description (AAC asks for one packet at a time).
  End of the frame map → returns 1 with an empty buffer.

### HE-AAC [E]

For HE-AAC files AudioFile reports the AAC-LC core in `dfmt` (22050 Hz 'aac ', 1024 frames/packet;
'aach' 44100 only appears in the format list). With an mdhd timescale of 44100 and stts deltas of
2048 (or a timescale of 22050 plus explicit SBR in the ASC), the halving rule fires. **FileReadMp4
decodes only the AAC-LC core at 22050 Hz**: the app's PCM has no content above 11 kHz, and the
length is frames × 1024. HE-AAC v2 (PS) likewise gives the mono core. 10/12 collection m4a are
HE-AAC (96 kbit/s, timescale 44100).

## 4. FileReadMp4::decode(pos, startFrame, reopen) @0x102844fc8 [V]

* reopen → `AudioConverterReset`, packet cursor = startFrame.
* for j from startFrame: `AudioConverterFillComplexBuffer(conv, cb, &n = frame[j].dur (or the dfmt
  framesPerPacket if dur < 2), {1 buffer, mNumberChannels 1, bytes, +0xc0})`. Stop on error or
  n == 0. When j reaches the target frame (+0xa8): +0xa8++, cursor +0xac = (pos − frame[j].pos)·ch,
  fill +0xb0 = bytes/2. No short-buffer dropping (unlike FileReadMp3).
* `AbstractFileReadDec::fileRead` @0x1028313c0 (shared with FileReadMp3, 01 §5): binary search for
  the frame, reopen at `max(idx,5)−5` (5-frame preroll), copy `L = s[ac]·2^-15`, `R = s[ac+ch−1]·2^-15`,
  zeros past the length or before the buffer.
* Net [E]: **app PCM = AudioConverter s16 output of every packet, untrimmed, from packet 0, /32768;
  length = Σ stts.** Sequential reads and reads that start at an arbitrary offset (madmom starts at
  `GetOffsetCalc()`) give identical samples (3 offsets × 2 files).

## 5. PcmReaderTemplate's last sample [E]

The ring-buffer reader thread fills positions [0, len−1) only (`min(0x2800, len−1−pos)` pieces,
05 §2b). `getStreamAt(len−1)` returns whatever the ring buffer slot held: the value changes with the
access pattern (9/−16, 0 or 1 LSB in three runs on the same file). Neither consumer reads it: the
legacy feed stops at len−1 and the ML window ends at or before len−1. The Go readers return the
real decoded sample there; comparisons exclude it.

## 6. Reader-side sample-rate converter [V]+[E]

`ReaderImpl<Float2>::setReader(reader, sr)` @0x102879d30 inserts `rbxfrm::SampleRateConverter`
(0x78 bytes) when `sr != 0 && sr != reader->getSampleRate()`. Inside it are two
`f2dsp::SamplingFunctionSRC<Float2>`: +0x28 converts, +0x70 only sizes the track.

### 6.1 Parameters (`SamplingFunctionSRC::init(in, out)` @0x1028b02a4)

Rates must be in [8000, 200000] and multiples of 50 (`c_src::init_kaiser` @0x1028b0554;
11025 → init fails, unhandled). up = out/50, down = in/50.

| in → out | cutoff | beta |
|---|---|---|
| 44100→48000 | 0.54 | 8 |
| 44100→96000, 44100→88200 | 0.58 | 10 |
| 48000→44100 | 0.52 | 8 |
| 48000→96000 | 0.45 | 10 |
| 96000→44100, 88200→44100 | 0.55 | 6 |
| 96000→48000 | 0.47 | 10 |
| 44100→176400, 44100→192000 | 0.48 | 9 |
| anything else (22050→44100, 32000→48000, …) | 0.45 | 12 |

(The constants are the exact doubles in the code, e.g. 0x3fe147ae147ae148.)

### 6.2 Filter design (`c_src<Float2>::initIdxAndIrForKaiser(cut/max(up,down), beta, 0)` @0x1028b2254)

N = 29·up taps, cached per (in/50, out/50) in a sorted static array. All arithmetic is double:

```
c2pi = fc*6.283185307179586; twofc = fc+fc; d = 1/(N-1); d = d+d; hb = beta*0.5
for k in 0..N-1:  m = k - (N>>1)
   sinc = twofc if m == 0 else sin(c2pi*m) / (m*3.141592653589793)
   x = k*d; t = x + -1.0; u = fma(x, t, -t)        # FNMSUB
   s = sqrt(1.0 - u) * hb
   s1 = s2 = 0; for j in 0..21: r = 1/((j!)*(j!)); s1 = fma(r, pow(s,2j), s1); s2 = fma(r, pow(hb,2j), s2)
   h[k] = (s1*sinc) / s2
phase[p] = (down*p)/up                              (int32), p in 0..up-1
coef[p][j] = (float)((h[up*(j+phase[p]) + up - down*p - 1] * up) * 1.0),  j in 0..28   # Float2, both lanes
```

The normalisation flag is 0 (scale 1). j! is exact in double up to 21!, so the order of the
NEON factorial product does not matter. `sin` and `pow` are Apple libm. The Go port uses correctly
rounded double-double versions of both, and the coefficient tables are **bit-identical to the app's
for 22 rate pairs** (v0 `rdh srctab` dumps; `engines/go/audio/resample` `TestFilter/app` compares
dumps in `$RB_SRC_TABLES`, and `TestFilter/tables` pins 11 of the tables by digest).

### 6.3 Streaming (`convertSpecifyingOutputNum` @0x1028b0800, `convolute_fine` @0x1028b2000)

* State: Float2 history[284] (+0x20); fill w = 28 zeros after reset; phase p; base.
* An output is possible when `phase[p] − base + 29 ≤ w`. It is
  `Σ coef[p][i]·hist[phase[p]−base+i]` in float32 FMLA, taps paired from both ends
  (i, 28−i for i = 0..13, then 14). Then p++; at p == up, p = 0 and base −= down.
* Producing n outputs: emit while possible; then repeatedly push one input (when the history is full
  at w−1 ≥ 283, keep the last 29, w = 29, base += 255) and emit while possible. Returns the number of
  inputs consumed. `calcInputNum` / `calcOutputNum` simulate the same; calcOutputNum, which sizes
  the track, uses a keep-28/+256 compaction variant.
* `SampleRateConverter::Init` @0x10286f5b0: block 0x800, track length = `calcOutputNum(input length)`
  on the second (fresh) instance.
* `fileRead(pos)` @0x10286f8fc with pos ≠ the expected position → `prepareSRCProcessing(pos)`
  @0x10286fbb4: resetConvert, input position = `calcInputNum(pos)` (0 for pos 0), **prime with 30
  input samples** before that (zeros at the start; the start is rounded down to a multiple of
  in/gcd(in,out)), and discard their output (`processSRC` only logs when the converter consumes a
  different count). Then, per ≤2048-output chunk: nIn = calcInputNum(nOut), read nIn reader samples
  (zeros outside [0, len)), convert. The input position always advances by nIn.
* **[E] priming quirk**: when downsampling, the priming conversion consumes fewer inputs than it
  was given (calcOutputNum(30) outputs need only 29 of 30 inputs at 2:1, 25 of 28 at 4:1, 27 of 28
  at 4:3; the app's own `convertSpecifyingOutputNum` returns the same counts in-process). Yet the
  app's output equals the stream in which **all** priming inputs are in the history: one input
  sample (half an output sample at 2:1) later than a literal emulation. The Go port pushes the
  unconsumed priming inputs after the priming call; this is a no-op when upsampling. Bit-exact on
  96k/88.2k→, 176.4k/192k→ (4:1) and 64k→48k (4:3). The mechanism (a second prepare with the
  stale `base`, which `resetConvert` does not clear, is one candidate) is not traced.
* [E] Bit-exact through the full reader: 22050→44100 (10 HE-AAC collection files, LC 22.05k,
  HE v1/v2 synthetic), 24000→48000, 32000→48000 (AAC); MP3 32000→48000 and 22050→44100; FLAC
  64000→48000, 88200→44100, 96000→48000, 176400→44100, 192000→48000 (`TestDecodeVsAppDump`).

## 7. Two readers per analysis: CBeatAnalyzeThread vs madmom [V]+[E]

`CBeatAnalyzeThread::analyze` @0x100150a70 first creates `PcmReaderTemplate(path, sr = 0)` (no SRC).
It reads `getFileSampleRate()`. **If that is 44100 or 48000 it keeps this reader**, otherwise it
reopens at 48000 (multiples of 8000) or 44100. Either way, decodeSR (+0x3930) is that rate. The
legacy BeatAnalyzer_2_0 feed, the key feed and the phrase feed all read this reader.
`madmom::analyze(path, decodeSR, …)` opens its **own** `PcmReaderTemplate(path, decodeSR)`, and that
reader resamples whenever the file reader's rate differs. The ML window length comes from that reader.

For HE-AAC with timescale 44100, `getFileSampleRate()` = 44100 but FileReadMp4 runs at 22050. So:

| consumer | PCM | timeline |
|---|---|---|
| legacy BA2 (GetOffsetCalc, Focus), key, phrase, DB length | the 22050 Hz core samples, treated as 44100 Hz (double speed) | len/44100 (e.g. 277 s for a 555 s track) |
| madmom model window | the core resampled to 44100 (real speed) | 60 s at `offset` (a legacy-domain sample index) |

The final grid follows the legacy timeline (DB `Length` 277 s, last PQTZ beat at 277 s). This
mixture is what the collection's ANLZ files hold: analysing the resampled stream for both paths
gives 0/10, the core at double speed for both gives 0/10, and the split gives 10/10 grids
(v0 `pipeline` `decode` → `leg`, `ml`).

The same rule applies to any reader whose rate differs from `getFileSampleRate()`. For MP3/FLAC
they are equal, so both readers coincide, resampled when the rate is not 44100/48000 (previously
an error in the Go pipeline; now bit-exact, §6.3).

## 8. AudioToolbox determinism (macOS) [E]

AudioToolbox's AAC decoder produces one of two outputs per decoder instance. Each is deterministic;
they differ by 1 LSB on about 0.2% of the samples, starting within the first ~40 frames. A decode
running alone, even under unrelated CPU load (16 busy processes), always gave the first variant, and
so did every run of the app's reader (including 6 concurrent app-reader processes). With roughly 12
concurrent AAC decoding processes, about 1 in 10 decodes gave the second variant: the same in plain
C and in Go, and always consistent within a process. The Go backend runs the packet loop in one C
call with signals blocked, at background QoS, on a locked OS thread. That gave 45/45 exact under a
15-way parallel batch at one point, but later, serially, under unrelated load from other processes
(load average 3–6), 6 of 69 decodes still came out as the second variant (each of those files was
exact on its other runs). **The mitigation is partial: decode on an otherwise idle machine, or
re-run and compare, when exactness matters.** The app's own analyses run in parallel, so
the app may occasionally have produced the second variant too [A].

Re-measured on the M4 Pro (2026-11-30, HE-AAC 110633200, 10 decodes per process): the variant is
fixed per process (all decodes in a process agree, so the choice happens on the process's first
AAC decode or earlier); idle processes gave the first variant every time, on performance or
efficiency cores; with 14 busy-loop processes, 1 of 6 and then 4 of 6 concurrent decoding processes
gave the second. Started with `taskpolicy -b` (background clamp from launch, efficiency cores only)
under the same load, 6 of 6 gave the first variant. Applying the load only while the processes
start, or only while they decode, gave the first variant 6/6 each, so the trigger is not yet
isolated. Setting `kAudioConverterCodecQuality` to max hung under load and was not pursued.
**For exact batch runs of AAC files under load, start the process with `taskpolicy -b`** [E].

## 9. Linux / non-Apple decoders

The app only ever decodes the AAC-LC core (§3), so any substitute must skip SBR and PS.

**FFmpeg (`m4a.FFmpeg`, the Linux default; also usable on macOS).** libavcodec and libavutil are loaded with dlopen (any
soname 58–62; `RB_LIBAVCODEC` / `RB_LIBAVUTIL` override), so there is no build-time dependency and
the LGPL is satisfied. Only stable entry points and struct prefixes are used. It is fed the frame
map's packets and an AudioSpecificConfig rewritten to LC + sync extension 0x2b7 / AOT 5 /
**sbrPresentFlag 0**: FFmpeg then ignores SBR payloads ("SBR signaled to be not-present") and outputs
the core at the same rate, length and timing (no priming trim, first output = packet 0). The float
output becomes int16 with round-half-away-from-zero (0.147% of samples off vs Apple, against 0.159%
with half-even, and ~75% with truncation or floor), saturating, then /32768.

Measured against AudioToolbox at the core rate (interleaved samples):

| file | Linux x86_64 FFmpeg 8.0.1 | macOS FFmpeg 8.1.2 |
|---|---|---|
| LC 320k (Flat Beat) | 0.072% ±1 LSB | 0.074% |
| HE-AAC core (Good as Gold) | 0.109% | 0.110% |
| LC 256k (Silver Machine) | 0.045% | 0.046% |
| LC 48 kHz synthetic | 0.086% | 0.087% |
| mono synthetic | 0.043% | 0.044% |
| HE-AAC v2 core synthetic | 0.084% | 0.083% |

The maximum error is always 1 LSB and the length is always identical. The two FFmpeg builds also
differ from each other (SIMD). `aac_fixed` (FFmpeg's fixed-point decoder) is far off (75% of
samples).

End to end on the 12 collection tracks, against the app's ANLZ/DB: **grids 12/12, keys 12/12, PSSI
12/12**, both on Linux (nuc, Ubuntu x86_64) and with FFmpeg on macOS. Against the AudioToolbox
pipeline on 11 synthetic + 25 random on-disk m4a: grids 36/36, keys 34/36, PSSI 36/36. The two key
flips (Gm/Am) are both 22050 Hz synthetic files (LC 22.05k, HE v2), so the key is the most sensitive
output to 1-LSB noise. Grids and phrases held in every case.

Not evaluated: faad2 (GPL-2), fdk-aac (Fraunhofer licence, not in Debian main) — neither was
installed, and the shared test host was not modified. fdk-aac is fixed-point and would likely land
near `aac_fixed`. faad2 is float and plausibly similar to FFmpeg; it is not expected to be bit-exact
either, since every decoder has its own IMDCT arithmetic. **No non-Apple decoder can be bit-exact**
short of reimplementing Apple's decoder arithmetic, which is not public.

## 9a. Code map

| Go | app |
|---|---|
| `m4a.Parse` | `FileReadMp4::analyze(bool)` @0x1028446e8 up to `decoderOpen` |
| `atomMap`, `atomTable` | `getAtomMap` @0x10283fc08, `s_atomTable` @0x1038e5648 |
| `frameMap` | `getFrameMap(int*, bool)` @0x102840c90 |
| `parseASC` | `readAudioSpecificConfig` (fields `getFormat` uses) |
| `DecodeFile`, `reader.decode` | `decoderOpen` halving rule, `FileReadMp4::decode` @0x102844fc8 |
| `reader.fileRead` | `AbstractFileReadDec::fileRead` @0x1028313c0 |
| `AudioToolbox` (darwin, cgo) | `decoderOpen(true)` @0x102844c44, `converterCallback` @0x10284513c |
| `resample.NewFilter`, `params` | `c_src::init_kaiser` @0x1028b0554, `initIdxAndIrForKaiser` @0x1028b2254, `SamplingFunctionSRC::init` @0x1028b02a4 |
| `Converter.ConvertOut`, `conv` | `convertSpecifyingOutputNum` @0x1028b0800, `convolute_fine` @0x1028b2000 |
| `Converter.CalcInputNum`, `CalcOutputNum`, `Reset` | @0x1028b0ae0, @0x1028b0eb8, `resetConvert` @0x1028b0774 |
| `resample.Track` | `SampleRateConverter::Init` @0x10286f5b0, `prepareSRCProcessing` @0x10286fbb4, `fileRead` @0x10286f8fc |
| `resample.DecodeRate` | `CBeatAnalyzeThread::analyze`'s decode-rate choice (§7) |

The reader structs name their fields after object offsets: `a4` = next expected read position
(+0xa4), `a8` = target frame, `ac`/`b0` = cursor and fill of the current decoded buffer in int16
units.

The resampler's filter design calls Apple libm `sin()` and `pow()`; for every argument the design
uses, Apple's results are the correctly rounded ones, so the Go port evaluates both correctly
rounded in double-double arithmetic (`dd.go`) instead of embedding tables.

## 10. Verification summary

| check | result |
|---|---|
| PCM vs the app reader, 12 collection m4a (2 LC, 10 HE-AAC + SRC) | 12/12 bit-exact |
| PCM, synthetic afconvert (LC 22.05/32/44.1/48 kHz, mono, VBR, .mp4, HE v1 44.1/48, HE v2) | 11/11 |
| PCM, 29 sampled on-disk m4a (moov/mdat-first, 2-entry stts, timescale 22050) | 29/29 |
| SRC coefficient tables, 22 rate pairs | 22/22 |
| MP3/FLAC at 22.05k/32k/64k/88.2k/96k/176.4k/192k through the SRC, vs the app reader | 7/7 bit-exact |
| this repository vs v0, PCM sha256 per track (raw and resampled): 35 m4a (10 synthetic, 25 on disk), 41 MP3 and FLAC (16 Wired, 5 collection FLAC, 20 more from disk), 8 at 22.05–192 kHz through the converter | identical |
| grids / keys / PSSI vs ANLZ+DB, 12 collection (AudioToolbox) | 12/12, 12/12, 12/12 (4 grids under 48–95) |
| same with FFmpeg, macOS and Linux | 12/12, 12/12, 12/12 |
| FFmpeg vs AudioToolbox pipeline, 11 synthetic + 25 random on-disk m4a | grids 36/36, keys 34/36, PSSI 36/36 |
| ALAC integers vs FFmpeg: 14 FFmpeg-encoded (16/24-bit, mono/stereo, silence, noise, sweep, verbatim, shorter than a frame), 9 afconvert-encoded (16/20/24/32-bit), 3 iTunes library tracks | 26/26 identical |

## 11. Open questions

1. `.aac` ADTS (`FileReadAac`, JUCE CoreAudioFormat): not implemented. ALAC (`FileReadAlac`):
   decoded, but its reader (length, channel handling, behavior on a bad packet) is not traced.
2. AOT 5/29 (hierarchical-signalled) HE-AAC: the dfmt Apple reports for those was not checked. The
   FFmpeg path assumes the core rate.
3. Rates the SRC cannot initialise (not multiples of 50, e.g. 11025 / 22050 m4a timescale 11025):
   the app's behaviour is untraced. `resample.NewFilter` returns an error.
4. `mdhd` timescales ≥ 65536 wrap in getFormat (low 16 bits). Not reproduced, not tested.
5. The AudioToolbox variant (§8): mechanism unknown.
