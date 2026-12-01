// Package kx locates the kxbuild tools.
package kx

import (
	"os"
	"os/exec"
)

// Build returns the kxbuild executable: $KXBUILD, PATH, then the default
// install location.
func Build() string {
	if p := os.Getenv("KXBUILD"); p != "" {
		return p
	}
	if p, err := exec.LookPath("kxbuild"); err == nil {
		return p
	}
	return "/opt/u/kxbuild/bin/kxbuild"
}
