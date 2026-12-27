# Cue Blaster — note per Claude

## Versioni

Le versioni sono `major.minor.patch` (vedi [docs/it/compilazione.md](docs/it/compilazione.md#versione)):

- il file `VERSION` contiene la versione del commit che l'ha modificato per ultimo;
- **la patch cresce da sola**: ogni commit successivo aggiunge 1 ([`scripts/version.sh`](scripts/version.sh)). Non va mai cambiata a mano;
- **minor e major le cambia Claude**, modificando `VERSION` nello stesso commit della modifica che le giustifica, con la patch a 0 (`1.4.7` → `1.5.0`, `1.5.3` → `2.0.0`).

### Quando aumentare la minor

Con un commit che porta all'utente qualcosa che prima non poteva fare:

- una milestone della [roadmap](specs/07-roadmap.md) completata (commit "Step M…"). Le milestone divise in passi (M11f-1, M11f-2) prendono una sola minor, al primo passo;
- fuori dalla roadmap, una funzionalità nuova e visibile: un tipo di cue, una finestra, un pannello o una scheda delle impostazioni, un comando di controllo esterno (MIDI, OSC, web), un formato di file supportato, un campo nuovo nel file di show.

### Quando aumentare la major

- Quando si completa una "vN" della roadmap: la **2.0.0** arriva con M13, quando un secondo computer può controllare il master in rete.
- Con un cambiamento incompatibile: un file `.cueshow` salvato che le versioni precedenti non aprono più, impostazioni o protocollo (web, OSC, MIDI) che smettono di funzionare come prima, una funzionalità tolta.

### Quando lasciare la patch automatica (non toccare `VERSION`)

Correzioni di bug, rifiniture di funzioni che esistono già, prestazioni, refactoring, test, documentazione, build, CI. Esempi presi dalla storia del progetto: "Rotella del mouse sui cursori", "Inspector: i titoli delle sezioni non spariscono più", "Windows build fix".

Se non è chiaro se un commit merita la minor, lascia la patch e chiedilo nella risposta all'utente.

### Cosa fare quando si cambia `VERSION`

- Aggiorna la tabella [Versioni](specs/07-roadmap.md#versioni) della roadmap e la riga "Versione" sotto il titolo della milestone (la versione non va nel titolo: cambierebbe l'ancora dei link).
- Scrivi la nuova versione nel messaggio di commit (per esempio "Step M12 - Protocollo e master (1.3.0)").
- Non creare e non pushare tag `v…` senza che l'utente lo chieda: un tag avvia la release su GitHub.
- `cmd/cueblaster/FyneApp.toml` non va aggiornato: `scripts/package.sh` passa a fyne versione e build calcolate e rimette il file com'era.
