package flac

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	filepathpkg "path/filepath"
	"strconv"
	"strings"

	"github.com/soerenschneider/flac-mate/pkg"
	"go.uber.org/multierr"
)

const SyntheticFilePathTag = "_filepath"

const (
	TagAlbumArtist = "ALBUMARTIST"
	TagAlbum       = "ALBUM"
	TagArtist      = "ARTIST"
	TagBand        = "BAND"
	TagComment     = "COMMENT"
	TagComposer    = "COMPOSER"
	TagDate        = "DATE"
	TagDiscNumber  = "DISCNUMBER"
	TagDiscsTotal  = "DISCTOTAL"
	TagGenre       = "GENRE"
	TagTitle       = "TITLE"
	TagTrackNumber = "TRACKNUMBER"
	TagTracksTotal = "TRACKTOTAL"
)

var AllowedTags = map[string]bool{
	TagAlbumArtist: true,
	TagAlbum:       true,
	TagArtist:      true,
	TagBand:        true,
	TagComment:     true,
	TagComposer:    true,
	TagDate:        true,
	TagDiscNumber:  true,
	TagDiscsTotal:  true,
	TagGenre:       true,
	TagTitle:       true,
	TagTrackNumber: true,
	TagTracksTotal: true,
}

// FLAC metadata tags mapping - must be ordered
var TagMappings = map[string]string{
	"aa": TagAlbumArtist,
	"ba": TagBand,
	"cm": TagComment,
	"nt": TagTracksTotal,
	"di": TagDiscNumber,
	"dt": TagDiscsTotal,
	"a":  TagArtist,
	"b":  TagAlbum,
	"c":  TagComposer,
	"d":  TagDate,
	"g":  TagGenre,
	"n":  TagTrackNumber,
	"t":  TagTitle,
}

type FlacImage struct {
	Type        string
	MIMEType    string
	Description string
	Width       string
	Height      string
	Depth       string
	Colors      string
	Size        string
}

// MultiValueSeparator joins the values of tags that occur more than once in a file.
const MultiValueSeparator = "; "

// runMetaflac executes metaflac with the given args and returns stdout. op is only used for error messages.
func runMetaflac(op string, args ...string) ([]byte, error) {
	cmd := exec.Command("metaflac", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		var exitError *exec.ExitError
		if errors.As(err, &exitError) {
			stderrOutput := strings.TrimSpace(stderr.String())
			if stderrOutput != "" {
				return nil, fmt.Errorf("metaflac %s failed (exit code %d): %s", op, exitError.ExitCode(), stderrOutput)
			}
			return nil, fmt.Errorf("metaflac %s failed with exit code %d", op, exitError.ExitCode())
		}
		return nil, fmt.Errorf("metaflac %s failed to execute: %w", op, err)
	}
	return output, nil
}

// padTrackNumber zero-pads track numbers to 2 digits, also for the "3/12" notation.
func padTrackNumber(value string) string {
	num, total, hasTotal := strings.Cut(value, "/")
	n, err := strconv.Atoi(strings.TrimSpace(num))
	if err != nil {
		return value
	}
	if hasTotal {
		return fmt.Sprintf("%02d/%s", n, strings.TrimSpace(total))
	}
	return fmt.Sprintf("%02d", n)
}

