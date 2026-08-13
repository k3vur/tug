package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/k3vur/tug/internal/app"
	"github.com/k3vur/tug/internal/docker"
	"github.com/k3vur/tug/internal/ui"
	"github.com/k3vur/tug/internal/version"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %s\n", err)
		os.Exit(1)
	}
}

func run() error {
	dockerHost := flag.String("docker-host", "", "Docker daemon host (overrides DOCKER_HOST)")
	showVersion := flag.Bool("version", false, "Print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("docker-tui %s (%s) built %s\n", version.Version, version.Commit, version.Date)
		return nil
	}

	// Check for NO_COLOR / TERM=dumb and adjust styles accordingly
	ui.InitStyles()

	client, err := docker.NewClient(*dockerHost)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()

	model := app.NewModel(client)
	p := tea.NewProgram(model,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)

	_, err = p.Run()
	return err
}
