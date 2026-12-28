//go:build darwin || linux

package cli

import (
	"syscall"
	"unsafe"
)

type winsize struct{ rows, cols, x, y uint16 }

func ioctlSize(fd uintptr) (size winsize, ok bool) {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(syscall.TIOCGWINSZ), uintptr(unsafe.Pointer(&size)))
	return size, errno == 0
}

func ioctlWidth(fd uintptr) int {
	size, _ := ioctlSize(fd)
	return int(size.cols)
}

// isTTY is whether fd is a terminal. /dev/null is a character device but isn't one.
func isTTY(fd uintptr) bool {
	_, ok := ioctlSize(fd)
	return ok
}
