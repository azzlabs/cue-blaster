# Cue Blaster

Riproduttore musicale e cue launcher desktop per spettacoli ed eventi, scritto in Go con interfaccia Fyne.

- Collezioni di tracce (come playlist) raccolte in un file di show.
- Più tracce in riproduzione contemporaneamente, ciascuna con volume, fade-in/fade-out, punti di inizio/fine e concatenazione opzionale.
- Pulsante GO per il lancio in sequenza, stop / stop secco / panico.
- Compressore per traccia e livellamento automatico del loudness.
- Immagini e video come cue, su finestre di uscita separate (senza bordi / tutto schermo).
- Impostazioni dell'app: default delle nuove cue e dei nuovi show, tema e scala, scorciatoie da tastiera rimappabili.
- (v2) Controllo in rete: un'istanza slave pilota il master, streaming audio, interfaccia web.

Piattaforme: macOS, Windows, Linux. Formati audio: WAV, MP3, FLAC, OGG Vorbis; immagini e video tramite libVLC 3 (inclusa nei pacchetti macOS e Windows).

Le guide per l'uso sono in [docs/it/](docs/it/README.md) (in inglese in [docs/en/](docs/en/README.md)), le specifiche in [specs/](specs/README.md).

## Sviluppo

La guida completa, passo per passo per macOS, Windows e Linux, è in [docs/it/compilazione.md](docs/it/compilazione.md).

Requisiti: Go (la versione indicata in `go.mod`, oggi 1.27.5), toolchain C (cgo, richiesta da Fyne e miniaudio).

- macOS: Xcode Command Line Tools
- Linux: `gcc`, `libgl1-mesa-dev`, `xorg-dev`, `libasound2-dev`
- Windows: MSYS2 / MinGW-w64

```sh
make run                          # avvia l'app
make test                         # test
make lint                         # golangci-lint (o go vet)
make spike-video FILE=video.mov   # prototipo video di M0 (richiede VLC 3 installato)
make package                      # pacchetto per il sistema corrente in dist/ (richiede `fyne`)
make icon                         # rigenera l'icona da assets/icon.svg
```

Il comando `fyne` si installa con `go install fyne.io/tools/cmd/fyne@v1.7.5` (la stessa versione usata dal CI). I pacchetti per tutti i sistemi si costruiscono su GitHub Actions: un tag `vX.Y.Z` crea la release con i pacchetti allegati. La versione (`major.minor.patch`) viene dal file `VERSION` più il numero di commit successivi: vedi [docs/it/compilazione.md](docs/it/compilazione.md#versione).

libVLC si carica a runtime (niente header né librerie per compilare): durante lo sviluppo viene cercata nell'installazione di VLC (`/Applications/VLC.app`, `C:\Program Files\VideoLAN\VLC`, `libvlc.so.5`) o nella cartella indicata da `CUEBLASTER_LIBVLC`. I pacchetti la includono con i soli plugin elencati in `scripts/vlc-plugins.txt`: `make package` la prende da `VLC_DIR` (scaricabile con `scripts/fetch-vlc.sh <cartella>`, versione e checksum fissati) o da `/Applications/VLC.app`.