// FetchMetadata fetches metadata for a given file path.
// The metadata is returned as a map[string]string. Tag names are normalized to upper case
// (Vorbis comment names are case-insensitive) and the values of tags that occur multiple
// times are joined with MultiValueSeparator.
func FetchMetadata(filepath string, tags []string, includeFile bool) (map[string]string, error) {
	_, err := os.Stat(filepath)
	if err != nil {
		return nil, err
	}

	var args []string
	if len(tags) == 0 {
		args = append(args, "--export-tags-to=-")
	} else {
		for _, tag := range tags {
			args = append(args, fmt.Sprintf("--show-tag=%s", tag))
		}
	}
	args = append(args, filepath)

	output, err := runMetaflac("read", args...)
	if err != nil {
		return nil, err
	}

	metadata := make(map[string]string)
	for _, line := range strings.Split(string(output), "\n") {
		line = strings.TrimSpace(line)
		tag, value, found := strings.Cut(line, "=")
		if !found || tag == "" || value == "" {
			continue
		}

		tag = strings.ToUpper(tag)
		if tag == TagTrackNumber {
			value = padTrackNumber(value)
		}

		if existing, ok := metadata[tag]; ok {
			if existing != value {
				metadata[tag] = existing + MultiValueSeparator + value
			}
		} else {
			metadata[tag] = value
		}
	}

	// Attach filepath to metadata if we have any metadata
	if includeFile && len(metadata) > 0 {
		metadata[SyntheticFilePathTag] = filepath
	}

	return metadata, nil
}

func RemoveMetadata(filepath string, data map[string]string) error {
	if len(data) == 0 {
		return errors.New("no data provided")
	}

	_, err := os.Stat(filepath)
	if err != nil {
		return err
	}

	var removeArgs []string
	for tag := range data {
		removeArgs = append(removeArgs, fmt.Sprintf("--remove-tag=%s", tag))
	}

	removeArgs = append(removeArgs, filepath)
	_, err = runMetaflac("remove", removeArgs...)
	return err
}

// NormalizeTag expands short notations (e.g. "%a") and upper-cases the tag name.
func NormalizeTag(tag string) (string, error) {
	if strings.HasPrefix(tag, "%") {
		expanded, err := ExpandTag(strings.TrimPrefix(tag, "%"))
		if err != nil {
			return "", err
		}
		tag = expanded
	}
	tag = strings.ToUpper(strings.TrimSpace(tag))
	if tag == "" {
		return "", errors.New("empty tag name")
	}
	return tag, nil
}

// SetMetadata writes/overwrites metadata values for a given file. An empty value deletes the tag.
// Removing the old and setting the new values happens in a single metaflac invocation, so a
// failure does not leave the file with the old values removed but the new ones missing.
func SetMetadata(filepath string, data map[string]string, force bool) error {
	if len(data) == 0 {
		return errors.New("no data provided")
	}

	_, err := os.Stat(filepath)
	if err != nil {
		return err
	}

	normalized := make(map[string]string, len(data))
	for tag, value := range data {
		tag, err := NormalizeTag(tag)
		if err != nil {
			return err
		}
		if _, found := AllowedTags[tag]; !found && !force {
			return fmt.Errorf("refusing to write unknown tag %q", tag)
		}
		normalized[tag] = value
	}

	var args []string
	for tag := range normalized {
		args = append(args, fmt.Sprintf("--remove-tag=%s", tag))
	}
	for tag, value := range normalized {
		if strings.TrimSpace(value) != "" {
			args = append(args, fmt.Sprintf("--set-tag=%s=%s", tag, value))
		}
	}
	args = append(args, filepath)

	_, err = runMetaflac("write", args...)
	return err
}

// withTempCopy runs fn on a temporary copy of path and only replaces the original if fn succeeds.
func withTempCopy(path string, fn func(tmp string) error) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}

	src, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()

	tmp, err := os.CreateTemp(filepathpkg.Dir(path), ".flac-mate-*.flac")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()

	if _, err := io.Copy(tmp, src); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, info.Mode().Perm()); err != nil {
		return err
	}

	if err := fn(tmpName); err != nil {
		return err
	}

	return os.Rename(tmpName, path)
}

