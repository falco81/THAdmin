package main

import (
	"context"
	"encoding/json"
	"log"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The game has no place for icons of its own in the list of players and takes pictures out of names,
// but the server may rename a player. A role is shown by a tag in front of the name. The rest of the
// application only sees the name without it.

const badgesOption = "role_tags"

// validTag begins with a sign, so that no part of an ordinary name is taken for a tag. The signs are
// those that the font of the game has.
var validTag = regexp.MustCompile(`^[!#$%&'()*+,\-./:;<=>?@\[\]^_{|}~©®¤§¶«»№°·™€£‹›][!#$%&'()*+,\-./:;<=>?@\[\]^_{|}~©®¤§¶«»№°·™€£‹›\p{Latin}0-9]{0,11}$`)

type badges struct {
	mu   sync.RWMutex
	Tags map[string]string `json:"tags"` // by role, empty for none
	Old  []string          `json:"old"`  // used before, still taken from names
}

func standardBadges() map[string]string {
	return map[string]string{roleAdmin: "[Admin]", roleModerator: "[Mod]", roleTrusted: "[VIP]"}
}

func (b *badges) tag(role string) string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.Tags[role]
}

func (b *badges) all() map[string]string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	out := map[string]string{}
	for k, v := range b.Tags {
		out[k] = v
	}
	return out
}

func (b *badges) words() []string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return slices.Collect(maps.Values(b.Tags))
}

// bare takes the tags from the beginning of a name.
func (b *badges) bare(raw string) string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	name := cleanText(raw)
	for again := true; again; {
		again = false
		for _, tag := range slices.AppendSeq(slices.Clone(b.Old), maps.Values(b.Tags)) {
			if tag == "" || len(name) < len(tag) || !strings.EqualFold(name[:len(tag)], tag) {
				continue
			}
			if rest := strings.TrimSpace(name[len(tag):]); rest != "" {
				name, again = rest, true
			}
		}
	}
	return name
}

func (s *server) loadBadges() {
	b := &s.badges
	b.Tags = standardBadges()
	text, err := s.db.option(badgesOption)
	if err != nil || text == "" {
		return
	}
	saved := struct {
		Tags map[string]string
		Old  []string
	}{}
	if err := json.Unmarshal([]byte(text), &saved); err != nil {
		log.Printf("roles: %v", err)
		return
	}
	for _, d := range s.roles.all() {
		role := d.ID
		if t, ok := saved.Tags[role]; ok && (t == "" || validTag.MatchString(t)) {
			b.Tags[role] = t
		}
	}
	b.Old = saved.Old
}

// setBadge changes the tag of a role. The old one is still taken from names.
func (s *server) setBadge(role, tag string, gone bool) error {
	b := &s.badges
	b.mu.Lock()
	old := b.Tags[role]
	b.Old = slices.DeleteFunc(b.Old, func(t string) bool { return t == old })
	if old != "" {
		b.Old = append(b.Old, old)
	}
	b.Old = b.Old[max(0, len(b.Old)-20):]
	if b.Tags[role] = tag; gone {
		delete(b.Tags, role)
	}
	text, err := json.Marshal(map[string]any{"tags": b.Tags, "old": b.Old})
	b.mu.Unlock()
	if err != nil {
		return err
	}
	return s.db.setOption(badgesOption, string(text))
}

func (s *server) postBadges(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct{ Role, Tag string }
	if !readJSON(w, r, &in) {
		return
	}
	in.Tag = strings.TrimSpace(in.Tag)
	if s.roles.get(in.Role) == nil {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	if in.Tag != "" && !validTag.MatchString(in.Tag) {
		fail(w, http.StatusBadRequest, "role_tag")
		return
	}
	if err := s.setBadge(in.Role, in.Tag, false); err != nil {
		oops(w, err)
		return
	}
	said := in.Role
	if d := s.roles.get(in.Role); d != nil && d.Name != "" {
		said = d.Name
	}
	s.log(a, "role_tag", "%s: %s", said, in.Tag)
	s.hub.broadcast("history", nil)
	reply(w, map[string]bool{"ok": true})
}

// renameTime is what somebody has for joining again with another name before the next warning.
const renameTime = time.Minute

// countedName is the last forbidden name of a client, so that it counts once.
type countedName struct {
	raw string
	at  time.Time
}

// watchBadges keeps the names in the game. Players rename themselves and join again, and nobody
// without a role may put such a tag in front of the name.
// watchBadges gives the tags to the game server, which puts them in front of names in the chat, and watches the
// names of players. OpenTH cannot change a name, so who uses a forbidden one is told to choose another.
func (s *server) watchBadges(ctx context.Context) {
	counted, sent, loads := map[uint32]countedName{}, "", -1
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		snap := s.game.snapshot()
		if !snap.Game.Connected {
			loads = -1
			continue
		}
		here, tags := map[uint32]bool{}, map[string]string{}
		allowed := s.rules.keepNames(snap.Clients)
		for _, c := range snap.Clients {
			here[c.ID] = true
			if c.Key == "" || c.Name == "" {
				continue
			}
			s.rules.nameSeen(c, c.Name, true)
			role := s.roleOf(c.Key)
			if tag := s.badges.tag(role); tag != "" {
				tags[strconv.FormatUint(uint64(c.ID), 10)] = tag
			}
			if role != "" || c.Web || !s.rules.current().on(teamNames) || allowed(c) == c.Name {
				delete(counted, c.ID)
			} else if x := counted[c.ID]; x.raw != c.raw || time.Since(x.at) > renameTime {
				counted[c.ID] = countedName{c.raw, time.Now()}
				s.rules.nameOffence(ctx, c)
			}
		}
		if text, _ := json.Marshal(tags); string(text) != sent || loads != snap.Game.Loads {
			if err := s.game.call(ctx, "tags", map[string]any{"tags": tags}, nil); err == nil || loads != snap.Game.Loads {
				sent, loads = string(text), snap.Game.Loads // (an older server is asked once)
			}
		}
		s.rules.names.tidy(here, time.Now())
		for id := range counted {
			if !here[id] {
				delete(counted, id)
			}
		}
	}
}
