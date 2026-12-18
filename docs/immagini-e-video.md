# Immagini e video

Immagini e video sono cue come le altre: stanno nelle collezioni, partono con GO o con un click, hanno fade, concatenazione e stop. In più vengono mostrati in una **finestra di uscita**, da mettere sul proiettore, sul ledwall o su un secondo schermo.

## Tipi di cue

| Cue                | Come si crea                                                  | Quanto dura                                                    |
| ------------------ | ------------------------------------------------------------- | -------------------------------------------------------------- |
| **Immagine**       | Aggiungi un file PNG, JPEG, WebP, BMP o GIF                    | La **durata** scelta nell'inspector, o finché non la fermi (∞) |
| **Immagine + audio** | Su una cue audio: **Aggiungi immagine…** nell'inspector. Su una cue immagine: **Aggiungi audio…** | Quanto la traccia audio                       |
| **Video**          | Aggiungi un file MP4, MOV, MKV, WebM, AVI, MPG, MTS, WMV, OGV   | Quanto il video (con inizio e fine del taglio rapido)          |

Nella lista un'icona distingue immagini, immagini con audio e video.

- **Fade**: il fade-in sale dal nero, il fade-out scende al nero, con gli stessi tempi dell'audio. Pausa, stop e panico valgono anche per l'immagine.
- **Slideshow**: immagini con una durata e **Avvia la successiva a fine cue**.
- **Audio dei video**: viene estratto in background quando aggiungi il video (la cue mostra "Estrazione audio …%", di solito pochi secondi). Da lì in poi è una traccia come le altre: volume, livellamento, compressore, taglio e forma d'onda. Per un video da tenere muto togli **Usa l'audio del video**. Se avvii un video prima che l'estrazione sia finita parte muto, con un avviso.
- **Adattamento**: *contain* mostra tutta l'immagine con bande nere, *cover* riempie la finestra tagliando i bordi, *stretch* la deforma. Di default vale quello della finestra.
- **Posizione e zoom**: spostano e ridimensionano il visivo nella finestra, dopo l'adattamento. La posizione è in % della finestra (X verso destra, Y verso il basso, da −100 a 100), lo zoom va da 10 a 1000 %. Sopra il 100 % le parti fuori dalla finestra si tagliano; sotto, attorno al visivo resta il nero. Finché non li cambi vale l'inquadratura della finestra; **Usa quella della finestra** ci torna.
- **Luminosità**: il livello massimo del visivo (100 % = pieno). Fade, pausa e cambio via nero lavorano sotto questo livello: una cue al 60 % sale fino al 60 % e scende da lì.

Posizione, zoom e luminosità si vedono **subito** sul visivo in onda: regolali guardando l'uscita. Sui campi di posizione e zoom funziona anche la **rotella** del mouse (o il trackpad): 1 % per scatto, 10 % tenendo premuto `Maiuscole`; sul cursore della luminosità 5 % per scatto. Come le altre modifiche si annullano con `Cmd/Ctrl+Z`.

Il consiglio per i video: **H.264 in MP4** è il formato più leggero da decodificare; il ProRes va bene ma pesa molto sul disco.

## Finestre di uscita

La prima cue visiva crea la finestra "Uscita 1". Le finestre si gestiscono nella scheda **Uscite video** della barra laterale (`Cmd/Ctrl+Shift+V`), che per ognuna mostra se è aperta, lo schermo, ⛶ se è a tutto schermo, ▢ se è senza bordi e cosa è in onda.

- L'icona a forma di occhio apre o chiude la finestra; `+` ne aggiunge una (ad esempio "Proiettore" e "Ledwall").
- Il menu **⋯** contiene: **Porta qui**, **Identifica**, **Senza bordi**, **Tutto schermo**, **Sposta su schermo**, **Duplica come specchio**, **Proprietà…** (nome, specchio di, adattamento, sfondo, inquadratura, apri con lo show) ed **Elimina**.
- Nell'inspector, **Finestra** sceglie dove va la cue.

Sulla finestra di uscita:

