package rename

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/rs/zerolog/log"
	"github.com/soerenschneider/flac-mate/internal"
	"github.com/soerenschneider/flac-mate/internal/flac"
	"github.com/soerenschneider/flac-mate/internal/image"
	"github.com/soerenschneider/flac-mate/pkg"
	"go.uber.org/multierr"
)

// Unwanted characters for filenames
var unwantedCharsRegex = regexp.MustCompile(`[/\\!?%$*|"'<>]`)

type RenameArgs struct {
	RootDir         string
	DirName         string
	Filenames       []string
	FileScheme      string
	DirScheme       string
	RenameCover     string
	MetaUniformTags []string
}

func GeneratePlans(target, dirScheme, fileScheme, coverName string, metaUniformFlags []string) (*internal.DirRenamePlans, error) {
	info, err := os.Stat(target)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", target)
	}
	if coverName == "" {
		coverName = "cover"
	}

	// Walk directories in reverse order (bottom-up)
	var dirs []string
	err = filepath.Walk(target, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			dirs = append(dirs, path)
		}
		return nil
	})

	if err != nil {
		return nil, err
	}

	plan := &internal.DirRenamePlans{
		Plans:     make([]*internal.DirRenamePlan, 0),
		CreatedAt: time.Now(),
	}

	// Process directories from deepest to shallowest
	var errs error
	for i := len(dirs) - 1; i >= 0; i-- {
		dirname := dirs[i]

		dirEntries, err := os.ReadDir(dirname)
		if err != nil {
			errs = multierr.Append(errs, err)
			continue
		}

		var filenames []string
		for _, entry := range dirEntries {
			if !entry.IsDir() {
				filenames = append(filenames, entry.Name())
			}
		}

		dirName, err := filepath.Rel(target, dirname)
		if err != nil {
			return nil, err
		}

		args := RenameArgs{
			RootDir:         target,
			DirName:         dirName,
			Filenames:       filenames,
			FileScheme:      fileScheme,
			DirScheme:       dirScheme,
			RenameCover:     coverName,
			MetaUniformTags: metaUniformFlags,
		}

		action, err := generateDirPlan(args)
		if err != nil {
			errs = multierr.Append(errs, err)
		} else if action.Applicable() {
			plan.Plans = append(plan.Plans, action)
		}
	}

	return plan, errs
}

func ApplyPlans(plans *internal.DirRenamePlans) error {
	var errs error
	for _, action := range plans.Plans {
		if action.Applicable() {
			if err := action.Apply(); err != nil {
				errs = multierr.Append(errs, err)
			}
		}
	}

	return errs
}

// planRenameFile renames a file based on scheme and metadata
func planRenameFile(scheme, rootDir, dirName, fileName string, metadata map[string]string) (string, string, bool, error) {
	// Apply metadata to scheme
	newFilename, err := internal.ApplyMetadataToScheme(scheme, metadata)
	if err != nil {
		return "", "", false, err
	}

	newFilename = newFilename + ".flac"
	newFilename = unwantedCharsRegex.ReplaceAllString(newFilename, "")

	if fileName == newFilename {
		return "", "", false, nil
	}

	return fileName, newFilename, true, nil
}

// planRenameDir renames directory based on scheme and metadata
func planRenameDir(dirScheme, dirname string, fileMetadata map[string]string) (string, string, bool) {
	// The root directory itself can not be moved into a subdirectory of itself.
	if dirname == "." || dirname == "" {
		return "", "", false
	}

	// Sanitize the metadata values (not the scheme), so that a "/" in a value (e.g. "AC/DC")
	// does not introduce additional directory levels.
	sanitized := make(map[string]string, len(fileMetadata))
	for k, v := range fileMetadata {
		sanitized[k] = unwantedCharsRegex.ReplaceAllString(v, "")
	}

	newDirname, err := internal.ApplyMetadataToScheme(dirScheme, sanitized)
	if err != nil {
		log.Warn().Err(err).Str("dir", dirname).Msg("could not apply metadata to directory scheme")
		return "", "", false
	}
	newDirname = strings.Trim(filepath.Clean(newDirname), "/")
	if newDirname == "" || newDirname == "." {
		return "", "", false
	}

	disc, isMultiDisc := multiDiscNumber(fileMetadata)

	// Walk up as many levels as the scheme has segments. If this is a disc subdirectory
	// (e.g. "Album/CD1"), walk up one additional level so the album directory is replaced.
	segments := len(strings.Split(filepath.ToSlash(newDirname), "/"))
	if isMultiDisc && discDirRegex.MatchString(filepath.Base(dirname)) {
		segments++
	}
	path := dirname
	for i := 0; i < segments; i++ {
		path = filepath.Dir(path)
	}

	newDirname = filepath.Join(path, newDirname)

	if isMultiDisc {
		newDirname = filepath.Join(newDirname, fmt.Sprintf("Disc %d", disc))
	}

	if dirname == newDirname {
		return "", "", false
	}

	return dirname, newDirname, true
}

var discDirRegex = regexp.MustCompile(`(?i)^(cd|disc|disk)\s*\d+$`)

