package explorer //nolint:testpackage // The tests also cover unexported helpers.

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/alex-cos/files"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// tree returns the relative paths, with '/', of everything below root.
func tree(t *testing.T, root string) []string {
	t.Helper()

	var paths []string
	err := filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path != root {
			paths = append(paths, relPath(root, path))
		}

		return nil
	})
	require.NoError(t, err)
	sort.Strings(paths)

	return paths
}

// isUUIDName tells whether name is a UUID, followed by ext.
func isUUIDName(name, ext string) bool {
	id, found := strings.CutSuffix(name, ext)
	if !found {
		return false
	}
	_, err := uuid.Parse(id)

	return err == nil && len(id) == 36
}

func TestUUIDName(t *testing.T) {
	t.Parallel()

	assert.True(t, isUUIDName(UUIDName("a.txt", false), ".txt"))
	assert.True(t, isUUIDName(UUIDName("PHOTO.JPG", false), ".JPG"), "the extension is kept as it is")
	assert.True(t, isUUIDName(UUIDName("archive.tar.gz", false), ".gz"))
	assert.True(t, isUUIDName(UUIDName("Makefile", false), ""))
	assert.True(t, isUUIDName(UUIDName("v1.2", true), ""), "a directory has no extension")
	first, second := UUIDName("a.txt", false), UUIDName("a.txt", false)
	assert.NotEqual(t, first, second, "each call gives a new name")

	id, err := uuid.Parse(strings.TrimSuffix(UUIDName("a.txt", false), ".txt"))
	require.NoError(t, err)
	assert.Equal(t, uuid.Version(4), id.Version())
}

func TestRenameFiles_Uuid(t *testing.T) {
	t.Parallel()

	root := fixture(t)
	before := tree(t, root)

	renames, err := RenameFiles(&Options{Root: root, Filters: []string{"ext=txt"}, Sort: "created"}, UUIDNaming(), false)
	require.NoError(t, err)
	require.Len(t, renames, 3, "a.txt, B.txt and zero.txt, not the files of the subdirectories")

	sizes := map[string]int64{"a.txt": 5, "B.txt": 3, "zero.txt": 0}
	for _, r := range renames {
		require.NoError(t, r.Err)
		assert.True(t, r.Done)
		assert.True(t, isUUIDName(filepath.Base(r.To), ".txt"), r.To)
		assert.Equal(t, filepath.Dir(r.From), filepath.Dir(r.To), "a rename does not move the file")

		_, err := os.Lstat(r.From)
		assert.ErrorIs(t, err, fs.ErrNotExist)

		info, err := os.Stat(r.To)
		require.NoError(t, err)
		assert.Equal(t, sizes[filepath.Base(r.From)], info.Size(), "the content is kept")
	}

	after := tree(t, root)
	assert.Len(t, after, len(before))
	assert.Contains(t, after, "big.bin")
	assert.Contains(t, after, "docs/deep/notes.txt", "the other directories are not touched")
	assert.NotContains(t, after, "a.txt")
}

func TestRenameFiles_Recursive(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	renames, err := RenameFiles(&Options{Root: root, Recursive: true, Filters: []string{"ext=txt"}}, UUIDNaming(), false)
	require.NoError(t, err)
	assert.Len(t, renames, 4, "the one of docs/deep too")

	after := tree(t, root)
	assert.Contains(t, after, "docs", "directories keep their names")
	assert.Contains(t, after, "docs/deep")
	assert.Contains(t, after, "big.bin")
	assert.Contains(t, after, "docs/readme.md")

	var inDeep []string
	for _, path := range after {
		if dir, name := filepath.ToSlash(filepath.Dir(path)), filepath.Base(path); dir == "docs/deep" {
			inDeep = append(inDeep, name)
		}
	}
	require.Len(t, inDeep, 1)
	assert.True(t, isUUIDName(inDeep[0], ".txt"))
}

