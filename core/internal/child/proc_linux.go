package child

import (
	"bytes"
	"errors"
	"io/fs"
	"strconv"
	"strings"
	"syscall"

	"github.com/tsukumogami/bunki/core/internal/fsread"
)

// maxProcFile bounds a file read from /proc. The arguments are the largest.
const maxProcFile = 4 << 20

// readProc reads a process from /proc.
func readProc(pid int) (procInfo, error) {
	dir := "/proc/" + strconv.Itoa(pid)
	stat, err := fsread.ReadSmall(dir+"/stat", maxProcFile)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
		return procInfo{}, errNoProcess
	}
	if err != nil {
		return procInfo{}, err
	}
	// "pid (name) state ...": the name can hold anything, so the fields are
	// counted from its last parenthesis. The start time is the 22nd.
	fields := strings.Fields(string(stat[bytes.LastIndexByte(stat, ')')+1:]))
	if len(fields) < 20 {
		return procInfo{}, errors.New("its stat file is too short")
	}
	info := procInfo{uid: -1, dead: fields[0] == "Z" || fields[0] == "X"}
	if info.started, err = strconv.ParseInt(fields[19], 10, 64); err != nil {
		return procInfo{}, err
	}
	// What can't be read stays empty, and the process unconfirmed.
	if status, err := fsread.ReadSmall(dir+"/status", maxProcFile); err == nil {
		info.uid = statusUID(string(status))
	}
	if program, err := fsread.Resolve(dir + "/exe"); err == nil {
		info.program = program
	}
	if args, err := fsread.ReadSmall(dir+"/cmdline", maxProcFile); err == nil && len(args) > 0 {
		info.argv = strings.Split(strings.TrimSuffix(string(args), "\x00"), "\x00")
	}
	return info, nil
}

// statusUID returns the user a status file names, or -1 when it names none or
// the process runs with another's rights.
func statusUID(status string) int {
	for line := range strings.Lines(status) {
		rest, ok := strings.CutPrefix(line, "Uid:")
		if !ok {
			continue
		}
		ids := strings.Fields(rest) // real, effective, saved, file system
		if len(ids) < 2 || ids[0] != ids[1] {
			return -1
		}
		if uid, err := strconv.Atoi(ids[0]); err == nil {
			return uid
		}
	}
	return -1
}
