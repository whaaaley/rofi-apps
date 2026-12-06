package desktop

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

type App struct {
	ID      string
	Name    string
	Generic string
	Icon    string
}

type Filter struct {
	Desktops   []string
	Executable func(path string) bool
}

func DataDirs(getenv func(string) string, home string) []string {
	dataHome := getenv("XDG_DATA_HOME")
	if dataHome == "" {
		dataHome = filepath.Join(home, ".local", "share")
	}
	dataDirs := getenv("XDG_DATA_DIRS")
	if dataDirs == "" {
		dataDirs = "/usr/local/share:/usr/share"
	}

	dirs := []string{dataHome}
	for _, dir := range strings.Split(dataDirs, ":") {
		if dir != "" && !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

// Types drun lists; only applications are listed here, since gtk-launch starts nothing else.
var listedTypes = map[string]bool{"Application": true, "Link": true, "Service": true}

func Find(dataDirs []string, filter Filter) []App {
	claimed := map[string]bool{}
	var apps []App
	for _, dataDir := range dataDirs {
		root := filepath.Join(dataDir, "applications")
		for _, rel := range desktopFiles(root) {
			id := strings.ReplaceAll(rel, "/", "-")
			if claimed[id] {
				continue
			}
			entry, ok := readEntry(filepath.Join(root, rel))
			if !ok {
				continue
			}
			claims, listed := judge(entry, filter)
			claimed[id] = claims
			if listed {
				apps = append(apps, App{ID: id, Name: entry["Name"], Generic: entry["GenericName"], Icon: entry["Icon"]})
			}
		}
	}
	return apps
}

// Follows drun's read_desktop_file in order: a hidden or other-desktop entry claims its id, an incomplete one does not.
func judge(entry map[string]string, filter Filter) (claims, listed bool) {
	kind := entry["Type"]
	_, hasName := entry["Name"]
	if !listedTypes[kind] || !hasName {
		return false, false
	}
	if entry["Hidden"] == "true" || !shownIn(entry, filter.Desktops) || entry["NoDisplay"] == "true" {
		return true, false
	}

	required := "Exec"
	if kind == "Link" {
		required = "URL"
	}
	if _, ok := entry[required]; !ok {
		return false, false
	}
	if tryExec, ok := entry["TryExec"]; ok && !filter.Executable(tryExec) {
		return false, false
	}
	return true, kind == "Application"
}

func shownIn(entry map[string]string, desktops []string) bool {
	if len(desktops) == 0 {
		return true
	}
	if only, ok := entry["OnlyShowIn"]; ok && !slices.ContainsFunc(desktops, listHas(only)) {
		return false
	}
	not, ok := entry["NotShowIn"]
	return !ok || !slices.ContainsFunc(desktops, listHas(not))
}

func listHas(list string) func(string) bool {
	return func(desktop string) bool {
		return slices.Contains(strings.Split(list, ";"), desktop)
	}
}

// Sorts folder by folder, as Python compares paths, so a/x.desktop comes before a-b.desktop.
func desktopFiles(root string) []string {
	// Resolves a symlinked applications folder first, since WalkDir never follows its root.
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	var files []string
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".desktop") {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	slices.SortFunc(files, func(a, b string) int {
		return slices.Compare(strings.Split(a, "/"), strings.Split(b, "/"))
	})
	return files
}

// Decodes the desktop entry spec's string escapes in one left-to-right pass, so `\\s` stays a backslash and an s.
var unescaper = strings.NewReplacer(`\\`, `\`, `\s`, " ", `\n`, "\n", `\t`, "\t", `\r`, "\r")

// Refuses an unreadable or unparsable file, or one with no Desktop Entry group, so it claims no id.
func readEntry(path string) (map[string]string, bool) {
	data, err := os.ReadFile(path)
	if err != nil || !utf8.Valid(data) {
		return nil, false
	}

	groups := map[string]map[string]string{}
	var group map[string]string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";"):
		case strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]"):
			name := line[1 : len(line)-1]
			if groups[name] == nil {
				groups[name] = map[string]string{}
			}
			group = groups[name]
		default:
			key, value, found := strings.Cut(line, "=")
			if !found || group == nil {
				return nil, false
			}
			group[strings.TrimSpace(key)] = unescaper.Replace(strings.TrimSpace(value))
		}
	}

	entry, ok := groups["Desktop Entry"]
	return entry, ok
}

// Puts the apps the history names first in its order, then the rest by name, as drun's drun_int_sort_list does.
func Sort(apps []App, ranked []string) {
	rank := map[string]int{}
	for i, id := range ranked {
		if _, seen := rank[id]; !seen {
			rank[id] = i
		}
	}
	slices.SortStableFunc(apps, func(a, b App) int {
		ra, aRanked := rank[a.ID]
		rb, bRanked := rank[b.ID]
		switch {
		case aRanked && bRanked:
			return ra - rb
		case aRanked:
			return -1
		case bRanked:
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
}
