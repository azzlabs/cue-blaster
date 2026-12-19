# Cue Blaster — Specifiche

Questa cartella contiene le specifiche funzionali e tecniche di **Cue Blaster**, un'applicazione desktop (Go + Fyne) che fa da riproduttore musicale e da **cue launcher** per spettacoli, eventi e teatro. L'interfaccia prende spunto da VLC; il comportamento delle cue da software di show control. Come ultimo incremento della v1, le cue possono essere anche **immagini e video**, mostrati su finestre di uscita separate.

Caratteristiche principali:

- **collezioni** di tracce (come le playlist), raccolte in un file di **show**;
- più tracce in riproduzione **contemporaneamente**, ognuna con il proprio volume, fade-in, fade-out e punti di inizio/fine;
- lancio libero (click o tasto su una traccia) **e** lancio sequenziale con pulsante **GO**;
- concatenazione opzionale con la traccia successiva (di default disattivata);
- **compressore** per traccia e **livellamento automatico** del volume percepito (loudness).

## Indice

| #   | Documento                                         | Contenuto                                                                 |
| --- | ------------------------------------------------- | ------------------------------------------------------------------------- |
| 01  | [Architettura](01-architettura.md)                | Stack, struttura del repository, thread, requisiti non funzionali         |
| 02  | [Modello dati e file di show](02-modello-dati.md) | Show, collezioni, cue, formato del file, impostazioni dell'applicazione   |
| 03  | [Motore audio](03-motore-audio.md)                | Dispositivo, decodifica, mixer, voci, dissolvenze, meter                  |
| 04  | [Cue e riproduzione](04-cue-riproduzione.md)      | Stati, GO, concatenazione, taglio rapido, stop, panico                    |
| 05  | [Interfaccia](05-interfaccia.md)                  | Layout ispirato a VLC, pannelli, scorciatoie da tastiera                  |
| 06  | [Dinamica e livellamento](06-dinamica-livellamento.md) | Compressore per traccia, limiter master, analisi loudness, livellamento |
| 07  | [Roadmap](07-roadmap.md)                          | Milestone di sviluppo e strategia di test                                 |
| 08  | [Immagini, video e finestre di uscita](08-video.md) | Cue visive, libVLC, sincronizzazione, finestre di uscita, pannello "Uscite video" |
| 09  | [Controllo in rete (v2)](09-rete.md)              | Master/slave, abbinamento con PIN, protocollo, caricamento file, preview, streaming audio, interfaccia web (M11h) |
| 10  | [Controllo esterno (MIDI e OSC)](10-controllo-esterno.md) | Trigger MIDI per cue, comandi globali, indirizzi OSC, monitor (M11)       |

## Glossario

