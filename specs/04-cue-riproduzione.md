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

⏭ Fase 2: comportamento configurabile per cue (`retrigger`: `toggle` | `restart` | `ignore` | `overlap`).

## Concatenazione

Proprietà `follow` della cue (default `none`):

| Valore  | Comportamento                                                                                                                    |
| ------- | -------------------------------------------------------------------------------------------------------------------------------- |
| `none`  | A fine cue non succede nulla.                                                                                                    |
| `after` | Quando la cue arriva alla fine naturale (meno `follow_overlap` secondi), parte la cue successiva della collezione. Se il playhead era su quella cue, si sposta dopo di lei (così una catena avviata con GO porta avanti il playhead; un avvio diretto non lo tocca). |

- Con `follow_overlap > 0` e `fade_out_at_end` attivo si ottiene un **crossfade**: la cue corrente sfuma mentre la successiva entra con il suo fade-in.
- Uno **stop** o uno **stop secco** manuale annulla la concatenazione (la successiva non parte). Il panico la annulla sempre.
- Una cue in `loop` non arriva mai alla fine naturale: la concatenazione scatta solo se il loop viene disattivato a caldo (in quel caso alla fine, senza anticipo).
- La successiva parte con le stesse regole del GO: se è già attiva viene riavviata. "Ascolta inizio/fine" non avvia mai la successiva.
- Se la successiva non può partire (file mancante) la catena si ferma lì, con un avviso.
- In lista, le cue concatenate sono unite da un indicatore (↓) per vedere i gruppi a colpo d'occhio.
- ⏭ Fase 2: `with` — la successiva parte **insieme** a questa (con ritardo facoltativo), per lanciare più tracce con un solo GO.

## Esclusività

Due flag della cue, nell'inspector (sezione Riproduzione) e nei default delle nuove cue:

| Flag | Default (cue nuove) | Effetto |
| ---- | ------------------- | ------- |
| **Ferma le altre cue quando parte** (`stop_others`) | spento | All'avvio della cue tutte le altre cue attive, di qualsiasi collezione, si fermano. |
| **Si ferma quando parte un'altra cue** (`stop_on_other_start`) | acceso | Se parte un'altra cue mentre questa è attiva, questa si ferma. |

- Valgono per ogni avvio (GO, `Invio`, doppio click, concatenazione, riavvio) e per tutte le cue, anche immagini e video senza audio; non per "Ascolta inizio/fine".
- Le cue fermate così usano il **loro fade-out**, come uno stop: la loro concatenazione è annullata.
- Eccezione: nella **concatenazione** la cue che fa partire la successiva non viene fermata, così l'anticipo (`follow_overlap`) e il crossfade restano quelli impostati.
- Gli show creati prima dell'introduzione dei flag li hanno spenti: il loro comportamento non cambia.

## Stop, stop secco e panico

| Azione         | Scorciatoia         | Effetto                                                                               |
| -------------- | ------------------- | ------------------------------------------------------------------------------------- |
| Stop cue       | `S` / pulsante ■    | Fade-out con `fade_out` della cue                                                     |
| Stop secco cue | `Shift+S`           | Arresto immediato (rampa anti-click 5 ms)                                             |
| Stop tutto     | `Esc`, pulsante ■ del trasporto | Tutte le voci, fade globale `panic_fade`                                              |
| Stop secco tutto (panico) | `Esc` due volte entro 1 s, pulsante ✕ del trasporto | Arresto immediato di tutte le voci                                              |
| Vai a…         | click o trascinamento sulla barra in "In riproduzione" | Sposta la cue nel punto scelto (micro-rampa); il visivo si riallinea |
| Pausa / riprendi | `P`               | Sulla cue selezionata; `Shift+P` su tutte le voci: se sono già tutte in pausa le riprende, altrimenti mette in pausa tutto |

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
- Errore del video (libVLC non disponibile, formato non supportato): la traccia audio della cue suona comunque, la finestra resta sullo sfondo, avviso nella barra di stato.
