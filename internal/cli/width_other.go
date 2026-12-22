//go:build !darwin && !linux

package cli

func ioctlWidth(uintptr) int { return 0 }

func isTTY(uintptr) bool { return false }
