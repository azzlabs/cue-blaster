# 05 — Interfaccia

Ispirata a VLC: finestra unica, menu in alto, lista al centro, barra di trasporto in basso. Pensata per l'operatore in scena: elementi principali grandi, stato leggibile a distanza, tutto comandabile da tastiera.

## Layout

```
┌────────────────────────────────────────────────────────────────────────────────────┐
│ Show  Modifica  Riproduzione  Audio  Video  Strumenti  Aiuto                       │  menu
├──────────────┬──────────────────────────────────────────────────┬──────────────────┤
│[Coll.][Video]│  Atto 1                                [+ File]  │ INSPECTOR        │
│ COLLEZIONI   │                                                  │                  │
│ ▸ Atto 1  ●2 │ ┌──┬────┬──────────────┬──────┬─────┬────┬────┬──┐│ Apertura         │
│   Atto 2     │ │▶ │ #  │ Nome         │ Dur. │ Vol │ In │Out │↓ ││ file: apertura…  │
│   Effetti ●1 │ ├──┼────┼──────────────┼──────┼─────┼────┼────┼──┤│ ┌──────────────┐ │
│   Sala       │ │  │ 1  │ Apertura  ▓▓▓▓░░ 1:12/3:40 │ −3  │ 0  │ 3  │↓ ││ │ ∿∿ waveform ∿│ │
│              │ │▸ │ 2  │ Ingresso coro│ 2:05 │  0  │ 1  │ 2  │  ││ └──────────────┘ │
│              │ │  │ 3  │ Temporale    │ 0:48 │ +2  │ 0  │ 4  │  ││ Volume  ──●── −3 │
│              │ └──┴────┴──────────────┴──────┴─────┴────┴────┴──┘│ Fade in  0.0 s   │
│ [+] [−]      │                                                  │ Fade out 3.0 s   │
├──────────────┴──────────────────────────────────────────────────┤ Inizio / Fine    │
│ IN RIPRODUZIONE                                                 │ Concatenazione   │
│ Apertura (Atto 1)    ▓▓▓▓▓░░░░ 1:12 −2:28  [▮▮] [■] [✕]  ▮▮▮▯  │ Compressore …    │
│ Pioggia (Effetti)    ▓▓▓▓▓▓▓▓░ loop        [▮▮] [■] [✕]  ▮▮▯▯  │ Loudness −14.2   │
├─────────────────────────────────────────────────────────────────┴──────────────────┤
│ [  GO  ][■][✕] [♪■][🖥■]  prossima: 2 · Ingresso coro         Sala ──●── 0 dB ▮▮▮  Cuffia ─●─ │ trasporto
├────────────────────────────────────────────────────────────────────────────────────┤
│ Dispositivo: MacBook Speakers · 48 kHz · buffer 512 · voci 2 · ritardi driver 0    │ stato
└────────────────────────────────────────────────────────────────────────────────────┘
```

### Pannelli che si chiudono

La barra laterale (Collezioni / Uscite video) e l'inspector si chiudono con il pulsante a freccia nel loro angolo in alto (← sopra le schede, → accanto al titolo "Inspector"), o da **Vista → Collezioni e uscite video** / **Vista → Inspector** (azioni rimappabili, senza scorciatoia di default). Chiusi, resta una striscia sottile con la freccia per riaprirli; lo spazio va alla lista e al pannello "In riproduzione". Lo stato si ricorda tra le sessioni; riaprendo, i divisori tornano dov'erano. Le azioni che mostrano una scheda della barra laterale (es. `Cmd/Ctrl+Shift+V`, Uscite video) la riaprono.

- **Doppio click sul divisore** chiude il pannello, o lo riapre se è chiuso (divisore proprio, `panelSplit`: quello di Fyne non permette di intercettare il doppio click).
- Nella **striscia della barra laterale**: un occhio per ogni finestra di uscita, che fa come "Mostra" nella scheda Uscite video (apre o nasconde la finestra); in basso "Collezioni e uscite" in verticale.
- Nella **striscia dell'inspector**: l'icona di ogni sezione mostrata per la selezione attuale, nell'ordine dell'inspector. Un click apre l'inspector con quella sola sezione aperta (le altre si chiudono). In basso "Inspector" in verticale.
- Ogni icona delle strisce ha un **tooltip** con il nome della funzione. I tooltip stanno in uno strato sopra il contenuto che non risponde al mouse (un overlay di Fyne intercetterebbe il passaggio del mouse).

