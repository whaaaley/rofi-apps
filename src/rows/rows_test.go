package rows

import (
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

var markupPattern = regexp.MustCompile(`<[^>]*>`)

func plain(row string) string {
	markup, _, _ := strings.Cut(row, "\x00")
	text := markupPattern.ReplaceAllString(markup, "")
	return strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&#39;", "'", "&quot;", `"`).Replace(text)
}

func TestSplitTag(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		wantName string
		wantTag  string
	}{
		{"splits a trailing parenthesised tag", "Zed Font Size (Script)", "Zed Font Size", "Script"},
		{"keeps a name with no parentheses whole", "Alacritty", "Alacritty", ""},
		{"keeps a name whose parentheses are not at the end whole", "Foo (Bar) Baz", "Foo (Bar) Baz", ""},
		{"splits only the last of several parenthesised parts", "Tool (beta) (Nix)", "Tool (beta)", "Nix"},
		{"keeps spaces inside the tag", "ImageMagick (color depth=q16)", "ImageMagick", "color depth=q16"},
		{"trims space after the tag", "Discord (Vesktop) ", "Discord", "Vesktop"},
		{"keeps nested parentheses whole", "Odd (a (b))", "Odd (a (b))", ""},
		{"splits a tag after a non-breaking space", "Editor (Tag)", "Editor", "Tag"},
		{"splits a tag after a vertical tab, as Python's whitespace does", "Editor\v(Tag)", "Editor", "Tag"},
		{"splits a tag after a unit separator, as Python's whitespace does", "Editor\x1f(Tag)", "Editor", "Tag"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			name, tag := SplitTag(c.input)
			if name != c.wantName || tag != c.wantTag {
				t.Fatalf("got %q, %q, want %q, %q", name, tag, c.wantName, c.wantTag)
			}
		})
	}
}

