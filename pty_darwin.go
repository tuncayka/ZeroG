//go:build darwin

package main

import (
	"bytes"
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

type ptyWinsize struct {
	Rows uint16
	Cols uint16
	X    uint16
	Y    uint16
}

// openPTY allocates a macOS pseudo-terminal pair using pure Go stdlib syscalls.
func openPTY() (*os.File, *os.File, error) {
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, nil, err
	}

	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), uintptr(syscall.TIOCPTYGRANT), 0); errno != 0 {
		_ = master.Close()
		return nil, nil, fmt.Errorf("TIOCPTYGRANT failed: %w", errno)
	}

	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), uintptr(syscall.TIOCPTYUNLK), 0); errno != 0 {
		_ = master.Close()
		return nil, nil, fmt.Errorf("TIOCPTYUNLK failed: %w", errno)
	}

	var nameBuf [128]byte
	if _, _, errno := syscall.Syscall(
		syscall.SYS_IOCTL,
		master.Fd(),
		uintptr(syscall.TIOCPTYGNAME),
		uintptr(unsafe.Pointer(&nameBuf[0])),
	); errno != 0 {
		_ = master.Close()
		return nil, nil, fmt.Errorf("TIOCPTYGNAME failed: %w", errno)
	}

	n := bytes.IndexByte(nameBuf[:], 0)
	if n <= 0 {
		_ = master.Close()
		return nil, nil, fmt.Errorf("invalid PTY slave name")
	}
	slaveName := string(nameBuf[:n])

	slave, err := os.OpenFile(slaveName, os.O_RDWR|syscall.O_NOCTTY|syscall.O_CLOEXEC, 0)
	if err != nil {
		_ = master.Close()
		return nil, nil, err
	}

	ws := ptyWinsize{Rows: 24, Cols: 80}
	_, _, _ = syscall.Syscall(
		syscall.SYS_IOCTL,
		slave.Fd(),
		uintptr(syscall.TIOCSWINSZ),
		uintptr(unsafe.Pointer(&ws)),
	)

	return master, slave, nil
}
