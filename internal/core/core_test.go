package core

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/arne/mju/internal/player"
	"github.com/arne/mju/internal/subsonic"
)

func TestModel(t *testing.T) {
	s := Snapshot{
		Rev: 7,
		Album: subsonic.Album{ID: "al", Name: "Currents", Artist: "Tame Impala", Year: 2015, Songs: []subsonic.Song{
			{ID: "s0", Title: "Let It Happen", Duration: 467},
			{ID: "s1", Title: "Nangs", Artist: "Guest", Duration: 107},
		}},
		State: player.State{Index: 1, Paused: true, Position: 12.5},
	}
	m := s.Model()
	if m.State != Paused || m.Track.Title != "Nangs" || m.Track.Artist != "Guest" || m.Track.Duration != 107 || m.Album.Tracks != 2 || m.Elapsed != 12.5 {
		t.Fatalf("%+v %+v %+v", m, m.Album, m.Track)
	}
	if got := m.String(); got != "paused  Nangs · Guest · Currents  0:12 / 1:47" {
		t.Fatal(got)
	}
	s.State.Idle = true
	if m := s.Model(); m.State != Stopped || m.Track != nil || m.String() != "stopped" {
		t.Fatalf("%+v", m)
	}
}

func TestActRejects(t *testing.T) {
	c := &Core{}
	if err := c.Act("dance", nil); !errors.Is(err, ErrUnknownVerb) {
		t.Fatal(err)
	}
	if err := c.Act("seek", json.RawMessage(`{}`)); err == nil {
		t.Fatal("seek with no by or to")
	}
	if err := c.Act("seek", json.RawMessage(`{"by":"x"}`)); err == nil {
		t.Fatal("seek with a string")
	}
}
