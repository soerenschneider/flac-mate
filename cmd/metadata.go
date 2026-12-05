package cmd

import (
	"github.com/soerenschneider/flac-mate/internal/flac"
	"github.com/spf13/cobra"
)

var (
	defaultUniformCmdTags = []string{flac.TagArtist, flac.TagAlbum, flac.TagDate, flac.TagGenre}
	defaultCleansedTags   = []string{flac.TagArtist, flac.TagAlbum, flac.TagDate, flac.TagGenre, flac.TagTrackNumber, flac.TagTitle, flac.TagDiscNumber}

	// these tags are not safe for being set recursively and indicate misusage
	unsafeRecursiveTags = []string{
		flac.TagTitle,
		flac.TagTrackNumber,
	}

	flagMetaReadTags    []string
	flagMetaWriteData   map[string]string
	flagMetaUniformTags []string
	flagMetaPictureFile string
	flagMetaWriteForce  bool
	flagMetaJsonOutput  bool
)

// CLI command structure
var metadataCmd = &cobra.Command{
	Use: "metadata",
	Aliases: []string{
		"meta",
	},
	Short: "A tool for managing FLAC metadata",
}

func init() {
	RootCmd.AddCommand(metadataCmd)
}
