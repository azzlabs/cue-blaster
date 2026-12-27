//go:build darwin || linux

package engine

/*
#include <pthread.h>
#include <signal.h>

// Blocks SIGURG on the current thread, once per thread.
static void cbBlockPreemptSignal(void) {
	static __thread int done;
	if (done) return;
	done = 1;
	sigset_t s;
	sigemptyset(&s);
	sigaddset(&s, SIGURG);
	pthread_sigmask(SIG_BLOCK, &s, NULL);
}
*/
import "C"

// blockPreemptSignal blocks on the driver's audio thread the signal the
// Go runtime uses for asynchronous preemption (SIGURG). If the signal hits
// the I/O thread while it waits for the next cycle, CoreAudio loses
// sync and drops audio for hundreds of milliseconds (glitches). The
// callback remains preemptible at safe points, and lasts a few microseconds.
func blockPreemptSignal() { C.cbBlockPreemptSignal() }
