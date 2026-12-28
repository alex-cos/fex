package main

import (
	"errors"
	"io"
	"strings"

	"github.com/alex-cos/fex/internal/explorer"
	"github.com/alex-cos/files"
	"github.com/spf13/cobra"
)

func newListCmd() *cobra.Command {
	var f flags

	cmd := &cobra.Command{
		Use:   "ls [flags] [directory]",
		Short: "List the files and the directories of a directory",
		Long: "List the files and the directories of a directory (the current one by default)\n" +
			"as a table with their name, category, size, creation and modification dates.\n" +
			"The category of a directory is Directory.\n\n" +
			"The size of a directory covers everything it holds, at any depth, as in ld, so\n" +
			"the whole tree is read. By default the directories come first, then the files.\n" +
			"With -r, the order is the one of the paths: a directory is just before its content.\n\n" +
			filtersHelp,
		Example: `  fex ls
  fex ls /mydir
  fex ls -r -x node_modules -x .git /mydir
  fex ls -F 'type=dir' /mydir
  fex ls -s -size -h 10 /mydir
  fex ls -r -F 'modified>now-1d' -1 /mydir`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts, err := f.options(cmd, args)
			if err != nil {
				return err
			}

			list, listErr := explorer.ListEntries(opts)
			if listErr != nil && !errors.Is(listErr, files.ErrIncomplete) {
				return listErr
			}

			return show(cmd, len(list), "entries", listErr, explorer.Format(f.output), func(w io.Writer) error {
				return explorer.RenderEntries(w, list, f.renderOptions(opts))
			})
		},
	}
	f.bind(cmd, "sort by columns separated by commas: "+strings.Join(explorer.EntryColumns, ", ")+
		" (abbreviations such as t,n work; prefix a column with - for a descending order)."+
		" Default: type,name, or name with -r", explorer.DefaultNameWidth)
	f.bindNames(cmd)

	// The default depends on -r, so it is left to the listing.
	f.sort = ""
	cmd.Flags().Lookup("sort").DefValue = ""

	return cmd
}
