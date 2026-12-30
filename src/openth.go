package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The connection to the OpenTH server: its administration socket, one JSON
// object per line (admin.py of the server). The server has many games (rooms);
// the interface shows one of them at a time. The rest of THAdmin speaks to it in
// the words of a console, so that rules, votes, roles and messages need not
// know how a room, a seat or a referee works.

const spectator = 255

var (
	errOffline = errors.New("the game server is not connected")
	errorLine  = regexp.MustCompile(`(?i)^(?:ERROR|refused)`)
)

// Client is a connected player.
type Client struct {
	ID      uint32 `json:"id"`
	Name    string `json:"name"`
	IP      string `json:"ip"`
	Company int    `json:"company"` // the hospital, 1-based, 255 for nobody's
	Web     bool   `json:"web"`
	Key     string `json:"key"` // made of the name: OpenTH knows players by their names only
	Bot     bool   `json:"bot"`
	StandIn bool   `json:"standin"`
	Level   string `json:"level"`
	Room    string `json:"room"`
	Peer    int    `json:"peer"`
	Ping    int    `json:"ping"`

	joined bool
	raw    string
}

// Company is the live state of one hospital.
type Company struct {
	ID        int       `json:"id"`
	Name      string    `json:"name"`
	Manager   string    `json:"manager"`
	Colour    int       `json:"colour"`
	Founded   int       `json:"founded"`
	AI        bool      `json:"ai"`
	Bankrupt  int       `json:"bankrupt"`
	Money     int64     `json:"money"`
	Loan      int64     `json:"loan"`
	Income    int64     `json:"income"`
	Value     int64     `json:"value"`
	Rating    int       `json:"rating"`
	Delivered int       `json:"delivered"` // patients cured
	Vehicles  [5]uint16 `json:"vehicles"`  // doctors, nurses, handymen, receptionists
	Stations  [5]uint16 `json:"stations"`  // rooms, patients, plots
	Open      bool      `json:"open"`
	Powers    []string  `json:"powers"`
	Peer      int       `json:"peer"`
	State     string    `json:"state"` // of its place: on, bot, standin, left
	Deaths    int       `json:"deaths"`
	Wages     int64     `json:"wages"`
	Team      int       `json:"team"`

	helped bool
}

// RoomInfo is a room of the server.
type RoomInfo struct {
	Name     string            `json:"name"`
	State    string            `json:"state"`
	Level    int               `json:"level"`
	Mode     string            `json:"mode"`
	Max      int               `json:"max"`
	Locked   bool              `json:"locked"`
	Speed    string            `json:"speed"`
	MaxSpeed string            `json:"max_speed"`
	Paused   bool              `json:"paused"`
	Referee  bool              `json:"referee"`
	Empty    bool              `json:"empty"`
	Repairs  int               `json:"repairs"`
	Watchers int               `json:"watchers"`
	Step     int               `json:"step"`
	Started  float64           `json:"started"`
	Seed     uint32            `json:"seed"`
	Owner    string            `json:"owner"`
	Options  map[string]string `json:"options"`
	Control  string            `json:"speed_control"`
	Hard     string            `json:"difficulty"`
	Seats    []struct {
		Peer   int    `json:"peer"`
		Name   string `json:"name"`
		State  string `json:"state"`
		Colour int    `json:"colour"`
		Team   int    `json:"team"`
		Level  string `json:"level"`
	} `json:"seats"`
	Clients []struct {
		ID       uint32 `json:"id"`
		Name     string `json:"name"`
		IP       string `json:"ip"`
		Bot      bool   `json:"bot"`
		StandIn  bool   `json:"standin"`
		Level    string `json:"level"`
		Peer     int    `json:"peer"`
		Hospital int    `json:"hospital"`
		RTT      int    `json:"rtt"`
		Web      bool   `json:"web"`
	} `json:"clients"`
}

type serverState struct {
	Rooms []RoomInfo `json:"rooms"`
	Lobby []struct {
		ID   uint32 `json:"id"`
		Name string `json:"name"`
		IP   string `json:"ip"`
	} `json:"lobby"`
	Settings map[string]any `json:"settings"`
	Build    string         `json:"build"`
	Release  string         `json:"release"`
	Referee  bool           `json:"referee"`
}

