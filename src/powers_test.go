package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

func testRoles() *server {
	s := &server{}
	s.roles.use(append(standardRoles(), &roleDef{ID: "r1", Name: "Sponsor", Powers: []string{"money", "staff"}}, &roleDef{ID: "r2", Name: "Helper", Commands: true, Powers: []string{}}))
	s.roles.keys = map[string]string{"A": "r1", "B": roleAdmin, "C": "r2", "D": "gone"}
	s.roles.own = map[string]map[string]bool{"A": {"money": false, "safe": true}, "E": {"research": true}}
	return s
}

func TestPowersOf(t *testing.T) {
	s := testRoles()
	for key, want := range map[string]string{"A": "safe staff", "B": "", "D": "", "E": "research", "": ""} {
		if got := strings.Join(s.powersOf(key), " "); got != want {
			t.Errorf("%q has %q instead of %q", key, got, want)
		}
	}
	if !s.free("B") || s.free("A") || s.free("C") || s.free("D") || !s.mayCommand("C") || s.mayCommand("A") {
		t.Error("the rights of roles are wrong")
	}
	if !s.anyPower("safe") || s.anyPower("epidemics") {
		t.Error("anyPower is wrong")
	}
}

func TestInheritedRights(t *testing.T) {
	s := &server{}
	s.roles.use(append(standardRoles(), &roleDef{ID: "a", Parent: roleModerator, Deny: []string{"free"}, Powers: []string{"money"}},
		&roleDef{ID: "b", Parent: "a", Deny: []string{"money"}, Powers: []string{"safe"}}, &roleDef{ID: "c", Parent: "b", Free: true},
		&roleDef{ID: "x", Parent: "y", Powers: []string{"staff"}}, &roleDef{ID: "y", Parent: "x"}, &roleDef{ID: "z", Parent: "gone", Commands: true}))
	for id, want := range map[string]string{"a": "commands money", "b": "commands safe", "c": "free commands safe", "x": "staff", "y": "staff", "z": "commands", roleTrusted: "free"} {
		if got := strings.Join(s.roles.get(id).Has, " "); got != want {
			t.Errorf("%s has %q instead of %q", id, got, want)
		}
	}
	if !inherits(s.roles.defs, "c", "a") || !inherits(s.roles.defs, "x", "y") || inherits(s.roles.defs, "a", "c") || inherits(s.roles.defs, "z", "a") {
		t.Error("inherits is wrong")
	}
	s.roles.keys = map[string]string{"K": "c"}
	if !s.free("K") || !s.mayCommand("K") || strings.Join(s.powersOf("K"), " ") != "safe" || !s.anyPower("safe") {
		t.Error("a player does not have what the role takes over")
	}
}

func TestRoomPowers(t *testing.T) {
	s := testRoles()
	s.roles.keys, s.roles.own = map[string]string{nameKey("Ann"): "r1", "A": "r1"}, map[string]map[string]bool{nameKey("bob"): {"research": true}, "A": {"safe": true}}
	var r RoomInfo
	json.Unmarshal([]byte(`{"clients":[{"name":"ann","hospital":1},{"name":"Bob","hospital":1},{"name":"Ann","hospital":255},{"name":"Ann","hospital":2,"bot":true},{"name":"Ann","hospital":3,"standin":true}]}`), &r)
	got := roomPowers(&r, map[int][]string{2: {"A"}, 3: {"nobody"}}, s.powersOf)
	if len(got) != 2 || strings.Join(got[1], " ") != "money staff research" || strings.Join(got[2], " ") != "safe" {
		t.Errorf("wrong powers: %v", got)
	}
}

func TestBatch(t *testing.T) {
	for text, want := range map[string]bool{`{"list":[{"op":"hospital"},{"op":"staff"}]}`: true, `{"list":[]}`: false, `{}`: false, `{"list":[{"op":"lua"}]}`: false,
		`{"list":[{"op":"hospital"},{"op":"batch","list":[{"op":"lua"}]}]}`: false, `{"list":["x"]}`: false} {
		var args map[string]any
		json.Unmarshal([]byte(text), &args)
		if inBatch(args) != want {
			t.Errorf("%s: %v", text, !want)
		}
	}
}

func TestHelpedCompanies(t *testing.T) {
	var p powers
	snap := Snapshot{Game: GameInfo{Seed: 9, Powers: true}, Companies: []Company{{ID: 1, Founded: 1950}, {ID: 2, Founded: 1950}}}
	p.set(snap, map[int][]string{1: {"money"}, 2: {"safe"}})
	p.set(snap, map[int][]string{2: {"safe"}})
	if _, helped := p.of(1, "9/1950"); !helped {
		t.Error("the money of a company is forgotten at once")
	}
	if list, helped := p.of(2, "9/1950"); helped || !slices.Equal(list, []string{"safe"}) {
		t.Error("safety is no advantage in a contest")
	}
	run := contestRun{Firms: map[string]*contestFirm{}}
	run.update(Snapshot{Companies: []Company{{ID: 1, Founded: 1950, Value: 5, helped: true}, {ID: 2, Founded: 1950, Value: 1}}})
	run.update(Snapshot{Companies: []Company{{ID: 1, Founded: 1950, Value: 500}, {ID: 2, Founded: 1950, Value: 3}}})
	if list := run.ranking(); len(list) != 1 || list[0].ID != 2 {
		t.Errorf("a company with powers takes part: %v", list)
	}
	if v := richest(Snapshot{Companies: []Company{{Value: 900, helped: true}, {Value: 7}}}); v != 7 {
		t.Errorf("richest is %d", v)
	}
	g, _ := parseRules("")
	r := g.Rules["away_delete"]
	r.On = true
	g.Rules["away_delete"] = r
	if rule, _ := g.next(awayCompany{idle: 99 * secondsInDay, vehicles: 1, safe: true}); rule != "" {
		t.Error("a rule touches an invincible company")
	}
}

func TestShownWarnings(t *testing.T) {
	now := time.Now()
	g, _ := parseRules("")
	for _, k := range []string{"bad_words", banRule} {
		r := g.Rules[k]
		r.On, r.Forget, r.Within = true, 0, 0
		if r.Number = 2; k == banRule {
			r.Number = 3
		}
		g.Rules[k] = r
	}
	r := &rules{warned: map[string]*warnings{"bad_words K": {Rule: "bad_words", Who: "K", Count: 5, Last: now}, "flood K": {Rule: "flood", Who: "K", Count: 1, Last: now}}}
	r.penal.Strikes = map[string][]time.Time{"K": {now, now, now, now}}
	r.set = g
	list := r.warningsNow()["K"]
	for _, w := range list {
		switch w.Rule {
		case "bad_words": // the limit was lowered
			if w.Count != 2 || w.Of != 2 || w.Until != nil {
				t.Errorf("wrong: %+v", w)
			}
		case banRule: // never forgotten, and the next one brings the ban
			if w.Count != 2 || w.Of != 3 || w.Until != nil {
				t.Errorf("wrong: %+v", w)
			}
		default:
			t.Errorf("a rule that is off warns: %+v", w)
		}
	}
	if len(list) != 2 {
		t.Errorf("%d warnings", len(list))
	}
}
