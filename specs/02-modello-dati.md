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
| `outputs.preview`      | Output  | disattivata | Uscita di preascolto (cuffie). ⏭ Fase 2 per l'audio; il campo esiste da v1 |
| `video_outputs`        | []VideoOutput | `[]` | Finestre di uscita video (vedi sotto)                                      |
| `panic_fade`           | float s | `1.0`      | Durata della dissolvenza del panico                                         |
| `loudness_target_lufs` | float   | `-16`      | Riferimento del livellamento automatico; i nuovi show prendono il default dalle impostazioni dell'app |
| `default_fade_in`      | float s | `0`        | Valori proposti alle nuove cue                                              |
| `default_fade_out`     | float s | `2.0`      |                                                                             |

### Output

| Campo       | Tipo   | Default (main) | Default (preview) | Descrizione                                                     |
| ----------- | ------ | -------------- | ----------------- | --------------------------------------------------------------- |
| `enabled`   | bool   | `true`         | `false`           | L'uscita principale è sempre attiva                             |
| `device`    | string | `""`           | `""`              | ID/nome del dispositivo; vuoto = predefinito di sistema         |
| `volume_db` | float  | `0`            | `0`               | **Volume master** dell'uscita, da −∞ a +6 dB                    |
| `limiter`   | bool   | `true`         | `true`            | Limiter di sicurezza (vedi [06](06-dinamica-livellamento.md#limiter-master)) |

I dispositivi sono salvati nello show perché dipendono dall'impianto; se all'apertura non esistono si usa il predefinito e si mostra un avviso. Il preascolto non può usare lo stesso dispositivo **e** gli stessi canali dell'uscita principale (avviso in configurazione).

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
| `open_on_load` | bool     | `true`      |                                                                   |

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
| `visual`          | Visual \| null   | `null`       | Immagine o video (vedi sotto e [08](08-video.md)). Almeno uno tra `audio_file` e `visual` è presente |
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
| `follow`          | enum             | `none`       | `none`, `after` (parte la successiva a fine cue). Vedi [04](04-cue-riproduzione.md#concatenazione) |
| `follow_overlap`  | float s          | `0`          | Con `follow = after`: anticipo con cui parte la successiva (sovrapposizione / crossfade)        |
| `stop_others`     | bool             | `false`      | Quando parte, ferma tutte le altre cue attive (vedi [04](04-cue-riproduzione.md#esclusività))   |
| `stop_on_other_start` | bool         | `true` per le cue nuove | Si ferma quando parte un'altra cue. Assente nei file vecchi = `false` (gli show esistenti non cambiano) |
| `compressor`      | Compressor \| null | `null`     | Vedi [06](06-dinamica-livellamento.md)                                                          |
| `analysis`        | Analysis \| null | `null`       | Cache dei risultati di analisi della traccia audio                                              |

Guadagno effettivo della cue = `volume_db + (level_gain_db ?? 0)`.

La **traccia audio** della cue è `audio_file` oppure, per una cue video, l'audio estratto dal video. Volume, livellamento, compressore e analisi si riferiscono a lei. In v1 `audio_file` e un `visual` di tipo video non possono stare insieme (⏭ Fase 2).

### Visual

| Campo            | Tipo            | Default       | Descrizione                                                                               |
| ---------------- | --------------- | ------------- | ----------------------------------------------------------------------------------------- |
| `kind`           | enum            | dal file      | `image`, `video`                                                                          |
| `file`           | string          |               | Stesse regole dei percorsi di `audio_file`                                                |
| `output`         | string \| null  | `null`        | ID della finestra di uscita; `null` = la prima definita                                   |
| `image_duration` | float s \| null | `null`        | Solo immagini senza audio: durata; `null` = finché non viene fermata                      |
| `fit`            | enum \| null    | `null`        | `contain`, `cover`, `stretch`; `null` = default della finestra                            |
| `use_video_audio` | bool           | `true`        | Solo video: usa la traccia audio del video                                                |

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
        "background": "img/logo.png", "fit": "contain", "open_on_load": true }
    ],
    "panic_fade": 1.0, "loudness_target_lufs": -16, "default_fade_in": 0, "default_fade_out": 2.0
  },
  "collections": [
    {
      "id": "a12…", "name": "Atto 1", "color": "#3b82f6",
      "cues": [
        { "id": "c01…", "number": "1", "name": "Apertura", "audio_file": "audio/apertura.flac",
          "visual": { "kind": "image", "file": "img/titolo.png", "output": "v01…",
                      "image_duration": null, "fit": null, "use_video_audio": true },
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
- file recenti (max 10), ultima cartella, riapertura dell'ultimo show all'avvio;
- default dei nuovi show (copiati nello show alla creazione): target loudness (−16 LUFS), fade di panico (1 s), fade-in (0) e fade-out (2 s) proposti, limiter (sì);
- default delle nuove cue, solo nell'app: volume, curva, fade-out a fine cue, loop, concatenazione, anticipo, durata delle immagini, audio dei video, adattamento; adattamento delle nuove finestre di uscita;
- tema (scuro / chiaro / sistema) e dimensione dell'interfaccia;
- comportamento in scena: doppio "stop tutto" = stop secco e sua finestra, lampeggio del tempo rimanente, avvio in modalità scena;
- scorciatoie rimappate (solo quelle diverse dal default);
- dimensioni e layout della finestra;
- conferma alla chiusura con voci attive (default sì);
- analisi automatica del loudness;
- limite della cache dei media (default 5 GB; Video → Cache dei media…);
- (v2) rete: porta, PIN dello slave e del web, abbinamenti salvati (token e impronta del certificato), dispositivo audio locale dello slave.
