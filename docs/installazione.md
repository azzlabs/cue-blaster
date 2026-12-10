# Installazione

I pacchetti si scaricano dalla pagina **Releases** del progetto su GitHub. Non serve installare altro: l'audio è tutto dentro l'app.

| Sistema | File                                   |
| ------- | -------------------------------------- |
| macOS   | `CueBlaster-<versione>-macos.zip`      |
| Windows | `CueBlaster-<versione>-windows-amd64.zip` |
| Linux   | `CueBlaster-<versione>-linux-x86_64.AppImage` oppure `.tar.xz` |

## macOS

1. Apri lo zip: compare **Cue Blaster.app** (funziona sia su Mac Intel sia su Apple Silicon).
2. Trascinala in **Applicazioni**.
3. Al primo avvio macOS la blocca, perché l'app non è firmata con un certificato Apple: chiudi l'avviso, poi vai in **Impostazioni di Sistema → Privacy e sicurezza** e, in fondo, premi **Apri comunque** accanto a "Cue Blaster". Serve solo la prima volta.

In alternativa, da Terminale:

```sh
xattr -dr com.apple.quarantine "/Applications/Cue Blaster.app"
```

## Windows

1. Estrai lo zip in una cartella (ad esempio `C:\Programmi\Cue Blaster` o sul desktop).
2. Avvia **Cue Blaster.exe**.
3. Se compare "Windows ha protetto il PC" (SmartScreen), premi **Ulteriori informazioni → Esegui comunque**. Serve solo la prima volta.

## Linux

**AppImage** (consigliata): un solo file, niente installazione.

```sh
chmod +x CueBlaster-*-linux-x86_64.AppImage
./CueBlaster-*-linux-x86_64.AppImage
```

Le AppImage hanno bisogno di FUSE 2 (`libfuse2` su Debian/Ubuntu). Se manca, si può avviare con `--appimage-extract-and-run`.

**Tarball**: installa l'app nel menu delle applicazioni.

```sh
mkdir cueblaster && tar -xJf CueBlaster-*-linux-x86_64.tar.xz -C cueblaster
cd cueblaster && sudo make install
```

In entrambi i casi servono le librerie grafiche (OpenGL, X11) e un sistema audio (ALSA, PulseAudio o PipeWire), presenti in qualunque desktop.

## Primo avvio: la scheda audio

- **Audio → Dispositivo di uscita**: scegli la scheda collegata all'impianto. "Predefinito di sistema" segue l'uscita scelta nel sistema operativo. La scelta si salva nello show.
- **Audio → Tono di prova**: un tono a −18 dBFS per controllare che il suono arrivi all'impianto.
- **Audio → Buffer**: 512 campioni va bene quasi sempre. Se senti scatti o buchi alza a 1024; scendere a 256 o 128 riduce il ritardo ma chiede più al computer.
- La barra di stato in basso mostra dispositivo, frequenza, buffer e i "ritardi driver": se questo numero cresce mentre suona, il buffer è troppo piccolo.

Se la scheda viene scollegata mentre l'app è aperta, l'audio passa all'uscita predefinita e compare un avviso.

## Aspetto

Il tema è scuro di default, pensato per lavorare al buio. **Vista → Tema chiaro** passa al tema chiaro (utile alla luce del giorno durante la preparazione); la scelta viene ricordata.
