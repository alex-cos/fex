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

const filtersHelp = `Filters (-F) are conditions on the columns, such as:

  name~/.*test.*/        name matching a regular expression (add i for no case: /test/i)
  ext=txt                extension
  category=image         category
  size>10Mb              size, with b, k, m, g, t, p, optionally followed by b or ib
  created>2024-01-31     date (2024-01-31, "2024-01-31 15:04"), or now-7d, today
  modified<now-2w        now or today, plus or minus s, m, h, d, w
  files<50  dirs=0       number of files or directories (ld)

Operators are = != < <= > >= ~ !~. Conditions are combined with && (and),
|| (or), ! (not) and parentheses. Repeating -F combines the filters with and.
Quote a condition containing a space, or a character the shell reads.

Fields of lf: name path ext category size created modified.
Fields of ld: name path size dirs files.
Fields of ls: name path ext category type size created modified. The type is file or dir.

A date alone stands for the whole day: modified=2024-01-31 is any time that day.
`

// flags are the options shared by lf and ld.
type flags struct {
	sort      string
	recursive bool
	depth     int
	exclude   []string
	empty     bool
	head      int
	tail      int
	filter    string
	filters   []string
	width     int
	names     bool
	output    string
}

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:          "fex",
		Short:        "fex is a file explorer for the command line",
		Version:      fmt.Sprintf("%s (built %s)", version, buildDate),
		SilenceUsage: true,
		Long: "fex lists (ls, lf, ld) and renames (rf, rd) the files and the directories of a\n" +
			"directory, and finds its duplicate files (dup), filtered and sorted as asked.\n" +
			"The result is a table. Run fex <command> --help for the details.",
	}
	root.AddCommand(newListCmd(), newListFilesCmd(), newListDirsCmd(), newDuplicatesCmd(),
		newRenameFilesCmd(), newRenameDirsCmd())

	return root
}

// addHelpFlag defines --help without its usual shorthand -h, which lf and ld
// use for --head. Cobra only adds its own help flag when there is none.
func addHelpFlag(cmd *cobra.Command) {
	cmd.Flags().Bool("help", false, "help for "+cmd.Name())
}

// bind defines the flags of a command. width is the default of --width.
func (f *flags) bind(cmd *cobra.Command, sortHelp string, width int) {
	fl := cmd.Flags()
	fl.StringVarP(&f.sort, "sort", "s", "name", sortHelp)
	fl.BoolVarP(&f.recursive, "recursive", "r", false, "also look into the subdirectories")
	fl.IntVarP(&f.depth, "depth", "d", 0,
		"levels of directories to look into, implies -r: 1 is the directory alone")
	fl.StringArrayVarP(&f.exclude, "exclude", "x", nil,
		"leave out the directories with this name, such as .git or 'build*', or at this path,\n"+
			"such as ./docs, with all they hold (can be repeated)")
	fl.BoolVarP(&f.empty, "empty", "e", false, "only the empty items")
	fl.IntVarP(&f.head, "head", "h", 0, "only the first N items")
	fl.IntVarP(&f.tail, "tail", "t", 0, "only the last N items")
	fl.StringVarP(&f.filter, "filter", "f", "", "only the items whose name matches this regular expression")
	fl.StringArrayVarP(&f.filters, "filters", "F", nil,
		"only the items matching this condition, such as 'size>1Mb && ext=txt' (can be repeated)")
	fl.IntVarP(&f.width, "width", "w", width,
		"width a name is shortened to with an ellipsis, 0 for no limit")
	fl.StringVarP(&f.output, "output", "o", string(explorer.FormatTable),
		"format of the result: table, json or csv")
	cmd.MarkFlagsMutuallyExclusive("head", "tail")
	addHelpFlag(cmd)
}

// bindNames defines -1, for the commands which list names. It is defined after
// bind, and excludes --width, as it never shortens a name.
func (f *flags) bindNames(cmd *cobra.Command) {
	cmd.Flags().BoolVarP(&f.names, "names", "1", false,
		"only the names, one per line, never shortened, without a table")
	cmd.MarkFlagsMutuallyExclusive("names", "width")
}

