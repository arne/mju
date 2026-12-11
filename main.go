package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arne/mju/internal/config"
	"github.com/arne/mju/internal/mpris"
	"github.com/arne/mju/internal/player"
	"github.com/arne/mju/internal/subsonic"
	"github.com/arne/mju/internal/theme"
	"github.com/arne/mju/internal/ui"
)

var version = "dev"

func main() {
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println("mju", version)
		return
	}
	if flag.NArg() > 0 {
		if err := remote(flag.Args()); err != nil {
			fmt.Fprintln(os.Stderr, "mju:", err)
			os.Exit(1)
		}
		return
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "mju:", err)
		os.Exit(1)
	}
}

func run() error {
	lock, err := config.Lock()
	if err != nil {
		return err
	}
	defer lock.Close()

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	client := subsonic.New(cfg.Server, cfg.Username, cfg.Password)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Ping(ctx); err != nil {
		return fmt.Errorf("server: %w", err)
	}

	p, err := player.Start()
	if err != nil {
		return err
	}
	defer p.Close()

	mp, err := mpris.Start(p)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mju: media keys disabled:", err)
		mp = nil
	} else {
		defer mp.Close()
	}

	_, err = tea.NewProgram(ui.New(client, p, mp, theme.Load())).Run()
	return err
}
