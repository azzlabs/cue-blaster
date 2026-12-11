# 06 — Dinamica e livellamento

Due strumenti diversi, che si combinano:

- il **livellamento** (statico) calcola **un guadagno fisso** per ogni cue, così tutte le tracce hanno lo stesso volume percepito;
- il **compressore** (dinamico) riduce la differenza tra parti forti e piano **dentro** una traccia;
- l'**EQ grafico** (M11b) corregge il timbro della traccia.

L'ordine nella catena di una voce è: `file → guadagno (volume + livellamento) → fade → EQ → compressore → bus dell'uscita → volume master dell'uscita → limiter`.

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
3. **limita** il guadagno in modo che `true_peak + level_gain_db ≤ −1 dBTP`, a meno che sia attivo il limiter master (in quel caso il guadagno è applicato pieno e il limiter fa da rete di sicurezza); il limite viene segnalato;
   - per le cue con **compressore o EQ attivi** il guadagno si cerca sul segnale elaborato (vedi *Livellare attraverso il compressore*), senza limite sul picco;
4. guadagno massimo applicabile: +12 dB;
5. il guadagno si arrotonda a 0,1 dB; tutte le cue livellate insieme sono un solo passo di annulla.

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

- Rilevamento: picco con inviluppo attack/release in dominio logaritmico (rilevatore "decoupled" sulla riduzione di guadagno), ginocchio morbido quadratico.
- **Preset** nell'inspector: "Leggero" (2:1, −12 dB), "Voce/parlato" (3:1, −20 dB), "Contenimento" (6:1, −10 dB, attack 2 ms); tutti con rilascio 150 ms e ginocchio 6 dB. Un preset imposta tutto tranne il makeup e accende il compressore; se i valori non coincidono con un preset il menu mostra "Personalizzato".
- Modificabile a caldo durante la riproduzione: i cambi di makeup seguono l'obiettivo in ~20 ms (niente click trascinando), spegnere il compressore lascia rilasciare la riduzione in corso con il suo tempo di rilascio.
- Un parametro modificato su una cue senza compressore lo crea con i valori di default; **Togli** lo elimina (annullabile).
- Meter della riduzione di guadagno nel pannello "In riproduzione".
- Niente makeup automatico (va d'accordo male col livellamento): quando si accende il compressore su cue già livellate, l'inspector propone "Rianalizzarle con il compressore?".
- **Grafico** (M11b) sotto i parametri: curva statica ingresso → uscita (−60…0 dBFS in ingresso, makeup compreso), la retta 1:1 di riferimento e una linea sulla soglia. Mentre la cue selezionata suona (in sala o in cuffia), un punto mostra il livello attuale: uscita = picco della voce, ingresso stimato come uscita − makeup + riduzione in corso.

### Livellare attraverso il compressore

Il compressore viene dopo il guadagno di livellamento, quindi cambiare il guadagno cambia anche quanto comprime: la relazione tra guadagno e loudness in uscita non è lineare (la pendenza sta tra 1/ratio e 1). Per le cue con compressore o EQ attivi il livellamento (l'EQ entra nella stessa ricerca, prima del compressore):

1. parte dalla stima sul file grezzo (`target − integrated_lufs`);
2. misura il loudness del segnale **guadagno → EQ → compressore** con il render offline (stesso decoder, alla frequenza del file);
3. corregge il guadagno con il metodo delle secanti, fino a 4 misure o a ±0,05 LU dal target; massimo +12 dB (segnalato come limite);
4. applica il guadagno insieme a quello delle altre cue, in un solo passo di annulla. Se durante la ricerca la cue cambia (file, inizio, fine, compressore) resta fuori ed è elencata.

Il volume della cue non entra nella ricerca (come per il livellamento normale). La misura salvata in `analysis` resta quella del file grezzo; il loudness misurato attraverso l'elaborazione, con il guadagno trovato, si salva in `processed_loudness` insieme a una chiave dell'elaborazione (EQ, compressore, inizio e fine). **Rianalizza con elaborazione** nell'inspector (sezioni EQ e Compressore) rifà questo livellamento sulle cue selezionate con EQ o compressore attivi.

- Colonna **LUFS** della lista per le cue con elaborazione attiva: `processed_loudness + volume` se la chiave corrisponde, altrimenti "—" (elaborazione cambiata dopo il livellamento, o cue mai livellata con l'elaborazione). Nell'inspector il guadagno di livellamento è segnato "EQ o compressore cambiati: rianalizza con elaborazione".
- Le cue con compressore livellate prima di M11b non hanno `processed_loudness`: mostrano "—" finché non si rianalizzano.

## EQ grafico

EQ a **10 bande d'ottava** per cue (M11b), prima del compressore.

| Campo (`cue.eq`) | Valori | Default |
| ---------------- | ------ | ------- |
| `enabled`        | bool   | `true` quando lo si crea |
| `gains_db`       | 10 valori, −12 … +12 dB, passo 0,5 (arrotondati al decimo) | tutti 0 |

- Bande ISO: 31,5 · 63 · 125 · 250 · 500 Hz · 1 · 2 · 4 · 8 · 16 kHz. Filtri peaking (Audio EQ Cookbook) con Q = √2 (un'ottava), in forma diretta I: si possono cambiare a caldo senza instabilità. Le bande vicine si sommano: con tutte le bande a +6 dB la risposta supera i +6 dB (comportamento normale di un EQ grafico a Q costante). Bande sopra 0,45 × la frequenza di campionamento si saltano.
- Un EQ spento o piatto non viene calcolato.
- Inspector, sezione **EQ grafico** (prima del Compressore): **Attivo**, menu dei preset, grafico della risposta (20 Hz – 20 kHz, ±15 dB), 10 cursori verticali con il valore sopra e la frequenza sotto, **Rianalizza con elaborazione**, **Togli**. Muovere un cursore su una cue senza EQ lo crea acceso; con più cue selezionate un cursore cambia solo la sua banda su tutte (le altre restano diverse, "≠").
- Preset fissi: Piatto, Taglia i bassi, Voce, Più brillante, Più caldo.
- Accendere l'EQ su cue già livellate propone di rianalizzarle, come il compressore.

## Copia e preset

Per compressore ed EQ, nel menu **⋯** accanto al menu dei preset (M11b):

- **Copia**: copia il compressore (o l'EQ) della prima cue selezionata che ne ha uno, negli appunti dell'app (non nello show).
- **Incolla sulle cue selezionate**: lo sostituisce intero su tutte le cue selezionate (un passo di annulla).
- **Salva come preset dello show…**: chiede un nome e salva nello show (`settings.compressor_presets` / `settings.eq_presets`); un nome già usato (senza distinguere maiuscole e minuscole) viene sostituito.
- **Elimina il preset «…»**: quando il menu mostra un preset dello show.
- I preset dello show compaiono nel menu dei preset dopo quelli fissi, con una ★; scegliendone uno si applica intero (compreso il makeup) e si accende. Salvare ed eliminare preset sono modifiche annullabili, bloccate in modalità scena.

## Limiter master

Uno per ogni uscita (sala e preascolto), dopo il volume master dell'uscita.

- Attivo di default: protegge l'impianto quando più voci si sommano.
- Limiter con lookahead di 1,5 ms, ceiling −1 dBFS, release 50 ms; misura sul picco campione. Il guadagno richiesto da ogni campione è tenuto al minimo per la durata del lookahead, rilasciato e poi mediato sulla stessa durata: scende in modo graduale e raggiunge il valore richiesto quando il campione esce, quindi nessun campione supera il ceiling.
- Indicatore di riduzione ("LIM") accanto al meter master; se lavora più di 3 dB per più di 1 s si accende un avviso giallo ("LIM: abbassa il master"), che resta acceso 2 s.
- Disattivabile dalle impostazioni dello show ("LIM spento" accanto al meter). Da spento resta il clip finale a ±1.
