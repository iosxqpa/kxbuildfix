// Package kx locates the kxbuild tools.
package kx

import (
	"os"
	"os/exec"
)

// Build returns the kxbuild executable: $KXBUILD, then PATH. When neither has
// it, the bare name is returned so that running it reports "not found".
func Build() string {
	if p := os.Getenv("KXBUILD"); p != "" {
		return p
	}
	if p, err := exec.LookPath("kxbuild"); err == nil {
		return p
	}
	return "kxbuild"
}
