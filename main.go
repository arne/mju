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
	if flag.NArg() == 1 && flag.Arg(0) == "background" {
		if err := background(); err != nil {
			fmt.Fprintln(os.Stderr, "mju:", err)
			os.Exit(1)
		}
		return
	}
	if flag.NArg() == 1 && flag.Arg(0) == "resume" {
		start(true)
		return
	}
	if flag.NArg() > 0 {
		if err := remote(flag.Args()); err != nil {
			fmt.Fprintln(os.Stderr, "mju:", err)
			os.Exit(1)
		}
		return
	}
	start(false)
}

func start(resumeLast bool) {
	keep, err := run(resumeLast)
	if keep {
		handOff()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "mju:", err)
		os.Exit(1)
	}
}

// run is the player with its UI. keep is true when the UI went (q, or its
// terminal hung up) with something loaded: playback goes on in the background.
func run(resumeLast bool) (keep bool, err error) {
	lock, err := config.Lock()
	var resume *ui.Resume
	if errors.Is(err, config.ErrRunning) {
		resume, lock, err = takeOver()
	} else if err == nil && resumeLast {
		resume = loadResume()
	}
	if err != nil {
		return false, err
	}
	defer lock.Close()

	cfg, err := config.Load()
	if err != nil {
		return false, err
	}
	client := subsonic.New(cfg.Server, cfg.Username, cfg.Password)
	if err := waitForServer(client, cfg.Server); err != nil {
		return false, fmt.Errorf("server: %w", err)
	}

	p, err := player.Start()
	if err != nil {
		return false, err
	}
	defer p.Close()

	var prog atomic.Pointer[tea.Program]
	var takenOver, terminated atomic.Bool
	quit := func() {
		if p := prog.Load(); p != nil {
			p.Quit()
		}
	}
	takeOverQuit := func() {
		takenOver.Store(true)
		quit()
	}

	k := core.New(client, p)
	mp, err := mpris.Start(k, takeOverQuit)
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
		s := <-sig
		signalled.Store(true)
		terminated.Store(s == syscall.SIGTERM)
		quit()
	}()

	reportResume()
	prog.Store(tea.NewProgram(ui.New(client, k, theme.Load(), resume)))
	final, err := prog.Load().Run()
	fmt.Fprint(os.Stdout, ui.StatusClear)
	if !signalled.Load() {
		clearResume()
	}
	var playing *ui.Resume
	if m, ok := final.(*ui.Model); ok {
		playing = m.Playing()
		if serr := saveResume(playing); serr != nil {
			fmt.Fprintln(os.Stderr, "mju: saving where playback was:", serr)
		}
	}
	keep = playing != nil && err == nil && !takenOver.Load() && !terminated.Load()
	return keep, err
}

// waitForServer pings the server, and keeps trying for a minute while it
// can't be reached, as right after boot, when its name may not resolve yet.
func waitForServer(client *subsonic.Client, server string) error {
	deadline := time.Now().Add(time.Minute)
	said := false
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := client.Ping(ctx)
		cancel()
		if err == nil || !subsonic.Unreachable(err) || time.Now().After(deadline) {
			return err
		}
		if !said {
			fmt.Fprintf(os.Stderr, "mju: waiting for %s…\n", server)
			said = true
		}
		time.Sleep(2 * time.Second)
	}
}
