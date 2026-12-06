package rows

import (
	"html"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Dims with opacity, never a color, so the highlighted row's white text shows through; rofi cannot recolor markup.
const DimAlpha = "59%"

type Row struct {
	Name    string
	Generic string
	Icon    string
	ID      string
}

// Sets rofi's prompt and turns on markup, one script-mode option per line.
func Header() string {
	return "\x00prompt\x1fapps\n\x00markup-rows\x1ftrue\n"
}

// Joins a row's options after one NUL with unit separators between keys and values, as rofi-script(5) reads them.
func options(row Row) string {
	opts := "\x00"
	if row.Icon != "" {
		opts += "icon\x1f" + row.Icon + "\x1f"
	}
	return opts + "info\x1f" + row.ID
}

// Matches a trailing parenthesised tag after any Unicode space, capturing the name before it and the tag without its parentheses.
var tagPattern = regexp.MustCompile(`^(.*?)[\s\p{Z}\x0b\x1c-\x1f\x{85}]*\(([^()]*)\)[\s\p{Z}\x0b\x1c-\x1f\x{85}]*$`)

func SplitTag(name string) (string, string) {
	match := tagPattern.FindStringSubmatch(name)
	if match == nil {
		return name, ""
	}
	return match[1], match[2]
}

func dim(text string) string {
	if text == "" {
		return ""
	}
	return "<span fgalpha='" + DimAlpha + "'><i>" + html.EscapeString(text) + "</i></span>"
}

// Turns the bytes rofi's script mode splits on into spaces, so a decoded newline in a name never splits one app into two rows.
var delimiters = strings.NewReplacer("\n", " ", "\r", " ", "\x00", " ", "\x1f", " ")

// Leaves out an app whose desktop id holds a byte rofi splits on, since changing the id would launch another app.
func Layout(all []Row, width int) []string {
	var rows []Row
	for _, row := range all {
		if strings.ContainsAny(row.ID, "\n\r\x00\x1f") {
			continue
		}
		rows = append(rows, Row{Name: delimiters.Replace(row.Name), Generic: delimiters.Replace(row.Generic), Icon: delimiters.Replace(row.Icon), ID: row.ID})
	}
	type split struct{ name, tag, generic, options string }
	splits := make([]split, len(rows))
	nameWidth := 0
	for i, row := range rows {
		name, tag := SplitTag(row.Name)
		splits[i] = split{name, tag, row.Generic, options(row)}
		nameWidth = max(nameWidth, utf8.RuneCountInString(name))
	}
	// The tag column starts two cells past the longest name, so every tag lines up.
	nameWidth += 2

	lines := make([]string, len(splits))
	for i, s := range splits {
		left := html.EscapeString(s.name) + strings.Repeat(" ", nameWidth-utf8.RuneCountInString(s.name)) + dim(s.tag)
		if s.generic == "" {
			lines[i] = left + s.options
			continue
		}
		gap := width - nameWidth - utf8.RuneCountInString(s.tag) - utf8.RuneCountInString(s.generic)
		lines[i] = left + strings.Repeat(" ", max(gap, 1)) + dim(s.generic) + s.options
	}
	return lines
}
