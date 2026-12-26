package history

import (
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func writeHistory(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "rofi3.druncache")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestRead(t *testing.T) {
	t.Run("returns the ids in the file's order", func(t *testing.T) {
		path := writeHistory(t, "297 Alacritty.desktop\n59 chromium.desktop\n0 zed.desktop\n")

		if got, want := Read(path), []string{"Alacritty.desktop", "chromium.desktop", "zed.desktop"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("treats a missing file as an empty history", func(t *testing.T) {
		if got := Read(filepath.Join(t.TempDir(), "missing")); len(got) != 0 {
			t.Fatalf("got %q, want none", got)
		}
	})

	t.Run("keeps spaces inside an id, as rofi reads to the end of the line", func(t *testing.T) {
		path := writeHistory(t, "15 wine-Programs-Medibang-MediBang Paint Pro.desktop\n")

		if got, want := Read(path), []string{"wine-Programs-Medibang-MediBang Paint Pro.desktop"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	skipped := []struct {
		name string
		text string
	}{
		{"skips an empty line", "\n3 a.desktop\n"},
		{"skips a line whose count does not parse", "many b.desktop\n3 a.desktop\n"},
		{"skips a line with a count and no id", "4\n3 a.desktop\n"},
	}
	for _, c := range skipped {
		t.Run(c.name, func(t *testing.T) {
			if got, want := Read(writeHistory(t, c.text)), []string{"a.desktop"}; !reflect.DeepEqual(got, want) {
				t.Fatalf("got %q, want %q", got, want)
			}
		})
	}
}

func TestRecord(t *testing.T) {
	t.Run("adds 1 to a listed app's count and rewrites the file sorted by count", func(t *testing.T) {
		path := writeHistory(t, "5 a.desktop\n5 b.desktop\n1 c.desktop\n")

		if err := Record(path, "b.desktop"); err != nil {
			t.Fatal(err)
		}
		if got, want := readFile(t, path), "5 b.desktop\n4 a.desktop\n0 c.desktop\n"; got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("adds a new app with a count of 1", func(t *testing.T) {
		path := writeHistory(t, "3 a.desktop\n")

		if err := Record(path, "new.desktop"); err != nil {
			t.Fatal(err)
		}
		if got, want := readFile(t, path), "2 a.desktop\n0 new.desktop\n"; got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("creates a missing file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "rofi3.druncache")

		if err := Record(path, "a.desktop"); err != nil {
			t.Fatal(err)
		}
		if got, want := readFile(t, path), "0 a.desktop\n"; got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("keeps at most 25 lines, dropping the lowest counts", func(t *testing.T) {
		var lines []string
		for i := 30; i > 0; i-- {
			lines = append(lines, strconv.Itoa(i+10)+" app"+strconv.Itoa(i)+".desktop")
		}
		path := writeHistory(t, strings.Join(lines, "\n")+"\n")

		if err := Record(path, "app30.desktop"); err != nil {
			t.Fatal(err)
		}
		got := strings.Split(strings.TrimSuffix(readFile(t, path), "\n"), "\n")
		// The lowest count, app1's 11, comes off every line before the file is cut to 25, as rofi does.
		if len(got) != 25 || got[0] != "30 app30.desktop" || got[24] != "5 app6.desktop" {
			t.Fatalf("got %d lines, first %q, last %q", len(got), got[0], got[len(got)-1])
		}
	})

	t.Run("keeps equal counts in the file's order", func(t *testing.T) {
		path := writeHistory(t, "2 x.desktop\n2 y.desktop\n")

		if err := Record(path, "z.desktop"); err != nil {
			t.Fatal(err)
		}
		if got, want := readFile(t, path), "1 x.desktop\n1 y.desktop\n0 z.desktop\n"; got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("returns an error when the file cannot be written", func(t *testing.T) {
		if err := Record(filepath.Join(t.TempDir(), "missing", "dir", "rofi3.druncache"), "a.desktop"); err == nil {
			t.Fatal("got no error, want one")
		}
	})
	t.Run("returns an error and changes nothing when the file cannot be read", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "rofi3.druncache")
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}

		if err := Record(path, "a.desktop"); err == nil {
			t.Fatal("got no error, want one")
		}
		if left, err := os.ReadDir(filepath.Dir(path)); err != nil || len(left) != 1 {
			t.Fatalf("got %v and %v, want only the unread path", left, err)
		}
	})

	t.Run("replaces the file whole, keeps its mode and leaves nothing beside it", func(t *testing.T) {
		path := writeHistory(t, "3 a.desktop\n")
		if err := os.Chmod(path, 0o600); err != nil {
			t.Fatal(err)
		}
		open, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer open.Close()

		if err := Record(path, "a.desktop"); err != nil {
			t.Fatal(err)
		}
		if before, err := io.ReadAll(open); err != nil || string(before) != "3 a.desktop\n" {
			t.Fatalf("a reader that had the file open got %q and %v", before, err)
		}
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("got %v and %v, want mode 0600", info, err)
		}
		if left, err := os.ReadDir(filepath.Dir(path)); err != nil || len(left) != 1 {
			t.Fatalf("got %v and %v, want only the history", left, err)
		}
	})
}