| Termine                    | Significato                                                                                                                       |
| -------------------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| **Show**                   | Il documento che l'utente apre e salva (`.cueshow`). Contiene una o più collezioni e le impostazioni audio dello spettacolo.        |
| **Collezione** (collection) | Una lista ordinata di cue, come una playlist. Esempi: "Atto 1", "Musiche di sala", "Effetti".                                    |
| **Cue**                    | Un elemento di una collezione: un file audio e/o un visivo (immagine o video), più le impostazioni con cui riprodurli (volume, fade, punti, concatenazione…). |
| **Visivo**                 | Il media visivo di una cue: un'immagine o un video.                                                                               |
| **Finestra di uscita** (video output) | Una finestra separata, con un nome (es. "Proiettore"), su cui vanno in onda i visivi. Può essere senza bordi o a tutto schermo. |
| **Voce** (voice)           | Un'istanza in riproduzione di una cue all'interno del motore audio. Una cue in esecuzione corrisponde a una voce.                  |
| **Playhead**               | Il cursore che indica, in una collezione, la cue che partirà al prossimo **GO**.                                                  |
| **GO**                     | Il comando che avvia la cue sotto il playhead e sposta il playhead sulla successiva.                                              |
| **Concatenazione** (follow) | L'avvio automatico della cue successiva quando la cue corrente finisce (o poco prima, con sovrapposizione), oppure insieme a lei (`with`). |
| **Catena**                 | Una sequenza di cue consecutive legate dalla concatenazione: in lista si vede come un blocco.                                    |
| **Trigger**                | Un messaggio MIDI legato a una cue, che la avvia da un controller esterno (M11).                                                  |
| **Cue MIDI**               | Una cue senza audio né visivo che, quando parte, manda un messaggio MIDI sull'uscita MIDI dell'app (M11g).                         |
| **Taglio rapido** (trim)   | Scelta del **punto di inizio** e del **punto di fine** della cue: posizioni (in secondi) da cui parte e a cui si ferma, senza modificare il file. |
| **Uscita principale**      | Il dispositivo audio che va all'impianto (sala), con il suo **volume master**.                                                    |
| **Preascolto** (cue output) | Un'uscita separata (tipicamente cuffie dell'operatore) per ascoltare una cue senza mandarla in sala, con il suo volume master. Dalla M10. |
| **Stop**                   | Arresto di una cue con la sua dissolvenza di uscita.                                                                              |
| **Stop secco** (cut)       | Arresto immediato, senza dissolvenza (solo una micro-rampa anti-click di pochi millisecondi).                                     |
| **Panico**                 | Arresto di **tutte** le voci con una dissolvenza globale breve; premuto due volte diventa uno stop secco.                              |
| **Master / Slave**         | (v2) Il master è l'istanza collegata all'impianto e possiede show e media; lo slave è un'altra istanza che lo comanda in rete con la stessa interfaccia. |
| **Interfaccia web**        | (M11h) Pagina servita dall'app per tablet e telefoni: avvio cue e comandi semplici.                                                |
| **Loudness**               | Volume percepito, misurato in LUFS secondo ITU-R BS.1770 / EBU R128.                                                             |
| **Livellamento**           | Calcolo automatico di un guadagno per cue che porta tutte le tracce allo stesso loudness di riferimento.                          |

## Convenzioni

