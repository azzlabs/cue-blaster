# 03 — Motore audio

Il motore (`internal/engine`) riceve comandi numerici e produce audio. Non conosce show, collezioni o UI.

## Dispositivo

- All'avvio si apre il dispositivo indicato nello show (o il predefinito) con miniaudio, formato **float32**, **stereo**, frequenza nativa del dispositivo (tipicamente 44,1 o 48 kHz).
- Il mixer lavora sempre alla frequenza del dispositivo: i file con frequenza diversa vengono ricampionati nella goroutine di lettura, non nel thread audio.
- Enumerazione dei dispositivi per il menu **Audio → Dispositivo di uscita**. Cambio dispositivo a caldo: le voci attive si fermano con un breve fade, il dispositivo viene riaperto. In scena si sconsiglia (avviso).
- Se il dispositivo scompare (scheda USB staccata) il motore emette un evento, la UI mostra un banner rosso e propone di passare al predefinito.
- Uscita **stereo**. File mono → duplicati su L/R (−3 dB per legge panoramica a potenza costante). File con più di 2 canali → downmix standard (⏭ Fase 2: uscite multicanale).

## Uscite

Il motore è organizzato per **uscite**: ognuna ha il suo dispositivo, il suo bus, il suo **volume master** e il suo limiter.

