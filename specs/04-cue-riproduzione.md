# 04 — Cue e riproduzione

Logica di show control (`internal/player`): trasforma le azioni dell'utente in comandi al motore e reagisce agli eventi del motore.

## Stati di una cue

```
           start                  fine fade-in
 pronta ─────────▶ fade-in ───────────────────▶ in riproduzione
   ▲                  │  stop                       │   │ stop / fade a fine cue
   │                  ▼                             │   ▼
   │               fade-out ◀───────────────────────┘ fade-out
   │                  │ fine fade                   │
   └──────────────────┴─────────────────────────────┘ (fine file / stop secco / errore)

 in riproduzione ⇄ in pausa
 mancante (file non trovato) · errore (file non decodificabile)
```

Una cue può avere **più voci contemporanee** solo se l'utente la riavvia mentre è già attiva in modalità "riavvia con sovrapposizione" (vedi sotto); di norma una cue = al massimo una voce.

## Avvio delle cue

Tre modi, tutti equivalenti a livello di motore:

1. **Avvio diretto**: doppio click sulla cue, pulsante ▶ della riga o tasto `Invio` sulla cue selezionata. Non sposta il playhead.
2. **GO** (barra spaziatrice o pulsante GO): avvia la cue sotto il playhead della collezione attiva e sposta il playhead sulla cue successiva. A fine lista il playhead si ferma (nessun giro): un altro GO dà solo un avviso.
3. **Concatenazione**: avvio automatico dalla cue precedente (vedi sotto).

Le cue avviate continuano a suonare anche cambiando collezione attiva.

### Playhead

- Ogni collezione ha il suo playhead, che non si salva nel file: all'apertura è sulla prima cue.
- Segue le modifiche: se la cue sotto il playhead viene spostata il playhead va con lei, se viene eliminata passa alla cue che ne prende il posto.
- "Dopo l'ultima cue" è una posizione valida (fine lista). Se poi si aggiungono cue in fondo, il playhead si ferma sulla prima aggiunta.

### Avvio di una cue già attiva

- **Avvio diretto** (click, ▶, `Invio`) su una cue già attiva = **stop** con la sua dissolvenza (interruttore). Se la cue è già in fade-out, un secondo comando fa uno **stop secco**.
- **GO** su una cue già attiva = la **riavvia** da capo: la voce vecchia esce con il suo fade-out e ne parte una nuova (unico caso in cui una cue ha due voci per un istante).

- **Controllo esterno** (nota MIDI o messaggio OSC legati alla cue, M11): il comportamento si sceglie per cue con `trigger_mode`. Vedi [10](10-controllo-esterno.md#trigger-delle-cue).

⏭ Fase 2: comportamento configurabile per cue anche per click e GO (`retrigger`: `toggle` | `restart` | `ignore` | `overlap`).

## Concatenazione

Proprietà `follow` della cue (default `none`):

| Valore  | Comportamento                                                                                                                    |
| ------- | -------------------------------------------------------------------------------------------------------------------------------- |
| `none`  | A fine cue non succede nulla.                                                                                                    |
| `after` | Quando la cue arriva alla fine naturale (meno `follow_overlap` secondi), parte la cue successiva della collezione. |
| `with`  | La cue successiva parte **insieme** a questa, dopo `follow_delay` secondi (default 0): più tracce con un solo GO. |

- Per `after` e `with`: se il playhead era sulla cue che parte per concatenazione, si sposta dopo di lei. Così una catena avviata con GO porta avanti il playhead fino alla fine della catena; un avvio diretto non lo tocca.
- Con `follow_overlap > 0` e `fade_out_at_end` attivo si ottiene un **crossfade**: la cue corrente sfuma mentre la successiva entra con il suo fade-in.
- `with` vale per ogni avvio della cue (GO, avvio diretto, concatenazione, riavvio). Con ritardo 0 le cue partono nello stesso blocco audio; con un ritardo il tempo si conta sulla voce della cue (una pausa lo sospende). Se la cue finisce prima del ritardo, la successiva parte alla sua fine.
- Le cue legate da `with` sono indipendenti una volta partite: ognuna ha la sua fine, il suo stop e la sua concatenazione (una catena può mescolare `with` e `after`).
- Uno **stop** o uno **stop secco** manuale annulla la concatenazione della cue (la successiva non parte, anche se il ritardo di `with` non è ancora passato). Il panico la annulla sempre.
- Una cue in `loop` non arriva mai alla fine naturale: la concatenazione `after` scatta solo se il loop viene disattivato a caldo (in quel caso alla fine, senza anticipo). `with` non dipende dalla fine e funziona anche con il loop.
- La successiva parte con le stesse regole del GO: se è già attiva viene riavviata. "Ascolta inizio/fine" e l'avvio in cuffia non avviano mai la successiva.
- Se la successiva non può partire (file mancante) la catena si ferma lì, con un avviso.

### Catene

Una **catena** è una sequenza di cue consecutive della stessa collezione in cui ogni cue, tranne l'ultima, ha `follow` diverso da `none`. Nella lista:

- le cue di una catena sono unite da una barra verticale nel colore della prima cue, a sinistra del numero, con l'indicatore del legame: ↓ per `after`, ⇉ per `with` (con il ritardo, se c'è);
- doppio click sulla barra, oppure **Seleziona catena** nel menu contestuale, seleziona tutta la catena: da lì si sposta, si copia o si modifica come ogni selezione multipla;
- spostare una cue fuori da una catena o al suo interno cambia la catena: le cue restano quelle, i legami seguono la posizione (il `follow` è una proprietà della cue, non della coppia).

