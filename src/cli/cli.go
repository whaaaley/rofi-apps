package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/whaaaley/rofi-apps/src/desktop"
	"github.com/whaaaley/rofi-apps/src/history"
	"github.com/whaaaley/rofi-apps/src/rows"
)

const usage = "usage: rofi-apps [--width <cells>]"

type Launch func(id string) error

type Deps struct {
	DataDirs    []string
	HistoryPath string
	Filter      desktop.Filter
	Launch      Launch
}

func Run(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	home, _ := os.UserHomeDir()
	cache := getenv("XDG_CACHE_HOME")
	if cache == "" {
		cache = filepath.Join(home, ".cache")
	}
	deps := Deps{
		DataDirs:    desktop.DataDirs(getenv, home),
		HistoryPath: filepath.Join(cache, "rofi3.druncache"),
		Filter:      desktop.Filter{Desktops: currentDesktops(getenv), Executable: executable},
		Launch:      gtkLaunch,
	}
	return run(args, getenv, stdout, stderr, deps)
}

func run(args []string, getenv func(string) string, stdout, stderr io.Writer, deps Deps) int {
	retv := getenv("ROFI_RETV")
	picked := retv != "" && retv != "0"
	// rofi appends the picked row's text as the last argument, which may start with a dash, so it never reaches the flags.
	if picked && len(args) > 0 {
		args = args[:len(args)-1]
	}

	flags := flag.NewFlagSet("rofi-apps", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	width := flags.Int("width", 82, "")
	if err := flags.Parse(args); err != nil || flags.NArg() > 0 || *width < 1 {
		fmt.Fprintln(stderr, usage)
		return 2
	}

	if picked {
		return launch(retv, getenv("ROFI_INFO"), stderr, deps)
	}

	apps := desktop.Find(deps.DataDirs, deps.Filter)
	desktop.Sort(apps, history.Read(deps.HistoryPath))
	menuRows := make([]rows.Row, len(apps))
	for i, app := range apps {
		menuRows[i] = rows.Row{Name: app.Name, Generic: app.Generic, Icon: app.Icon, ID: app.ID}
	}
	fmt.Fprint(stdout, rows.Header())
	for _, line := range rows.Layout(menuRows, *width) {
		fmt.Fprintln(stdout, line)
	}
	return 0
}

// Launches only a picked row, ROFI_RETV=1 with its id; custom entries and keybindings launch nothing.
func launch(retv, id string, stderr io.Writer, deps Deps) int {
	if retv != "1" || id == "" {
		return 0
	}
	// A history that cannot be written still launches the app, so the error is dropped.
	_ = history.Record(deps.HistoryPath, id)
	if err := deps.Launch(strings.TrimSuffix(id, ".desktop")); err != nil {
		fmt.Fprintf(stderr, "rofi-apps: cannot start gtk-launch: %v\n", err)
		return 1
	}
	return 0
}

func currentDesktops(getenv func(string) string) []string {
	var desktops []string
	for _, d := range strings.Split(getenv("XDG_CURRENT_DESKTOP"), ":") {
		if d != "" {
			desktops = append(desktops, d)
		}
	}
	return desktops
}

func executable(path string) bool {
	if filepath.IsAbs(path) {
		info, err := os.Stat(path)
		return err == nil && !info.IsDir() && info.Mode()&0o111 != 0
	}
	_, err := exec.LookPath(path)
	return err == nil
}

func gtkLaunch(id string) error {
	cmd := exec.Command("gtk-launch", id)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
