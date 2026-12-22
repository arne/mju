package mpris

import (
	"encoding/json"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"

	"github.com/arne/mju/internal/core"
)

const (
	apiPath  = "/no/azf/mju"
	apiIface = "no.azf.mju.Core"
)

// api is mju's own interface: the model as JSON, actions in, Changed out.
type api struct{ k *core.Core }

func (a api) Get() (string, *dbus.Error) {
	b, err := json.Marshal(a.k.Model())
	if err != nil {
		return "", dbus.MakeFailedError(err)
	}
	return string(b), nil
}

func (a api) Act(verb, args string) *dbus.Error {
	if err := a.k.Act(verb, json.RawMessage(args)); err != nil {
		return dbus.MakeFailedError(err)
	}
	return nil
}

func (a api) Verbs() ([][]string, *dbus.Error) {
	var vs [][]string
	for _, v := range core.Verbs {
		vs = append(vs, []string{v.Name, v.Args})
	}
	return vs, nil
}

func (s *Server) exportAPI(k *core.Core) error {
	if err := s.conn.Export(api{k}, apiPath, apiIface); err != nil {
		return err
	}
	node := &introspect.Node{
		Name: apiPath,
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			{
				Name:    apiIface,
				Methods: introspect.Methods(api{k}),
				Signals: []introspect.Signal{{Name: "Changed", Args: []introspect.Arg{{Name: "model", Type: "s"}}}},
			},
		},
	}
	return s.conn.Export(introspect.NewIntrospectable(node), apiPath, "org.freedesktop.DBus.Introspectable")
}

// follow mirrors the core's model onto the MPRIS properties and the Changed signal.
func (s *Server) follow(k *core.Core) {
	ch, stop := k.Watch()
	s.stop = stop
	go func() {
		var prev core.Model
		for snap := range ch {
			m := snap.Model()
			if same(prev, m) {
				continue
			}
			s.publish(k, prev, m)
			if b, err := json.Marshal(m); err == nil {
				_ = s.conn.Emit(apiPath, apiIface+".Changed", string(b))
			}
			prev = m
		}
	}()
}

func (s *Server) publish(k *core.Core, prev, m core.Model) {
	if trackKey(prev) != trackKey(m) {
		if m.Track == nil {
			s.SetTrack(nil, false, false)
		} else {
			s.SetTrack(&Track{
				Index:   m.Track.Index,
				AlbumID: m.Album.ID,
				Title:   m.Track.Title,
				Artist:  m.Track.Artist,
				Album:   m.Album.Title,
				Length:  m.Track.Duration,
				ArtURL:  k.CoverURL(m.Album.Cover),
			}, m.Track.Index < m.Album.Tracks-1, m.Track.Index > 0)
		}
	}
	status := map[string]string{core.Playing: "Playing", core.Paused: "Paused", core.Stopped: "Stopped"}[m.State]
	s.SetStatus(status)
	s.SetPosition(m.Elapsed)
}

func same(a, b core.Model) bool {
	a.Rev, b.Rev = 0, 0
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}

type key struct {
	album, track string
	index        int
	duration     float64
}

func trackKey(m core.Model) key {
	if m.Track == nil {
		return key{index: -1}
	}
	return key{m.Album.ID, m.Track.ID, m.Track.Index, m.Track.Duration}
}
