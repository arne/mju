package subsonic

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const apiVersion = "1.16.1"

type Client struct {
	base     string
	user     string
	password string
	http     *http.Client
}

func New(server, user, password string) *Client {
	return &Client{
		base:     strings.TrimRight(server, "/"),
		user:     user,
		password: password,
		http:     &http.Client{Timeout: 20 * time.Second},
	}
}

type Artist struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	AlbumCount int    `json:"albumCount"`
}

type Album struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Artist    string `json:"artist"`
	ArtistID  string `json:"artistId"`
	Artists   []Ref  `json:"artists"`
	Year      int    `json:"year"`
	CoverArt  string `json:"coverArt"`
	SongCount int    `json:"songCount"`
	Duration  int    `json:"duration"`
	Songs     []Song `json:"song"`

	IsCompilation bool     `json:"isCompilation"`
	ReleaseTypes  []string `json:"releaseTypes"`
}

// IsSoundtrack reports whether the album is a various-artists soundtrack,
// as opposed to a score credited to one composer or band.
func (a Album) IsSoundtrack() bool {
	if !a.IsCompilation {
		return false
	}
	for _, t := range a.ReleaseTypes {
		if strings.EqualFold(t, "soundtrack") {
			return true
		}
	}
	return false
}

// TrackArtist is the song's artist when it differs from the album's own.
func (a Album) TrackArtist(s Song) string {
	if s.Artist == "" || s.Artist == noArtist || s.Artist == a.Artist {
		return ""
	}
	for _, r := range a.Artists {
		if r.Name == s.Artist {
			return ""
		}
	}
	return s.Artist
}

type Ref struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// HasAlbumArtist reports whether id is one of the album's own artists,
// as opposed to an artist featured on one of its tracks.
func (a Album) HasAlbumArtist(id string) bool {
	if a.ArtistID == id {
		return true
	}
	for _, r := range a.Artists {
		if r.ID == id {
			return true
		}
	}
	return false
}

// noArtist is what gonic reports for a track without an artist tag.
const noArtist = "[no artist]"

// ArtistName is the song's artist, falling back to the album's.
func (a Album) ArtistName(s Song) string {
	if s.Artist == "" || s.Artist == noArtist {
		return a.Artist
	}
	return s.Artist
}

type Song struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Artist     string `json:"artist"`
	Album      string `json:"album"`
	Track      int    `json:"track"`
	DiscNumber int    `json:"discNumber"`
	Duration   int    `json:"duration"`
	CoverArt   string `json:"coverArt"`
}

type apiError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type envelope struct {
	Response struct {
		Status  string    `json:"status"`
		Error   *apiError `json:"error"`
		Artists *struct {
			Index []struct {
				Artist []Artist `json:"artist"`
			} `json:"index"`
		} `json:"artists"`
		Artist *struct {
			Album []Album `json:"album"`
		} `json:"artist"`
		Album      *Album `json:"album"`
		ScanStatus *struct {
			Scanning bool `json:"scanning"`
		} `json:"scanStatus"`
		AlbumList2 *struct {
			Album []Album `json:"album"`
		} `json:"albumList2"`
	} `json:"subsonic-response"`
}

func (c *Client) url(endpoint string, params url.Values) string {
	salt := make([]byte, 8)
	_, _ = rand.Read(salt)
	s := hex.EncodeToString(salt)
	sum := md5.Sum([]byte(c.password + s))

	q := url.Values{}
	for k, v := range params {
		q[k] = v
	}
	q.Set("u", c.user)
	q.Set("t", hex.EncodeToString(sum[:]))
	q.Set("s", s)
	q.Set("v", apiVersion)
	q.Set("c", "mju")
	return c.base + "/rest/" + endpoint + "?" + q.Encode()
}

