//go:build !linux

package reauthruntime

import "os/exec"

func configureProcess(_ *exec.Cmd) {}
