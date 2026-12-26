package history

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// rofi's default max-history-size, the most lines it keeps.
const MaxEntries = 25

// Matches the count at the start of a line as C's strtol reads it, so whitespace and a sign may lead.
var countPattern = regexp.MustCompile(`^\s*[+-]?\d+`)

type entry struct {
	count int
	id    string
}

// Parses as rofi's __history_get_element_list does: one character after the count separates it from the id.
// A missing file is an empty history. Any other error is returned, so what is there is never taken for nothing.
func read(path string) ([]entry, error) {
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var entries []entry
	for _, line := range strings.Split(string(data), "\n") {
		number := countPattern.FindString(line)
		if number == "" || len(line) < len(number)+2 {
			continue
		}
		count, err := strconv.Atoi(strings.TrimSpace(number))
		if err != nil {
			continue
		}
		entries = append(entries, entry{count: count, id: line[len(number)+1:]})
	}
	return entries, nil
}

// Read gives the ids in the file's order, and none when it can't be read, which only leaves the apps unsorted.
func Read(path string) []string {
	var ids []string
	entries, _ := read(path)
	for _, e := range entries {
		ids = append(ids, e.id)
	}
	return ids
}

// Writes as rofi's history_set does: sorted by count, the smallest count taken off every line before keeping MaxEntries.
func Record(path, id string) error {
	entries, err := read(path)
	if err != nil {
		return err
	}
	if i := slices.IndexFunc(entries, func(e entry) bool { return e.id == id }); i >= 0 {
		entries[i].count++
	} else {
		entries = append(entries, entry{count: 1, id: id})
	}

	slices.SortStableFunc(entries, func(a, b entry) int { return b.count - a.count })
	lowest := entries[len(entries)-1].count
	var text strings.Builder
	for _, e := range entries[:min(len(entries), MaxEntries)] {
		fmt.Fprintf(&text, "%d %s\n", e.count-lowest, e.id)
	}
	return replace(path, text.String())
}

// Writes beside path and renames, so whoever reads the history meantime finds it whole. The file keeps its mode.
func replace(path, text string) error {
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	beside, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(beside.Name())
	_, err = beside.WriteString(text)
	if err := errors.Join(err, beside.Chmod(mode), beside.Close()); err != nil {
		return err
	}
	return os.Rename(beside.Name(), path)
}
