package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// What is special to a server of OpenTH: its rooms, questions about the game and
// changes of it, passes for the live game, and the files the live game needs.

const (
	stateDir       = "/var/lib/THAdmin"
	saveExt        = ".json"
	autosavePrefix = "autosave "
	backupRooms    = "var/admin/backup"
	keepBackups    = 3
)

func modTime(p string) time.Time {
	if fi, err := os.Stat(p); err == nil {
		return fi.ModTime()
	}
	return time.Time{}
}

// GameRelease is a release of OpenTH.
type GameRelease struct {
	Version string    `json:"version"` // the tag, mp-stable-...
	Name    string    `json:"name"`
	Date    time.Time `json:"date"`
	URL     string    `json:"url"`
}

type installedGame struct{}

func (installedGame) get(_ context.Context, c *Config) string { return gameRelease(c) }

// envValue reads a setting from the file the game server is started with.
func envValue(c *Config, name string) string {
	b, _ := os.ReadFile(filepath.Join(c.GameDir, "openth.env"))
	for _, l := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(l, name+"="); ok {
			return v
		}
	}
	return ""
}

func gameRelease(c *Config) string { return envValue(c, "OPENTH_RELEASE") }

func gameMissing(c *Config) bool {
	_, err := os.Stat(filepath.Join(c.GameDir, "app/current"))
	return errors.Is(err, os.ErrNotExist)
}

func latestGame(ctx context.Context) (*GameRelease, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	r, _ := http.NewRequestWithContext(ctx, "GET", "https://api.github.com/repos/openth-org/openth/releases/latest", nil)
	r.Header.Set("User-Agent", "THAdmin")
	a, err := http.DefaultClient.Do(r)
	if err != nil {
		return nil, updateFail("update_offline", err)
	}
	defer a.Body.Close()
	var d struct {
		Tag       string    `json:"tag_name"`
		Name      string    `json:"name"`
		Published time.Time `json:"published_at"`
		URL       string    `json:"html_url"`
	}
	if a.StatusCode != 200 || json.NewDecoder(io.LimitReader(a.Body, 4<<20)).Decode(&d) != nil || d.Tag == "" {
		return nil, updateFail("update_offline", errors.New(a.Status))
	}
	return &GameRelease{d.Tag, d.Name, d.Published, d.URL}, nil
}

func (g *Game) build() string { g.mu.RLock(); defer g.mu.RUnlock(); return g.state.Build }

// clientBuild is the build of the live game that this package has.
func (s *server) clientBuild() string {
	b, _ := os.ReadFile(filepath.Join(s.cfg.WebDir, "game", "build.txt"))
	return strings.TrimSpace(string(b))
}

func gameService(ctx context.Context, c *Config, action string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	b, err := exec.CommandContext(ctx, "systemctl", "--no-ask-password", action, c.Service).CombinedOutput()
	if err != nil {
		return errors.New(strings.TrimSpace(string(b)))
	}
	return nil
}

func (*Config) gameSecret(string) (string, error) { return "", nil }

func (i *saveInfo) about(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var d struct {
		Name    string
		Level   int
		Summary struct{ Date string }
	}
	if json.Unmarshal(b, &d) == nil {
		i.Room, i.Level, i.Date = d.Name, d.Level, d.Summary.Date
	}
}

// loadSave loads a saved game: into its room when that one runs, else as a room that waits for its players.
func (s *server) loadSave(ctx context.Context, p string) (string, error) {
	var room string
	err := s.game.call(ctx, "load", map[string]any{"file": strings.TrimSuffix(filepath.Base(p), saveExt), "replace": true}, &room)
	var no gameError
	if errors.As(err, &no) {
		return "", refused(no.Error())
	}
	if err == nil {
		s.game.choose(room)
	}
	return room, err
}

// newRoomLike begins the game of the chosen room again.
func (s *server) newRoomLike(ctx context.Context) error {
	r := s.game.current()
	if r == nil {
		return codeError("no_room")
	}
	names, teams := []string{}, []int{}
	for _, seat := range r.Seats {
		names, teams = append(names, seat.Name), append(teams, max(1, seat.Team))
	}
	if err := s.game.call(ctx, "close", map[string]any{"room": r.Name, "text": "A new game begins. Join the room again"}, nil); err != nil {
		return err
	}
	return s.game.call(ctx, "create", map[string]any{"name": r.Name, "level": r.Level, "difficulty": r.Hard, "hospitals": max(2, len(r.Seats)),
		"names": names, "teams": teams, "options": r.Options, "speed_control": r.Control}, nil)
}

