/* Cue Blaster — interfaccia web (vedi specs/09-rete.md#la-pagina). */
(function ($) {
  "use strict";

  var ws = null;
  var connected = false;
  var retry = 500;
  var retryTimer = null;
  var snap = null;          // ultimo snapshot
  var live = { cues: [] };  // ultimo stato live
  var colId = null;         // collezione mostrata
  var volDragUntil = 0;     // ignora il volume dal server mentre si trascina
  var volSendTimer = null;
  var cutArmed = null;
  var toastTimer = null;

  var ICON_PREV = '<svg viewBox="0 0 24 24"><path d="M6 5h2v14H6zm3.5 7L18 5.5v13z"/></svg>';
  var ICON_NEXT = '<svg viewBox="0 0 24 24"><path d="M16 5h2v14h-2zM6 5.5 14.5 12 6 18.5z"/></svg>';
  var ICON_PAUSE = '<svg viewBox="0 0 24 24"><path d="M7 5h4v14H7zm6 0h4v14h-4z"/></svg>';
  var ICON_PLAY = '<svg viewBox="0 0 24 24"><path d="M7 4.5v15L19.5 12z"/></svg>';

  function storeGet(k) { try { return window.localStorage.getItem(k); } catch (e) { return null; } }
  function storeSet(k, v) { try { window.localStorage.setItem(k, v); } catch (e) { /* niente */ } }

  // ------------------------------------------------------------ accesso

  function showLogin(msg) {
    disconnect();
    $("#app").prop("hidden", true);
    $("#login").prop("hidden", false);
    $("#login-error").text(msg || "");
    $("#pin").val("").trigger("focus");
    updatePINKeyboard();
  }

  // updatePINKeyboard sceglie la tastiera del campo PIN: tastierino numerico
  // per un PIN di sole cifre, tastiera completa per uno alfanumerico.
  function updatePINKeyboard() {
    $.ajax({ url: "api/session", method: "GET", cache: false }).fail(function (x) {
      var r = x.responseJSON || {};
      if (x.status === 401) { $("#pin").attr("inputmode", r.numeric === false ? "text" : "numeric"); }
    });
  }

  function showApp() {
    $("#login").prop("hidden", true);
    $("#app").prop("hidden", false);
  }

  function checkSession() {
    $.ajax({ url: "api/session", method: "GET", cache: false })
      .done(function () { showApp(); connect(); })
      .fail(function (x) {
        if (x.status === 401) { showLogin(); } else { scheduleReconnect(); }
      });
  }

  $("#login-form").on("submit", function (e) {
    e.preventDefault();
    var pin = $.trim($("#pin").val());
    $.ajax({ url: "api/login", method: "POST", contentType: "application/json", data: JSON.stringify({ pin: pin }) })
      .done(function () { $("#login-error").text(""); showApp(); connect(); })
      .fail(function (x) {
        var r = x.responseJSON || {};
        if (x.status === 429) {
          $("#login-error").text("Troppi tentativi. Riprova tra " + (r.retry || 60) + " s.");
        } else if (x.status === 401) {
          $("#login-error").text("PIN errato.");
        } else {
          $("#login-error").text("Cue Blaster non risponde.");
        }
        $("#pin").val("").trigger("focus");
      });
  });

  $("#logout").on("click", function () {
    $.ajax({ url: "api/logout", method: "POST" }).always(function () { showLogin(); });
  });

  // ------------------------------------------------------------ connessione

  function connect() {
    if (ws) { return; }
    clearTimeout(retryTimer);
    var url = (location.protocol === "https:" ? "wss://" : "ws://") + location.host + "/web/ws";
    var sock = new WebSocket(url);
    var opened = false;
    ws = sock;
    sock.onopen = function () { opened = true; retry = 500; setConnected(true); };
    sock.onmessage = function (e) {
      var msg;
      try { msg = JSON.parse(e.data); } catch (err) { return; }
      if (msg.type === "snapshot") { onSnapshot(msg); }
      else if (msg.type === "live") { onLive(msg); }
      else if (msg.type === "error") { toast(msg.message); }
    };
    sock.onclose = function (e) {
      if (ws !== sock) { return; }
      ws = null;
      setConnected(false);
      if (e.code === 1008) { showLogin("Sessione chiusa: inserisci di nuovo il PIN."); return; }
      if (!opened) { // rifiutata: sessione scaduta o app irraggiungibile
        retryTimer = setTimeout(checkSession, retry);
        retry = Math.min(retry * 2, 5000);
        return;
      }
      scheduleReconnect();
    };
  }

  function scheduleReconnect() {
    clearTimeout(retryTimer);
    retryTimer = setTimeout(connect, retry);
    retry = Math.min(retry * 2, 5000);
  }

  function disconnect() {
    clearTimeout(retryTimer);
    if (ws) { var s = ws; ws = null; s.close(); }
    setConnected(false);
  }

  function setConnected(on) {
    connected = on;
    $("#conn").toggleClass("ok", on).attr("title", on ? "Collegato" : "Non collegato");
    $("#banner").prop("hidden", on || $("#app").prop("hidden"));
    $("#app button:not(#logout), #app input, #app select").prop("disabled", !on);
  }

  function send(cmd) {
    if (!ws || !connected) { return; }
    ws.send(JSON.stringify(cmd));
  }

  function toast(msg) {
    clearTimeout(toastTimer);
    $("#toast").text(msg).prop("hidden", false);
    toastTimer = setTimeout(function () { $("#toast").prop("hidden", true); }, 3500);
  }

  // ------------------------------------------------------------ snapshot

  function collection() {
    if (!snap) { return null; }
    for (var i = 0; i < snap.collections.length; i++) {
      if (snap.collections[i].id === colId) { return snap.collections[i]; }
    }
    return null;
  }

  function onSnapshot(s) {
    snap = s;
    $("#show-name").text(s.show || "Senza titolo");
    if (!collection()) {
      colId = storeGet("cb.collection");
      if (!collection()) { colId = s.active_collection; }
      if (!collection() && s.collections.length) { colId = s.collections[0].id; }
    }
    var $sel = $("#collection").empty();
    $.each(s.collections, function (_, c) {
      $("<option>").val(c.id).text(c.name).appendTo($sel);
    });
    $sel.val(colId);
    $("#volume").prop("hidden", !s.volume);
    renderCues();
    renderLive();
  }

  $("#collection").on("change", function () {
    colId = $(this).val();
    storeSet("cb.collection", colId);
    renderCues();
    renderLive();
  });

  function safeColor(c) { return /^#[0-9a-f]{3,8}$/i.test(c || "") ? c : ""; }

  function fmtTime(s) {
    if (s == null || !isFinite(s)) { return "—"; }
    s = Math.max(0, s);
    var m = Math.floor(s / 60), sec = Math.floor(s % 60);
    var h = Math.floor(m / 60);
    if (h > 0) { m = m % 60; return h + ":" + (m < 10 ? "0" : "") + m + ":" + (sec < 10 ? "0" : "") + sec; }
    return m + ":" + (sec < 10 ? "0" : "") + sec;
  }

  var KIND = {
    audio: "Audio", image: "Immagine", video: "Video", image_audio: "Immagine e audio",
    slideshow: "Slideshow", slideshow_audio: "Slideshow e audio", midi: "MIDI"
  };

  function staticTime(q) {
    if (q.kind === "midi") { return ""; }
    if (q.duration != null) { return fmtTime(q.duration); }
    return q.infinite ? "∞" : "—";
  }

  function renderCues() {
    var col = collection();
    var $list = $("#cues").empty();
    if (!col) { $list.append($("<li class='empty'>").text("Nessuna collezione")); updateGo(); return; }
    if (!col.cues.length) { $list.append($("<li class='empty'>").text("Nessuna cue in questa collezione")); }
    $.each(col.cues, function (_, q) {
      var sub = KIND[q.kind] || q.kind;
      if (q.detail) { sub += " · " + q.detail; }
      var $li = $("<li class='cue'>").attr("data-id", q.id);
      $("<span class='swatch'>").css("background", safeColor(q.color)).appendTo($li);
      $("<span class='num'>").text(q.number).appendTo($li);
      var $main = $("<div class='main'>").appendTo($li);
      $("<div class='name'>").text(q.name).appendTo($main);
      var $sub = $("<div class='sub'>").text(sub).appendTo($main);
      if (q.status === "missing") { $("<span class='warn'>").text(" · file mancante").appendTo($sub); }
      if (q.status === "error") { $("<span class='warn'>").text(" · non disponibile").appendTo($sub); }
      if (q.status === "missing" || q.status === "error") { $li.addClass("unavailable"); }
      if (q.slideshow) {
        var $sl = $("<div class='slide' hidden>").appendTo($li);
        $("<button type='button' data-delta='-1' aria-label='Immagine precedente'>").html(ICON_PREV).appendTo($sl);
        $("<button type='button' class='slide-pause' aria-label='Pausa / autoplay'>").html(ICON_PAUSE).appendTo($sl);
        $("<button type='button' data-delta='1' aria-label='Immagine successiva'>").html(ICON_NEXT).appendTo($sl);
      }
      $("<span class='time'>").text(staticTime(q)).appendTo($li);
      $("<span class='progress'>").appendTo($li);
      if (q.id === col.playhead) { $li.addClass("playhead"); }
      $list.append($li);
    });
    $list.find("button").prop("disabled", !connected);
    updateGo();
  }

  function updateGo() {
    var col = collection();
    var text = "";
    if (col) {
      text = "Fine della lista";
      $.each(col.cues, function (_, q) {
        if (q.id === col.playhead) { text = q.number + " · " + q.name; return false; }
      });
      if (!col.cues.length) { text = ""; }
    }
    $("#go-next").text(text);
  }

  // ------------------------------------------------------------ live

  function onLive(l) {
    live = l;
    renderLive();
  }

  function renderLive() {
    var col = collection();
    var active = {};
    var anyActive = false, allPaused = true;
    $.each(live.cues || [], function (_, a) {
      active[a.id] = a;
      anyActive = true;
      if (!a.paused) { allPaused = false; }
    });
    if (col) {
      var byId = {};
      $.each(col.cues, function (_, q) { byId[q.id] = q; });
      $("#cues .cue").each(function () {
        var $li = $(this), id = $li.attr("data-id"), a = active[id], q = byId[id];
        // Sempre booleani: toggleClass con undefined inverte la classe.
        var paused = !!(a && a.paused), fading = !!(a && a.fading);
        $li.toggleClass("playing", !!a && !paused && !fading)
          .toggleClass("fading", !!a && !paused && fading)
          .toggleClass("paused", paused);
        var $t = $li.find(".time"), $p = $li.find(".progress");
        if (a) {
          if (a.len > 0 && !a.loop) {
            $t.text("−" + fmtTime(a.len - a.pos));
            $p.css("width", Math.min(100, 100 * a.pos / a.len) + "%");
          } else {
            $t.text(fmtTime(a.pos));
            $p.css("width", a.len > 0 ? Math.min(100, 100 * (a.pos % a.len) / a.len) + "%" : "100%");
          }
        } else {
          $t.text(q ? staticTime(q) : "");
          $p.css("width", 0);
        }
        var $sl = $li.find(".slide");
        if ($sl.length) {
          $sl.prop("hidden", !(a && a.slideshow));
          $sl.find(".slide-pause").html(paused ? ICON_PLAY : ICON_PAUSE);
        }
      });
    }
    $("#pause-all").toggleClass("on", anyActive && allPaused);
    $("#scene").prop("hidden", !live.scene);

    // Volume master (non mentre lo si trascina).
    if (Date.now() > volDragUntil && live.master_db != null) {
      $("#vol").val(Math.max(-60, Math.min(6, live.master_db)));
      showVolume(live.master_db);
    }
    // Meter: da −60 a +6 dB.
    var db = live.peak_db == null ? -120 : live.peak_db;
    var w = Math.max(0, Math.min(1, (db + 60) / 66));
    $("#meter-bar").css("width", ((1 - w) * 100) + "%");
  }

  function showVolume(db) {
    $("#volume-db").text(db <= -60 ? "−∞ dB" : (db > 0 ? "+" : "") + db.toFixed(1).replace(".", ",").replace("-", "−") + " dB");
  }

  // ------------------------------------------------------------ comandi

  // Pressione lunga su una cue: ci mette il playhead (il tocco breve resta
  // avvio/stop). Annullata se il dito si sposta (scorrimento della lista).
  var press = null;        // {id, x, y, timer}
  var pressFired = false;  // ignora il click che segue la pressione lunga
  function cancelPress() {
    if (!press) { return; }
    clearTimeout(press.timer);
    $("#cues .cue.pressing").removeClass("pressing");
    press = null;
  }
  $("#cues").on("pointerdown", ".cue", function (e) {
    cancelPress();
    pressFired = false;
    if (!connected || (e.button && e.button !== 0) || $(e.target).closest(".slide").length) { return; }
    var $li = $(this).addClass("pressing");
    var id = $li.attr("data-id");
    press = { id: id, x: e.clientX, y: e.clientY, timer: setTimeout(function () {
      press = null;
      pressFired = true;
      $li.removeClass("pressing");
      if (navigator.vibrate) { navigator.vibrate(15); }
      if (colId) { send({ type: "playhead", collection: colId, id: id }); }
    }, 500) };
  });
  $("#cues").on("pointermove", ".cue", function (e) {
    if (press && Math.abs(e.clientX - press.x) + Math.abs(e.clientY - press.y) > 10) { cancelPress(); }
  });
  $("#cues").on("pointerup pointercancel pointerleave", ".cue", cancelPress);
  $("#cues").on("scroll", cancelPress);
  $("#cues").on("contextmenu", ".cue", function (e) { e.preventDefault(); });

  $("#cues").on("click", ".cue", function (e) {
    if (pressFired) { pressFired = false; return; }
    if ($(e.target).closest(".slide").length) { return; }
    send({ type: "toggle", id: $(this).attr("data-id") });
  });
  $("#cues").on("click", ".slide button", function (e) {
    e.stopPropagation();
    var id = $(this).closest(".cue").attr("data-id");
    if ($(this).hasClass("slide-pause")) {
      send({ type: "pause", id: id });
    } else {
      send({ type: "slide", id: id, delta: parseInt($(this).attr("data-delta"), 10) });
    }
  });

  $("#go").on("click", function () { if (colId) { send({ type: "go", collection: colId }); } });
  $("#ph-prev").on("click", function () { if (colId) { send({ type: "move_playhead", collection: colId, delta: -1 }); } });
  $("#ph-next").on("click", function () { if (colId) { send({ type: "move_playhead", collection: colId, delta: 1 }); } });
  $("#stop-all").on("click", function () { send({ type: "action", name: "stop_all" }); });
  $("#pause-all").on("click", function () { send({ type: "action", name: "pause_all" }); });
  $("#stop-audio").on("click", function () { send({ type: "action", name: "stop_audio" }); });
  $("#stop-visual").on("click", function () { send({ type: "action", name: "stop_visual" }); });

  // Stop secco: il primo tocco arma, il secondo entro 2 s conferma.
  $("#cut-all").on("click", function () {
    var $b = $(this);
    if (cutArmed) {
      clearTimeout(cutArmed);
      cutArmed = null;
      $b.removeClass("armed").text("STOP SECCO");
      send({ type: "action", name: "cut_all" });
      return;
    }
    $b.addClass("armed").text("Tocca ancora: STOP SECCO");
    cutArmed = setTimeout(function () {
      cutArmed = null;
      $b.removeClass("armed").text("STOP SECCO");
    }, 2000);
  });

  function setVolume(db, now) {
    db = Math.max(-60, Math.min(6, Math.round(db * 2) / 2));
    volDragUntil = Date.now() + 800;
    $("#vol").val(db);
    showVolume(db);
    clearTimeout(volSendTimer);
    if (now) {
      send({ type: "master_volume", db: db });
    } else {
      volSendTimer = setTimeout(function () { send({ type: "master_volume", db: db }); }, 40);
    }
  }
  $("#vol").on("input", function () { setVolume(parseFloat($(this).val()), false); });
  $("#vol-down").on("click", function () { setVolume(parseFloat($("#vol").val()) - 1, true); });
  $("#vol-up").on("click", function () {
    var v = parseFloat($("#vol").val());
    setVolume(v <= -60 ? -59 : v + 1, true);
  });

  // ------------------------------------------------------------ avvio

  document.addEventListener("visibilitychange", function () {
    if (!document.hidden && !ws && !$("#app").prop("hidden")) { retry = 500; connect(); }
  });

  checkSession();
})(jQuery);
