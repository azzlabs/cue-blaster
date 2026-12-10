//go:build darwin

package main

/*
#cgo LDFLAGS: -framework CoreAudio -framework CoreFoundation
#include <CoreAudio/CoreAudio.h>
#include <mach/mach_time.h>
#include <stdio.h>

static uint64_t watchStart;

static double watchNow(void) {
	static mach_timebase_info_data_t tb;
	if (tb.denom == 0) mach_timebase_info(&tb);
	return (double)(mach_absolute_time() - watchStart) * tb.numer / tb.denom / 1e9;
}

static void fourcc(UInt32 v, char out[5]) {
	out[0] = (v >> 24) & 0xff; out[1] = (v >> 16) & 0xff; out[2] = (v >> 8) & 0xff; out[3] = v & 0xff; out[4] = 0;
}

static OSStatus watchListener(AudioObjectID obj, UInt32 n, const AudioObjectPropertyAddress *addr, void *user) {
	for (UInt32 i = 0; i < n; i++) {
		char sel[5], scope[5];
		fourcc(addr[i].mSelector, sel);
		fourcc(addr[i].mScope, scope);
		fprintf(stdout, "  [%7.3f s] notifica CoreAudio: oggetto %u (%s) proprietà '%s' scope '%s'",
			watchNow(), (unsigned)obj, (const char *)user, sel, scope);
		if (addr[i].mSelector == kAudioDevicePropertyBufferFrameSize || addr[i].mSelector == kAudioDevicePropertyNominalSampleRate ||
			addr[i].mSelector == kAudioDevicePropertyDeviceIsRunningSomewhere || addr[i].mSelector == kAudioDevicePropertyDeviceIsRunning) {
			AudioObjectPropertyAddress a = { addr[i].mSelector, kAudioObjectPropertyScopeGlobal, kAudioObjectPropertyElementMain };
			if (addr[i].mSelector == kAudioDevicePropertyNominalSampleRate) {
				Float64 v = 0; UInt32 sz = sizeof(v);
				if (AudioObjectGetPropertyData(obj, &a, 0, NULL, &sz, &v) == noErr) fprintf(stdout, " = %.0f", v);
			} else {
				UInt32 v = 0; UInt32 sz = sizeof(v);
				if (AudioObjectGetPropertyData(obj, &a, 0, NULL, &sz, &v) == noErr) fprintf(stdout, " = %u", (unsigned)v);
			}
		}
		fprintf(stdout, "\n");
		fflush(stdout);
	}
	return noErr;
}

static int watchStartAll(void) {
	watchStart = mach_absolute_time();
	AudioObjectPropertyAddress all = { kAudioObjectPropertySelectorWildcard, kAudioObjectPropertyScopeWildcard, kAudioObjectPropertyElementWildcard };
	AudioObjectAddPropertyListener(kAudioObjectSystemObject, &all, watchListener, "sistema");

	AudioObjectPropertyAddress defAddr = { kAudioHardwarePropertyDefaultOutputDevice, kAudioObjectPropertyScopeGlobal, kAudioObjectPropertyElementMain };
	AudioObjectID dev = 0; UInt32 sz = sizeof(dev);
	if (AudioObjectGetPropertyData(kAudioObjectSystemObject, &defAddr, 0, NULL, &sz, &dev) != noErr) return -1;
	AudioObjectAddPropertyListener(dev, &all, watchListener, "dispositivo");

	// Anche gli stream di uscita del dispositivo.
	AudioObjectPropertyAddress stAddr = { kAudioDevicePropertyStreams, kAudioObjectPropertyScopeOutput, kAudioObjectPropertyElementMain };
	UInt32 size = 0;
	if (AudioObjectGetPropertyDataSize(dev, &stAddr, 0, NULL, &size) == noErr && size > 0) {
		AudioObjectID streams[16]; if (size > sizeof(streams)) size = sizeof(streams);
		if (AudioObjectGetPropertyData(dev, &stAddr, 0, NULL, &size, streams) == noErr) {
			for (UInt32 i = 0; i < size / sizeof(AudioObjectID); i++) AudioObjectAddPropertyListener(streams[i], &all, watchListener, "stream");
		}
	}
	return (int)dev;
}

static double watchTime(void) { return watchNow(); }
*/
import "C"

import (
	"fmt"
	"time"
)

// startWatch stampa ogni notifica di CoreAudio sul sistema, sul dispositivo
// di uscita predefinito e sui suoi stream, più un contatore al secondo.
func startWatch() {
	dev := C.watchStartAll()
	fmt.Printf("  [  0.000 s] osservo il dispositivo predefinito (oggetto %d)\n", int(dev))
	go func() {
		for i := 1; ; i++ {
			time.Sleep(time.Second)
			fmt.Printf("  [%7.3f s] ---- secondo %d\n", float64(C.watchTime()), i)
		}
	}()
}

func watchMark(what string) { fmt.Printf("  [%7.3f s] >>> %s\n", watchSeconds(), what) }

// watchSeconds sono i secondi dall'avvio dell'osservazione.
func watchSeconds() float64 { return float64(C.watchTime()) }