// SetPicture replaces all pictures of a given file with the specified picture. The operation
// is performed on a temporary copy so the original pictures survive a failed import.
func SetPicture(flacFilePath string, pictureFilePath string) error {
	isValid, _, _, err := pkg.IsValidImage(pictureFilePath)
	if err != nil {
		return err
	}
	if !isValid {
		return fmt.Errorf("%s is not a valid jpeg or png image", pictureFilePath)
	}

	return withTempCopy(flacFilePath, func(tmp string) error {
		if err := DeletePictures(tmp); err != nil {
			return err
		}
		_, err := runMetaflac("import picture", fmt.Sprintf("--import-picture-from=%s", pictureFilePath), tmp)
		return err
	})
}

// DeletePictures deletes all pictures from a given flac
func DeletePictures(filepath string) error {
	_, err := os.Stat(filepath)
	if err != nil {
		return err
	}

	_, err = runMetaflac("remove pictures", "--remove", "--block-type=PICTURE", filepath)
	return err
}

// ExpandTag expands the given tag from short notation to long notation.
// Returns the string representation of the tag.
func ExpandTag(tag string) (string, error) {
	if tag == "" {
		return "", nil
	}

	if expanded, exists := TagMappings[strings.ToLower(strings.TrimPrefix(tag, "%"))]; exists {
		return expanded, nil
	}

	return "", fmt.Errorf("short notation %q not found", tag)
}

func GetFlacImages(filepath string) ([]FlacImage, error) {
	cmd := exec.Command("metaflac", "--list", "--block-type=PICTURE", filepath)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out

	err := cmd.Run()
	if err != nil {
		return nil, fmt.Errorf("error running metaflac: %v\nOutput: %s", err, out.String())
	}

	lines := strings.Split(out.String(), "\n")
	var images []FlacImage
	var current FlacImage

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "METADATA block #") && current.MIMEType != "" {
			images = append(images, current)
			current = FlacImage{}
		}
		switch {
		case strings.HasPrefix(line, "type:"):
			current.Type = strings.TrimSpace(strings.TrimPrefix(line, "type:"))
		case strings.HasPrefix(line, "MIME type:"):
			current.MIMEType = strings.TrimSpace(strings.TrimPrefix(line, "MIME type:"))
		case strings.HasPrefix(line, "description:"):
			current.Description = strings.TrimSpace(strings.TrimPrefix(line, "description:"))
		case strings.HasPrefix(line, "width:"):
			current.Width = strings.TrimSpace(strings.TrimPrefix(line, "width:"))
		case strings.HasPrefix(line, "height:"):
			current.Height = strings.TrimSpace(strings.TrimPrefix(line, "height:"))
		case strings.HasPrefix(line, "depth:"):
			current.Depth = strings.TrimSpace(strings.TrimPrefix(line, "depth:"))
		case strings.HasPrefix(line, "colors:"):
			current.Colors = strings.TrimSpace(strings.TrimPrefix(line, "colors:"))
		case strings.HasPrefix(line, "data length:"):
			current.Size = strings.TrimSpace(strings.TrimPrefix(line, "data length:"))
		}
	}
	if current.MIMEType != "" {
		images = append(images, current)
	}
	return images, nil
}

// String returns a human-readable string representation of the image metadata
func (img FlacImage) String() string {
	return fmt.Sprintf(
		`Image:
  Type        : %s
  MIME Type   : %s
  Description : %s
  Dimensions  : %sx%s px
  Depth       : %s bits
  Colors      : %s
  Size        : %s bytes`,
		img.Type,
		img.MIMEType,
		img.Description,
		img.Width,
		img.Height,
		img.Depth,
		img.Colors,
		img.Size,
	)
}

// ExpandTags expands the given tags from their short notation to long notation.
// Returns a slice of strings for the tags.
func ExpandTags(tags []string) ([]string, error) {
	if len(tags) == 0 {
		return []string{}, nil
	}

	var result []string
	var errs error
	for _, tag := range tags {
		if strings.HasPrefix(tag, "%") {
			var err error
			tag, err = ExpandTag(tag)
			if err != nil {
				errs = multierr.Append(errs, err)
			}
		}
		if tag != "" {
			result = append(result, tag)
		}
	}

	return result, errs
}
