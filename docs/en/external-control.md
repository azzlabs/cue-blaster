# External control: MIDI and OSC

Cue Blaster can be controlled from a MIDI controller (pads, keyboard, surface with faders) or from OSC messages (TouchOSC, Bitfocus Companion, other show-control software). It only receives: it doesn't send anything to the controller.

## MIDI

Connect the controller: Cue Blaster opens it by itself within a few seconds, even with the program already open. In **Settings → External control** you see the inputs found; uncheck those to ignore.

### A cue on a key

Select the cue and, in the inspector, **External control** section:

1. press **Learn**;
2. press the key (or pad, or move the control) on the controller: something like "Note 36 (C1) · ch. 10" appears.

**Remove** deletes the binding. The **If already playing** menu decides what happens if you press the key while the cue is playing:

| Choice | What it does |
| ------ | ------------ |
| **Restart** (default) | Like GO: the cue starts over, the old voice fades out. |
| **Stop** | The key is a switch: the first press starts, the second stops with the fade-out. |
| **Hold** | The cue plays as long as you hold the key; on release it ends with the fade-out. |

Good to know:

- keys work **in all collections**, not only in the open one: handy for jingles and effects always ready;
- a key doesn't move the playhead (like a double click on the cue);
- you can give the same key to several cues: they start together;
- triggers are saved in the show; they stay active in show mode too.

### Global commands

In **Settings → External control → Global MIDI commands** you can bind to a key GO, stop all, panic, stop audio, stop visuals, slideshow forward and back, pause, playhead, collection change, room and phones volume. The room and phones **faders** need a continuous controller (CC): at the bottom it's −∞, at the top +6 dB.

These bindings depend on the controller, not on the show: they apply to all shows. If a key is both a global command and a cue's trigger, the global command wins.

### MIDI cues: sending MIDI

A **MIDI cue** doesn't play or show anything: when it starts it sends a MIDI message. It's used to control other devices or programs from the same GO: recall a scene on the digital mixer, move a control, start a clip in another app.

1. In **Settings → External control → MIDI** choose the **Output for MIDI cues** (a USB interface, the IAC bus on macOS, loopMIDI on Windows). Next to it you see whether it's connected; if you disconnect it, it reopens by itself when it comes back.
2. Add the cue with the **MIDI** button above the list (or **Edit → Add MIDI cue**): it's created after the selected cue.
3. In the inspector's **MIDI** section choose the message: **Note On**, **Note Off**, **Control Change** or **Program Change**, the channel (1–16), the number (note, controller or program, 0–127) and the value (velocity or controller value). The wheel also works on the numbers. **Test** sends the message without starting the cue.

- The cue is instantaneous: it sends the message and ends. With **Start the next one** the cue after it starts right away; to send several messages together use several MIDI cues linked with **Together**.
- For a Note On you can set **Note Off after**: the cue stays in "Now playing" for that time and then closes the note. If you stop it earlier (stop, stop all, panic) the Note Off is sent right away: no note is left hanging.
- Numbers are the protocol's, from 0: if your mixer numbers scenes from 1, scene 5 is Program Change 4.
- In the list, instead of the duration, you see the message (e.g. `PC 5 · ch. 1`).
- If the output isn't there, the cue starts anyway (chained cues go on) and a warning appears: the message wasn't sent.
- Beware of loops: if the output comes back into the inputs (e.g. an IAC bus used in both directions), the message can fire a trigger or a global command.

## OSC

OSC is off until you turn it on in **Settings → External control → OSC**. The tab shows the address to send messages to (for example `192.168.1.20:7720`).

> OSC has no password: anyone on the same network can send commands. Turn it on only on networks you trust, or check **Only from this computer** if the software sending it runs on the same computer.

| Address | What it does |
| ------- | ------------ |
| `/go` | GO on the open collection |
| `/stop`, `/panic` | Stop all, hard stop all |
| `/stop/audio`, `/stop/visual` | Stops only audio cues, or only those with images and videos, each with its fade-out |
| `/slideshow/next`, `/slideshow/prev` | Next / previous image of the last slideshow started (pauses it) |
| `/pause` | Pause / resume all |
| `/playhead/next`, `/playhead/prev` | Moves the playhead |
| `/playhead "3"` | Playhead to cue number 3 |
| `/collection 2` or `/collection "Effects"` | Opens a collection (by position or by name) |
| `/master -6` | Room volume in dB |
| `/preview/master -10`, `/preview/room 1` | Phones volume, room in phones |
| `/cue/3/start` | Starts cue 3 (if it's playing, restarts it) |
| `/cue/3/stop`, `/cue/3/cut`, `/cue/3/pause` | Stop, hard stop, pause |
| `/cue/3/trigger` | Like the cue's MIDI key (with its "If already playing"); for "Hold" send `1` on press and `0` on release |
| `/collection/Effects/cue/1/start` | The same, on another collection (spaces in the name are written `_`) |

## Understanding what arrives

At the bottom of the **External control** tab the **Monitor** lists the last messages received and what they did (or "no match"). In the status bar, bottom right, the **MIDI** and **OSC** labels light up at each message; **OSC** turns red if the port is taken by another program.
