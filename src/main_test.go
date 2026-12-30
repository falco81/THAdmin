package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestRatchet(t *testing.T) {
	key, nonce := bytes.Repeat([]byte{7}, 32), bytes.Repeat([]byte{9}, 24)
	a, _ := newRatchet(key, nonce)
	b, _ := newRatchet(key, nonce)
	for i := 0; i < 5; i++ {
		msg := bytes.Repeat([]byte{byte(i)}, i*37)
		c, err := a.seal(msg, nil)
		if err != nil {
			t.Fatal(err)
		}
		p, err := b.open(c)
		if err != nil || !bytes.Equal(p, msg) {
			t.Fatalf("packet %d: %v", i, err)
		}
	}
}

func TestPassword(t *testing.T) {
	h := hashPassword("long enough 1")
	if !checkPassword(h, "long enough 1") || checkPassword(h, "long enough 2") || checkPassword("x", "y") {
		t.Fatal("password check is broken")
	}
}

func TestQuote(t *testing.T) {
	if q := quote("a\"b\n\\c"); q != `"a\"bc"` {
		t.Fatal(q)
	}
}

func TestSavePath(t *testing.T) {
	s := &server{cfg: &Config{GameDir: "/x"}}
	for _, n := range []string{"../a.json", "a/b.json", ".hidden.json", "a.txt", "", "a..json", "a\x00.json"} {
		if _, ok := s.savePath(n, false); ok {
			t.Errorf("%q must be rejected", n)
		}
	}
	if p, ok := s.savePath("Můj save 1.json", true); !ok || p != "/x/var/admin/saves/Můj save 1.json" {
		t.Error(p, ok)
	}
}

func TestCompleteSave(t *testing.T) {
	d := t.TempDir()
	w := func(n, c string) string { p := filepath.Join(d, n); os.WriteFile(p, []byte(c), 0600); return p }
	good := `{"format":1,"name":"Room","parts":["QUJD"],"step":0}`
	if completeSave(w("a", good[:40])) || !completeSave(w("b", good)) || completeSave(w("c", `{"format":1,"name":"Room","parts":[]}`)) || readable(filepath.Join(d, "b")) != nil {
		t.Fatal("incomplete saves are not recognised")
	}
}

func TestSecretsHidden(t *testing.T) {
	for _, l := range []string{`setting network.server_password "abc def"`, `rcon_pw = abc def`} {
		if r := secretArg.ReplaceAllString(l, "${1}…"); bytes.Contains([]byte(r), []byte("def")) {
			t.Error(r)
		}
	}
}
