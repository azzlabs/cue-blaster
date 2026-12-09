# 07 — Roadmap

Milestone in ordine di sviluppo. Ognuna termina con qualcosa di utilizzabile e testato. Un commit "Step Mx - …" per milestone.

## M0 — Fondamenta

- Modulo Go, struttura delle cartelle, `Makefile` (`run`, `test`, `lint`, `package`), `golangci-lint`.
- Finestra Fyne con il layout vuoto (menu, barra laterale, lista, pannello attivi, trasporto, barra di stato), tema scuro.
- Apertura del dispositivo audio con malgo, enumerazione dei dispositivi, tono di prova da menu **Audio → Tono di prova**.
- CI (GitHub Actions) che compila e testa su macOS, Windows e Linux.
- **Prototipo video** (codice usa e getta in `cmd/spike-video`, non nell'app): una finestra Fyne in cui libVLC, caricata a runtime con purego, disegna un video tramite l'handle nativo; doppio click per il tutto schermo; senza bordi; spostamento su un secondo schermo. Va provato su tutti e tre i sistemi. Serve a confermare (o a cambiare) le scelte di [08](08-video.md) prima di costruirci sopra.

## M1 — Motore audio

- Decodifica WAV/MP3/FLAC/OGG, conversione canali, ricampionamento.
- Voci con ring buffer e goroutine di lettura, pre-roll.
- Mixer multi-voce organizzato per uscite (in v1 solo `main`), comandi Start/Stop/Cut/Pause/SetGain/Seek, eventi, volume master per uscita.
- Fade con le tre curve, punti di inizio/fine, loop.
- Meter e snapshot atomico.
- Render offline e test su: somma delle voci, fade al frame, stop durante fade-in, stop secco, loop, fine file.

## M2 — Show e collezioni (primo MVP utilizzabile)

- Modello, salvataggio/caricamento `.cueshow` con scrittura atomica, percorsi relativi, versione del formato.
- Barra delle collezioni (CRUD, riordino), lista delle cue, aggiunta file con dialog e drag & drop.
- Avvio diretto di più cue contemporaneamente, pannello "In riproduzione" con avanzamento e meter.
- Stop, stop secco, stop tutto / stop secco di tutto, interruttore click/`Invio`.
- Volume master della sala nella barra di trasporto, con meter e scorciatoie.
- Stringhe dell'interfaccia tramite file di traduzione (`it.json`).
- File recenti, conferma alla chiusura, gestione dei file mancanti.

## M3 — Proprietà delle cue

- Inspector completo: volume (anche a caldo), fade-in/out e curva, fade a fine cue, loop, note, colore.
- **Taglio rapido**: campi inizio/fine, forma d'onda calcolata in background con marcatori trascinabili, tasti `I`/`O` in ascolto, "Ascolta inizio/fine".
- Modifica multipla, annulla/ripeti, taglia/copia/incolla tra collezioni.
- Pausa/riprendi.

## M4 — GO e concatenazione

- Playhead, pulsante GO, scorciatoie da tastiera complete.
- Concatenazione `after` con sovrapposizione (crossfade), indicatori in lista.
- GO su una cue già attiva = riavvio con fade-out della voce precedente.
- Modalità scena (blocco modifiche).
- Salvataggio di recupero automatico.

## M5 — Loudness e livellamento

- Misura BS.1770-4 (integrato e true peak) con test EBU Tech 3341.
- Analisi in background con avanzamento e cache nel file di show.
- Comando "Livella…" su selezione/collezione/show, target nelle impostazioni.

## M6 — Dinamica

- Compressore per cue con preset e meter di riduzione.
- Limiter master con indicatore e avviso.
- "Rianalizza con compressore".

## M7 — Rifiniture e distribuzione

- Ricollega file mancanti in blocco.
- Tema chiaro, rifiniture grafiche, icone.
- Pacchetti per macOS (`.app`, firma ad-hoc), Windows (`.exe`), Linux (tarball / AppImage).
- Guide in `docs/`: installazione, preparazione di uno show, uso in scena.

## M8 — Immagini, video e finestre di uscita

Ultimo incremento della v1. Dettagli in [08](08-video.md).

- Binding libVLC caricati a runtime (`internal/video/vlc`, purego), ricerca della libreria e modalità "video non disponibile"; `internal/winctl` per i tre sistemi.
- Finestre di uscita definite nello show: senza bordi, tutto schermo con doppio click, scelta dello schermo, sfondo, inoltro di GO/panico.
- Pannello **Uscite video**: apri/chiudi, porta qui, identifica, schermo; recupero quando uno schermo viene scollegato.
- Cue immagine (durata o finché non viene fermata), immagine + audio, video.
- Estrazione dell'audio dei video nella cache dei media, analisi loudness e forma d'onda sull'audio estratto.
- Sincronizzazione del video sul clock audio, fade al nero, cambio via nero tra cue sulla stessa finestra.
- Pacchetti aggiornati con libVLC e i plugin necessari.

## Fase 2 (dopo la v1)

- **Preascolto in cuffia** con il suo volume master (primo uso della struttura multi-uscita).
- **Dispositivo di uscita per singola cue** (più dispositivi aperti insieme; ogni dispositivo con il proprio mixer, volume master e limiter).
- Routing multicanale (uscite oltre la coppia stereo).
- Concatenazione `with` (più cue con un solo GO), gruppi di cue.
- Hotkey per cue (soundboard), controllo MIDI e OSC.
- Pan per cue, EQ semplice, crossfade di loop.
- Target di livellamento per collezione, "Raccogli show".
- AAC/M4A: con libVLC presente si possono estrarre come l'audio dei video, senza ffmpeg.
- Video: dissolvenza incrociata tra visivi, livelli sovrapposti, audio esterno su un video, miniature live nel pannello "Uscite video".

## Strategia di test

- **dsp**: unit test su curve di fade, conversioni dB, compressore (curva statica con segnali stazionari) e limiter (nessun campione oltre il ceiling).
- **engine**: test con render offline, senza dispositivo, su sequenze di comandi temporizzate al frame; test di stress con 64 voci per misurare il tempo per blocco (`go test -bench`).
- **decode**: decodifica dei file in `testdata/` per ogni formato, seek, file corrotti.
- **loudness**: segnali sintetici EBU Tech 3341 generati nei test.
- **show**: round-trip JSON, migrazioni, percorsi relativi/assoluti, file mancanti.
- **player**: logica di GO/playhead/concatenazione con un motore finto che registra i comandi ed emette eventi; con un video finto: cambio via nero, un visivo per finestra, correzione della sincronizzazione (scarti simulati).
- **media**: chiavi e pulizia della cache.
- **video/winctl**: prova manuale guidata su macOS, Windows e Linux/X11 con due schermi.
- **ui**: test dei widget con `fyne/test` dove utile; prova manuale guidata a fine milestone.