// options turns the flags and the argument of a command into options.
func (f *flags) options(cmd *cobra.Command, args []string) (*explorer.Options, error) {
	// 0 means "no limit" for the listing, so an explicit 0 is refused here.
	if cmd.Flags().Changed("head") && f.head < 1 {
		return nil, errors.New("--head must be at least 1")
	}
	if cmd.Flags().Changed("tail") && f.tail < 1 {
		return nil, errors.New("--tail must be at least 1")
	}
	if cmd.Flags().Changed("depth") && f.depth < 1 {
		return nil, errors.New("--depth must be at least 1")
	}
	if f.width < 0 {
		return nil, errors.New("--width cannot be negative")
	}

	format, err := explorer.ParseFormat(f.output)
	if err != nil {
		return nil, err
	}
	// JSON and CSV have their own layout, and never shorten a name.
	if format.ForPrograms() && (f.names || cmd.Flags().Changed("width")) {
		return nil, fmt.Errorf("--output %s cannot be used with -1 or --width", format)
	}

	opts := &explorer.Options{
		Root:      ".",
		Recursive: f.recursive || f.depth > 0,
		Depth:     f.depth,
		Exclude:   f.exclude,
		Empty:     f.empty,
		Head:      f.head,
		Tail:      f.tail,
		Name:      f.filter,
		Filters:   f.filters,
		Sort:      f.sort,
	}
	if len(args) > 0 {
		opts.Root = args[0]
	}

	return opts, nil
}

func (f *flags) renderOptions(opts *explorer.Options) explorer.RenderOptions {
	return explorer.RenderOptions{
		Root: opts.Root, Recursive: opts.Recursive, NameWidth: f.width, NamesOnly: f.names,
		Format: explorer.Format(f.output),
	}
}

func newListFilesCmd() *cobra.Command {
	var f flags

	cmd := &cobra.Command{
		Use:   "lf [flags] [directory]",
		Short: "List the files of a directory",
		Long: "List the files of a directory (the current one by default) as a table with\n" +
			"their name, category, size, creation and modification dates.\n\n" + filtersHelp,
		Example: `  fex lf
  fex lf -s "s,n,c" /mydir
  fex lf -r -s "cat,name" /mydir
  fex lf --depth 2 /mydir
  fex lf -r -x node_modules -x .git /mydir
  fex lf -r --sort size /mydir -h 100
  fex lf -r -F 'name~/.*test.*/' /mydir
  fex lf -r -F 'ext=txt && size>1Mb' /mydir
  fex lf -r -1 /mydir`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts, err := f.options(cmd, args)
			if err != nil {
				return err
			}

			list, listErr := explorer.ListFiles(opts)
			if listErr != nil && !errors.Is(listErr, files.ErrIncomplete) {
				return listErr
			}

			return show(cmd, len(list), "files", listErr, explorer.Format(f.output), func(w io.Writer) error {
				return explorer.RenderFiles(w, list, f.renderOptions(opts))
			})
		},
	}
	f.bind(cmd, "sort by columns separated by commas: "+strings.Join(explorer.FileColumns, ", ")+
		" (abbreviations such as s,n,c work; prefix a column with - for a descending order)", explorer.DefaultNameWidth)
	f.bindNames(cmd)

	return cmd
}

func newListDirsCmd() *cobra.Command {
	var f flags

	cmd := &cobra.Command{
		Use:   "ld [flags] [directory]",
		Short: "List the directories of a directory",
		Long: "List the directories of a directory (the current one by default) as a table\n" +
			"with their name, size, number of directories and number of files.\n\n" +
			"The size of a directory covers everything it holds, at any depth, while its\n" +
			"numbers of directories and files only count its direct content.\n\n" + filtersHelp,
		Example: `  fex ld
  fex ld /mydir
  fex ld -r /mydir
  fex ld -d 2 /mydir
  fex ld -r -x '.*' /mydir
  fex ld -r --empty /mydir
  fex ld -r -F 'size<1Mb' /mydir
  fex ld -r -F 'files<50' /mydir
  fex ld -r -1 /mydir`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts, err := f.options(cmd, args)
			if err != nil {
				return err
			}

			list, listErr := explorer.ListDirs(opts)
			if listErr != nil && !errors.Is(listErr, files.ErrIncomplete) {
				return listErr
			}

			return show(cmd, len(list), "directories", listErr, explorer.Format(f.output), func(w io.Writer) error {
				return explorer.RenderDirs(w, list, f.renderOptions(opts))
			})
		},
	}
	f.bind(cmd, "sort by columns separated by commas: "+strings.Join(explorer.DirColumns, ", ")+
		" (abbreviations such as s,n work; prefix a column with - for a descending order)", explorer.DefaultNameWidth)
	f.bindNames(cmd)

	return cmd
}

// show prints a listing: the result on the standard output, what is not part of
// it (nothing found, parts that could not be read) on the standard error, so
// that the output stays the result alone. With nothing found, there is no
// table, but JSON and CSV are still written, for the program which reads them.
func show(cmd *cobra.Command, count int, what string, listErr error, format explorer.Format,
	render func(io.Writer) error,
) error {
	if count == 0 {
		fmt.Fprintf(cmd.ErrOrStderr(), "no %s found\n", what)
	}
	if count > 0 || format.ForPrograms() {
		if err := render(cmd.OutOrStdout()); err != nil {
			return err
		}
	}

	if listErr != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "warning: %v\n", listErr)
	}

	return nil
}
