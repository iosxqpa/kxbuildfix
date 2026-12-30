// Package kx locates the kxapp tools.
package kx

import (
	"os"
	"os/exec"
)

// Build returns the kxapp executable: $KXAPP, then PATH. When neither has
// it, the bare name is returned so that running it reports "not found".
func Build() string {
	if p := os.Getenv("KXAPP"); p != "" {
		return p
	}
	if p, err := exec.LookPath("kxapp"); err == nil {
		return p
	}
	return "kxapp"
}
