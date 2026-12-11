package main

// Su Windows il runtime di MinGW (libgcc_s_seh-1.dll, libstdc++-6.dll per
// RtMidi, libwinpthread-1.dll) va collegato staticamente: altrimenti l'exe
// parte solo dove quelle DLL sono nel PATH (cioè nella shell MSYS2) e
// altrove Windows dice "libstdc++-6.dll non è stato trovato". Le DLL di
// sistema restano dinamiche: MinGW le collega con librerie di import.
// libVLC è caricata a runtime da vlc/ e non è toccata da questo flag.

// #cgo windows LDFLAGS: -static
import "C"
