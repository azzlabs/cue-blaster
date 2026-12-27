# Compilazione

Come compilare Cue Blaster dai sorgenti e costruire i pacchetti su macOS, Windows e Linux. Per installare i pacchetti già pronti vedi [Installazione](installazione.md).

Cue Blaster usa cgo (Fyne per l'interfaccia, miniaudio tramite malgo per l'audio), quindi su ogni sistema servono Go **e** un compilatore C. Si compila sul sistema di destinazione: la compilazione incrociata non è supportata (vedi [Pacchetti per tutti i sistemi](#pacchetti-per-tutti-i-sistemi)).

## Requisiti comuni

- **Go**: la versione indicata in `go.mod`. Con un Go recente già installato non serve aggiornarlo a mano: al primo comando scarica da solo la toolchain richiesta (`GOTOOLCHAIN=auto`, il default).
- **Compilatore C**: diverso per sistema, vedi sotto.
- **`make`** (facoltativo): i comandi `make …` sono scorciatoie per `go build`, `go test` e gli script in `scripts/`.
- **Comando `fyne`**, solo per i pacchetti. Conviene usare la stessa versione del CI:

  ```sh
  go install fyne.io/tools/cmd/fyne@v1.7.5
  ```

  Finisce in `$(go env GOPATH)/bin`: `scripts/package.sh` lo cerca lì anche se la cartella non è nel `PATH`.
- **VLC 3** (facoltativo): serve solo per provare immagini e video. libVLC si carica a runtime, quindi per compilare non servono né header né librerie.

## macOS

1. Installa gli Xcode Command Line Tools (compilatore C, `make`, `git`):

   ```sh
   xcode-select --install
   ```

2. Installa Go (da [go.dev/dl](https://go.dev/dl/) oppure `brew install go`).
3. Per immagini e video installa VLC in `/Applications` (o in `~/Applications`).

Compila e avvia:

```sh
make run      # avvia l'app
make build    # binario in bin/cueblaster
make test
```

**Pacchetto** (`dist/CueBlaster-<versione>-macos.zip`):

```sh
make package
```

`make package` prende libVLC da `/Applications/VLC.app`, che contiene solo l'architettura del VLC installato. Per includere la libVLC universale (Intel e Apple Silicon), come fa il CI:

```sh
VLC_DIR=$(scripts/fetch-vlc.sh /tmp/vlc) make package
```

`fetch-vlc.sh` scarica il DMG di VLC (versione e checksum fissati nello script) e lo monta in `<cartella>/mnt`. Lo script firma l'app in modo ad-hoc (`codesign --sign -`): basta per farla partire, ma all'apertura macOS mostra comunque l'avviso descritto in [Installazione](installazione.md#macos).

## Windows

Su Windows si usa **MSYS2**: fornisce il compilatore MinGW-w64 per cgo e la shell bash per `make` e per gli script in `scripts/`.

1. Installa Go con l'installer di [go.dev/dl](https://go.dev/dl/) (va in `C:\Program Files\Go`).
2. Installa [MSYS2](https://www.msys2.org/) e apri la shell **MSYS2 UCRT64** dal menu Start.
3. Installa compilatore, `make` e 7-Zip (7-Zip serve a `fetch-vlc.sh`):

   ```sh
   pacman -S --needed mingw-w64-ucrt-x86_64-gcc make p7zip git
   ```

4. Rendi visibili Go e i comandi installati con `go install` (puoi aggiungere queste righe a `~/.bashrc`):

   ```sh
   export PATH="/c/Program Files/Go/bin:$PATH"
   export PATH="$(cygpath -u "$(go env GOPATH)")/bin:$PATH"
   ```

5. Verifica che cgo trovi il compilatore:

   ```sh
   go env CC CGO_ENABLED    # gcc  1
   gcc --version
   ```

   Se `CGO_ENABLED` è `0`, esegui `go env -w CGO_ENABLED=1`.

6. Per immagini e video durante lo sviluppo installa VLC 3 a 64 bit (in `C:\Program Files\VideoLAN\VLC`).

Da qui i comandi sono gli stessi di macOS (`make run`, `make build`, `make test`), sempre dalla shell UCRT64. Senza MSYS2 si può compilare anche da PowerShell o dal Prompt dei comandi con `go build ./cmd/cueblaster`, purché un `gcc` MinGW-w64 sia nel `PATH`. Gli script di pacchetto però richiedono bash.

**Pacchetto** (`dist/CueBlaster-<versione>-windows-amd64.zip`, con la cartella `vlc/` accanto all'exe):

```sh
VLC_DIR=$(scripts/fetch-vlc.sh "$TEMP/vlc") make package
```

Senza `VLC_DIR` il pacchetto si crea lo stesso, ma senza video (con un avviso). Lo zip viene creato con PowerShell (`Compress-Archive`), che lo script richiama da solo.

## Linux

Installa Go (dal gestore dei pacchetti, se è abbastanza recente, o da [go.dev/dl](https://go.dev/dl/)) e le librerie di sviluppo per OpenGL, X11, Wayland e ALSA:

```sh
# Debian, Ubuntu (è quello che usa il CI)
sudo apt install gcc make libgl1-mesa-dev xorg-dev libwayland-dev libxkbcommon-dev wayland-protocols libasound2-dev

# Fedora
sudo dnf install gcc make mesa-libGL-devel libXcursor-devel libXrandr-devel \
  libXinerama-devel libXi-devel libXxf86vm-devel wayland-devel libxkbcommon-devel \
  wayland-protocols-devel alsa-lib-devel
```

Per immagini e video serve la libVLC del sistema:

```sh
sudo apt install libvlc5 vlc-plugin-base     # Debian, Ubuntu
```

Poi `make run`, `make build`, `make test` come sugli altri sistemi.

**Pacchetti** (in `dist/`: `CueBlaster-<versione>-linux-<arch>.tar.xz` e `.AppImage`):

```sh
make package
```

Su Linux libVLC non viene inclusa: i pacchetti usano quella del sistema. Per l'AppImage lo script scarica `appimagetool` se non lo trova nel `PATH`, e non serve FUSE sulla macchina di build. L'AppImage contiene i metadati AppStream (`usr/share/metainfo/com.azzlabs.cueblaster.appdata.xml`, con versione e data del commit), che `appimagetool` convalida se trova `appstreamcli` (pacchetto `appstream`).

L'AppImage parte solo su distribuzioni con una glibc uguale o più recente di quella della macchina su cui è stata costruita. Per questo il CI la costruisce su Ubuntu 22.04: se la costruisci su una distribuzione recente, gira solo su sistemi altrettanto recenti.

## Pacchetti per tutti i sistemi

I pacchetti ufficiali si costruiscono su GitHub Actions ([`.github/workflows/release.yml`](../../.github/workflows/release.yml)), una macchina per sistema:

- **tag `vX.Y.Z`**: costruisce i tre pacchetti e li pubblica in una release GitHub. Conviene usare la versione del commit, quella che stampa `make version`:

  ```sh
  v=$(scripts/version.sh) && git tag "v$v" && git push origin "v$v"
  ```

- **avvio manuale** (Actions → Release → Run workflow): costruisce i pacchetti e li lascia come artifact del run, senza release. È il modo più semplice per avere il pacchetto di un sistema che non hai sotto mano.

Ogni pacchetto include `LICENSE` e `THIRD-PARTY-NOTICES.txt`, le licenze delle librerie compilate nell'app. Dopo aver aggiunto, tolto o aggiornato una dipendenza in `go.mod`, rigeneralo con `make notices`: `scripts/package.sh` e la CI si fermano se non è aggiornato.

## Versione

Le versioni sono `major.minor.patch` e si calcolano con [`scripts/version.sh`](../../scripts/version.sh) (`make version` le stampa):

- il file [`VERSION`](../../VERSION) contiene la versione del commit che l'ha modificato per ultimo (per esempio `1.3.0`);
- ogni commit successivo aggiunge 1 alla patch: tre commit dopo, la versione è `1.3.3`;
- il **numero di build** è il numero totale di commit, e cresce sempre, anche quando la patch torna a 0.

La versione dipende solo dal commit, quindi i pacchetti costruiti sui tre sistemi (in locale o in CI) hanno la stessa patch. Serve la storia git completa: in un clone superficiale lo script si ferma (`git fetch --unshallow`).

Minor e major non cambiano da sole: si modifica `VERSION` (per esempio da `1.3.4` a `1.4.0`) nello stesso commit della nuova funzionalità, e da quel commit la patch riparte da 0. Le regole su quando farlo sono in [`CLAUDE.md`](../../CLAUDE.md).

- `make run` e `make build` scrivono nel binario la versione, con `-dirty` se ci sono modifiche non committate (per esempio `1.3.3-dirty`).
- `make package` usa `PKG_VERSION` (`make package PKG_VERSION=1.3.0`) o la variabile `VERSION` se impostate, altrimenti quella calcolata; il numero di build viene da `BUILD_NUMBER` o è quello calcolato.
- `fyne package` riscrive [`cmd/cueblaster/FyneApp.toml`](../../cmd/cueblaster/FyneApp.toml) (incrementa `Build`): `scripts/package.sh` lo rimette com'era, quindi dopo un pacchetto non c'è niente da committare.

## Problemi comuni

| Sintomo | Causa e soluzione |
| --- | --- |
| `cgo: C compiler "gcc" not found` / `build constraints exclude all Go files` in fyne o malgo | Manca il compilatore C, oppure cgo è disattivato. Installalo come indicato sopra e controlla `go env CGO_ENABLED` (deve essere `1`). |
| `fatal error: GL/gl.h` o `X11/Xlib.h: No such file` (Linux) | Mancano le librerie di sviluppo: `libgl1-mesa-dev xorg-dev`. |
| `fyne command not found` (comando fyne non trovato) | `go install fyne.io/tools/cmd/fyne@v1.7.5`. |
| `VLC not found (VLC_DIR), package without video` (VLC non trovata, pacchetto senza video) | Passa `VLC_DIR=$(scripts/fetch-vlc.sh <cartella>)`, oppure su macOS installa VLC in `/Applications`. Con `NO_VLC=1` lo script crea apposta il pacchetto senza video e non mostra l'avviso. |
| `libVLC arm64 only` (o `x86_64`) su macOS | Il VLC installato non è universale: usa `fetch-vlc.sh` come sopra. |
| Fuori da MSYS2 l'exe dice che `libstdc++-6.dll`, `libgcc_s_seh-1.dll` o `libwinpthread-1.dll` non è stato trovato (Windows) | Il runtime di MinGW non è stato collegato staticamente. [`cmd/cueblaster/link_windows.go`](../../cmd/cueblaster/link_windows.go) lo fa con `-static`; `scripts/package.sh` controlla con `objdump` che l'exe importi solo DLL di sistema. Ricompila con il sorgente aggiornato. |
| `git not found: it is needed to compute the version` (git non trovato, Windows) | La shell UCRT64 di MSYS2 non vede Git for Windows. Installa git in MSYS2 (`pacman -S git`) oppure fai ereditare il `PATH` di Windows (`MSYS2_PATH_TYPE=inherit` in `C:\msys64\ucrt64.ini`). |
| `7z: command not found` (Windows) | `pacman -S p7zip`, oppure installa 7-Zip e aggiungilo al `PATH`. |
| Le cue video in sviluppo dicono che libVLC non c'è | VLC 3 non è installato nei percorsi standard: indica la cartella che contiene la libreria con `CUEBLASTER_LIBVLC=<cartella> make run`. |
