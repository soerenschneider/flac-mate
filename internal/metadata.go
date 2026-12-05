package internal

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/soerenschneider/flac-mate/internal/flac"
)

// UnwrapKeys processes the scheming arguments
func UnwrapKeys(scheme string, directory bool) (string, error) {
	if !directory {
		if !strings.Contains(scheme, "%t") && !strings.Contains(scheme, "%n") {
			return "", fmt.Errorf("error: %%t or %%n has to be present in scheme")
		}
	}

	// Replace longer abbreviations first so that e.g. "%aa" is not consumed by "%a".
	shorts := make([]string, 0, len(flac.TagMappings))
	for short := range flac.TagMappings {
		shorts = append(shorts, short)
	}
	sort.Slice(shorts, func(i, j int) bool {
		if len(shorts[i]) != len(shorts[j]) {
			return len(shorts[i]) > len(shorts[j])
		}
		return shorts[i] < shorts[j]
	})
	for _, short := range shorts {
		scheme = strings.ReplaceAll(scheme, "%"+short, "%("+flac.TagMappings[short]+")s")
	}

	// Check for any remaining %x tags that weren't in TagMappings
	re := regexp.MustCompile(`%[^(]`)
	if unknown := re.FindAllString(scheme, -1); len(unknown) > 0 {
		return "", fmt.Errorf("unknown tag(s) in scheme: %s", strings.Join(unknown, ", "))
	}

	return scheme, nil
}

var ErrMissingMetadata = errors.New("missing metadata")

// HasSufficientMetadata checks if metadata is sufficient for rename operation
func HasSufficientMetadata(metadata map[string]string, scheme string) error {
	if len(metadata) == 0 || scheme == "" {
		return fmt.Errorf("missing metadata/scheme")
	}

	// Find all tags in scheme like %(tagname)s
	re := regexp.MustCompile(`\((\w+)\)`)
	matches := re.FindAllStringSubmatch(scheme, -1)

	var missingMetadata []string
	for _, match := range matches {
		if len(match) > 1 {
			tag := match[1]
			if value, exists := metadata[tag]; !exists || value == "" {
				missingMetadata = append(missingMetadata, tag)
			}
		}
	}

	if len(missingMetadata) > 0 {
		return fmt.Errorf("%w: %s", ErrMissingMetadata, strings.Join(missingMetadata, ", "))
	}

	return nil
}

// AppendMetadata appends file metadata to album metadata collection
func AppendMetadata(albumMetadata map[string]map[string]bool, fileMetadata map[string]string) {
	for key, value := range fileMetadata {
		if albumMetadata[key] == nil {
			albumMetadata[key] = make(map[string]bool)
		}
		albumMetadata[key][value] = true
	}
}

// ApplyMetadataToScheme applies metadata values to a naming scheme
func ApplyMetadataToScheme(scheme string, metadata map[string]string) (string, error) {
	result := scheme
	var missingKeys []string

	re := regexp.MustCompile(`%\((\w+)\)s`)
	result = re.ReplaceAllStringFunc(result, func(match string) string {
		tagMatch := re.FindStringSubmatch(match)
		if len(tagMatch) > 1 {
			tag := tagMatch[1]
			if value, exists := metadata[tag]; exists {
				if tag == flac.TagDiscNumber {
					return fmt.Sprintf("CD%s", value)
				}
				return value
			}
			if tag == flac.TagDiscNumber {
				// disc number is optional, drop the placeholder
				return ""
			}
			missingKeys = append(missingKeys, tag)
		}
		return match
	})

	if len(missingKeys) > 0 {
		return "", fmt.Errorf("metadata key(s) not found in map: %s", strings.Join(missingKeys, ", "))
	}

	return result, nil
}