func TestRenameFiles_DryRun(t *testing.T) {
	t.Parallel()

	root := fixture(t)
	before := tree(t, root)

	renames, err := RenameFiles(&Options{Root: root, Recursive: true}, UUIDNaming(), true)
	require.NoError(t, err)
	assert.Len(t, renames, 8)

	for _, r := range renames {
		assert.False(t, r.Done)
		require.NoError(t, r.Err)
		assert.NotEqual(t, r.From, r.To)
	}
	assert.Equal(t, before, tree(t, root), "nothing is renamed")
}

func TestRenameFiles_Selection(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	renames, err := RenameFiles(&Options{Root: root, Recursive: true, Sort: "-size", Head: 1}, UUIDNaming(), false)
	require.NoError(t, err)
	require.Len(t, renames, 1)
	assert.Equal(t, filepath.Join(root, "big.bin"), renames[0].From, "head applies, after the sort")
	assert.True(t, isUUIDName(filepath.Base(renames[0].To), ".bin"))

	renames, err = RenameFiles(&Options{Root: root, Recursive: true, Empty: true}, UUIDNaming(), false)
	require.NoError(t, err)
	require.Len(t, renames, 1)
	assert.Equal(t, filepath.Join(root, "zero.txt"), renames[0].From)

	renames, err = RenameFiles(&Options{Root: root, Filters: []string{"size>1Tb"}}, UUIDNaming(), false)
	require.NoError(t, err)
	assert.Empty(t, renames)
}

func TestRenameFiles_Errors(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	_, err := RenameFiles(&Options{Root: root, Filters: []string{"size<"}}, UUIDNaming(), false)
	require.ErrorContains(t, err, "expected a value")

	_, err = RenameFiles(&Options{Root: root, Sort: "foo"}, UUIDNaming(), false)
	require.ErrorContains(t, err, "unknown sort column")

	_, err = RenameFiles(&Options{Root: filepath.Join(root, "nope")}, UUIDNaming(), false)
	require.ErrorIs(t, err, files.ErrDirNotFound)
}

func TestRenameDirs_RecursiveKeepsPathsValid(t *testing.T) {
	t.Parallel()

	root := fixture(t)
	before := tree(t, root)

	renames, err := RenameDirs(&Options{Root: root, Recursive: true, Sort: "created"}, UUIDNaming(), false)
	require.NoError(t, err)
	require.Len(t, renames, 5, "docs, docs/deep, empty1, src and src/empty2")

	for _, r := range renames {
		require.NoError(t, r.Err, r.From)
		assert.True(t, r.Done)
		assert.True(t, isUUIDName(filepath.Base(r.To), ""), r.To)
	}

	// Nothing is lost: the files are still there, in directories with new names.
	after := tree(t, root)
	assert.Len(t, after, len(before), "as many items as before")

	got, err := ListFiles(&Options{Root: root, Recursive: true})
	require.NoError(t, err)
	assert.Len(t, got, 8, "every file is still found")

	names := map[string]bool{}
	for _, f := range got {
		names[f.Name] = true
	}
	for _, name := range []string{"notes.txt", "readme.md", "main.go", "main_test.go", "a.txt", "big.bin"} {
		assert.True(t, names[name], name)
	}

	_, err = os.Stat(root)
	require.NoError(t, err, "the root is not renamed")
}

func TestRenameDirs_NotRecursive(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	renames, err := RenameDirs(&Options{Root: root}, UUIDNaming(), false)
	require.NoError(t, err)
	assert.Len(t, renames, 3, "docs, empty1 and src")

	after := tree(t, root)
	assert.NotContains(t, after, "docs")
	assert.NotContains(t, after, "empty1")
	assert.NotContains(t, after, "src")
	assert.Contains(t, after, "a.txt")

	// The subdirectories moved along with their parent, with their names.
	got, err := ListDirs(&Options{Root: root, Recursive: true})
	require.NoError(t, err)

	nested := 0
	for _, d := range got {
		if d.Name == "deep" || d.Name == "empty2" {
			nested++
		}
	}
	assert.Equal(t, 2, nested)
}

