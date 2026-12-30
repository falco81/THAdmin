// THAdmin is a web administration interface for an OpenTH dedicated server.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

var version = "dev"

// DBConfig holds the database connection.
type DBConfig struct {
	Address  string `json:"address"` // host:port or an absolute socket path
	Name     string `json:"name"`
	User     string `json:"user"`
	Password string `json:"password"`
}

// Config is read from /etc/THAdmin/config.json.
type Config struct {
	Listen    string   `json:"listen"`
	GameAddr  string   `json:"game_address"`
	AdminAddr string   `json:"admin_socket"`
	GameDir   string   `json:"openth_dir"`
	Service   string   `json:"openth_service"`
	WebDir    string   `json:"web_dir"`
	DB        DBConfig `json:"database"`

	path string
}

func loadConfig(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	c := &Config{Listen: "127.0.0.1:8090", GameAddr: "127.0.0.1:47800", AdminAddr: "/opt/OpenTH/var/admin/admin.sock",
		GameDir: "/opt/OpenTH", Service: "openth.service", WebDir: "/opt/THAdmin/web"}
	c.path = path
	if err := json.Unmarshal(b, c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

func main() {
	log.SetFlags(0)
	cfgPath := flag.String("config", "/etc/THAdmin/config.json", "configuration file")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `THAdmin %s

Usage: thadmin [--config FILE] COMMAND

Commands:
  serve              run the web service
  set-password NAME  create an administrator or reset a password (read from standard input)
  update VERSION     download, verify and install a release (as root, used by the web interface)
  restore FILE [--yes] [--only app|game] [--password-file FILE]
                     show what is in a backup, with --yes put it back (as root)
  migrate            create or update the database tables
  version            print the version
`, version)
	}
	flag.Parse()
	if flag.Arg(0) == "version" {
		fmt.Println(version)
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	var err error
	switch flag.Arg(0) {
	case "restore":
		var cfg *Config
		if cfg, err = loadConfig(*cfgPath); err == nil {
			err = runRestore(ctx, cfg, flag.Args()[1:])
		}
	case "serve", "migrate", "set-password", "update":
		var cfg *Config
		var db *store
		if cfg, err = loadConfig(*cfgPath); err != nil {
			break
		}
		if db, err = openStore(ctx, cfg.DB); err != nil {
			break
		}
		switch flag.Arg(0) {
		case "serve":
			err = serve(ctx, cfg, db)
		case "set-password":
			err = setPassword(db, flag.Arg(1))
		case "update":
			err = runUpdate(ctx, db, flag.Arg(1))
		}
	default:
		flag.Usage()
		os.Exit(2)
	}
	if err != nil {
		log.Fatal("error: ", err)
	}
}

func setPassword(db *store, name string) error {
	if !adminName.MatchString(name) {
		return errors.New("the name must have 2-32 letters, digits, dots, dashes or underscores")
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	pw := strings.TrimRight(line, "\r\n")
	if pw == "" && err != nil {
		return errors.New("no password on standard input")
	}
	if validPassword(pw) != nil {
		return errors.New("the password must have at least 10 characters")
	}
	_, err = db.db.Exec(`INSERT INTO admins (name,password,created) VALUES (?,?,?) ON DUPLICATE KEY UPDATE password=VALUES(password)`, name, hashPassword(pw), time.Now().UTC())
	if err != nil {
		return err
	}
	_, err = db.db.Exec(`DELETE s FROM sessions s JOIN admins a ON a.id=s.admin_id WHERE a.name=?`, name)
	return err
}

func serve(ctx context.Context, cfg *Config, db *store) error {
	ctx, quit := context.WithCancel(ctx)
	defer quit()
	hub := newHub()
	s := &server{quit: quit, cfg: cfg, db: db, hub: hub, limit: newThrottle()}
	s.backups = backups{srv: s, dir: backupState}
	s.messages = messages{srv: s, turn: map[string]int{}, sent: map[string]time.Time{}, firsts: map[uint32]bool{}}
	if err := s.messages.load(); err != nil {
		return err
	}
	s.rules = rules{srv: s, mapLoads: -1, warned: map[string]*warnings{}, spoke: map[uint32][]time.Time{}}
	if err := s.rules.load(); err != nil {
		return err
	}
	s.rules.loadWarnings()
	s.rules.loadPenalties()
	s.history = history{srv: s, here: map[uint32]*visit{}}
	if err := s.loadRoleDefs(); err != nil {
		return err
	}
	if err := s.loadRoles(); err != nil {
		return err
	}
	s.game = newGame(cfg.AdminAddr, stateDir, hub)
	s.loadBadges()
	s.game.bare = s.badges.bare
	s.game.onRcon = func(cmd string) { s.rules.names.given(cmd, s.badges.bare) }
	s.game.onChat = s.recordChat
	s.game.onTell = func(id uint32, text string) { s.history.told("answer", []uint32{id}, 0, text) }
	s.game.onClient = func(c Client) { s.rememberPlayer(ctx, c) }
	s.game.onClosed = s.forgetCompany
	s.game.isOpen = s.open.shown
	s.game.powers = s.powers.of
	s.game.missing = func() bool { return gameMissing(cfg) }
	if err := s.loadOpen(); err != nil {
		return err
	}
	s.game.onReady = func() {
		s.giveConsole(ctx)
		s.applyManaged(ctx)
	}
	if err := s.loadMeta(); err != nil {
		return err
	}
	go s.game.run(ctx)
	go hub.stateLoop(ctx, s.game.snapshot)
	go s.background(ctx)
	go s.watchOpen(ctx)
	go s.watchBadges(ctx)
	go s.watchPowers(ctx)
	go s.watchStatus(ctx)
	go s.watchUpdates(ctx)
	go s.backups.watch(ctx)
	go s.messages.watch(ctx)
	go s.rules.watch(ctx)
	go s.history.watch(ctx)

	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: s.routes(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		srv.Shutdown(c)
		srv.Close()
	}()
	log.Printf("THAdmin %s listening on %s", version, cfg.Listen)
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func (s *server) background(ctx context.Context) {
	sample, clean := time.NewTicker(5*time.Minute), time.NewTicker(time.Hour)
	defer sample.Stop()
	defer clean.Stop()
	first := time.After(20 * time.Second)
	take := func() {
		if snap := s.game.snapshot(); snap.Game.Connected {
			if err := s.db.sample(snap.Companies); err != nil {
				log.Printf("statistics: %v", err)
			}
		}
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-first:
			take()
		case <-sample.C:
			take()
		case <-clean.C:
			s.db.cleanup()
		}
	}
}
