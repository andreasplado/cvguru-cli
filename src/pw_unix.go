//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func readPassword(label string) string {
	fmt.Fprint(os.Stderr, label)
	off := exec.Command("stty", "-echo")
	off.Stdin = os.Stdin
	hidden := off.Run() == nil
	s, _ := stdin.ReadString('\n')
	if hidden {
		on := exec.Command("stty", "echo")
		on.Stdin = os.Stdin
		on.Run()
		fmt.Fprintln(os.Stderr)
	}
	return strings.TrimRight(s, "\r\n")
}