func TestRenameDirs_SelectionAndDryRun(t *testing.T) {
	t.Parallel()

	root := fixture(t)
	before := tree(t, root)

	renames, err := RenameDirs(&Options{Root: root, Recursive: true, Empty: true}, UUIDNaming(), true)
	require.NoError(t, err)
	require.Len(t, renames, 2)
	assert.Equal(t, before, tree(t, root))

	renames, err = RenameDirs(&Options{Root: root, Recursive: true, Empty: true}, UUIDNaming(), false)
	require.NoError(t, err)
	assert.Len(t, renames, 2)
	assert.NotContains(t, tree(t, root), "empty1")
	assert.Contains(t, tree(t, root), "docs/deep")
}

func TestPlan_AvoidsTakenNames(t *testing.T) {
	t.Parallel()

	root := fixture(t)
	targets := []target{
		{path: filepath.Join(root, "a.txt"), name: "a.txt"},
		{path: filepath.Join(root, "B.txt"), name: "B.txt"},
		{path: filepath.Join(root, "big.bin"), name: "big.bin"},
	}

	// The namer first proposes names that exist, or that were just given.
	proposals := []string{"zero.txt", "x1", "x1", "x2", "x1", "x3"}
	next := 0
	namer := func(string, bool) string {
		name := proposals[next]
		next++

		return name
	}

	renames, err := plan(targets, randomNaming(namer))
	require.NoError(t, err)
	require.Len(t, renames, 3)
	assert.Equal(t, filepath.Join(root, "x1"), renames[0].To, "zero.txt exists, so the next proposal is used")
	assert.Equal(t, filepath.Join(root, "x2"), renames[1].To, "x1 was given to the first file")
	assert.Equal(t, filepath.Join(root, "x3"), renames[2].To)
}

func TestPlan_GivesUp(t *testing.T) {
	t.Parallel()

	root := fixture(t)
	targets := []target{{path: filepath.Join(root, "a.txt"), name: "a.txt"}}

	_, err := plan(targets, randomNaming(func(string, bool) string { return "zero.txt" }))
	require.ErrorContains(t, err, "no free name found")
}

func TestPlan_InvalidNames(t *testing.T) {
	t.Parallel()

	root := fixture(t)
	targets := []target{{path: filepath.Join(root, "a.txt"), name: "a.txt"}}

	for _, name := range []string{"", "../escape", "sub/dir", `sub` + string(filepath.Separator) + `x`} {
		_, err := plan(targets, randomNaming(func(string, bool) string { return name }))
		require.ErrorContains(t, err, "invalid new name", name)
	}
}

func TestPlan_SkipsUnchangedNames(t *testing.T) {
	t.Parallel()

	root := fixture(t)
	targets := []target{
		{path: filepath.Join(root, "a.txt"), name: "a.txt"},
		{path: filepath.Join(root, "B.txt"), name: "B.txt"},
	}

	renames, err := plan(targets, randomNaming(func(name string, _ bool) string {
		if name == "a.txt" {
			return name
		}

		return "c.txt"
	}))
	require.NoError(t, err)
	require.Len(t, renames, 1)
	assert.Equal(t, filepath.Join(root, "c.txt"), renames[0].To)
}

func TestRenameAll_ReportsFailuresAndGoesOn(t *testing.T) {
	t.Parallel()

	root := fixture(t)
	targets := []target{
		{path: filepath.Join(root, "missing.txt"), name: "missing.txt"},
		{path: filepath.Join(root, "a.txt"), name: "a.txt"},
	}

	renames, err := renameAll(targets, UUIDNaming(), false)
	require.NoError(t, err)
	require.Len(t, renames, 2)

	require.Error(t, renames[0].Err)
	assert.False(t, renames[0].Done)
	require.NoError(t, renames[1].Err)
	assert.True(t, renames[1].Done)
}

