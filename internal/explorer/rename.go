package explorer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/alex-cos/files"
	"github.com/google/uuid"
)

const (
	// maxAttempts is how many random names are tried for an item before giving
	// up, when they are all taken.
	maxAttempts = 10
	// maxProblems is how many conflicts are told in an error.
	maxProblems = 10
)

// Naming tells how the items are named.
type Naming struct {
	// Name returns the new name of the item at position pos, among total, in
	// the selection, which is sorted. name is its current name. The name has no
	// directory: an item stays where it is.
	Name func(pos, total int, name string, dir bool) string
	// Random is true when the names do not depend on the position, so that
	// when one is taken another can be drawn. Otherwise a name that is taken by
	// something that is not renamed is an error.
	Random bool
	// Keep, if set, tells that an item already has a name of this naming, and
	// is left as it is. It is only read when Random is true.
	Keep func(name string, dir bool) bool
}

// UUIDName names an item with a new random UUID. A file keeps its extension.
func UUIDName(name string, dir bool) string {
	id := uuid.NewString()
	if dir {
		return id
	}

	return id + filepath.Ext(name)
}

// hasUUIDName tells whether the name of an item, without its extension for a
// file, is a UUID in its usual form: 8-4-4-4-12 hexadecimal digits.
func hasUUIDName(name string, dir bool) bool {
	if !dir {
		name = strings.TrimSuffix(name, filepath.Ext(name))
	}
	// Parse also reads other forms, all of another length.
	_, err := uuid.Parse(name)

	return err == nil && len(name) == len(uuid.Nil.String())
}

// UUIDNaming names the items with new random UUIDs, see UUIDName. Those which
// are already named after a UUID keep their name.
func UUIDNaming() Naming {
	return Naming{
		Random: true,
		Keep:   hasUUIDName,
		Name:   func(_, _ int, name string, dir bool) string { return UUIDName(name, dir) },
	}
}

// SequenceNaming names the items with their position, counted from start:
// 001.txt, 002.txt... A file keeps its extension. Numbers are written with
// at least digits digits, more if the last one needs them.
func SequenceNaming(start, digits int) Naming {
	return Naming{
		Name: func(pos, total int, name string, dir bool) string {
			width := max(digits, len(strconv.Itoa(start+total-1)))
			number := fmt.Sprintf("%0*d", width, start+pos)
			if dir {
				return number
			}

			return number + filepath.Ext(name)
		},
	}
}

// Rename is one item renamed, or to rename. The new name is in the directory
// of the old one. Both paths are the ones before anything is renamed: when
// directories are renamed too, the item is no longer where From says.
type Rename struct {
	// From and To are the old and the new paths.
	From, To string
	// Done is true once the item is renamed. It stays false for a dry run.
	Done bool
	// Err is why the item could not be renamed.
	Err error
}

// target is an item to rename.
type target struct {
	path string
	name string
	dir  bool
}

// RenameFiles renames the files selected by the options, as ListFiles finds
// them. With dryRun, nothing is renamed: the result tells what would be.
// Files whose name would not change are left out of the result.
//
// A failure on one item does not stop the others, it is in the Err of its
// Rename. The error returned is the one of the listing, which can wrap
// files.ErrIncomplete along with results, or what prevented any renaming,
// such as a new name that is taken: then nothing is renamed.
func RenameFiles(opts *Options, naming Naming, dryRun bool) ([]Rename, error) {
	list, listErr := ListFiles(opts)
	if listErr != nil && !errors.Is(listErr, files.ErrIncomplete) {
		return nil, listErr
	}

	targets := make([]target, 0, len(list))
	for _, f := range list {
		targets = append(targets, target{path: f.Path, name: f.Name})
	}

	renames, err := renameAll(targets, naming, dryRun)
	if err != nil {
		return nil, err
	}

	return renames, listErr
}

// RenameDirs renames the directories selected by the options, as ListDirs
// finds them. See RenameFiles.
func RenameDirs(opts *Options, naming Naming, dryRun bool) ([]Rename, error) {
	list, listErr := ListDirs(opts)
	if listErr != nil && !errors.Is(listErr, files.ErrIncomplete) {
		return nil, listErr
	}

	targets := make([]target, 0, len(list))
	for _, d := range list {
		targets = append(targets, target{path: d.Path, name: d.Name, dir: true})
	}

	renames, err := renameAll(targets, naming, dryRun)
	if err != nil {
		return nil, err
	}

	return renames, listErr
}

// renameAll chooses the new names of all the targets, which must be free,
// then renames them. The renames are returned in the order of the targets.
func renameAll(targets []target, naming Naming, dryRun bool) ([]Rename, error) {
	renames, err := plan(targets, naming)
	if err != nil {
		return nil, err
	}
	if !dryRun {
		apply(renames)
	}

	return renames, nil
}

// plan chooses the new name of each target. Nothing is renamed, and nothing is
// returned for a target whose name stays the same.
func plan(targets []target, naming Naming) ([]Rename, error) {
	if naming.Random {
		return planRandom(targets, naming)
	}

	return planFixed(targets, naming)
}

// checkName tells whether name can be the name of an item: it has no
// directory in it.
func checkName(name, path string) error {
	if name == "" || name != filepath.Base(name) {
		return fmt.Errorf("invalid new name %q for %s", name, path)
	}

	return nil
}

