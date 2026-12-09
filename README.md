# Cue Blaster

Riproduttore musicale e cue launcher desktop per spettacoli ed eventi, scritto in Go con interfaccia Fyne.

- Collezioni di tracce (come playlist) raccolte in un file di show.
- Più tracce in riproduzione contemporaneamente, ciascuna con volume, fade-in/fade-out, punti di inizio/fine e concatenazione opzionale.
- Pulsante GO per il lancio in sequenza, stop / stop secco / panico.
- Compressore per traccia e livellamento automatico del loudness.
- Immagini e video come cue, su finestre di uscita separate (senza bordi / tutto schermo).
- (v2) Controllo in rete: un'istanza slave pilota il master, streaming audio, interfaccia web.

Piattaforme: macOS, Windows, Linux. Formati: WAV, MP3, FLAC, OGG Vorbis.

Le specifiche sono in [specs/](specs/README.md).

## Sviluppo

Requisiti: Go ≥ 1.24, toolchain C (cgo, richiesta da Fyne e miniaudio).

- macOS: Xcode Command Line Tools
- Linux: `gcc`, `libgl1-mesa-dev`, `xorg-dev`, `libasound2-dev`
- Windows: MSYS2 / MinGW-w64

```sh
make run                          # avvia l'app
make test                         # test
make lint                         # golangci-lint (o go vet)
make spike-video FILE=video.mov   # prototipo video di M0 (richiede VLC 3 installato)
```

Su macOS la libreria di VLC viene cercata in `/Applications/VLC.app`; si può indicare un'altra cartella con `CUEBLASTER_LIBVLC`.
