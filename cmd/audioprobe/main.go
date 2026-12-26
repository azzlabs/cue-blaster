// Comando audioprobe: strumento di diagnostica. Suona il tono di prova sul
// dispositivo indicato e stampa le statistiche del callback del driver, per
// varie dimensioni del buffer.
//
// Uso: go run ./cmd/audioprobe [-device ID] [-buffers 128,256,512,1024] [-seconds 5] [-mute]
//
//	[-tap] [-watch] [-stress]
//
// -tap (macOS 14.2+) cattura con un process tap l'audio del processo come lo
// riceve il sistema e cerca buchi e discontinuità: è l'unico modo di vedere
// gli scatti che avvengono a valle del callback. La prima volta macOS chiede
// il permesso di registrare l'audio.
//
// Con -play suona invece uno o più file insieme con il motore multi-voce:
//
//	go run ./cmd/audioprobe -play [-fadein 2] [-fadeout 3] [-start 10] [-end 40] [-seconds 20] file…
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/azzlabs/cue-blaster/internal/dsp"
	"github.com/azzlabs/cue-blaster/internal/engine"
)

func main() {
	device := flag.String("device", "", "id del dispositivo (vuoto = predefinito)")
	buffers := flag.String("buffers", "128,256,512,1024", "dimensioni del buffer da provare")
	seconds := flag.Float64("seconds", 5, "durata di ogni prova")
	mute := flag.Bool("mute", false, "tono a volume zero (solo misura)")
	list := flag.Bool("list", false, "elenca i dispositivi ed esci")
	stress := flag.Bool("stress", false, "carico artificiale di allocazioni e GC durante la prova")
	play := flag.Bool("play", false, "suona i file indicati con il motore multi-voce")
	fadeIn := flag.Float64("fadein", 0, "-play: fade-in in secondi")
	fadeOut := flag.Float64("fadeout", 2, "-play: fade-out in secondi (allo stop)")
	startAt := flag.Float64("start", 0, "-play: punto di inizio in secondi")
	endAt := flag.Float64("end", 0, "-play: punto di fine in secondi (0 = fine file)")
	buffer := flag.Int("buffer", 1024, "-play: dimensione del buffer")
	master := flag.Float64("master", 0, "-play: volume master in dB")
	offline := flag.Bool("offline", false, "-play: rende il mix senza dispositivo e misura picchi e clipping")
	watch := flag.Bool("watch", false, "stampa le notifiche di CoreAudio (solo macOS)")
	flag.BoolVar(&tapEnabled, "tap", false, "cattura l'audio a valle con un process tap e lo analizza (solo macOS 14.2+)")
	flag.Parse()

	sys, err := engine.NewSystem()
	if err != nil {
		fail(err)
	}
	defer sys.Close()

	if *list {
		devs, err := sys.PlaybackDevices()
		if err != nil {
			fail(err)
		}
		for _, d := range devs {
			def := ""
			if d.Default {
				def = " (predefinito)"
			}
			fmt.Printf("%s  %s%s\n", d.ID, d.Name, def)
		}
		return
	}

	if *play && *offline {
		analyzeMix(flag.Args(), *fadeIn, *startAt, *endAt, time.Duration(*seconds*float64(time.Second)))
		return
	}
	if *play {
		playFiles(sys, *device, *buffer, flag.Args(), *fadeIn, *fadeOut, *startAt, *endAt,
			time.Duration(*seconds*float64(time.Second)), *mute, *master)
		return
	}
	if *watch {
		startWatch()
	}
	if *stress {
		startStress()
	}
	for _, b := range strings.Split(*buffers, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(b))
		if err != nil {
			fail(err)
		}
		probe(sys, *device, n, time.Duration(*seconds*float64(time.Second)), *mute)
	}
}

