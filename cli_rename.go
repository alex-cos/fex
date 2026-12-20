package main

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/alex-cos/fex/internal/explorer"
	"github.com/alex-cos/files"
	"github.com/spf13/cobra"
)

const renameHelp = `Renaming cannot be undone, and the table is the only trace of the old names.
Use --dry-run first to see what would be renamed, and keep the table to be able
to go back. The selection (filters, sort, head, tail) works as in lf and ld, and
its order is the one of the numbers with --seq.

Nothing is ever overwritten. A name that is taken by something that is not renamed
stops the whole command before anything is renamed. A name taken by another item
of the selection is fine: they are renamed together, so running --seq again, or
with another sort, renumbers the items.
`

// renameFlags are the options of rf and rd: the ones of lf and ld, and how
// to name the items.
type renameFlags struct {
	flags

	uuid      bool
	seq       bool
	seqStart  int
	seqDigits int
	dryRun    bool
}

// renamer renames the items selected by the options, see explorer.RenameFiles.
type renamer func(*explorer.Options, explorer.Naming, bool) ([]explorer.Rename, error)

func newRenameFilesCmd() *cobra.Command {
	return newRenameCmd(&renameSpec{
		use:    "rf [flags] [directory]",
		short:  "Rename the files of a directory",
		what:   "files",
		rename: explorer.RenameFiles,
		long: "Rename the files of a directory (the current one by default), as chosen by\n" +
			"the flags. With --uuid, each file is named after a new UUID, unless its name is\n" +
			"already one. With --seq, the files are numbered in the order of the sort: 001.txt,\n" +
			"002.txt... A file keeps its extension.\n\n" +
			renameHelp + "\n" + filtersHelp,
		example: `  fex rf --uuid --sort created -F 'ext=txt' /mydir
  fex rf --uuid --sort created -F 'ext=txt' -r /mydir
  fex rf --seq --sort created -F 'ext=txt' /mydir
  fex rf --seq --seq-start 10 --seq-digits 4 -r /mydir
  fex rf --seq --dry-run -r /mydir`,
		columns: explorer.FileColumns,
	})
}

func newRenameDirsCmd() *cobra.Command {
	return newRenameCmd(&renameSpec{
		use:    "rd [flags] [directory]",
		short:  "Rename the directories of a directory",
		what:   "directories",
		rename: explorer.RenameDirs,
		long: "Rename the directories of a directory (the current one by default), as chosen\n" +
			"by the flags. With --uuid, each directory is named after a new UUID, unless its\n" +
			"name is already one. With --seq, the directories are numbered in the order of the\n" +
			"sort: 001, 002...\n" +
			"The directory itself is never renamed, and what a directory holds stays in it.\n\n" +
			renameHelp + "\n" + filtersHelp,
		example: `  fex rd --uuid --sort created -r /mydir
  fex rd --seq --sort name /mydir
  fex rd --uuid --dry-run /mydir`,
		columns: explorer.DirColumns,
	})
}

// renameSpec is what tells rf and rd apart.
type renameSpec struct {
	use, short, long, example, what string
	rename                          renamer
	columns                         []string
}

func newRenameCmd(spec *renameSpec) *cobra.Command {
	var f renameFlags

	cmd := &cobra.Command{
		Use:     spec.use,
		Short:   spec.short,
		Long:    spec.long,
		Example: spec.example,
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts, err := f.options(cmd, args)
			if err != nil {
				return err
			}
			naming, err := f.naming(cmd)
			if err != nil {
				return err
			}

			return f.run(cmd, spec, opts, naming)
		},
	}

	f.bind(cmd, "sort by columns separated by commas: "+strings.Join(spec.columns, ", ")+
		" (abbreviations work; prefix a column with - for a descending order)", 0)

	fl := cmd.Flags()
	fl.BoolVar(&f.uuid, "uuid", false, "new UUIDs as names, files keep their extension, UUID names stay")
	fl.BoolVar(&f.seq, "seq", false, "number the items in the order of the sort, files keep their extension")
	fl.IntVar(&f.seqStart, "seq-start", 1, "first number of --seq")
	fl.IntVar(&f.seqDigits, "seq-digits", 3, "least number of digits of --seq, 001 by default, more if needed")
	fl.BoolVarP(&f.dryRun, "dry-run", "n", false, "show what would be renamed, and rename nothing")
	cmd.MarkFlagsOneRequired("uuid", "seq")
	cmd.MarkFlagsMutuallyExclusive("uuid", "seq")

	return cmd
}

// naming returns how to name the items, from the flags.
func (f *renameFlags) naming(cmd *cobra.Command) (explorer.Naming, error) {
	if f.uuid {
		if cmd.Flags().Changed("seq-start") || cmd.Flags().Changed("seq-digits") {
			return explorer.Naming{}, errors.New("--seq-start and --seq-digits only go with --seq")
		}

		return explorer.UUIDNaming(), nil
	}

	if f.seqStart < 0 {
		return explorer.Naming{}, errors.New("--seq-start cannot be negative")
	}
	if f.seqDigits < 1 {
		return explorer.Naming{}, errors.New("--seq-digits must be at least 1")
	}

	return explorer.SequenceNaming(f.seqStart, f.seqDigits), nil
}

func (f *renameFlags) run(cmd *cobra.Command, spec *renameSpec, opts *explorer.Options,
	naming explorer.Naming,
) error {
	renames, listErr := spec.rename(opts, naming, f.dryRun)
	if listErr != nil && !errors.Is(listErr, files.ErrIncomplete) {
		return listErr
	}

	err := show(cmd, len(renames), spec.what, listErr, explorer.Format(f.output), func(w io.Writer) error {
		return explorer.RenderRenames(w, renames, f.renderOptions(opts))
	})
	if err != nil {
		return err
	}

	failed := 0
	for _, r := range renames {
		if r.Err != nil {
			failed++
			fmt.Fprintf(cmd.ErrOrStderr(), "error: %v\n", r.Err)
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d %s could not be renamed", failed, len(renames), spec.what)
	}

	if f.dryRun && len(renames) > 0 {
		fmt.Fprintln(cmd.ErrOrStderr(), "dry run: nothing was renamed")
	}

	return nil
}
