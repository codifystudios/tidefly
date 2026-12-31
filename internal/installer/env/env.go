package env

import (
	"os"
	"path/filepath"
)

// PlaneDir returns the directory where tidefly-plane config lives.
// TIDEFLY_DIR overrides it.
func PlaneDir() string {
	if p := os.Getenv("TIDEFLY_DIR"); p != "" {
		return p
	}
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		base = filepath.Join(os.Getenv("HOME"), ".local", "share")
	}
	return filepath.Join(base, "tidefly-plane")
}
