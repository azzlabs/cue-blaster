# 03 — Audio engine

The engine (`internal/engine`) receives numeric commands and produces audio. It knows nothing about shows, collections or the UI.

## Device

- At startup the device specified in the show (or the default) is opened with miniaudio, format **float32**, **stereo**, the device's native sample rate (typically 44.1 or 48 kHz).
- The mixer always runs at the device rate: files with a different rate are resampled in the reader goroutine, not in the audio thread.
- Device enumeration for the **Audio → Output device** menu. Hot device switching: active voices stop with a short fade, the device is reopened. Discouraged during a show (warning).
- If the device disappears (USB interface unplugged) the engine emits an event, the UI shows a red banner and offers to switch to the default.
- **Stereo** output. Mono files → duplicated on L/R (−3 dB, constant-power pan law). Files with more than 2 channels → standard downmix (⏭ Phase 2: multichannel outputs).

## Outputs

The engine is organized by **outputs**: each has its own device, its own bus, its own **master volume** and its own limiter.

- **main** — main output to the PA (the room). Always present.
- **preview** — headphone preview (M10). Optional: a second device, with its own multi-voice engine, its own master volume and its own limiter. It must be a **different** device from the main one (outputs are stereo: the same device would give the same channels); if they match, the preview does not turn on and a warning appears.
  - It plays the test listens ("Listen to start/end") and the cues started in phones (see [04](04-cues-and-playback.md#start-in-phones)), plus, if enabled, the **room copy** (below).
  - If the preview device disappears, the preview turns off with a warning; the main output is unaffected. Preparations (clips) are per engine: a cue started in phones is prepared on the spot (a few tens of ms of wait).

Each voice is assigned to an output on creation. With several devices open, each has its own callback and its own mixer; voices do not move between devices (different clocks).

The master volume changes with a 50 ms ramp; a master volume at −∞ silences the output but does **not** stop the voices.

### Room in phones

With **Room in phones** enabled, the preview also receives the room mix, read from the main output's [tap](#bus-taps) (after master volume and limiter: you hear what the PA hears) and summed with the preview voices before its master volume.

- The two devices have different clocks: the copy goes through a ring buffer with a fill target (≈ 40 ms) and adaptive resampling that corrects the drift (ratio within ±0.5 %, adjusted on the average fill). If the buffer underflows or overflows (stalled device, buffer change) it restarts from the target with a short fade, without clicks.
- The copy's latency (≈ 40 ms plus both devices' buffers) is acceptable for a monitor; it is not needed for alignment with the preview voices.
- Turning the copy off stops nothing: the tap simply stops being read.

## Voice clock

To sync videos (see [08](08-video.md#synchronization)) the engine publishes, for each voice, the **audible position**: frames read from the file minus the device output latency (reported by miniaudio), together with the system time it refers to. This way readers can estimate the current position without querying the audio thread.

> M1 status: the position of the frames consumed by the mixer is published (`VoiceStatus.Position`); the correction for device latency and the reference time come with video (M8), the only feature that needs that precision.

Image cues without audio also have a voice, a **silent** one: it reads no file, it just advances. This way duration, fades, chaining and end of cue are all handled by the engine, in the same way.

## Mixer

For every block requested by the driver:

1. read queued commands (non-blocking);
2. for each active voice: read frames from its ring buffer → apply gain and fade ramp → cue compressor (if any) → sum onto the output bus;
3. output bus: master volume → limiter (if enabled) → final clip at ±1. The limiter always delays the audio by its lookahead (1.5 ms), even when off, so turning it on or off does not shift the sound in time; the delay must be counted in the audible position;
4. update meters (peak and RMS) per voice and master in atomic structures;
5. emit events (voice ended, voice reached the chaining point or the automatic fade-out point).

All mixing buffers are preallocated for the maximum number of voices (default 64).

### Commands

| Command                                  | Effect                                                                                           |
| ---------------------------------------- | ------------------------------------------------------------------------------------------------ |
| `Start(voiceID, source, params)`         | Creates a voice. `params`: gain, start/end in frames, fade-in, curve, loop, compressor, notification marks |
| `Stop(voiceID, fade)`                    | Starts the fade-out and removes the voice at the end                                             |
| `Cut(voiceID)`                           | 5 ms anti-click ramp and removal                                                                 |
| `Pause(voiceID, fade)` / `Resume(voiceID, fade)` | Pause with a micro-fade (default 20 ms)                                                  |
| `SetGain(voiceID, db, ramp)`             | Live volume change, with a ramp (default 50 ms) to avoid zipper noise                            |
| `SetCompressor(voiceID, params)`         | Live compressor parameters; `nil` = off (the ongoing reduction releases without jumps)           |
| `Seek(voiceID, seconds)`                 | Jump with a micro-fade                                                                           |
| `SetMaster(output, db, ramp)`            | Master volume of an output                                                                       |
| `StopAll(fade)` / `CutAll()`             | On all outputs                                                                                   |

Voice IDs are generated by the player. Commands to voices that have already ended are ignored.

### Events

`VoiceStarted`, `VoiceReachedMark(voiceID, mark)` (e.g. chaining point), `VoiceEnded(voiceID, reason)` with `reason` ∈ {`end`, `stopped`, `cut`, `error`}, `DeviceLost`, `Underrun(count)`.

## Voices and disk reading

- Each voice has a float32 **ring buffer** (default 4 s) filled by a reader goroutine: decode → channel conversion → resampling → write.
- The voice starts from the cue's **pre-roll buffer** (first seconds already decoded, see [01](01-architecture.md#fast-cue-start)); the goroutine opens the file, seeks to `start + preroll` and continues.
- If the ring buffer runs dry (slow disk) the voice produces silence and counts a "voice buffer underrun"; it does not block the mixer.
- **Loop**: the reader goroutine, on reaching `end`, seeks to `start` and continues; a click-free junction is the user's responsibility (well-chosen points). ⏭ Phase 2: loop crossfade.

## Fades

### Fade curves

The fade gain `g(t)`, with `t` normalized in [0, 1]:

| Curve         | Fade-in                    | Use                                                   |
| ------------- | -------------------------- | ----------------------------------------------------- |
| `linear`      | `t`                        | Technical, not very natural to the ear                |
| `equal_power` | `sin(t · π/2)`             | **Default**: crossfade without a volume dip           |
| `exponential` | linear in dB: from −60 dB to 0 dB | Long fade-outs that "vanish" naturally         |

The fade-out is the mirrored curve. Gain is computed **per frame** (not per block).

### Rules

- The fade is a position `x` ∈ [0, 1] on the curve that moves at constant speed (`1/duration` per frame). A stop during a fade-in starts from the current gain (no jump): from halfway through the fade-in, a stop with a 2 s fade reaches zero in 1 s.
- A stop during a fade-out already in progress: the fade that ends first wins.
- A hard stop interrupts any fade with the 5 ms ramp.
- Automatic fade-out at the end of the cue (`fade_out_at_end`): the engine starts it when `fade_out` seconds remain before `end`. If the cue is shorter than `fade_in + fade_out`, the two fades are scaled proportionally. The voice ends with reason **natural end**, not stop: chaining fires (see [04](04-cues-and-playback.md#chaining)).
- Seek: the new stream is opened and filled (up to 200 ms of audio, at most 300 ms of wait) **before** the swap, which happens with a 5 ms micro-ramp out and 5 ms in.
- The mixer reads in sub-blocks: during a pause or seek micro-ramp it reads only up to the end of the ramp, so no sample is lost and playback resumes exactly where it stopped.

## Meters

- Per voice and per master: **peak** with decay (≈ 20 dB/s) and a clip indicator held for 2 s.
- Per voice also the compressor's gain reduction, and per output the limiter's (maximum since the last read, in dB).
- Published as an atomic snapshot, read by the UI at ~30 Hz.

## Bus taps

Each output exposes a **tap** from which the final mix (after master volume and limiter) can be read without disturbing the audio thread: the mixer copies the block into a lock-free ring buffer, and the reader (network streaming in v2, possible recordings) drains it from its own thread. If the reader is slow, old blocks are discarded: the audio thread never waits.

The preview bus can also exist **without a device** (virtual bus): in that case the mixer computes it only if someone is reading from its tap. A virtual bus has no clock of its own: it is computed by the main output's callback.

## Offline render

The engine exposes `Render(frames int) []float32` without a device: it is the basis of all tests (fade on the right frame, voice summing, stop/hard stop, chaining) and will also serve the analysis.
