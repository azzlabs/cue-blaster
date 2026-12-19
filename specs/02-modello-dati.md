# 02 — Modello dati e file di show

## Entità

```
Show
├── settings (ShowSettings)
└── collections []Collection
        └── cues []Cue
```

L'applicazione apre **uno show alla volta** (come VLC apre una playlist). Le collezioni di uno show sono tutte disponibili insieme: si possono avere voci attive da più collezioni contemporaneamente.

### Show

| Campo         | Tipo           | Descrizione                                   |
| ------------- | -------------- | --------------------------------------------- |
| `version`     | int            | Versione del formato del file (parte da `1`)  |
| `id`          | string (UUID)  |                                               |
| `name`        | string         |                                               |
| `settings`    | ShowSettings   |                                               |
| `collections` | []Collection   | Ordinate come nella barra laterale            |

### ShowSettings

| Campo                  | Tipo    | Default    | Descrizione                                                                 |
| ---------------------- | ------- | ---------- | --------------------------------------------------------------------------- |
| `outputs.main`         | Output  |            | Uscita principale (sala)                                                    |
| `outputs.preview`      | Output  | disattivata | Uscita di preascolto (cuffie), M10: nello show solo volume master e limiter |
| `video_outputs`        | []VideoOutput | `[]` | Finestre di uscita video (vedi sotto)                                      |
| `panic_fade`           | float s | `1.0`      | Durata della dissolvenza del panico                                         |
| `loudness_target_lufs` | float   | `-16`      | Riferimento del livellamento automatico; i nuovi show prendono il default dalle impostazioni dell'app |
| `default_fade_in`      | float s | `0`        | Valori proposti alle nuove cue                                              |
| `default_fade_out`     | float s | `2.0`      |                                                                             |
| `compressor_presets`   | [{name, compressor}] | assente | Preset di compressore dello show (M11b), vedi [06](06-dinamica-livellamento.md#copia-e-preset) |
| `eq_presets`           | [{name, eq}] | assente   | Preset di EQ dello show (M11b)                                              |

### Output

| Campo       | Tipo   | Default (main) | Default (preview) | Descrizione                                                     |
| ----------- | ------ | -------------- | ----------------- | --------------------------------------------------------------- |
| `enabled`   | bool   | `true`         | `false`           | L'uscita principale è sempre attiva                             |
| `device`    | string | `""`           | `""`              | ID/nome del dispositivo; vuoto = predefinito di sistema         |
| `volume_db` | float  | `0`            | `0`               | **Volume master** dell'uscita, da −∞ a +6 dB                    |
| `limiter`   | bool   | `true`         | `true`            | Limiter di sicurezza (vedi [06](06-dinamica-livellamento.md#limiter-master)) |

I dispositivi (e l'attivazione del preascolto) sono impostazioni dell'**app**, non dello show: dipendono dal computer su cui si suona (`enabled` e `device` restano nel file solo per compatibilità e non si usano). Nello show stanno volume master e limiter di ogni uscita. Se il dispositivo salvato non esiste si usa il predefinito (sala) o si spegne il preascolto, con un avviso. Il preascolto non può usare lo stesso dispositivo della sala.

### VideoOutput

`settings.video_outputs` è una lista (vuota di default; la prima cue visiva aggiunta crea "Uscita 1"). Vedi [08](08-video.md#finestre-di-uscita-video).

| Campo          | Tipo     | Default     | Descrizione                                                       |
| -------------- | -------- | ----------- | ----------------------------------------------------------------- |
| `id`           | string (UUID) |        |                                                                   |
| `name`         | string   | "Uscita N"  |                                                                   |
| `screen`       | Screen \| null | `null` | Schermo preferito: `{ "name": "HDMI-1", "width": 1920, "height": 1080 }`; `null` = principale |
| `geometry`     | [4]int   | 960×540 centrata | `x, y, w, h` in modalità finestra, relativi allo schermo      |
| `borderless`   | bool     | `false`     |                                                                   |
| `fullscreen`   | bool     | `false`     |                                                                   |
| `background`   | string \| null | `null` | Immagine mostrata a riposo; `null` = nero                         |
| `fit`          | enum     | `contain`   | Adattamento predefinito delle cue                                 |
| `framing`      | Framing \| null | `null` | Inquadratura predefinita delle cue; `null` = centrata, zoom 100 % |
| `open_on_load` | bool     | `true`      |                                                                   |
| `mirror_of`    | string \| null | `null` | ID dell'uscita di cui è **specchio** (M11e); `null` = uscita normale. Non può essere a sua volta uno specchio |

### Framing

Inquadratura di un visivo nella finestra (vedi [08](08-video.md#inquadratura-e-luminosità)): si applica dopo l'adattamento.

| Campo  | Tipo  | Default | Descrizione                                                                              |
| ------ | ----- | ------- | ---------------------------------------------------------------------------------------- |
| `x`    | float | `0`     | Spostamento orizzontale in frazioni della larghezza della finestra (−1…1, positivo a destra) |
| `y`    | float | `0`     | Spostamento verticale in frazioni dell'altezza (−1…1, positivo in basso)                  |
| `zoom` | float | `1`     | Fattore di scala attorno al centro (0,1…10)                                               |

### Collection

| Campo   | Tipo          | Descrizione                   |
| ------- | ------------- | ----------------------------- |
| `id`    | string (UUID) |                               |
| `name`  | string        |                               |
| `color` | string        | Facoltativo, per riconoscerla |
| `background` | CollectionBackground \| assente | Sfondo della collezione attiva: `{"file": …, "output": id \| null}` (immagine o video; percorso relativo come gli altri media; `output` `null` = prima finestra). Vedi [08](08-video.md#sfondo-della-collezione) |
| `cues`  | []Cue         | Ordinate                      |

Il playhead **non** si salva nel file: alla riapertura è sulla prima cue.

### Cue

| Campo             | Tipo             | Default      | Descrizione                                                                                     |
| ----------------- | ---------------- | ------------ | ----------------------------------------------------------------------------------------------- |
| `id`              | string (UUID)    |              |                                                                                                 |
| `number`          | string           | progressivo  | Numero mostrato in lista (stringa: ammette "1", "1.5", "A3")                                    |
| `name`            | string           | nome file    |                                                                                                 |
| `audio_file`      | string \| null   |              | File audio. Percorso **relativo alla cartella dello show** quando possibile, altrimenti assoluto |
| `visual`          | Visual \| null   | `null`       | Immagine o video (vedi sotto e [08](08-video.md)). Almeno uno tra `audio_file`, `visual` e `midi_out` è presente |
| `midi_out`        | MIDIOut \| assente | assente    | Cue MIDI (M11g): il messaggio da mandare; esclude audio e visivo. Vedi [10](10-controllo-esterno.md#cue-midi-m11g) |
| `notes`           | string           | `""`         | Note per l'operatore                                                                            |
| `color`           | string           | `""`         |                                                                                                 |
| `volume_db`       | float            | `0`          | Guadagno manuale, da −∞ (`null`/−120) a +12 dB                                                  |
| `level_gain_db`   | float \| null    | `null`       | Guadagno calcolato dal livellamento; `null` = non applicato                                     |
| `start`           | float s          | `0`          | Punto di inizio (taglio rapido iniziale)                                                        |
| `end`             | float s \| null  | `null`       | Punto di fine (taglio rapido finale); `null` = fine del file. Vincolo: `0 ≤ start < end ≤ durata` |
| `fade_in`         | float s          | default show |                                                                                                 |
| `fade_out`        | float s          | default show | Usata dallo **stop**                                                                            |
| `fade_out_at_end` | bool             | `false`      | Se attivo, la dissolvenza di uscita parte in automatico `fade_out` secondi prima della fine     |
| `fade_curve`      | enum             | `equal_power` | `linear`, `equal_power`, `exponential` (vedi [03](03-motore-audio.md#curve-di-dissolvenza))   |
| `loop`            | bool             | `false`      | Ripete tra inizio e fine finché non viene fermata (proposta: utile per ambienti/tappeti)        |
| `follow`          | enum             | `none`       | `none`, `after` (parte la successiva a fine cue), `with` (parte insieme a questa, M9). Vedi [04](04-cue-riproduzione.md#concatenazione) |
| `follow_overlap`  | float s          | `0`          | Con `follow = after`: anticipo con cui parte la successiva (sovrapposizione / crossfade)        |
| `follow_delay`    | float s          | `0`          | Con `follow = with`: ritardo con cui parte la successiva. Assente = 0                           |
| `stop_others`     | bool             | `false`      | Quando parte, ferma tutte le altre cue attive (vedi [04](04-cue-riproduzione.md#esclusività))   |
| `stop_on_other_start` | bool         | `true` per le cue nuove | Si ferma quando parte un'altra cue. Assente nei file vecchi = `false` (gli show esistenti non cambiano) |
| `trigger`         | Trigger \| assente | assente    | Nota, CC o Program Change MIDI che avvia la cue (M11); via OSC le cue si raggiungono per numero. Vedi [10](10-controllo-esterno.md#trigger-delle-cue) |
| `trigger_mode`    | enum             | `restart`    | Cosa fa il trigger se la cue è già attiva: `restart`, `toggle`, `hold`. Assente = `restart`       |
| `compressor`      | Compressor \| null | `null`     | Vedi [06](06-dinamica-livellamento.md)                                                          |
| `eq`              | EQ \| assente   | assente      | EQ grafico a 10 bande (M11b): `{"enabled": true, "gains_db": [10 valori]}`. Vedi [06](06-dinamica-livellamento.md#eq-grafico) |
| `processed_loudness` | {key, lufs} \| assente | assente | Loudness misurato attraverso EQ e compressore al livellamento; vale finché `key` corrisponde all'elaborazione attuale |
| `analysis`        | Analysis \| null | `null`       | Cache dei risultati di analisi della traccia audio                                              |

Guadagno effettivo della cue = `volume_db + (level_gain_db ?? 0)`.

La **traccia audio** della cue è `audio_file` oppure, per una cue video, l'audio estratto dal video. Volume, livellamento, compressore e analisi si riferiscono a lei. In v1 `audio_file` e un `visual` di tipo video non possono stare insieme (⏭ Fase 2).

### Visual

| Campo            | Tipo            | Default       | Descrizione                                                                               |
| ---------------- | --------------- | ------------- | ----------------------------------------------------------------------------------------- |
| `kind`           | enum            | dal file      | `image`, `video`, `slideshow` (M11f)                                                      |
| `file`           | string          |               | Stesse regole dei percorsi di `audio_file`; per `slideshow` è una **cartella**            |
| `output`         | string \| null  | `null`        | ID della finestra di uscita; `null` = la prima definita                                   |
| `image_duration` | float s \| null | `null`        | Solo immagini senza audio: durata; `null` = finché non viene fermata                      |
| `fit`            | enum \| null    | `null`        | `contain`, `cover`, `stretch`; `null` = default della finestra                            |
| `use_video_audio` | bool           | `true`        | Solo video: usa la traccia audio del video                                                |
| `framing`        | Framing \| null | `null`        | Inquadratura; `null` = quella della finestra di uscita                                     |
| `brightness`     | float \| null   | `null`        | Luminosità massima 0…1; `null` = 1. I fade lavorano sotto questo livello                   |
| `slide_duration` | float s \| null | `null`        | Solo slideshow: tempo per immagine, dissolvenza compresa; `null` = 5 s (minimo 0,5)        |
| `slide_crossfade` | float s \| null | `null`       | Solo slideshow: dissolvenza incrociata; `null` = 1 s; al massimo metà di `slide_duration`  |
| `slide_loop`     | bool \| null    | `null`        | Solo slideshow: ricomincia dopo l'ultima immagine; `null` = sì                             |

### MIDIOut

| Campo            | Tipo            | Default | Descrizione                                                                |
| ---------------- | --------------- | ------- | -------------------------------------------------------------------------- |
| `type`           | enum            |         | `note_on`, `note_off`, `cc`, `program`                                     |
| `channel`        | int             | `1`     | 1–16                                                                       |
| `number`         | int             | `60`    | Nota, controller o programma (0–127)                                       |
| `value`          | int             | `127`   | Velocity o valore del CC (0–127); ignorato per `program`                   |
| `note_off_after` | float s \| null | `null`  | Solo `note_on`: secondi dopo cui mandare il Note Off; `null` = mai         |

### Analysis (cache)

| Campo               | Tipo    | Descrizione                                                        |
| ------------------- | ------- | ------------------------------------------------------------------ |
| `file_size`         | int     | Per invalidare la cache se il file cambia                          |
| `file_mtime`        | string  | RFC 3339                                                           |
| `duration`          | float s |                                                                    |
| `sample_rate`       | int     |                                                                    |
| `channels`          | int     |                                                                    |
| `integrated_lufs`   | float   | Misurato tra `start` ed `end` al momento dell'analisi              |
| `true_peak_dbtp`    | float   |                                                                    |
| `measured_range`    | [2]float | `start`/`end` usati per la misura (`end` 0 = fine del file): se cambiano, la misura è vecchia. `null` = non misurato. Con `integrated_lufs` `null` e `measured_range` presente la cue è stata misurata ma è silenziosa o più corta di 400 ms. Come la forma d'onda, la misura è una cache e non rende lo show "modificato" |
| `waveform`          | string  | Riepilogo della forma d'onda per la UI: base64 di coppie (min, max) in int8 (−127…127) su tutti i canali, fino a 1000 blocchi (almeno 256 frame per blocco). Calcolato in background dopo la preparazione; è una cache, non rende lo show "modificato" |

## File di show

- Estensione **`.cueshow`**, JSON indentato, UTF-8.
- Il file contiene solo riferimenti ai media, non i media. L'audio estratto dai video sta nella cache dell'utente, non accanto allo show (si rigenera).
- Scrittura atomica: si scrive su `<nome>.tmp` e poi si rinomina.
- **Migrazioni**: al caricamento, se `version` è inferiore a quella corrente si applicano le migrazioni in ordine; se è superiore si rifiuta con un messaggio chiaro.
- **File mancanti**: lo show si apre comunque; le cue senza file sono segnalate in rosso e non avviabili. All'apertura, se mancano file, la UI propone di cercarli. Comando **Show → Ricollega file mancanti…** (`RelinkMissing`), che cerca per nome in una cartella scelta e ricollega in blocco:
  - ricerca ricorsiva, saltando le cartelle nascoste, nomi confrontati senza distinguere maiuscole e minuscole (lo show può venire da un altro sistema; anche i percorsi Windows con `\` sono riconosciuti); si ferma dopo 200 000 voci per non bloccarsi su un disco intero;
  - se più file hanno lo stesso nome vince quello che condivide più cartelle finali con il percorso originale, a parità il primo in ordine alfabetico;
  - tutte le cue ricollegate sono un solo passo di annulla; se il file trovato ha la stessa dimensione, l'analisi (loudness, forma d'onda) resta valida;
  - la scansione del disco avviene senza bloccare il nucleo; il risultato arriva come messaggio ("ricollegati N file, M ancora mancanti");
  - sostituendo a mano il file di una cue mancante (**Sostituisci…**), la UI propone di cercare gli altri nella stessa cartella.
- ⏭ Fase 2: "Raccogli show" — copia tutti gli audio in una cartella `audio/` accanto allo show e aggiorna i percorsi.

### Esempio

```json
{
  "version": 1,
  "id": "6f1c…",
  "name": "Spettacolo di fine anno",
  "settings": {
    "outputs": {
      "main":    { "enabled": true,  "device": "", "volume_db": 0,  "limiter": true },
      "preview": { "enabled": false, "device": "", "volume_db": -6, "limiter": true }
    },
    "video_outputs": [
      { "id": "v01…", "name": "Proiettore", "screen": { "name": "HDMI-1", "width": 1920, "height": 1080 },
        "geometry": [480, 270, 960, 540], "borderless": true, "fullscreen": true,
        "background": "img/logo.png", "fit": "contain", "framing": null, "open_on_load": true,
        "mirror_of": null },
      { "id": "v02…", "name": "Monitor palco", "screen": null, "geometry": [0, 0, 960, 540],
        "borderless": false, "fullscreen": false, "background": null, "fit": "contain",
        "framing": null, "open_on_load": true, "mirror_of": "v01…" }
    ],
    "panic_fade": 1.0, "loudness_target_lufs": -16, "default_fade_in": 0, "default_fade_out": 2.0
  },
  "collections": [
    {
      "id": "a12…", "name": "Atto 1", "color": "#3b82f6",
      "cues": [
        { "id": "c01…", "number": "1", "name": "Apertura", "audio_file": "audio/apertura.flac",
          "visual": { "kind": "image", "file": "img/titolo.png", "output": "v01…",
                      "image_duration": null, "fit": null, "use_video_audio": true,
                      "framing": { "x": 0, "y": -0.1, "zoom": 1.2 }, "brightness": 0.8 },
          "volume_db": -3, "level_gain_db": -1.8, "start": 0, "end": null,
          "fade_in": 0, "fade_out": 3, "fade_out_at_end": false, "fade_curve": "equal_power",
          "loop": false, "follow": "after", "follow_overlap": 2,
          "stop_others": false, "stop_on_other_start": true, "compressor": null, "analysis": null }
      ]
    }
  ]
}
```

## Impostazioni dell'applicazione

Salvate con `fyne.Preferences` (non nello show):

- dispositivo audio, dimensione del buffer (frame) e frequenza di campionamento preferita;
- preascolto (M10): attivo, dispositivo, sala in cuffia;
- controllo esterno (M11): ingressi MIDI, OSC (attivo, porta, solo da questo computer), comandi globali mappati su MIDI;
- file recenti (max 10), ultima cartella, riapertura dell'ultimo show all'avvio;
- default dei nuovi show (copiati nello show alla creazione): target loudness (−16 LUFS), fade di panico (1 s), fade-in (0) e fade-out (2 s) proposti, limiter (sì);
- default delle nuove cue, solo nell'app: volume, curva, fade-out a fine cue, loop, concatenazione, anticipo, durata delle immagini, audio dei video, adattamento; adattamento delle nuove finestre di uscita;
- tema (scuro / chiaro / sistema) e dimensione dell'interfaccia;
- pannelli chiusi (barra laterale, inspector) e sezioni dell'inspector chiuse;
- comportamento in scena: doppio "stop tutto" = stop secco e sua finestra, lampeggio del tempo rimanente, avvio in modalità scena;
- scorciatoie rimappate (solo quelle diverse dal default);
- dimensioni e layout della finestra;
- conferma alla chiusura con voci attive (default sì);
- analisi automatica del loudness;
- limite della cache dei media (default 5 GB; Video → Cache dei media…);
- interfaccia web (M11h): attiva, porta, HTTP, PIN, hash delle sessioni, volume dal web; il certificato in file a parte nella stessa cartella;
- (v2) rete: porta, PIN dello slave, abbinamenti salvati (token e impronta del certificato), dispositivo audio locale dello slave.
