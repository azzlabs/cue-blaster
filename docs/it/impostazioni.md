# Impostazioni

**Show → Impostazioni…** (`Cmd/Ctrl+,`) apre la finestra delle impostazioni dell'app. Valgono per tutti gli show, restano tra una sessione e l'altra e si applicano subito, senza pulsante "Applica" (nei campi numerici basta `Invio` o passare a un altro campo).

Da non confondere con **Show → Impostazioni dello show…** (`Cmd/Ctrl+Shift+,`), che riguardano solo lo show aperto e si salvano nel file (vedi [Preparare uno show](preparare-uno-show.md#impostazioni-dello-show)).

## Generale

- **Riapri l'ultimo show all'avvio**.
- **Chiedi conferma alla chiusura** se ci sono cue in riproduzione.
- **Analizza automaticamente il loudness** delle cue aggiunte (come in Strumenti).
- **Limite della cache dei media**: lo spazio per l'audio estratto dai video (vedi [Immagini e video](immagini-e-video.md#la-cache-dei-media)).

## Default

I valori con cui nascono le cose nuove. Non cambiano mai show e cue esistenti.

- **Nuovi show**: target loudness, fade di panico, fade-in e fade-out proposti, limiter. Vengono copiati nello show quando lo crei; poi si cambiano nelle Impostazioni dello show.
- **Nuove cue**: volume, curva dei fade, fade-out a fine cue, loop, avvia la successiva, anticipo, esclusività (vedi [Preparare uno show](preparare-uno-show.md#esclusività)). Ad esempio, se lavori sempre con cue concatenate, spunta "Avvia la successiva a fine cue" (le cue nuove nascono con la concatenazione "Dopo la fine").
- **Nuove immagini, video e finestre**: durata delle immagini (vuoto = finché non le fermi), uso dell'audio dei video, adattamento delle cue e delle nuove finestre di uscita.

**Ripristina i default di fabbrica** riporta questa pagina ai valori iniziali.

## Audio

Dispositivo di uscita della sala (il pulsante ↻ rilegge l'elenco se hai appena collegato una scheda), buffer e tono di prova: gli stessi comandi del menu **Audio**.

**Preascolto in cuffia**: attivalo e scegli un dispositivo diverso da quello della sala. "Sala in cuffia" ti fa sentire in cuffia anche il mix della sala; il limiter della cuffia si salva nello show, come il suo volume. Vedi [Uso in scena](uso-in-scena.md#preascolto-in-cuffia).

## Aspetto

- **Tema**: scuro (consigliato in regia), chiaro o come il sistema.
- **Dimensione dell'interfaccia**: da 90% a 150%, per leggere meglio da lontano o su schermi piccoli ad alta risoluzione.
- **Lingua**: automatica (quella del sistema, se è italiano o inglese; altrimenti inglese), italiano o inglese. La nuova lingua si usa dal prossimo avvio dell'app. La guida e l'interfaccia web seguono la lingua dell'app.

## In scena

- **Stop tutto premuto due volte** entro il tempo indicato (default 1 s) diventa uno stop secco di tutto. Se lo togli, `Esc` sfuma sempre; per lo stop secco c'è il pulsante ✕ (o una scorciatoia a scelta).
- **Lampeggio del tempo rimanente**: negli ultimi secondi (default 10) il tempo nel pannello "In riproduzione" diventa rosso e lampeggia. 0 lo spegne.
- **Avvia in modalità scena**: l'app si apre con le modifiche bloccate, pronta per lo spettacolo.

## Scorciatoie

Tutte le azioni di riproduzione e di modifica si possono legare ai tasti che preferisci, ad esempio a un telecomando o a una pedaliera che simula una tastiera.

1. Premi **Impara** accanto all'azione.
2. Premi la nuova combinazione (anche `Esc`, `Tab`, o con `Cmd/Ctrl`, `Alt`, `Shift`).
3. Se la combinazione era già di un'altra azione, l'app chiede se spostarla.

✕ toglie la combinazione, ↻ rimette quella di default; in fondo c'è **Ripristina tutte le scorciatoie**. Le combinazioni cambiate sono in evidenza.

- I tasti senza `Cmd/Ctrl` o `Alt` non funzionano mentre stai scrivendo in un campo dell'inspector, tranne `Esc`.
- Dalla finestra di uscita funzionano solo GO, pausa di tutto, stop tutto, stop secco di tutto, stop audio e stop visivi.
- Restano fisse le scorciatoie standard (nuovo, apri, salva, annulla, taglia/copia/incolla, seleziona tutto), `Cmd/Ctrl+,` per le impostazioni e `Cmd/Ctrl+1…9` per le collezioni.

## Rete

L'**interfaccia web**: una pagina per telefoni e tablet sulla stessa rete, per lanciare le cue e fermarle. Qui la attivi e trovi l'indirizzo, il QR code, il PIN (da scrivere a mano o con **Rigenera**), la porta, il permesso di cambiare il volume master e l'opzione senza cifratura. Tutto in [Interfaccia web](interfaccia-web.md).
