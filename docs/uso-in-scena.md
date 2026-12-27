# Uso in scena

## Prima di andare in scena

- [ ] Show salvato, aperto dalla sua cartella, nessuna cue rossa (file mancante o danneggiato).
- [ ] **Audio → Dispositivo di uscita** sulla scheda giusta; **Tono di prova** arriva all'impianto.
- [ ] Volume della sala (**Sala**, in basso) regolato con l'impianto acceso.
- [ ] Le cue sono livellate (sezione **Loudness** dell'inspector) e i tagli ascoltati.
- [ ] Playhead sulla prima cue di ogni collezione che userai con GO.
- [ ] Con immagini o video: finestre di uscita sugli schermi giusti e a tutto schermo (vedi [Immagini e video](immagini-e-video.md#in-scena)).
- [ ] **Riproduzione → Blocca modifiche** attivo.
- [ ] Sul computer: notifiche disattivate (modalità Non disturbare), stop della sospensione e dello screensaver, altre app chiuse, alimentatore collegato.

## Modalità scena

**Riproduzione → Blocca modifiche** impedisce di modificare per sbaglio lo show durante lo spettacolo: niente modifiche alle cue, eliminazioni, trascinamenti, annulla. Restano attivi tutti i comandi di riproduzione, il volume della sala e il salvataggio. Nel titolo compare 🔒 e nella barra in basso "SCENA". Non si salva nello show: alla riapertura è spento.

## GO e playhead

Il **playhead** (riga con bordo blu) indica la prossima cue di ogni collezione. **GO** (`Spazio` o il pulsante verde) la avvia e passa alla successiva. Accanto al pulsante si legge quale cue partirà.

- `Shift+↑/↓` sposta il playhead; `Shift+Invio` lo porta sulla cue selezionata; anche un click sul margine sinistro della riga.
- GO su una cue già in riproduzione la fa ripartire (la vecchia sfuma).
- Le cue concatenate partono da sole (a fine cue, oppure insieme alla precedente): con GO lanci solo la prima della catena e il playhead salta le cue già partite.
- Se una cue non può partire (file mancante o danneggiato) il playhead avanza comunque, con un avviso: lo spettacolo non si blocca.

## File danneggiati

Se un file audio è rovinato (scaricato a metà, copiato male, disco difettoso), l'app non si blocca:

- se il file non si legge, la cue diventa rossa con ✕ e non parte;
- se parte ma a metà si interrompe o resta senza suono per 2 secondi, la cue si ferma da sola con un avviso;
- anche l'analisi del loudness, se trova un file rovinato o ci mette troppo, passa alle altre cue.

In tutti questi casi la cue resta segnata come **danneggiata** (rossa, ✕): un GO non la rilancia per sbaglio. Sostituisci il file (o ricodificalo con un altro programma): appena il file cambia, la cue riparte normalmente. Il segno si toglie anche riaprendo lo show.

Per scoprirli prima dello spettacolo: **Strumenti → Analizza loudness › Tutto lo show** legge tutti i file per intero e segna quelli rovinati.

## Avvio diretto

Si possono lanciare cue fuori sequenza, anche più insieme: seleziona la cue e premi `Invio` (avvia, o ferma se sta suonando), oppure fai doppio click. Utile per effetti e stacchi improvvisati.

## Fermare

| Tasto                 | Azione                                                          |
| --------------------- | --------------------------------------------------------------- |
| `S`                   | Stop della cue selezionata, con il suo fade-out                  |
| `Shift+S`             | Stop secco della cue selezionata                                 |
| `P` / `Shift+P`       | Pausa / riprendi la cue selezionata / tutte                      |
| `Esc`                 | **Stop tutto**: tutte le cue sfumano col fade di panico          |
| `Esc` due volte (entro 1 s) | **Stop secco di tutto**: silenzio immediato               |

Gli stessi comandi sono nella barra in basso, accanto a GO: **■** ferma tutto con il fade di panico, **✕** ferma tutto subito (panico). Passando sopra un pulsante della barra compare il suo nome con la scorciatoia assegnata.

Subito dopo ci sono due pulsanti azzurri, per fermare solo una parte di quello che va:

- **riquadro con la nota**: ferma solo le cue audio. Immagini e video restano in onda;
- **schermo con la videocamera**: ferma solo le cue con immagini o video (anche un'immagine con la sua musica).

Ogni cue sfuma con il suo fade-out. Non hanno un tasto di default: puoi assegnarne uno in **Impostazioni → Scorciatoie**, un tasto MIDI in **Controllo esterno**, oppure usare OSC (`/stop/audio`, `/stop/visual`).

`Esc` funziona sempre, anche mentre stai scrivendo in un campo. Uno stop annulla la concatenazione: la cue successiva non parte.

## Il pannello "In riproduzione"

Mostra tutte le cue che suonano, di tutte le collezioni: tempo trascorso e mancante, stato (fade, loop, pausa), meter e pulsanti pausa/stop/stop secco. Cliccando o trascinando sulla barra di avanzamento la cue salta in quel punto; passando col mouse vedi il minutaggio prima di cliccare. Con il compressore acceso c'è anche la riduzione ("rid."). Gli slideshow hanno in più **⏮** e **⏭** per passare a mano all'immagine precedente o successiva (vedi [Immagini e video](immagini-e-video.md#slideshow)).

## Volume della sala e limiter

Il cursore **Sala** è il volume generale (anche `Cmd/Ctrl+↑/↓`, ±1 dB, o la rotella del mouse sopra il cursore, 1 dB per scatto). Accanto c'è il meter dell'uscita: il rettangolo a destra si accende in rosso se il segnale tocca il massimo.

Il **limiter** (acceso di default) impedisce che la somma di più cue superi −1 dBFS e distorca. L'indicatore **LIM** mostra quanto sta lavorando:

- una barra che si muove ogni tanto sui picchi è normale;
- se compare l'avviso giallo **"LIM: abbassa il master"**, il limiter sta schiacciando il suono da più di un secondo: abbassa il volume della sala (o della cue) e alza l'amplificatore.

Si spegne in **Show → Impostazioni dello show…**, ad esempio se a valle c'è già un limiter sul mixer.

## Preascolto in cuffia

Con una seconda uscita audio (una scheda USB, l'uscita cuffie del computer) puoi ascoltare le cue senza mandarle in sala. Si attiva in **Impostazioni → Audio → Preascolto in cuffia**, scegliendo un dispositivo diverso da quello della sala; resta attivo anche alle aperture successive.

- Nella barra in basso compare la riga **Cuffia**, con il suo volume (anche `Cmd/Ctrl+Shift+↑/↓` o la rotella) e il suo meter.
- **Avvia in cuffia** (`Alt+Invio`, menu contestuale o il pulsante nell'inspector) suona la cue selezionata solo in cuffia; di nuovo la ferma. Non sposta il playhead, non fa partire le cue concatenate e non ferma nulla in sala. Nel pannello "In riproduzione" queste voci hanno l'icona della cuffia.
- **Ascolta inizio / fine** suonano in cuffia invece che in sala.
- **Ascolta sala** manda in cuffia anche quello che sta suonando in sala (con un piccolo ritardo, circa 40 ms): utile se sei lontano dalle casse o in regia chiusa.
- **Stop tutto**, lo stop secco di tutto e i due stop azzurri (audio, immagini e video) fermano anche la cuffia.

## Se qualcosa va storto

- **Il suono si interrompe o scatta**: alza il buffer (**Audio → Buffer**, 1024) e chiudi le altre app. La barra di stato conta i "ritardi driver".
- **La scheda audio si scollega**: l'audio passa all'uscita predefinita e compare un avviso; ricollegala e sceglila di nuovo da **Audio → Dispositivo di uscita**.
- **L'app si chiude**: riaprila; propone il salvataggio di recupero delle modifiche non salvate.

## Scorciatoie

Queste sono quelle di default: si cambiano in **Impostazioni → Scorciatoie** (vedi [Impostazioni](impostazioni.md#scorciatoie)).

| Tasto                     | Azione                                   |
| ------------------------- | ---------------------------------------- |
| `Spazio`                  | GO                                       |
| `Invio`                   | Avvia / ferma la cue selezionata         |
| `Alt+Invio`               | Avvia / ferma in cuffia                  |
| `↑` / `↓`                 | Selezione precedente / successiva        |
| `Shift+↑/↓`               | Sposta il playhead                       |
| `Shift+Invio`             | Playhead sulla cue selezionata           |
| `S` / `Shift+S`           | Stop / stop secco della cue selezionata  |
| `P` / `Shift+P`           | Pausa cue / pausa tutto                  |
| `Esc` / `Esc Esc`         | Stop tutto / stop secco di tutto         |
| `Cmd/Ctrl+↑/↓`            | Volume della sala ±1 dB                  |
| `Cmd/Ctrl+Shift+↑/↓`      | Volume della cuffia ±1 dB                |
| `Cmd/Ctrl+1…9`            | Collezione N                             |
| `I` / `O`                 | Inizio / fine alla posizione corrente    |
| `Alt+I` / `Alt+O`         | Azzera inizio / fine                     |
| `Alt+↑/↓`                 | Sposta la cue                            |
| `Cmd/Ctrl+S` / `O` / `N`  | Salva / apri / nuovo show                |
| `Cmd/Ctrl+Shift+,`        | Impostazioni dello show                  |
| `Cmd/Ctrl+,`              | Impostazioni dell'app                    |
| `Cmd/Ctrl+Shift+L`        | Livella…                                 |
| `Cmd/Ctrl+Shift+V`        | Pannello Uscite video                    |
| `Cmd/Ctrl+Alt+H`          | Porta qui tutte le finestre di uscita    |
| `Cmd/Ctrl+Z` / `Shift+Z`  | Annulla / ripeti                         |
