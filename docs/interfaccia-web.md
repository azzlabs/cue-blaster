# Interfaccia web

Da un telefono o da un tablet collegati alla stessa rete del computer puoi lanciare le cue e dare i comandi principali, senza installare nulla: basta il browser. È pensata per chi è sul palco, dietro le quinte o in sala, lontano dalla regia.

Dal web si comanda e basta: non si modifica lo show.

## Attivarla

1. **Show → Impostazioni… → Rete**, spunta **Attiva l'interfaccia web**.
2. Sotto compaiono l'indirizzo della pagina (es. `https://192.168.1.20:7710/`) e il suo **QR code**: inquadralo con la fotocamera del telefono.
3. La prima volta il browser avvisa che il certificato non è verificato. È normale: il certificato l'ha creato Cue Blaster sul tuo computer. Accetta l'avviso, una volta per dispositivo. Se vuoi esserne sicuro, confronta l'impronta del certificato mostrata dal browser con quella della scheda Rete.
4. Inserisci il **PIN** di 6 cifre che vedi nella scheda Rete.

Il dispositivo resta collegato per 30 giorni dall'ultimo uso, anche se riavvii l'app. **Rigenera** cambia il PIN e scollega tutti i dispositivi: fallo se il PIN è finito in mani sbagliate.

Nella barra di stato, in basso a destra, **WEB 2** indica quanti dispositivi sono collegati. Se l'indicatore è rosso, il server non è partito, di solito perché la porta è occupata. Un clic sull'indicatore apre la scheda Rete.

## La pagina

- **In alto**: nome dello show e scelta della collezione. All'inizio la pagina propone la collezione aperta nell'app; poi ogni dispositivo ricorda la sua. Il pallino verde indica che la pagina è collegata.
- **Lista delle cue**:
  - un tocco avvia la cue, un altro la ferma (come un clic nella lista dell'app);
  - tenendo premuta una cue per mezzo secondo ci sposti il playhead, senza avviarla;
  - le cue attive mostrano la barra di avanzamento e il tempo rimanente;
  - il bordo blu è il playhead;
  - sugli slideshow in onda compaiono ⏮ ⏸ ⏭: avanti e indietro mettono in pausa, ⏸ riprende l'autoplay.
- **GO** lancia la cue sotto il playhead della collezione mostrata nella pagina; sotto il pulsante c'è il suo nome. **▲** e **▼** ai lati spostano il playhead sulla cue precedente o successiva; dopo l'ultima il GO indica "Fine della lista".
- **STOP TUTTO** ferma tutto con la dissolvenza di panico. Toccato due volte di seguito diventa uno stop secco, se lo hai attivato in Impostazioni → In scena.
- **⏸** mette in pausa tutto, o riprende.
- **Visivi** e **Audio** sono i due stop azzurri della barra dell'app: fermano solo le cue con immagini e video, o solo quelle audio.
- **STOP SECCO** ferma subito tutto, senza dissolvenza. Per evitare tocchi per sbaglio chiede un secondo tocco entro 2 secondi.
- **Master**: volume della sala, con il cursore o ±1 dB. Sotto, il meter della sala.

Se la connessione cade compare una striscia rossa e i pulsanti si bloccano: la pagina si ricollega da sola. I comandi dati mentre è scollegata non vengono eseguiti dopo, in ritardo.

## Opzioni

Nella scheda **Rete**:

- **Porta**: 7710 di default. Cambiala se è già usata da un altro programma.
- **Il web può cambiare il volume master**: togli la spunta per nascondere il volume nella pagina.
- **Interfaccia web senza cifratura (HTTP)**: niente avviso del browser, ma PIN e comandi viaggiano in chiaro e chiunque sulla rete li può leggere. Usala solo su reti di cui ti fidi. In HTTP la porta di default è 7712.

## Se non si collega

- Telefono e computer devono essere sulla **stessa rete**. Le reti Wi-Fi "ospiti" spesso isolano i dispositivi tra loro.
- Il firewall del computer può bloccare la porta: alla prima attivazione macOS e Windows chiedono se permettere le connessioni in entrata a Cue Blaster. Rispondi di sì.
- Se il computer cambia rete o indirizzo, Cue Blaster crea un certificato nuovo e il browser mostra di nuovo l'avviso.