func (c *Client) get(ctx context.Context, endpoint string, params url.Values) (*envelope, error) {
	if params == nil {
		params = url.Values{}
	}
	params.Set("f", "json")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url(endpoint, params), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, bare(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", endpoint, resp.StatusCode)
	}
	var env envelope
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		return nil, fmt.Errorf("%s: %w", endpoint, err)
	}
	if e := env.Response.Error; e != nil {
		return nil, fmt.Errorf("%s: %s (code %d)", endpoint, e.Message, e.Code)
	}
	return &env, nil
}

// bare keeps the query out of a failed request's error: it holds the auth token.
func bare(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		if u, perr := url.Parse(ue.URL); perr == nil {
			u.RawQuery = ""
			ue.URL = u.String()
		}
	}
	return err
}

// Unreachable reports whether err is the server not answering at all, as
// before the network is up, rather than the server refusing a request.
func Unreachable(err error) bool {
	var ue *url.Error
	return errors.As(err, &ue)
}

func (c *Client) Ping(ctx context.Context) error {
	_, err := c.get(ctx, "ping", nil)
	return err
}

// Artists returns album artists, as grouped by the server.
func (c *Client) Artists(ctx context.Context) ([]Artist, error) {
	env, err := c.get(ctx, "getArtists", nil)
	if err != nil {
		return nil, err
	}
	var out []Artist
	if a := env.Response.Artists; a != nil {
		for _, idx := range a.Index {
			out = append(out, idx.Artist...)
		}
	}
	return out, nil
}

func (c *Client) ArtistAlbums(ctx context.Context, artistID string) ([]Album, error) {
	env, err := c.get(ctx, "getArtist", url.Values{"id": {artistID}})
	if err != nil {
		return nil, err
	}
	if env.Response.Artist == nil {
		return nil, nil
	}
	return env.Response.Artist.Album, nil
}

func (c *Client) Album(ctx context.Context, id string) (Album, error) {
	env, err := c.get(ctx, "getAlbum", url.Values{"id": {id}})
	if err != nil {
		return Album{}, err
	}
	if env.Response.Album == nil {
		return Album{}, fmt.Errorf("getAlbum: album %s not found", id)
	}
	return *env.Response.Album, nil
}

// StartScan asks the server to rescan its library.
func (c *Client) StartScan(ctx context.Context) error {
	_, err := c.get(ctx, "startScan", nil)
	return err
}

func (c *Client) Scanning(ctx context.Context) (bool, error) {
	env, err := c.get(ctx, "getScanStatus", nil)
	if err != nil {
		return false, err
	}
	return env.Response.ScanStatus != nil && env.Response.ScanStatus.Scanning, nil
}

// AllAlbums lists every album in the library, without tracks.
func (c *Client) AllAlbums(ctx context.Context) ([]Album, error) {
	const page = 500
	var out []Album
	for offset := 0; ; offset += page {
		env, err := c.get(ctx, "getAlbumList2", url.Values{
			"type":   {"alphabeticalByName"},
			"size":   {fmt.Sprint(page)},
			"offset": {fmt.Sprint(offset)},
		})
		if err != nil {
			return nil, err
		}
		if env.Response.AlbumList2 == nil {
			return out, nil
		}
		batch := env.Response.AlbumList2.Album
		out = append(out, batch...)
		if len(batch) < page {
			return out, nil
		}
	}
}

func (c *Client) StreamURL(songID string) string {
	return c.url("stream", url.Values{"id": {songID}})
}

func (c *Client) CoverArtURL(id string, size int) string {
	return c.url("getCoverArt", url.Values{"id": {id}, "size": {fmt.Sprint(size)}})
}

func (c *Client) CoverArt(ctx context.Context, id string, size int) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.CoverArtURL(id, size), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, bare(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "image/") {
		return nil, fmt.Errorf("getCoverArt %s: no image", id)
	}
	return io.ReadAll(resp.Body)
}

// SortSongs puts an album's songs in disc and track order.
func SortSongs(songs []Song) {
	sort.SliceStable(songs, func(i, j int) bool {
		if songs[i].DiscNumber != songs[j].DiscNumber {
			return songs[i].DiscNumber < songs[j].DiscNumber
		}
		return songs[i].Track < songs[j].Track
	})
}