func TestHeader(t *testing.T) {
	t.Run("sets the prompt to apps and turns on markup rows, one option per line", func(t *testing.T) {
		if got, want := Header(), "\x00prompt\x1fapps\n\x00markup-rows\x1ftrue\n"; got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
}

func TestRowOptions(t *testing.T) {
	t.Run("ends a row with an icon in one NUL, then the icon and info pairs joined by unit separators", func(t *testing.T) {
		got := Layout([]Row{{Name: "Zed", Icon: "zed", ID: "dev.zed.Zed.desktop"}}, 20)

		if want := "Zed  \x00icon\x1fzed\x1finfo\x1fdev.zed.Zed.desktop"; got[0] != want {
			t.Fatalf("got %q, want %q", got[0], want)
		}
	})

	t.Run("ends a row without an icon in one NUL, then the info pair alone", func(t *testing.T) {
		got := Layout([]Row{{Name: "Zed", ID: "dev.zed.Zed.desktop"}}, 20)

		if want := "Zed  \x00info\x1fdev.zed.Zed.desktop"; got[0] != want {
			t.Fatalf("got %q, want %q", got[0], want)
		}
	})

	t.Run("keeps an app with newlines or separators in its fields to one row", func(t *testing.T) {
		got := Layout([]Row{{Name: "Foo\nBar", Generic: "Gen\r\x1fric", Icon: "ic\x00on", ID: "app.desktop"}}, 40)

		if len(got) != 1 || strings.ContainsAny(got[0], "\n\r") || strings.Count(got[0], "\x00") != 1 || !strings.HasSuffix(got[0], "\x00icon\x1fic on\x1finfo\x1fapp.desktop") || !strings.HasPrefix(got[0], "Foo Bar") {
			t.Fatalf("got %q", got)
		}
	})

	t.Run("leaves out an app whose desktop id holds a newline, rather than change the id it launches", func(t *testing.T) {
		got := Layout([]Row{{Name: "Odd", ID: "foo\nbar.desktop"}, {Name: "Fine", ID: "fine.desktop"}}, 40)

		if len(got) != 1 || !strings.HasSuffix(got[0], "\x00info\x1ffine.desktop") {
			t.Fatalf("got %q, want only Fine", got)
		}
	})

	t.Run("puts exactly one NUL in every row", func(t *testing.T) {
		got := Layout([]Row{{Name: "Discord (Vesktop)", Generic: "Internet Messenger", Icon: "discord", ID: "vesktop.desktop"}}, 60)

		if n := strings.Count(got[0], "\x00"); n != 1 {
			t.Fatalf("row %q holds %d NULs, want 1", got[0], n)
		}
	})
}

func TestLayout(t *testing.T) {
	t.Run("returns one row per app in the given order", func(t *testing.T) {
		got := Layout([]Row{{Name: "B"}, {Name: "A"}}, 40)

		if len(got) != 2 || !strings.HasPrefix(plain(got[0]), "B") || !strings.HasPrefix(plain(got[1]), "A") {
			t.Fatalf("got %q", got)
		}
	})

	t.Run("ends every generic name at the width", func(t *testing.T) {
		got := Layout([]Row{{Name: "Alacritty", Generic: "Terminal"}, {Name: "Calculator (Nix)", Generic: "Calculator"}}, 40)

		if len(got) != 2 {
			t.Fatalf("got %d rows, want 2", len(got))
		}
		for _, row := range got {
			if n := utf8.RuneCountInString(plain(row)); n != 40 {
				t.Fatalf("row %q is %d characters, want 40", plain(row), n)
			}
		}
	})

	t.Run("starts every tag two characters past the longest name", func(t *testing.T) {
		got := Layout([]Row{{Name: "Audio Output Switcher (Script)", Generic: "Audio Manager"}, {Name: "Calculator (Nix)", Generic: "Calculator"}}, 60)

		if len(got) != 2 {
			t.Fatalf("got %d rows, want 2", len(got))
		}
		for _, row := range got {
			text := plain(row)
			tagStart := len("Audio Output Switcher") + 2
			if strings.TrimSpace(text[:tagStart]) == "" || text[tagStart-1] != ' ' || text[tagStart] == ' ' {
				t.Fatalf("row %q does not start its tag at column %d", text, tagStart)
			}
		}
	})

	t.Run("counts characters, not bytes, when padding", func(t *testing.T) {
		got := Layout([]Row{{Name: "Café", Generic: "Coffee"}}, 20)

		if n := utf8.RuneCountInString(plain(got[0])); n != 20 {
			t.Fatalf("row %q is %d characters, want 20", plain(got[0]), n)
		}
	})

	t.Run("keeps one space before a generic name that does not fit", func(t *testing.T) {
		got := Layout([]Row{{Name: "A Very Long Application Name", Generic: "Generic"}}, 10)

		if text := strings.TrimRight(plain(got[0]), " "); !strings.HasPrefix(text, "A Very Long Application Name ") || !strings.HasSuffix(text, " Generic") {
			t.Fatalf("got %q, want the name, then the generic name after a space", text)
		}
	})

	t.Run("leaves the generic column empty for an app without one", func(t *testing.T) {
		got := Layout([]Row{{Name: "JS Paint"}}, 40)

		if strings.TrimRight(plain(got[0]), " ") != "JS Paint" {
			t.Fatalf("got %q", plain(got[0]))
		}
	})

	t.Run("shows the tag and generic name italic at 59% opacity", func(t *testing.T) {
		got := Layout([]Row{{Name: "Discord (Vesktop)", Generic: "Internet Messenger"}}, 60)

		for _, part := range []string{"Vesktop", "Internet Messenger"} {
			if !strings.Contains(got[0], "<span fgalpha='59%'><i>"+part+"</i></span>") {
				t.Fatalf("row %q does not show %q at 59%% opacity and italic", got[0], part)
			}
		}
	})

	t.Run("sets no fixed color, so the highlighted row's text color shows through", func(t *testing.T) {
		got := Layout([]Row{{Name: "Discord (Vesktop)", Generic: "Internet Messenger"}}, 60)

		if strings.Contains(got[0], "foreground=") || strings.Contains(got[0], "color=") {
			t.Fatalf("row %q sets a fixed color", got[0])
		}
	})

	t.Run("escapes markup characters in every column", func(t *testing.T) {
		got := Layout([]Row{{Name: "Tom & Jerry <TV> (A&B)", Generic: "Fish & Chips"}}, 60)

		if strings.Contains(markupPattern.ReplaceAllString(got[0], ""), "&J") || !strings.Contains(got[0], "Tom &amp; Jerry &lt;TV&gt;") || !strings.Contains(got[0], "A&amp;B") || !strings.Contains(got[0], "Fish &amp; Chips") {
			t.Fatalf("got %q", got[0])
		}
	})
}