// planRandom draws the names, which are not taken by a file on the disk, nor
// by another target.
func planRandom(targets []target, naming Naming) ([]Rename, error) {
	renames := make([]Rename, 0, len(targets))
	chosen := make(map[string]bool, len(targets))

	for i, t := range targets {
		if naming.Keep != nil && naming.Keep(t.name, t.dir) {
			continue
		}

		to, err := freePath(t, i, len(targets), naming, chosen)
		if err != nil {
			return nil, err
		}
		if to == t.path {
			continue
		}

		chosen[to] = true
		renames = append(renames, Rename{From: t.path, To: to})
	}

	return renames, nil
}

// freePath returns the new path of t: the first one the naming gives that is
// free.
func freePath(t target, pos, total int, naming Naming, chosen map[string]bool) (string, error) {
	for range maxAttempts {
		name := naming.Name(pos, total, t.name, t.dir)
		if err := checkName(name, t.path); err != nil {
			return "", err
		}

		to := filepath.Join(filepath.Dir(t.path), name)
		if to == t.path {
			return to, nil
		}
		if chosen[to] {
			continue
		}

		_, err := os.Lstat(to)
		switch {
		case err == nil:
			continue
		case errors.Is(err, fs.ErrNotExist):
			return to, nil
		default:
			return "", err
		}
	}

	return "", fmt.Errorf("no free name found for %s after %d attempts", t.path, maxAttempts)
}

// planFixed gives each target the name of its position. A name can be taken
// by another target, which is renamed as well (a sequence run again, in
// another order): apply takes care of it. But it cannot be taken by something
// that stays, or by two targets: then there is nothing to do but to say it.
func planFixed(targets []target, naming Naming) ([]Rename, error) {
	selected := make(map[string]bool, len(targets))
	for _, t := range targets {
		selected[t.path] = true
	}

	renames := make([]Rename, 0, len(targets))
	owner := make(map[string]string, len(targets))
	var problems []error

	for i, t := range targets {
		name := naming.Name(i, len(targets), t.name, t.dir)
		if err := checkName(name, t.path); err != nil {
			return nil, err
		}

		to := filepath.Join(filepath.Dir(t.path), name)
		if other, taken := owner[to]; taken {
			problems = append(problems, fmt.Errorf("%s and %s would both be named %s", other, t.path, name))

			continue
		}
		owner[to] = t.path

		if to == t.path {
			continue
		}
		if !selected[to] {
			_, err := os.Lstat(to)
			if err == nil {
				problems = append(problems, fmt.Errorf("cannot rename %s: %s already exists and is not renamed", t.path, to))

				continue
			}
			if !errors.Is(err, fs.ErrNotExist) {
				return nil, err
			}
		}

		renames = append(renames, Rename{From: t.path, To: to})
	}

	if len(problems) > 0 {
		if len(problems) > maxProblems {
			rest := len(problems) - maxProblems
			problems = append(problems[:maxProblems], fmt.Errorf("... and %d more", rest))
		}

		return nil, errors.Join(problems...)
	}

	return renames, nil
}

// apply does the renames, and tells in each one how it went.
//
// The new name of an item can be the current one of another item that is
// renamed as well. So the items that are in the way first go to a temporary
// name, then everything goes to its new name. An item is never renamed to a
// name that is taken: a failure is reported instead, and the item gets its
// name back if it was moved away.
func apply(renames []Rename) {
	newPaths := make(map[string]bool, len(renames))
	for _, r := range renames {
		newPaths[r.To] = true
	}

	state := newRenamer()
	away := make([]bool, len(renames))

	for i, r := range renames {
		if !newPaths[r.From] {
			continue
		}

		if err := state.rename(r.From, uuid.NewString()); err != nil {
			renames[i].Err = err

			continue
		}
		away[i] = true
	}

	for i, r := range renames {
		if renames[i].Err != nil {
			continue
		}

		if err := state.rename(r.From, filepath.Base(r.To)); err != nil {
			renames[i].Err = err
			if away[i] {
				renames[i].Err = errors.Join(err, state.rename(r.From, filepath.Base(r.From)))
			}

			continue
		}
		renames[i].Done = true
	}
}

// renamer renames items, wherever they are after the renaming of the
// directories above them.
type renamer struct {
	// names holds the current name of the items that were renamed, by their
	// original path.
	names map[string]string
}

func newRenamer() *renamer {
	return &renamer{names: map[string]string{}}
}

// path returns where the item that was at the original path is now.
func (r *renamer) path(original string) string {
	dir := filepath.Dir(original)
	if dir == original {
		return original
	}

	name, renamed := r.names[original]
	if !renamed {
		name = filepath.Base(original)
	}

	return filepath.Join(r.path(dir), name)
}

// rename gives name to the item that was at the original path, in its
// directory, unless that name is taken.
func (r *renamer) rename(original, name string) error {
	current := r.path(original)
	dest := filepath.Join(filepath.Dir(current), name)

	_, err := os.Lstat(dest)
	switch {
	case err == nil:
		return fmt.Errorf("cannot rename %s: %s already exists", current, dest)
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}

	if err := os.Rename(current, dest); err != nil {
		return err
	}
	r.names[original] = name

	return nil
}
