//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework CoreAudio -framework Foundation
#import <Foundation/Foundation.h>
#import <CoreAudio/CoreAudio.h>
#import <CoreAudio/CATapDescription.h>
#import <CoreAudio/AudioHardwareTapping.h>
#include <unistd.h>

// Downstream capture: a process tap on our own process, read from a private
// aggregate device. It sees the audio as the system receives it, after the AUHAL.

#define TAP_MAX (48000 * 60)
static float tapRec[TAP_MAX];
static long tapN, tapCalls, tapGaps, tapLost, tapChannels;
static double tapExpected = -1, tapRate;
static AudioObjectID tapID, tapAgg;
static AudioDeviceIOProcID tapProc;

static OSStatus tapIO(AudioObjectID dev, const AudioTimeStamp *now, const AudioBufferList *in, const AudioTimeStamp *inTime,
	AudioBufferList *out, const AudioTimeStamp *outTime, void *ref) {
	tapCalls++;
	if (in->mNumberBuffers == 0) return noErr;
	const AudioBuffer *b = &in->mBuffers[0];
	UInt32 ch = b->mNumberChannels ? b->mNumberChannels : 1;
	tapChannels = ch;
	UInt32 frames = b->mDataByteSize / (sizeof(float) * ch);
	if ((inTime->mFlags & kAudioTimeStampSampleTimeValid) && tapExpected >= 0) {
		double d = inTime->mSampleTime - tapExpected;
		if (d > 0.5 || d < -0.5) { tapGaps++; tapLost += (long)d; }
	}
	if (inTime->mFlags & kAudioTimeStampSampleTimeValid) tapExpected = inTime->mSampleTime + frames;
	const float *x = (const float *)b->mData;
	for (UInt32 i = 0; i < frames && tapN < TAP_MAX; i++) tapRec[tapN++] = x[i * ch];
	return noErr;
}

static int tapStart(void) {
	tapN = tapCalls = tapGaps = tapLost = 0; tapExpected = -1;
	AudioObjectPropertyAddress pa = { kAudioHardwarePropertyTranslatePIDToProcessObject, kAudioObjectPropertyScopeGlobal, kAudioObjectPropertyElementMain };
	pid_t pid = getpid(); AudioObjectID proc = 0; UInt32 sz = sizeof(proc);
	if (AudioObjectGetPropertyData(kAudioObjectSystemObject, &pa, sizeof(pid), &pid, &sz, &proc) != noErr || proc == 0) return -1;

	CATapDescription *d = [[CATapDescription alloc] initStereoMixdownOfProcesses:@[@(proc)]];
	d.privateTap = YES;
	d.muteBehavior = CATapUnmuted;
	if (AudioHardwareCreateProcessTap(d, &tapID) != noErr) return -2;

	AudioObjectPropertyAddress da = { kAudioHardwarePropertyDefaultOutputDevice, kAudioObjectPropertyScopeGlobal, kAudioObjectPropertyElementMain };
	AudioObjectID outDev = 0; sz = sizeof(outDev);
	AudioObjectGetPropertyData(kAudioObjectSystemObject, &da, 0, NULL, &sz, &outDev);
	AudioObjectPropertyAddress ua = { kAudioDevicePropertyDeviceUID, kAudioObjectPropertyScopeGlobal, kAudioObjectPropertyElementMain };
	CFStringRef uid = NULL; sz = sizeof(uid);
	AudioObjectGetPropertyData(outDev, &ua, 0, NULL, &sz, &uid);
	NSString *outUID = (__bridge_transfer NSString *)uid;

	NSDictionary *desc = @{
		@kAudioAggregateDeviceNameKey: @"audioprobe-tap",
		@kAudioAggregateDeviceUIDKey: [[NSUUID UUID] UUIDString],
		@kAudioAggregateDeviceMainSubDeviceKey: outUID,
		@kAudioAggregateDeviceIsPrivateKey: @YES,
		@kAudioAggregateDeviceIsStackedKey: @NO,
		@kAudioAggregateDeviceTapAutoStartKey: @YES,
		@kAudioAggregateDeviceSubDeviceListKey: @[@{@kAudioSubDeviceUIDKey: outUID}],
		@kAudioAggregateDeviceTapListKey: @[@{@kAudioSubTapDriftCompensationKey: @YES, @kAudioSubTapUIDKey: d.UUID.UUIDString}],
	};
	if (AudioHardwareCreateAggregateDevice((__bridge CFDictionaryRef)desc, &tapAgg) != noErr) return -3;

	AudioObjectPropertyAddress ra = { kAudioDevicePropertyNominalSampleRate, kAudioObjectPropertyScopeGlobal, kAudioObjectPropertyElementMain };
	Float64 r = 0; sz = sizeof(r);
	AudioObjectGetPropertyData(tapAgg, &ra, 0, NULL, &sz, &r);
	tapRate = r;
	if (AudioDeviceCreateIOProcID(tapAgg, tapIO, NULL, &tapProc) != noErr) return -4;
	if (AudioDeviceStart(tapAgg, tapProc) != noErr) return -5;
	return 0;
}

