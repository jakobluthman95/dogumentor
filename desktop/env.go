package main

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"
)

// useLoginShellPath gives the app the PATH of the user's login shell. Apps
// started from Finder get a minimal PATH, so the ntn and gh CLIs that Dogumentor
// falls back to without tokens would not be found.
func useLoginShellPath() {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/zsh"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	const mark = "__DGM_PATH__"
	out, err := exec.CommandContext(ctx, shell, "-ilc", `printf '`+mark+`%s`+mark+`' "$PATH"`).Output()
	if err != nil {
		return
	}
	parts := strings.Split(string(out), mark)
	if len(parts) >= 3 && parts[1] != "" {
		os.Setenv("PATH", parts[1])
	}
}
