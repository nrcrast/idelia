//go:build !unix

package player

import "os/exec"

func startMPV(string, []string) (link, error) { return nil, exec.ErrNotFound }