// multiDiscNumber returns the disc number if the album consists of multiple discs.
// DISCNUMBER may be "2" or "2/3"; the total is taken from DISCTOTAL or the "/n" suffix.
func multiDiscNumber(metadata map[string]string) (int, bool) {
	raw, found := metadata[flac.TagDiscNumber]
	if !found || raw == "" {
		return 0, false
	}

	numStr, totalStr, _ := strings.Cut(raw, "/")
	disc, err := strconv.Atoi(strings.TrimSpace(numStr))
	if err != nil || disc < 1 {
		log.Warn().Str("discnumber", raw).Msg("failed to parse disc number")
		return 0, false
	}

	if totalStr == "" {
		totalStr = metadata[flac.TagDiscsTotal]
	}
	total, err := strconv.Atoi(strings.TrimSpace(totalStr))
	if err != nil {
		// no (valid) total available: only treat it as multi-disc if this is not disc 1
		return disc, disc > 1
	}

	return disc, total > 1
}

// canRenameDirectory decides if directory can be renamed based on metadata
func canRenameDirectory(metadata map[string]map[string]bool, scheme string, uniformTags []string) (bool, error) {
	if len(metadata) == 0 {
		return false, internal.ErrIncompleteMetadata
	}

	// find tags with multiple values
	var multiValuedTags []string
	for _, tag := range uniformTags {
		if len(metadata[tag]) > 1 {
			multiValuedTags = append(multiValuedTags, tag)
		}
	}
	if len(multiValuedTags) > 0 {
		return false, fmt.Errorf("%w: %v", internal.ErrMultiValuedTags, multiValuedTags)
	}

	re := regexp.MustCompile(`\((\w+)\)`)
	matches := re.FindAllStringSubmatch(scheme, -1)

	for _, match := range matches {
		if len(match) > 1 {
			tag := match[1]
			tagData, exists := metadata[tag]
			if !exists || len(tagData) == 0 || len(tagData) != 1 {
				return false, fmt.Errorf("%w: tag %q missing or not uniform", internal.ErrIncompleteMetadata, tag)
			}

			// Check if the single value is not empty
			for value := range tagData {
				if value == "" {
					return false, fmt.Errorf("%w: tag %q is empty", internal.ErrIncompleteMetadata, tag)
				}
			}
		}
	}

	return true, nil
}

// planRenameCover returns the old and new base names of the cover image. dirPath must be the full
// path of the directory so the images can be inspected.
func planRenameCover(dirPath string, images []string, coverName string) (string, string, bool) {
	selectedImage, err := pkg.GetMainCover(dirPath, images)
	if selectedImage == "" || err != nil {
		return "", "", false
	}

	newFilename := coverName + strings.ToLower(filepath.Ext(selectedImage))
	if selectedImage == newFilename {
		return "", "", false
	}

	// do not clobber another existing image that already carries the target name
	for _, img := range images {
		if img == newFilename {
			return "", "", false
		}
	}

	return selectedImage, newFilename, true
}

func generateDirPlan(args RenameArgs) (*internal.DirRenamePlan, error) {
	albumMetadata := make(map[string]map[string]bool)
	var collectedImages []string
	var fileMetadata map[string]string
	dirContainsMusic := false

	plan := internal.NewPlan(args.RootDir, args.DirName)

	// Sort filenames for consistent processing
	sort.Strings(args.Filenames)

	dirPath := filepath.Join(args.RootDir, args.DirName)
	targets := make(map[string]string)

	var errs error
	for _, filename := range args.Filenames {
		file := filepath.Join(dirPath, filename)
		if strings.HasSuffix(strings.ToLower(filename), ".flac") {
			dirContainsMusic = true

			var err error
			fileMetadata, err = flac.FetchMetadata(file, nil, false)
			if err != nil {
				errs = multierr.Append(errs, err)
				continue
			}

			if err := internal.HasSufficientMetadata(fileMetadata, args.FileScheme); err != nil {
				errs = multierr.Append(errs, fmt.Errorf("%s: %w", filename, err))
			} else {
				dirName := strings.TrimPrefix(args.DirName, args.RootDir)
				oldPath, newPath, shouldRename, err := planRenameFile(args.FileScheme, args.RootDir, dirName, filename, fileMetadata)
				if err != nil {
					errs = multierr.Append(errs, err)
					continue
				}
				if shouldRename {
					if other, dup := targets[newPath]; dup {
						errs = multierr.Append(errs, fmt.Errorf("%s: %s and %s would both be renamed to %s", args.DirName, other, oldPath, newPath))
					} else {
						targets[newPath] = oldPath
						plan.AddFileAction(oldPath, newPath)
					}
				}
				internal.AppendMetadata(albumMetadata, fileMetadata)
			}
		} else if image.IsImage(file) {
			collectedImages = append(collectedImages, filename)
		}
	}

	if dirContainsMusic {
		// Handle cover image renaming
		if len(collectedImages) > 0 {
			if oldPath, newPath, shouldRename := planRenameCover(dirPath, collectedImages, args.RenameCover); shouldRename {
				plan.SetImageAction(oldPath, newPath)
			}
		}

		// Handle directory renaming
		canRenameDir, err := canRenameDirectory(albumMetadata, args.DirScheme, args.MetaUniformTags)
		if err != nil {
			errs = multierr.Append(errs, fmt.Errorf("%s: %w", args.DirName, err))
		} else if canRenameDir {
			// Convert albumMetadata to single-value metadata for directory naming
			singleMetadata := make(map[string]string)
			for key, valueSet := range albumMetadata {
				if len(valueSet) == 1 {
					for value := range valueSet {
						singleMetadata[key] = value
						break
					}
				}
			}

			if oldPath, newPath, shouldRename := planRenameDir(args.DirScheme, args.DirName, singleMetadata); shouldRename {
				plan.SetDirAction(oldPath, newPath)
			}
		}
	}

	return plan, errs
}