- Specifiche in italiano; codice, identificatori, campi del file di show in inglese.
- Le decisioni ancora aperte sono marcate con **❓ Da decidere**.
- Le funzionalità rimandate a dopo la v1, non ancora pianificate, sono marcate con **⏭ Fase 2**. La **v2** è pianificata (M12–M15, controllo in rete; l'interfaccia web è anticipata in M11h).
- I volumi sono sempre espressi in **dB** nel modello e nell'interfaccia; i guadagni lineari esistono solo dentro il motore audio.
- I tempi sono espressi in **secondi** (float) nel modello e in **frame** dentro il motore audio.

## Decisioni prese

| #   | Tema              | Decisione                                                                                                                                       |
| --- | ----------------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | Linguaggio        | **Go**, un solo modulo.                                                                                                                         |
| 2   | UI                | **Fyne v2**.                                                                                                                                    |
| 3   | Piattaforme       | **macOS, Windows, Linux**.                                                                                                                      |
| 4   | Uscita audio      | **miniaudio** tramite `malgo` (cgo, già richiesto da Fyne). Scelta della scheda audio nelle impostazioni dell'app; preascolto in cuffia dalla M10; scheda per singola cue in ⏭ Fase 2. |
| 5   | Formati           | Audio: **WAV, MP3, FLAC, OGG Vorbis**, decodificati in Go puro. Immagini e video: quelli letti da libVLC (M8).                                     |
| 6   | Modello d'uso     | **Ibrido**: lista stile VLC dove ogni cue si avvia/ferma da sé, più pulsante GO con playhead. Pannello con tutte le voci attive.                |
| 7   | Concatenazione    | Disattivata di default su ogni cue.                                                                                                             |
| 8   | Taglio rapido     | È la scelta dei **punti di inizio e fine** della cue (trim), impostabili in modo veloce: campi numerici, marcatori sulla forma d'onda, tasti `I`/`O` sulla posizione corrente. |
| 9   | Riavvio           | Click / `Invio` su una cue già attiva la **ferma** (interruttore, con il suo fade-out). GO su una cue già attiva la **riavvia** da capo.        |
| 10  | Lingua            | **Solo italiano** in v1, con stringhe centralizzate e traducibili.                                                                              |
| 11  | Livellamento      | Target predefinito **−16 LUFS**, modificabile per show (e come default per i nuovi show nelle impostazioni dell'app).                          |
| 12  | Volumi master     | **Un volume master per ogni uscita**: uscita principale e preascolto, indipendenti e sempre visibili nella barra di trasporto.                    |
| 13  | Immagini e video  | Ultimo incremento della v1 (M8), previsti da subito nel modello e nell'architettura. Stessa logica delle cue audio.                            |
| 14  | Motore video      | **libVLC 3**, un player per finestra di uscita, che disegna nell'handle nativo della finestra Fyne. libVLC non suona audio.                      |
| 15  | Audio dei video   | Estratto in cache (tramite libVLC) e suonato dal **nostro motore**: fade, compressore, livellamento, master e limiter valgono anche per i video. Video sincronizzato sul clock audio. |
| 16  | Immagine + audio  | **Una cue, due media**: una cue può avere un file audio e un visivo; l'immagine dura quanto la traccia. Immagine da sola: durata fissa o finché non viene fermata. |
| 17  | Transizioni       | **Un visivo per finestra**; cambio con dissolvenza **al nero**. Eccezione dalla M11f: la cue **slideshow** fa la dissolvenza incrociata tra le sue immagini con due player per finestra (vera su macOS, via nero su Windows e X11). Dissolvenza incrociata tra cue diverse e livelli in ⏭ Fase 2. |
| 18  | Collegamento libVLC | **Caricamento a runtime** (purego, binding minimali propri): senza libVLC l'app funziona solo audio, con le funzioni video disattivate. |
| 19  | v2: rete          | Un **master** e **un solo slave**, entrambi con pieni poteri; il master è l'unica fonte di verità e applica tutto in ordine di arrivo.        |
| 20  | v2: media slave   | I file aggiunti sullo slave vengono **caricati sul master**. Lo slave riceve metadati, miniature e forme d'onda; la preview audio legge i file dal master a richiesta. |
| 21  | v2: streaming     | Streaming a bassa latenza del **mix sala o cuffia** (a scelta) dal master allo slave; PCM su LAN, Opus come opzione.                          |
| 22  | v2: connessione   | Scoperta automatica (**mDNS**) e abbinamento con **PIN**; traffico cifrato (TLS). PIN separato per l'interfaccia web.                       |
| 23  | Web (M11h)        | Interfaccia web in **HTML, CSS e jQuery**, servita dall'app: avvio cue e comandi semplici. Anticipata dalla v2, con un server proprio che in M12 diventa parte del server di rete. |
| 24  | Nucleo a comandi  | Già dalla v1 ogni azione passa da comandi ed eventi serializzabili, per poter aggiungere la rete senza riscritture.                        |
| 25  | v2: Opus          | **libopus caricata a runtime** (purego), come libVLC: se manca, lo streaming resta disponibile in PCM.                                    |
| 26  | Web e HTTPS       | Interfaccia web in **HTTPS di default** (certificato autogenerato), con PIN e sessione; **HTTP** attivabile dalla scheda Rete.            |
| 27  | Gruppi di cue     | `with` (la successiva parte insieme, con ritardo) più **catene** visive in lista; nessuna cue contenitore (⏭ Fase 2). Le cue dello stesso lancio non si fermano tra loro per l'esclusività. |
| 28  | Preascolto        | Secondo dispositivo con il suo motore: ascolti di prova, **avvio in cuffia** e **sala in cuffia** (copia del mix con correzione della deriva). Dispositivo nelle impostazioni dell'app. |
| 29  | Controllo esterno | **MIDI** (gomidi + rtmidi via cgo) e **OSC** (UDP, decodifica propria), in ricezione; dalla M11g un'**uscita MIDI** per le cue MIDI (un messaggio per cue, istantanea, uscita scelta nelle impostazioni dell'app). Trigger MIDI per cue con comportamento per cue (riavvia / ferma / tieni premuto); comandi globali mappati nell'app. Hotkey da tastiera per cue in ⏭ Fase 2. |

## Decisioni aperte

Nessuna al momento.
