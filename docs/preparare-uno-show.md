# Preparare uno show

Uno **show** è un file `.cueshow` con tutte le cue, divise in **collezioni** (ad esempio "Atto 1", "Atto 2", "Effetti"). Il file contiene solo le impostazioni: l'audio resta nei file originali.

## I file audio e la cartella dello show

Formati supportati: WAV, MP3, FLAC, OGG Vorbis. Immagini e video sono spiegati in [Immagini e video](immagini-e-video.md).

Il consiglio più importante: **tieni i file audio (e immagini e video) nella cartella dello show** (o in sottocartelle) e salva lo show lì. I percorsi dei file che stanno dentro quella cartella vengono salvati come relativi, quindi basta copiare la cartella intera su un altro computer o su una chiavetta e lo show funziona così com'è.

Se apri uno show e alcuni file non si trovano (cartella spostata, disco diverso), le cue mancanti diventano rosse e l'app propone di cercarli:

- **Show → Ricollega file mancanti…**: scegli una cartella; l'app cerca i file per nome in quella cartella e in tutte le sottocartelle e li ricollega in un colpo solo. Se due file hanno lo stesso nome, sceglie quello con le cartelle più simili all'originale. Si annulla con `Cmd/Ctrl+Z`.
- Per una singola cue: **Sostituisci…** nell'inspector. Se era mancante, l'app propone di cercare gli altri file mancanti nella stessa cartella.

Le misure di loudness già fatte restano valide se il file ricollegato è lo stesso (stessa dimensione).

## Collezioni e cue

- Barra laterale: `+` nuova collezione, `−` elimina, matita per rinominare, frecce per riordinare (le stesse voci sono nel menu del tasto destro). `Cmd/Ctrl+1…9` passa alla collezione N.
- Aggiungere cue: pulsanti **File…** e **Cartella…**, menu **Modifica**, oppure trascinando file e cartelle sulla lista. Le cue nuove vanno dopo quella selezionata. Una cartella aggiunge i suoi file audio in ordine alfabetico.
- Selezione multipla con `Cmd/Ctrl+click` e `Shift+click`; le modifiche nell'inspector valgono per tutte le cue selezionate.
- Rinominare una cue al volo: tasto destro → **Rinomina…**, scrivi e premi `Invio`.
- Riordinare: `Alt+↑/↓`. Eliminare: `Canc`. Taglia/copia/incolla funzionano anche tra collezioni.
- Ogni modifica si annulla con `Cmd/Ctrl+Z` e si ripete con `Cmd/Ctrl+Shift+Z`.

## L'inspector

Il pannello a destra mostra le proprietà delle cue selezionate. Ogni sezione si chiude con un click sul titolo: resta chiusa anche passando ad altre cue, così tieni aperte solo quelle che usi. La freccia → in alto chiude tutto l'inspector, e la freccia ← sopra le schede Collezioni / Uscite video chiude la barra di sinistra; per riaprirli c'è la freccia nella striscia che resta (o il menu **Vista**). Anche un **doppio click sul divisore** chiude o riapre il pannello. In scena è utile per dare più spazio alla lista.

