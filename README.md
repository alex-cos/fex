# fex - File Explorer CLI

[![Go Version](https://img.shields.io/badge/Go-1.26%2B-blue)](https://go.dev/)

`fex` ("file explorer") is a command-line tool to explore files and directories. It lists the files
(`lf`) or the directories (`ld`) of a tree as tables, and lets you sort them, limit them and filter
them with regular expressions or with conditions on their columns (`size>10Mb && ext=log`).

```
$ fex lf -r -s -size -h 3
 name             category   size       created               modified
---------------- ---------- ---------- --------------------- ---------------------
 media/clip.mp4   Video      1.91 MiB   2026-12-15 09:27:18   2026-12-15 09:27:18
 big.bin          Unknown    2.93 KiB   2026-12-15 09:27:18   2026-12-15 09:27:18
 src/main.go      Code            9 B   2026-12-15 09:27:18   2026-12-15 09:27:18
```

## Table of contents

- [Features](#features)
- [Installation](#installation)
- [Quick start](#quick-start)
- [Commands and flags](#commands-and-flags)
- [Output](#output)
- [Sorting](#sorting)
- [Limiting: head and tail](#limiting-head-and-tail)
- [Filtering](#filtering)
- [Recipes](#recipes)
- [Shell quoting](#shell-quoting)
- [Exit status and streams](#exit-status-and-streams)
- [Development](#development)
- [Project layout](#project-layout)
- [Dependencies](#dependencies)

## Features

- Two commands: `lf` for the files, `ld` for the directories.
- Recursive or not (`-r`), empty items only (`-e`).
- Multi-column sort, with abbreviations and ascending or descending order.
- First or last N items, once sorted (`--head`, `--tail`).
- Name filter with a regular expression (`-f`).
- Filter with conditions on the columns (`-F`): comparisons, regular expressions, sizes with units
  (`1.5Mb`), dates (`2024-01-31`, `now-7d`), combined with `&&`, `||`, `!` and parentheses.
- Tables on the standard output, long names shortened with an ellipsis.
- Reads what it can: an unreadable directory is reported as a warning, the rest is listed.
- Works on Windows, Linux and macOS.

## Installation

Requires Go 1.26.11 or higher.

From the sources:

```bash
git clone <url of this repository> fex
cd fex
make build            # builds bin/fex (bin/fex.exe on Windows)
```

Or without `make`:

```bash
go build -o bin/fex .      # a binary in bin/
go install .               # or install it in $GOPATH/bin
```

Put the binary in a directory of your `PATH` to use it from anywhere. Check it works:

```bash
fex --version
fex --help
```

The version and the build date shown by `--version` are set at build time by the `Makefile`
(`-X main.version=... -X main.buildDate=...`). A plain `go build` shows `dev`.

## Quick start

```bash
fex lf                                   # the files of the current directory, sorted by name
fex ld                                   # its subdirectories
fex lf -r -s size /mydir -t 20           # the 20 biggest files below /mydir
fex lf -r -F 'ext=log && modified<now-30d' /var/log     # logs older than a month
fex ld -r -F 'size>1Gb' -s -size .       # the directories bigger than 1 GiB, the biggest first
```

## Commands and flags

```
fex lf [flags] [directory]     list the files
fex ld [flags] [directory]     list the directories
fex help [command]             help
fex --version                  version
```

`directory` is the directory to explore, the current one by default. Only one can be given. The flags
can be written before or after it: `fex lf -r /mydir -h 100` and `fex lf /mydir -r -h 100` are the same.

| Flag                | Description                                                                  |
|---------------------|------------------------------------------------------------------------------|
| `-s`, `--sort`      | Sort by columns separated by commas, `name` by default. See [Sorting](#sorting). |
| `-r`, `--recursive` | Also look into the subdirectories.                                           |
| `-e`, `--empty`     | Only the empty items: files of size 0, or directories holding nothing.       |
| `-h`, `--head N`    | Only the first N items, once filtered and sorted.                            |
| `-t`, `--tail N`    | Only the last N items, once filtered and sorted.                             |
| `-f`, `--filter`    | Only the items whose name matches this regular expression.                   |
| `-F`, `--filters`   | Only the items matching this condition. Can be repeated, see [Filtering](#filtering). |
| `-w`, `--width N`   | Width names are shortened to with an ellipsis. 32 by default, 0 for no limit. |
| `--help`            | Help of the command.                                                         |

Notes:

- `-h` is `--head` in `lf` and `ld`, so their help is asked with `--help` only. On the bare command,
  `fex -h` shows the help.
- `--head` and `--tail` cannot be used together, and must be at least 1.
- All the filters apply together: an item is listed when it passes `--empty`, `-f` and every `-F`.
  The order of the steps is: filter, sort, then head or tail.
- Hidden files and directories are listed like the others.
- On Windows, a path such as `/mydir` is relative to the current drive. Use `C:\data` or `C:/data`
  for a given drive.

## Output

### Files (`lf`)

| Column     | Content                                                                                 |
|------------|-----------------------------------------------------------------------------------------|
| `name`     | Name of the file. With `-r`, its path relative to the directory, with `/`.              |
| `category` | Kind of file, found from its extension (`Document`, `Image`, `Video`, `Code`...).       |
| `size`     | Size, human readable and binary: `5 B`, `2.93 KiB`, `1.91 MiB`.                         |
| `created`  | Creation date, in the local time zone. `-` when the system does not give one.           |
| `modified` | Last modification date, in the local time zone.                                         |

```
$ fex lf
 name                               category   size       created               modified
---------------------------------- ---------- ---------- --------------------- ---------------------
 a.txt                              Document        5 B   2026-12-15 09:27:18   2026-12-15 09:27:18
 a_very_long_fi...y_two_chars.txt   Document        1 B   2026-12-15 09:27:18   2026-12-15 09:27:18
 big.bin                            Unknown    2.93 KiB   2026-12-15 09:27:18   2026-12-15 09:27:18
 zero.txt                           Document        0 B   2026-12-15 09:27:18   2026-12-15 09:27:18
```

### Directories (`ld`)

| Column   | Content                                                                          |
|----------|----------------------------------------------------------------------------------|
| `name`   | Name of the directory. With `-r`, its path relative to the directory, with `/`.  |
| `size`   | Size of everything it holds, at any depth, as `du` reports it.                   |
| `#dirs`  | Number of directories it directly holds.                                         |
| `#files` | Number of files it directly holds.                                               |

```
$ fex ld -r
 name        size       #dirs   #files
----------- ---------- ------- --------
 docs             5 B       1        1
 docs/deep        4 B       0        1
 media       1.91 MiB       0        1
 src             18 B       0        2
```

The directory you ask for is not listed itself, only what is below it. Without `-r`, only its direct
subdirectories are listed, but their size still covers everything they hold.

### Long names

A name longer than 32 characters is shortened with an ellipsis in the middle, so that the start and
the end (the extension) stay visible: `a_very_long_fi...y_two_chars.txt`. Change the limit with
`-w`, or show the names whole with `-w 0`. Control characters in a name are shown as `?`.

## Sorting

`--sort` (`-s`) takes columns separated by commas. The first column is the main key, the next ones
break the ties.

- Columns of `lf`: `name`, `category`, `size`, `created`, `modified`.
- Columns of `ld`: `name`, `size`, `dirs`, `files` (`#dirs` and `#files` also work).

Rules:

- **Abbreviations.** A column can be shortened to its first letters. The first column of the list
  above that starts with them is taken, so `s,n,c` is `size,name,category`, and `cat` is `category`.
  As `c` is `category`, write `cr` for `created`. `m` is `modified`.
- **Direction.** Ascending by default. Start a column with `-`, or end it with `:desc`, for a
  descending order: `-size`, `size:desc`. `:asc` and `+` also exist.
- **Names** are compared without case (`a.txt` before `B.txt`). With `-r` the name is the path shown
  in the table, so the result reads like a tree.
- Items that stay equal are ordered by name, then path, so the output is always the same.

```bash
fex lf -s "s,n,c" /mydir             # by size, then name, then category
fex lf -r -s "cat,name" /mydir       # grouped by category
fex lf -s -modified .                # the most recently modified first
fex ld -r -s "-size,name" .          # the biggest directories first
```

A descending sort with a bare `-` column works as an option value: `-s -size`, `--sort=-size`.

## Limiting: head and tail

Once the items are filtered and sorted, `--head N` keeps the first N and `--tail N` the last N, in
the order of the sort.

```bash
fex lf -r -s size /mydir -h 100       # the 100 smallest files
fex lf -r -s size /mydir -t 100       # the 100 biggest ones, the biggest last
fex lf -r -s -size /mydir -h 100      # the 100 biggest ones, the biggest first
```

## Filtering

### Name: `-f`

`-f` keeps the items whose name matches a regular expression ([Go syntax](https://pkg.go.dev/regexp/syntax)).
It is not anchored, and case sensitive: use `(?i)` for no case.

```bash
fex lf -r -f 'test'           # names containing test
fex lf -r -f '(?i)\.jpe?g$'   # jpg and jpeg, whatever the case
fex ld -r -f '^node_modules$'
```

Only the name is tested, not the directories above it. To test the whole path, use `-F 'path~/.../'`.

### Conditions: `-F`

`-F` keeps the items for which a condition holds. A condition is `field operator value`:

```bash
fex lf -r -F 'size>10Mb'
fex lf -r -F 'name~/.*test.*/'
fex ld -r -F 'files<50'
```

#### Fields

| Field                                  | Command  | Type    | Meaning                                              |
|----------------------------------------|----------|---------|------------------------------------------------------|
| `name`                                 | lf, ld   | text    | Name, without the directories.                       |
| `path`                                 | lf, ld   | text    | Path relative to the directory, with `/`.            |
| `ext`                                  | lf       | text    | Extension, without case and without the dot.         |
| `category`                             | lf       | text    | Category, without case (`image`, `video`, `code`...).|
| `size`                                 | lf, ld   | size    | Size in bytes. For a directory, everything it holds. |
| `created`                              | lf       | date    | Creation date.                                       |
| `modified` (or `updated`)              | lf       | date    | Modification date.                                   |
| `dirs` (or `#dirs`)                    | ld       | integer | Number of directories it directly holds.             |
| `files` (or `#files`)                  | ld       | integer | Number of files it directly holds.                   |

Field names are not case sensitive. An unknown field is an error that lists the available ones.

#### Operators

| Operator        | Meaning                                    | Applies to                 |
|-----------------|--------------------------------------------|----------------------------|
| `=` or `==`     | equal                                      | everything                 |
| `!=`            | different                                  | everything                 |
| `<` `<=` `>` `>=` | lower, greater                           | size, integer, date        |
| `~`             | matches a regular expression               | text                       |
| `!~`            | does not match a regular expression        | text                       |

For text, `=` compares the whole value: `name=Makefile` is the file named exactly `Makefile`. `ext` and
`category` ignore the case, and `ext=txt` and `ext=.TXT` are the same.

#### Values

- **Regular expression**: `/regex/`, optionally followed by `i` for no case: `name~/^readme/i`.
  Escape a `/` inside with `\/`. `name~foo` (without slashes) is also a regular expression.
- **Text**: bare (`ext=txt`), or quoted when it holds spaces or special characters:
  `name='my file.txt'`, `name="it's"`.
- **Size**: a number with an optional unit, `b`, `k`, `m`, `g`, `t` or `p`, optionally followed by `b`
  or `ib`, in any case. The units are binary, as in the output: `1k` is 1024 bytes, and `1m`, `1Mb`,
  `1MB` and `1MiB` are the same size. Decimals are fine: `1.5Mb`.
- **Integer**: `50`.
- **Date**:
  - absolute: `2024-01-31`, `"2024-01-31 15:04"`, `"2024-01-31 15:04:05"` (or with `T` instead of the
    space), or RFC 3339 (`2024-01-31T15:04:05+01:00`). Without a zone, the local one is used;
  - relative: `now` or `today` (today at midnight), optionally followed by `+` or `-` and a duration
    made of numbers with the units `s`, `m` (minutes), `h`, `d`, `w`, as in `now-7d`, `now-90m`,
    `today-1w2d`, `now+12h`. Days are calendar days.

A date is compared with the precision it is written with. `modified=2024-01-31` is any time on that
day, `modified>2024-01-31` starts at the next day, `modified>="2024-01-31 12:00"` compares the minutes.
Relative dates are exact: `modified>now-7d` is "in the last 7 days".

#### Combining conditions

| Syntax              | Meaning |
|---------------------|---------|
| `a && b`, `a and b` | both    |
| `a \|\| b`, `a or b`| one of  |
| `!a`, `not a`       | not     |
| `( ... )`           | group   |

`&&` binds tighter than `||`. `!` binds tighter than both. Repeating `-F` is an `and`:
`-F 'ext=txt' -F 'size>0'` is `-F 'ext=txt && size>0'`.

```bash
fex lf -r -F 'ext=txt'
fex lf -r -F 'size>1Mb && (ext=log || ext=txt)'
fex lf -r -F 'category=image && !(name~/thumb/i)'
fex lf -r -F 'modified>=today' -F 'size>0'
fex ld -r -F '#files=0 && #dirs=0'
```

Errors point at the problem:

```
$ fex lf -F 'size<abc'
Error: invalid filter "size<abc": invalid size "abc" (examples: 512, 10k, 1.5Mb, 2GiB) (at position 6)
```

## Recipes

```bash
# Files containing "test" in their name, everywhere below mydir
fex lf -r -F 'name~/.*test.*/' mydir

# Files with the txt extension
fex lf -r -F 'ext=txt' mydir

# The 10 biggest files
fex lf -r -s -size -h 10 mydir

# The 10 oldest files
fex lf -r -s modified -h 10 mydir

# Files modified in the last 24 hours
fex lf -r -F 'modified>now-1d' mydir

# Files created on a given day
fex lf -r -F 'created=2024-01-31' mydir

# Empty files, and empty directories
fex lf -r -e mydir
fex ld -r -e mydir

# Pictures and videos bigger than 100 MiB
fex lf -r -F '(category=image || category=video) && size>100Mb' mydir

# Directories under 1 MiB, or with fewer than 50 files
fex ld -r -F 'size<1Mb' mydir
fex ld -r -F 'files<50' mydir

# Where does the space go: the 20 biggest directories
fex ld -r -s -size -h 20 mydir

# Source files outside of vendor and node_modules
fex lf -r -F 'ext=go && !(path~/^(vendor|node_modules)\//)' .
```

## Shell quoting

Conditions use characters that shells read: `<`, `>`, `&`, `|`, `(`, `)`, spaces. Quote the whole
condition.

| Shell                   | Write                             | Quote with                  |
|-------------------------|-----------------------------------|-----------------------------|
| bash, zsh, Git Bash     | `fex lf -F 'size<1Mb && ext=txt'` | single quotes               |
| PowerShell              | `fex lf -F 'size<1Mb && ext=txt'` | single quotes               |
| cmd.exe                 | `fex lf -F "size<1Mb && ext=txt"` | double quotes, no single    |

A quoted value inside a condition then uses the other kind of quote:
`fex lf -F "name='my file.txt'"`, or a `/regex/` that has no quotes at all.

In Git Bash, an argument starting with `/` such as `/mydir` can be turned into a Windows path by the
shell before `fex` sees it. Use `//mydir`, or a relative path, or set `MSYS_NO_PATHCONV=1`.

## Exit status and streams

- Only the table is written on the **standard output**, so it can be piped.
- Messages go to the **standard error**: `no files found` (or `no directories found`) when nothing
  matches, and `warning: ...` when parts of the tree could not be read (permissions...). The rest is
  still listed.
- Exit status `0` when the command ran, even if nothing matched or some parts were skipped. Exit
  status `1` on an error: bad flag, bad sort column, bad condition, unknown directory, a path that is
  a file...

## Development

Requirements: Go 1.26.11, `make`.

```bash
make build           # bin/fex
make test            # go test ./...
make test-short      # go test -short ./...
make test-cover      # coverage report in ./tmp
make lint            # golangci-lint with .golangci.yml
make critic          # gocritic
make deadcode        # unused code
make install-tools   # installs the development tools
make clean
```

Without `make`:

```bash
go test ./...
go vet ./...
```

The tests cover the commands as a user runs them (`cli_test.go`), the listing, the sort and the
tables (`internal/explorer`), and the language of the conditions (`internal/expr`). They build their
own trees in temporary directories and do not touch your files.

`golangci-lint` must be built with a Go version at least as recent as the one of `go.mod`. If it
refuses to start, rebuild it with `go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest`.

## Project layout

```
main.go                     entry point, version set at build time
cli.go                      cobra commands: root, lf, ld, flags
cli_test.go                 tests of the commands
internal/
  explorer/
    options.go              what the user asks: options, filters, head and tail
    sort.go                 sort specification and sorting
    list.go                 ListFiles and ListDirs, fields available to the conditions
    render.go               tables
  expr/
    expr.go                 parser of the conditions: ||, &&, !, parentheses
    value.go                values: regex, sizes, dates, durations
Makefile                    build, test, lint
.golangci.yml               lint configuration
```

How a command runs: the flags become `explorer.Options`. `ListFiles` / `ListDirs` compile the
conditions (`expr`), ask the `files` module for the files or directories with the combined filter,
sort the result, keep the head or the tail, and `RenderFiles` / `RenderDirs` print the table.

The `files` module gives for a directory the size of its own files only. `fex` adds up the
subdirectories itself so that `size` covers the whole content.