static void tapStop(void) {
	AudioDeviceStop(tapAgg, tapProc);
	AudioDeviceDestroyIOProcID(tapAgg, tapProc);
	AudioHardwareDestroyAggregateDevice(tapAgg);
	AudioHardwareDestroyProcessTap(tapID);
}

static float *tapData(void) { return tapRec; }
static long tapLen(void) { return tapN; }
static long tapGetCalls(void) { return tapCalls; }
static long tapGetGaps(void) { return tapGaps; }
static long tapGetLost(void) { return tapLost; }
static long tapGetChannels(void) { return tapChannels; }
static double tapGetRate(void) { return tapRate; }
*/
import "C"

import (
	"fmt"
	"math"
	"unsafe"
)

// tapEnabled enables downstream capture (-tap flag).
var tapEnabled bool

func tapBegin() {
	if !tapEnabled {
		return
	}
	if r := C.tapStart(); r < 0 {
		fmt.Printf("  tap: errore %d (permesso di registrazione audio negato?)\n", int(r))
		tapEnabled = false
		return
	}
	watchMark("cattura a valle avviata")
}

func tapEnd() {
	if !tapEnabled {
		return
	}
	C.tapStop()
	x := unsafe.Slice((*float32)(unsafe.Pointer(C.tapData())), int(C.tapLen()))
	rate := float64(C.tapGetRate())
	fmt.Printf("  A VALLE: %d chiamate, %d canali, %.0f Hz, salti del tempo %d (campioni persi %d)\n",
		int(C.tapGetCalls()), int(C.tapGetChannels()), rate, int(C.tapGetGaps()), int(C.tapGetLost()))
	analyzeDownstream(x, rate)
}

// analyzeDownstream looks in the captured signal for silent gaps and
// discontinuities (jumps in the second derivative of the 440 Hz sine).
func analyzeDownstream(x []float32, rate float64) {
	if len(x) < int(rate/10) || rate == 0 {
		fmt.Printf("  A VALLE: troppo poco segnale (%d campioni)\n", len(x))
		return
	}
	var amp float64
	for _, v := range x {
		amp = max(amp, math.Abs(float64(v)))
	}
	if amp < 1e-4 {
		fmt.Printf("  A VALLE: solo silenzio (picco %.6f): il permesso di registrazione audio potrebbe mancare\n", amp)
		return
	}
	// The start is skipped (the sound starts before or after the capture).
	start := 0
	for start < len(x) && math.Abs(float64(x[start])) < amp/2 {
		start++
	}
	start += int(rate / 20)
	x = x[:max(start, len(x)-int(rate/4))] // the end contains the shutdown
	limit := 1.5*amp*math.Pow(2*math.Pi*440/rate, 2) + 1e-4
	var disc, silentRuns int
	secs := len(x)/int(rate) + 1
	discSec, holeSec, holeMs := make([]int, secs), make([]int, secs), make([]float64, secs)
	run := 0
	for i := start + 2; i < len(x); i++ {
		d2 := math.Abs(float64(x[i] - 2*x[i-1] + x[i-2]))
		if d2 > limit {
			discSec[i/int(rate)]++
			disc++
		}
		if math.Abs(float64(x[i])) < amp/100 {
			run++
		} else {
			if run > 8 { // a 440 Hz sine does not stay near zero for more than a few samples
				holeSec[(i-run)/int(rate)]++
				holeMs[(i-run)/int(rate)] += float64(run) * 1000 / rate
				silentRuns++
			}
			run = 0
		}
	}
	for k := range secs {
		if discSec[k] > 0 || holeSec[k] > 0 {
			fmt.Printf("  A VALLE secondo %2d: buchi %3d (%.0f ms di silenzio), campioni discontinui %d\n", k, holeSec[k], holeMs[k], discSec[k])
		}
	}
	fmt.Printf("  A VALLE: %.1f s analizzati, picco %.4f, discontinuità %d, buchi %d\n",
		float64(len(x)-start)/rate, amp, disc, silentRuns)
}
