# 08 — Immagini, video e finestre di uscita

Ultimo incremento della v1 ([M8](07-roadmap.md#m8--immagini-video-e-finestre-di-uscita)), ma il modello dati e l'architettura lo prevedono da subito.

Immagini e video sono cue come le altre: stanno nelle collezioni, partono con click o GO, hanno fade, taglio rapido, concatenazione e stop. In più hanno una **finestra di uscita video** su cui vengono mostrati.

## Tipi di cue

Una cue ha fino a due media (vedi [02](02-modello-dati.md#cue)): un **audio** e un **visivo**.

| Audio         | Visivo  | Tipo di cue        | Durata della cue                                                                  |
| ------------- | ------- | ------------------ | --------------------------------------------------------------------------------- |
| file audio    | —       | **audio**          | Quella del file (tagliata da inizio/fine)                                         |
| —             | video   | **video**          | Quella del video (tagliata). L'audio del video, se presente, è la traccia audio della cue |
| —             | immagine | **immagine**      | `image_duration` secondi, oppure **finché non viene fermata** (`null`)            |
| file audio    | immagine | **immagine + audio** | Quella della traccia audio: l'immagine resta per tutta la durata, con gli stessi punti e fade |
| —             | slideshow | **slideshow**    | `slide_count × slide_duration` se non va in loop, altrimenti **finché non viene fermata** (vedi [Slideshow](#slideshow-m11f)) |
| file audio    | slideshow | **slideshow + audio** | Quella della traccia audio: le immagini scorrono col loro tempo sopra la musica |
| file audio    | video   | ⏭ Fase 2           | (audio esterno su un video, es. musica su un video muto)                          |

Conseguenze:

- con immagini a durata fissa e concatenazione `after` si ottiene uno slideshow con cambio via nero; la cue **slideshow** (M11f) fa lo stesso da una cartella, in una sola cue, con dissolvenza incrociata;
- volume, livellamento, compressore e meter valgono per la traccia audio della cue, qualunque sia la sua origine (file audio o audio del video);
- il taglio rapido si applica alla cue: per una cue video taglia insieme immagine e audio.

## Formati

- **Video**: tutti i formati che libVLC 3 legge (MP4/H.264/H.265, MOV/ProRes, MKV, WebM/VP9…), con decodifica hardware dove disponibile.
- **Immagini**: PNG, JPEG, WebP, BMP, GIF (primo fotogramma).

## Motore video: libVLC

- **libVLC 3.0.x caricata a runtime**, non collegata in compilazione: binding minimali propri in `internal/video/vlc`, con `github.com/ebitengine/purego` (`dlopen`/`LoadLibrary` senza cgo aggiuntivo). Servono poche decine di funzioni (istanza, media, media player, drawable, adjust, eventi, stream output).
- Ricerca della libreria all'avvio, nell'ordine: cartella del pacchetto dell'app (`.app/Contents/Frameworks`, cartella dell'exe), variabile `CUEBLASTER_LIBVLC`, percorsi di sistema (`/Applications/VLC.app/Contents/MacOS/lib`, `C:\Program Files\VideoLAN\VLC`, `libvlc.so.5`). I plugin si indicano con `VLC_PLUGIN_PATH` dove serve.
- Se libVLC **non viene trovata** o ha una versione diversa da 3.0.x: l'app funziona normalmente per l'audio; le cue visive sono segnate come non disponibili, il pannello "Uscite video" spiega cosa installare, la barra di stato mostra "Video non disponibile". Lo show si apre e si salva senza perdere le cue visive.
- Un `MediaPlayer` libVLC per ogni finestra di uscita, che disegna nella finestra tramite il suo **handle nativo** (`SetNSObject` su macOS, `SetHWND` su Windows, `SetXWindow` su Linux/X11). Fyne ≥ 2.5 espone l'handle con `driver.NativeWindow.RunNative`.
- libVLC **non suona l'audio**: i media vengono aperti con `:no-audio`. Tutto l'audio passa dal nostro motore, quindi master, limiter, panico e meter valgono per tutto.
- Input di mouse e tastiera di libVLC disattivati (`SetMouseInput(false)`, `SetKeyInput(false)`): gli eventi li gestisce la finestra Fyne.
- Le immagini sono riprodotte da libVLC come media con `:image-duration=-1`: la durata la governa il player, non VLC.

### Audio dei video

1. Quando si aggiunge una cue video, in background l'audio viene **estratto** da libVLC (stream output `#transcode{acodec=s16l}:std{mux=wav,…}`, più veloce del tempo reale) in un file WAV nella **cache dei media**, nella cartella di cache dell'utente (`<UserCacheDir>/cue-blaster/media/<hash>.wav`).
2. Chiave della cache: percorso assoluto, dimensione e data del file. Limite della cache configurabile (default 5 GB, i file usati meno di recente vengono eliminati); limite e "Svuota" in **Video → Cache dei media…** (svuotando si tiene l'audio dei video dello show aperto).
3. Il file estratto è trattato come un normale file audio: pre-roll, analisi loudness, forma d'onda.
4. Finché l'estrazione non è finita, la cue mostra l'avanzamento. Se viene avviata comunque, parte il video muto e un avviso.
5. Un video **senza audio**, o una cue con "Usa l'audio del video" spento, suona una traccia silenziosa lunga quanto il video (tagliato): fade, stop e concatenazione restano quelli delle altre cue. Volume, livellamento e compressore valgono solo con l'audio del video.

### Sincronizzazione

- All'avvio di una cue video, audio (motore) e video (libVLC) partono insieme. Il video viene **pre-caricato e messo in pausa** sul primo fotogramma del punto di inizio, così il GO deve solo sbloccarlo.
- Riferimento: il **clock del motore audio**, cioè la posizione della voce corretta per la latenza di uscita del dispositivo.
- Ogni 500 ms il player confronta la posizione del video (`MediaPlayer.MediaTime`) con quella dell'audio:
  - scarto < 40 ms: nulla;
  - 40–200 ms: correzione morbida della velocità del video (±2 %) finché lo scarto rientra;
  - > 200 ms: seek del video alla posizione dell'audio. Dopo un seek il successivo aspetta almeno 2 s, poi 4, 8, fino a 16 s finché lo scarto non rientra sotto 40 ms; nell'attesa si corregge solo con la velocità. Così un decoder che non tiene il passo (CPU carica, più video insieme) non finisce in una raffica di seek che blocca il video; al massimo dell'attesa compare un avviso nel log.
- Pausa, seek e stop agiscono su entrambi.

## Finestre di uscita video

Le finestre di uscita sono definite nello show (`settings.video_outputs`) e hanno un **nome** ("Proiettore", "Ledwall"). Ogni cue visiva indica su quale finestra va; se non lo indica va sulla prima.

### Proprietà

| Proprietà     | Descrizione                                                                                       |
| ------------- | ------------------------------------------------------------------------------------------------- |
| Nome          |                                                                                                   |
| Schermo       | Schermo preferito, identificato da nome e risoluzione. Se manca all'apertura si usa lo schermo principale |
| Posizione e dimensioni | Ultima geometria in modalità finestra                                                    |
| Senza bordi   | Finestra senza decorazioni (titolo, bordi)                                                        |
| Tutto schermo | Occupa l'intero schermo su cui si trova                                                           |
| Sfondo        | Cosa mostra quando nessuna cue è attiva: nero (default) o un'immagine (es. logo)                  |
| Apri con lo show | Se aperta automaticamente al caricamento dello show (default sì)                               |
| Adattamento   | Default per le cue: `contain` (bande nere), `cover` (riempie tagliando), `stretch`                 |

### Comportamento

- **Doppio click** sulla finestra: alterna tutto schermo / finestra.
- Menu contestuale (click destro): senza bordi on/off, tutto schermo, sposta su schermo…, chiudi. Il cursore del mouse si nasconde dopo 2 s di inattività.
- **Tasti di scena** funzionano anche con il focus sulla finestra di uscita: `Spazio` (GO) ed `Esc` (panico) vengono inoltrati al player. Gli altri tasti vengono ignorati, per non modificare lo show per errore.
- Chiudere la finestra (dal sistema o dall'app) la **nasconde**: la definizione resta nello show e si può riaprire. Le cue che vi stavano andando in onda vengono fermate con il loro fade-out.
- Le modifiche di posizione, bordi e tutto schermo vengono salvate nello show.

### Un visivo per finestra, cambio via nero

Una finestra mostra **un solo visivo alla volta**. Quando una cue visiva parte su una finestra già occupata:

1. la cue precedente viene **fermata** (anche la sua traccia audio, con il suo fade-out);
2. il suo visivo va al **nero** in un tempo pari a metà del fade-in della nuova cue (minimo 0: cambio secco);
3. il nuovo visivo sale **dal nero** nell'altra metà; la traccia audio della nuova cue parte subito con il suo fade-in.

Fade-in e fade-out del visivo sono **dissolvenze al nero** con gli stessi tempi della cue, aggiornate a 60 Hz: il visivo si comporta come se ne cambiasse l'opacità su fondo nero (vedi le note di implementazione). Lo stop secco porta subito al nero.

### Inquadratura e luminosità

Ogni cue visiva (immagine o video) ha, nella sezione **Visivo** dell'inspector:

- **Inquadratura**: posizione orizzontale e verticale (% della finestra) e **zoom** (%, da 10 a 1000). Si applica dopo l'adattamento: il rettangolo del visivo adattato alla finestra viene scalato attorno al centro e spostato. Le parti fuori dalla finestra si tagliano; attorno a un visivo rimpicciolito o spostato si vede il **nero** (anche se la finestra ha un'immagine di sfondo). "Usa quella della finestra" torna al default.
- **Luminosità**: livello massimo del visivo, 0–100 % (default 100), come un'opacità su fondo nero. L'inviluppo della cue (fade-in, fade-out, pausa, cambio via nero) lavora sotto questo livello: luminosità effettiva = inviluppo × luminosità.

Ogni finestra di uscita ha un'**inquadratura predefinita** (Proprietà…), usata dalle cue che non ne hanno una propria e dallo sfondo della collezione: serve a correggere una volta per tutte un proiettore disallineato. Quella della cue **sostituisce** quella della finestra (non si sommano).

I campi di posizione e zoom si regolano anche con la **rotella** del mouse (o il trackpad) passandoci sopra: 1 % per scatto, 10 % con `Maiuscole`.

Le modifiche dall'inspector si vedono **subito** sul visivo in onda, senza dissolvenza, così si regola guardando l'uscita. Sono modifiche normali dello show: si annullano con `Cmd/Ctrl+Z` e in modalità scena l'inspector resta bloccato. Con più cue selezionate i campi diversi appaiono vuoti, come gli altri.

### Uscite specchio (M11e)

Una finestra può essere **specchio** di un'altra (`mirror_of`): mostra sempre gli stessi visivi dell'originale (cue, sfondo della collezione, sfondo della finestra), con lo stesso adattamento e la stessa inquadratura. Ha invece propri nome, schermo, geometria, bordi, tutto schermo e "apri con lo show". Esempio: lo stesso video sul proiettore e su un monitor di palco.

- Si crea con **Duplica come specchio** (pannello "Uscite video" e menu contestuale della finestra): nuova finestra "‹nome› (specchio)", aperta sullo schermo principale. In **Proprietà…** il campo "Specchio di" la rende di nuovo indipendente (con adattamento, inquadratura e sfondo dell'originale, così non cambia aspetto) o la collega a un'altra uscita; adattamento, inquadratura e sfondo sono disattivati finché è uno specchio.
- Le cue e gli sfondi delle collezioni non possono scegliere uno specchio come finestra (non compare nei menu); una cue che punta a un'uscita diventata specchio va sul suo originale.
- Uno specchio non può avere specchi: duplicando uno specchio se ne crea un altro dell'originale, e una finestra che ha specchi non può diventare a sua volta uno specchio.
- Eliminando l'originale i suoi specchi diventano uscite indipendenti, con le impostazioni dell'originale in quel momento.
- Chiudere l'originale o uno specchio ferma le cue in onda solo quando **nessuna** finestra del gruppo resta aperta.
- Ogni finestra ha il suo player libVLC, sincronizzato per conto suo sul clock audio (stessa regola dell'originale, scarto entro ~40 ms tra le due): il video viene decodificato una volta per finestra.
- Nel pannello lo specchio appare sotto il suo originale ("↳ specchio di Proiettore"), con la stessa cue in onda; "Identifica" mostra anche "specchio di …".

### Slideshow (M11f)

Una cue **slideshow** mostra in sequenza le immagini di una **cartella**, con **dissolvenza incrociata** tra un'immagine e la successiva.

**Cartella e immagini**

- La cue salva solo la **cartella** (`visual.file`, stesse regole dei percorsi degli altri file). Le immagini si leggono dalla cartella **ogni volta che la cue parte** (e all'apertura dello show e quando la si seleziona, per mostrarne numero e durata): aggiungendo o togliendo file nella cartella lo slideshow cambia senza toccare lo show.
- Si prendono i file della cartella con estensione da immagine (vedi [Formati](#formati)), **senza sottocartelle**, ignorando i file nascosti; ordine per **nome**, con i numeri in ordine naturale (`2.jpg` prima di `10.jpg`).
- Cartella mancante: la cue è "file mancante" come le altre (si ricollega con **Ricollega file mancanti** o dall'inspector). Cartella senza immagini: la cue è in errore ("nessuna immagine nella cartella") e non parte.
- Una sola immagine: resta ferma per tutta la cue, senza dissolvenze interne.

**Tempi**

| Campo | Default | Descrizione |
| ----- | ------- | ----------- |
| `slide_duration` | 5 s | Quanto resta ogni immagine, dissolvenza compresa (minimo 0,5 s) |
| `slide_crossfade` | 1 s | Durata della dissolvenza incrociata; limitata alla metà di `slide_duration`; 0 = cambio secco |
| `slide_loop` | sì | Arrivata all'ultima immagine ricomincia dalla prima |

- L'immagine *i* occupa l'intervallo `[i × slide_duration, (i+1) × slide_duration)` della posizione della cue; la dissolvenza verso la successiva occupa la **fine** del suo intervallo. La posizione è quella della voce della cue nel motore (traccia audio o traccia silenziosa, come per le immagini), quindi **pausa e "Vai a…"** funzionano come per le altre cue: dopo un salto si mostra subito l'immagine giusta, senza dissolvenza.
- **Senza audio**: con `slide_loop` la cue dura finché non viene fermata (∞ in lista); senza, dura `n × slide_duration` e poi finisce (fade-out compreso nella coda, come un'immagine a durata fissa), quindi può concatenare la successiva. Inizio e fine (taglio rapido) non si usano, come per le immagini.
- **Con audio** (`audio_file`): la durata è quella della traccia, con i suoi punti e fade; le immagini scorrono col loro tempo dall'inizio della voce. Con `slide_loop` ricominciano se finiscono prima della musica; senza, l'ultima immagine resta fino alla fine della traccia.
- Fade-in e fade-out della cue sono, come per gli altri visivi, dissolvenze **al nero** dell'intero slideshow; la luminosità e l'inquadratura della cue valgono per tutte le immagini, così come l'adattamento.
- Il cambio da o verso un altro visivo sulla stessa finestra resta **via nero** (vedi sopra).

**Dissolvenza incrociata: due player per finestra**

- **macOS**: ogni finestra di uscita (e ogni specchio) ha **due player libVLC** su due sotto-viste sovrapposte nello stesso contenitore nero, grandi uguali e con la stessa inquadratura. Uno mostra l'immagine corrente; l'altro ha già caricata la successiva, invisibile. Durante la dissolvenza le opacità delle due viste si calcolano perché ognuna valga sul nero la sua parte: la corrente `L·(1−x)`, la successiva `L·x`, dove `L` è la luminosità del visivo (inviluppo × luminosità della cue) e `x` l'avanzamento. Con la seconda vista sopra la prima: `a₂ = peso della seconda`, `a₁·(1−a₂) = peso della prima`; così la somma è esatta anche durante un fade o con la luminosità sotto il 100 %. Finita la dissolvenza l'immagine resta nel player che la mostra e quello libero carica la successiva: i ruoli si scambiano senza ricaricare nulla.
- **Windows e X11**: le finestre figlie non si fondono in trasparenza, quindi il cambio d'immagine avviene **via nero** in `slide_crossfade` (metà a scendere, metà a salire), con un solo player e il filtro di luminosità di libVLC, come in M11f-1. L'inspector lo segnala sotto i campi ("Su questo sistema il cambio d'immagine passa dal nero").
- Il secondo player nasce insieme al primo quando si apre la finestra (la seconda vista va creata dal thread della UI, e il gestore dei visivi non deve aspettarla) e resta fermo, a vista trasparente, finché non va in onda uno slideshow; gli altri visivi usano solo il primo. Quando lo slideshow lascia la finestra il secondo player si ferma.

**Interfaccia**

- **Aggiungi slideshow…** (menu Modifica, accanto ad "Aggiungi cartella…", e pulsante **Slideshow…** sopra la lista): si sceglie una cartella; nasce una cue slideshow chiamata come la cartella, dopo la cue selezionata, sulla prima finestra (che viene creata se non ce ne sono, come per la prima immagine). Trascinando una cartella nella lista si continua ad aggiungerne i file uno per uno.
- In lista: icona dello slideshow e durata (∞ in loop senza audio, `n × slide_duration` senza loop).
- Inspector, sezione **Slideshow** (titolo della sezione Visivo quando la selezione è fatta solo di slideshow): cartella con il numero di immagini, **Cambia cartella…**, **Per immagine**, **Dissolvenza**, **Ricomincia alla fine**; poi finestra, adattamento, inquadratura e luminosità come per gli altri visivi. Selezionando uno slideshow la cartella si rilegge, così numero e durata sono aggiornati. Le modifiche ai tempi valgono dal vivo per l'immagine mostrata (ricalcolata dalla posizione); la durata di uno slideshow senza loop già in onda cambia al prossimo avvio.
- **Avanti e indietro a mano**: nel pannello "In riproduzione" la riga di uno slideshow ha i pulsanti **⏮ Indietro** e **⏭ Avanti** accanto a pausa e stop. Premuti, mettono la cue **in pausa** (lo scorrimento automatico si ferma) e passano all'immagine precedente o successiva con la stessa dissolvenza del cambio automatico. **Pausa** di nuovo riprende lo scorrimento automatico **dall'immagine mostrata**, con il suo tempo pieno.
  - Si parte dall'immagine che si vede: durante una dissolvenza, da quella che sta arrivando se ha già superato la metà.
  - Con "Ricomincia alla fine" si gira in tondo (avanti dall'ultima va alla prima); senza, ci si ferma alla prima e all'ultima.
  - Senza audio il salto sposta la posizione della voce all'inizio dell'immagine scelta (come "Vai a…"): la durata della cue e la sua fine restano coerenti. In pausa la cue non finisce da sola, quindi resta finché non la si ferma o la si riprende.
  - Con audio la musica non si sposta (resta in pausa con la cue): cambia solo l'immagine, e alla ripresa le immagini proseguono da quella scelta.
  - Scorciatoie, MIDI e OSC: le azioni globali **Slideshow: avanti / indietro** (senza tasto di default, mappabili in Scorciatoie e nei comandi globali MIDI) e gli indirizzi OSC `/slideshow/next`, `/slideshow/prev` agiscono sull'**ultimo slideshow avviato** tra quelli in riproduzione.
- Una cue slideshow può avere un file audio: **Aggiungi audio…** nell'intestazione dell'inspector, come per le immagini. Su una cue audio, **Slideshow…** nella sezione Immagine la rende uno slideshow + audio. Un'immagine non diventa slideshow dall'inspector: si crea una cue nuova.

⏭ Fase 2: slideshow come sfondo della collezione; ordine casuale; tempo per immagine calcolato sulla durata della musica; sottocartelle; effetti di movimento (Ken Burns).

### Sfondo della collezione

Ogni collezione può avere uno **sfondo**: un'immagine o un video (in loop, muto, non sincronizzato con nessun audio), su una finestra di uscita (default la prima). Si imposta dal menu contestuale della collezione (**Sfondo…**: file, finestra, togli); se lo show non ha finestre ne crea una, come la prima cue visiva.

- Si vede sulla sua finestra quando la collezione è quella **attiva** (selezionata nella barra laterale) e sulla finestra non c'è nessuna cue visiva. Cambiando collezione cambia lo sfondo (o si torna a quello della finestra).
- Vince sullo sfondo della finestra (Proprietà…), che resta sotto quando la collezione non ne ha.
- Nel gestore dei visivi è un visivo di fondo con priorità minima: una cue visiva che parte lo porta al nero (metà del suo fade-in) e sale; quando la cue finisce lo sfondo risale dal nero in 0,5 s. Il pannello "Uscite video" non lo conta come "in onda".
- Su un sistema senza libVLC lo sfondo della collezione non si vede.

⏭ Fase 2: inquadratura animata (spostamenti e zoom nel tempo), rotazione, correzione trapezoidale; dissolvenza incrociata tra due cue visive diverse (i due player per finestra ci sono dalla M11f, solo per lo slideshow), livelli sovrapposti (logo sopra video), audio esterno su video.

## Pannello "Uscite video"

Sezione dell'app per tenere traccia delle finestre di uscita: una scheda nella barra laterale, accanto alle collezioni (vedi [05](05-interfaccia.md)).

Per ogni finestra definita nello show:

| Colonna/azione            | Descrizione                                                                                  |
| ------------------------- | -------------------------------------------------------------------------------------------- |
| Stato                     | Aperta / nascosta; icona per tutto schermo e senza bordi                                     |
| Nome e schermo            | Es. "Proiettore — HDMI-1 1920×1080"                                                          |
| In onda                   | Cue visiva attiva, con avanzamento; miniatura ⏭ Fase 2                                       |
| **Apri / Chiudi**         | Mostra o nasconde la finestra                                                                |
| **Porta qui**             | Esce dal tutto schermo e porta la finestra, a dimensione ridotta, sullo **schermo dell'app**: utile se è finita su uno schermo che non si vede più o è stato scollegato |
| **Identifica**            | Mostra per 3 s nome della finestra e schermo in grande su ogni finestra di uscita             |
| **Duplica come specchio** | Crea una finestra specchio di questa (M11e)                                                  |
| Senza bordi / Tutto schermo | Interruttori                                                                               |
| Schermo                   | Menu con gli schermi disponibili: sposta la finestra (e la mette a tutto schermo se lo era)  |
| Aggiungi / Rinomina / Elimina | Gestione delle finestre definite nello show                                              |

Quando uno schermo viene scollegato, le finestre che vi si trovavano vengono **portate sullo schermo principale** in modalità finestra, e compare un avviso.

## Note di implementazione

- **Traccia delle immagini**: una cue immagine senza audio suona nel motore una **clip silenziosa** lunga `image_duration` (24 h se `null`). Così fade, stop, stop secco, panico, pausa, GO e concatenazione funzionano come per le cue audio, senza logica a parte; nella lista e nel pannello "In riproduzione" la durata è `∞`. Le cue senza audio non si livellano e non hanno compressore, volume, loop né taglio.
- **Luminosità = inviluppo della voce**: il motore pubblica per ogni voce la posizione nella dissolvenza (0…1, lineare nel tempo); il gestore dei visivi (`internal/video`, 60 Hz) la usa come luminosità. Fade-in, fade-out, fade a fine cue, panico e pausa del visivo seguono quindi esattamente l'audio. Lo stop secco finisce la voce: il player si ferma e la finestra torna al suo sfondo.
- **Inquadratura**: libVLC 3 sa solo tagliare il video, non spostarlo né rimpicciolirlo nella finestra. Il player disegna quindi in una **sotto-vista** della finestra di uscita (`NSView` figlia della content view su macOS, finestra figlia `WS_CHILD` su Windows, sotto-finestra X11), che il gestore sposta e ridimensiona: il rettangolo della sotto-vista è quello della finestra scalato di `zoom` attorno al centro e spostato di `x·L, y·A`; dentro, libVLC applica l'adattamento come prima. Uno zoom oltre il 100 % fa la sotto-vista più grande della finestra, che la taglia. Il fondo della finestra è nero mentre c'è un visivo.
- **Luminosità e dissolvenze**: il gestore moltiplica l'inviluppo per la luminosità della cue. Su **macOS** il risultato è l'opacità della vista del video sopra il contenitore nero (`alphaValue`): esatta per ogni contenuto, fatta dal compositore, e il filtro di libVLC resta spento (i fotogrammi decodificati in hardware vanno diretti allo schermo). Su **Windows e X11** le finestre figlie non hanno un'opacità utilizzabile con il video e si usa il filtro `adjust` di libVLC, ma non con la sola luminosità: quella sottrae una costante alla luma, schiaccia le ombre sul nero (contorni) e lascia la crominanza piena. Si usano contrasto k e una luminosità che compensa, così che Y' = 16 + k·(Y−16) (scala attorno al nero del range video), e saturazione k; a k = 0 la luma va a 0. È esatto in decodifica software; con la decodifica hardware libVLC può usare un'altra implementazione del filtro, da verificare sul campo. `Core.Visuals()` riporta inquadratura effettiva (della cue o della finestra) e luminosità, così le modifiche dall'inspector arrivano al prossimo tick (60 Hz).
- **Specchi**: il nucleo continua a ragionare solo sugli originali (un visivo per finestra, cue che si fermano); il gestore dei visivi riceve la mappa specchio → originale e su ogni specchio riproduce quello che va sull'originale, pre-caricamento compreso.
- **Un visivo per finestra**: lo decide il nucleo (all'avvio di una cue visiva ferma, con il loro fade-out, le altre cue visive sulla stessa finestra; `Core.Visuals()` riporta le cue visive attive con un numero d'ordine). Il cambio via nero lo fa il gestore dei visivi: il precedente va al nero in metà del fade-in del nuovo, il nuovo sale nell'altra metà, poi conta l'inviluppo della sua voce. Una cue che si sta fermando non torna in onda.
- **Slideshow a mano**: il nucleo tiene per ogni slideshow in onda uno spostamento (secondi aggiunti alla posizione della voce per scegliere l'immagine, usato solo con l'audio) e, durante un cambio a mano, l'immagine di partenza con l'istante del cambio: la dissolvenza a mano va sull'orologio del sistema, perché la voce è in pausa. Il gestore dei visivi riceve come sempre corrente, successiva e avanzamento.
- **Slideshow (M11f)**: il nucleo legge la cartella (`show.SlideshowImages`) all'avvio della cue e tiene l'elenco nella voce; `Core.Visuals()` riporta per uno slideshow l'immagine corrente, la successiva e l'avanzamento della dissolvenza (0…1), calcolati dalla posizione della voce: il gestore dei visivi non ha un suo orologio, così pausa e salti restano coerenti con l'audio. Su macOS il gestore tiene per ogni uscita due player: per ogni tick sa quale ha l'immagine corrente e quale la successiva (caricandole se mancano, es. dopo un salto) e divide la luminosità tra le due viste (vedi sopra); il renderer di un'immagine non deve sincronizzarsi con nulla. La seconda vista è in `winctl.VideoView` (`Handle2`, `SetOpacity2`), solo dove `winctl.Fades`.
- **Tutto schermo "da proiettore"**: non si usa il tutto schermo nativo (su macOS crea uno Space, anima e con "Spazi separati" disattivato oscura gli altri schermi, compreso quello dell'operatore). La finestra diventa senza bordi, grande quanto lo schermo e, su macOS, sopra barra dei menu e Dock (`winctl.SetFullscreen`); su X11 si aggiunge `_NET_WM_STATE_FULLSCREEN`.
- **Stato delle finestre**: schermo, geometria, bordi e tutto schermo si salvano nello show (`SetVideoOutputWindow`) ma non entrano nella cronologia e si possono cambiare anche in modalità scena. La geometria si salva solo quando la finestra viene spostata o ridimensionata (controllo ogni secondo), non quando l'app la posiziona all'apertura. Nome, adattamento, sfondo e "apri con lo show" sono modifiche normali, annullabili.
- **Cue video**: la traccia è l'audio estratto (o il silenzio, vedi sopra); l'analisi (durata, loudness, forma d'onda) si basa su dimensione e data del **video**, così rigenerare la cache non rende vecchie le misure. Senza libVLC una cue video è "non disponibile" (`StatusUnavailable`), a meno che il suo audio sia già nella cache: allora suona, a finestra nera, come le immagini.
- **Posizione del video**: libVLC aggiorna `get_time` a scatti (circa ogni 500 ms). Il gestore la interpola: ultimo valore + tempo trascorso da quando è cambiato (per la velocità corrente); il primo valore dopo un caricamento, un salto o una ripresa non conta. Il confronto con l'audio usa la posizione della voce meno la latenza dell'uscita, stimata in due buffer del dispositivo.
- **Pre-caricamento**: la cue video sotto il playhead di una collezione viene pre-caricata sulla sua finestra se questa è libera e **senza immagine di sfondo** (il video in pausa al nero coprirebbe lo sfondo); al GO basta sbloccarla. Senza pre-caricamento il video parte con 100 ms di anticipo sulla posizione dell'audio (il tempo di avvio di libVLC) e la sincronia corregge il resto. Misurato su macOS: pre-caricato lo scarto resta sotto 20 ms; a freddo ~40 ms, rientrato con la velocità corretta in 2–3 s.
- **Thread della UI**: il gestore tiene il suo lock durante chiamate a libVLC che possono durare decine di ms (`set_media`, `stop`) e su macOS la creazione dell'uscita video di libVLC aspetta il thread principale. Le letture della UI ad alta frequenza (cue in onda, 30 Hz; latenza, 1 Hz) quindi non passano dal lock (copia atomica), altrimenti UI e video si bloccherebbero a vicenda.
- **Diagnostica**: con `CUEBLASTER_SYNCLOG=1` ogni controllo di sincronia finisce nel log (posizioni, scarto, velocità); `CUEBLASTER_VLC_OPTS` aggiunge opzioni ai media di libVLC (es. `:file-caching=50`) per le prove sul campo; `CUEBLASTER_VLC_VERBOSE=1` manda il log di libVLC su stderr (moduli usati, errori di decodifica).
- **libVLC si carica in background** all'avvio (la prima volta la scansione dei plugin richiede qualche secondo); finché non è pronta le finestre mostrano lo sfondo.
- **Sopra al video** libVLC disegna in una sua vista: il menu contestuale e la scritta di "Identifica" di Fyne si vedono solo quando non c'è un visivo in onda. "Identifica" sul video usa il marquee di libVLC; i comandi restano sempre disponibili dal pannello "Uscite video".
- Coordinate di `winctl`: globali con origine in alto a sinistra dello schermo principale, in punti su macOS e in pixel su Windows e X11. La geometria salvata è relativa allo schermo.

## Distribuzione

- **Versione fissata**: VLC 3.0.24, scaricata da `download.videolan.org` con checksum SHA-256 verificato (`scripts/fetch-vlc.sh`): DMG universale (arm64 + x86_64) su macOS, 7z a 64 bit su Windows.
- **Plugin ridotti**: `scripts/bundle-vlc.sh` copia `libvlc`, `libvlccore` e i soli plugin elencati in `scripts/vlc-plugins.txt` (77 su 337 su macOS: 33 MB invece di 88 per una sola architettura, 73 MB universali). La lista viene dal log di libVLC (`CUEBLASTER_VLC_VERBOSE=1`) su tutti i formati di video e immagine, l'estrazione dell'audio, la luminosità, il marquee e lo snapshot. Esclusi i decoder sotto GPL (`faad`, `mad`, `a52`): AAC, MP3 e AC3 li decodifica `avcodec`. Accanto alla libreria va un `VLC-NOTICE.txt` (LGPL, dove trovare i sorgenti).
- **macOS**: in `Cue Blaster.app/Contents/Frameworks` (libreria e `plugins/`); ogni dylib viene rifirmata ad-hoc prima della firma del bundle (su Apple Silicon il codice non firmato non si carica). Verificato sul pacchetto: tutti i formati in arm64 e, con Rosetta, in x86_64 (dove la prima apertura di libVLC richiede ~12 s).
- **Windows**: lo zip contiene la cartella `Cue Blaster` con l'exe e `vlc/` (libreria e `plugins/` per categoria); il caricatore la cerca accanto all'exe.
- **Linux**: nessuna libVLC nel pacchetto, si usa quella del sistema (`libvlc5`, `vlc-plugin-base`).
- Senza cache dei plugin (`plugins.dat`) libVLC li legge tutti all'avvio: con la lista ridotta il caricamento è più breve. Il caricamento resta in background.
- **Avvio di un video**: vicino all'inizio del file (sotto 0,5 s) si parte senza salto: su alcuni contenitori (MPEG-TS) un salto supera il primo fotogramma chiave e il video resta nero fino al successivo.

## Note tecniche e rischi

- **Fyne non gestisce schermi e posizione delle finestre**: per elencare gli schermi, spostare e ridimensionare le finestre e togliere o rimettere i bordi serve un piccolo pacchetto nativo per sistema operativo (`internal/winctl`):
  - macOS: `NSScreen`, `NSWindow setFrame/styleMask`;
  - Windows: `EnumDisplayMonitors`, `SetWindowPos`, `SetWindowLong`;
  - Linux/X11: XRandR e `_MOTIF_WM_HINTS`.
- **Wayland**: libVLC 3 non disegna in una superficie Wayland esterna. Su Linux le finestre di uscita richiedono X11 (anche XWayland). Da documentare.
- **Distribuzione**: libVLC con i plugin necessari è inclusa nel pacchetto per macOS e Windows; su Linux si usa il pacchetto di sistema (vedi [Distribuzione](#distribuzione)).
- **Caricamento a runtime**: la compilazione non richiede gli header né la libreria di VLC, quindi CI e sviluppo dell'audio non dipendono da VLC. I binding vanno tenuti allineati all'ABI di libVLC 3.0.x (verifica della versione con `libvlc_get_version` all'avvio).
- I rischi principali (disegno nell'handle di una finestra Fyne sui tre sistemi, eventi del mouse sopra l'area video, senza bordi e tutto schermo su più schermi) vanno verificati con un **prototipo in M0**, prima di consolidare l'architettura.