func (g *Game) current() *RoomInfo {
	g.mu.RLock()
	defer g.mu.RUnlock()
	if r := g.state.room(g.chosen); r != nil {
		c := *r
		return &c
	}
	return nil
}

func (s *server) gameFail(w http.ResponseWriter, err error) {
	var no gameError
	switch {
	case errors.As(err, &no) && no.detail != "" && no.code != "failed":
		failDetail(w, http.StatusConflict, "th_"+no.code, no.detail)
	case errors.As(err, &no):
		failDetail(w, http.StatusConflict, "th_"+no.code, strings.SplitN(no.detail, "\n", 2)[0])
	case errors.Is(err, errOffline):
		fail(w, http.StatusBadGateway, "offline")
	default:
		oops(w, err)
	}
}

// postRoom chooses, makes, changes and ends rooms and puts bots into them.
func (s *server) postRoom(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct {
		Action string
		Room   string
		Args   map[string]any
	}
	if !readJSON(w, r, &in) {
		return
	}
	args := in.Args
	if args == nil {
		args = map[string]any{}
	}
	args["room"] = in.Room
	var err error
	switch in.Action {
	case "choose":
		s.game.choose(in.Room)
		reply(w, s.game.snapshot())
		return
	case "create":
		args["name"] = in.Room
		if err = s.game.call(r.Context(), "create", args, nil); err == nil {
			s.game.choose(in.Room)
		}
	case "close", "room", "bot":
		err = s.game.call(r.Context(), in.Action, args, nil)
	default:
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	delete(args, "password")
	detail, _ := json.Marshal(args)
	s.log(a, "room_"+in.Action, "%s", detail)
	if err != nil {
		s.gameFail(w, err)
		return
	}
	reply(w, map[string]bool{"ok": true})
}

var questions = []string{"summary", "staff", "patients", "rooms", "machines", "plots", "diseases", "catalogue", "map", "tile", "research", "world"}

func (s *server) getQuery(w http.ResponseWriter, r *http.Request, _ *Admin) {
	q := r.URL.Query()
	if !slices.Contains(questions, q.Get("what")) {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	args := map[string]any{}
	for _, k := range []string{"hospital", "x", "y"} {
		if n, err := strconv.Atoi(q.Get(k)); err == nil {
			args[k] = n
		}
	}
	var out json.RawMessage
	if err := s.game.query(r.Context(), q.Get("what"), args, &out); err != nil {
		s.gameFail(w, err)
		return
	}
	reply(w, out)
}

var changes = []string{"hospital", "cheat", "staff", "hire", "patient", "spawn", "machine", "room", "plot", "object", "litter", "disease", "research", "emergency", "trouble",
	"world", "goal", "date", "earthquake", "message", "speed", "skip_wait", "batch"}

// inBatch tells whether everything in a list of changes may be made by the interface.
func inBatch(args map[string]any) bool {
	list, _ := args["list"].([]any)
	for _, x := range list {
		m, _ := x.(map[string]any)
		op, _ := m["op"].(string)
		if op == "batch" || !slices.Contains(changes, op) {
			return false
		}
	}
	return len(list) > 0 && len(list) <= 100
}

func (s *server) postEdit(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct {
		What string
		Args map[string]any
	}
	if !readJSON(w, r, &in) {
		return
	}
	if !slices.Contains(changes, in.What) {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	if in.Args == nil {
		in.Args = map[string]any{}
	}
	if in.What == "batch" && !inBatch(in.Args) {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	detail, _ := json.Marshal(in.Args)
	s.log(a, "edit_"+in.What, "%s: %s", s.game.snapshot().Game.Room, detail)
	var out json.RawMessage
	if err := s.game.edit(r.Context(), in.What, in.Args, &out); err != nil {
		s.gameFail(w, err)
		return
	}
	s.game.refreshCompanies()
	if len(out) == 0 {
		out = json.RawMessage("null")
	}
	reply(w, map[string]any{"ok": true, "result": out})
}

func (s *server) postTicket(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct {
		Kind string
		Peer int
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Kind != "play" {
		in.Kind = "watch"
	}
	var token string
	if err := s.game.roomCall(r.Context(), "ticket", map[string]any{"kind": in.Kind, "peer": in.Peer}, &token); err != nil {
		s.gameFail(w, err)
		return
	}
	if in.Kind == "play" {
		s.log(a, "play", "%s, place %d", s.game.snapshot().Game.Room, in.Peer)
	}
	reply(w, map[string]string{"token": token, "name": a.Name, "room": s.game.snapshot().Game.Room})
}

var dataMu sync.Mutex

// otherSpeech are the announcements in languages which the live game does not have; they are large.
var otherSpeech = regexp.MustCompile(`/SOUND-[1-9]\.DAT$`)

// gameData packs the files of Theme Hospital for the live game, without its videos and music. It is made once.
func (s *server) gameData(font bool) (string, error) {
	dataMu.Lock()
	defer dataMu.Unlock()
	root := filepath.Join(s.cfg.GameDir, "thdata/themehos")
	out := filepath.Join(stateDir, "game-data.tar.gz")
	if font { // the letters which the original game does not have, they come with every release of OpenTH
		root, out = filepath.Join(s.cfg.GameDir, "app/current/ref/game"), filepath.Join(stateDir, "game-font.tar.gz")
	}
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	fi, err := os.Stat(root)
	if err != nil {
		return "", err
	}
	if modTime(out).After(fi.ModTime()) {
		return out, nil
	}
	f, err := os.CreateTemp(stateDir, ".game-data-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	z := gzip.NewWriter(f)
	t := tar.NewWriter(z)
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		up := strings.ToUpper(filepath.ToSlash(rel))
		if font {
			if d.IsDir() && rel != "." {
				return fs.SkipDir
			}
			if rel != "CorsixTHUnicode.ttf" {
				return nil
			}
		} else if d.IsDir() {
			if rel != "." && !slices.Contains([]string{"DATA", "QDATA", "DATAM", "QDATAM", "LEVELS", "SOUND", "SOUND/DATA"}, up) {
				return fs.SkipDir
			}
			return nil
		}
		if !font && (!strings.Contains(up, "/") || strings.HasSuffix(up, ".EXE") || otherSpeech.MatchString(up)) {
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return err
		}
		if err := t.WriteHeader(&tar.Header{Name: filepath.ToSlash(rel), Mode: 0o644, Size: info.Size(), Typeflag: tar.TypeReg}); err != nil {
			return err
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		_, err = io.Copy(t, in)
		return err
	})
	for _, end := range []func() error{t.Close, z.Close, f.Close} {
		if e := end(); err == nil {
			err = e
		}
	}
	if err == nil {
		err = os.Rename(f.Name(), out)
	}
	return out, err
}

func (s *server) getGameData(w http.ResponseWriter, r *http.Request, _ *Admin) {
	p, err := s.gameData(r.URL.Query().Get("font") != "")
	if err != nil {
		oops(w, err)
		return
	}
	f, err := os.Open(p)
	if err != nil {
		oops(w, err)
		return
	}
	defer f.Close()
	fi, _ := f.Stat()
	w.Header().Set("ETag", fmt.Sprintf(`"%d-%d"`, fi.Size(), fi.ModTime().Unix()))
	w.Header().Set("X-Size", strconv.FormatInt(fi.Size(), 10))
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, r, "", fi.ModTime(), f)
}

// getGraphics gives the browser the pictures of the map's tiles and of what stands on it. It draws the map itself.
func (s *server) getGraphics(w http.ResponseWriter, r *http.Request, _ *Admin) {
	name := strings.ToUpper(r.URL.Query().Get("file"))
	if !slices.Contains([]string{"VBLK-0.TAB", "VBLK-0.DAT", "MPALETTE.DAT"}, name) {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	root := filepath.Join(s.cfg.GameDir, "thdata/themehos")
	dirs, _ := os.ReadDir(root)
	for _, d := range dirs {
		if !strings.EqualFold(d.Name(), "DATA") {
			continue
		}
		files, _ := os.ReadDir(filepath.Join(root, d.Name()))
		for _, f := range files {
			if strings.EqualFold(f.Name(), name) {
				w.Header().Set("Cache-Control", "private, max-age=86400")
				w.Header().Set("Content-Type", "application/octet-stream")
				b, err := os.ReadFile(filepath.Join(root, d.Name(), f.Name()))
				if err == nil {
					b, err = unRNC(b)
				}
				if err != nil {
					oops(w, err)
					return
				}
				w.Write(b)
				return
			}
		}
	}
	fail(w, http.StatusNotFound, "no_data")
}