Le strisce dei pannelli chiusi hanno delle scorciatoie (passando sopra un'icona compare il nome):

- a sinistra, un **occhio** per ogni finestra di uscita: mostra o nasconde la finestra, come "Mostra" nella scheda Uscite video;
- a destra, l'icona di ogni **sezione dell'inspector**: un click riapre l'inspector con quella sola sezione aperta.

Nei campi numerici del compressore (soglia, rapporto, attacco, rilascio, ginocchio, guadagno) si può usare la **rotella** del mouse, come negli altri campi numerici: un passo per scatto, dieci con `Maiuscole`.

- **Nome, numero, note, colore**: per riconoscere le cue in scena. Le note sono un promemoria (ad esempio "parte sull'uscita dell'attore").
- **Volume**: regolazione artistica in dB, anche mentre la cue suona (anche con la rotella sopra il cursore, 1 dB per scatto).
- **Fade-in / Fade-out** in secondi e **Curva** (lineare, potenza costante, esponenziale). **Fade-out a fine cue** sfuma la coda invece di finire di netto.
- **Loop**: la cue ricomincia finché non la fermi.

### Taglio rapido

Per far partire una traccia dal punto giusto o fermarla prima della fine:

- trascina i marcatori sulla forma d'onda, oppure scrivi i tempi nei campi **Inizio** e **Fine** (`m:ss.mmm` o secondi);
- mentre la cue suona, premi `I` per mettere l'inizio alla posizione corrente e `O` per la fine; `Alt+I` / `Alt+O` li azzerano;
- **Ascolta inizio** / **Ascolta fine** fanno sentire i primi o gli ultimi 5 secondi del taglio (in cuffia, se il [preascolto](uso-in-scena.md#preascolto-in-cuffia) è attivo).

### Concatenazione

Il menu **Concatenazione** dell'inspector decide cosa fa partire la cue seguente:

- **Dopo la fine**: la seguente parte quando questa finisce. **Anticipo** la fa partire qualche secondo prima, sovrapponendo le due tracce (con i fade diventa una dissolvenza incrociata). In lista: ↓ (con l'anticipo, es. `↓−2`).
- **Insieme**: la seguente parte insieme a questa, subito o dopo il **Ritardo** indicato. Serve per lanciare più tracce con un solo GO, ad esempio musica e ambiente, oppure una musica e un'immagine. In lista: ⇉ (con il ritardo, es. `⇉+1.5`).

Le cue legate formano una **catena**, segnata da una barra verticale a sinistra dei numeri. Puoi mescolare i due legami: "1 insieme a 2, 2 dopo la fine 3" fa partire 1 e 2 con un GO e la 3 quando finisce la 2. Per spostare o copiare tutta la catena, selezionala con un doppio click sulla barra oppure con **Seleziona catena** (menu contestuale o Modifica).

### Esclusività

Due caselle decidono se una cue può suonare insieme alle altre:

- **Si ferma quando parte un'altra cue** (accesa per le cue nuove): appena parte un'altra cue, questa sfuma con il suo fade-out. È il comportamento più comodo per una sequenza di brani lanciati con GO.
- **Ferma le altre cue quando parte** (spenta di default): utile per un cambio scena netto, ad esempio la musica di apertura del secondo atto che deve zittire tutto il resto.

Toglie la prima a effetti, tappeti e jingle che devono suonare sopra la musica. Le cue partite insieme dallo stesso GO (o click) per concatenazione non si fermano tra loro: la cue che passa il testimone finisce da sola e le cue lanciate con **Insieme** suonano tutte. I default per le cue nuove si cambiano in [Impostazioni → Default](impostazioni.md#default).

La colonna **LUFS** della lista mostra quanto forte si sentirà ogni cue (misura del loudness più volume e livellamento): cue con valori simili hanno un volume percepito simile.

## Volume uniforme: il livellamento

Tracce prese da fonti diverse hanno volumi percepiti molto diversi. Il livellamento calcola per ogni cue un guadagno che porta tutte allo stesso **loudness** (misurato in LUFS, come in radio e TV).

1. Le cue vengono analizzate in background quando le aggiungi (la barra di stato mostra l'avanzamento). Si può disattivare da **Strumenti → Analizza automaticamente le cue aggiunte**.
2. **Strumenti → Livella…** (`Cmd/Ctrl+Shift+L`) livella le cue selezionate, la collezione o tutto lo show.
3. Il guadagno trovato si vede nella sezione **Loudness** dell'inspector e si può togliere. Il **Volume** della cue resta tuo: se una traccia la vuoi 3 dB sotto le altre, abbassa il volume dopo aver livellato.

Il target si sceglie in **Show → Impostazioni dello show…** (`Cmd/Ctrl+Shift+,`): −16 LUFS va bene per il live, −23 per il broadcast, −14 per lo streaming. Cambiando il target l'app propone di rilivellare le cue già livellate.

## Il compressore

Per le tracce con dinamica troppo ampia (un parlato con picchi, una musica con un finale molto più forte dell'inizio) c'è un compressore per cue, nella sezione **Compressore** dell'inspector.

- Scegli un preset (**Leggero**, **Voce/parlato**, **Contenimento**) oppure regola soglia, rapporto, attacco, rilascio, ginocchio e makeup.
- Mentre la cue suona, il pannello **In riproduzione** mostra quanto il compressore sta riducendo ("rid.", barra arancio).
- Il **grafico** sotto i parametri mostra come lavora: in orizzontale il livello che entra, in verticale quello che esce. Sotto la soglia (linea gialla) la curva segue la diagonale; sopra si piega, tanto più quanto è alto il rapporto. Mentre la cue suona, un pallino mostra dove si trova il segnale in quel momento.
- Il compressore abbassa il volume percepito: se la cue era livellata, l'app propone di **rianalizzarla** (pulsante **Rianalizza con elaborazione**), per trovare il guadagno giusto tenendo conto della compressione.

## L'EQ grafico

Nella sezione **EQ grafico** dell'inspector (prima del compressore) ci sono 10 cursori, uno per ottava da 31 Hz a 16 kHz, da −12 a +12 dB. Il grafico sopra mostra la curva risultante.

- Basta muovere un cursore: l'EQ si accende da solo. **Attivo** lo spegne senza perdere le regolazioni, **Togli** lo elimina.
- Preset pronti: **Taglia i bassi** (toglie rimbombo e colpi sul microfono), **Voce** (taglia i bassi e porta avanti la parola), **Più brillante**, **Più caldo**.
- Funziona anche mentre la cue suona.
- Anche l'EQ cambia il volume percepito: dopo averlo regolato usa **Rianalizza con elaborazione**. Finché non lo fai, la colonna LUFS di quella cue mostra "—".

## Copiare compressore ed EQ, preset dello show

Il pulsante **⋯** accanto al menu dei preset (sia del compressore sia dell'EQ):

- **Copia** prende le impostazioni della cue selezionata;
- seleziona altre cue (anche in un'altra collezione) e scegli **Incolla sulle cue selezionate**;
- **Salva come preset dello show…** dà un nome alle impostazioni: il preset compare nel menu dei preset di tutte le cue dello show, con una ★, e si salva nel file dello show;
- **Elimina il preset** quando il menu mostra un preset dello show.

## Impostazioni dello show

In **Show → Impostazioni dello show…**:

- **Target loudness** del livellamento (e se usarlo per i nuovi show);
- **Fade di panico**: quanto dura la sfumatura di "Stop tutto" (default 1 s);
- **Fade-in / Fade-out** proposti alle cue nuove (gli altri default delle cue nuove, come curva o volume, sono nelle [Impostazioni](impostazioni.md#default) dell'app);
- **Limiter master della sala** (vedi [Uso in scena](uso-in-scena.md#volume-della-sala-e-limiter)).

## Salvare

`Cmd/Ctrl+S` salva, `Cmd/Ctrl+Shift+S` salva con nome. Ogni minuto l'app fa anche un **salvataggio di recupero** accanto allo show: se il computer si spegne o l'app si chiude male, alla riapertura propone di ripristinare le modifiche non salvate.