func TestDirDates_SortAndFilter(t *testing.T) {
	t.Parallel()

	root := fixture(t)
	old := time.Now().Add(-48 * time.Hour)
	recent := time.Now().Add(-time.Hour)

	require.NoError(t, os.Chtimes(filepath.Join(root, "docs"), old, old))
	require.NoError(t, os.Chtimes(filepath.Join(root, "empty1"), recent, recent))
	require.NoError(t, os.Chtimes(filepath.Join(root, "src"), recent.Add(time.Minute), recent.Add(time.Minute)))

	got, err := ListDirs(&Options{Root: root, Sort: "modified"})
	require.NoError(t, err)
	assert.Equal(t, []string{"docs", "empty1", "src"}, dirNames(got, root))

	got, err = ListDirs(&Options{Root: root, Sort: "-m"})
	require.NoError(t, err)
	assert.Equal(t, []string{"src", "empty1", "docs"}, dirNames(got, root))

	got, err = ListDirs(&Options{Root: root, Filters: []string{"modified<now-1d"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"docs"}, dirNames(got, root))

	got, err = ListDirs(&Options{Root: root, Filters: []string{"updated>now-1d && size=0"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"empty1"}, dirNames(got, root))

	// The creation date can be asked as well, whatever the system gives.
	_, err = ListDirs(&Options{Root: root, Sort: "created", Filters: []string{"created<now+1d"}})
	require.NoError(t, err)

	cols, err := ParseSort("c,m,d,f", DirColumns)
	require.NoError(t, err)
	assert.Equal(t, []SortKey{{"created", false}, {"modified", false}, {"dirs", false}, {"files", false}}, cols)
}

func TestRenderRenames(t *testing.T) {
	t.Parallel()

	root := fixture(t)
	long := strings.Repeat("a", 40) + ".txt"
	newName := uuid.NewString() + ".txt"

	list := []Rename{
		{From: filepath.Join(root, "docs", long), To: filepath.Join(root, "docs", newName), Done: true},
		{From: filepath.Join(root, "b.txt"), To: filepath.Join(root, newName)},
		{From: filepath.Join(root, "c.txt"), To: filepath.Join(root, newName), Err: os.ErrPermission},
	}

	var out bytes.Buffer
	require.NoError(t, RenderRenames(&out, list, RenderOptions{Root: root, Recursive: true}))

	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	require.Len(t, lines, 5, out.String())
	assert.Equal(t, []string{"from", "to", "result"}, strings.Fields(lines[0]))
	assert.Equal(t, []string{"docs/" + long, newName, "renamed"}, strings.Fields(lines[2]))
	assert.Equal(t, []string{"b.txt", newName, "planned"}, strings.Fields(lines[3]))
	assert.Equal(t, []string{"c.txt", newName, "failed"}, strings.Fields(lines[4]))

	// Only the old names can be shortened, never the new ones.
	out.Reset()
	require.NoError(t, RenderRenames(&out, list[:1], RenderOptions{Root: root, Recursive: true, NameWidth: 20}))
	assert.Contains(t, out.String(), "...")
	assert.NotContains(t, out.String(), long)
	assert.Contains(t, out.String(), newName)

	// Without recursion only the name of the old item is shown.
	out.Reset()
	require.NoError(t, RenderRenames(&out, list[1:2], RenderOptions{Root: root}))
	assert.Equal(t, []string{"b.txt", newName, "planned"}, strings.Fields(strings.Split(out.String(), "\n")[2]))
}

// randomNaming makes a naming, whose names can be redrawn, of a function of the
// current name.
func randomNaming(name func(name string, dir bool) string) Naming {
	return Naming{
		Random: true,
		Name:   func(_, _ int, current string, dir bool) string { return name(current, dir) },
	}
}

// write creates the files of dir, with this content, and returns the paths.
func write(t *testing.T, dir string, content map[string]string) {
	t.Helper()

	for name, text := range content {
		path := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(text), 0o600))
	}
}