- **main** — uscita principale verso l'impianto. Sempre presente.
- **preview** — preascolto in cuffia (M10). Facoltativo: un secondo dispositivo, con il suo motore multi-voce, il suo volume master e il suo limiter. Deve essere un dispositivo **diverso** da quello principale (le uscite sono stereo: lo stesso dispositivo darebbe gli stessi canali); se coincide il preascolto non si attiva e compare un avviso.
  - Ci suonano gli ascolti di prova ("Ascolta inizio/fine") e le cue avviate in cuffia (vedi [04](04-cue-riproduzione.md#avvio-in-cuffia)), più, se attivata, la **copia della sala** (sotto).
  - Se il dispositivo del preascolto scompare, il preascolto si spegne con un avviso; l'uscita principale non ne risente. Le preparazioni (clip) sono per motore: una cue avviata in cuffia si prepara al momento (qualche decina di ms di attesa).

Ogni voce è assegnata a un'uscita alla creazione. Con più dispositivi aperti, ognuno ha la sua callback e il suo mixer; le voci non si spostano tra dispositivi (clock diversi).

Il volume master si cambia con una rampa di 50 ms; un volume master a −∞ silenzia l'uscita ma **non** ferma le voci.

### Sala in cuffia

Con **Sala in cuffia** attiva, il preascolto riceve anche il mix della sala, letto dalla [presa](#prese-sul-bus) dell'uscita principale (dopo volume master e limiter: si sente quello che sente l'impianto) e sommato alle voci del preascolto prima del suo volume master.

- I due dispositivi hanno clock diversi: la copia passa da un ring buffer con un obiettivo di riempimento (≈ 40 ms) e un ricampionamento adattivo che corregge la deriva (rapporto entro ±0,5 %, regolato sul riempimento medio). Se il buffer si svuota o trabocca (dispositivo bloccato, cambio di buffer) si riparte dall'obiettivo con una breve dissolvenza, senza click.
- La latenza della copia (≈ 40 ms più i buffer dei due dispositivi) è accettabile per un monitor; non serve all'allineamento con le voci del preascolto.
- Spegnendo la copia non si ferma nulla: la presa smette di essere letta.

## Clock delle voci

Per sincronizzare i video (vedi [08](08-video.md#sincronizzazione)) il motore pubblica, per ogni voce, la **posizione udibile**: frame letti dal file meno la latenza di uscita del dispositivo (riportata da miniaudio), insieme all'istante di sistema a cui si riferisce. Così chi legge può stimare la posizione corrente senza interrogare il thread audio.

> Stato M1: viene pubblicata la posizione dei frame consumati dal mixer (`VoiceStatus.Position`); la correzione per la latenza del dispositivo e l'istante di riferimento arrivano con il video (M8), che è l'unico a richiedere quella precisione.

Anche le cue immagine senza audio hanno una voce, **silenziosa**: non legge file, avanza e basta. In questo modo durata, fade, concatenazione e fine cue sono gestiti tutti dal motore, nello stesso modo.

## Mixer

Per ogni blocco richiesto dal driver:

1. legge i comandi in coda (non bloccante);
2. per ogni voce attiva: legge i frame dal suo ring buffer → applica guadagno e rampa di fade → compressore della cue (se presente) → somma sul bus dell'uscita;
3. bus dell'uscita: volume master → limiter (se attivo) → clip finale a ±1. Il limiter ritarda sempre l'audio del suo lookahead (1,5 ms), anche da spento, così accenderlo o spegnerlo non sposta il suono nel tempo; il ritardo va contato nella posizione udibile;
4. aggiorna meter (picco e RMS) per voce e master in strutture atomiche;
5. emette eventi (voce finita, voce che ha raggiunto il punto di concatenazione o di fade-out automatico).

Tutto il buffer per il mixaggio è preallocato al massimo numero di voci (default 64).

### Comandi

| Comando                                  | Effetto                                                                                          |
| ---------------------------------------- | ------------------------------------------------------------------------------------------------ |
| `Start(voiceID, source, params)`         | Crea una voce. `params`: guadagno, inizio/fine in frame, fade-in, curva, loop, compressore, punti di notifica |
| `Stop(voiceID, fade)`                    | Avvia la dissolvenza di uscita e rimuove la voce alla fine                                       |
| `Cut(voiceID)`                           | Rampa anti-click di 5 ms e rimozione                                                             |
| `Pause(voiceID, fade)` / `Resume(voiceID, fade)` | Pausa con micro-fade (default 20 ms)                                                     |
| `SetGain(voiceID, db, ramp)`             | Cambio di volume a caldo, con rampa (default 50 ms) per evitare zipper noise                     |
| `SetCompressor(voiceID, params)`         | Parametri del compressore a caldo; `nil` = spento (la riduzione in corso si rilascia senza salti) |
| `Seek(voiceID, seconds)`                 | Salto con micro-fade                                                                             |
| `SetMaster(output, db, ramp)`            | Volume master di un'uscita                                                                       |
| `StopAll(fade)` / `CutAll()`             | Su tutte le uscite                                                                               |

Gli identificativi delle voci sono generati dal player. I comandi verso voci già terminate vengono ignorati.

### Eventi

`VoiceStarted`, `VoiceReachedMark(voiceID, mark)` (es. punto di concatenazione), `VoiceEnded(voiceID, reason)` con `reason` ∈ {`end`, `stopped`, `cut`, `error`}, `DeviceLost`, `Underrun(count)`.

## Voci e lettura dal disco

- Ogni voce ha un **ring buffer** in float32 (default 4 s) riempito da una goroutine di lettura: decodifica → conversione canali → ricampionamento → scrittura.
- La voce parte dal **buffer di pre-roll** della cue (primi secondi già decodificati, vedi [01](01-architettura.md#avvio-rapido-delle-cue)); la goroutine apre il file, fa seek al punto `start + preroll` e prosegue.
- Se il ring buffer si svuota (disco lento) la voce produce silenzio e conta un "buffer underrun di voce"; non blocca il mixer.
- **Loop**: la goroutine di lettura, arrivata a `end`, fa seek a `start` e continua; l'assenza di click alla giunzione è responsabilità dell'utente (punti scelti bene). ⏭ Fase 2: crossfade di loop.

## Dissolvenze

### Curve di dissolvenza

Il guadagno di fade `g(t)`, con `t` normalizzato in [0, 1]:

| Curva         | Fade-in                    | Uso                                                   |
| ------------- | -------------------------- | ----------------------------------------------------- |
| `linear`      | `t`                        | Tecnica, poco naturale all'orecchio                   |
| `equal_power` | `sin(t · π/2)`             | **Default**: crossfade senza buco di volume           |
| `exponential` | in dB lineare: da −60 dB a 0 dB | Fade-out lunghi che "spariscono" in modo naturale |

Il fade-out è la curva speculare. Il guadagno si calcola **per frame** (non per blocco).

### Regole

- La dissolvenza è una posizione `x` ∈ [0, 1] sulla curva che si muove a velocità costante (`1/durata` per frame). Uno stop durante un fade-in parte dal guadagno corrente (nessun salto): da metà fade-in, uno stop con fade di 2 s arriva a zero in 1 s.
- Uno stop durante un fade-out già in corso: si tiene il fade che termina prima.
- Uno stop secco interrompe qualsiasi fade con la rampa di 5 ms.
- Fade-out automatico a fine cue (`fade_out_at_end`): il motore lo avvia quando mancano `fade_out` secondi a `end`. Se la cue è più corta di `fade_in + fade_out`, i due fade vengono scalati in proporzione. La voce finisce con motivo **fine naturale**, non stop: la concatenazione scatta (vedi [04](04-cue-riproduzione.md#concatenazione)).
- Seek: il nuovo stream viene aperto e riempito (fino a 200 ms di audio, massimo 300 ms di attesa) **prima** dello scambio, che avviene con una micro-rampa di 5 ms in uscita e 5 ms in entrata.
- Il mixer legge a sotto-blocchi: durante una micro-rampa di pausa o di seek legge solo fino alla fine della rampa, così nessun campione va perso e la ripresa riparte esattamente dove si era fermata.

## Meter

- Per voce e per master: **picco** con decadimento (≈ 20 dB/s) e indicatore di clip mantenuto per 2 s.
- Per voce anche la riduzione di guadagno del compressore, e per ogni uscita quella del limiter (massimo dall'ultima lettura, in dB).
- Pubblicati come snapshot atomico, letti dalla UI a ~30 Hz.

## Prese sul bus

Ogni uscita espone una **presa** (tap) da cui leggere il mix finale (dopo volume master e limiter) senza disturbare il thread audio: il mixer copia il blocco in un ring buffer senza lock, e chi legge (lo streaming di rete in v2, eventuali registrazioni) lo svuota dal proprio thread. Se chi legge è lento, i blocchi vecchi vengono scartati: il thread audio non aspetta mai.

Il bus di preascolto può esistere anche **senza dispositivo** (bus virtuale): in quel caso il mixer lo calcola solo se qualcuno sta leggendo dalla sua presa. Un bus virtuale non ha un clock proprio: lo calcola la callback dell'uscita principale.

## Render offline

Il motore espone `Render(frames int) []float32` senza dispositivo: è la base di tutti i test (fade al frame giusto, somma delle voci, stop/stop secco, concatenazione) e servirà anche all'analisi.
