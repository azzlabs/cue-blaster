# 06 — Dinamica e livellamento

Due strumenti diversi, che si combinano:

- il **livellamento** (statico) calcola **un guadagno fisso** per ogni cue, così tutte le tracce hanno lo stesso volume percepito;
- il **compressore** (dinamico) riduce la differenza tra parti forti e piano **dentro** una traccia.

L'ordine nella catena di una voce è: `file → guadagno (volume + livellamento) → fade → compressore → bus dell'uscita → volume master dell'uscita → limiter`.

> Nota: con il fade prima del compressore, durante un fade-out il compressore smette di lavorare man mano che il segnale scende (comportamento naturale). Il guadagno di livellamento prima del compressore fa sì che la soglia agisca su tracce già allineate.

## Analisi loudness

- Misura secondo **ITU-R BS.1770-4**: filtro K-weighting, blocchi da 400 ms con sovrapposizione del 75 %, gate assoluto a −70 LUFS e gate relativo a −10 LU → **loudness integrato** (LUFS).
- **True peak** (dBTP) con sovracampionamento 4×.
- L'analisi gira in background (un worker per CPU, max 4), legge il file con lo stesso decoder della riproduzione e misura solo l'intervallo `start`–`end`.
- Partenza: automatica all'aggiunta delle cue (disattivabile) e da menu **Strumenti → Analizza loudness** (selezione, collezione, show).
- Risultato salvato in `cue.analysis` con dimensione e data del file: se il file o l'intervallo cambiano, la misura è segnata come vecchia.
- Verifica dell'implementazione con i segnali di **EBU Tech 3341** (generati nei test): tolleranza ±0,1 LU.

## Livellamento automatico

**Strumenti → Livella…** su selezione, collezione o show:

1. analizza le cue senza misura valida;
2. per ogni cue calcola `level_gain_db = target − integrated_lufs`;
3. **limita** il guadagno in modo che `true_peak + level_gain_db ≤ −1 dBTP`, a meno che la cue non abbia un compressore o che sia attivo il limiter master (in quel caso il guadagno è applicato pieno e il limiter fa da rete di sicurezza); il limite viene segnalato;
4. guadagno massimo applicabile: +12 dB.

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
