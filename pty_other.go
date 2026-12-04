//go:build !darwin

package main

import (
	"errors"
	"os"
)

func openPTY() (*os.File, *os.File, error) {
	return nil, nil, errors.New("pty unsupported on this platform")
}
