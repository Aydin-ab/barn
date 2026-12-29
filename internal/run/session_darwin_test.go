package run

import "syscall"

func sessionOf(pid int) (int, error) { return syscall.Getsid(pid) }
