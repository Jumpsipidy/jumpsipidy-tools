package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"
)

var version = "dev" // set by the release build

func logPath() string { return filepath.Join(configDir(), "jumpsipidy.log") }

func main() {
	flag.BoolVar(&dryRun, "dry-run", false, "show everything, change nothing (fake progress)")
	showVersion := flag.Bool("version", false, "print version")
	flag.Parse()
	if *showVersion {
		fmt.Println("jumpsipidy tools", version)
		return
	}
	if f, err := os.OpenFile(logPath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		logFile = f
		defer f.Close()
	}
	loadSettings()
	logf("---- jumpsipidy tools %s started (dry-run=%v)", version, dryRun)
	p := tea.NewProgram(newModel(), tea.WithAltScreen(), tea.WithMouseCellMotion())
	_, err := p.Run()
	cancelApp()
	if err != nil {
		fmt.Fprintln(os.Stderr, "jumpsipidy:", err)
		os.Exit(1)
	}
	fmt.Println("bye from jumpsipidy tools ✦  log:", logPath())
}
