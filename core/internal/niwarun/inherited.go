package niwarun

import (
	"strconv"
	"syscall"

	"github.com/tsukumogami/bunki/core/internal/fsread"
)

// descriptorDir lists the process's open descriptors, one entry each, named
// by number: on Linux a link to /proc/self/fd, on macOS the fdesc file
// system.
const descriptorDir = "/dev/fd"

// KeepInheritedFromChildren marks every descriptor above standard error that
// the process holds close-on-exec, so no program bunki-core starts, niwa or
// koto, receives one. bunki-core calls it first, before it opens anything or
// starts any program.
//
// Go opens its own descriptors close-on-exec, but it leaves the ones it
// inherited as they came. On Linux, Node's child_process.spawn passes the
// desktop app's whole descriptor table on to bunki-core, and Electron opens
// some of its descriptors without close-on-exec: app.asar, files under the
// app's folder, the DevTools listening socket. Without this, niwa got them
// too, and its observer, which keeps running after the app quits so sessions
// stay drivable, held the window's files and its debugging port open.
//
// bunki-core is never handed a descriptor above 2 on purpose: the app gives
// it three pipes for its standard input, output and error and nothing else.
// The descriptors stay open, and bunki-core keeps whatever it inherited;
// only what its children get changes. It closes nothing and stops nothing.
func KeepInheritedFromChildren() error {
	// The listing opens a descriptor of its own, close-on-exec already, and
	// closes it before the loop; marking a closed one fails harmlessly.
	names, err := fsread.Names(descriptorDir)
	if err != nil {
		return err
	}
	for _, name := range names {
		fd, err := strconv.Atoi(name)
		if err != nil || fd <= 2 {
			continue
		}
		syscall.CloseOnExec(fd)
	}
	return nil
}
