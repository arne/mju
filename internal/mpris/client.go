package mpris

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/godbus/dbus/v5"
)

var ErrNotRunning = errors.New("not running")

// Remote drives a running mju over its MPRIS interface.
type Remote struct {
	conn *dbus.Conn
	obj  dbus.BusObject
}

func Dial() (*Remote, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	var names []string
	if err := conn.BusObject().Call("org.freedesktop.DBus.ListNames", 0).Store(&names); err != nil {
		conn.Close()
		return nil, err
	}
	for _, n := range names {
		if strings.HasPrefix(n, rootIface+".mju.") {
			return &Remote{conn: conn, obj: conn.Object(n, path)}, nil
		}
	}
	conn.Close()
	return nil, ErrNotRunning
}

func (r *Remote) Close() { r.conn.Close() }

func (r *Remote) Quit() error {
	return r.obj.Call(rootIface+".Quit", 0).Err
}

func (r *Remote) Call(method string, args ...any) error {
	return r.obj.Call(playerIface+"."+method, 0, args...).Err
}

type Status struct {
	State    string
	AlbumID  string
	Index    int
	Title    string
	Artist   string
	Album    string
	Position float64
	Length   float64
}

func (r *Remote) Status() (Status, error) {
	var props map[string]dbus.Variant
	err := r.obj.Call("org.freedesktop.DBus.Properties.GetAll", 0, playerIface).Store(&props)
	if err != nil {
		return Status{}, err
	}
	var s Status
	get(props, "PlaybackStatus", &s.State)
	var pos int64
	get(props, "Position", &pos)
	s.Position = float64(pos) / 1e6
	var meta map[string]dbus.Variant
	get(props, "Metadata", &meta)
	get(meta, "xesam:title", &s.Title)
	get(meta, "xesam:album", &s.Album)
	get(meta, "mju:albumId", &s.AlbumID)
	var track dbus.ObjectPath
	get(meta, "mpris:trackid", &track)
	if i := strings.LastIndex(string(track), "/"); i >= 0 {
		s.Index, _ = strconv.Atoi(string(track)[i+1:])
	}
	var artists []string
	get(meta, "xesam:artist", &artists)
	s.Artist = strings.Join(artists, ", ")
	var length int64
	get(meta, "mpris:length", &length)
	s.Length = float64(length) / 1e6
	return s, nil
}

func get(m map[string]dbus.Variant, key string, dst any) {
	if v, ok := m[key]; ok && v.Value() != nil {
		_ = v.Store(dst)
	}
}

func (s Status) String() string {
	if s.State == "Stopped" || s.Title == "" {
		return "stopped"
	}
	return fmt.Sprintf("%s  %s · %s · %s  %s / %s",
		strings.ToLower(s.State), s.Title, s.Artist, s.Album, clock(s.Position), clock(s.Length))
}

func clock(sec float64) string {
	t := int(max(sec, 0))
	return fmt.Sprintf("%d:%02d", t/60, t%60)
}