### Collezioni (barra laterale)

- Elenco delle collezioni dello show; un pallino con il numero di voci attive per collezione.
- Menu contestuale (tasto destro): **Rinomina…** (popup con il nome già selezionato), **Sfondo…** (vedi [08](08-video.md#sfondo-della-collezione)), sposta su/giù, nuova collezione, elimina. Un'icona accanto al nome segnala le collezioni con uno sfondo.
- Aggiungi, rinomina, duplica, elimina (con conferma se non vuota), riordina, colore. Riordino con i pulsanti ↑/↓ (Fyne non offre il trascinamento degli elementi di una lista; ⏭ trascinamento con un widget proprio).
- La collezione selezionata è la **collezione attiva**: GO agisce su di lei.

La barra laterale ha due schede: **Collezioni** e **Uscite video**. La seconda elenca le finestre di uscita, con stato e comandi per aprirle, chiuderle, metterle senza bordi o a tutto schermo e **riportarle sullo schermo corrente** (dettaglio in [08](08-video.md#pannello-uscite-video)). La scheda compare dalla milestone M8; un pallino segnala le finestre con una cue in onda.

### Lista delle cue

- Colonne: stato/▶, numero, tipo (icona nota per le cue solo audio, immagine, video, immagine+audio) e nome (con barra di avanzamento integrata quando attiva), durata effettiva (tra inizio e fine), volume (quello manuale: il livellamento si vede nell'inspector), **LUFS effettivo** (misurato + volume + livellamento, cioè quanto si sentirà; "…" in analisi, "—" se non misurato o misura vecchia, "−∞" a volume −∞, vuoto senza audio), fade-in, fade-out, concatenazione. Per le cue visive, il nome della finestra di uscita sotto il nome.
- Le cue di una **catena** (vedi [04](04-cue-riproduzione.md#catene)) sono unite da una barra verticale a sinistra, con l'indicatore del legame nella colonna della concatenazione: ↓ `after` (con l'anticipo), ⇉ `with` (con il ritardo). Doppio click sulla barra o **Seleziona catena** nel menu contestuale selezionano tutta la catena.
- La riga del **playhead** è evidenziata con un indicatore ▸ e bordo marcato; la riga **selezionata** (per l'inspector) è distinta dal playhead.
- Le cue attive hanno sfondo colorato e avanzamento; quelle mancanti/in errore sono rosse.
- Aggiunta di file: pulsanti «File…» e «Cartella…», menu, **drag & drop** di file o cartelle dal sistema (inseriti dopo la selezione). Le cartelle vengono lette in ordine alfabetico (un livello), filtrando i formati supportati; i file non supportati vengono segnalati. I dialoghi di file si aprono al 90% della finestra (quelli di Fyne non si ridimensionano a mano). Il dialog di Fyne apre un file alla volta: per aggiungerne molti si usano la cartella o il trascinamento. Immagini e video creano cue visive. Per avere una cue immagine + audio si usa l'inspector: **Aggiungi immagine…** su una cue audio, **Aggiungi audio…** su una cue immagine (al posto del trascinamento sopra una riga, che Fyne non distingue dal rilascio sulla lista).
- La selezione avviene alla pressione del tasto del mouse (non al rilascio, che Fyne ritarda per distinguere il doppio click), così inspector ed evidenziazione rispondono subito.
- Menu contestuale (tasto destro): **Rinomina…** (popup con il nome già selezionato, `Invio` conferma), playhead, avvio/pausa/stop, **Avvia in cuffia** (con il preascolto attivo), **Seleziona catena**, taglia/copia/incolla, sposta, elimina.
- Riordino con `⌥↑`/`⌥↓` o dal menu contestuale (tasto destro), taglia/copia/incolla tra collezioni (M3), elimina con `Canc` (con conferma se attiva).
- Selezione multipla: `Cmd/Ctrl+click` aggiunge o toglie una cue, `Shift+click` seleziona l'intervallo, `Cmd/Ctrl+A` tutta la collezione. Con più cue l'inspector mostra solo i campi comuni (volume, fade, curva, fade a fine cue, loop, colore; concatenazione da M4); un campo con valori diversi resta vuoto con la scritta "(diversi)" e scriverci lo applica a tutte.
- Taglia/copia/incolla (`Cmd/Ctrl+X/C/V`, anche dal menu contestuale): si incolla dopo l'ultima cue selezionata, anche in un'altra collezione. Le copie hanno ID nuovi; il numero resta se è libero nella collezione di arrivo, altrimenti diventa il primo intero libero. Il colore della cue tinge la riga.
- "Imposta playhead qui" (click sul margine sinistro della riga, menu contestuale o `Shift+Invio` sulla cue selezionata).
- Accanto a GO c'è il nome della prossima cue ("fine lista" quando il playhead è oltre l'ultima).

### Pannello "In riproduzione"

Una riga per voce attiva, da qualsiasi collezione: nome e collezione, avanzamento con tempo trascorso e rimanente (**scrub**: un click o un trascinamento sulla barra sposta la cue in quel punto; passando col mouse una linea e un'etichetta `m:ss.d` indicano il punto; il visivo segue l'audio; non vale per le immagini senza durata), stato (fade-in/out, pausa, loop), pulsanti pausa/stop/stop secco, meter. Per le cue con compressore acceso, accanto al meter, la riduzione di guadagno ("rid.", barra arancio che cresce da destra, fondo scala 20 dB). Il tempo rimanente lampeggia negli ultimi 10 s.

### Inspector

I flag di esclusività ("Ferma le altre cue quando parte", "Si ferma quando parte un'altra cue") sono nella sezione Riproduzione (vedi [04](04-cue-riproduzione.md#esclusività)).

Modifica della cue selezionata, in sezioni con titolo (Riproduzione, Immagine/Video, Loudness, EQ grafico, Compressore, Taglio rapido, Controllo esterno, Colore e note) e spaziatura più ampia del resto dell'interfaccia. Ogni sezione ha un'icona accanto al titolo (la stessa della striscia dell'inspector chiuso) e si chiude e si riapre con un click sul titolo (▾ aperta, ▸ chiusa): lo stato è per sezione, resta uguale passando da una cue all'altra e si ricorda tra le sessioni (preferenze dell'app); un margine a destra tiene i controlli (e il marcatore di fine della forma d'onda) fuori dalla barra di scorrimento. Contenuto: nome, numero, note, file (sostituisci), volume, fade-in/out e curva, `fade_out_at_end`, inizio/fine (anche trascinando i marcatori sulla **forma d'onda**), loop, concatenazione e sovrapposizione, compressore, risultati del loudness e guadagno di livellamento. Pulsanti "Ascolta inizio" e "Ascolta fine" per provare i punti di taglio.

- I campi si applicano con `Invio` o uscendo dal campo; i tempi accettano `m:ss.mmm`, `h:mm:ss.mmm` o secondi, con virgola o punto. Un valore non valido torna a quello precedente con un avviso nella barra di stato.
- Volume, loop e fine valgono subito anche sulla cue in riproduzione; il cursore del volume va da −∞ (in fondo, −60 dB) a +12 dB.
- La forma d'onda è scalata sul picco del file, così anche i brani bassi restano leggibili. Il punto di riproduzione si muove sopra.
- Sezione **Loudness** (anche con più cue): misura (`−14,2 LUFS · picco −1,3 dBTP`, oppure "non misurato", "in analisi…", "vecchia" se inizio o fine sono cambiati; con più cue "N di M misurate"), guadagno di livellamento ("non livellata", "+2,1 dB"), pulsanti **Analizza** (rimisura), **Livella** (al target dello show) e **Azzera** (toglie il livellamento). Livella e Azzera sono bloccati in modalità scena.
- Sezione **EQ grafico** (M11b, prima del Compressore): vedi [06](06-dinamica-livellamento.md#eq-grafico).
- Sezione **Compressore** (anche con più cue): casella **Attivo**, menu dei preset (o "Personalizzato", più i preset dello show con ★), menu **⋯** (copia, incolla, salva come preset, elimina preset, vedi [06](06-dinamica-livellamento.md#copia-e-preset)), soglia, rapporto, attacco, rilascio, ginocchio e makeup (vuoti se diversi tra le cue), il **grafico** della curva con il punto dal vivo, pulsanti **Rianalizza con elaborazione** (solo con EQ o compressore attivi) e **Togli**. I parametri compaiono solo se almeno una cue ha un compressore. Accendendolo su cue già livellate propone di rianalizzarle.

Menu legati al loudness (M5):

- **Strumenti → Analizza loudness** › cue selezionate / collezione / tutto lo show (rimisura anche quelle già misurate).
- **Strumenti → Livella…** (`Cmd/Ctrl+Shift+L`): sceglie l'ambito (selezione, collezione attiva, show) e ricorda target e limiti. Il risultato ("livellate N cue…", cue limitate o senza misura) va nella barra di stato.
- **Strumenti → Analizza automaticamente le cue aggiunte**: spunta, impostazione dell'app (default attiva). Vale per le cue aggiunte e per quelle a cui cambiano file, inizio o fine; all'apertura di uno show non si analizza nulla da solo.
- **Strumenti → Avvia / Ferma l'interfaccia web**: come la spunta "Attiva" della scheda Rete. A server acceso segue una voce di stato ("Web attivo · PIN … · dispositivi: N", o l'errore se non è partito) che apre la scheda Rete. Vedi [09](09-rete.md#interfaccia-web-m11h).
- **Show → Impostazioni dello show…** (`Cmd/Ctrl+Shift+,`): target loudness con le scorciatoie −23 / −16 / −14 e "Usa come target per i nuovi show"; fade di panico; fade-in e fade-out proposti alle nuove cue; limiter master della sala. Le modifiche si annullano con `Cmd/Ctrl+Z`. Se il target cambia e ci sono cue livellate, chiede "Rilivellare le N cue già livellate?".
- Durante le analisi la barra di stato mostra "Analisi loudness 3/12".

Per le cue visive, sezione **Visivo**: file (sostituisci/rimuovi), miniatura, finestra di uscita, adattamento, **inquadratura** (X %, Y %, zoom %, "Usa quella della finestra") e **luminosità** (0–100 %), applicate subito al visivo in onda (vedi [08](08-video.md#inquadratura-e-luminosità)), durata dell'immagine (o "finché non viene fermata"), uso dell'audio del video, stato dell'estrazione dell'audio. Pulsante per aggiungere o rimuovere il file audio su una cue immagine.

Sezione **Riproduzione**: la concatenazione è un menu (Nessuna / Dopo la fine / Insieme) con accanto il campo che le serve: **anticipo** per "Dopo la fine", **ritardo** per "Insieme". Con il preascolto attivo, il pulsante 🎧 **Avvia / ferma in cuffia** sta sotto "Ascolta inizio/fine" (che allora suonano in cuffia).

Sezione **Controllo esterno** (M11, dopo il taglio rapido): il trigger MIDI della cue (es. "Nota 60 (C3) · can. 1"), **Impara**, **Togli**, e **Se già attiva** (Riavvia / Ferma / Tieni premuto). Vedi [10](10-controllo-esterno.md).

### Barra di trasporto

GO grande, con il nome della prossima cue; due pulsanti a sola icona: **■ stop tutto con fade** (fade di panico dello show) e **✕ stop secco di tutto** (panico, senza fade). Accanto, staccati di poco, due pulsanti azzurri: **♪■ stop audio** (solo le cue senza visivo: le immagini restano in onda) e **🖥■ stop visivi** (solo le cue con immagini o video), ognuno con il fade-out della cue (vedi [04](04-cue-riproduzione.md#stop-stop-secco-e-panico)). I pulsanti hanno fondo traslucido e bordo nel colore dell'azione (verde, giallo, rosso, azzurro), leggibili sul tema scuro e chiaro. **Volumi master** sempre visibili:

- **Master sala** (uscita principale): fader grande con valore in dB, meter stereo, indicatore del limiter ("LIM" con la riduzione in arancio; avviso giallo "LIM: abbassa il master"; "LIM spento"). Doppio click = torna a 0 dB.
- **Master cuffia** (preascolto, M10): visibile quando il preascolto è attivo, in una riga sopra il master della sala con lo stesso fader, il meter e l'indicatore del limiter; in fondo alla riga l'interruttore **Ascolta sala** (sala in cuffia), evidenziato quando è acceso.

Il volume master si regola anche da tastiera e da **Audio → Volume master**. Le modifiche si salvano nello show.

### Rotella sui cursori

I cursori dei volumi (master sala e cuffia, volume della cue), le bande dell'EQ e la luminosità del visivo si regolano anche con la **rotella** del mouse (o il trackpad) passandoci sopra: 1 dB per scatto per i volumi, 0,5 dB per l'EQ, 5 % per la luminosità. Il valore si aggancia alla griglia del passo; i mezzi scatti del trackpad si sommano. Fuori dai cursori la rotella scorre il pannello come sempre; un cursore disattivato la ignora.

## Guida

**Aiuto → Guida di Cue Blaster** (`F1`, rimappabile) apre una finestra con le guide di `docs/` nella lingua dell'interfaccia (`docs/it/`, `docs/en/`), incorporate nel binario (pacchetto `docs`, `go:embed`): l'app non dipende dalla cartella sul disco. La guida alla compilazione (`compilazione.md`, `building.md`) è per chi sviluppa e non compare; le righe che la citano si tolgono, come quelle che rimandano alla guida nell'altra lingua.

- A sinistra l'indice: le guide nell'ordine del README (che fa da introduzione), ognuna con i suoi paragrafi (titoli `##`). Un click mostra la guida e scorre al paragrafo.
- Sopra l'indice la **ricerca**: lascia solo guide e paragrafi che contengono il testo, con il numero di paragrafi trovati.
- A destra il testo formattato (titoli, elenchi, tabelle, codice). I link alle altre guide restano nella finestra, anche verso un paragrafo (`uso-in-scena.md#preascolto-in-cuffia`; un'ancora di un titolo `###` porta al paragrafo che lo contiene); i link esterni si aprono nel browser; quelli a file che l'app non contiene (specifiche) diventano testo.
- Una sola finestra: riaprirla la porta davanti.

## Impostazioni

**Show → Impostazioni…** (`Cmd/Ctrl+,`) apre una finestra separata con le impostazioni dell'app (salvate con `fyne.Preferences`, valgono per tutti gli show). Ogni modifica si applica e si salva subito; i campi numerici con `Invio` o uscendo dal campo. Le schede, a sinistra:

- **Generale**: riapri l'ultimo show all'avvio (default no); conferma alla chiusura con cue in riproduzione (default sì); analisi automatica del loudness delle cue aggiunte (la stessa spunta del menu Strumenti); limite della cache dei media.
- **Default**, in tre gruppi, più "Ripristina i default di fabbrica":
  - *Nuovi show*: target loudness, fade di panico, fade-in e fade-out proposti alle nuove cue, limiter della sala. Fanno da **modello**: vengono copiati nello show quando nasce (nuovo show o show senza nome all'avvio); da lì in poi valgono le Impostazioni dello show.
  - *Nuove cue* (solo nell'app, non nello show): volume, curva dei fade, fade-out a fine cue, loop, avvia la successiva, anticipo, esclusività (ferma le altre: no; si ferma quando ne parte un'altra: sì).
  - *Nuove immagini, video e finestre*: durata delle immagini (vuoto = finché non viene fermata), uso dell'audio dei video, adattamento delle cue (default "come la finestra"), adattamento delle nuove finestre di uscita. Le immagini senza audio non prendono il loop.
- **Audio**: dispositivo di uscita (con "Predefinito di sistema" e un pulsante per rileggere l'elenco), buffer (con la latenza indicativa), tono di prova, stato del dispositivo. Sono gli stessi comandi del menu Audio. Gruppo **Preascolto** (M10): attivo, dispositivo della cuffia (errore se è quello della sala), sala in cuffia, limiter della cuffia (salvato nello show, come il volume della cuffia), stato del dispositivo. Il menu **Audio** ha "Preascolto in cuffia…" (apre questa scheda), "Sala in cuffia" e il volume della cuffia ±1 dB; la barra di stato mostra il dispositivo della cuffia.
- **Controllo esterno** (M11): ingressi MIDI, comandi globali con Impara, OSC e monitor, vedi [10](10-controllo-esterno.md#impostazioni).
- **Rete** (M11h, ultima scheda): interfaccia web (attiva, porta, HTTP, PIN, volume dal web, URL e QR code, impronta, client collegati), vedi [09](09-rete.md#scheda-rete). In M12 anche master e slave.
- **Aspetto**: tema scuro / chiaro / come il sistema (il menu Vista → Tema chiaro alterna scuro e chiaro); dimensione dell'interfaccia 90–150% (scala tutte le misure del tema e le colonne della lista); lingua (automatica, italiano, inglese; vale dal prossimo avvio, vedi [Lingua](#lingua)).
- **In scena**: "Stop tutto" premuto due volte entro N s (default 1) diventa stop secco (disattivabile; non vale per il pulsante ■ della barra); lampeggio del tempo rimanente nel pannello "In riproduzione" negli ultimi N s (default 10, 0 = mai: il tempo diventa rosso e lampeggia, non in pausa); avvio in modalità scena (dopo l'apertura dello show).
- **Scorciatoie**: vedi sotto.

## Scorciatoie da tastiera

Le azioni di show control e di modifica sono **rimappabili** nella scheda **Scorciatoie** delle impostazioni: per ogni azione la combinazione corrente (in evidenza se diversa dal default), **Impara** (si preme la nuova combinazione, anche `Esc`, `Tab` o con `Cmd/Ctrl/Alt`), togli e ripristina; in fondo "Ripristina tutte le scorciatoie". Se la combinazione è già usata da un'altra azione chiede se spostarla. Si salvano solo le azioni diverse dal default.

- Le combinazioni con `Cmd/Ctrl/Alt` sono scorciatoie: funzionano anche mentre si scrive in un campo; se l'azione ha una voce di menu la combinazione sta nella voce (su macOS la gestisce il menu nativo). Gli altri tasti (anche con `Shift`) valgono solo fuori dai campi e compaiono tra parentesi nelle voci di menu.
- Durante "Impara" le scorciatoie delle azioni sono sospese, anche nel menu nativo.
- `Esc` in un campo applica il valore, esce dal campo ed esegue l'azione legata a `Esc`.
- Dalla finestra di uscita valgono solo GO, pausa di tutto, stop tutto, stop secco di tutto, stop audio e stop visivi.
- Fisse (non rimappabili): nuovo, apri, salva, salva con nome, annulla/ripeti, taglia/copia/incolla, seleziona tutto, impostazioni e `Cmd/Ctrl+1…9`.

Azioni e default:

| Tasto              | Azione                                         |
| ------------------ | ---------------------------------------------- |
| `Spazio`           | GO                                             |
| `Esc`              | Stop tutto (due volte: stop secco di tutto)           |
| —                  | Stop secco di tutto (panico)                   |
| —                  | Stop audio, stop visivi                        |
| `F2`               | Rinomina la cue selezionata                    |
| `Canc` / `⌫`       | Elimina le cue selezionate                     |
| `⌥↑` / `⌥↓`        | Sposta le cue selezionate                      |
| —                  | Modalità scena, Identifica, Tema chiaro        |
| `↑` / `↓`          | Selezione precedente/successiva                |
| `Shift+↑/↓`        | Sposta il playhead                             |
| `Invio`            | Avvia/ferma la cue selezionata                 |
| `Alt+Invio`        | Avvia/ferma in cuffia la cue selezionata (M10) |
| `S` / `Shift+S`    | Stop / stop secco cue selezionata              |
| `P` / `Shift+P`    | Pausa cue / pausa tutto                        |
| `I` / `O`          | Inizio / fine della cue alla posizione corrente (taglio rapido) |
| `Alt+I` / `Alt+O`  | Azzera inizio / fine                           |
| `Cmd/Ctrl+↑/↓`     | Master sala +1 / −1 dB                         |
| `Cmd/Ctrl+Shift+↑/↓` | Master cuffia +1 / −1 dB (M10)              |
| —                  | Sala in cuffia, Seleziona catena               |
| `Cmd/Ctrl+Shift+V` | Apre il pannello "Uscite video"                |
| `Cmd/Ctrl+Alt+H`   | Porta tutte le finestre di uscita sullo schermo corrente (emergenza) |
| `Cmd/Ctrl+1…9`     | Passa alla collezione N                        |
| `Shift+Invio`      | Playhead sulla cue selezionata                 |
| `Cmd/Ctrl+S`, `O`, `N` | Salva, apri, nuovo show                    |
| `Cmd/Ctrl+Shift+,` | Impostazioni dello show                        |
| `Cmd/Ctrl+,`       | Impostazioni (fissa)                           |
| `F1`               | Guida                                          |
| `Cmd/Ctrl+Shift+L` | Livella…                                       |
| `Cmd/Ctrl+Z` / `Shift+Z` | Annulla / ripeti modifiche al modello   |
| `Cmd/Ctrl+X` / `C` / `V` / `A` | Taglia / copia / incolla / seleziona tutte le cue |

La barra spaziatrice deve funzionare come GO anche se il focus è sulla lista; nei campi di testo dell'inspector torna al comportamento normale, e così le scorciatoie di modifica (`Cmd/Ctrl+Z`, `X`, `C`, `V`, `A` agiscono sul testo). `Esc` funziona **sempre**: in un campo applica il valore, esce dal campo e ferma tutto.

### Annulla / ripeti

Ogni modifica al modello (proprietà delle cue, aggiunta, eliminazione, spostamento, incolla, collezioni, `I`/`O`) è un'operazione invertibile con ID stabili. Le regolazioni continue (cursore del volume, campi numerici) sugli stessi campi delle stesse cue, a meno di 2 s l'una dall'altra, si annullano in un passo solo. Riproduzione e volume master non entrano nella cronologia. Nuovo show e apertura svuotano la cronologia; il salvataggio no.

Controllo MIDI/OSC: vedi [10](10-controllo-esterno.md) (M11). ⏭ Fase 2: hotkey da tastiera per singola cue (modalità "soundboard").

## Modalità scena

Opzione **Riproduzione → Blocca modifiche**: disattiva modifica, eliminazione e drag & drop per evitare errori durante lo spettacolo; restano attivi solo i comandi di riproduzione.

- Il blocco sta nel nucleo, così vale per ogni sorgente di comandi (anche la rete in v2). Sono bloccati: modifiche alle cue e alle collezioni, aggiunta di file, incolla, `I`/`O`, annulla e ripeti, nuovo show e apertura di un altro show.
- Restano attivi: riproduzione e GO, playhead, pausa, stop e panico, "Ascolta", volume master, salvataggio e impostazioni audio.
- È un'impostazione della sessione: non si salva nello show. La segnalano 🔒 nel titolo e un'etichetta "SCENA" nella barra di trasporto; l'inspector resta visibile ma con i campi disattivati.

## Tema

Tema scuro di default (ambienti bui), tema chiaro selezionabile da **Vista → Tema chiaro**. La scelta è una preferenza dell'app (non dello show) e non segue il tema del sistema operativo: in scena il buio non deve dipendere da un'impostazione esterna. Colori di stato coerenti: verde = in riproduzione, giallo = fade, blu = playhead, rosso = errore/clip.

Icona dell'app: pulsante play verde con onde sonore su fondo scuro; la sorgente è `assets/icon.svg`, il PNG usato dai pacchetti e dalla finestra si rigenera con `make icon`.

## Lingua

**Italiano e inglese**. Tutti i testi passano da `i18n.T("chiave")` (`internal/i18n`, file `translations/it.json` ed `en.json` incorporati nel binario): nessun testo scritto direttamente nei widget, così aggiungere una lingua significa aggiungere un file e una voce in `i18n.Languages`. Anche il nucleo usa `internal/i18n` per gli errori e gli avvisi che arrivano all'utente: gli errori sentinella sono `i18n.NewError("chiave")` (o `i18n.Wrap`), tradotti quando si leggono, così valgono anche se creati all'avvio, prima che la lingua sia scelta; `i18n.Errorf` traduce subito. I log restano in italiano. All'avvio la lingua è quella della preferenza `ui.language` (**Impostazioni → Aspetto → Lingua**: automatica, italiano, inglese); in automatico quella del sistema (`fyne.io/fyne/v2/lang`) se disponibile, altrimenti l'inglese. La variabile d'ambiente `CUEBLASTER_LANG` sostituisce la lingua del sistema (prove). Cambiare lingua vale dal prossimo avvio: i testi si leggono quando si costruisce l'interfaccia, e riavviare da sé l'app riaprirebbe porte MIDI e server web prima che la vecchia istanza li abbia chiusi. Una chiave che manca nella lingua scelta usa l'inglese. I test controllano che ogni chiave usata nel codice esista e che le lingue abbiano le stesse chiavi con gli stessi verbi di formato; i test dei pacchetti che confrontano testi girano in italiano (`TestMain`). Numeri con il separatore decimale della lingua (`format.decimal`: virgola in italiano, punto in inglese); i campi accettano entrambi. La guida (`docs/it/`, `docs/en/`) e l'interfaccia web seguono la lingua dell'app.