// GameInfo describes the game the interface shows.
type GameInfo struct {
	Connected bool       `json:"connected"`
	Error     string     `json:"error,omitempty"`
	Server    string     `json:"server"`
	Version   string     `json:"version"`
	MapX      int        `json:"mapX"`
	MapY      int        `json:"mapY"`
	Seed      uint32     `json:"seed"`
	Climate   int        `json:"climate"`
	Date      string     `json:"date"`
	Paused    bool       `json:"paused"`
	Manual    bool       `json:"-"`
	Script    bool       `json:"script"` // the referee answers: editing works
	Styled    bool       `json:"styled"`
	Powers    bool       `json:"powers"`
	Missing   bool       `json:"missing,omitempty"`
	Loads     int        `json:"loads"`
	Room      string     `json:"room"`
	Rooms     []RoomInfo `json:"rooms"`
	Level     string     `json:"level"`
	Speed     string     `json:"speed"`
	Cost      float64    `json:"cost"` // milliseconds the referee needs for one step
}

type answer struct {
	ID     int64           `json:"id"`
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result"`
	Error  string          `json:"error"`
	Detail string          `json:"detail"`
	Event  string          `json:"event"`
	Data   json.RawMessage `json:"data"`
}

// gameError is a refusal of the server or of the referee's game.
type gameError struct{ code, detail string }

func (e gameError) Error() string { return strings.TrimSpace(e.code + " " + e.detail) }

// Game keeps the connection to the server.
type Game struct {
	addr     string // the socket
	dir      string // where the lists of keys are kept
	hub      *Hub
	onChat   func(ChatMessage)
	bare     func(string) string
	onTell   func(uint32, string)
	onRcon   func(string)
	onReady  func()
	onClient func(Client)
	onClosed func(company int, era string)
	isOpen   func(company int, era string) bool
	powers   func(company int, era string) ([]string, bool)
	missing  func() bool

	mu        sync.RWMutex
	info      GameInfo
	state     serverState
	lastDate  time.Time
	clients   map[uint32]*Client
	companies map[int]*Company
	closed    map[int]int
	noPowers  bool   // the server is older than this package
	chosen    string // the room picked by an administrator
	keys      map[string][]string

	wmu  sync.Mutex
	conn net.Conn
	jobs map[int64]chan answer
	next int64
}

func newGame(addr, dir string, hub *Hub) *Game {
	g := &Game{addr: addr, dir: dir, hub: hub, clients: map[uint32]*Client{}, companies: map[int]*Company{}, closed: map[int]int{}, jobs: map[int64]chan answer{}, keys: map[string][]string{}}
	if b, err := os.ReadFile(g.keyFile()); err == nil {
		json.Unmarshal(b, &g.keys)
	}
	return g
}

func (g *Game) keyFile() string { return filepath.Join(g.dir, "access.json") }

// nameKey stands for the key of a player. The server lets anybody use any name,
// so what hangs on it is a convenience and no proof of who somebody is.
func nameKey(name string) string {
	return fmt.Sprintf("%X", sha256.Sum256([]byte("openth:"+strings.ToLower(strings.TrimSpace(name)))))
}

func cleanText(s string) string {
	return strings.TrimSpace(strings.Map(func(c rune) rune {
		if c < 32 || c == 127 || c >= 0xE000 && c <= 0xF8FF {
			return -1
		}
		return c
	}, s))
}

