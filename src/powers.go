package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// Powers make the game easier for a player. OpenTH knows no powers of players, so the hospital in which the
// player is right now has them, in every room. The referee carries them out (referee_admin.lua of the server).
//
//	money       the account of the hospital is always full
//	safe        debts are erased, and the rules neither open nor delete the hospital, also while its owner is away
//	reputation  the reputation stays high
//	staff       nobody gets tired and everybody is happy
//	patients    patients stay healthy and content, and those who are dying go first
//	machines    machines never break and the heating works
//	epidemics   no epidemics
//	research    everything is researched
var powerNames = []string{"money", "safe", "reputation", "staff", "patients", "machines", "epidemics", "research"}

// helpedTime is how long the figures of a hospital may still show the help it had.
const helpedTime = 20 * time.Minute

type powers struct {
	mu     sync.RWMutex
	now    map[int][]string     // by hospital of the room that is shown
	helped map[string]time.Time // when a hospital last had an advantage
}

// tidyPowers puts powers in their order and leaves out what is not one.
func tidyPowers(list []string) []string {
	return slices.DeleteFunc(slices.Clone(powerNames), func(p string) bool { return !slices.Contains(list, p) })
}

// powersOf is what a player has: the role, and over it what was set for the player.
func (s *server) powersOf(key string) []string {
	if key == "" {
		return []string{}
	}
	s.roles.mu.RLock()
	defer s.roles.mu.RUnlock()
	own, out := s.roles.own[key], []string{}
	has := []string{}
	if d := s.roles.defs[s.roles.keys[key]]; d != nil {
		has = d.Has
	}
	for _, p := range powerNames {
		if on, set := own[p]; on || !set && slices.Contains(has, p) {
			out = append(out, p)
		}
	}
	return out
}

// anyPower tells whether somebody may have a power at all.
func (s *server) anyPower(name string) bool {
	s.roles.mu.RLock()
	defer s.roles.mu.RUnlock()
	for _, r := range s.roles.keys {
		if d := s.roles.defs[r]; d != nil && slices.Contains(d.Has, name) {
			return true
		}
	}
	for _, own := range s.roles.own {
		if own[name] {
			return true
		}
	}
	return false
}

// roomPowers finds the powers of all hospitals of a room. Owners matter only for the safety of their hospital.
func roomPowers(r *RoomInfo, owners map[int][]string, of func(key string) []string) map[int][]string {
	has := map[int][]string{}
	for _, c := range r.Clients {
		if !c.Bot && !c.StandIn && c.Hospital >= 1 && c.Hospital <= 8 {
			has[c.Hospital] = append(has[c.Hospital], of(nameKey(c.Name))...)
		}
	}
	for id, keys := range owners {
		for _, k := range keys {
			if slices.Contains(of(k), "safe") {
				has[id] = append(has[id], "safe")
			}
		}
	}
	out := map[int][]string{}
	for id, list := range has {
		if list = tidyPowers(list); len(list) > 0 {
			out[id] = list
		}
	}
	return out
}

// of is asked for every state that is shown. helped is true when the figures of the hospital are not
// only its own work.
func (p *powers) of(id int, era string) (list []string, helped bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	list = p.now[id]
	if list == nil {
		list = []string{}
	}
	at, ok := p.helped[fmt.Sprintf("%d/%s", id, era)]
	return list, ok && time.Since(at) < helpedTime
}

// Giving something needs a short stop of the game, so the referee is only asked whether anything is missing,
// and gets a change to make when it is.
const (
	powersAsk  = 10 * time.Second // while somebody has powers
	powersCalm = time.Minute      // while nobody has, and between two changes for the same people
)

type powerRow struct {
	H int      `json:"h"`
	P []string `json:"p"`
}

type roomPower struct {
	sent, failed string
	asked, given time.Time
}

