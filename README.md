# fex - File Explorer CLI

[![Go Version](https://img.shields.io/badge/Go-1.26%2B-blue)](https://go.dev/)

`fex` ("file explorer") is a command-line tool to explore files and directories. It lists the files
and the directories together (`ls`), the files (`lf`) or the directories (`ld`) of a tree as
tables, and lets you sort them, limit them and filter them with regular expressions or with
conditions on their columns (`size>10Mb && ext=log`). The same selection can then be renamed, for
example with new UUIDs (`rf`, `rd`).

```bash
$ fex lf -r -s -size -h 3
 name             category   size       created               modified
---------------- ---------- ---------- --------------------- ---------------------
 media/clip.mp4   Video      1.91 MiB   2026-12-15 09:27:18   2026-12-15 09:27:18
 big.bin          Unknown    2.93 KiB   2026-12-15 09:27:18   2026-12-15 09:27:18
 src/main.go      Code            9 B   2026-12-15 09:27:18   2026-12-15 09:27:18
```

## Table of contents

- [fex - File Explorer CLI](#fex---file-explorer-cli)
  - [Table of contents](#table-of-contents)
  - [Features](#features)
  - [Installation](#installation)
  - [Quick start](#quick-start)
  - [Commands and flags](#commands-and-flags)
  - [Output](#output)
    - [Files (`lf`)](#files-lf)
    - [Directories (`ld`)](#directories-ld)
    - [Files and directories (`ls`)](#files-and-directories-ls)
    - [Long names](#long-names)
  - [Sorting](#sorting)
  - [Limiting: head and tail](#limiting-head-and-tail)
  - [Filtering](#filtering)
    - [Name: `-f`](#name--f)
    - [Conditions: `-F`](#conditions--f)
      - [Fields](#fields)
      - [Operators](#operators)
      - [Values](#values)
      - [Combining conditions](#combining-conditions)
  - [Duplicates: dup](#duplicates-dup)
  - [Renaming: rf and rd](#renaming-rf-and-rd)
  - [Recipes](#recipes)
  - [Shell quoting](#shell-quoting)
  - [Exit status and streams](#exit-status-and-streams)
  - [Development](#development)
  - [Project layout](#project-layout)
  - [Dependencies](#dependencies)

## Features

- Six commands: `ls` lists the files and the directories together, `lf` and `ld` list the files and
  the directories apart, `dup` lists the duplicate files,
  `rf` and `rd` rename files and directories.
- Renaming with new UUIDs (`--uuid`) or with numbers in the order of a sort (`--seq`: `001.txt`,
  `002.txt`...), files keep their extension, never overwriting anything, with a dry run (`-n`) to
  check first.
- Recursive or not (`-r`), empty items only (`-e`).
- Directories left out by name or path (`-x node_modules`).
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
fex ls                                   # the directories, then the files of the current directory
fex lf                                   # the files of the current directory, sorted by name
fex ld                                   # its subdirectories
fex lf -r -s size /mydir -t 20           # the 20 biggest files below /mydir
fex lf -r -F 'ext=log && modified<now-30d' /var/log     # logs older than a month
fex ld -r -F 'size>1Gb' -s -size .       # the directories bigger than 1 GiB, the biggest first
fex rf --uuid -n -F 'ext=txt' /mydir     # which txt files would be renamed with a UUID?
```

## Commands and flags

```bash
fex ls [flags] [directory]     list the files and the directories
fex lf [flags] [directory]     list the files
fex ld [flags] [directory]     list the directories
fex dup [flags] [directory]    list the duplicate files
fex rf [flags] [directory]     rename the files
fex rd [flags] [directory]     rename the directories
fex help [command]             help
fex --version                  version
```

`directory` is the directory to explore, the current one by default. Only one can be given. The flags
can be written before or after it: `fex lf -r /mydir -h 100` and `fex lf /mydir -r -h 100` are the same.

| Flag                | Description                                                                  |
|---------------------|------------------------------------------------------------------------------|
| `-s`, `--sort`      | Sort by columns separated by commas, `name` by default. See [Sorting](#sorting). |
| `-r`, `--recursive` | Also look into the subdirectories.                                           |
| `-d`, `--depth N`   | Look into N levels of directories, implies `-r`. See [Depth](#depth--d).     |
| `-x`, `--exclude P` | Leave out the directories matching P. Can be repeated. See [Excluding](#excluding-directories--x). |
| `-e`, `--empty`     | Only the empty items: files of size 0, or directories holding nothing.       |
| `-h`, `--head N`    | Only the first N items, once filtered and sorted.                            |
| `-t`, `--tail N`    | Only the last N items, once filtered and sorted.                             |
| `-f`, `--filter`    | Only the items whose name matches this regular expression.                   |
| `-F`, `--filters`   | Only the items matching this condition. Can be repeated, see [Filtering](#filtering). |
| `-w`, `--width N`   | Width names are shortened to with an ellipsis. 32 by default (0 for `rf` and `rd`), 0 for no limit. |
| `-1`, `--names`     | `ls`, `lf`, `ld` and `dup`: only the names, one per line, never shortened.        |
| `-o`, `--output F`  | Format of the result: `table` (default), `json` or `csv`. See [JSON and CSV](#json-and-csv--o). |
| `--help`            | Help of the command.                                                         |

`rf` and `rd` take all these flags but `-1`, to choose what to rename, and these more. One of `--uuid` and
`--seq` is required, and they exclude each other:

| Flag                | Description                                                                  |
|---------------------|------------------------------------------------------------------------------|
| `--uuid`            | Name the items after new UUIDs. Files keep their extension, UUID names stay. |
| `--seq`             | Number the items in the order of the sort: `001.txt`, `002.txt`... Files keep their extension. |
| `--seq-start N`     | First number of `--seq`, 1 by default.                                       |
| `--seq-digits N`    | Least number of digits of `--seq`, 3 by default.                             |
| `-n`, `--dry-run`   | Show what would be renamed, and rename nothing.                              |

Notes:

- `-h` is `--head` in `ls`, `lf`, `ld`, `dup`, `rf` and `rd`, so their help is asked with `--help` only. On the bare command,
  `fex -h` shows the help.
- `--head` and `--tail` cannot be used together, and must be at least 1.
- All the filters apply together: an item is listed when it passes `--empty`, `-f` and every `-F`.
  The order of the steps is: filter, sort, then head or tail.
- Hidden files and directories are listed like the others.
- On Windows, a path such as `/mydir` is relative to the current drive. Use `C:\data` or `C:/data`
  for a given drive.

### Depth: -d

`-r` looks into the whole tree. `-d N` (or `--depth N`) stops after N levels, and implies `-r`:

- `-d 1` is the content of the directory alone, as without `-r`;
- `-d 2` adds the content of its subdirectories, and so on.

```bash
fex lf -d 2 /mydir                        # the files of mydir and of its subdirectories
fex ld -d 2 -s -size /mydir               # the biggest directories of the first two levels
fex dup -d 3 /mydir                       # the duplicates down to the third level
fex rf --seq -d 2 -n /mydir               # what would be renamed
```

It works with `ls`, `lf`, `ld`, `dup`, `rf` and `rd`. With `ls`, `ld` and `rd`, the size of a directory still
covers everything it holds, however deep, so the whole tree is read. With the other commands, what is
deeper than N is not read.

### Excluding directories: -x

`-x PATTERN` (or `--exclude`) leaves out directories, with all they hold. Repeat it to leave out
more:

```bash
fex lf -r -x node_modules -x .git .        # without any node_modules or .git directory
fex ld -r -x '.*' /mydir                   # without the hidden directories of Unix
fex dup -r -x ./backup /mydir              # without mydir/backup, other "backup" are kept
fex rf --seq -r -x 'old*' -n /mydir        # nothing is renamed in old, old-2024...
```

- A pattern **without a slash** is matched against the name of a directory, at any level.
- A pattern **with a slash** is matched against its path from the listed directory: `./backup` is
  only the `backup` at the top, `src/gen` only that one. An absolute path is refused. A final slash
  is ignored, so `node_modules/` is a name like `node_modules`.
- `*` stands for any characters, `?` for one, `[a-z]` for one of a set; none of them matches a
  slash. The case matters, on Windows too. Quote a pattern holding `*`, so that the shell leaves it
  alone.

It works with `ls`, `lf`, `ld`, `dup`, `rf` and `rd`. It only excludes directories: to leave out files,
use [`-F`](#conditions--f), such as `-F 'ext!=log'`. The directory you list is never excluded.

The excluded directories are not read. With `ld` and `rd`, they do not count either in the `size`
and `#dirs` of the directories which hold them. `-e` still means empty on the disk: a directory
holding only an excluded one is not listed as empty.

## Output

### Files (`lf`)

| Column     | Content                                                                                 |
|------------|-----------------------------------------------------------------------------------------|
| `name`     | Name of the file. With `-r`, its path relative to the directory, with `/`.              |
| `category` | Kind of file, found from its extension (`Document`, `Image`, `Video`, `Code`...).       |
| `size`     | Size, human readable and binary: `5 B`, `2.93 KiB`, `1.91 MiB`.                         |
| `created`  | Creation date, in the local time zone. `-` when the system does not give one.           |
| `modified` | Last modification date, in the local time zone.                                         |

```bash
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

```bash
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

The table has no date column, but directories also have a `created` and a `modified` date, which
can be used to sort (`-s created`) and to filter (`-F 'modified<now-30d'`). The creation date is the
real one on Windows. Elsewhere the system does not give it, and the modification date stands for it,
as for the files.

### Files and directories (`ls`)

`ls` lists both, with the columns of `lf`. The category of a directory is `Directory`, and its size is
the one of everything it holds, as in `ld`, so the whole tree is read even without `-r`.

```bash
$ fex ls
 name      category    size       created               modified
--------- ----------- ---------- --------------------- ---------------------
 docs      Directory        5 B   2026-12-15 09:27:18   2026-12-15 09:27:18
 media     Directory   1.91 MiB   2026-12-15 09:27:18   2026-12-15 09:27:18
 src       Directory       18 B   2026-12-15 09:27:18   2026-12-15 09:27:18
 a.txt     Document         5 B   2026-12-15 09:27:18   2026-12-15 09:27:18
 big.bin   Unknown     2.93 KiB   2026-12-15 09:27:18   2026-12-15 09:27:18
```

The directories come first, then the files. With `-r`, the order is the one of the paths, so a
directory is just before what it holds. `-s` changes it, see [Sorting](#sorting). To keep one kind
only, filter on the type:

```bash
fex ls -F 'type=dir' /mydir                # the directories, with their size
fex ls -r -F 'type=file && size>1Mb' .     # as lf -r, with the same filters
fex ls -r -x node_modules -x .git -1 .     # a list of paths, to give to another program
```

`-e` keeps the empty files and the empty directories. `-f` and `-F` apply to both: use `type` to tell
them apart, and see [Fields](#fields) for what each kind has.

### Long names

A name longer than 32 characters is shortened with an ellipsis in the middle, so that the start and
the end (the extension) stay visible: `a_very_long_fi...y_two_chars.txt`. Change the limit with
`-w`, or show the names whole with `-w 0`. Control characters in a name are shown as `?`.

### Names only: -1

As with `ls -1`, `-1` (or `--names`) writes the names alone, one per line, without a table or a
header. Names are never shortened, so `-1` cannot be used with `-w`. With `-r`, each name is the path
below the directory, with forward slashes.

```bash
fex lf -1 /mydir                          # the files
fex ld -r -1 /mydir                       # all the directories
fex lf -r -1 -s -size -h 10 /mydir        # the paths of the 10 biggest files
fex lf -r -1 -F 'ext=txt' /mydir > txt    # a list to give to another program
```

The flags which choose and sort the items work as without it. With `dup`, an empty line separates the
groups. Messages such as `no files found` are on the standard error, so they never mix with the names.

### JSON and CSV: -o

`-o json` or `-o csv` (or `--output`) writes the result for another program. It works with `ls`, `lf`,
`ld`, `dup`, `rf` and `rd`.

```bash
fex lf -r -o json /mydir > files.json
fex dup -r -o csv /mydir > duplicates.csv
fex rf --seq -o csv /mydir > renames.csv     # keeps the old names
```

```
$ fex ld -o json mydir
[
  {
    "name": "sub",
    "path": "sub",
    "size": 5,
    "dirs": 0,
    "files": 1
  }
]
$ fex ld -o csv mydir
name,path,size,dirs,files
sub,sub,5,0,1
```

| Command    | Fields                                                               |
|------------|----------------------------------------------------------------------|
| `ls`       | `name`, `path`, `type` (`dir` or `file`), `category`, `size`, `created`, `modified` |
| `lf`       | `name`, `path`, `category`, `size`, `created`, `modified`            |
| `ld`       | `name`, `path`, `size`, `dirs`, `files`                              |
| `dup`      | `group`, `name`, `path`, `category`, `size`, `created`, `modified`   |
| `rf`, `rd` | `from`, `to`, `result` (`renamed`, `planned` or `failed`), `error`   |

- JSON is an array of objects, CSV has a header line.
- Names are whole, sizes are in bytes, dates are in RFC 3339 (`2026-12-20T11:18:00+01:00`).
- `path` and `from` are relative to the directory, with forward slashes. `to` is the new name alone.
- With nothing found, the result is `[]`, or the header alone. The message stays on the standard error.
- `-o json` and `-o csv` cannot be used with `-1` or `-w`.
- In CSV, names are written as they are: a spreadsheet may read a name starting with `=` as a formula.

## Sorting

`--sort` (`-s`) takes columns separated by commas. The first column is the main key, the next ones
break the ties.

- Columns of `lf`: `name`, `category`, `size`, `created`, `modified`.
- Columns of `ls`: `name`, `type`, `category`, `size`, `created`, `modified`. `type` is `dir` or
  `file`, so `type` puts the directories first and `-type` the files first. That is the default,
  followed by `name`. With `-r`, the default is the path alone, so that a directory is followed by
  what it holds.
- Columns of `ld` and `rd`: `name`, `size`, `dirs`, `files`, `created`, `modified` (`#dirs` and
  `#files` also work). The dates are not shown by `ld`, but they can be sorted on.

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
| `name`                                 | ls, lf, ld | text  | Name, without the directories.                       |
| `path`                                 | ls, lf, ld | text  | Path relative to the directory, with `/`.            |
| `ext`                                  | ls, lf   | text    | Extension, without case and without the dot. A directory has none. |
| `category`                             | ls, lf   | text    | Category, without case (`image`, `video`, `code`..., `directory`). |
| `type`                                 | ls       | text    | `file` or `dir` (`directory` also works).            |
| `size`                                 | ls, lf, ld | size  | Size in bytes. For a directory, everything it holds. |
| `created`                              | ls, lf, ld | date  | Creation date.                                       |
| `modified` (or `updated`)              | ls, lf, ld | date  | Modification date.                                   |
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

```bash
$ fex lf -F 'size<abc'
Error: invalid filter "size<abc": invalid size "abc" (examples: 512, 10k, 1.5Mb, 2GiB) (at position 6)
```

## Duplicates: dup

`dup` lists the files which have the same content, whatever their names.

```bash
fex dup /mydir                             # among the files of mydir
fex dup -r /mydir                          # among all the files below mydir
fex dup -r -F 'ext=jpg' /mydir             # among the jpg files only
fex dup -r -F 'size>1Mb' -h 10 /mydir      # the 10 groups of the biggest duplicates
```

The files of a group are identical. The groups are numbered, the biggest files first:

```bash
$ fex dup -r mydir
 group   name                category   size       created               modified
------- ------------------- ---------- ---------- --------------------- ---------------------
     1   big1.bin            Unknown    4.88 KiB   2026-12-19 10:59:19   2026-12-19 10:59:19
     1   sub/deep/big2.bin   Unknown    4.88 KiB   2026-12-19 10:59:19   2026-12-19 10:59:19
     2   a.txt               Document       11 B   2026-12-19 10:59:19   2026-12-19 10:59:19
     2   a_copy.txt          Document       11 B   2026-12-19 10:59:19   2026-12-19 10:59:19
     2   sub/a_again.txt     Document       11 B   2026-12-19 10:59:19   2026-12-19 10:59:19
```

`dup` only reads: it never removes anything. It takes the flags of `lf`, with these differences:

- **Without `-r`**, only the files of the directory itself are compared. With `-r`, all the files of
  the tree are compared together, so copies in different directories are found.
- **`-f` and `-F`** choose the files to compare: a copy which does not pass them is not reported.
- **Empty files** are all identical, so they are left out. `-e` compares them only.
- **`-s`** orders the files of each group, then the groups by their first file. The default is
  `-size,name`.
- **`-h` and `-t`** keep the first or last N groups, always whole.
- **Names are not shortened**, as paths are what tells duplicates apart, unless you give `-w`.

Files are compared by size, then by SHA-256 hash, so only the files sharing their size are read.
Symbolic links are ignored. Hard links to a same file are reported, although removing one of them
frees no space. A file which cannot be read is skipped, with a warning.

## Renaming: rf and rd

`rf` renames files, `rd` renames directories. They choose the items like `lf` and `ld` do, with the
same flags (`-r`, `-e`, `-s`, `-h`, `-t`, `-f`, `-F`), then rename each of them in its own
directory. One more flag tells how to name them, and one is required:

| Flag       | Names                                                                                |
|------------|--------------------------------------------------------------------------------------|
| `--uuid`   | A new random UUID (version 4) for each item: `3f2b8c1e-5d4a-4e7b-9c1a-0b6d2e8f7a41`. |
| `--seq`    | The numbers 1 to N, in the order of the sort: `001.txt`, `002.txt`, ..., `092.txt`.   |

With `--uuid`, an item whose name, without the extension for a file, is already a UUID keeps it, so
running the command again only renames what is new. It is left out of the table. A UUID is 32
hexadecimal digits written `8-4-4-4-12`, in any case; a longer name holding one, such as
`copy of <uuid>.txt`, is renamed. `-h` and `-t` choose the items before the UUID names are left
out, so fewer than N can be renamed.

`--uuid` and `--seq` cannot be used together. For `--seq`:

- `--seq-start N` is the first number, 1 by default.
- `--seq-digits N` is the least number of digits, 3 by default (`001`). Numbers get more digits when
  the last one needs them, all with the same width: 1200 items are `0001` to `1200`.

A file keeps its extension, that is what follows the last dot, with its case: `Photo.JPG` becomes
`<uuid>.JPG` or `001.JPG`, and `archive.tar.gz` becomes `001.gz`. A directory has none.

```bash
fex rf --uuid --sort "created" -F 'ext=txt' /mydir        # the txt files of mydir, with UUIDs
fex rf --uuid --sort "created" -F 'ext=txt' -r /mydir     # the same, below mydir too
fex rd --uuid --sort "created" -r /mydir                  # all the directories below mydir
fex rf --seq --sort "created" -F 'ext=txt' /mydir         # 001.txt, 002.txt... oldest first
fex rf --seq --seq-start 10 --seq-digits 4 -r /mydir      # 0010.txt, 0011.jpg...
fex rd --seq -s name /mydir                               # 001, 002... for the directories
fex rf --seq -n -r /mydir                                 # only look at what would happen
```

The result is a table of what was done, which is also the only trace of the old names:

```bash
$ fex rf --seq -s -size -F 'ext=txt' mydir
 from        to        result
----------- --------- ---------
 big.txt     001.txt   renamed
 a.txt       002.txt   renamed
 zero.txt    003.txt   renamed
```

**Renaming cannot be undone.** A UUID or a number does not tell what the item was. Check the
selection first with `-n` (`--dry-run`), which prints the same table with `planned` instead of
`renamed`, and keep the table of a real run (`fex rf ... > renames.txt`) if you may want the old
names back. Unlike the listings, the old names are not shortened in this table, unless you give
`-w`. The new names never are.

How it works:

- **What is selected** is exactly what `lf` or `ld` would show with the same flags, so run that
  first to see it. `-h` and `-t` apply after the sort.
- **The sort gives the numbers.** With `--seq`, the first item of the sort is number 1. With `-r`,
  there is one sequence for the whole selection, and each file stays in its own directory. When the
  sort is on the name, `-r` orders by path, as the table shows it. The number of an item counts
  those that already have their name too, so a run that changes nothing for some of them is fine.
- **The directory you give is never renamed**, only what is below it.
- **Only the last part of a path changes.** An item stays in its directory. With `rd -r` a directory
  is renamed with what it holds: its files are still in it, under its new name.
- **Nothing is ever overwritten.**
  - With `--uuid`, a name that is taken is not used: another UUID is drawn.
  - With `--seq`, a name taken by a file that is **not** renamed stops the whole command, before
    anything is renamed, and tells which names are in the way (`001.txt already exists and is not
    renamed`). Use `--seq-start`, a wider `--seq-digits`, or another selection.
  - With `--seq`, a name taken by another item **of the selection** is fine. Running it again, or
    with another sort (`-s -name`), renumbers the items: they are renamed together, going through
    temporary names where needed. Running the same command again changes nothing.
- **A failure does not stop the others** (a file in use, no permission...). It shows as `failed` in
  the table, with its cause on the standard error, and the exit status is `1`. An item that had to
  go through a temporary name gets its name back if it cannot be renamed.
- Without `--uuid` or `--seq`, the command asks for one:
  `at least one of the flags in the group [uuid seq] is required`.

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
fex lf -r -x vendor -x node_modules -F 'ext=go' .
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

- Only the result is written on the **standard output**, so it can be piped.
- Messages go to the **standard error**: `no files found` (or `no directories found`, `no entries found`, `no duplicates found`) when nothing
  matches, and `warning: ...` when parts of the tree could not be read (permissions...). The rest is
  still listed. With `-n`, `rf` and `rd` also say `dry run: nothing was renamed`.
- Exit status `0` when the command ran, even if nothing matched or some parts were skipped. Exit
  status `1` on an error: bad flag, bad sort column, bad condition, unknown directory, a path that is
  a file... and for `rf` and `rd`, when some items could not be renamed (the others are renamed).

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
cli_ls.go                   cobra command ls
cli_dup.go                  cobra command dup
cli_rename.go               cobra commands rf and rd
cli_test.go                 tests of the commands
internal/
  explorer/
    options.go              what the user asks: options, filters, head and tail
    sort.go                 sort specification and sorting
    duplicates.go           FindDuplicates: group the files by content
    list.go                 ListFiles and ListDirs, fields available to the conditions
    entries.go              ListEntries: files and directories together
    walk.go                 files of a directory, or of its tree down to a depth
    exclude.go              patterns of -x, and the walk of the directories without them
    dates.go                dates of the directories, which the files module does not give
    created_windows.go      creation date (the real one on Windows)
    created_other.go        creation date elsewhere
    rename.go               RenameFiles and RenameDirs: choose the names (UUIDs, sequence), then rename
    render.go               tables
    output.go               JSON and CSV
  expr/
    expr.go                 parser of the conditions: ||, &&, !, parentheses
    value.go                values: regex, sizes, dates, durations
Makefile                    build, test, lint
.golangci.yml               lint configuration
```

How a command runs: the flags become `explorer.Options`. `ListFiles` / `ListDirs` compile the
conditions (`expr`), ask the `files` module for the files or directories with the combined filter,
sort the result, keep the head or the tail, and `RenderFiles` / `RenderDirs` print the table.
`RenameFiles` / `RenameDirs` start from the same list: they choose a new name for each item, checking that it is free,
rename them, and `RenderRenames` prints what happened.

The `files` module gives for a directory the size of its own files only. `fex` adds up the
subdirectories itself so that `size` covers the whole content.

## Dependencies

- [github.com/alex-cos/files](https://github.com/alex-cos/files): listing, walking, categories, sizes.
- [github.com/spf13/cobra](https://github.com/spf13/cobra): commands and flags.
- [github.com/alexeyco/simpletable](https://github.com/alexeyco/simpletable): tables.
- [github.com/jftuga/ellipsis](https://github.com/jftuga/ellipsis): shortening of long names.
- [github.com/google/uuid](https://github.com/google/uuid): the UUIDs of `--uuid`.
- [github.com/stretchr/testify](https://github.com/stretchr/testify): tests.