func probe(sys *engine.System, device string, buffer int, d time.Duration, mute bool) {
	watchMark(fmt.Sprintf("apro il dispositivo (buffer %d)", buffer))
	out, err := sys.OpenOutput(engine.OutputConfig{DeviceID: device, BufferFrames: buffer})
	if err != nil {
		fail(err)
	}
	defer func() { out.Close(); watchMark("dispositivo chiuso") }()
	tone := engine.NewTone(440, -18, out.SampleRate())
	tone.SetEnabled(true)
	out.Bus().SetRenderer(tone)
	if mute {
		out.Bus().SetMasterDB(dsp.MinDB)
	}
	time.Sleep(50 * time.Millisecond) // il processo audio esiste solo dopo l'avvio
	tapBegin()
	time.Sleep(d)
	tapEnd()
	s := out.Stats()
	expected := time.Duration(int64(s.FramesLast) * int64(time.Second) / int64(out.SampleRate()))
	fmt.Printf("interno: %s\n", out.Internal())
	fmt.Printf("%-22s buffer %5d | %5d chiamate, %4d frame/chiamata (%.1f ms) | intervallo max %6.1f ms | ritardi %3d | mixer max %.3f ms, sforamenti %d\n",
		out.Name(), buffer, s.Callbacks, s.FramesLast, ms(expected), ms(s.MaxInterval), s.Late, ms(s.MaxProcess), s.Overruns)
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

func fail(err error) {
	fmt.Fprintln(os.Stderr, "errore:", err)
	os.Exit(1)
}

// sink è solo scritto: tiene vive le allocazioni di startStress, così il
// compilatore non le toglie e il GC ha davvero lavoro.
var sink [][]byte //nolint:unused // vedi sopra

// startStress simula il carico dell'interfaccia: molte allocazioni brevi su
// più goroutine, quindi GC frequenti.
func startStress() {
	for g := range 4 {
		go func() {
			local := make([][]byte, 0, 1024)
			for i := 0; ; i++ {
				local = append(local, make([]byte, 4096+g))
				if len(local) == cap(local) {
					sink = local
					local = make([][]byte, 0, 1024)
				}
			}
		}()
	}
}

// playFiles suona i file insieme; dopo d avvia lo stop di tutte le voci con
// il loro fade-out e aspetta che finiscano.
func playFiles(sys *engine.System, device string, buffer int, files []string, fadeIn, fadeOut, start, end float64, d time.Duration, mute bool, masterDB float64) {
	if len(files) == 0 {
		fail(fmt.Errorf("indica almeno un file"))
	}
	out, err := sys.OpenOutput(engine.OutputConfig{DeviceID: device, BufferFrames: buffer})
	if err != nil {
		fail(err)
	}
	defer out.Close()
	eng := engine.New(out.SampleRate())
	defer eng.Close()
	out.Bus().SetRenderer(eng)
	out.Bus().SetMasterDB(masterDB)
	if mute {
		out.Bus().SetMasterDB(dsp.MinDB)
	}

	names := map[engine.VoiceID]string{}
	for _, f := range files {
		t0 := time.Now()
		clip, err := eng.PrepareFile(f, start, end)
		if err != nil {
			fmt.Fprintln(os.Stderr, "errore:", err)
			continue
		}
		prep := time.Since(t0)
		t0 = time.Now()
		id, err := eng.Start(clip, engine.VoiceParams{FadeIn: fadeIn, FadeOut: fadeOut})
		if err != nil {
			fail(err)
		}
		names[id] = filepath.Base(f)
		info := clip.Info()
		fmt.Printf("▶ %s (%s, %d Hz, %d canali, %.1f s) preparato in %v, avviato in %v\n",
			names[id], info.Format, info.SampleRate, info.Channels, info.Duration(), prep.Round(time.Millisecond), time.Since(t0).Round(time.Microsecond))
	}

	stopAt := time.Now().Add(d)
	stopping := false
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for len(names) > 0 {
		select {
		case ev := <-eng.Events():
			if ev.Kind == engine.EventEnded {
				msg := ""
				if ev.Err != nil {
					msg = ": " + ev.Err.Error()
				}
				fmt.Printf("■ %s finita (%s%s)\n", names[ev.Voice], ev.Reason, msg)
				delete(names, ev.Voice)
			}
		case <-tick.C:
			for _, v := range eng.Voices() {
				fmt.Printf("  %-28s %-16s %6.1f / %6.1f s  picco %5.1f dB  underrun %d\n",
					names[v.ID], v.State, v.Position, v.Length, dsp.LinearToDB(v.Peak), v.Underruns)
			}
			if !stopping && time.Now().After(stopAt) {
				fmt.Println("… stop di tutte le voci con il loro fade-out")
				eng.StopAll(-1)
				stopping = true
			}
		}
	}
	s := out.Stats()
	fmt.Printf("driver: %d chiamate, ritardi %d, mixer max %.3f ms\n", s.Callbacks, s.Late, ms(s.MaxProcess))
}

// analyzeMix rende il mix a 48 kHz senza dispositivo e conta i campioni oltre
// il fondo scala (che il dispositivo taglierebbe).
func analyzeMix(files []string, fadeIn, start, end float64, d time.Duration) {
	const rate = 48000
	eng := engine.New(rate)
	defer eng.Close()
	for _, f := range files {
		clip, err := eng.PrepareFile(f, start, end)
		if err != nil {
			fail(err)
		}
		if _, err := eng.Start(clip, engine.VoiceParams{FadeIn: fadeIn}); err != nil {
			fail(err)
		}
	}
	buf := make([]float32, 512*engine.Channels)
	blocks := int(d.Seconds() * rate / 512)
	var peak float64
	var over, total int
	for range blocks {
		time.Sleep(time.Millisecond) // lascia lavorare le goroutine di lettura
		eng.Render(buf)
		for _, x := range buf {
			a := float64(x)
			if a < 0 {
				a = -a
			}
			peak = max(peak, a)
			if a > 1 {
				over++
			}
			total++
		}
	}
	fmt.Printf("mix di %d file, %.0f s: picco %+.1f dBFS, campioni oltre 0 dBFS %d su %d (%.2f%%)\n",
		len(files), d.Seconds(), dsp.LinearToDB(peak), over, total, 100*float64(over)/float64(total))
	for _, v := range eng.Voices() {
		fmt.Printf("  voce %d: underrun %d\n", v.ID, v.Underruns)
	}
}
