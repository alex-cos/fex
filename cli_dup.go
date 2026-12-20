package main

import (
	"errors"
	"io"
	"strings"

	"github.com/alex-cos/fex/internal/explorer"
	"github.com/alex-cos/files"
	"github.com/spf13/cobra"
)

func newDuplicatesCmd() *cobra.Command {
	var f flags

	cmd := &cobra.Command{
		Use:   "dup [flags] [directory]",
		Short: "List the duplicate files of a directory",
		Long: "List the files of a directory (the current one by default) which have the same\n" +
			"content, as groups of a table. With -r, the files of all the subdirectories are\n" +
			"compared together. Files are compared by size, then by SHA-256 hash.\n\n" +
			"Empty files are left out, unless --empty asks for them only. The filters choose\n" +
			"the files to compare. --head and --tail keep whole groups.\n\n" + filtersHelp,
		Example: `  fex dup /mydir
  fex dup -r /mydir
  fex dup -r -F 'ext=jpg' /mydir
  fex dup -r -F 'size>1Mb' -h 10 /mydir
  fex dup -r -1 /mydir`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts, err := f.options(cmd, args)
			if err != nil {
				return err
			}

			groups, listErr := explorer.FindDuplicates(opts)
			if listErr != nil && !errors.Is(listErr, files.ErrIncomplete) {
				return listErr
			}

			return show(cmd, len(groups), "duplicates", listErr, explorer.Format(f.output), func(w io.Writer) error {
				return explorer.RenderDuplicates(w, groups, f.renderOptions(opts))
			})
		},
	}

	// The paths are what tells duplicates apart, so they are whole by default.
	f.bind(cmd, "sort by columns separated by commas: "+strings.Join(explorer.FileColumns, ", ")+
		" (orders the files of a group, and the groups by their first file)", 0)
	f.bindNames(cmd)

	fl := cmd.Flags()
	f.sort = explorer.DefaultDuplicateSort
	fl.Lookup("sort").DefValue = explorer.DefaultDuplicateSort
	fl.Lookup("empty").Usage = "compare the empty files only, which are left out otherwise"
	fl.Lookup("head").Usage = "only the first N groups"
	fl.Lookup("tail").Usage = "only the last N groups"

	return cmd
}
