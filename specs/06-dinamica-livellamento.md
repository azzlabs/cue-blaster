# 06 — Dinamica e livellamento

Due strumenti diversi, che si combinano:

- il **livellamento** (statico) calcola **un guadagno fisso** per ogni cue, così tutte le tracce hanno lo stesso volume percepito;
- il **compressore** (dinamico) riduce la differenza tra parti forti e piano **dentro** una traccia.

L'ordine nella catena di una voce è: `file → guadagno (volume + livellamento) → fade → compressore → bus dell'uscita → volume master dell'uscita → limiter`.

> Nota: con il fade prima del compressore, durante un fade-out il compressore smette di lavorare man mano che il segnale scende (comportamento naturale). Il guadagno di livellamento prima del compressore fa sì che la soglia agisca su tracce già allineate.

## Analisi loudness

- Misura secondo **ITU-R BS.1770-4**: filtro K-weighting, blocchi da 400 ms con sovrapposizione del 75 %, gate assoluto a −70 LUFS e gate relativo a −10 LU → **loudness integrato** (LUFS).
- **True peak** (dBTP) con sovracampionamento 4×.
- L'analisi gira in background (un worker per CPU, max 4), legge il file con lo stesso decoder della riproduzione, alla frequenza del file, e misura solo l'intervallo `start`–`end`.
- Si misura il segnale **come lo suona l'app**: il decoder porta tutto in stereo e un file mono va su L e R a −3 dB, quindi il loudness di un mono resta quello del canale singolo e il true peak è quello delle due uscite (3 dB sotto il picco del file).
- Filtro K ricavato dai parametri analogici (come libebur128), così vale a ogni frequenza. True peak con filtro polifase (Kaiser, 16 coefficienti per fase): 4× sotto i 96 kHz, 2× fino a 192 kHz, oltre nessun sovracampionamento.
- Partenza: automatica (disattivabile) quando si aggiungono cue o ne cambiano file, inizio o fine; da menu **Strumenti → Analizza loudness** (selezione, collezione, show) e dal pulsante **Analizza** dell'inspector, che rimisurano anche le cue già misurate.
- Risultato salvato in `cue.analysis` con dimensione e data del file: se il file cambia la misura sparisce; se cambia l'intervallo resta, segnata come vecchia. Come la forma d'onda è una cache: non rende lo show "modificato".
- Verifica dell'implementazione con i segnali di **EBU Tech 3341** (generati nei test, test 1–5 a 44,1 / 48 / 96 kHz): tolleranza ±0,1 LU. Sui file di prova i valori coincidono con il filtro `ebur128` di ffmpeg entro 0,1 LU.

## Livellamento automatico

**Strumenti → Livella…** su selezione, collezione o show:

1. analizza le cue senza misura valida, e applica il livellamento quando tutte le misure sono pronte (le cue silenziose, più corte di 400 ms o illeggibili restano fuori e vengono elencate);
2. per ogni cue calcola `level_gain_db = target − integrated_lufs`;
3. **limita** il guadagno in modo che `true_peak + level_gain_db ≤ −1 dBTP`, a meno che la cue non abbia un compressore o che sia attivo il limiter master (in quel caso il guadagno è applicato pieno e il limiter fa da rete di sicurezza); il limite viene segnalato;
4. guadagno massimo applicabile: +12 dB;
5. il guadagno si arrotonda a 0,1 dB; tutte le cue livellate insieme sono un solo passo di annulla.

Il limiter master arriva con M6: fino ad allora il guadagno si limita **sempre** sul true peak (tranne le cue con compressore attivo, che arriva con M6 anche lui).

- Il livellamento **non tocca** `volume_db`: il volume manuale resta una regolazione artistica relativa ("questa traccia la voglio 3 dB sotto le altre").
- Nell'inspector: loudness misurato, guadagno di livellamento, pulsante per azzerarlo.
- Il livellamento è annullabile (`Cmd/Ctrl+Z`) come ogni modifica al modello.

### Target

Default **−16 LUFS**, modificabile:

- per show, in **Show → Impostazioni** (`loudness_target_lufs`), da −30 a −8 LUFS;
- come default per i nuovi show, nelle impostazioni dell'applicazione.

Il campo propone i valori tipici come scorciatoie: −23 (EBU R128 broadcast), −16 (default, live), −14 (streaming). Cambiare il target **non** ricalcola da solo i guadagni già applicati: la UI chiede "Rilivellare le N cue già livellate?".

⏭ Fase 2: livellamento per **gruppi** (es. "effetti" a −20, "musiche" a −16) tramite un target per collezione.

## Compressore per cue

Compressore feed-forward, stereo collegato (la riduzione è la stessa su L e R per non spostare l'immagine).

| Parametro      | Range           | Default  |
| -------------- | --------------- | -------- |
| `enabled`      | bool            | `true`   |
| `threshold_db` | −60 … 0         | −18      |
| `ratio`        | 1 … 20 (∞ = 20) | 3        |
| `attack_ms`    | 0,1 … 200       | 10       |
| `release_ms`   | 10 … 2000       | 150      |
| `knee_db`      | 0 … 24          | 6        |
| `makeup_db`    | 0 … 24          | 0 (manuale) |

- Rilevamento: picco con inviluppo attack/release in dominio logaritmico.
- **Preset** nell'inspector: "Leggero" (2:1, −12 dB), "Voce/parlato" (3:1, −20 dB), "Contenimento" (6:1, −10 dB, attack 2 ms).
- Meter della riduzione di guadagno nel pannello "In riproduzione".
- Il makeup automatico va d'accordo male col livellamento: proposta di **non** prevederlo e, quando si attiva il compressore su una cue già livellata, offrire "Rianalizza con compressore" (misura del loudness sul segnale compresso, tramite il render offline).

## Limiter master

Uno per ogni uscita (sala e preascolto), dopo il volume master dell'uscita.

- Attivo di default: protegge l'impianto quando più voci si sommano.
- Limiter con lookahead di 1,5 ms, ceiling −1 dBFS, release 50 ms; misura sul picco campione.
- Indicatore di riduzione accanto al meter master; se lavora più di 3 dB per più di 1 s si accende un avviso giallo ("abbassa il master").
- Disattivabile dalle impostazioni dello show.