## Esclusività

Due flag della cue, nell'inspector (sezione Riproduzione) e nei default delle nuove cue:

| Flag | Default (cue nuove) | Effetto |
| ---- | ------------------- | ------- |
| **Ferma le altre cue quando parte** (`stop_others`) | spento | All'avvio della cue tutte le altre cue attive, di qualsiasi collezione, si fermano. |
| **Si ferma quando parte un'altra cue** (`stop_on_other_start`) | acceso | Se parte un'altra cue mentre questa è attiva, questa si ferma. |

- Valgono per ogni avvio (GO, `Invio`, doppio click, concatenazione, riavvio) e per tutte le cue, anche immagini e video senza audio; non per "Ascolta inizio/fine".
- Le cue fermate così usano il **loro fade-out**, come uno stop: la loro concatenazione è annullata.
- Eccezione: le cue partite dallo **stesso lancio** non si fermano tra loro. Un lancio è un avvio da GO, da avvio diretto o da controllo esterno, più tutte le cue che fa partire per concatenazione (`after` e `with`, anche a catena). Così l'anticipo (`follow_overlap`), il crossfade e le cue lanciate insieme con `with` restano quelli impostati, mentre una cue lanciata dopo, a parte, ferma come sempre quelle che lo prevedono.
- Gli show creati prima dell'introduzione dei flag li hanno spenti: il loro comportamento non cambia.

## Avvio in cuffia

