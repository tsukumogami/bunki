package niwarun

import "syscall"

// setParentDeath asks Linux to SIGKILL niwa when the thread that started it
// ends, as it does when bunki-core is killed outright and no cancel runs.
func setParentDeath(attr *syscall.SysProcAttr) {
	attr.Pdeathsig = syscall.SIGKILL
}
