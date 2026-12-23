package child

import (
	"bytes"
	"encoding/binary"
	"errors"
	"syscall"
	"unsafe"
)

// The sysctl names readProc asks for, each followed by a process id, as
// <sys/sysctl.h> numbers them.
const (
	ctlKern       = 1
	kernProc      = 14
	kernProcPID   = 1
	kernProcArgs2 = 49
)

// Where the fields readProc wants are in a struct kinfo_proc on a 64-bit
// macOS, and its size.
const (
	kinfoSize   = 648
	atStartSec  = 0
	atStartUsec = 8
	atState     = 36
	atPID       = 40
	atRealUID   = 392
	atUID       = 420
	stateZombie = 5
)

// maxValue bounds what one sysctl may answer. The system allows a process 1
// MiB of arguments and environment.
const maxValue = 4 << 20

// readProc reads a process through sysctl.
func readProc(pid int) (procInfo, error) {
	k, err := sysctl([]int32{ctlKern, kernProc, kernProcPID, int32(pid)})
	if err != nil {
		return procInfo{}, err
	}
	if len(k) == 0 {
		return procInfo{}, errNoProcess
	}
	u32 := func(at int) uint32 { return binary.LittleEndian.Uint32(k[at:]) }
	if len(k) != kinfoSize || u32(atPID) != uint32(pid) {
		return procInfo{}, errors.New("the system describes the process in an unknown form")
	}
	info := procInfo{
		uid:     -1,
		started: int64(binary.LittleEndian.Uint64(k[atStartSec:]))*1_000_000 + int64(u32(atStartUsec)),
		dead:    k[atState] == stateZombie,
	}
	if u32(atUID) == u32(atRealUID) {
		info.uid = int(u32(atUID))
	}
	// The system keeps another user's arguments to itself. What can't be read
	// stays empty, and the process unconfirmed.
	if raw, err := sysctl([]int32{ctlKern, kernProcArgs2, int32(pid)}); err == nil {
		info.program, info.argv = parseArgs(raw)
	}
	return info, nil
}

// parseArgs reads what kern.procargs2 answers: the number of arguments, the
// path of the executable, padding, the arguments and then the environment,
// which it leaves alone.
func parseArgs(raw []byte) (program string, args []string) {
	if len(raw) < 4 {
		return "", nil
	}
	count := int(binary.LittleEndian.Uint32(raw))
	path, rest, ok := bytes.Cut(raw[4:], []byte{0})
	if !ok {
		return "", nil
	}
	rest = bytes.TrimLeft(rest, "\x00")
	for range count {
		arg, after, ok := bytes.Cut(rest, []byte{0})
		if !ok {
			return "", nil
		}
		args, rest = append(args, string(arg)), after
	}
	return string(path), args
}

// sysctl returns the value name leads to. The standard library's own takes a
// name only as text, and these have no text form with a process id.
// readonlycheck allows this one call and this file's use of unsafe, holds the
// call to reading, and holds this file to its exact source by a digest, which
// only a run on macOS checks.
func sysctl(name []int32) ([]byte, error) {
	var size uintptr
	if err := sysctlCall(name, nil, &size); err != nil || size == 0 {
		return nil, err
	}
	if size > maxValue {
		return nil, errors.New("the system's answer is too large")
	}
	value := make([]byte, size)
	if err := sysctlCall(name, &value[0], &size); err != nil {
		return nil, err
	}
	// The process may have changed between the two calls.
	return value[:min(int(size), len(value))], nil
}

func sysctlCall(name []int32, value *byte, size *uintptr) error {
	_, _, errno := syscall.Syscall6(syscall.SYS___SYSCTL,
		uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)),
		uintptr(unsafe.Pointer(value)), uintptr(unsafe.Pointer(size)), 0, 0)
	if errno != 0 {
		return errno
	}
	return nil
}
