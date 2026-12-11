# 09 — Controllo in rete (v2)

Funzionalità della **v2** (milestone M12–M16, vedi [07](07-roadmap.md#v2--controllo-in-rete)). Alcune scelte della v1 servono già a prepararle: sono elencate in fondo, in [Preparazione nella v1](#preparazione-nella-v1).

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

- Tutto il traffico di controllo e dei file è cifrato con **TLS**, con un certificato autogenerato dal master al primo avvio. Lo slave si fida del certificato verificandone l'impronta ricevuta durante l'abbinamento (TOFU).
- L'interfaccia web ha un **PIN separato** ("solo comandi"): con quel PIN non si modifica lo show.
- Tentativi di PIN errati limitati (5 al minuto per indirizzo).

## Protocollo

Una sola porta TCP (default `7710`) per controllo, file e web; una porta UDP (default `7711`) per lo streaming audio.

| Canale          | Trasporto                  | Contenuto                                                                                          |
| --------------- | -------------------------- | -------------------------------------------------------------------------------------------------- |
| Controllo       | WebSocket su TLS (`/ws`)   | Messaggi JSON: comandi, modifiche, eventi, snapshot dello stato                                    |
| Stato live      | stesso WebSocket           | Posizioni delle voci, meter, stato delle uscite: pacchetti compatti a 30 Hz                        |
| File            | HTTPS (`/files/…`)         | Upload a blocchi riprendibile; download con richieste di intervallo (range); miniature e forme d'onda |
| Streaming audio | UDP cifrato                | PCM (o Opus) con numero di sequenza e timestamp                                                    |
| Web             | HTTPS (`/web/…`)           | Pagina statica + lo stesso WebSocket, con un sottoinsieme dei messaggi                             |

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

## Interfaccia web

Pagina per tablet e telefoni, servita dal master. Per l'avvio delle cue e i comandi semplici, non per la modifica dello show.

- **HTML, CSS e jQuery**, file statici incorporati nel binario (`go:embed`). jQuery incluso nel pacchetto, non da CDN: deve funzionare in una LAN senza internet.
- Accesso con il **PIN web** separato; sessione con cookie.
- Comunicazione: lo stesso WebSocket del protocollo, limitato a: snapshot in sola lettura, comandi di riproduzione, stato live a 10 Hz.
- Funzioni:
  - scelta della collezione;
  - lista delle cue con numero, nome, durata e stato; tocco = avvia/ferma (interruttore), con avanzamento sulle cue attive;
  - pulsante **GO** grande con la prossima cue, playhead;
  - **STOP TUTTO** (doppio tocco = stop secco), pausa/riprendi tutto;
  - volume master della sala (disattivabile dal master: "il web non può cambiare i volumi").
- Layout responsive: una colonna sul telefono, lista + pannello GO affiancati sul tablet in orizzontale. Pulsanti grandi, tema scuro.
- **HTTPS di default**, con il certificato autogenerato del master: i browser mostrano un avviso da accettare una volta per dispositivo. La finestra **Rete** mostra l'URL della pagina e un **QR code**, più l'impronta del certificato da confrontare.
- **HTTP** attivabile dalle impostazioni di rete ("Interfaccia web senza cifratura"), per le reti locali fidate: il PIN viaggia in chiaro, la UI lo segnala. In quel caso il web usa una porta separata (default `7712`), mentre controllo slave e file restano sempre in TLS.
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
