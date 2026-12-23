package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/yjt0907/Folio/internal/config"
	"github.com/yjt0907/Folio/internal/notes"
	"github.com/yjt0907/Folio/internal/tui"
)

var version = "0.1.0"

func main() {
	var (
		cwdFile     string
		themeFlag   string
		sshHostFlag string
		showVersion bool
	)

	flag.StringVar(&cwdFile, "cwd-file", "", "Write the final browsed directory to this file on exit (for shell cd integration)")
	flag.StringVar(&themeFlag, "theme", "", "Override color theme (catppuccin, tokyonight, dracula, nord, gruvbox)")
	flag.StringVar(&sshHostFlag, "ssh-host", "", "Override SSH host alias used by the scp command helper")
	flag.BoolVar(&showVersion, "version", false, "Print version and exit")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Folio %s — A lightweight, keyboard-driven terminal file manager\n\n", version)
		fmt.Fprintf(os.Stderr, "Usage:\n  folio [flags] [directory]\n\nFlags:\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if showVersion {
		fmt.Printf("folio %s\n", version)
		return
	}

	startDir, err := resolveStartDir(flag.Args())
	if err != nil {
		fmt.Fprintf(os.Stderr, "folio: %v\n", err)
		os.Exit(1)
	}

	dataDir, err := config.DataDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "folio: failed to resolve data directory: %v\n", err)
		os.Exit(1)
	}

	cfg, err := config.Load(dataDir)
	if err != nil {
		cfg = config.Default()
	}
	if themeFlag != "" {
		cfg.Theme = themeFlag
	}
	if sshHostFlag != "" {
		cfg.SSHHostAlias = sshHostFlag
	}

	store, err := notes.Open(config.DatabasePath(dataDir))
	if err != nil {
		fmt.Fprintf(os.Stderr, "folio: warning: failed to open local database (%v), running without persistence\n", err)
		store = nil
	} else {
		defer store.Close()
	}

	model := tui.New(tui.Options{
		StartDir: startDir,
		DataDir:  dataDir,
		Config:   cfg,
		Store:    store,
		IsSSH:    config.IsSSHSession(),
	})

	prog := tea.NewProgram(model, tea.WithAltScreen(), tea.WithMouseCellMotion())
	finalModel, err := prog.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "folio: runtime error: %v\n", err)
		os.Exit(1)
	}

	if cwdFile != "" {
		if m, ok := finalModel.(*tui.Model); ok {
			if dir, sync := m.FinalDir(); sync && dir != "" {
				_ = os.WriteFile(cwdFile, []byte(dir), 0o600)
			}
		}
	}
}

func resolveStartDir(args []string) (string, error) {
	if len(args) > 0 && args[0] != "" {
		abs, err := filepath.Abs(args[0])
		if err != nil {
			return "", err
		}
		info, err := os.Stat(abs)
		if err != nil {
			return "", fmt.Errorf("cannot access directory %q: %w", abs, err)
		}
		if !info.IsDir() {
			return filepath.Dir(abs), nil
		}
		return abs, nil
	}
	return os.Getwd()
}
