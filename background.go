package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/arne/mju/internal/config"
	"github.com/arne/mju/internal/core"
	"github.com/arne/mju/internal/mpris"
	"github.com/arne/mju/internal/player"
	"github.com/arne/mju/internal/subsonic"
	"github.com/arne/mju/internal/ui"
)

// handOff starts mju in the background, in a unit of its own so that the
// terminal going away doesn't take it along. It picks up from resume.json.
func handOff() {
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "mju: playing on in the background:", err)
		return
	}
	args := []string{"--user", "--collect", "--quiet", "--unit=mju-background-" + fmt.Sprint(os.Getpid())}
	if flags := os.Getenv("MJU_MPV_FLAGS"); flags != "" {
		args = append(args, "--setenv=MJU_MPV_FLAGS="+flags)
	}
	args = append(args, exe, "background")
	if exec.Command("systemd-run", args...).Run() == nil {
		return
	}
	cmd := exec.Command(exe, "background")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "mju: playing on in the background:", err)
		return
	}
	_ = cmd.Process.Release()
}

// background plays on from resume.json with no UI, for media keys and the
// API, until a UI takes over, playback stops, or it is told to end.
func background() error {
	lock, err := waitForLock(5 * time.Second)
	if err != nil {
		return err
	}
	defer lock.Close()
	r := loadResume()
	if r == nil {
		return nil
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	client := subsonic.New(cfg.Server, cfg.Username, cfg.Password)
	p, err := player.Start()
	if err != nil {
		return err
	}
	defer p.Close()
	k := core.New(client, p)

	done := make(chan struct{}, 1)
	end := func() {
		select {
		case done <- struct{}{}:
		default:
		}
	}
	mp, err := mpris.Start(k, end)
	if err != nil {
		return err
	}
	defer mp.Close()

	args, _ := json.Marshal(map[string]any{"album": r.AlbumID, "track": r.Index, "position": r.Position, "paused": r.Paused})
	if err := k.Act("play", args); err != nil {
		return err
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGHUP, syscall.SIGTERM, syscall.SIGINT)
	ch, stop := k.Watch()
	defer stop()
	var idle <-chan time.Time
	started := false
	for {
		select {
		case snap := <-ch:
			if _, ok := snap.Song(); ok {
				started, idle = true, nil
			} else if started && idle == nil {
				idle = time.After(3 * time.Second)
			}
		case <-idle:
			return saveResume(nil)
		case <-done:
			return saveResume(resumeOf(k.Snapshot()))
		case <-sig:
			return saveResume(resumeOf(k.Snapshot()))
		}
	}
}

func resumeOf(s core.Snapshot) *ui.Resume {
	if _, ok := s.Song(); !ok {
		return nil
	}
	return &ui.Resume{AlbumID: s.Album.ID, Index: s.State.Index, Position: s.State.Position, Paused: s.State.Paused}
}

func waitForLock(within time.Duration) (*os.File, error) {
	deadline := time.Now().Add(within)
	for {
		lock, err := config.Lock()
		if err == nil || !errors.Is(err, config.ErrRunning) || time.Now().After(deadline) {
			return lock, err
		}
		time.Sleep(100 * time.Millisecond)
	}
}
