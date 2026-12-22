package mpris

import (
	"fmt"
	"os"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"

	"github.com/arne/mju/internal/core"
)

const (
	path        = "/org/mpris/MediaPlayer2"
	rootIface   = "org.mpris.MediaPlayer2"
	playerIface = "org.mpris.MediaPlayer2.Player"
)

// Controller is what MPRIS clients (media keys, playerctl) can drive.
type Controller interface {
	TogglePause()
	SetPause(bool)
	Next()
	Prev()
	Stop()
	Seek(sec float64)
	SeekTo(sec float64)
}

type Track struct {
	Index   int
	AlbumID string
	Title   string
	Artist  string
	Album   string
	Length  float64
	ArtURL  string
}

type Server struct {
	conn  *dbus.Conn
	props *prop.Properties
	ctl   Controller
	stop  func()
}

type root struct{ quit func() }

func (root) Raise() *dbus.Error { return nil }
func (r root) Quit() *dbus.Error {
	if r.quit != nil {
		r.quit()
	}
	return nil
}

type player struct{ s *Server }

func (p player) Next() *dbus.Error          { p.s.ctl.Next(); return nil }
func (p player) Previous() *dbus.Error      { p.s.ctl.Prev(); return nil }
func (p player) Pause() *dbus.Error         { p.s.ctl.SetPause(true); return nil }
func (p player) Play() *dbus.Error          { p.s.ctl.SetPause(false); return nil }
func (p player) PlayPause() *dbus.Error     { p.s.ctl.TogglePause(); return nil }
func (p player) Stop() *dbus.Error          { p.s.ctl.Stop(); return nil }
func (p player) OpenUri(string) *dbus.Error { return nil }

func (p player) SeekBy(offset int64) *dbus.Error {
	p.s.ctl.Seek(float64(offset) / 1e6)
	return nil
}

func (p player) SetPosition(_ dbus.ObjectPath, pos int64) *dbus.Error {
	p.s.ctl.SeekTo(float64(pos) / 1e6)
	return nil
}

// Start registers on the session bus and follows k; quit is called when a client asks mju to quit.
func Start(k *core.Core, quit func()) (*Server, error) {
	var ctl Controller = k
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	s := &Server{conn: conn, ctl: ctl}

	if err := conn.Export(root{quit: quit}, path, rootIface); err != nil {
		conn.Close()
		return nil, err
	}
	if err := conn.ExportWithMap(player{s}, map[string]string{"SeekBy": "Seek"}, path, playerIface); err != nil {
		conn.Close()
		return nil, err
	}

	ro := func(v any) *prop.Prop { return &prop.Prop{Value: v, Emit: prop.EmitTrue} }
	props, err := prop.Export(conn, path, prop.Map{
		rootIface: {
			"CanQuit":             ro(true),
			"CanRaise":            ro(false),
			"HasTrackList":        ro(false),
			"Identity":            ro("mju"),
			"SupportedUriSchemes": ro([]string{}),
			"SupportedMimeTypes":  ro([]string{}),
		},
		playerIface: {
			"PlaybackStatus": ro("Stopped"),
			"Rate":           ro(1.0),
			"MinimumRate":    ro(1.0),
			"MaximumRate":    ro(1.0),
			"Volume":         ro(1.0),
			"Metadata":       ro(map[string]dbus.Variant{}),
			"Position":       {Value: int64(0), Emit: prop.EmitFalse},
			"CanGoNext":      ro(false),
			"CanGoPrevious":  ro(false),
			"CanPlay":        ro(false),
			"CanPause":       ro(false),
			"CanSeek":        ro(false),
			"CanControl":     {Value: true, Emit: prop.EmitConst},
		},
	})
	if err != nil {
		conn.Close()
		return nil, err
	}
	s.props = props

	node := &introspect.Node{
		Name: path,
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			prop.IntrospectData,
			{Name: rootIface, Methods: introspect.Methods(root{quit: quit}), Properties: props.Introspection(rootIface)},
			{Name: playerIface, Methods: playerMethods(s), Properties: props.Introspection(playerIface)},
		},
	}
	if err := conn.Export(introspect.NewIntrospectable(node), path, "org.freedesktop.DBus.Introspectable"); err != nil {
		conn.Close()
		return nil, err
	}

	name := fmt.Sprintf("org.mpris.MediaPlayer2.mju.instance%d", os.Getpid())
	reply, err := conn.RequestName(name, dbus.NameFlagDoNotQueue)
	if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		conn.Close()
		return nil, fmt.Errorf("claim %s on session bus: %v", name, err)
	}
	if err := s.exportAPI(k); err != nil {
		conn.Close()
		return nil, err
	}
	s.follow(k)
	return s, nil
}

func playerMethods(s *Server) []introspect.Method {
	ms := introspect.Methods(player{s})
	for i := range ms {
		if ms[i].Name == "SeekBy" {
			ms[i].Name = "Seek"
		}
	}
	return ms
}

// SetTrack publishes the current track; nil means nothing is loaded.
func (s *Server) SetTrack(t *Track, hasNext, hasPrev bool) {
	meta := map[string]dbus.Variant{}
	if t != nil {
		meta["mpris:trackid"] = dbus.MakeVariant(dbus.ObjectPath(fmt.Sprintf("/org/mpris/MediaPlayer2/mju/track/%d", t.Index)))
		meta["xesam:title"] = dbus.MakeVariant(t.Title)
		meta["xesam:artist"] = dbus.MakeVariant([]string{t.Artist})
		meta["xesam:album"] = dbus.MakeVariant(t.Album)
		meta["mju:albumId"] = dbus.MakeVariant(t.AlbumID)
		meta["mpris:length"] = dbus.MakeVariant(int64(t.Length * 1e6))
		if t.ArtURL != "" {
			meta["mpris:artUrl"] = dbus.MakeVariant(t.ArtURL)
		}
	}
	loaded := t != nil
	s.props.SetMust(playerIface, "Metadata", meta)
	s.props.SetMust(playerIface, "CanPlay", loaded)
	s.props.SetMust(playerIface, "CanPause", loaded)
	s.props.SetMust(playerIface, "CanSeek", loaded)
	s.props.SetMust(playerIface, "CanGoNext", hasNext)
	s.props.SetMust(playerIface, "CanGoPrevious", hasPrev)
}

// SetStatus takes "Playing", "Paused" or "Stopped".
func (s *Server) SetStatus(status string) {
	s.props.SetMust(playerIface, "PlaybackStatus", status)
}

func (s *Server) SetPosition(sec float64) {
	s.props.SetMust(playerIface, "Position", int64(sec*1e6))
}

func (s *Server) Seeked(sec float64) {
	_ = s.conn.Emit(path, playerIface+".Seeked", int64(sec*1e6))
}

func (s *Server) Close() {
	if s.stop != nil {
		s.stop()
	}
	_ = s.conn.Close()
}