- **doppio click** alterna tutto schermo e finestra; il click destro apre lo stesso menu;
- il puntatore del mouse si nasconde dopo 2 secondi;
- funzionano solo `Spazio` (GO), `Esc` (stop tutto) e i tasti di pausa e degli altri stop di tutto (stop secco, stop audio, stop visivi), se li hai assegnati: gli altri tasti vengono ignorati, per non modificare lo show per errore;
- chiuderla la nasconde e ferma le cue che vi erano in onda.

Una finestra mostra **un visivo alla volta**: se parte una cue sulla stessa finestra, quella precedente si ferma e l'immagine passa per il nero (metà del fade-in della nuova per scendere, metà per salire).

L'**inquadratura** in **Proprietà…** (posizione e zoom) vale per tutte le cue della finestra che non ne hanno una propria, e per lo sfondo della collezione: serve ad esempio ad allineare una volta per tutte un proiettore che non centra lo schermo. **Centra** la azzera.

Lo **sfondo** (in **Proprietà…**) è quello che si vede quando non c'è niente in onda: nero, o un'immagine come il logo dell'evento.

Anche ogni **collezione** può avere il suo sfondo, un'immagine o un **video in loop** (senza audio): tasto destro sulla collezione → **Sfondo…**, scegli il file e la finestra. Si vede quando quella collezione è selezionata e non c'è nessuna cue visiva in onda, al posto dello sfondo della finestra: ad esempio un loop per l'atto 1 e il logo dello sponsor per l'intervallo. Cambiando collezione cambia lo sfondo.

### Specchi

Per mostrare la stessa cosa su due schermi (ad esempio il proiettore e un monitor sul palco) usa **Duplica come specchio**: nasce "‹nome› (specchio)", che mostra sempre quello che va sull'originale (cue, sfondo della collezione, sfondo della finestra), con lo stesso adattamento e la stessa inquadratura. Schermo, posizione, bordi, tutto schermo e "apri con lo show" sono invece suoi.

- Nel pannello lo specchio sta sotto l'originale, con "↳ specchio di …" e la stessa cue in onda.
- Le cue si mandano all'originale: gli specchi non compaiono nel menu **Finestra** dell'inspector né in quello dello sfondo della collezione.
- In **Proprietà…**, **Specchio di** collega una finestra a un'altra o la rende di nuovo indipendente (tiene l'aspetto che aveva). Una finestra che ha già degli specchi non può diventare uno specchio.
- Chiudere l'originale o uno specchio ferma le cue in onda solo se si chiude l'ultima finestra aperta del gruppo.
- Eliminando l'originale, i suoi specchi diventano finestre indipendenti con le sue impostazioni.
- Ogni finestra decodifica il video per conto suo: due finestre pesano il doppio sul computer.

Posizione, schermo, bordi e tutto schermo delle finestre si salvano nello show: alla riapertura tornano dove le avevi lasciate (se lo schermo c'è ancora).

## In scena

- **Identifica** (pannello o menu **Video**) scrive per 3 secondi il nome di ogni finestra su di essa: utile per capire quale finestra è su quale proiettore.
- **Porta qui** (`Cmd/Ctrl+Alt+H` per tutte) riporta le finestre, rimpicciolite, sullo schermo dell'app: serve se una finestra è finita su uno schermo spento o scollegato.
- Se uno schermo viene scollegato, le sue finestre tornano da sole sullo schermo principale e compare un avviso.

Prima dello spettacolo:

- [ ] Finestre aperte sugli schermi giusti (**Identifica**), a tutto schermo.
- [ ] Ogni cue video provata almeno una volta sul proiettore.
- [ ] Nessuna cue in "Estrazione audio".
- [ ] Sospensione e screensaver disattivati anche per gli schermi esterni.

## La cache dei media

L'audio estratto dai video sta nella cartella di cache dell'utente, non accanto allo show: copiando lo show su un altro computer viene estratto di nuovo, da solo. **Video → Cache dei media…** mostra lo spazio occupato, il limite (default 5 GB, oltre si eliminano i file usati meno di recente) e permette di svuotarla.

## Se il video non c'è

Immagini e video sono mostrati da **libVLC**, inclusa nei pacchetti per macOS e Windows. Su Linux va installata (vedi [Installazione](installazione.md#linux)). Senza libVLC l'app funziona per l'audio: il pannello **Uscite video** spiega cosa installare, le cue video sono segnate "Video non disponibile" e le finestre di uscita restano nere.
