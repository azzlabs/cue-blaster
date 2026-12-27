# 09 — Controllo in rete (v2)

Funzionalità della **v2** (milestone M12–M15, più l'interfaccia web anticipata in M11h; vedi [07](07-roadmap.md#v2--controllo-in-rete)). Alcune scelte della v1 servono già a prepararle: sono elencate in fondo, in [Preparazione nella v1](#preparazione-nella-v1).

## Ruoli

| Ruolo      | Cosa fa                                                                                                                         |
| ---------- | ------------------------------------------------------------------------------------------------------------------------------- |
| **Master** | L'istanza collegata all'impianto: possiede lo show, i media, le uscite audio e video. È l'**unica fonte di verità**.           |
| **Slave**  | Un'altra istanza di Cue Blaster che comanda il master via rete con **la stessa interfaccia**, come se fosse quella principale. Non suona e non mostra nulla in sala. |
| **Web**    | Una pagina web servita dal master, per tablet e telefoni: solo avvio delle cue e comandi semplici.                              |

- Al master si collega **un solo slave alla volta** (più eventuali client web).
- **Entrambi comandano**: master e slave hanno pieni poteri. Il master applica comandi e modifiche **nell'ordine di arrivo**.
- Il ruolo si sceglie dall'app: **Rete → Abilita controllo remoto** (diventa master) oppure **Rete → Connetti a un master…** (diventa slave). Uno slave non ha uno show locale: lavora sempre su quello del master.

## Connessione e sicurezza

### Scoperta

- Il master si annuncia in rete locale con **mDNS/DNS-SD** (servizio `_cueblaster._tcp`), con nome dell'istanza, nome dello show e versione del protocollo.
- Lo slave mostra l'elenco dei master trovati; c'è anche l'inserimento manuale di indirizzo e porta (reti dove mDNS è filtrato).

### Abbinamento con PIN

1. Il master mostra un **PIN di 6 cifre** (nella finestra **Rete**, rigenerabile).
2. Lo slave lo inserisce. Il master risponde con un **token** di abbinamento e l'impronta del suo certificato.
3. Lo slave salva token e impronta: alle connessioni successive non serve il PIN. Dal master si possono **revocare** gli abbinamenti.

- Tutto il traffico di controllo e dei file è cifrato con **TLS**, con il certificato autogenerato dell'interfaccia web (M11h). Lo slave si fida del certificato verificandone l'impronta ricevuta durante l'abbinamento (TOFU).
- L'interfaccia web ha un **PIN separato** ("solo comandi", dalla M11h): con quel PIN non si modifica lo show.
- Tentativi di PIN errati limitati (5 al minuto per indirizzo).

## Protocollo

Una sola porta TCP (default `7710`) per controllo, file e web; una porta UDP (default `7711`) per lo streaming audio.

| Canale          | Trasporto                  | Contenuto                                                                                          |
| --------------- | -------------------------- | -------------------------------------------------------------------------------------------------- |
| Controllo       | WebSocket su TLS (`/ws`)   | Messaggi JSON: comandi, modifiche, eventi, snapshot dello stato                                    |
| Stato live      | stesso WebSocket           | Posizioni delle voci, meter, stato delle uscite: pacchetti compatti a 30 Hz                        |
| File            | HTTPS (`/files/…`)         | Upload a blocchi riprendibile; download con richieste di intervallo (range); miniature e forme d'onda |
| Streaming audio | UDP cifrato                | PCM (o Opus) con numero di sequenza e timestamp                                                    |
| Web             | HTTPS (`/web/…`)           | Pagina statica + WebSocket `/web/ws` (M11h), che in M12 diventa un sottoinsieme dei messaggi      |

### Messaggi

- **hello / welcome**: versione del protocollo, token, ruolo; il master risponde con uno **snapshot completo** (show + stato di riproduzione + versione).
- **command**: le stesse azioni del nucleo locale (GO, avvia/ferma cue, stop secco, panico, pausa, volumi master, finestre video…).
- **edit**: le stesse operazioni di modifica del modello usate da annulla/ripeti (aggiungi cue, cambia campo, riordina…), con la versione dello show su cui si basano.
- **event**: cosa è cambiato, con la nuova versione. Lo slave aggiorna la sua copia dello show **solo** sugli eventi del master (niente modifiche "ottimistiche" divergenti).
- **error**: comando rifiutato (es. cue eliminata nel frattempo), mostrato come avviso.

### Modifiche contemporanee

- Ogni modifica tocca un campo preciso (es. `cue X . fade_out`). Due modifiche allo stesso campo: vince l'ultima arrivata al master; nell'interfaccia dell'altra istanza il campo lampeggia brevemente ("modificato dallo slave/master").
- Modifiche a un elemento eliminato nel frattempo vengono rifiutate con un avviso.
- **Annulla/ripeti** per istanza: ognuno annulla solo le proprie modifiche. Se nel frattempo l'altra istanza ha cambiato lo stesso campo, l'annullamento viene saltato con un avviso.

### Disconnessione

- Il master **non dipende** dallo slave: se la connessione cade, la riproduzione continua.
- Lo slave mostra un banner rosso "Connessione persa", blocca comandi e modifiche (niente comandi in coda da eseguire in ritardo) e si riconnette da solo con backoff (0,5 s → max 5 s). Alla riconnessione riceve un nuovo snapshot.
- Indicatore di latenza (ping ogni secondo) nella barra di stato dello slave; sopra 100 ms diventa giallo.

## Interfaccia dello slave

Identica a quella del master, con queste differenze:

- barra in alto "Connesso a **Nome master** — show **Nome**", con latenza e stato dello streaming;
- i comandi (GO, stop, volumi, finestre video) agiscono sul master; avanzamento e meter arrivano dal master;
- menu **Show**: niente apri/nuovo; "Salva" chiede al master di salvare;
- dispositivo audio **locale** dello slave per preview e streaming (impostazione dello slave, non dello show), con un volume di ascolto proprio;
- pannello **Uscite video**: comanda le finestre del master ("Porta qui" le riporta sullo schermo principale **del master**).

### Caricamento dei file

- Aggiungere file sullo slave (dialog o drag & drop) li **carica fisicamente sul master**, nella cartella `media/` accanto allo show (sottocartelle `audio/`, `img/`, `video/`); nomi già esistenti → suffisso numerico, file identici (stesso hash) → riuso.
- La cue compare subito in lista con l'avanzamento del caricamento e non si può avviare finché il caricamento non è finito.
- Upload a blocchi da 4 MB, riprendibile dopo una disconnessione, con verifica dell'hash a fine trasferimento.
- Il master prepara come sempre pre-roll, analisi, forma d'onda, miniatura ed estrazione dell'audio dei video, e notifica lo slave.

### Miniature e video

- Niente anteprima video sullo slave. Per le cue visive lo slave mostra la **miniatura**: il primo fotogramma del punto di inizio (video) o l'immagine stessa ridotta. Le genera il master (cache dei media) e lo slave le scarica.
- Nel pannello "Uscite video" dello slave, per ogni finestra, la miniatura della cue in onda.

### Preview audio dei file

- Il pulsante "Ascolta" (inspector, taglio rapido, "Ascolta inizio/fine") sullo slave suona **sull'audio locale dello slave**, senza toccare le uscite del master.
- Il file viene letto dal master **a richiesta** con richieste HTTP di intervallo e decodificato localmente dallo slave con gli stessi decoder (per i video si legge l'audio estratto nella cache del master). Una piccola cache locale evita di riscaricare gli stessi pezzi.
- File non ancora caricati (scelti dal disco dello slave) si ascoltano direttamente dal disco locale.

## Streaming audio dal master

Per ascoltare sullo slave cosa succede sul master (es. regia in un'altra stanza).

- Sorgente a scelta: **mix sala** (uscita principale, dopo master e limiter) oppure **mix cuffia** (bus di preascolto). Se il master non ha un dispositivo di preascolto, il bus di preascolto esiste comunque come **bus virtuale** che serve solo allo streaming.
- Formato di base: **PCM 16 bit stereo** alla frequenza del master (~1,5 Mbit/s a 48 kHz), pacchetti da 5 ms. Pensato per LAN cablata.
- **Opus** (64–128 kbit/s, pacchetti da 10 ms) come opzione per il Wi-Fi. **libopus caricata a runtime** con purego, come libVLC (inclusa nei pacchetti macOS/Windows, di sistema su Linux): se non viene trovata, l'opzione Opus è disattivata e lo streaming funziona in PCM.
- Cifratura con chiave di sessione scambiata sul canale TLS (AES-GCM).
- Lato slave: **jitter buffer adattivo** (20–80 ms), ricampionamento lento per compensare la differenza di clock tra le due schede audio, mascheramento dei pacchetti persi (ripete/attenua).
- Obiettivo: latenza totale < 50 ms su LAN cablata. La latenza misurata è mostrata accanto al pulsante dello streaming.
- Lo streaming si attiva a richiesta dallo slave: il master non spedisce nulla finché nessuno ascolta.

## Interfaccia web (M11h)

Pagina per tablet e telefoni, servita dall'app. Serve ad avviare le cue e a dare i comandi semplici, non a modificare lo show. È anticipata rispetto al resto della v2: nella M11h ha un server suo, senza master/slave. In M12 server, certificato e sessioni diventano parte del server di rete (vedi [Protocollo](#protocollo)).

### Server e sicurezza

- Package `internal/web`, con `net/http` e i file statici incorporati (`go:embed`): HTML, CSS, JS e **jQuery incluso nel pacchetto**, non da CDN, perché deve funzionare in una LAN senza internet.
- **HTTPS di default** sulla porta `7710`, con un **certificato autogenerato** al primo avvio:
  - ECDSA P-256, validità 10 anni;
  - nomi: `localhost`, il nome del computer e gli indirizzi IP locali;
  - salvato nella cartella delle impostazioni dell'app (`web-cert.pem`, `web-key.pem`);
  - rigenerato se gli indirizzi locali non sono più tra i suoi nomi.

  I browser mostrano un avviso da accettare una volta per dispositivo. La scheda Rete mostra l'**impronta SHA-256** del certificato, da confrontare.
- **HTTP** attivabile ("Interfaccia web senza cifratura"), per le reti locali fidate. In quel caso la pagina usa la porta separata `7712` e l'HTTPS si spegne. La scheda Rete avvisa che il PIN viaggia in chiaro.
- **PIN web**:
  - generato al primo avvio (6 cifre a caso), salvato nelle impostazioni dell'app: resta uguale tra una sessione e l'altra;
  - dalla scheda Rete si scrive a mano (da 4 a 32 lettere o cifre ASCII, maiuscole e minuscole distinte, `web.ValidPIN`) o si rigenera;
  - `GET api/session` senza sessione risponde anche `numeric`: la pagina mostra il tastierino numerico per un PIN di sole cifre, la tastiera completa per uno alfanumerico;
  - con il PIN si comanda, ma non si modifica lo show;
  - tentativi errati limitati a 5 al minuto per indirizzo; dopo il quinto la pagina mostra "Riprova tra N s".
- **Sessione** con cookie (`HttpOnly`, `SameSite=Strict`, `Secure` in HTTPS):
  - il token è casuale (32 byte) e dura 30 giorni dall'ultimo uso;
  - i token sono salvati solo come hash nelle impostazioni, così il telefono resta collegato anche dopo un riavvio dell'app;
  - cambiare il PIN (a mano o rigenerandolo) chiude tutte le sessioni.
- Porta occupata: errore nella scheda Rete e indicatore `WEB` rosso. Il resto dell'app funziona.

### Protocollo della pagina

Un WebSocket su `/web/ws`, aperto dopo l'accesso e controllato con lo stesso cookie. I messaggi sono JSON con un campo `type`.

**Dal server alla pagina**:

- `snapshot`, alla connessione e a ogni cambio dello show, raggruppato ogni 200 ms al massimo. Contiene:
  - nome dello show e collezioni;
  - per ogni cue: id, numero, nome, durata, tipo, se è uno slideshow e il colore;
  - playhead di ogni collezione;
  - la collezione attiva nell'app;
  - permessi (`volume`).
- `live`, a 10 Hz. Contiene:
  - cue attive, con posizione, durata, in pausa, in fade;
  - volume master in dB (letto dal nucleo senza copiare lo show: il volume non genera eventi);
  - meter della sala (picco in dB dall'invio precedente);
  - modalità scena;
  - numero di client collegati.
- `error`: un comando rifiutato (es. una cue eliminata nel frattempo), mostrato come avviso nella pagina.

**Dalla pagina al server**, solo da questo elenco chiuso:

| Comando                   | Effetto                                                                                       |
| ------------------------- | --------------------------------------------------------------------------------------------- |
| `go {collection}`         | GO sul playhead della collezione scelta nella pagina                                          |
| `toggle {id}`             | avvia/ferma la cue (interruttore), come un clic nella lista                                   |
| `slide {id, delta}`       | immagine precedente/successiva dello slideshow (lo mette in pausa, come nel pannello "In riproduzione") |
| `playhead {collection, id}` | mette il playhead della collezione sulla cue (`id` vuoto = dopo l'ultima)                  |
| `move_playhead {collection, delta}` | sposta il playhead di una cue (`delta` ±1, fino a "dopo l'ultima")               |
| `pause {id}`              | pausa/riprendi della cue (riprende anche l'autoplay dello slideshow)                          |
| `action {name}`           | `stop_all`, `cut_all`, `pause_all`, `stop_audio`, `stop_visual`: le stesse azioni di tastiera, MIDI e OSC (il doppio "stop tutto" diventa stop secco anche dal web) |
| `master_volume {db}`      | volume master; rifiutato se nella scheda Rete il volume dal web è spento                     |

Il server non passa mai alla pagina percorsi dei file, né altro oltre a quanto elencato sopra.

### La pagina

- **Accesso**: campo PIN (tastierino numerico o tastiera completa, secondo il PIN) e "Entra".
- **Barra in alto**: nome dello show, scelta della collezione (all'inizio quella attiva nell'app; poi la scelta resta della pagina, salvata nel browser), pallino di connessione, indicatore della modalità scena.
- **Lista delle cue**:
  - per ogni cue numero, nome, durata e una striscia del suo colore;
  - tocco = avvia/ferma (interruttore);
  - pressione lunga (0,5 s) = playhead su quella cue;
  - le cue attive mostrano la barra di avanzamento e il tempo rimanente;
  - il playhead è evidenziato;
  - sugli slideshow attivi, i pulsanti ⏮ ⏸ ⏭.
- **Pannello di trasporto**:
  - pulsante **GO** grande con il numero e il nome della prossima cue, affiancato da ▲ ▼ che spostano il playhead di una cue;
  - **STOP TUTTO** (doppio tocco = stop secco, secondo le impostazioni dell'app);
  - **STOP SECCO** a parte, più piccolo, che chiede una conferma con un secondo tocco entro 2 s;
  - **pausa/riprendi tutto**;
  - **stop audio** e **stop visivi**, con le stesse icone e tinte azzurre della barra di trasporto;
  - **volume master** con cursore e ±1 dB, nascosto se il volume dal web è spento;
  - **meter della sala**.
- **Layout responsive**:
  - telefono: una colonna, trasporto fisso in basso;
  - tablet in orizzontale: lista a sinistra e trasporto a destra.

  Pulsanti grandi (almeno 48 px), tema scuro con i colori dell'app.
- **Connessione persa**: banner rosso, comandi bloccati e riconnessione automatica (0,5 s → massimo 5 s). Alla riconnessione arriva un nuovo snapshot. I comandi non restano in coda per essere eseguiti in ritardo.
- **In modalità scena** la pagina funziona uguale: comanda e non modifica.
- Testi in italiano, nella pagina stessa (non da `it.json`).

### Scheda Rete

Nuova scheda **Rete** nelle impostazioni dell'app, dopo Controllo esterno. In M12 accoglierà anche master e slave. Gruppo **Interfaccia web**:

- attiva (default no);
- porta (default `7710`, o `7712` in HTTP);
- interfaccia web senza cifratura (HTTP, default no), con l'avviso;
- PIN modificabile (Invio per confermare) e "Rigenera"; entrambi avvisano che i dispositivi collegati dovranno rientrare;
- il web può cambiare il volume master (default sì);
- URL della pagina per ogni indirizzo locale (copiabile) e **QR code** del primo;
- impronta del certificato (solo in HTTPS);
- client collegati;
- stato del server, con l'errore se la porta è occupata.

Nella barra di stato, quando il web è attivo, compare l'indicatore `WEB` con il numero di client collegati (es. `WEB 2`); è rosso se il server non è partito. Clic sull'indicatore: apre la scheda Rete.

### Implementazione e test

- Librerie: `github.com/coder/websocket` (WebSocket, controllo dell'origine), `github.com/skip2/go-qrcode` (QR code nella scheda Rete); jQuery 3.7.1 in `internal/web/static`.
- Il server dipende dal nucleo tramite un'interfaccia (`Snapshot`, `Live`, `Room`, `Execute`, `Subscribe`) e dall'app tramite `Action(id, valore)`, la stessa del router MIDI/OSC: stop tutto, stop secco, pausa, i due stop azzurri e il fader master passano dalle scorciatoie dell'app.
- La UI passa al server il picco della sala (dal ciclo a 30 Hz) e la collezione attiva.
- Test (`internal/web`): PIN e limite dei tentativi, cookie e sessione dopo un riavvio, uscita; WebSocket solo con sessione e dalla stessa origine; snapshot senza percorsi, comandi ammessi e rifiutati, permesso del volume, revoca delle sessioni; server HTTPS vero (certificato servito e riusato, porta occupata); certificato rigenerato con un indirizzo nuovo.
- La pagina è stata provata con un browser headless (telefono e tablet); va comunque provata a mano su dispositivi veri.

- ⏭ Fase 2: più client web con permessi diversi, collezioni visibili per client, modalità "soundboard" a griglia.

## Preparazione nella v1

Scelte da fare già nella v1 perché la v2 non richieda riscritture:

1. **Nucleo a comandi** ([01](01-architettura.md#nucleo-a-comandi)): l'interfaccia non chiama mai direttamente motore o modello. Ogni azione è un **comando** o una **modifica** serializzabile (struct Go con tag JSON), eseguita dal nucleo, che pubblica **eventi**. In v2 la rete diventa solo un'altra sorgente di comandi e un altro ascoltatore di eventi.
2. **Modifiche come operazioni**: annulla/ripeti (M3) si basa su operazioni a livello di campo con ID stabili (UUID), già adatte a essere spedite in rete.
3. **Versione dello show** in memoria, incrementata a ogni modifica.
4. **Stato live** pubblicato come snapshot (già previsto per la UI a 30 Hz): lo stesso snapshot va in rete.
5. **Prese sul bus** nel motore audio: un punto da cui leggere, senza bloccare, il mix di un'uscita (servirà allo streaming), e un bus di preascolto che può esistere senza dispositivo.
6. **Miniature** nella cache dei media (M8), usate sia dall'inspector sia dallo slave.
7. **Decoder su `io.ReadSeeker`** generico, non solo su file: in v2 lo slave decodifica da una sorgente HTTP a intervalli.
