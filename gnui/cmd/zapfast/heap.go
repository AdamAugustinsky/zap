package main

import (
	"os"
	"runtime/debug"
)

// tuneHeap has the collector run when the heap has grown by half since the
// last collection, not doubled. Frames allocate nothing, so collections come
// from the backend's bursts (a chat opened, a sync), where the live heap is
// some 30 MB: the default let as much again pile up as garbage. In the
// synthetic session (3,000 chats) the footprint's peaks are 25 to 35 MB lower,
// for twice as many collections and no more instructions than runs differ by.
// A memory limit does worse: a sync that comes near it collects without end.
func tuneHeap() {
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(50)
	}
}
