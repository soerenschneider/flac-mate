package cmd

import (
	"encoding/json"
	"fmt"

	"github.com/rs/zerolog/log"
	"github.com/soerenschneider/flac-mate/internal"
	"github.com/soerenschneider/flac-mate/internal/rename"
	"github.com/soerenschneider/flac-mate/internal/tui"
	"github.com/soerenschneider/flac-mate/pkg"
	"golang.org/x/term"

	"os"

	"github.com/spf13/cobra"
	"go.uber.org/multierr"
)

var renameCmd = &cobra.Command{
	Use:   "rename",
	Short: "Rename FLAC files and directories based on metadata",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cmd.SilenceUsage = true
		target := pkg.GetExpandedFile(args[0])

		dirScheme, err := internal.UnwrapKeys(flagRenameDirScheme, true)
		if err != nil {
			return err
		}

		fileScheme, err := internal.UnwrapKeys(flagRenameScheme, false)
		if err != nil {
			return err
		}

		var plans *internal.DirRenamePlans
		if flagRenamePlanInputFile != "" {
			data, err := os.ReadFile(flagRenamePlanInputFile)
			if err != nil {
				return err
			}
			plans = &internal.DirRenamePlans{}
			if err := json.Unmarshal(data, plans); err != nil {
				return fmt.Errorf("could not parse plan file %s: %w", flagRenamePlanInputFile, err)
			}
		} else {
			plans, err = rename.GeneratePlans(target, dirScheme, fileScheme, flagRenameCoverName, flagMetaUniformTags)
			if err != nil {
				if plans == nil {
					return err
				}
				// problems with individual directories should not prevent renaming the rest
				for _, e := range multierr.Errors(err) {
					log.Warn().Err(e).Msg("skipping")
				}
			}

			if flagRenamePlanOutputFile != "" {
				encoded, err := json.Marshal(plans)
				if err != nil {
					return err
				}

				return os.WriteFile(flagRenamePlanOutputFile, encoded, 0644)
			}
		}

		if len(plans.Plans) == 0 {
			fmt.Println("Nothing to do")
			return nil
		}

		if flagRenameDryrun {
			fmt.Println(plans)
			fmt.Println("Dry run, not renaming anything")
			return nil
		}

		if !flagRenameForce {
			proceed, err := approvePlans(plans)
			if err != nil {
				return fmt.Errorf("could not ask for approval: %w", err)
			}
			if !proceed {
				fmt.Println("Exiting")
				return nil
			}
		}

		fmt.Println("Renaming files")

		return rename.ApplyPlans(plans)
	},
}

func approvePlans(plans *internal.DirRenamePlans) (bool, error) {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return false, fmt.Errorf("cannot prompt for confirmation: not an interactive terminal (use --force to skip)")
	}

	fmt.Println(plans)

	return tui.Confirm("Proceed?")

}

const (
	defaultRenameFileScheme = "%n - %a - %t"
	defaultRenameDirScheme  = "%a - %d - %b"
)

var (
	flagRenameScheme         string
	flagRenameDirScheme      string
	flagRenameDryrun         bool
	flagRenameForce          bool
	flagRenamePlanOutputFile string
	flagRenamePlanInputFile  string
	flagRenameCoverName      string
)

func init() {
	RootCmd.AddCommand(renameCmd)

	renameCmd.Flags().StringVarP(&flagRenameScheme, "file-scheme", "f", defaultRenameFileScheme, "File naming scheme")
	renameCmd.Flags().StringVarP(&flagRenameDirScheme, "directory-scheme", "d", defaultRenameDirScheme, "Directory naming scheme")
	renameCmd.Flags().BoolVarP(&flagRenameDryrun, "dry-run", "n", false, "Dry run mode")
	renameCmd.Flags().BoolVarP(&flagRenameForce, "force", "", false, "Do not try to ask for confirmation")
	renameCmd.Flags().StringVarP(&flagRenameCoverName, "cover-name", "c", "cover", "Cover image name")
	renameCmd.Flags().StringVarP(&flagRenamePlanOutputFile, "plan-output-file", "o", "", "Write plan to file and exit")
	renameCmd.Flags().StringVarP(&flagRenamePlanInputFile, "plan-input-file", "i", "", "Apply plan from file and exit")
	renameCmd.MarkFlagsMutuallyExclusive("plan-output-file", "plan-input-file")
}
