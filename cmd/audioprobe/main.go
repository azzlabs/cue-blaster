// Comando audioprobe: strumento di diagnostica. Suona il tono di prova sul
// dispositivo indicato e stampa le statistiche del callback del driver, per
// varie dimensioni del buffer.
//
// Uso: go run ./cmd/audioprobe [-device ID] [-buffers 128,256,512,1024] [-seconds 5] [-mute]
package main

import (
	"flag"
	"fmt"
	"os"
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
	out, err := sys.OpenOutput(engine.OutputConfig{DeviceID: device, BufferFrames: buffer})
	if err != nil {
		fail(err)
	}
	defer out.Close()
	tone := engine.NewTone(440, -18, out.SampleRate())
	tone.SetEnabled(true)
	out.Bus().SetRenderer(tone)
	if mute {
		out.Bus().SetMasterDB(dsp.MinDB)
	}
	time.Sleep(d)
	s := out.Stats()
	expected := time.Duration(int64(s.FramesLast) * int64(time.Second) / int64(out.SampleRate()))
	fmt.Printf("%-22s buffer %5d | %5d chiamate, %4d frame/chiamata (%.1f ms) | intervallo max %6.1f ms | ritardi %3d | mixer max %.3f ms, sforamenti %d\n",
		out.Name(), buffer, s.Callbacks, s.FramesLast, ms(expected), ms(s.MaxInterval), s.Late, ms(s.MaxProcess), s.Overruns)
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

func fail(err error) {
	fmt.Fprintln(os.Stderr, "errore:", err)
	os.Exit(1)
}

var sink [][]byte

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
