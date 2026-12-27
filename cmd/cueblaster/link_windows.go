package main

// On Windows the MinGW runtime (libgcc_s_seh-1.dll, libstdc++-6.dll for
// RtMidi, libwinpthread-1.dll) must be linked statically: otherwise the exe
// only starts where those DLLs are in the PATH (i.e. in the MSYS2 shell) and
// elsewhere Windows says "libstdc++-6.dll was not found". System DLLs
// stay dynamic: MinGW links them with import libraries.
// libVLC is loaded at runtime from vlc/ and is not affected by this flag.

// #cgo windows LDFLAGS: -static
import "C"
