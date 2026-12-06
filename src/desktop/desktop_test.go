package desktop

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeEntry(t *testing.T, dataDir, rel, content string) {
	t.Helper()
	path := filepath.Join(dataDir, "applications", rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func entryText(name, generic string) string {
	text := "[Desktop Entry]\nType=Application\nName=" + name + "\nExec=" + name + "\n"
	if generic != "" {
		text += "GenericName=" + generic + "\n"
	}
	return text
}

var anyExecutable = Filter{Executable: func(string) bool { return true }}

func findAll(dirs ...string) []App {
	return Find(dirs, anyExecutable)
}

func TestDataDirs(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want []string
	}{
		{"uses XDG_DATA_HOME then each XDG_DATA_DIRS folder in order", map[string]string{"XDG_DATA_HOME": "/data", "XDG_DATA_DIRS": "/a:/b"}, []string{"/data", "/a", "/b"}},
		{"defaults XDG_DATA_HOME to ~/.local/share", map[string]string{"XDG_DATA_DIRS": "/a"}, []string{"/home/u/.local/share", "/a"}},
		{"defaults XDG_DATA_DIRS to /usr/local/share and /usr/share", map[string]string{"XDG_DATA_HOME": "/data"}, []string{"/data", "/usr/local/share", "/usr/share"}},
		{"skips empty folders in XDG_DATA_DIRS", map[string]string{"XDG_DATA_HOME": "/data", "XDG_DATA_DIRS": "/a::/b:"}, []string{"/data", "/a", "/b"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			getenv := func(key string) string { return c.env[key] }

			if got := DataDirs(getenv, "/home/u"); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestFind(t *testing.T) {
	t.Run("lists an application with its name, generic name and icon, keyed by its desktop id", func(t *testing.T) {
		dir := t.TempDir()
		writeEntry(t, dir, "alacritty.desktop", entryText("Alacritty", "Terminal")+"Icon=Alacritty\n")

		want := []App{{ID: "alacritty.desktop", Name: "Alacritty", Generic: "Terminal", Icon: "Alacritty"}}
		if got := findAll(dir); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("names an entry in a subfolder by its path with dashes", func(t *testing.T) {
		dir := t.TempDir()
		writeEntry(t, dir, "kde/dolphin.desktop", entryText("Dolphin", ""))

		got := findAll(dir)
		if len(got) != 1 || got[0].ID != "kde-dolphin.desktop" {
			t.Fatalf("got %+v, want one app with id kde-dolphin.desktop", got)
		}
	})

	t.Run("follows a symlinked applications folder, keeping ids relative to it", func(t *testing.T) {
		target, dataDir := t.TempDir(), t.TempDir()
		writeEntry(t, target, "kde/dolphin.desktop", entryText("Dolphin", ""))
		if err := os.Symlink(filepath.Join(target, "applications"), filepath.Join(dataDir, "applications")); err != nil {
			t.Fatal(err)
		}

		got := findAll(dataDir)
		if len(got) != 1 || got[0].ID != "kde-dolphin.desktop" {
			t.Fatalf("got %+v, want one app with id kde-dolphin.desktop", got)
		}
	})

	t.Run("reads files ending in .desktop only", func(t *testing.T) {
		dir := t.TempDir()
		writeEntry(t, dir, "notes.txt", entryText("Notes", ""))

		if got := findAll(dir); len(got) != 0 {
			t.Fatalf("got %+v, want none", got)
		}
	})

	t.Run("skips a data folder with no applications folder", func(t *testing.T) {
		dir := t.TempDir()
		writeEntry(t, dir, "a.desktop", entryText("A", ""))

		if got := findAll(t.TempDir(), dir); len(got) != 1 {
			t.Fatalf("got %+v, want one app", got)
		}
	})

	hidden := []struct {
		name  string
		entry string
	}{
		{"leaves out an entry whose Type is not Application", "[Desktop Entry]\nType=Link\nName=Docs\nURL=https://example.com\n"},
		{"leaves out an entry with no Name", "[Desktop Entry]\nType=Application\nExec=x\n"},
		{"leaves out an application with no Exec, as drun does", "[Desktop Entry]\nType=Application\nName=NoExec\n"},
		{"leaves out an entry with NoDisplay=true", entryText("Helper", "") + "NoDisplay=true\n"},
		{"leaves out an entry with Hidden=true", entryText("Gone", "") + "Hidden=true\n"},
	}
	for _, c := range hidden {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			writeEntry(t, dir, "x.desktop", c.entry)

			if got := findAll(dir); len(got) != 0 {
				t.Fatalf("got %+v, want none", got)
			}
		})
	}

	desktops := []struct {
		name     string
		entry    string
		desktops []string
		listed   bool
	}{
		{"lists an entry whose OnlyShowIn names the current desktop", entryText("App", "") + "OnlyShowIn=GNOME;sway;\n", []string{"sway"}, true},
		{"leaves out an entry whose OnlyShowIn names no current desktop", entryText("App", "") + "OnlyShowIn=GNOME;KDE;\n", []string{"sway"}, false},
		{"leaves out an entry whose NotShowIn names a current desktop", entryText("App", "") + "NotShowIn=sway;\n", []string{"wlroots", "sway"}, false},
		{"lists an entry whose NotShowIn names no current desktop", entryText("App", "") + "NotShowIn=GNOME;\n", []string{"sway"}, true},
		{"ignores OnlyShowIn when no current desktop is set", entryText("App", "") + "OnlyShowIn=GNOME;\n", nil, true},
	}
	for _, c := range desktops {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			writeEntry(t, dir, "app.desktop", c.entry)
			filter := Filter{Desktops: c.desktops, Executable: anyExecutable.Executable}

			if got := Find([]string{dir}, filter); (len(got) == 1) != c.listed {
				t.Fatalf("got %+v, want listed %v", got, c.listed)
			}
		})
	}

	t.Run("lists an entry whose TryExec is executable", func(t *testing.T) {
		dir := t.TempDir()
		writeEntry(t, dir, "app.desktop", entryText("App", "")+"TryExec=present\n")
		filter := Filter{Executable: func(path string) bool { return path == "present" }}

		if got := Find([]string{dir}, filter); len(got) != 1 {
			t.Fatalf("got %+v, want one app", got)
		}
	})

	t.Run("leaves out an entry whose TryExec is not executable", func(t *testing.T) {
		dir := t.TempDir()
		writeEntry(t, dir, "app.desktop", entryText("App", "")+"TryExec=missing\n")
		filter := Filter{Executable: func(path string) bool { return path == "present" }}

		if got := Find([]string{dir}, filter); len(got) != 0 {
			t.Fatalf("got %+v, want none", got)
		}
	})

	t.Run("reads the plain Name, GenericName and Icon, not translated ones", func(t *testing.T) {
		dir := t.TempDir()
		writeEntry(t, dir, "files.desktop", "[Desktop Entry]\nType=Application\nExec=files\nName[de]=Dateien\nName=Files\nGenericName[de]=Dateimanager\nGenericName=File Manager\nIcon[de]=ordner\nIcon=folder\n")

		want := []App{{ID: "files.desktop", Name: "Files", Generic: "File Manager", Icon: "folder"}}
		if got := findAll(dir); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("decodes the spec's escapes in values", func(t *testing.T) {
		dir := t.TempDir()
		writeEntry(t, dir, "app.desktop", "[Desktop Entry]\nType=Application\nExec=x\nName=Foo\\sBar\nGenericName=Tab\\there\nIcon=/opt/My\\sIcons/app.png\n")

		want := []App{{ID: "app.desktop", Name: "Foo Bar", Generic: "Tab\there", Icon: "/opt/My Icons/app.png"}}
		if got := findAll(dir); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("decodes an escaped backslash before the letter after it", func(t *testing.T) {
		dir := t.TempDir()
		writeEntry(t, dir, "app.desktop", "[Desktop Entry]\nType=Application\nExec=x\nName=C:\\\\server\n")

		if got := findAll(dir); len(got) != 1 || got[0].Name != `C:\server` {
			t.Fatalf("got %+v, want the name C:\\server", got)
		}
	})

	t.Run("checks an escaped TryExec path after decoding it", func(t *testing.T) {
		dir := t.TempDir()
		writeEntry(t, dir, "app.desktop", entryText("App", "")+"TryExec=/opt/My\\sApp/app\n")
		filter := Filter{Executable: func(path string) bool { return path == "/opt/My App/app" }}

		if got := Find([]string{dir}, filter); len(got) != 1 {
			t.Fatalf("got %+v, want one app", got)
		}
	})

	t.Run("reads keys from the Desktop Entry group only", func(t *testing.T) {
		dir := t.TempDir()
		writeEntry(t, dir, "app.desktop", entryText("App", "Tool")+"\n[Desktop Action new]\nName=New Window\nIcon=window\n")

		want := []App{{ID: "app.desktop", Name: "App", Generic: "Tool"}}
		if got := findAll(dir); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("lets the first data folder holding an id win", func(t *testing.T) {
		local, system := t.TempDir(), t.TempDir()
		writeEntry(t, local, "app.desktop", entryText("Local App", ""))
		writeEntry(t, system, "app.desktop", entryText("System App", ""))

		got := findAll(local, system)
		if len(got) != 1 || got[0].Name != "Local App" {
			t.Fatalf("got %+v, want only Local App", got)
		}
	})

	claims := []struct {
		name     string
		entry    string
		desktops []string
	}{
		{"lets a hidden local copy hide the system one", entryText("App", "") + "Hidden=true\n", nil},
		{"lets a NoDisplay local copy hide the system one", entryText("App", "") + "NoDisplay=true\n", nil},
		{"lets a local copy shown only in another desktop hide the system one", entryText("App", "") + "OnlyShowIn=GNOME;\n", []string{"sway"}},
		{"lets a local Link copy hide the system one, as drun lists Links", "[Desktop Entry]\nType=Link\nName=App\nURL=https://example.com\n", nil},
	}
	for _, c := range claims {
		t.Run(c.name, func(t *testing.T) {
			local, system := t.TempDir(), t.TempDir()
			writeEntry(t, local, "app.desktop", c.entry)
			writeEntry(t, system, "app.desktop", entryText("System App", ""))
			filter := Filter{Desktops: c.desktops, Executable: anyExecutable.Executable}

			if got := Find([]string{local, system}, filter); len(got) != 0 {
				t.Fatalf("got %+v, want none", got)
			}
		})
	}

	fallbacks := []struct {
		name  string
		entry string
	}{
		{"falls back to the system copy when the local one has no Desktop Entry group", "[Something Else]\nName=App\n"},
		{"falls back to the system copy when the local one cannot be parsed", "[Desktop Entry]\nthis line has no equals sign\n"},
		{"falls back to the system copy when the local one has a key before any group", "Name=App\n[Desktop Entry]\nType=Application\n"},
		{"falls back to the system copy when the local one has no Name, as drun does", "[Desktop Entry]\nType=Application\nExec=x\n"},
		{"falls back to the system copy when the local application has no Exec, as drun does", "[Desktop Entry]\nType=Application\nName=App\n"},
		{"falls back to the system copy when the local one's Type is not listed by drun", "[Desktop Entry]\nType=Directory\nName=App\n"},
		{"falls back to the system copy when the local one's TryExec is not executable", entryText("App", "") + "TryExec=missing\n"},
	}
	for _, c := range fallbacks {
		t.Run(c.name, func(t *testing.T) {
			local, system := t.TempDir(), t.TempDir()
			writeEntry(t, local, "app.desktop", c.entry)
			writeEntry(t, system, "app.desktop", entryText("System App", ""))
			filter := Filter{Executable: func(path string) bool { return path != "missing" }}

			got := Find([]string{local, system}, filter)
			if len(got) != 1 || got[0].Name != "System App" {
				t.Fatalf("got %+v, want only System App", got)
			}
		})
	}

	t.Run("falls back to the system copy when the local one cannot be read", func(t *testing.T) {
		local, system := t.TempDir(), t.TempDir()
		writeEntry(t, local, "app.desktop", entryText("Local App", ""))
		if err := os.Chmod(filepath.Join(local, "applications", "app.desktop"), 0); err != nil {
			t.Fatal(err)
		}
		writeEntry(t, system, "app.desktop", entryText("System App", ""))
		if _, err := os.ReadFile(filepath.Join(local, "applications", "app.desktop")); err == nil {
			t.Skip("running as a user who can read any file")
		}

		got := findAll(local, system)
		if len(got) != 1 || got[0].Name != "System App" {
			t.Fatalf("got %+v, want only System App", got)
		}
	})

	t.Run("returns apps in discovery order: data folders in order, then paths sorted", func(t *testing.T) {
		local, system := t.TempDir(), t.TempDir()
		writeEntry(t, local, "z.desktop", entryText("Z", ""))
		writeEntry(t, system, "b.desktop", entryText("B", ""))
		writeEntry(t, system, "a.desktop", entryText("A", ""))

		var ids []string
		for _, app := range findAll(local, system) {
			ids = append(ids, app.ID)
		}
		if want := []string{"z.desktop", "a.desktop", "b.desktop"}; !reflect.DeepEqual(ids, want) {
			t.Fatalf("got %q, want %q", ids, want)
		}
	})
}

func TestSort(t *testing.T) {
	ids := func(apps []App) []string {
		var out []string
		for _, app := range apps {
			out = append(out, app.ID)
		}
		return out
	}

	t.Run("orders apps the history names first, in the history's order", func(t *testing.T) {
		apps := []App{{ID: "a", Name: "A"}, {ID: "b", Name: "B"}, {ID: "c", Name: "C"}}
		Sort(apps, []string{"c", "a"})

		if got, want := ids(apps), []string{"c", "a", "b"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("orders the rest by name ignoring case", func(t *testing.T) {
		apps := []App{{ID: "1", Name: "beta"}, {ID: "2", Name: "Alpha"}, {ID: "3", Name: "Gamma"}}
		Sort(apps, nil)

		if got, want := ids(apps), []string{"2", "1", "3"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("ignores history ids that name no listed app", func(t *testing.T) {
		apps := []App{{ID: "b", Name: "B"}, {ID: "a", Name: "A"}}
		Sort(apps, []string{"gone", "b"})

		if got, want := ids(apps), []string{"b", "a"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("keeps equal names in discovery order across data folders", func(t *testing.T) {
		local, system := t.TempDir(), t.TempDir()
		writeEntry(t, local, "z.desktop", entryText("Same", ""))
		writeEntry(t, system, "a.desktop", entryText("Same", ""))

		apps := findAll(local, system)
		Sort(apps, nil)
		if got, want := ids(apps), []string{"z.desktop", "a.desktop"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
}
