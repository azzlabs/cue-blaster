# Controllo esterno: MIDI e OSC

Cue Blaster si può comandare da un controller MIDI (pad, tastiera, superficie con fader) o da messaggi OSC (TouchOSC, Bitfocus Companion, un altro software di regia). Riceve soltanto: non manda nulla al controller.

## MIDI

Collega il controller: Cue Blaster lo apre da solo entro qualche secondo, anche a programma già aperto. In **Impostazioni → Controllo esterno** vedi gli ingressi trovati; togli la spunta a quelli da ignorare.

### Una cue su un tasto

Seleziona la cue e, nell'inspector, sezione **Controllo esterno**:

1. premi **Impara**;
2. premi il tasto (o il pad, o muovi il controller) sul controller: compare ad esempio "Nota 36 (C1) · can. 10".

**Togli** elimina il legame. Il menu **Se già attiva** decide cosa succede se premi il tasto mentre la cue sta suonando:

| Scelta | Cosa fa |
| ------ | ------- |
| **Riavvia** (default) | Come il GO: la cue riparte da capo, la voce vecchia sfuma. |
| **Ferma** | Il tasto è un interruttore: la prima pressione avvia, la seconda ferma con il fade-out. |
| **Tieni premuto** | La cue suona finché tieni premuto il tasto; al rilascio esce con il fade-out. |

Buono a sapersi:

- i tasti valgono **in tutte le collezioni**, non solo in quella aperta: comodo per jingle ed effetti sempre pronti;
- un tasto non sposta il playhead (come un doppio click sulla cue);
- puoi dare lo stesso tasto a più cue: partono insieme;
- i trigger si salvano nello show; restano attivi anche in modalità scena.

### Comandi globali

In **Impostazioni → Controllo esterno → Comandi globali MIDI** puoi legare a un tasto GO, stop tutto, panico, stop audio, stop visivi, slideshow avanti e indietro, pausa, playhead, cambio di collezione, volume della sala e della cuffia. Per i **fader** della sala e della cuffia serve un controller continuo (CC): in fondo corsa è −∞, in cima +6 dB.

Questi legami dipendono dal controller, non dallo show: valgono per tutti gli show. Se un tasto è sia un comando globale sia il trigger di una cue, vince il comando globale.

### Cue MIDI: mandare MIDI

Una **cue MIDI** non suona e non mostra nulla: quando parte manda un messaggio MIDI. Serve per comandare dallo stesso GO altri apparecchi o programmi: richiamare una scena sul mixer digitale, muovere un controllo, far partire una clip in un'altra app.

1. In **Impostazioni → Controllo esterno → MIDI** scegli l'**Uscita per le cue MIDI** (un'interfaccia USB, il bus IAC su macOS, loopMIDI su Windows). Accanto vedi se è collegata; se la scolleghi, si riapre da sola quando ritorna.
2. Aggiungi la cue con il pulsante **MIDI** sopra la lista (o **Modifica → Aggiungi cue MIDI**): nasce dopo la cue selezionata.
3. Nella sezione **MIDI** dell'inspector scegli il messaggio: **Note On**, **Note Off**, **Control Change** o **Program Change**, il canale (1–16), il numero (nota, controller o programma, 0–127) e il valore (velocity o valore del controller). Sui numeri funziona anche la rotella. **Prova** manda il messaggio senza avviare la cue.

- La cue è istantanea: manda il messaggio e finisce. Con **Avvia la successiva** la cue dopo parte subito; per mandare più messaggi insieme usa più cue MIDI legate con **Avvia insieme alla successiva**.
- Per un Note On puoi impostare **Note Off dopo**: la cue resta in "In riproduzione" per quel tempo e poi chiude la nota. Se la fermi prima (stop, stop tutto, panico) il Note Off parte subito: nessuna nota resta appesa.
- I numeri sono quelli del protocollo, da 0: se il tuo mixer chiama le scene da 1, la scena 5 è il Program Change 4.
- Nella lista, al posto della durata, vedi il messaggio (es. `PC 5 · can. 1`).
- Se l'uscita non c'è, la cue parte lo stesso (le cue concatenate proseguono) e compare un avviso: il messaggio non è stato mandato.
- Attenzione ai giri: se l'uscita rientra negli ingressi (es. un bus IAC usato in entrambe le direzioni), il messaggio può far scattare un trigger o un comando globale.

## OSC

OSC è spento finché non lo attivi in **Impostazioni → Controllo esterno → OSC**. La scheda mostra l'indirizzo a cui mandare i messaggi (ad esempio `192.168.1.20:7720`).

> OSC non ha password: chiunque sulla stessa rete può mandare comandi. Attivalo solo su reti di cui ti fidi, oppure spunta **Solo da questo computer** se il software che lo manda gira sullo stesso computer.

| Indirizzo | Cosa fa |
| --------- | ------- |
| `/go` | GO sulla collezione aperta |
| `/stop`, `/panic` | Stop tutto, stop secco di tutto |
| `/stop/audio`, `/stop/visual` | Ferma solo le cue audio, o solo quelle con immagini e video, ognuna con il suo fade-out |
| `/slideshow/next`, `/slideshow/prev` | Immagine successiva / precedente dell'ultimo slideshow avviato (lo mette in pausa) |
| `/pause` | Pausa / riprendi tutto |
| `/playhead/next`, `/playhead/prev` | Sposta il playhead |
| `/playhead "3"` | Playhead sulla cue numero 3 |
| `/collection 2` o `/collection "Effetti"` | Apre una collezione (per posizione o per nome) |
| `/master -6` | Volume della sala in dB |
| `/preview/master -10`, `/preview/room 1` | Volume della cuffia, sala in cuffia |
| `/cue/3/start` | Avvia la cue 3 (se suona, la riavvia) |
| `/cue/3/stop`, `/cue/3/cut`, `/cue/3/pause` | Stop, stop secco, pausa |
| `/cue/3/trigger` | Come il tasto MIDI della cue (con il suo "Se già attiva"); per "Tieni premuto" manda `1` alla pressione e `0` al rilascio |
| `/collection/Effetti/cue/1/start` | Lo stesso, su un'altra collezione (gli spazi nel nome si scrivono `_`) |

## Capire cosa arriva

In fondo alla scheda **Controllo esterno** il **Monitor** elenca gli ultimi messaggi ricevuti e cosa hanno fatto (o "nessuna corrispondenza"). Nella barra di stato, in basso a destra, le scritte **MIDI** e **OSC** si accendono a ogni messaggio; **OSC** diventa rossa se la porta è occupata da un altro programma.