Con il **preascolto** attivo (vedi [03](03-motore-audio.md#uscite)) una cue si può suonare in cuffia, senza mandarla in sala: **Avvia in cuffia** (`Alt+Invio`, menu contestuale, pulsante 🎧 nell'inspector). Di nuovo sulla stessa cue = stop con il suo fade-out.

- Suona la cue intera con volume, livellamento, fade, punti di inizio/fine, loop e compressore, sul motore del preascolto.
- Non è un avvio "di spettacolo": non muove il playhead, non fa partire concatenazioni, non applica l'esclusività in nessun senso e non mostra il visivo (di un video si sente solo l'audio).
- Compare nel pannello "In riproduzione" con l'icona 🎧, dove si mette in pausa, si ferma e si sposta come le altre voci; nella lista la cue ha un'icona 🎧 nella colonna di stato (se non suona anche in sala).
- La stessa cue può suonare in sala e in cuffia nello stesso momento (sono due voci su due motori). `I`/`O` usano la voce in sala se c'è, altrimenti quella in cuffia.
- Stop tutto, stop secco di tutto e pausa di tutto valgono anche per le voci in cuffia.
- Senza preascolto attivo il comando è disattivato.

## Stop, stop secco e panico

| Azione         | Scorciatoia         | Effetto                                                                               |
| -------------- | ------------------- | ------------------------------------------------------------------------------------- |
| Stop cue       | `S` / pulsante ■    | Fade-out con `fade_out` della cue                                                     |
| Stop secco cue | `Shift+S`           | Arresto immediato (rampa anti-click 5 ms)                                             |
| Stop tutto     | `Esc`, pulsante ■ del trasporto | Tutte le voci, fade globale `panic_fade`                                              |
| Stop secco tutto (panico) | `Esc` due volte entro 1 s, pulsante ✕ del trasporto | Arresto immediato di tutte le voci                                              |
| Stop audio     | — (rimappabile), pulsante ♪■ del trasporto | Le cue attive **senza visivo**, ognuna con il suo `fade_out`; immagini e video restano in onda |
| Stop visivi    | — (rimappabile), pulsante 🖥■ del trasporto | Le cue attive **con un visivo** (immagine, video, immagine + audio), ognuna con il suo `fade_out` |
| Vai a…         | click o trascinamento sulla barra in "In riproduzione" | Sposta la cue nel punto scelto (micro-rampa); il visivo si riallinea |
| Pausa / riprendi | `P`               | Sulla cue selezionata; `Shift+P` su tutte le voci: se sono già tutte in pausa le riprende, altrimenti mette in pausa tutto |

Stop audio e stop visivi valgono in sala e in cuffia, non toccano le cue già in fade-out e annullano la concatenazione delle cue che fermano, come uno stop manuale. Una cue immagine + audio è una cue visiva: la ferma lo stop visivi, non lo stop audio. Lo sfondo delle collezioni e delle finestre non è una cue e resta.

Per le cue visive tutte queste azioni valgono anche per il visivo: lo stop porta la finestra al nero con il fade-out della cue, lo stop secco e il panico doppio la portano subito al nero (poi allo sfondo della finestra), la pausa ferma il fotogramma.

## Cue visive

Immagini e video seguono le stesse regole delle cue audio (avvio, GO, interruttore, concatenazione, taglio rapido, stop). Le differenze sono descritte in [08](08-video.md):

- una cue immagine senza audio dura `image_duration` secondi, oppure finché non viene fermata;
- una finestra di uscita mostra un solo visivo alla volta: avviare una cue visiva su una finestra occupata **ferma** la cue che c'era, con cambio via nero;
- il taglio rapido di una cue video usa la posizione del video; `I`/`O` funzionano allo stesso modo;
- se la finestra di uscita è chiusa, avviare una cue visiva la riapre.

## Taglio rapido (punti di inizio e fine)

Ogni cue può partire e finire in un punto qualsiasi del file (`start` / `end`), senza modificare il file. Deve essere **veloce** da impostare, anche mentre si ascolta:

| Modo                     | Come                                                                                                  |
| ------------------------ | ----------------------------------------------------------------------------------------------------- |
| Campi numerici           | Nell'inspector, formato `mm:ss.mmm` (accetta anche secondi semplici, es. `83.5`)                      |
| Forma d'onda             | Trascinando i marcatori di inizio e fine; click con `Alt` = sposta l'inizio, con `Alt+Shift` = la fine |
| Al volo, in ascolto      | `I` = inizio alla posizione corrente della cue selezionata, `O` = fine alla posizione corrente        |
| Azzeramento              | `Alt+I` / `Alt+O` riportano inizio a 0 e fine alla fine del file                                      |
| Prova                    | "Ascolta inizio" (dai primi 5 s) e "Ascolta fine" (dagli ultimi 5 s prima di `end`)                   |

- `O` imposta la fine alla posizione corrente: la voce esce subito con il suo fade-out (vedi sotto). `I` e `O` sono modifiche annullabili; senza la cue in riproduzione danno un avviso.
- "Ascolta inizio/fine" ferma subito la voce della cue, se c'è, e ne avvia una sui soli secondi da provare: l'inizio con il fade-in della cue e una dissolvenza di 0,3 s in chiusura, la fine con il fade a fine cue (se attivo). Durante l'ascolto `I`/`O` funzionano come sempre (la posizione è riferita al file).
- Con il preascolto attivo, "Ascolta inizio/fine" suona **in cuffia** (la voce in sala della cue, se c'è, non viene toccata). Senza preascolto suona in sala, come in v1.
- Il campo fine vuoto (o `0`) significa "fine del file"; trascinare il marcatore fino in fondo fa lo stesso.
- La durata mostrata in lista è quella **tagliata** (`end − start`).
- Fade-in parte da `start`; il fade-out a fine cue (`fade_out_at_end`) termina su `end`.
- Cambiare inizio o fine segna come vecchia la misura di loudness (vedi [06](06-dinamica-livellamento.md)).
- Le modifiche a una cue in riproduzione valgono dal prossimo avvio, tranne la fine: se si sposta `end` prima della posizione corrente, la voce esce con il suo fade-out.

## Volume a caldo

Mentre una cue suona, il cursore del volume nell'inspector agisce subito (rampa di 50 ms). Le modifiche si salvano nella cue (sono modifiche al modello, non solo alla voce).

## Errori

- File mancante o non decodificabile: la cue non parte, la riga lampeggia in rosso, messaggio nella barra di stato. Se la cue era raggiunta da GO o concatenazione, il playhead **avanza comunque** (in scena non ci si deve bloccare).
- Errore durante la lettura (file rimosso a metà): la voce esce con fade breve e `VoiceEnded(error)`.
- **File danneggiati**:
  - i panic dei decoder (go-mp3, mewkiz/flac, wav di beep su dati rovinati) diventano `decode.ErrCorrupt`: una lettura in background non fa mai cadere l'app; lo stesso per un decoder che non avanza (letture vuote senza errore né fine);
  - i file si leggono con un buffer: su un tratto rovinato go-mp3 cerca il frame successivo un byte alla volta, e senza buffer ogni byte è una chiamata al sistema (aprire un file con 1 MB rovinato: 2,3 s senza, 42 ms con);
  - una voce senza dati per 2 s (`engine.StallSeconds`, lettura bloccata o più lenta del tempo reale) finisce con `engine.ErrStalled`;
  - un avvio aspetta la preparazione di una cue non pronta al massimo 1 s, con il nucleo bloccato; oltre fallisce ("ancora in preparazione") e la preparazione continua in background. Le preparazioni in background hanno un tempo massimo di 20 s;
  - l'analisi loudness di un file ha un tempo massimo di 20 s più 1 s per MB;
  - un file che dà uno di questi errori (in preparazione, in riproduzione o nell'analisi) viene **segnato come danneggiato** per la sessione: le cue che lo usano sono in errore (riga rossa, ✕) e non partono, con un avviso. Il segno sparisce se il file cambia (dimensione o data) o si riapre lo show.
- Errore del video (libVLC non disponibile, formato non supportato): la traccia audio della cue suona comunque, la finestra resta sullo sfondo, avviso nella barra di stato.
