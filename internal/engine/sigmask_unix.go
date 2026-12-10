//go:build darwin || linux

package engine

/*
#include <pthread.h>
#include <signal.h>

// Blocca SIGURG sul thread corrente, una volta per thread.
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

// blockPreemptSignal blocca sul thread audio del driver il segnale che il
// runtime Go usa per la prelazione asincrona (SIGURG). Se il segnale colpisce
// il thread di I/O mentre aspetta il ciclo successivo, CoreAudio perde la
// sincronia e scarta l'audio per centinaia di millisecondi (scatti). Il
// callback resta prelazionabile nei punti sicuri, e dura pochi microsecondi.
func blockPreemptSignal() { C.cbBlockPreemptSignal() }
