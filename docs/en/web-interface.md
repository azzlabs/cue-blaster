# Web interface

From a phone or tablet connected to the same network as the computer you can fire cues and give the main commands, without installing anything: the browser is enough. It's designed for whoever is on stage, backstage or in the audience, away from the control room.

The web only controls: it doesn't change the show.

## Turning it on

1. **Show → Settings… → Network**, check **Turn on the web interface**. Alternatively: **Tools → Start the web interface**.
2. Below it the page address appears (e.g. `https://192.168.1.20:7710/`) together with its **QR code**: point the phone camera at it.
3. The first time the browser warns that the certificate is not verified. That's normal: Cue Blaster created the certificate on your computer. Accept the warning, once per device. If you want to be sure, compare the certificate fingerprint shown by the browser with the one in the Network tab.
4. Enter the **PIN** shown in the Network tab (or in the Tools menu, see below).

The device stays connected for 30 days from the last use, even if you restart the app.

The PIN stays the same at every startup. At first it's a random 6-digit number; you can:

- **type your own** in the PIN field of the Network tab and press Return: 4 to 32 letters or digits, no spaces or symbols. Upper and lower case matter. With a digits-only PIN the phone shows the numeric keypad, otherwise the full keyboard;
- **Regenerate**: a new random 6-digit number.

Changing the PIN, either way, disconnects all devices: do it if the PIN ended up in the wrong hands.

The page uses the app's language (Italian or English).

## From the Tools menu

- **Start the web interface** / **Stop the web interface**: turns the server on or off, like the checkbox in the Network tab.
- When it's on a second item appears with the status, the PIN and the connected devices (e.g. "Web on · PIN 510654 · devices: 2"). A click opens the Network tab, with address and QR code. If the server didn't start, the item says so.

In the status bar, bottom right, **WEB 2** shows how many devices are connected. If the indicator is red, the server didn't start, usually because the port is taken. A click on the indicator opens the Network tab.

## The page

- **At the top**: show name and collection choice. At first the page offers the collection open in the app; then each device remembers its own. The green dot means the page is connected.
- **Cue list**:
  - a tap starts the cue, another one stops it (like a click in the app's list);
  - holding a cue for half a second moves the playhead there, without starting it;
  - active cues show the progress bar and the remaining time;
  - the blue border is the playhead;
  - on slideshows on air ⏮ ⏸ ⏭ appear: forward and back pause it, ⏸ resumes the autoplay.
- **GO** fires the cue at the playhead of the collection shown in the page; its name is under the button. **▲** and **▼** at the sides move the playhead to the previous or next cue; after the last one GO shows "End of list".
- **STOP ALL** stops everything with the panic fade. Tapped twice in a row it becomes a hard stop, if you turned it on in Settings → On stage.
- **⏸** pauses everything, or resumes.
- **Visuals** and **Audio** are the two light blue stops of the app's bar: they stop only cues with images and videos, or only audio ones.
- **HARD STOP** stops everything at once, with no fade. To avoid accidental taps it asks for a second tap within 2 seconds.
- **Master**: room volume, with the slider or ±1 dB. Below, the room meter.

If the connection drops a red strip appears and the buttons lock: the page reconnects by itself. Commands given while disconnected are not executed later, late.

## Options

In the **Network** tab:

- **Port**: 7710 by default. Change it if another program already uses it.
- **The web can change the master volume**: uncheck it to hide the volume in the page.
- **Web interface without encryption (HTTP)**: no browser warning, but the PIN and the commands travel in clear text and anyone on the network can read them. Use it only on networks you trust. In HTTP the default port is 7712.

## If it doesn't connect

- Phone and computer must be on the **same network**. "Guest" Wi-Fi networks often isolate devices from each other.
- The computer's firewall can block the port: the first time you turn it on macOS and Windows ask whether to allow incoming connections to Cue Blaster. Answer yes.
- If the computer changes network or address, Cue Blaster creates a new certificate and the browser shows the warning again.
