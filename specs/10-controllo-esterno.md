# 10 — Controllo esterno (MIDI e OSC)

Milestone **M11** (vedi [07](07-roadmap.md#m11--midi-e-osc)). Cue Blaster riceve comandi da controller MIDI (pad, tastiere, superfici di controllo) e da messaggi OSC (TouchOSC, Companion, altri software di regia). Comandi e trigger sono in **ricezione**; dalla M11g c'è anche un'**uscita MIDI** usata dalle [cue MIDI](#cue-midi-m11g). Nessuna risposta ai controller (⏭ Fase 2: feedback OSC e LED dei controller MIDI).

Tutto passa dal nucleo a comandi, come la UI: valgono le stesse regole (modalità scena compresa) e gli stessi comandi. Il pacchetto è `internal/control` (`control → core`).

## MIDI

- Libreria: `gitlab.com/gomidi/midi/v2` con il driver `rtmididrv` (cgo; rtmidi è compilato dentro il binario: CoreMIDI su macOS, WinMM su Windows, ALSA su Linux, che nei pacchetti richiede `libasound2`, già necessaria a miniaudio).
- **Ingressi**: per default tutti quelli presenti; nelle impostazioni si possono escludere i singoli dispositivi. L'elenco si rilegge ogni 3 s: un controller collegato dopo l'avvio viene aperto da solo, uno scollegato viene chiuso senza errori.
- Messaggi riconosciuti: **Note On** (velocity > 0) e **Note Off** (anche Note On con velocity 0), **Control Change**, **Program Change**. Gli altri si ignorano.
- Un messaggio si descrive con tipo, canale (1–16) e numero (0–127); in interfaccia: `Nota 60 (C3) · can. 1`, `CC 7 · can. 2`, `PC 5 · can. 1`. Il Do centrale (60) è C3. Un trigger può valere su **qualsiasi canale**.
- Per i comandi a pulsante un CC vale come "premuto" con valore ≥ 64 e come "rilasciato" sotto 64 (i pad che mandano 127/0 funzionano come note). Program Change ha solo la pressione.
- La velocity non si usa (⏭ Fase 2: velocity → volume della cue).

## OSC

- Server **UDP**, disattivato per default; porta di default **7720** (lontana da quelle della v2, 7710/7711), modificabile. Ascolta su tutte le interfacce; con **Solo da questo computer** ascolta solo su `127.0.0.1`.
- OSC non ha autenticazione: chiunque sulla rete può mandare comandi. Per questo è spento finché non lo si attiva, e le impostazioni lo ricordano accanto alla spunta.
- Decodifica propria (OSC 1.0: messaggi e bundle, argomenti `i`, `f`, `s`, `T`, `F`; i timetag dei bundle si ignorano e il bundle si esegue subito). Messaggi malformati si scartano in silenzio, contati nel monitor.

### Indirizzi

`{n}` è il numero di una cue (la stringa mostrata in lista, es. `1`, `1.5`, `A3`); `{c}` è una collezione, per posizione (da 1) o per nome (senza distinguere maiuscole e minuscole; gli spazi si scrivono come `_` o come `%20`).

| Indirizzo | Argomenti | Azione |
| --------- | --------- | ------ |
| `/go` | — | GO sulla collezione attiva |
| `/stop` | — | Stop tutto (fade di panico) |
| `/panic` | — | Stop secco di tutto |
| `/stop/audio` | — | Stop delle cue senza visivo, ognuna con il suo fade-out |
| `/stop/visual` | — | Stop delle cue con immagini o video, ognuna con il suo fade-out |
| `/slideshow/next`, `/slideshow/prev` | — | Immagine successiva / precedente dell'ultimo slideshow avviato (lo mette in pausa) |
| `/pause` | — | Pausa di tutto (come `Shift+P`) |
| `/playhead/next`, `/playhead/prev` | — | Sposta il playhead |
| `/playhead` | `s` o `i` numero cue | Playhead sulla cue |
| `/collection` | `i` posizione o `s` nome | Rende attiva la collezione |
| `/master` | `f` dB | Master sala (limitato a −∞…+6; ≤ −60 = −∞) |
| `/preview/master` | `f` dB | Master cuffia |
| `/preview/room` | `i`/`T`/`F` | Sala in cuffia acceso/spento |
| `/cue/{n}/start` | — | Avvio diretto (se attiva: riavvio come il GO) |
| `/cue/{n}/stop`, `/cue/{n}/cut` | — | Stop / stop secco |
| `/cue/{n}/pause` | — | Pausa / riprendi |
| `/cue/{n}/trigger` | facoltativo `i`/`T`/`F` (premuto/rilasciato) | Come il trigger MIDI della cue, con il suo `trigger_mode`; senza argomento = premuto |
| `/collection/{c}/cue/{n}/…` | come sopra | La stessa cosa su una collezione che non è quella attiva |

Gli indirizzi `/cue/…` senza collezione cercano nella collezione attiva. Un indirizzo che non corrisponde a nulla compare nel monitor come "non riconosciuto".

## Trigger delle cue

Ogni cue può avere un **trigger** MIDI (`trigger` nel file, vedi [02](02-modello-dati.md#cue)): `{"midi": {"type": "note" | "cc" | "program", "channel": 0–16, "number": 0–127}}`, con `channel` 0 = qualsiasi.

- Si imposta nell'inspector, sezione **Controllo esterno**: **Impara** (il prossimo messaggio MIDI ricevuto diventa il trigger: una pressione, o un CC qualsiasi; un secondo click o il cambio di selezione annulla), togli, e il menu **Se già attiva** con il comportamento. Con più cue selezionate si imposta il comportamento, non il trigger.
- I trigger valgono su **tutte le collezioni**, non solo su quella attiva (modalità "soundboard").
- Lo stesso messaggio può essere il trigger di più cue: partono tutte, come un lancio unico (vedi [04](04-cue-riproduzione.md#esclusività)). Impara avvisa se il messaggio è già usato da un'altra cue o da un comando globale; i **comandi globali hanno la precedenza**.
- Un avvio da trigger è un **avvio diretto**: non muove il playhead, applica esclusività e concatenazione.
- Il trigger fa parte del modello: impostarlo o toglierlo è una modifica annullabile, bloccata in modalità scena. I trigger restano attivi in modalità scena.

### Comportamento se la cue è già attiva (`trigger_mode`)

| Valore | Pressione con la cue ferma | Pressione con la cue attiva | Rilascio |
| ------ | -------------------------- | --------------------------- | -------- |
| `restart` (default) | avvia | la riavvia, come il GO (la voce vecchia esce con il suo fade-out) | — |
| `toggle` | avvia | stop con il suo fade-out; se è già in fade-out, stop secco | — |
| `hold` | avvia | la riavvia | stop con il suo fade-out |

- Il rilascio di `hold` ferma la voce partita da quella pressione: se nel frattempo la cue è stata riavviata da altro (GO, click) non succede nulla.
- Per Program Change, che non ha rilascio, `hold` si comporta come `restart`.

## Comandi globali MIDI

Mappati nelle impostazioni dell'app (dipendono dal controller, non dallo show), con **Impara** come per le scorciatoie da tastiera:

| Comando | Tipo |
| ------- | ---- |
| GO, Stop tutto, Stop secco di tutto, Stop audio, Stop visivi, Pausa di tutto | pulsante |
| Slideshow: avanti / indietro | pulsante |
| Playhead precedente / successivo | pulsante |
| Collezione precedente / successiva | pulsante |
| Master sala +1 / −1 dB, Master cuffia +1 / −1 dB | pulsante |
| Sala in cuffia (alterna) | pulsante |
| Master sala, Master cuffia | **fader**: un CC 0–127 mappato sulla scala del fader dell'interfaccia (0 = −∞, 127 = +6 dB) |

- Un comando a pulsante agisce alla pressione. Gli id sono quelli delle scorciatoie da tastiera, quindi il comportamento è lo stesso (es. il doppio "stop tutto").
- Impara su un comando globale toglie il messaggio a un altro comando globale che lo usava. Un fader accetta solo un CC.
- Per i fader non c'è "pickup": il primo movimento del controller porta subito il volume al suo valore.
- Il doppio "stop tutto" entro la finestra delle impostazioni diventa stop secco anche da MIDI e OSC, come da tastiera.

## Impostazioni

Scheda **Controllo esterno** nella finestra delle impostazioni dell'app:

- **MIDI**: attivo (default sì); elenco degli ingressi trovati con una spunta ciascuno; tabella dei comandi globali con Impara / togli.
- **OSC**: attivo (default no), porta, solo da questo computer, l'indirizzo a cui mandare i messaggi (`IP:porta` di questo computer) e l'avviso sulla mancanza di autenticazione. Se la porta è occupata: errore accanto al campo, il resto dell'app funziona.
- **Monitor**: gli ultimi 20 messaggi ricevuti (MIDI e OSC), con l'azione eseguita oppure "nessuna corrispondenza". Serve per capire cosa manda un controller.

Nella barra di stato, quando MIDI o OSC sono attivi, un indicatore `MIDI` / `OSC` si accende brevemente a ogni messaggio ricevuto; `OSC` è rosso se il server non è partito (porta occupata).

## Cue MIDI (M11g)

Una **cue MIDI** non ha audio né visivo: quando parte manda **un messaggio MIDI** sull'**uscita MIDI** scelta nelle impostazioni dell'app. Serve a comandare altri apparecchi o programmi dallo stesso GO: richiamare una scena del mixer digitale (Program Change), muovere un controllo (Control Change), far partire una clip o un effetto in un'altra app (Note On).

### Messaggio

| Campo | Valori | Note |
| ----- | ------ | ---- |
| Tipo | **Note On**, **Note Off**, **Control Change**, **Program Change** | |
| Canale | 1–16 | |
| Numero | 0–127 | Nota (60 = C3), numero del controller o del programma. Come per i trigger i numeri sono quelli del protocollo (0–127): chi mostra i programmi da 1 a 128 va un numero avanti |
| Valore | 0–127 | Velocity per le note (default 127), valore per il CC; non c'è per il Program Change |
| Note Off dopo | secondi \| vuoto | Solo Note On: se impostato, la cue manda il Note Off della stessa nota dopo questo tempo; vuoto = solo Note On |

- In lista e nell'inspector il messaggio si descrive come i trigger: `Nota 60 (C3) · vel. 127 · can. 1`, `CC 7 = 100 · can. 2`, `PC 5 · can. 1`, `Note Off 60 (C3) · can. 1`.
- Un messaggio per cue: per mandarne più di uno insieme si usano più cue MIDI legate da `with` (partono nello stesso istante, nell'ordine della lista).

### Comportamento

- La cue è **istantanea**: il messaggio parte all'avvio (GO, click, trigger, OSC, concatenazione) e la cue finisce subito, quindi `after` fa partire la successiva immediatamente e `with` con ritardo funziona come per le altre cue.
- Con **Note Off dopo** la cue resta attiva per quel tempo (in "In riproduzione", con la barra di avanzamento) e alla fine manda il Note Off. Se viene fermata prima (stop, stop secco, stop tutto, panico, esclusività) il Note Off parte **subito**: nessuna nota resta appesa. In pausa il tempo si ferma (il Note Off aspetta la ripresa).
- Un avvio della cue già attiva la riavvia come le altre: manda di nuovo il messaggio (e, se c'era una nota in sospeso, prima il suo Note Off).
- Nessun fade, volume, taglio, loop, compressore, EQ né livellamento: le sezioni dell'inspector che non servono non compaiono. Valgono numero, nome, colore, note, concatenazione, esclusività e trigger.
- Stop audio e stop visivi non la toccano (non è né l'una né l'altra cosa); stop tutto e panico sì.
- **Senza uscita MIDI** (non scelta, o dispositivo scollegato) la cue parte lo stesso, così la concatenazione prosegue, e compare un avviso "uscita MIDI non disponibile: ‹messaggio› non inviato". Nella lista le cue MIDI non hanno uno stato di errore: l'uscita è dell'app, non della cue.
- Modalità scena: le cue MIDI partono come le altre; l'inspector è bloccato.
- Avvio in cuffia: non c'è (nessun audio).

### Uscita MIDI

- Nelle impostazioni dell'app (scheda **Controllo esterno → MIDI**): **Uscita per le cue MIDI**, con "Nessuna" e le uscite MIDI del sistema (interfacce USB, bus IAC su macOS, loopMIDI su Windows). Si salva il **nome** della porta, non la posizione nell'elenco.
- L'elenco si rilegge come quello degli ingressi (ogni 3 s): se l'uscita scelta non c'è all'avvio o viene scollegata, si riapre da sola quando ricompare; nel frattempo le cue MIDI danno l'avviso sopra. Accanto al menu: lo stato ("collegata" / "non trovata").
- L'uscita è indipendente dagli ingressi: si può mandare e ricevere sulla stessa interfaccia. Attenzione ai giri: un messaggio mandato su un'uscita che rientra dagli ingressi (es. un bus IAC in loopback) può far scattare un trigger o un comando globale.
- ⏭ Fase 2: uscita per singola cue, porta virtuale propria, MIDI Show Control e SysEx.

### Interfaccia

- **Aggiungi cue MIDI** (menu Modifica e pulsante **MIDI** sopra la lista): nasce una cue "MIDI" dopo quella selezionata con Note On 60 (C3), velocity 127, canale 1, senza Note Off. A differenza delle altre cue nasce con "Si ferma quando parte un'altra cue" **spento** (e senza fade): il suo Note Off non deve partire prima del tempo perché è partita un'altra cue.
- In lista: icona MIDI, il messaggio al posto della durata (es. `PC 5 · can. 1`), niente volume né LUFS.
- Inspector, sezione **MIDI**: Tipo, Canale, Nota / Controller / Programma (con il nome della nota accanto per le note), Velocity / Valore, Note Off dopo (s), e il pulsante **Prova**, che manda il messaggio (e il suo Note Off dopo il tempo indicato) senza avviare la cue. I campi numerici si regolano anche con la rotella. Le modifiche sono annullabili come le altre.
- Con più cue MIDI selezionate i campi diversi appaiono vuoti; una selezione che mescola cue MIDI e cue audio o visive mostra solo i campi comuni.

## Implementazione

- `internal/control`: `ParseMIDI`, `ParseOSC`, `Router` (comandi globali, trigger, indirizzi OSC, Impara, monitor), `MIDIInputs` (binding rtmidi incluso in gomidi, `drivers/rtmididrv/imported/rtmidi`: il driver gomidi non serve) e `OSCServer`.
- La collezione attiva vive nell'interfaccia: il router la chiede all'app (`Host`), che esegue anche i comandi globali sul thread della UI.
- Nucleo: `TriggerCues{IDs, Release}` (un lancio per pressione) e `StartCue` (OSC `/cue/{n}/start`).
- I messaggi MIDI arrivano dal thread del driver: si copiano in una coda (512) letta da una goroutine; se la coda è piena il messaggio si perde, il driver non aspetta mai.

- **Cue MIDI**: nel nucleo una cue MIDI suona una **traccia silenziosa** lunga quanto il Note Off (o pochi ms senza), come le immagini: avvio, stop, panico, pausa, concatenazione ed esclusività funzionano senza logica a parte. All'avvio il nucleo manda il messaggio con l'interfaccia `core.MIDIOut` (impostata dall'app; `nil` nei test o senza uscita) e tiene il Note Off in sospeso fino alla fine della voce, qualunque ne sia il motivo. L'uscita è in `internal/control` (`MIDIOutput`, rtmidi come gli ingressi).

## Test

- Cue MIDI: messaggio inviato all'avvio (byte giusti per i quattro tipi), Note Off alla fine naturale e allo stop anticipato, riavvio con nota in sospeso, avviso senza uscita, concatenazione `after` e `with`, round-trip JSON. Uscita con porte finte: scelta per nome, riapertura quando ricompare.

- Decodifica OSC: messaggi, bundle annidati, argomenti, padding, messaggi troncati.
- Instradamento: indirizzi → comandi del nucleo, ricerca per numero e collezione (posizione, nome con `_`), argomenti mancanti o sbagliati.
- Trigger: le tre modalità con pressione e rilascio, `hold` dopo un riavvio esterno, trigger condivisi da più cue (un solo lancio), precedenza dei comandi globali, canale "qualsiasi".
- MIDI: si prova con una sorgente finta che inietta messaggi (il driver reale si prova a mano con un controller e, su macOS, con il bus IAC).
