package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arne/mju/internal/config"
	"github.com/arne/mju/internal/core"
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
	if flag.NArg() == 1 && flag.Arg(0) == "resume" {
		if err := run(true); err != nil {
			fmt.Fprintln(os.Stderr, "mju:", err)
			os.Exit(1)
		}
		return
	}
	if flag.NArg() > 0 {
		if err := remote(flag.Args()); err != nil {
			fmt.Fprintln(os.Stderr, "mju:", err)
			os.Exit(1)
		}
		return
	}
	if err := run(false); err != nil {
		fmt.Fprintln(os.Stderr, "mju:", err)
		os.Exit(1)
	}
}

func run(resumeLast bool) error {
	lock, err := config.Lock()
	var resume *ui.Resume
	if errors.Is(err, config.ErrRunning) {
		resume, lock, err = takeOver()
	} else if err == nil && resumeLast {
		resume = loadResume()
	}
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

	var prog atomic.Pointer[tea.Program]
	quit := func() {
		if p := prog.Load(); p != nil {
			p.Quit()
		}
	}

	k := core.New(client, p)
	mp, err := mpris.Start(k, quit)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mju: media keys disabled:", err)
		mp = nil
	} else {
		defer mp.Close()
	}

	var signalled atomic.Bool
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGHUP, syscall.SIGTERM)
	go func() {
		<-sig
		signalled.Store(true)
		quit()
	}()

	reportResume()
	prog.Store(tea.NewProgram(ui.New(client, k, theme.Load(), resume)))
	final, err := prog.Load().Run()
	fmt.Fprint(os.Stdout, ui.StatusClear)
	if !signalled.Load() {
		clearResume()
	}
	if m, ok := final.(*ui.Model); ok {
		if serr := saveResume(m.Playing()); serr != nil {
			fmt.Fprintln(os.Stderr, "mju: saving where playback was:", serr)
		}
	}
	return err
}
