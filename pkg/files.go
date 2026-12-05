package pkg

import (
	"os"
	"path/filepath"
	"strings"
)

func GetExpandedFile(filename string) string {
	dir, err := os.UserHomeDir()
	if err != nil {
		return filename
	}

	if strings.HasPrefix(filename, "~/") {
		return filepath.Join(dir, filename[2:])
	}

	if strings.HasPrefix(filename, "$HOME/") {
		return filepath.Join(dir, filename[6:])
	}

	return filename
}
