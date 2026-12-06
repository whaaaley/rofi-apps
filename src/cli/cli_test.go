package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/whaaaley/rofi-apps/src/desktop"
)

var tagPattern = regexp.MustCompile(`<[^>]*>`)

func plainRow(row string) string {
	markup, _, _ := strings.Cut(row, "\x00")
	return tagPattern.ReplaceAllString(markup, "")
}

type fakeLaunch struct {
	ids []string
	err error
}

func (f *fakeLaunch) run(id string) error {
	f.ids = append(f.ids, id)
	return f.err
}

type world struct {
	deps    Deps
	launch  *fakeLaunch
	history string
}

func newWorld(t *testing.T, entries map[string]string, historyText string) world {
	t.Helper()
	dir := t.TempDir()
	for rel, text := range entries {
		path := filepath.Join(dir, "applications", rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	history := filepath.Join(t.TempDir(), "rofi3.druncache")
	if historyText != "" {
		if err := os.WriteFile(history, []byte(historyText), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	launch := &fakeLaunch{}
	filter := desktop.Filter{Executable: func(string) bool { return true }}
	return world{deps: Deps{DataDirs: []string{dir}, HistoryPath: history, Filter: filter, Launch: launch.run}, launch: launch, history: history}
}

func twoApps(t *testing.T, historyText string) world {
	return newWorld(t, map[string]string{
		"zed.desktop":       "[Desktop Entry]\nType=Application\nName=Zed\nExec=zed\nGenericName=Text Editor\nIcon=zed\n",
		"alacritty.desktop": "[Desktop Entry]\nType=Application\nName=Alacritty\nExec=alacritty\nGenericName=Terminal\n",
	}, historyText)
}

func envOf(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func listing(t *testing.T, w world, args []string) (string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, envOf(nil), &stdout, &stderr, w.deps)
	return stdout.String(), code
}

func rowLines(out string) []string {
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	var rows []string
	for _, line := range lines {
		if !strings.HasPrefix(line, "\x00") {
			rows = append(rows, line)
		}
	}
	return rows
}

func TestList(t *testing.T) {
	t.Run("prints the header, then one row per app, and exits 0", func(t *testing.T) {
		out, code := listing(t, twoApps(t, ""), nil)

		if code != 0 || !strings.HasPrefix(out, "\x00prompt\x1fapps\n\x00markup-rows\x1ftrue\n") || len(rowLines(out)) != 2 {
			t.Fatalf("got code %d, output %q", code, out)
		}
	})

	t.Run("lists with ROFI_RETV=0, as rofi sets on the first call", func(t *testing.T) {
		w := twoApps(t, "")
		var stdout, stderr bytes.Buffer

		code := run(nil, envOf(map[string]string{"ROFI_RETV": "0", "ROFI_INFO": "zed.desktop"}), &stdout, &stderr, w.deps)
		if code != 0 || len(rowLines(stdout.String())) != 2 || len(w.launch.ids) != 0 {
			t.Fatalf("got code %d, output %q, launched %q", code, stdout.String(), w.launch.ids)
		}
	})

	t.Run("orders apps by name when the history is empty", func(t *testing.T) {
		out, _ := listing(t, twoApps(t, ""), nil)

		rows := rowLines(out)
		if !strings.HasPrefix(plainRow(rows[0]), "Alacritty") || !strings.HasPrefix(plainRow(rows[1]), "Zed") {
			t.Fatalf("got rows %q", rows)
		}
	})

	t.Run("orders apps the history names first", func(t *testing.T) {
		out, _ := listing(t, twoApps(t, "4 zed.desktop\n"), nil)

		rows := rowLines(out)
		if !strings.HasPrefix(plainRow(rows[0]), "Zed") || !strings.HasPrefix(plainRow(rows[1]), "Alacritty") {
			t.Fatalf("got rows %q", rows)
		}
	})

	t.Run("carries each app's icon and desktop id in its row options", func(t *testing.T) {
		out, _ := listing(t, twoApps(t, ""), nil)

		rows := rowLines(out)
		if !strings.HasSuffix(rows[0], "\x00info\x1falacritty.desktop") || !strings.HasSuffix(rows[1], "\x00icon\x1fzed\x1finfo\x1fzed.desktop") {
			t.Fatalf("got rows %q", rows)
		}
	})

	t.Run("pads rows to --width", func(t *testing.T) {
		out, code := listing(t, twoApps(t, ""), []string{"--width", "30"})

		if first := plainRow(rowLines(out)[0]); code != 0 || len(first) != 30 || !strings.HasSuffix(first, "Terminal") {
			t.Fatalf("got code %d, first row %q, want it padded to 30 characters", code, first)
		}
	})

	t.Run("defaults --width to 82", func(t *testing.T) {
		out, _ := listing(t, twoApps(t, ""), nil)

		if first := plainRow(rowLines(out)[0]); len(first) != 82 {
			t.Fatalf("got first row %q, want it padded to 82 characters", first)
		}
	})

	usage := []struct {
		name string
		args []string
	}{
		{"exits 2 with the usage on an unknown flag", []string{"--colour"}},
		{"exits 2 with the usage on a --width that is not a number", []string{"--width", "wide"}},
		{"exits 2 with the usage on a --width below 1", []string{"--width", "0"}},
		{"exits 2 with the usage on an argument that is not a flag when listing", []string{"extra"}},
	}
	for _, c := range usage {
		t.Run(c.name, func(t *testing.T) {
			w := twoApps(t, "")
			var stdout, stderr bytes.Buffer

			code := run(c.args, envOf(nil), &stdout, &stderr, w.deps)
			if code != 2 || !strings.Contains(stderr.String(), "usage: rofi-apps [--width <cells>]") || stdout.Len() != 0 {
				t.Fatalf("got code %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
			}
		})
	}
}

func TestPick(t *testing.T) {
	pick := func(t *testing.T, w world, args []string, env map[string]string) (int, string, string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := run(args, envOf(env), &stdout, &stderr, w.deps)
		return code, stdout.String(), stderr.String()
	}

	t.Run("launches ROFI_INFO's app without .desktop, prints nothing, and exits 0", func(t *testing.T) {
		w := twoApps(t, "")

		code, out, _ := pick(t, w, []string{"Zed   Text Editor"}, map[string]string{"ROFI_RETV": "1", "ROFI_INFO": "zed.desktop"})
		if code != 0 || out != "" || len(w.launch.ids) != 1 || w.launch.ids[0] != "zed" {
			t.Fatalf("got code %d, output %q, launched %q", code, out, w.launch.ids)
		}
	})

	t.Run("launches by ROFI_INFO alone when two apps share a name", func(t *testing.T) {
		w := newWorld(t, map[string]string{
			"a.desktop": "[Desktop Entry]\nType=Application\nName=Same\nExec=a\n",
			"b.desktop": "[Desktop Entry]\nType=Application\nName=Same\nExec=b\n",
		}, "")

		code, _, _ := pick(t, w, []string{"Same"}, map[string]string{"ROFI_RETV": "1", "ROFI_INFO": "b.desktop"})
		if code != 0 || len(w.launch.ids) != 1 || w.launch.ids[0] != "b" {
			t.Fatalf("got code %d, launched %q, want b", code, w.launch.ids)
		}
	})

	t.Run("accepts --width before the row text rofi appends", func(t *testing.T) {
		w := twoApps(t, "")

		code, _, _ := pick(t, w, []string{"--width", "85", "Zed   Text Editor"}, map[string]string{"ROFI_RETV": "1", "ROFI_INFO": "zed.desktop"})
		if code != 0 || len(w.launch.ids) != 1 {
			t.Fatalf("got code %d, launched %q", code, w.launch.ids)
		}
	})

	t.Run("accepts row text starting with a dash", func(t *testing.T) {
		w := twoApps(t, "")

		code, _, errText := pick(t, w, []string{"--width", "85", "-Example"}, map[string]string{"ROFI_RETV": "1", "ROFI_INFO": "zed.desktop"})
		if code != 0 || len(w.launch.ids) != 1 {
			t.Fatalf("got code %d, stderr %q, launched %q", code, errText, w.launch.ids)
		}
	})

	t.Run("counts the launch in the history", func(t *testing.T) {
		w := twoApps(t, "3 alacritty.desktop\n")

		pick(t, w, []string{"Zed"}, map[string]string{"ROFI_RETV": "1", "ROFI_INFO": "zed.desktop"})
		data, err := os.ReadFile(w.history)
		if err != nil || string(data) != "2 alacritty.desktop\n0 zed.desktop\n" {
			t.Fatalf("got history %q, error %v", data, err)
		}
	})

	t.Run("still launches when the history cannot be written", func(t *testing.T) {
		w := twoApps(t, "")
		w.deps.HistoryPath = filepath.Join(t.TempDir(), "missing", "dir", "rofi3.druncache")

		code, _, _ := pick(t, w, []string{"Zed"}, map[string]string{"ROFI_RETV": "1", "ROFI_INFO": "zed.desktop"})
		if code != 0 || len(w.launch.ids) != 1 {
			t.Fatalf("got code %d, launched %q", code, w.launch.ids)
		}
	})

	t.Run("exits 1 naming the cause when gtk-launch cannot be started", func(t *testing.T) {
		w := twoApps(t, "")
		w.launch.err = errors.New("exec: gtk-launch: not found")

		code, _, errText := pick(t, w, []string{"Zed"}, map[string]string{"ROFI_RETV": "1", "ROFI_INFO": "zed.desktop"})
		if code != 1 || !strings.Contains(errText, "gtk-launch: not found") {
			t.Fatalf("got code %d, stderr %q", code, errText)
		}
	})

	nothing := []struct {
		name string
		env  map[string]string
	}{
		{"launches nothing and prints nothing on a pick with no ROFI_INFO", map[string]string{"ROFI_RETV": "1"}},
		{"launches nothing and prints nothing on a custom entry, ROFI_RETV=2", map[string]string{"ROFI_RETV": "2", "ROFI_INFO": "zed.desktop"}},
		{"launches nothing and prints nothing on a custom keybinding, ROFI_RETV=10", map[string]string{"ROFI_RETV": "10", "ROFI_INFO": "zed.desktop"}},
	}
	for _, c := range nothing {
		t.Run(c.name, func(t *testing.T) {
			w := twoApps(t, "")

			code, out, _ := pick(t, w, []string{"typed text"}, c.env)
			if code != 0 || out != "" || len(w.launch.ids) != 0 {
				t.Fatalf("got code %d, output %q, launched %q", code, out, w.launch.ids)
			}
		})
	}
}
