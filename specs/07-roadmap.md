# 07 — Roadmap

Milestone in ordine di sviluppo. Ognuna termina con qualcosa di utilizzabile e testato. Un commit "Step Mx - …" per milestone.

## Versioni

Le versioni sono `major.minor.patch`. La patch cresce da sola a ogni commit; minor e major si cambiano nel file `VERSION` (vedi [compilazione](../docs/it/compilazione.md#versione) e le regole in [`CLAUDE.md`](../CLAUDE.md#versioni)). D'ora in poi ogni milestone porta una minor nuova.

Le versioni fino alla 1.2.0 sono state assegnate dopo, quando il versioning automatico non c'era ancora: raggruppano le milestone nelle build distribuite. Quelle delle milestone future sono indicative: se prima arriva altro, i numeri scorrono.

| Versione | Contenuto | Build, data |
| --- | --- | --- |
| 0.1.0 | M0 — Fondamenta | 09/12 |
| 0.2.0 | M1 — Motore audio | 09/12 |
| 0.3.0 | M2 — Show e collezioni (primo MVP) | 09/12 |
| 0.4.0 | M3 — Proprietà delle cue | 09/12 |
| 0.5.0 | M4 — GO e concatenazione | 09/12 |
| 0.6.0 | M5 — Loudness e livellamento | 09/12 |
| 0.6.1 | Correzione degli scatti audio (SIGURG sul thread audio) | 10/12 |
| 0.7.0 | M6 — Dinamica | 10/12 |
| 0.8.0 | M7 — Rifiniture e distribuzione (primi pacchetti) | 10/12 |
| 0.9.0 | M8a–M8f — Immagini, video, finestre di uscita, impostazioni dell'app | 11/12 |
| **1.0.0** | M9–M11c — catene, preascolto, MIDI e OSC, EQ, pannelli collassabili; guida nell'app | prima build distribuita, 11/12 |
| 1.1.0 | M11d, M11e — inquadratura e luminosità, uscite specchio | build del 17/12 |
| 1.1.1 | M11f, M11g — slideshow, cue MIDI; stop audio e stop visivi, rotella sui cursori | build del 18/12 |
| 1.2.0 | M11h — interfaccia web, spostamento del playhead dal web | build del 19/12 |
| 1.2.1 | Correzioni su Windows (avvisi MIDI, crash con le finestre di uscita chiuse); versioning automatico | 26/12 |
| 1.3.0 | Interfaccia web dal menu Strumenti (avvio, arresto, stato e PIN), PIN scelto a mano; impostazioni con schede su una riga, menu e UI più compatti; reattività su Windows | 27/12 |
| 1.4.0 | Inglese oltre all'italiano: interfaccia, messaggi, interfaccia web e guide; lingua del sistema all'avvio, selettore nelle impostazioni | 27/12 |
| 1.5.0 | M12 — Protocollo e master | da fare |
| **2.0.0** | M13 — Interfaccia slave: la v2 è usabile | da fare |
| 2.1.0 | M14 — Preview audio sullo slave | da fare |
| 2.2.0 | M15 — Streaming audio | da fare |

La 1.1.1 contiene funzionalità nuove pur essendo una patch: è un'eccezione delle versioni assegnate dopo. Con le regole attuali sarebbe stata una minor.

## M0 — Fondamenta

Versione **0.1.0**

- Modulo Go, struttura delle cartelle, `Makefile` (`run`, `test`, `lint`, `package`), `golangci-lint`.
- Finestra Fyne con il layout vuoto (menu, barra laterale, lista, pannello attivi, trasporto, barra di stato), tema scuro.
- Apertura del dispositivo audio con malgo, enumerazione dei dispositivi, tono di prova da menu **Audio → Tono di prova**.
- CI (GitHub Actions) che compila e testa su macOS, Windows e Linux.
- **Prototipo video** (codice usa e getta in `cmd/spike-video`, non nell'app): una finestra Fyne in cui libVLC, caricata a runtime con purego, disegna un video tramite l'handle nativo; doppio click per il tutto schermo; senza bordi; spostamento su un secondo schermo. Va provato su tutti e tre i sistemi. Serve a confermare (o a cambiare) le scelte di [08](08-video.md) prima di costruirci sopra.

## M1 — Motore audio

Versione **0.2.0**

- Decodifica WAV/MP3/FLAC/OGG, conversione canali, ricampionamento.
- Voci con ring buffer e goroutine di lettura, pre-roll.
- Mixer multi-voce organizzato per uscite (in v1 solo `main`), comandi Start/Stop/Cut/Pause/SetGain/Seek, eventi, volume master per uscita.
- Fade con le tre curve, punti di inizio/fine, loop.
- Meter e snapshot atomico.
- Render offline e test su: somma delle voci, fade al frame, stop durante fade-in, stop secco, loop, fine file.

## M2 — Show e collezioni (primo MVP utilizzabile)

Versione **0.3.0**

- **Nucleo a comandi** (`internal/core`): comandi, modifiche ed eventi serializzabili; la UI passa solo da lì.
- Modello, salvataggio/caricamento `.cueshow` con scrittura atomica, percorsi relativi, versione del formato.
- Barra delle collezioni (CRUD, riordino), lista delle cue, aggiunta file con dialog e drag & drop.
- Avvio diretto di più cue contemporaneamente, pannello "In riproduzione" con avanzamento e meter.
- Stop, stop secco, stop tutto / stop secco di tutto, interruttore click/`Invio`.
- Volume master della sala nella barra di trasporto, con meter e scorciatoie.
- Stringhe dell'interfaccia tramite file di traduzione (`it.json`).
- File recenti, conferma alla chiusura, gestione dei file mancanti.

## M3 — Proprietà delle cue

Versione **0.4.0**

- Inspector completo: volume (anche a caldo), fade-in/out e curva, fade a fine cue, loop, note, colore.
- **Taglio rapido**: campi inizio/fine, forma d'onda calcolata in background con marcatori trascinabili, tasti `I`/`O` in ascolto, "Ascolta inizio/fine".
- Modifica multipla, annulla/ripeti, taglia/copia/incolla tra collezioni.
- Pausa/riprendi (anche dal pannello "In riproduzione").
- Concatenazione e sovrapposizione restano fuori dall'inspector fino a M4, quando funzionano.

## M4 — GO e concatenazione

Versione **0.5.0**

- Playhead, pulsante GO, scorciatoie da tastiera complete.
- Concatenazione `after` con sovrapposizione (crossfade), indicatori in lista.
- GO su una cue già attiva = riavvio con fade-out della voce precedente.
- Modalità scena (blocco modifiche).
- Salvataggio di recupero automatico.
- Nota: Fyne non genera scorciatoie con il solo `Shift` (`Shift+lettera` arriva come tasto semplice), quindi lo stato di `Shift` si segue a mano per `⇧S`, `⇧P`, `⇧Invio`, `⇧↑/↓`.

## M5 — Loudness e livellamento

Versione **0.6.0**

- Misura BS.1770-4 (integrato e true peak) con test EBU Tech 3341.
- Analisi in background con avanzamento e cache nel file di show.
- Comando "Livella…" su selezione/collezione/show, target nelle impostazioni.
- Finestra **Impostazioni dello show** (target, fade di panico, fade proposti alle nuove cue) e target di default per i nuovi show nelle impostazioni dell'app.
- 0.6.1: correzione degli scatti audio. La prelazione del runtime Go mandava SIGURG al thread audio e su macOS CoreAudio perdeva la sincronia; il callback ora blocca SIGURG sul suo thread (macOS e Linux). `cmd/audioprobe` per cercare buchi nell'audio.

## M6 — Dinamica

Versione **0.7.0**

- Compressore per cue con preset e meter di riduzione.
- Limiter master con indicatore e avviso.
- "Rianalizza con compressore".
- Nota: "Rianalizza con compressore" è un livellamento che misura il segnale compresso e cerca il guadagno per iterazioni (vedi [06](06-dinamica-livellamento.md#livellare-attraverso-il-compressore)); con il limiter attivo il livellamento non limita più il guadagno sul true peak.

## M7 — Rifiniture e distribuzione

Versione **0.8.0**

- Ricollega file mancanti in blocco.
- Tema chiaro, rifiniture grafiche, icone.
- Pacchetti per macOS (`.app`, firma ad-hoc), Windows (`.exe`), Linux (tarball / AppImage).
- Guide in `docs/`: installazione, preparazione di uno show, uso in scena.
- Nota: i pacchetti si costruiscono ognuno sul proprio sistema (`scripts/package.sh`), in CI con il workflow `release.yml` su tag `vX.Y.Z` (o avvio manuale, che lascia i pacchetti come artifact). Su macOS il `.app` è universale (Intel + Apple Silicon) con firma ad-hoc, non notarizzato: al primo avvio serve "Apri comunque". L'AppImage Linux si costruisce su Ubuntu 22.04 per funzionare anche con glibc meno recenti. La versione dell'app nei pacchetti viene da `scripts/version.sh` (vedi [Versioni](#versioni)), passata a `fyne package`.

## M8 — Immagini, video e finestre di uscita

Versione **0.9.0**

Ultimo incremento della v1. Dettagli in [08](08-video.md). Consegnato in tre passi, ognuno con il suo commit, più tre passi di rifinitura chiesti durante le prove:

- **M8a**: binding libVLC, `internal/winctl` (macOS, Windows, X11), finestre di uscita, pannello "Uscite video", cue immagine e immagine + audio.
- **M8b**: cue video, estrazione dell'audio nella cache dei media, sincronizzazione.
- **M8c**: pacchetti con libVLC (plugin ridotti) e guide.
- **M8d — Rifiniture dell'interfaccia**: scrub sulla barra di avanzamento in "In riproduzione", selezione alla pressione del mouse, inspector a sezioni, "Rinomina…" nel menu contestuale, pulsanti GO / stop tutto / stop secco ridisegnati.
- **M8e — Impostazioni dell'app e scorciatoie rimappabili**: finestra Impostazioni (Generale, Default, Audio, Aspetto, In scena, Scorciatoie), default dei nuovi show e delle nuove cue, tema scuro / chiaro / sistema, 32 azioni rimappabili con "Impara".
- **M8f — Sfondo della collezione, esclusività e colonna LUFS**: immagine o video in loop sotto le cue visive, "Ferma le altre cue" / "Si ferma quando parte un'altra cue", colonna LUFS effettivo.

- Binding libVLC caricati a runtime (`internal/video/vlc`, purego), ricerca della libreria e modalità "video non disponibile"; `internal/winctl` per i tre sistemi.
- Finestre di uscita definite nello show: senza bordi, tutto schermo con doppio click, scelta dello schermo, sfondo, inoltro di GO/panico.
- Pannello **Uscite video**: apri/chiudi, porta qui, identifica, schermo; recupero quando uno schermo viene scollegato.
- Cue immagine (durata o finché non viene fermata), immagine + audio, video.
- Estrazione dell'audio dei video nella cache dei media, analisi loudness e forma d'onda sull'audio estratto.
- Sincronizzazione del video sul clock audio, fade al nero, cambio via nero tra cue sulla stessa finestra.
- Pacchetti aggiornati con libVLC e i plugin necessari.

## Fase 2, primo blocco — catene, preascolto, controllo esterno

Versione **1.0.0**

Tre milestone prese dalla Fase 2, prima della v2, ognuna con il suo commit, più EQ e pannelli collassabili chiesti prima della prova manuale. Con la guida nell'app formano la 1.0.0, la prima build distribuita.

### M9 — Concatenazione `with` e catene

- `follow: with` con `follow_delay`; avvio insieme nello stesso blocco audio, ritardo contato sulla voce (vedi [04](04-cue-riproduzione.md#concatenazione)).
- "Lancio" per l'esclusività: le cue partite dallo stesso avvio non si fermano tra loro (generalizza l'eccezione della concatenazione `after`).
- Catene in lista: barra verticale, indicatori ↓ / ⇉, **Seleziona catena** (menu e doppio click sulla barra).
- Inspector: menu della concatenazione con anticipo o ritardo.
- Test: `with` con e senza ritardo, pausa durante il ritardo, stop prima del ritardo, catene miste `with`/`after`, playhead dopo un GO su una catena, esclusività dentro e fuori dal lancio.

### M10 — Preascolto in cuffia

- Seconda uscita con il suo motore, volume master e limiter; dispositivo e attivazione nelle impostazioni dell'app, volume e limiter nello show (vedi [03](03-motore-audio.md#uscite)).
- "Ascolta inizio/fine" in cuffia; **Avvia in cuffia** (`Alt+Invio`, menu, inspector) con voci 🎧 nel pannello "In riproduzione" (vedi [04](04-cue-riproduzione.md#avvio-in-cuffia)).
- **Sala in cuffia**: presa sul bus principale, ring buffer e ricampionamento adattivo contro la deriva tra i due clock.
- Barra di trasporto: master cuffia con meter e interruttore Sala; scorciatoie `Cmd/Ctrl+Shift+↑/↓`.
- Test: render offline dei due motori, voci in cuffia escluse da playhead, concatenazione ed esclusività; stop tutto su entrambi; ricampionatore adattivo con clock simulati (deriva ±0,1 %, underrun/overrun) senza discontinuità.

### M11 — MIDI e OSC

Dettagli in [10](10-controllo-esterno.md).

- `internal/control`: ingressi MIDI (gomidi + rtmidi, rilettura dei dispositivi), server OSC UDP con decodifica propria, instradamento verso il nucleo.
- Trigger MIDI per cue con `trigger_mode` (riavvia / ferma / tieni premuto) e Impara nell'inspector.
- Comandi globali MIDI (pulsanti e fader) con Impara nelle impostazioni; indirizzi OSC fissi.
- Scheda **Controllo esterno** con monitor dei messaggi; indicatore nella barra di stato.
- CI e pacchetti: dipendenza da ALSA su Linux, verifica della compilazione cgo di rtmidi sui tre sistemi.

### M11b — EQ grafico e preset

Chiesto prima della prova manuale della v1.

- EQ grafico a 10 bande d'ottava per cue, prima del compressore, a caldo (vedi [06](06-dinamica-livellamento.md#eq-grafico)).
- Grafico del compressore (curva statica e punto dal vivo).
- Copia/incolla di compressore ed EQ tra cue e preset salvati nello show.
- Livellamento attraverso EQ e compressore ("Rianalizza con elaborazione"), con il loudness elaborato salvato nella cue e usato dalla colonna LUFS.

### M11c — Sezioni e pannelli collassabili

- Sezioni dell'inspector che si chiudono con un click sul titolo (▾/▸), stato per sezione salvato nelle preferenze.
- Barra laterale (Collezioni / Uscite video) e inspector che si chiudono lasciando una striscia per riaprirli; voci nel menu Vista, azioni rimappabili, divisori ricordati.

### Guida nell'app

- Le guide di `docs/` incorporate nel binario (`go:embed`), tranne quella alla compilazione; finestra **Aiuto → Guida di Cue Blaster** (`F1`) con indice, ricerca e link interni.

## Video avanzato

Versione **1.1**

### M11d — Inquadratura e luminosità dei visivi

Versione **1.1.0**

Dettagli in [08](08-video.md#inquadratura-e-luminosità).

- Modello: `framing` e `brightness` sul visivo, `framing` sulla finestra di uscita.
- Sotto-vista del player in `internal/winctl` (macOS, Windows, X11; provata su macOS), spostata e ridimensionata dal gestore dei visivi; fondo nero attorno al visivo.
- Inspector: X, Y, zoom, "Usa quella della finestra", luminosità; Proprietà della finestra: inquadratura predefinita. Modifiche dal vivo sul visivo in onda, annullabili.
- Test: geometria della sotto-vista (adattamento × inquadratura), luminosità effettiva nelle rampe, round-trip JSON.

### M11e — Uscite specchio

Versione **1.1.0**

Dettagli in [08](08-video.md#uscite-specchio-m11e).

- Modello: `mirror_of` sulla finestra di uscita; risoluzione dell'originale nel nucleo; specchi esclusi dai menu delle cue e degli sfondi.
- Gestore dei visivi: ogni specchio riproduce quello che va sull'originale, con il suo player sincronizzato e il pre-caricamento.
- "Duplica come specchio", "Specchio di" in Proprietà, pannello con gli specchi sotto l'originale; chiusura e eliminazione dell'originale.
- Test: specchio che segue l'originale (cambio via nero, sfondo della collezione), cue ferme solo quando si chiude l'ultima finestra del gruppo, eliminazione dell'originale.

### M11f — Slideshow

Versione **1.1.1**

Dettagli in [08](08-video.md#slideshow-m11f). In due passi, provati e salvati separatamente.

#### M11f-1 — Cue slideshow (cambio via nero)

- Modello: visivo `slideshow` con cartella, `slide_duration`, `slide_crossfade`, `slide_loop`; lettura della cartella (filtro immagini, ordine naturale), stato "mancante" / "nessuna immagine"; durata della cue con e senza audio.
- Nucleo: immagine corrente, successiva e avanzamento della dissolvenza calcolati dalla posizione della voce (pausa e salti compresi), esposti nello stato dei visivi.
- Gestore dei visivi: un solo player; il cambio d'immagine passa dal nero in `slide_crossfade` su tutti i sistemi.
- UI: "Aggiungi slideshow…", icona e conteggio in lista, campi dell'inspector, sostituzione e ricollegamento della cartella.
- Avanti / indietro a mano dal pannello "In riproduzione" (mettono in pausa; pausa riprende l'automatico), azioni globali per tastiera e MIDI, OSC `/slideshow/next|prev`.
- Test: elenco della cartella (filtri, ordine, cartella vuota o mancante), indice e dissolvenza dalla posizione (loop, fine, con audio, pausa e salto), round-trip JSON, gestore con renderer finto.

#### M11f-2 — Dissolvenza incrociata

- Gestore dei visivi: secondo player per finestra (e specchio) dove le viste hanno un'opacità vera (macOS), creato con il primo; pre-caricamento dell'immagine successiva; dissolvenza incrociata esatta sul nero anche con fade e luminosità. Su Windows e X11 resta il cambio via nero di M11f-1.
- `internal/winctl`: seconda vista video nello stesso contenitore (macOS).
- Inspector: avviso "Su questo sistema il cambio passa dal nero" dove la dissolvenza vera non c'è.
- Test: gestore con renderer finto (scambio dei player, pre-caricamento, specchi).

### M11g — Cue MIDI

Versione **1.1.1**

Dettagli in [10](10-controllo-esterno.md#cue-midi-m11g).

- Modello: `midi_out` sulla cue (Note On, Note Off, CC, Program Change; canale, numero, valore, Note Off dopo); tipo di cue `midi`.
- `internal/control`: uscita MIDI con rtmidi, scelta per nome, rilettura dei dispositivi; impostazione dell'app e stato nella scheda Controllo esterno.
- Nucleo: traccia silenziosa, messaggio all'avvio, Note Off alla fine o allo stop; avviso senza uscita.
- UI: "Aggiungi cue MIDI" e pulsante sopra la lista, icona e messaggio in lista, sezione MIDI dell'inspector con Prova.
- Test: byte dei messaggi, Note Off in tutti i casi di fine, concatenazione, uscita con porte finte, round-trip JSON.

### Fuori milestone nella 1.1.1

- **Stop audio e stop visivi**: comandi che fermano con il loro fade-out solo le cue senza visivo o solo quelle con immagini e video; pulsanti nella barra di trasporto, scorciatoie, comandi MIDI, OSC `/stop/audio` e `/stop/visual`.
- **Rotella del mouse sui cursori**: master, volume della cue, bande dell'EQ e luminosità si regolano passandoci sopra.

## Interfaccia web

Versione **1.2**

### M11h — Interfaccia web

Versione **1.2.0**

Dettagli in [09](09-rete.md#interfaccia-web-m11h). Anticipata dalla v2 (era M16): un server proprio, senza master/slave; M12 riuserà certificato, porta e sessioni.

- `internal/web`: server HTTPS con certificato autogenerato (salvato nella cartella delle impostazioni, con impronta SHA-256), HTTP su porta separata come opzione; PIN web di 6 cifre, sessione con cookie, tentativi limitati.
- WebSocket `/web/ws`: snapshot in sola lettura (collezioni e cue), stato live a 10 Hz (cue attive, playhead, volume master, meter della sala), comandi da un elenco chiuso.
- Pagina statica in HTML, CSS e jQuery (incluso, niente CDN) incorporata con `go:embed`: collezione, lista con avvio/stop a tocco e avanzamento, GO con la prossima cue, STOP TUTTO, stop secco, pausa, stop audio, stop visivi, avanti/indietro sugli slideshow attivi, volume master (disattivabile), meter. Responsive (telefono e tablet), tema scuro.
- Impostazioni → nuova scheda **Rete**: attiva, porta, HTTPS/HTTP, PIN (rigenera), volume dal web sì/no, URL, QR code, impronta, client collegati; indicatore `WEB` nella barra di stato.
- Test: server con `httptest` (PIN, limite dei tentativi, cookie, permessi), protocollo WebSocket con un nucleo vero (snapshot, comandi, live), certificato; prova manuale della pagina su telefono e tablet.
- Dopo M11h, sempre nella 1.2.0: spostare il playhead dal web (▲ ▼ ai lati del GO, pressione lunga su una cue).

### 1.2.1 — Correzioni su Windows e versioning

- Niente avvisi di RtMidi a ogni rilettura quando non ci sono dispositivi MIDI (controllo con `winmm.dll` prima di creare il client).
- Niente crash all'apertura di uno show con finestre di uscita chiuse: la finestra fyne nasce alla prima apertura.
- Versioning automatico: file `VERSION`, `scripts/version.sh`, patch dai commit, la stessa sui tre sistemi.

## v2 — Controllo in rete

Versione **2.0**

Dettagli in [09](09-rete.md). Il nucleo a comandi della v1 è il prerequisito. M12 resta una minor della 1.x (il master in rete non cambia ancora l'uso dell'app); la 2.0.0 arriva con M13, quando un secondo computer può controllare il master.

### M12 — Protocollo e master

Versione **1.5.0**

- Server di rete nel master: TLS con il certificato della M11h, annuncio mDNS, abbinamento con PIN e token, revoca.
- WebSocket di controllo: hello/welcome, snapshot, comandi, modifiche con versione, eventi, errori; stato live a 30 Hz.
- Client di rete (libreria) e **nucleo remoto** con la stessa interfaccia di quello locale.
- Test con due istanze nello stesso processo: sequenze di comandi e modifiche contemporanee, disconnessione e risincronizzazione.

### M13 — Interfaccia slave

Versione **2.0.0**

- Modalità slave della UI: connessione, elenco dei master trovati, barra di stato con latenza, banner di disconnessione e riconnessione automatica.
- Tutti i comandi e le modifiche dallo slave; annulla/ripeti per istanza; campi modificati dall'altra istanza evidenziati.
- Caricamento dei file sul master: upload a blocchi riprendibile, hash, avanzamento in lista, riuso dei file identici.
- Miniature (primo fotogramma o immagine) e forme d'onda scaricate dal master; pannello "Uscite video" remoto.

### M14 — Preview audio sullo slave

Versione **2.1.0**

- Dispositivo audio locale dello slave e volume di ascolto.
- Decoder da sorgente HTTP a intervalli con cache locale; "Ascolta", "Ascolta inizio/fine" e `I`/`O` sullo slave.
- Preview dei file locali prima del caricamento.

### M15 — Streaming audio

Versione **2.2.0**

- Prese sul bus nel master; bus di preascolto virtuale.
- Trasmissione UDP cifrata in PCM; jitter buffer adattivo, compensazione della deriva di clock, mascheramento delle perdite.
- Scelta della sorgente (sala/cuffia), volume e indicatore di latenza sullo slave.
- Opus come opzione per il Wi-Fi, con libopus caricata a runtime (fallback automatico a PCM).

### ~~M16 — Interfaccia web~~

Anticipata in [M11h](#m11h--interfaccia-web). In M12 il server web diventa parte del server di rete (stessa porta, stesso certificato) e il WebSocket del web un sottoinsieme del protocollo.

## Fase 2 (dopo la v1, non pianificata)

Ognuna di queste, quando viene fatta, prende la prima minor libera (prima di M12 una 1.x, dopo M13 una 2.x).

- **Dispositivo di uscita per singola cue** (più dispositivi aperti insieme; ogni dispositivo con il proprio mixer, volume master e limiter).
- Routing multicanale (uscite oltre la coppia stereo).
- Cue gruppo (contenitore di cue, apribile in lista).
- Hotkey da tastiera per cue (soundboard); feedback OSC e LED dei controller MIDI; velocity → volume.
- Pan per cue, crossfade di loop.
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
- **core**: ogni comando e modifica va e torna da JSON identico; annulla/ripeti; ordine di esecuzione.
- **remote** (v2): abbinamento, PIN errati, risincronizzazione, modifiche contemporanee; streaming con perdita e jitter simulati.
- **video/winctl**: prova manuale guidata su macOS, Windows e Linux/X11 con due schermi.
- **ui**: test dei widget con `fyne/test` dove utile; prova manuale guidata a fine milestone.