func read(t *testing.T, path string) string {
	t.Helper()

	data, err := os.ReadFile(path)
	require.NoError(t, err)

	return string(data)
}

func TestSequenceNaming(t *testing.T) {
	t.Parallel()

	name := SequenceNaming(1, 3).Name
	assert.Equal(t, "001.txt", name(0, 92, "a.txt", false))
	assert.Equal(t, "092.txt", name(91, 92, "whatever.txt", false))
	assert.Equal(t, "001.JPG", name(0, 3, "Photo.JPG", false), "the extension is kept as it is")
	assert.Equal(t, "002.gz", name(1, 3, "a.tar.gz", false))
	assert.Equal(t, "003", name(2, 3, "Makefile", false))
	assert.Equal(t, "001", name(0, 3, "v1.2", true), "a directory has no extension")

	assert.Equal(t, "10.txt", SequenceNaming(10, 1).Name(0, 5, "a.txt", false))
	assert.Equal(t, "0010.txt", SequenceNaming(10, 4).Name(0, 5, "a.txt", false))
	assert.Equal(t, "1000.txt", SequenceNaming(1, 3).Name(999, 1000, "a.txt", false), "more digits when needed")
	assert.Equal(t, "0001.txt", SequenceNaming(1, 3).Name(0, 1000, "a.txt", false), "all with the same width")
	assert.Equal(t, "0.txt", SequenceNaming(0, 1).Name(0, 5, "a.txt", false))
	assert.False(t, SequenceNaming(1, 3).Random)
}

func TestRenameFiles_Sequence(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	renames, err := RenameFiles(&Options{Root: root, Sort: "name"}, SequenceNaming(1, 3), false)
	require.NoError(t, err)
	require.Len(t, renames, 4)

	want := map[string]string{"a.txt": "001.txt", "B.txt": "002.txt", "big.bin": "003.bin", "zero.txt": "004.txt"}
	for _, r := range renames {
		require.NoError(t, r.Err)
		assert.True(t, r.Done)
		assert.Equal(t, want[filepath.Base(r.From)], filepath.Base(r.To), r.From)
	}

	after := tree(t, root)
	for _, name := range []string{"001.txt", "002.txt", "003.bin", "004.txt", "docs/readme.md"} {
		assert.Contains(t, after, name)
	}
	assert.Equal(t, strings.Repeat("x", 3000), read(t, filepath.Join(root, "003.bin")), "the content follows")
}

func TestRenameFiles_SequenceFollowsTheSort(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	// By size, descending: big.bin (3000), a.txt (5), B.txt (3), zero.txt (0).
	renames, err := RenameFiles(&Options{Root: root, Sort: "-size", Filters: []string{"ext=txt || ext=bin"}},
		SequenceNaming(1, 3), false)
	require.NoError(t, err)
	require.Len(t, renames, 4)

	assert.Equal(t, "xxxxx", read(t, filepath.Join(root, "002.txt")))
	assert.Equal(t, "xxx", read(t, filepath.Join(root, "003.txt")))
	assert.Empty(t, read(t, filepath.Join(root, "004.txt")))
	assert.Len(t, read(t, filepath.Join(root, "001.bin")), 3000)

	// Head and tail count from the sort, the number from the selection.
	root = fixture(t)
	renames, err = RenameFiles(&Options{Root: root, Sort: "name", Tail: 2}, SequenceNaming(1, 3), false)
	require.NoError(t, err)
	require.Len(t, renames, 2)
	assert.Equal(t, filepath.Join(root, "big.bin"), renames[0].From)
	assert.Equal(t, "001.bin", filepath.Base(renames[0].To))
	assert.Equal(t, "002.txt", filepath.Base(renames[1].To))
}

func TestRenameFiles_SequenceRecursiveNumbersEverything(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	renames, err := RenameFiles(&Options{Root: root, Recursive: true, Sort: "name"}, SequenceNaming(1, 3), false)
	require.NoError(t, err)
	assert.Len(t, renames, 8)

	// One sequence for the whole selection, every file stays in its directory.
	after := tree(t, root)
	for _, name := range []string{
		"001.txt", "002.txt", "003.bin", "docs/deep/004.txt", "docs/005.md", "src/006.go", "src/007.go", "008.txt",
	} {
		assert.Contains(t, after, name)
	}
}

