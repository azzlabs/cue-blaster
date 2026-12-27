# 06 — Dynamics and leveling

Different tools that combine:

- **leveling** (static) computes **a fixed gain** for each cue, so all tracks have the same perceived loudness;
- the **compressor** (dynamic) reduces the difference between loud and quiet parts **within** a track;
- the **graphic EQ** (M11b) corrects the track's tone.

The order in a voice's chain is: `file → gain (volume + leveling) → fade → EQ → compressor → output bus → output master volume → limiter`.

> Note: with the fade before the compressor, during a fade-out the compressor stops working as the signal drops (natural behavior). Putting the leveling gain before the compressor means the threshold acts on tracks that are already aligned.

## Loudness analysis

- Measurement according to **ITU-R BS.1770-4**: K-weighting filter, 400 ms blocks with 75 % overlap, absolute gate at −70 LUFS and relative gate at −10 LU → **integrated loudness** (LUFS).
- **True peak** (dBTP) with 4× oversampling.
- The analysis runs in the background (one worker per CPU, max 4), reads the file with the same decoder used for playback, at the file's sample rate, and measures only the `start`–`end` range.
- The signal is measured **as the app plays it**: the decoder brings everything to stereo and a mono file goes to L and R at −3 dB, so the loudness of a mono file stays that of the single channel and the true peak is that of the two outputs (3 dB below the file's peak).
- K filter derived from the analog parameters (like libebur128), so it is valid at every sample rate. True peak with a polyphase filter (Kaiser, 16 taps per phase): 4× below 96 kHz, 2× up to 192 kHz, no oversampling above.
- Start: automatic (can be disabled) when cues are added or their file, start or end change; from the **Tools → Analyze loudness** menu (selection, collection, show) and from the inspector's **Analyze** button, which also re-measure cues already measured.
- Result saved in `cue.analysis` with the file size and date: if the file changes the measurement disappears; if the range changes it stays, marked as stale. Like the waveform, it is a cache: it does not mark the show as "modified".
- The implementation is verified with the **EBU Tech 3341** signals (generated in the tests, tests 1–5 at 44.1 / 48 / 96 kHz): tolerance ±0.1 LU. On the test files the values match ffmpeg's `ebur128` filter within 0.1 LU.

## Automatic leveling

**Tools → Level…** on selection, collection or show:

1. analyzes cues without a valid measurement, and applies the leveling when all measurements are ready (silent cues, cues shorter than 400 ms or unreadable ones are left out and listed);
2. for each cue computes `level_gain_db = target − integrated_lufs`;
3. **limits** the gain so that `true_peak + level_gain_db ≤ −1 dBTP`, unless the master limiter is on (in that case the gain is applied in full and the limiter acts as a safety net); the limit is reported;
   - for cues with **compressor or EQ on** the gain is searched on the processed signal (see *Leveling through the compressor*), with no peak limit;
4. maximum applicable gain: +12 dB;
5. the gain is rounded to 0.1 dB; all cues leveled together are a single undo step.

- Leveling **does not touch** `volume_db`: the manual volume remains a relative artistic adjustment ("I want this track 3 dB below the others").
- In the inspector: measured loudness, leveling gain, a button to clear it.
- Leveling can be undone (`Cmd/Ctrl+Z`) like any model edit.

### Target

Default **−16 LUFS**, editable:

- per show, in **Show → Show settings** (`loudness_target_lufs`), from −30 to −8 LUFS;
- as the default for new shows, in the application settings.

The field offers the typical values as shortcuts: −23 (EBU R128 broadcast), −16 (default, live), −14 (streaming). Changing the target does **not** recompute the gains already applied by itself: the UI asks "Re-level the N already leveled cues?".

⏭ Phase 2: leveling by **groups** (e.g. "effects" at −20, "music" at −16) through a per-collection target.

## Per-cue compressor

Feed-forward compressor, stereo linked (the reduction is the same on L and R so as not to shift the image).

| Parameter      | Range           | Default  |
| -------------- | --------------- | -------- |
| `enabled`      | bool            | `true`   |
| `threshold_db` | −60 … 0         | −18      |
| `ratio`        | 1 … 20 (∞ = 20) | 3        |
| `attack_ms`    | 0.1 … 200       | 10       |
| `release_ms`   | 10 … 2000       | 150      |
| `knee_db`      | 0 … 24          | 6        |
| `makeup_db`    | 0 … 24          | 0 (manual) |

- Detection: peak with attack/release envelope in the log domain ("decoupled" detector on the gain reduction), quadratic soft knee.
- **Presets** in the inspector: "Light" (2:1, −12 dB), "Voice/speech" (3:1, −20 dB), "Containment" (6:1, −10 dB, attack 2 ms); all with 150 ms release and 6 dB knee. A preset sets everything except makeup and turns the compressor on; if the values do not match a preset the menu shows "Custom".
- Editable live during playback: makeup changes follow the target in ~20 ms (no clicks while dragging), turning the compressor off lets the ongoing reduction release with its release time.
- A parameter edited on a cue without a compressor creates one with the default values; **Remove** deletes it (undoable).
- Gain reduction meter in the "Now playing" panel.
- No automatic makeup (it does not get along with leveling): when the compressor is turned on for already leveled cues, the inspector offers to re-analyze them with the compressor.
- **Graph** (M11b) below the parameters: static input → output curve (−60…0 dBFS input, makeup included), the 1:1 reference line and a line at the threshold. While the selected cue is playing (in the room or in phones), a dot shows the current level: output = voice peak, input estimated as output − makeup + current reduction.

### Leveling through the compressor

The compressor comes after the leveling gain, so changing the gain also changes how much it compresses: the relationship between gain and output loudness is not linear (the slope is between 1/ratio and 1). For cues with compressor or EQ on, leveling (the EQ enters the same search, before the compressor):

1. starts from the estimate on the raw file (`target − integrated_lufs`);
2. measures the loudness of the **gain → EQ → compressor** signal with the offline render (same decoder, at the file's sample rate);
3. corrects the gain with the secant method, up to 4 measurements or until within ±0.05 LU of the target; maximum +12 dB (reported as a limit);
4. applies the gain together with that of the other cues, in a single undo step. If the cue changes during the search (file, start, end, compressor) it is left out and listed.

The cue volume does not enter the search (as for normal leveling). The measurement saved in `analysis` remains that of the raw file; the loudness measured through the processing, with the gain found, is saved in `processed_loudness` together with a processing key (EQ, compressor, start and end). **Re-analyze with processing** in the inspector (EQ and Compressor sections) redoes this leveling on the selected cues with EQ or compressor on.

- **LUFS** column of the list for cues with active processing: `processed_loudness + volume` if the key matches, otherwise "—" (processing changed after leveling, or cue never leveled with processing). In the inspector the leveling gain is marked "EQ or compressor changed: re-analyze with processing".
- Cues with a compressor leveled before M11b have no `processed_loudness`: they show "—" until re-analyzed.

## Graphic EQ

**10 octave-band** EQ per cue (M11b), before the compressor.

| Field (`cue.eq`) | Values | Default |
| ---------------- | ------ | ------- |
| `enabled`        | bool   | `true` when created |
| `gains_db`       | 10 values, −12 … +12 dB, step 0.5 (rounded to a tenth) | all 0 |

- ISO bands: 31.5 · 63 · 125 · 250 · 500 Hz · 1 · 2 · 4 · 8 · 16 kHz. Peaking filters (Audio EQ Cookbook) with Q = √2 (one octave), in direct form I: they can be changed live without instability. Neighboring bands add up: with all bands at +6 dB the response exceeds +6 dB (normal behavior of a constant-Q graphic EQ). Bands above 0.45 × the sample rate are skipped.
- An EQ that is off or flat is not computed.
- Inspector, **Graphic EQ** section (before the Compressor): **On**, preset menu, response graph (20 Hz – 20 kHz, ±15 dB), 10 vertical sliders with the value above and the frequency below, **Re-analyze with processing**, **Remove**. Moving a slider on a cue without an EQ creates it turned on; with several cues selected a slider changes only its band on all of them (the others stay different, "≠").
- Fixed presets: Flat, Low cut, Voice, Brighter, Warmer.
- Turning the EQ on for already leveled cues offers to re-analyze them, like the compressor.

## Copy and presets

For compressor and EQ, in the **⋯** menu next to the preset menu (M11b):

- **Copy**: copies the compressor (or EQ) of the first selected cue that has one, to the app clipboard (not into the show).
- **Paste on the selected cues**: replaces it entirely on all selected cues (one undo step).
- **Save as show preset…**: asks for a name and saves it in the show (`settings.compressor_presets` / `settings.eq_presets`); a name already in use (case-insensitive) is replaced.
- **Delete the "…" preset**: when the menu shows a show preset.
- Show presets appear in the preset menu after the fixed ones, with a ★; choosing one applies it entirely (makeup included) and turns it on. Saving and deleting presets are undoable edits, locked in show mode.

## Master limiter

One per output (room and preview), after the output's master volume.

- On by default: it protects the PA when several voices add up.
- Limiter with 1.5 ms lookahead, −1 dBFS ceiling, 50 ms release; sample-peak measurement. The gain required by each sample is held at the minimum for the lookahead duration, released and then averaged over the same duration: it drops gradually and reaches the required value when the sample comes out, so no sample exceeds the ceiling.
- Reduction indicator ("LIM") next to the master meter; if it works more than 3 dB for more than 1 s a yellow warning lights up ("LIM: lower the master"), staying on for 2 s.
- Can be turned off from the show settings ("LIM off" next to the meter). When off, the final clip at ±1 remains.
