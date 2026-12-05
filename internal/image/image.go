package image

import (
	"path/filepath"
	"strings"

	"github.com/soerenschneider/flac-mate/pkg"
)

func IsImage(filename string) bool {
	imageExtensions := map[string]bool{
		".jpg":  true,
		".jpeg": true,
		".png":  true,
		".gif":  true,
		".bmp":  true,
		".tiff": true,
		".webp": true,
	}

	ext := strings.ToLower(filepath.Ext(filename))
	if imageExtensions[ext] {
		isValid, _, _, _ := pkg.IsValidImage(filename)
		return isValid
	}

	return false
}
