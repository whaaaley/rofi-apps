package history

import (
	"fmt"
	"os"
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
func read(path string) []entry {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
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
	return entries
}

func Read(path string) []string {
	var ids []string
	for _, e := range read(path) {
		ids = append(ids, e.id)
	}
	return ids
}

// Writes as rofi's history_set does: sorted by count, the smallest count taken off every line before keeping MaxEntries.
func Record(path, id string) error {
	entries := read(path)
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
	return os.WriteFile(path, []byte(text.String()), 0o644)
}
