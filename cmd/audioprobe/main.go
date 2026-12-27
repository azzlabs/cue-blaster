// Command audioprobe is a diagnostic tool. It plays the test tone on the
// given device and prints the driver callback statistics, for
// various buffer sizes.
//
// Usage: go run ./cmd/audioprobe [-device ID] [-buffers 128,256,512,1024] [-seconds 5] [-mute]
//
//	[-tap] [-watch] [-stress]
//
// -tap (macOS 14.2+) captures with a process tap the process audio as the
// system receives it and looks for gaps and discontinuities: it is the only way to see
// the glitches that happen downstream of the callback. The first time macOS asks
// for permission to record audio.
//
// With -play it instead plays one or more files together with the multi-voice engine:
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
	device := flag.String("device", "", "device id (empty = default)")
	buffers := flag.String("buffers", "128,256,512,1024", "buffer sizes to try")
	seconds := flag.Float64("seconds", 5, "duration of each test")
	mute := flag.Bool("mute", false, "tone at zero volume (measure only)")
	list := flag.Bool("list", false, "list the devices and exit")
	stress := flag.Bool("stress", false, "artificial allocation and GC load during the test")
	play := flag.Bool("play", false, "play the given files with the multi-voice engine")
	fadeIn := flag.Float64("fadein", 0, "-play: fade-in in seconds")
	fadeOut := flag.Float64("fadeout", 2, "-play: fade-out in seconds (on stop)")
	startAt := flag.Float64("start", 0, "-play: start point in seconds")
	endAt := flag.Float64("end", 0, "-play: end point in seconds (0 = end of file)")
	buffer := flag.Int("buffer", 1024, "-play: buffer size")
	master := flag.Float64("master", 0, "-play: master volume in dB")
	offline := flag.Bool("offline", false, "-play: render the mix without a device and measure peaks and clipping")
	watch := flag.Bool("watch", false, "print CoreAudio notifications (macOS only)")
	flag.BoolVar(&tapEnabled, "tap", false, "capture the audio downstream with a process tap and analyze it (macOS 14.2+ only)")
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
				def = " (default)"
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
	watchMark(fmt.Sprintf("opening the device (buffer %d)", buffer))
	out, err := sys.OpenOutput(engine.OutputConfig{DeviceID: device, BufferFrames: buffer})
	if err != nil {
		fail(err)
	}
	defer func() { out.Close(); watchMark("device closed") }()
	tone := engine.NewTone(440, -18, out.SampleRate())
	tone.SetEnabled(true)
	out.Bus().SetRenderer(tone)
	if mute {
		out.Bus().SetMasterDB(dsp.MinDB)
	}
	time.Sleep(50 * time.Millisecond) // the audio process exists only after startup
	tapBegin()
	time.Sleep(d)
	tapEnd()
	s := out.Stats()
	expected := time.Duration(int64(s.FramesLast) * int64(time.Second) / int64(out.SampleRate()))
	fmt.Printf("internal: %s\n", out.Internal())
	fmt.Printf("%-22s buffer %5d | %5d calls, %4d frames/call (%.1f ms) | max interval %6.1f ms | late %3d | mixer max %.3f ms, overruns %d\n",
		out.Name(), buffer, s.Callbacks, s.FramesLast, ms(expected), ms(s.MaxInterval), s.Late, ms(s.MaxProcess), s.Overruns)
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

func fail(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}

// sink is only written: it keeps startStress's allocations alive, so the
// compiler does not remove them and the GC really has work to do.
var sink [][]byte //nolint:unused // vedi sopra

// startStress simulates the interface load: many short allocations on
// several goroutines, hence frequent GCs.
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

// playFiles plays the files together; after d it stops all voices with
// their fade-out and waits for them to finish.
func playFiles(sys *engine.System, device string, buffer int, files []string, fadeIn, fadeOut, start, end float64, d time.Duration, mute bool, masterDB float64) {
	if len(files) == 0 {
		fail(fmt.Errorf("give at least one file"))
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
			fmt.Fprintln(os.Stderr, "error:", err)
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
		fmt.Printf("▶ %s (%s, %d Hz, %d channels, %.1f s) prepared in %v, started in %v\n",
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
				fmt.Printf("■ %s ended (%s%s)\n", names[ev.Voice], ev.Reason, msg)
				delete(names, ev.Voice)
			}
		case <-tick.C:
			for _, v := range eng.Voices() {
				fmt.Printf("  %-28s %-16s %6.1f / %6.1f s  peak %5.1f dB  underrun %d\n",
					names[v.ID], v.State, v.Position, v.Length, dsp.LinearToDB(v.Peak), v.Underruns)
			}
			if !stopping && time.Now().After(stopAt) {
				fmt.Println("… stopping all voices with their fade-out")
				eng.StopAll(-1)
				stopping = true
			}
		}
	}
	s := out.Stats()
	fmt.Printf("driver: %d calls, late %d, mixer max %.3f ms\n", s.Callbacks, s.Late, ms(s.MaxProcess))
}

// analyzeMix renders the mix at 48 kHz without a device and counts the samples above
// full scale (which the device would clip).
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
		time.Sleep(time.Millisecond) // let the reader goroutines work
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
	fmt.Printf("mix of %d files, %.0f s: peak %+.1f dBFS, samples above 0 dBFS %d of %d (%.2f%%)\n",
		len(files), d.Seconds(), dsp.LinearToDB(peak), over, total, 100*float64(over)/float64(total))
	for _, v := range eng.Voices() {
		fmt.Printf("  voice %d: underrun %d\n", v.ID, v.Underruns)
	}
}
