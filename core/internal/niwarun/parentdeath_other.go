//go:build !linux

package niwarun

import "syscall"

// setParentDeath does nothing where the platform has no parent-death
// signal. A make bunki was killed under is still read as cut off at the
// next start, from its record.
func setParentDeath(*syscall.SysProcAttr) {}