func TestRenameFiles_SequenceDigitsGrow(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	content := map[string]string{}
	for i := range 12 {
		content[string(rune('a'+i))+".log"] = ""
	}
	write(t, root, content)

	_, err := RenameFiles(&Options{Root: root}, SequenceNaming(1, 1), false)
	require.NoError(t, err)

	after := tree(t, root)
	require.Len(t, after, 12)
	assert.Equal(t, "01.log", after[0])
	assert.Equal(t, "12.log", after[11])
}

func TestRenameFiles_SequenceIsIdempotent(t *testing.T) {
	t.Parallel()

	root := fixture(t)
	opts := &Options{Root: root, Sort: "name"}

	_, err := RenameFiles(opts, SequenceNaming(1, 3), false)
	require.NoError(t, err)
	before := tree(t, root)

	renames, err := RenameFiles(opts, SequenceNaming(1, 3), false)
	require.NoError(t, err)
	assert.Empty(t, renames, "the files already have their number")
	assert.Equal(t, before, tree(t, root))
}

func TestRenameFiles_SequenceSwapsNamesOfTheSelection(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	write(t, root, map[string]string{"001.txt": "big!", "002.txt": "s", "003.txt": "mid"})

	// By size: 002 (1) is first, then 003 (3), then 001 (4): they all change.
	renames, err := RenameFiles(&Options{Root: root, Sort: "size"}, SequenceNaming(1, 3), false)
	require.NoError(t, err)
	require.Len(t, renames, 3)
	for _, r := range renames {
		require.NoError(t, r.Err)
		assert.True(t, r.Done)
	}

	assert.Equal(t, "s", read(t, filepath.Join(root, "001.txt")))
	assert.Equal(t, "mid", read(t, filepath.Join(root, "002.txt")))
	assert.Equal(t, "big!", read(t, filepath.Join(root, "003.txt")))
	assert.Equal(t, []string{"001.txt", "002.txt", "003.txt"}, tree(t, root), "no temporary name is left")
}

func TestRenameFiles_SequenceRefusesToOverwrite(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	write(t, root, map[string]string{"x.txt": "x", "y.txt": "y", "001.txt": "old", "002.txt": "older"})
	before := tree(t, root)

	// 001.txt and 002.txt are not in the selection, but are the names it would get.
	_, err := RenameFiles(&Options{Root: root, Name: "^[xy]"}, SequenceNaming(1, 3), false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "001.txt already exists and is not renamed")
	assert.Contains(t, err.Error(), "002.txt already exists and is not renamed")
	assert.Equal(t, before, tree(t, root), "nothing is renamed")
	assert.Equal(t, "old", read(t, filepath.Join(root, "001.txt")))

	// A dry run tells it as well.
	_, err = RenameFiles(&Options{Root: root, Name: "^[xy]"}, SequenceNaming(1, 3), true)
	require.ErrorContains(t, err, "already exists")

	// Starting after them is fine.
	renames, err := RenameFiles(&Options{Root: root, Name: "^[xy]"}, SequenceNaming(3, 3), false)
	require.NoError(t, err)
	assert.Len(t, renames, 2)
	assert.Equal(t, "x", read(t, filepath.Join(root, "003.txt")))
}