// watchPowers gives the hospitals of all running rooms what their players may have.
func (s *server) watchPowers(ctx context.Context) {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	known, owned := map[string]*roomPower{}, time.Time{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		snap := s.game.snapshot()
		if !snap.Game.Connected {
			clear(known)
			continue
		}
		owners := map[int][]string{}
		if s.anyPower("safe") {
			if time.Since(owned) > time.Minute {
				owned = time.Now()
				if _, err := s.rules.permanentKeys(ctx); err != nil {
					log.Printf("powers: %v", err)
				}
			}
			owners = s.rules.ownersNow()
		}
		seen := map[string]*roomPower{}
		for _, r := range s.game.rooms() {
			own := map[int][]string{}
			if r.Name == snap.Game.Room {
				own = owners
			}
			now := roomPowers(&r, own, s.powersOf)
			if r.Name == snap.Game.Room {
				s.powers.set(snap, now)
			}
			if !r.Referee || r.State != "running" {
				continue
			}
			// (Another game in the same room is asked from the beginning.)
			id := fmt.Sprintf("%s/%d/%f", r.Name, r.Seed, r.Started)
			k := known[id]
			if k == nil {
				k = &roomPower{sent: "-"}
			}
			seen[id] = k
			if !r.Empty {
				s.givePowers(ctx, r.Name, k, now)
			}
		}
		known = seen
	}
}

func (s *server) givePowers(ctx context.Context, room string, k *roomPower, now map[int][]string) {
	list := []powerRow{}
	for _, id := range slices.Sorted(maps.Keys(now)) {
		list = append(list, powerRow{id, now[id]})
	}
	b, _ := json.Marshal(list)
	text, wait := string(b), powersAsk
	if len(list) == 0 {
		wait = powersCalm
	}
	if changed := text != k.sent; k.failed != "" && time.Since(k.asked) < powersAsk || !changed && time.Since(k.asked) < wait {
		return
	} else if changed {
		k.given = time.Time{}
		s.game.publish()
	}
	k.asked = time.Now()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	args := map[string]any{"room": room, "what": "powers", "args": map[string]any{"list": list}}
	var need []struct{ Power string }
	err := s.game.call(ctx, "query", args, &need)
	if err == nil && len(need) > 0 {
		if urgent := slices.ContainsFunc(need, func(n struct{ Power string }) bool { return n.Power == "safe" }); !urgent && time.Since(k.given) < powersCalm {
			return
		}
		k.given = time.Now()
		err = s.game.call(ctx, "edit", args, nil)
	}
	var no gameError
	s.game.mu.Lock()
	s.game.noPowers = errors.As(err, &no) && strings.HasPrefix(no.code, "unknown")
	s.game.mu.Unlock()
	if err == nil {
		k.sent, k.failed = text, ""
	} else if k.failed != err.Error() { // tried again, but said once
		k.failed = err.Error()
		log.Printf("powers: %s: %v", room, err)
	}
}

func (p *powers) set(s Snapshot, now map[int][]string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.now = now
	if p.helped == nil {
		p.helped = map[string]time.Time{}
	}
	for _, c := range s.Companies {
		if slices.ContainsFunc(now[c.ID], func(x string) bool { return x != "safe" }) && s.Game.Powers {
			p.helped[fmt.Sprintf("%d/%d/%d", c.ID, s.Game.Seed, c.Founded)] = time.Now()
		}
	}
	for k, t := range p.helped {
		if time.Since(t) > helpedTime {
			delete(p.helped, k)
		}
	}
}

// postPowers sets what one player has regardless of the role. What is left out goes by the role.
func (s *server) postPowers(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct {
		Key    string
		Powers map[string]bool
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Key = strings.ToUpper(in.Key)
	bad := in.Key == noKey || !validKey(in.Key)
	for p := range in.Powers {
		bad = bad || !slices.Contains(powerNames, p)
	}
	if bad {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	text := ""
	if len(in.Powers) > 0 {
		b, _ := json.Marshal(in.Powers)
		text = string(b)
	}
	name := s.db.playerName(in.Key)
	_, err := s.db.db.Exec(`INSERT INTO players (pubkey,name,seen,powers) VALUES (?,?,?,?) ON DUPLICATE KEY UPDATE powers=VALUES(powers)`, in.Key, name, time.Now().UTC(), text)
	if err = errors.Join(err, s.loadRoles()); err != nil {
		oops(w, err)
		return
	}
	said := []string{}
	for _, p := range powerNames {
		if on, ok := in.Powers[p]; ok {
			said = append(said, p+" "+map[bool]string{true: "on", false: "off"}[on])
		}
	}
	if len(said) == 0 {
		said = append(said, "–")
	}
	s.log(a, "player_powers", "%s: %s", name, strings.Join(said, ", "))
	s.hub.broadcast("history", nil)
	reply(w, map[string]bool{"ok": true})
}
