# 01 — Architettura

## Obiettivi

- **Affidabilità in scena prima di tutto**: nessun click, nessun buco audio, nessun blocco dell'interfaccia mentre l'audio suona. Un errore su una cue (file mancante, file corrotto) non deve mai fermare le altre.
- **Avvio istantaneo**: una cue deve iniziare a suonare entro una latenza percepita minima (obiettivo < 20 ms dal comando all'uscita).
- **Installazione semplice**: un pacchetto per sistema operativo, senza dipendenze da installare a parte. Per l'audio basta il binario; per immagini e video il pacchetto include libVLC (su Linux si usa quella di sistema). Vedi [08](08-video.md#note-tecniche-e-rischi).
- **Show portabile**: copiando la cartella dello show (file `.cueshow` + media) su un altro computer, tutto funziona.
- **L'audio comanda**: anche nelle cue video il riferimento temporale è il motore audio; il video si sincronizza su di lui.

## Stack

| Area              | Scelta                                               | Note                                                                                          |
| ----------------- | ---------------------------------------------------- | --------------------------------------------------------------------------------------------- |
| Linguaggio        | Go (ultima stabile, ≥ 1.24)                          |                                                                                               |
| UI                | Fyne v2 (≥ 2.6)                                      | Gli aggiornamenti della UI da goroutine passano da `fyne.Do`                                   |
| Uscita audio      | `github.com/gen2brain/malgo` (miniaudio)             | CoreAudio / WASAPI / ALSA-PulseAudio-PipeWire; enumerazione e scelta dei dispositivi           |
| Decodifica        | decoder di `github.com/gopxl/beep/v2`                | `wav`, `mp3` (go-mp3), `flac` (mewkiz/flac), `vorbis` (jfreymuth/oggvorbis); tutti con seek    |
| Ricampionamento   | `beep.Resample` (qualità alta) o resampler proprio   | Per portare ogni file alla frequenza del dispositivo                                          |
| Mixer, fade, DSP  | **codice proprio** (`internal/engine`, `internal/dsp`) | Il mixer di beep non basta: servono voci indipendenti, rampe precise al frame e meter        |
| Loudness          | codice proprio (`internal/loudness`)                 | ITU-R BS.1770-4, verificato con i segnali di test EBU Tech 3341                               |
| Video e immagini  | **libVLC 3.0.x**, caricata **a runtime** con `github.com/ebitengine/purego` | Binding minimali propri (`internal/video/vlc`). Se libVLC manca, le funzioni video sono disattivate. Dalla milestone M8 |
| Finestre native   | codice proprio per OS (`internal/winctl`)            | Schermi, posizione, bordi, tutto schermo: Fyne non li espone                                  |
| MIDI              | `gitlab.com/gomidi/midi/v2` + `rtmididrv` (cgo)      | Solo ingresso, dalla M11 (vedi [10](10-controllo-esterno.md))                                 |
| OSC               | codice proprio (`internal/control/osc`)              | Server UDP, OSC 1.0, dalla M11                                                                |
| File di show      | JSON (`encoding/json`)                               | Leggibile, versionato con campo `version`                                                     |
| Impostazioni app  | `fyne.Preferences`                                   | Dispositivo audio, buffer, file recenti, tema                                                 |
| Test              | `go test`, `testify` facoltativo                     | Il motore si testa con rendering offline (senza dispositivo)                                  |
| Lint              | `golangci-lint`                                      |                                                                                               |
| Pacchetti         | `fyne package` (`scripts/package.sh`)                | `.app` universale per macOS (firma ad-hoc), `.exe` per Windows, tarball e AppImage per Linux. Ogni sistema si costruisce sul proprio runner di GitHub Actions (`release.yml`, su tag `vX.Y.Z`) |

## Struttura del repository

```
cue-blaster/
├── specs/                    # queste specifiche
├── docs/                     # guide utente, una cartella per lingua (it/, en/)
├── cmd/
│   └── cueblaster/           # main: avvio app, wiring dei moduli
├── internal/
│   ├── show/                 # modello dati (Show, Collection, Cue), load/save, migrazioni del formato
│   ├── decode/               # apertura file, rilevamento formato, decoder → stream PCM float32
│   ├── engine/               # dispositivo, mixer, voci, comandi, meter, render offline per i test
│   ├── dsp/                  # blocchi DSP puri: rampe/curve di fade, compressore, limiter, conversioni dB
│   ├── loudness/             # misura BS.1770 (integrated, true peak), cache delle analisi
│   ├── waveform/             # riepilogo della forma d'onda (min/max per blocco) e sua codifica
│   ├── media/                # cache dei media: audio estratto dai video, miniature; chiavi e pulizia LRU
│   ├── video/                # player libVLC per finestra, fade al nero, sincronizzazione col clock audio
│   ├── winctl/               # codice nativo per OS: elenco schermi, geometria, bordi, tutto schermo
│   ├── core/                 # nucleo a comandi: definizione di comandi, modifiche ed eventi (serializzabili),
│   │                         #   esecuzione in ordine, versione dello show, annulla/ripeti
│   ├── control/              # MIDI e OSC in ingresso (M11): dispositivi, decodifica, instradamento verso il nucleo
│   ├── remote/               # (v2) server e client di rete: mDNS, abbinamento, WebSocket, file, streaming audio
│   ├── web/                  # (M11h) server HTTPS, PIN e sessioni, WebSocket e pagina statica (HTML, CSS, jQuery) con go:embed
│   ├── player/               # logica di show control: playhead, GO, concatenazione, panico
│   │                         #   traduce le azioni dell'utente in comandi al motore audio e al video
│   └── ui/                   # finestre, pannelli, widget custom (meter, waveform, timeline),
│                             #   finestre di uscita e pannello "Uscite video"
├── assets/                   # sorgenti grafiche (icon.svg)
├── tools/mkicon/             # genera cmd/cueblaster/Icon.png da assets/icon.svg
├── scripts/package.sh        # pacchetto per il sistema corrente (make package, release.yml)
├── testdata/                 # file audio brevi per i test
├── Makefile
└── go.mod
```

Regole di dipendenza: `ui → core → player → engine → dsp`; `remote → core`; `control → core`; `player → show`; `player → video → winctl`; `engine → decode`; `loudness → decode, dsp`; `core → waveform → decode`; `media → video` (estrazione). Il motore audio non conosce il modello dello show, la UI né il video; riceve solo parametri numerici ed espone il clock delle voci.

Il player parla con motore audio e video attraverso **interfacce**: così il player si testa con implementazioni finte, e l'app funziona anche senza libVLC (funzioni video disattivate).

### Nucleo a comandi

L'interfaccia **non chiama mai** direttamente player, motore o modello. Ogni azione dell'utente diventa:

- un **comando** (GO, avvia/ferma cue, panico, volume master, apri finestra video…), oppure
- una **modifica** del modello a livello di campo (aggiungi cue, cambia `fade_out` della cue X, riordina…), la stessa unità usata da annulla/ripeti,

entrambi struct Go serializzabili in JSON, inviati al **nucleo** (`internal/core`). Il nucleo li esegue uno alla volta, in ordine, su una sua goroutine, incrementa la **versione dello show** e pubblica **eventi** a cui la UI si iscrive. La UI si aggiorna solo dagli eventi e dallo snapshot dello stato live.

Così in v2 la rete ([09](09-rete.md)) è soltanto un'altra sorgente di comandi e un altro ascoltatore di eventi: sullo slave la stessa UI parla con un nucleo remoto che ha la stessa interfaccia.

## Componenti e flussi

```
┌───────────────┐ azioni utente  ┌───────────────┐  comandi (canale)   ┌────────────────────────┐
│      UI       │ ─────────────▶ │    player     │ ──────────────────▶ │        engine          │
│    (Fyne)     │ ◀───────────── │ (show control)│ ◀────────────────── │  mixer + voci + DSP    │
└───────────────┘  stato/eventi  └───────────────┘  eventi (voce finita, │                        │
        ▲                                │           errore, posizione)  │  callback di miniaudio │
        │ snapshot meter (30 Hz)         ▼                               └───────────┬────────────┘
        └────────────────────────── show (modello) ◀── load/save JSON                │ PCM
                                                                         ┌───────────▼────────────┐
                                                     goroutine di lettura│ decode: file → buffer  │
                                                                         └────────────────────────┘
        player ── comandi (avvia, fade al nero, seek, velocità) ──▶ video (libVLC) ──▶ finestre di uscita
               ◀── posizione del video ───────────────────────────            (handle nativo Fyne)
```

### Thread e concorrenza

- **Thread audio** (callback di miniaudio): chiama il mixer per riempire un blocco di frame. Regole ferree: niente allocazioni, niente lock bloccanti, niente I/O, niente log. Legge i comandi da un canale con `select` non bloccante all'inizio di ogni blocco. Su macOS e Linux, alla prima chiamata, il callback blocca sul proprio thread il segnale **SIGURG**, che il runtime Go usa per la prelazione asincrona delle goroutine. Se il segnale colpisce il thread di I/O del driver mentre attende il ciclo successivo, CoreAudio perde la sincronia e scarta l'audio per decine o centinaia di millisecondi (scatti), anche se il callback è puntuale e i campioni sono corretti. Il callback resta prelazionabile nei punti sicuri, e dura pochi microsecondi.
- **Goroutine di lettura** (una per voce attiva): decodifica dal disco e riempie un ring buffer della voce, restando avanti di almeno 2 s. Il thread audio legge solo dal ring buffer.
- **Goroutine del player**: riceve gli eventi del motore (fine voce, errore, raggiunto il punto di concatenazione) e prende le decisioni di show control.
- **UI**: un ticker a ~30 Hz legge uno snapshot atomico di posizioni e meter pubblicato dal motore e aggiorna i widget con `fyne.Do`.
- **Video**: libVLC ha i suoi thread di decodifica e disegno. Le chiamate di libVLC che possono bloccare (apertura dei media, stop) non si fanno mai dal thread della UI né dal thread audio, ma da una goroutine dedicata per finestra. Una goroutine di sincronizzazione confronta ogni 500 ms le posizioni di audio e video.

### Avvio rapido delle cue

Quando una collezione viene aperta, per ogni cue si **pre-decodificano i primi secondi** (default 3 s a partire dal punto di inizio) in memoria. Al GO la voce parte subito da questo buffer mentre la goroutine di lettura apre il file e prosegue. La memoria per cue è piccola (3 s stereo float32 a 48 kHz ≈ 1,1 MB).

## Requisiti non funzionali

- Latenza comando → uscita ≈ 25 ms con il buffer di default (**1024 frame** a 48 kHz ≈ 21 ms, più la latenza del driver). Buffer configurabile da **Audio → Buffer** (128–2048): con schede audio dedicate si può scendere a 256 (≈ 5 ms).
  - Nota M0–M5 (macOS, Mac mini M4): gli scatti con 256 e 512 frame, che sembravano legati alla prima riproduzione, erano causati dai segnali di prelazione del runtime Go sul thread audio (vedi *Thread audio* sopra), più probabili quanto più codice Go gira nel callback e quanto più breve è il periodo. Il callback non registrava ritardi: il difetto si vede solo catturando l'audio a valle con `audioprobe -tap`. Il default resta 1024 per margine.
- Almeno **32 voci simultanee** senza underrun su un portatile di fascia media.
- Underrun del dispositivo contati e mostrati nella barra di stato.
- La UI resta reattiva durante analisi loudness e caricamenti: queste attività girano in background con avanzamento.
- Nessun dato perso: salvataggio automatico di recupero ogni 60 s, solo se ci sono modifiche non salvate.
  - Il file sta accanto allo show (`.cueshow.autosave`). Per lo show senza titolo sta nella cartella dati dell'app (`untitled.cueshow.autosave`).
  - Si cancella salvando, scartando le modifiche (nuovo show, apertura di un altro) e alla chiusura normale. Se esiste ancora ed è più recente dello show, l'app si era chiusa male.
  - In quel caso viene proposto all'apertura dello show, o all'avvio per lo show senza titolo. Ripristinandolo, lo show resta da salvare; scartandolo, il file viene cancellato.
- Log strutturati (`log/slog`) su file nella cartella di configurazione dell'utente.
- Video: 1080p a 60 fps su un portatile di fascia media con decodifica hardware; scarto audio/video entro ±40 ms a regime.