func TestPlanFixed_Conflicts(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	write(t, root, map[string]string{"a.txt": "", "b.txt": ""})
	targets := []target{
		{path: filepath.Join(root, "a.txt"), name: "a.txt"},
		{path: filepath.Join(root, "b.txt"), name: "b.txt"},
	}

	_, err := plan(targets, Naming{Name: func(int, int, string, bool) string { return "same.txt" }})
	require.ErrorContains(t, err, "would both be named same.txt")

	_, err = plan(targets, Naming{Name: func(int, int, string, bool) string { return "../out.txt" }})
	require.ErrorContains(t, err, "invalid new name")

	// Many conflicts are not all told.
	many := t.TempDir()
	content := map[string]string{}
	var items []target
	for i := range 15 {
		name := string(rune('a'+i)) + ".txt"
		content[name] = ""
		content[strings.ToUpper(string(rune('a'+i)))+".log"] = ""
		items = append(items, target{path: filepath.Join(many, name), name: name})
	}
	write(t, many, content)
	_, err = plan(items, Naming{Name: func(pos, _ int, _ string, _ bool) string {
		return strings.ToUpper(string(rune('a'+pos))) + ".log"
	}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "... and 5 more")
}

func TestRenameDirs_SequenceKeepsTheContent(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	write(t, root, map[string]string{"001/x.txt": "in one", "002/y.txt": "in two", "003/deep/z.txt": "in three"})

	// By size: 002 and 001 swap, 003 holds the most: 002, 001 (6 bytes each), 003.
	renames, err := RenameDirs(&Options{Root: root, Sort: "-name"}, SequenceNaming(1, 3), false)
	require.NoError(t, err)
	require.Len(t, renames, 2, "003 is already 001")
	for _, r := range renames {
		require.NoError(t, r.Err)
	}

	// Sorted by name descending: 003 -> 001, 002 -> 002, 001 -> 003.
	assert.Equal(t, "in three", read(t, filepath.Join(root, "001", "deep", "z.txt")))
	assert.Equal(t, "in two", read(t, filepath.Join(root, "002", "y.txt")))
	assert.Equal(t, "in one", read(t, filepath.Join(root, "003", "x.txt")))
}

func TestRenameDirs_SequenceRecursive(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	write(t, root, map[string]string{"b/q/f.txt": "1", "a/g.txt": "2"})

	renames, err := RenameDirs(&Options{Root: root, Recursive: true, Sort: "name"}, SequenceNaming(1, 2), false)
	require.NoError(t, err)
	require.Len(t, renames, 3)

	// a, b and b/q, in the order of their paths: 01, 02 and 03.
	assert.Equal(t, "2", read(t, filepath.Join(root, "01", "g.txt")))
	assert.Equal(t, "1", read(t, filepath.Join(root, "02", "03", "f.txt")))
}

func TestApply_NeverOverwrites(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	write(t, root, map[string]string{"a.txt": "a", "b.txt": "b"})

	// A plan made before b.txt appeared, or by mistake: a.txt cannot become b.txt.
	renames := []Rename{{From: filepath.Join(root, "a.txt"), To: filepath.Join(root, "b.txt")}}
	apply(renames)

	require.ErrorContains(t, renames[0].Err, "already exists")
	assert.False(t, renames[0].Done)
	assert.Equal(t, "a", read(t, filepath.Join(root, "a.txt")))
	assert.Equal(t, "b", read(t, filepath.Join(root, "b.txt")))
}

func TestApply_LosesNothingWhenItFails(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	write(t, root, map[string]string{"a.txt": "a", "b.txt": "b", "c.txt": "c"})

	// b.txt is in the way of a.txt, so it is moved away first. Its own target, c.txt,
	// is taken by something that is not in the plan, so it fails. It cannot get its
	// name back either, a.txt having taken it: it stays under the temporary name.
	renames := []Rename{
		{From: filepath.Join(root, "a.txt"), To: filepath.Join(root, "b.txt")},
		{From: filepath.Join(root, "b.txt"), To: filepath.Join(root, "c.txt")},
	}
	apply(renames)

	require.NoError(t, renames[0].Err)
	assert.True(t, renames[0].Done)
	require.Error(t, renames[1].Err)
	assert.False(t, renames[1].Done)

	assert.Equal(t, "a", read(t, filepath.Join(root, "b.txt")), "a.txt took the name of b.txt")
	assert.Equal(t, "c", read(t, filepath.Join(root, "c.txt")), "c.txt is untouched")

	contents := map[string]bool{}
	for _, name := range tree(t, root) {
		contents[read(t, filepath.Join(root, name))] = true
	}
	assert.Equal(t, map[string]bool{"a": true, "b": true, "c": true}, contents, "no content is lost")
}

func TestApply_ACycle(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	write(t, root, map[string]string{"a.txt": "a", "b.txt": "b", "c.txt": "c"})

	// a.txt to c.txt, c.txt to b.txt and b.txt to a.txt: each one is in the way of another.
	renames := []Rename{
		{From: filepath.Join(root, "a.txt"), To: filepath.Join(root, "c.txt")},
		{From: filepath.Join(root, "c.txt"), To: filepath.Join(root, "b.txt")},
		{From: filepath.Join(root, "b.txt"), To: filepath.Join(root, "a.txt")},
	}
	apply(renames)

	for _, r := range renames {
		require.NoError(t, r.Err)
		assert.True(t, r.Done)
	}
	assert.Equal(t, "b", read(t, filepath.Join(root, "a.txt")))
	assert.Equal(t, "a", read(t, filepath.Join(root, "c.txt")))
	assert.Equal(t, "c", read(t, filepath.Join(root, "b.txt")))
	assert.Equal(t, []string{"a.txt", "b.txt", "c.txt"}, tree(t, root))
}

func TestApply_PutsBackWhatItMovedAway(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	write(t, root, map[string]string{"p.txt": "p", "q.txt": "q", "r.txt": "r"})

	// p.txt is in the way of r.txt, so it is moved away. But its own target, q.txt,
	// is taken by something that is not in the plan. It must get its name back.
	renames := []Rename{
		{From: filepath.Join(root, "p.txt"), To: filepath.Join(root, "q.txt")},
		{From: filepath.Join(root, "r.txt"), To: filepath.Join(root, "p.txt")},
	}
	apply(renames)

	require.Error(t, renames[0].Err)
	require.Error(t, renames[1].Err, "p.txt is back, so r.txt cannot take its name")
	assert.False(t, renames[0].Done)
	assert.False(t, renames[1].Done)

	assert.Equal(t, []string{"p.txt", "q.txt", "r.txt"}, tree(t, root), "nothing changed, no temporary name is left")
	assert.Equal(t, "p", read(t, filepath.Join(root, "p.txt")))
}

func TestRename_UUIDNamesAreKept(t *testing.T) {
	t.Parallel()

	const id = "3f2b8c1e-5d4a-4e7b-9c1a-0b6d2e8f7a41"
	upper := strings.ToUpper("0b6d2e8f-1111-4222-8333-944455556666")
	compact := strings.ReplaceAll(id, "-", "")

	root := t.TempDir()
	write(t, root, map[string]string{
		id + ".txt":            "",
		upper:                  "",
		compact + ".txt":       "", // not the usual form
		"copy of " + id:        "",
		id + "/in.txt":         "",
		"sub.d/" + id + ".jpg": "",
	})

	renames, err := RenameFiles(&Options{Root: root, Recursive: true}, UUIDNaming(), true)
	require.NoError(t, err)
	var from []string
	for _, r := range renames {
		from = append(from, relPath(root, r.From))
	}
	assert.ElementsMatch(t, []string{compact + ".txt", "copy of " + id, id + "/in.txt"}, from)

	renames, err = RenameDirs(&Options{Root: root}, UUIDNaming(), true)
	require.NoError(t, err)
	require.Len(t, renames, 1)
	assert.Equal(t, filepath.Join(root, "sub.d"), renames[0].From)

	// Running it again changes nothing.
	_, err = RenameFiles(&Options{Root: root, Recursive: true}, UUIDNaming(), false)
	require.NoError(t, err)
	renames, err = RenameFiles(&Options{Root: root, Recursive: true}, UUIDNaming(), false)
	require.NoError(t, err)
	assert.Empty(t, renames)
}