// quote makes a value safe as a single console argument.
func quote(s string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(cleanText(s), `\`, ``), `"`, `\"`) + `"`
}

func (g *Game) run(ctx context.Context) {
	for ctx.Err() == nil {
		err := g.session(ctx)
		g.mu.Lock()
		was := g.info.Connected
		g.info.Connected, g.info.Script, g.info.Styled = false, false, false
		if err != nil {
			g.info.Error = err.Error()
		}
		g.clients, g.companies = map[uint32]*Client{}, map[int]*Company{}
		g.mu.Unlock()
		g.wmu.Lock()
		for id, c := range g.jobs {
			close(c)
			delete(g.jobs, id)
		}
		g.wmu.Unlock()
		if was {
			log.Printf("game server: %v", err)
		}
		g.publish()
		select {
		case <-ctx.Done():
		case <-time.After(3 * time.Second):
		}
	}
}

func (g *Game) session(ctx context.Context) error {
	c, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "unix", g.addr)
	if err != nil {
		return err
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	g.wmu.Lock()
	g.conn = c
	g.wmu.Unlock()
	in := bufio.NewReaderSize(c, 1<<16)
	first := true
	for {
		line, err := in.ReadBytes('\n')
		if err != nil {
			return err
		}
		var a answer
		if json.Unmarshal(line, &a) != nil {
			continue
		}
		switch a.Event {
		case "":
			g.wmu.Lock()
			j := g.jobs[a.ID]
			delete(g.jobs, a.ID)
			g.wmu.Unlock()
			if j != nil {
				j <- a
			}
		case "state":
			var st serverState
			if err := json.Unmarshal(a.Data, &st); err != nil {
				return err
			}
			g.take(st, first)
			if first {
				first = false
				go g.poll(ctx, c)
				if g.onReady != nil {
					go g.onReady()
				}
			}
		case "chat":
			g.chat(a.Data)
		case "log":
			var l struct{ Level, Text string }
			if json.Unmarshal(a.Data, &l) == nil {
				g.hub.broadcast("console", map[string]string{"origin": strings.ToLower(l.Level), "text": l.Text})
			}
		}
	}
}

// room returns the room the interface shows.
func (st *serverState) room(name string) *RoomInfo {
	var best *RoomInfo
	for i := range st.Rooms {
		r := &st.Rooms[i]
		if r.Name == name {
			return r
		}
		if best == nil || (r.State == "running") && (best.State != "running" || best.Empty && !r.Empty) {
			best = r
		}
	}
	return best
}

func (g *Game) take(st serverState, first bool) {
	var events []ChatMessage
	var arrived []Client
	g.mu.Lock()
	before := g.info.Room
	g.state = st
	r := st.room(g.chosen)
	in := &g.info
	in.Connected, in.Error, in.Rooms, in.Version = true, "", st.Rooms, st.Release
	if in.Rooms == nil {
		in.Rooms = []RoomInfo{}
	}
	in.Server, _ = st.Settings["motd"].(string)
	if first {
		in.Loads++
	}
	if r == nil {
		in.Room, in.Script, in.Paused, in.Date, in.Speed, in.Seed = "", false, false, "", "", 0
	} else {
		in.Room, in.Paused, in.Speed, in.Script, in.Seed = r.Name, r.Paused, r.Speed, r.Referee && r.State == "running", r.Seed
	}
	in.Styled, in.Powers = false, in.Script && !g.noPowers
	if in.Room != before {
		g.companies = map[int]*Company{}
		in.Loads++
	}
	now := map[uint32]*Client{}
	for _, room := range st.Rooms {
		for _, c := range room.Clients {
			now[c.ID] = &Client{ID: c.ID, Name: c.Name, raw: c.Name, IP: c.IP, Company: c.Hospital, Web: c.Web, Bot: c.Bot, StandIn: c.StandIn, Level: c.Level, Room: room.Name, Peer: c.Peer, Ping: c.RTT, joined: true}
		}
	}
	for _, c := range st.Lobby {
		now[c.ID] = &Client{ID: c.ID, Name: c.Name, raw: c.Name, IP: c.IP, Company: spectator, joined: true}
	}
	for id, c := range now {
		c.Key = nameKey(c.Name)
		if old := g.clients[id]; old == nil && !c.Bot {
			arrived = append(arrived, *c)
			if !first {
				events = append(events, ChatMessage{Kind: "join", Author: c.Name, client: id})
			}
		} else if old != nil && !c.Bot && old.Company != c.Company {
			events = append(events, ChatMessage{Kind: "company", Author: c.Name, Company: c.Company, client: id})
		}
	}
	g.clients = now
	if r != nil {
		for _, s := range r.Seats {
			if c := g.companies[g.hospitalOf(r, s.Peer)]; c != nil {
				c.State, c.AI, c.Peer, c.Manager = s.State, s.State == "bot", s.Peer, s.Name
			}
		}
	}
	g.mu.Unlock()
	for _, c := range arrived {
		if g.onClient != nil {
			go g.onClient(c)
		}
	}
	for _, e := range events {
		if g.onChat != nil {
			g.onChat(e)
		}
	}
	g.publish()
}

// hospitalOf numbers the hospitals as the game does: in the order of their colours.
func (g *Game) hospitalOf(r *RoomInfo, peer int) int {
	for _, c := range r.Clients {
		if c.Peer == peer {
			return c.Hospital
		}
	}
	if r.Mode == "shared" {
		return 1
	}
	seen, mine := map[int]bool{}, 0
	for _, s := range r.Seats {
		seen[s.Colour] = true
		if s.Peer == peer {
			mine = s.Colour
		}
	}
	n := 0
	for c := range seen {
		if c <= mine {
			n++
		}
	}
	return n
}

func (g *Game) chat(b []byte) {
	var m struct {
		Kind, Room, Name, Text string
		Client                 uint32
		Hospital               int
		Bot                    bool
	}
	if json.Unmarshal(b, &m) != nil || g.onChat == nil {
		return
	}
	e := ChatMessage{Kind: m.Kind, Author: m.Name, Company: m.Hospital, Text: cleanText(m.Text)}
	if !m.Bot {
		e.client = m.Client
	}
	if m.Kind == "chat" && m.Room != g.snapshot().Game.Room && m.Room != "" {
		e.Author = "[" + m.Room + "] " + m.Name
	}
	g.onChat(e)
}

type summary struct {
	Date      string
	Width     int
	Height    int
	Level     string
	Speed     string
	Step      int64
	Cost      float64
	Hospitals []struct {
		ID         int
		Name       string
		Balance    int64
		Loan       int64
		Value      int64
		Reputation int
		MoneyIn    int64 `json:"money_in"`
		MoneyOut   int64 `json:"money_out"`
		Cured      int
		Deaths     int
		Patients   int
		Rooms      int
		Plots      int
		Wages      int64
		Staff      []int
		Colour     int
		Team       int
	}
}

func (g *Game) poll(ctx context.Context, c net.Conn) {
	t := time.NewTicker(4 * time.Second)
	defer t.Stop()
	for {
		g.refresh(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		g.wmu.Lock()
		same := g.conn == c
		g.wmu.Unlock()
		if !same || !g.connected() {
			return
		}
	}
}

func (g *Game) refresh(ctx context.Context) {
	s := g.snapshot().Game
	if !s.Script {
		return
	}
	var d summary
	if err := g.query(ctx, "summary", nil, &d); err != nil {
		return
	}
	g.mu.Lock()
	defer g.publish()
	defer g.mu.Unlock()
	if g.info.Room != s.Room {
		return
	}
	g.info.Date, g.info.MapX, g.info.MapY, g.info.Level, g.info.Cost = d.Date, d.Width, d.Height, d.Level, d.Cost
	r := g.state.room(g.chosen)
	list := map[int]*Company{}
	for _, h := range d.Hospitals {
		c := &Company{ID: h.ID, Name: h.Name, Colour: h.Colour, Money: h.Balance, Loan: h.Loan, Value: h.Value, Income: h.MoneyIn - h.MoneyOut, Rating: h.Reputation,
			Delivered: h.Cured, Deaths: h.Deaths, Wages: h.Wages, Team: h.Team, Stations: [5]uint16{uint16(h.Rooms), uint16(h.Patients), uint16(h.Plots)}}
		for i, n := range h.Staff {
			c.Vehicles[i] = uint16(n)
		}
		if r != nil {
			c.Founded = int(r.Started)
			for _, seat := range r.Seats {
				if g.hospitalOf(r, seat.Peer) == h.ID {
					c.State, c.AI, c.Peer, c.Manager = seat.State, seat.State == "bot", seat.Peer, seat.Name
				}
			}
		}
		if c.State != "" { // (computer rivals of the level are not in the game)
			list[h.ID] = c
		}
	}
	g.companies = list
}

// Snapshot is the state shown by the interface.
type Snapshot struct {
	Game      GameInfo  `json:"game"`
	Clients   []Client  `json:"clients"`
	Companies []Company `json:"companies"`
}

func (g *Game) snapshot() Snapshot {
	g.mu.RLock()
	defer g.mu.RUnlock()
	s := Snapshot{Game: g.info, Clients: []Client{}, Companies: []Company{}}
	s.Game.Missing = g.missing != nil && !s.Game.Connected && g.missing()
	for _, c := range g.clients {
		if !c.Bot {
			s.Clients = append(s.Clients, *c)
		}
	}
	for _, c := range g.companies {
		o := *c
		o.Open = g.isOpen != nil && g.isOpen(o.ID, fmt.Sprintf("%d/%d", g.info.Seed, o.Founded))
		o.Powers = []string{}
		if g.powers != nil {
			o.Powers, o.helped = g.powers(o.ID, fmt.Sprintf("%d/%d", g.info.Seed, o.Founded))
		}
		s.Companies = append(s.Companies, o)
	}
	sort.Slice(s.Clients, func(i, j int) bool { return s.Clients[i].ID < s.Clients[j].ID })
	sort.Slice(s.Companies, func(i, j int) bool { return s.Companies[i].ID < s.Companies[j].ID })
	return s
}

func (g *Game) rooms() []RoomInfo {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return slices.Clone(g.state.Rooms)
}

func (g *Game) publish() { g.hub.markState() }

func (g *Game) connected() bool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.info.Connected
}

func (g *Game) choose(room string) {
	g.mu.Lock()
	g.chosen = room
	st := g.state
	g.mu.Unlock()
	g.take(st, false)
	go g.refresh(context.Background())
}

// call sends one request to the server and waits for its answer.
func (g *Game) call(ctx context.Context, op string, args map[string]any, out any) error {
	if !g.connected() {
		return errOffline
	}
	req := map[string]any{}
	for k, v := range args {
		req[k] = v
	}
	c := make(chan answer, 1)
	g.wmu.Lock()
	g.next++
	id := g.next
	req["op"], req["id"] = op, id
	b, err := json.Marshal(req)
	if err == nil {
		g.jobs[id] = c
		g.conn.SetWriteDeadline(time.Now().Add(20 * time.Second))
		_, err = g.conn.Write(append(b, '\n'))
	}
	g.wmu.Unlock()
	drop := func() { g.wmu.Lock(); delete(g.jobs, id); g.wmu.Unlock() }
	if err != nil {
		drop()
		return err
	}
	select {
	case a, ok := <-c:
		if !ok {
			return errOffline
		}
		if a.Error != "" {
			return gameError{a.Error, a.Detail}
		}
		if out != nil && len(a.Result) > 0 {
			return json.Unmarshal(a.Result, out)
		}
		return nil
	case <-time.After(100 * time.Second):
		drop()
		return errors.New("the game server did not answer in time")
	case <-ctx.Done():
		drop()
		return ctx.Err()
	}
}

func (g *Game) roomCall(ctx context.Context, op string, args map[string]any, out any) error {
	room := g.snapshot().Game.Room
	if room == "" {
		return gameError{"no_room", ""}
	}
	a := map[string]any{"room": room}
	for k, v := range args {
		a[k] = v
	}
	return g.call(ctx, op, a, out)
}

func (g *Game) query(ctx context.Context, what string, args map[string]any, out any) error {
	if args == nil {
		args = map[string]any{}
	}
	return g.roomCall(ctx, "query", map[string]any{"what": what, "args": args}, out)
}

func (g *Game) edit(ctx context.Context, what string, args map[string]any, out any) error {
	return g.roomCall(ctx, "edit", map[string]any{"what": what, "args": args}, out)
}

// words splits a console command, "two words" are one argument.
func words(cmd string) (out []string) {
	var b strings.Builder
	in, any := false, false
	for i := 0; i < len(cmd); i++ {
		switch c := cmd[i]; {
		case c == '\\' && i+1 < len(cmd) && cmd[i+1] == '"':
			b.WriteByte('"')
			i++
		case c == '"':
			in, any = !in, true
		case c == ' ' && !in:
			if b.Len() > 0 || any {
				out = append(out, b.String())
			}
			b.Reset()
			any = false
		default:
			b.WriteByte(c)
		}
	}
	if b.Len() > 0 || any {
		out = append(out, b.String())
	}
	return out
}

const consoleHelp = `kick PLAYER [REASON]            remove a player or a bot (number from "players")
ban PLAYER|ADDRESS|name:NAME [REASON], unban NUMBER|ADDRESS, banlist
pause, unpause, speed NAME      Slowest, Slower, Normal, Max speed, And then some more
say TEXT                        write to the chat of the room
rooms, room NAME, players       what is on the server, choose the room
newgame NAME LEVEL HOSPITALS    make a room, closeroom ends the chosen one
save NAME, load NAME            saved games
bot PLACE [easy|normal|hard]    a bot for a free place
cheat HOSPITAL NAME             a cheat of the game
setting NAME [VALUE], list_settings
fps                             how fast the game is computed
lua CODE                        look into the game of the referee (Lua, nothing is changed for the players)
luaedit CODE                    change the game with Lua, everybody loads the result`

// rcon carries out one console command and returns its output.
func (g *Game) rcon(ctx context.Context, cmd string) ([]string, error) {
	if !g.connected() {
		return nil, errOffline
	}
	if g.onRcon != nil {
		g.onRcon(cmd)
	}
	name, rest, _ := strings.Cut(strings.TrimSpace(cmd), " ")
	w := words(rest)
	arg := func(i int) string {
		if i < len(w) {
			return w[i]
		}
		return ""
	}
	out, err := g.command(ctx, name, rest, w, arg)
	var no gameError
	if errors.As(err, &no) {
		return append(out, "ERROR: "+no.Error()), nil
	}
	return out, err
}

func (g *Game) command(ctx context.Context, name, rest string, w []string, arg func(int) string) ([]string, error) {
	tail := func(i int) string {
		if i >= len(w) {
			return ""
		}
		return strings.Join(w[i:], " ")
	}
	id, _ := strconv.Atoi(arg(0))
	switch name {
	case "help":
		return strings.Split(consoleHelp, "\n"), nil
	case "kick":
		return nil, g.call(ctx, "kick", map[string]any{"client": id, "text": tail(1)}, nil)
	case "ban":
		a := map[string]any{"text": tail(1)}
		if n, ok := strings.CutPrefix(arg(0), "name:"); ok {
			a["name"] = n
		} else if ip, err := netip.ParseAddr(arg(0)); err == nil {
			a["ip"] = ip.String()
		} else {
			g.mu.RLock()
			c := g.clients[uint32(id)]
			g.mu.RUnlock()
			if c == nil {
				return nil, gameError{"no_client", ""}
			}
			a["ip"] = c.IP
		}
		return nil, g.call(ctx, "ban", a, nil)
	case "banlist", "unban":
		var l []struct{ IP, Name, Reason string }
		if err := g.call(ctx, "bans", nil, &l); err != nil {
			return nil, err
		}
		if name == "unban" {
			for i := len(l) - 1; i >= 0; i-- {
				if strconv.Itoa(i+1) == arg(0) || l[i].IP == arg(0) && l[i].IP != "" {
					return nil, g.call(ctx, "unban", map[string]any{"index": i}, nil)
				}
			}
			return nil, gameError{"no_ban", ""}
		}
		out := []string{"Banlist:"}
		for i, b := range l {
			who := b.IP
			if b.Name != "" {
				who = strings.TrimSpace(who + " name:" + b.Name)
			}
			out = append(out, fmt.Sprintf("  %d) %s", i+1, who))
		}
		return out, nil
	case "pause", "unpause":
		return nil, g.roomCall(ctx, "pause", map[string]any{"on": name == "pause"}, nil)
	case "speed":
		return nil, g.roomCall(ctx, "speed", map[string]any{"speed": tail(0)}, nil)
	case "say":
		return nil, g.say("server", "all", 0, tail(0))
	case "rooms":
		out := []string{}
		for _, r := range g.snapshot().Game.Rooms {
			out = append(out, fmt.Sprintf("%-24s %-8s level %d, %d players, %s", r.Name, r.State, r.Level, len(r.Clients), r.Speed))
		}
		return out, nil
	case "room":
		g.choose(tail(0))
		return []string{"Room: " + g.snapshot().Game.Room}, nil
	case "players", "clients":
		out := []string{}
		g.mu.RLock()
		for _, c := range g.clients {
			out = append(out, fmt.Sprintf("Client #%d  name: '%s'  room: '%s'  hospital: %d  bot: %v  IP: %s", c.ID, c.Name, c.Room, c.Company, c.Bot, c.IP))
		}
		g.mu.RUnlock()
		sort.Strings(out)
		return out, nil
	case "newgame":
		level, _ := strconv.Atoi(arg(1))
		n, _ := strconv.Atoi(arg(2))
		return nil, g.call(ctx, "create", map[string]any{"name": arg(0), "level": max(1, level), "hospitals": max(2, n)}, nil)
	case "closeroom":
		return nil, g.roomCall(ctx, "close", nil, nil)
	case "save":
		return nil, g.roomCall(ctx, "save", map[string]any{"file": strings.TrimSuffix(tail(0), saveExt)}, nil)
	case "load":
		return nil, g.call(ctx, "load", map[string]any{"file": strings.TrimSuffix(tail(0), saveExt), "replace": true}, nil)
	case "bot":
		level := arg(1)
		if level == "" {
			level = "normal"
		}
		return nil, g.roomCall(ctx, "bot", map[string]any{"peer": id, "level": level}, nil)
	case "cheat":
		return nil, g.edit(ctx, "cheat", map[string]any{"hospital": id, "name": arg(1)}, nil)
	case "lua", "luaedit":
		var r struct{ Text string }
		f := g.query
		if name == "luaedit" {
			f = g.edit
		}
		err := f(ctx, "lua", map[string]any{"code": rest}, &r)
		return strings.Split(r.Text, "\n"), err
	case "move":
		// A hospital is taken by joining the game again; the server can only take a player out of it.
		if arg(1) == strconv.Itoa(spectator) {
			return nil, g.call(ctx, "kick", map[string]any{"client": id, "text": "Please choose another place"}, nil)
		}
		return nil, gameError{"not_available", ""}
	case "fps":
		return g.speedReport(ctx)
	case "list_settings":
		out := []string{}
		for k, v := range g.settings() {
			out = append(out, k+" = "+quote(v))
		}
		sort.Strings(out)
		return out, nil
	case "setting":
		if len(w) < 2 {
			v, ok := g.settings()[arg(0)]
			if !ok {
				return nil, gameError{"unknown_setting", arg(0)}
			}
			return []string{fmt.Sprintf("Current value for '%s' is '%s'.", arg(0), v)}, nil
		}
		return nil, g.set(ctx, arg(0), tail(1))
	case "authorized_key":
		return g.keyCommand(ctx, w)
	case "saveconfig", "rescan_game", "rescan_newgrf", "ls":
		return nil, nil
	}
	return nil, gameError{"unknown_command", name + ` (type "help")`}
}

// settings of the server and of the chosen room, under the names of settings.json.
func (g *Game) settings() map[string]string {
	g.mu.RLock()
	defer g.mu.RUnlock()
	out := map[string]string{}
	for k, v := range g.state.Settings {
		switch v := v.(type) {
		case float64:
			out["server."+k] = strconv.FormatFloat(v, 'f', -1, 64)
		case string:
			out["server."+k] = v
		}
	}
	if r := g.state.room(g.chosen); r != nil {
		out["room.speed"], out["room.speed_control"] = r.Speed, r.Control
		out["room.password"] = map[bool]string{true: "********"}[r.Locked]
	}
	return out
}

func (g *Game) set(ctx context.Context, name, value string) error {
	part, key, _ := strings.Cut(name, ".")
	switch {
	case part == "server":
		return g.call(ctx, "set", map[string]any{"values": map[string]any{key: value}}, nil)
	case name == "room.speed":
		return g.roomCall(ctx, "speed", map[string]any{"speed": value}, nil)
	case name == "room.speed_control", name == "room.password":
		return g.roomCall(ctx, "room", map[string]any{key: value}, nil)
	}
	return gameError{"unknown_setting", name}
}

// keyCommand keeps the lists of who may take which hospital, one per game.
func (g *Game) keyCommand(ctx context.Context, w []string) ([]string, error) {
	in := g.snapshot().Game
	list := func(n string) string { return fmt.Sprintf("%s/%d/%s", in.Room, in.Seed, n) }
	if len(w) < 2 {
		return nil, gameError{"bad_request", ""}
	}
	if w[0] == "list" {
		out := []string{}
		for _, c := range g.snapshot().Companies {
			out = append(out, fmt.Sprintf("The authorized keys for company:%d are:", c.ID))
			g.mu.RLock()
			out = append(out, g.keys[list(strconv.Itoa(c.ID))]...)
			g.mu.RUnlock()
		}
		return out, nil
	}
	target := strings.TrimPrefix(w[1], "company:")
	who := w[len(w)-1]
	if id, ok := strings.CutPrefix(who, "client:"); ok {
		n, _ := strconv.Atoi(id)
		g.mu.RLock()
		c := g.clients[uint32(n)]
		g.mu.RUnlock()
		if c == nil {
			return nil, gameError{"no_client", ""}
		}
		who = c.Key
	}
	if target == "admin" || target == "rcon" { // (clientKey asks this way)
		return []string{"The key " + who + " is not in the list"}, nil
	}
	who = strings.ToUpper(who)
	g.mu.Lock()
	keep := []string{}
	for _, k := range g.keys[list(target)] {
		if k != who && who != "ALL" {
			keep = append(keep, k)
		}
	}
	if w[0] == "add" {
		keep = append(keep, who)
	}
	g.keys[list(target)] = keep
	b, _ := json.Marshal(g.keys)
	g.mu.Unlock()
	if err := os.WriteFile(g.keyFile(), b, 0o600); err != nil {
		return nil, err
	}
	n, _ := strconv.Atoi(target)
	return nil, g.roomCall(ctx, "access", map[string]any{"hospital": n, "keys": keep}, nil)
}

func (g *Game) say(from, target string, id int, text string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	a := map[string]any{"name": from, "text": text}
	switch target {
	case "all":
		return g.roomCall(ctx, "say", a, nil)
	case "company":
		a["hospital"] = id
		return g.roomCall(ctx, "say", a, nil)
	case "client":
		a["client"] = id
		return g.call(ctx, "say", a, nil)
	}
	return errors.New("unknown chat target")
}

func (g *Game) setServer(name string) {
	g.mu.Lock()
	g.info.Server = name
	g.mu.Unlock()
	g.publish()
}

func (g *Game) setPaused(on, manual bool) {
	g.mu.Lock()
	changed := g.info.Paused != on
	g.info.Paused, g.info.Manual = on, on && manual
	g.mu.Unlock()
	if changed {
		g.publish()
		if g.onChat != nil {
			g.onChat(ChatMessage{Kind: map[bool]string{true: "paused", false: "unpaused"}[on]})
		}
	}
}

// tell sends a private message to one player.
func (g *Game) tell(id uint32, text string) {
	if g.onTell != nil {
		g.onTell(id, text)
	}
	g.say("server", "client", int(id), text)
}

// announce writes to the chat as the server itself. Actions: 3 everyone, 4 a hospital, 5 one player.
func (g *Game) announce(action, dest int, id uint32, text string) error {
	switch action {
	case 4:
		return g.say("server", "company", int(id)+1, text)
	case 5:
		return g.say("server", "client", int(id), text)
	}
	return g.say("server", "all", 0, text)
}

func (g *Game) takeClosed() map[int]int {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := g.closed
	g.closed = map[int]int{}
	return out
}

func (g *Game) setKey(uint32, string) {}

func (g *Game) refreshCompanies() { go g.refresh(context.Background()) }

// script carries out the changes that rules and messages ask for.
func (g *Game) script(ctx context.Context, req map[string]any) ([]json.RawMessage, error) {
	op, _ := req["op"].(string)
	company, _ := req["company"].(int)
	var err error
	switch op {
	case "detail":
		for _, c := range g.snapshot().Companies {
			if c.ID == company {
				b, err := json.Marshal(map[string]any{"balance": c.Money, "loan": c.Loan, "name": c.Name, "manager": c.Manager, "colour1": c.Colour, "colour2": c.Colour, "max_loan": -1})
				return []json.RawMessage{b}, err
			}
		}
		return nil, scriptError("no_company")
	case "name", "balance", "loan":
		err = g.edit(ctx, "hospital", map[string]any{"hospital": company, "field": op, "value": req["value"]}, nil)
	default:
		return nil, scriptError("not_available")
	}
	var no gameError
	if errors.As(err, &no) {
		err = scriptError(no.code)
	}
	return nil, err
}

// stepTimes is how long one step of the game lasts at each speed, in milliseconds. Slow speeds step
// as often as the normal one and only the clock of the game goes slower.
var stepTimes = map[string]float64{"Slowest": 54, "Slower": 54, "Normal": 54, "Max speed": 36, "And then some more": 18}

// speedReport measures for one second how many steps the referee runs and how long they take.
func (g *Game) speedReport(ctx context.Context) ([]string, error) {
	var a, b summary
	if err := g.query(ctx, "summary", nil, &a); err != nil {
		return nil, err
	}
	from := time.Now()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(time.Second):
	}
	if err := g.query(ctx, "summary", nil, &b); err != nil {
		return nil, err
	}
	rate, expected := float64(b.Step-a.Step)/time.Since(from).Seconds(), 1000/54.0
	if ms := stepTimes[b.Speed]; ms > 0 {
		expected = 1000 / ms
	}
	in := g.snapshot().Game
	if in.Paused || b.Step == a.Step {
		return []string{"The game stands in " + in.Room}, nil
	}
	return []string{
		fmt.Sprintf("Game loop rate: %.2ffps (expected: %.2ffps)", rate, expected),
		fmt.Sprintf("Game loop times: %.2fms %.2fms %.2fms", b.Cost, b.Cost, b.Cost),
	}, nil
}
