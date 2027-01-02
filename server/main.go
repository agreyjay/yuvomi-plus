package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata"
)

const (
	apiRoot     = "/api/extensions/"
	adminModule = "yuvomi-plus"
	adminPrefix = apiRoot + adminModule + "/"
)

// Yuvomi allows 300 requests a minute from the whole companion. Reuse its
// answers about a session briefly, so a sign-out still takes effect in seconds.
const sessionCache = 5 * time.Second

const csrfCookie = "__Host-plus-csrf"

type status int

func (s status) Error() string { return fmt.Sprintf("request refused (%d)", s) }

type identity struct {
	installed map[string]string // Module versions, for administration only.
	writable  []string          // Features to include in backup and restore.
	Actor     person            `json:"actor"`
	Members   []person          `json:"members"`
	Admin     bool              `json:"admin"`
	Write     bool              `json:"write"`
	CSRF      string            `json:"csrf"`
}
type app struct {
	db               *sql.DB
	origin, upstream string
	secret           [32]byte
	client           *http.Client
	today            func() int
	mu               sync.Mutex
	answers          map[string]answer
}
type answer struct {
	body    []byte
	expires time.Time
}

func newApp(db *sql.DB, origin, upstream string, today func() int) *app {
	a := &app{db: db, origin: origin, upstream: upstream, today: today, answers: map[string]answer{}}
	rand.Read(a.secret[:])
	a.client = &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return a
}

type account struct {
	ID   int    `json:"id"`
	Name string `json:"display_name"`
}

// Ask Yuvomi on behalf of one session. Keep only successful answers, under the
// session's keyed hash so that no one else can receive them.
func (a *app) ask(ctx context.Context, cookie *http.Cookie, session, path string, dest any) error {
	key, now := session+" "+path, time.Now()
	a.mu.Lock()
	saved, ok := a.answers[key]
	a.mu.Unlock()
	if ok && now.Before(saved.expires) {
		return json.Unmarshal(saved.body, dest)
	}
	req, err := http.NewRequestWithContext(ctx, "GET", a.upstream+"/api/v1/"+path, nil)
	if err != nil {
		return err
	}
	req.AddCookie(cookie)
	resp, err := a.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 200:
	case 401, 403, 429:
		return status(resp.StatusCode)
	default:
		return status(503)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return err
	}
	if err = json.Unmarshal(body, dest); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	maps.DeleteFunc(a.answers, func(_ string, old answer) bool { return !now.Before(old.expires) })
	a.answers[key] = answer{body, now.Add(sessionCache)}
	return nil
}

func (a *app) authenticate(r *http.Request, module string, members bool) (identity, error) {
	var who identity
	cookie, err := r.Cookie("yuvomi.sid")
	if err != nil {
		cookie, err = r.Cookie("oikos.sid")
	}
	if err != nil || cookie.Value == "" {
		return who, status(401)
	}
	mac := hmac.New(sha256.New, a.secret[:])
	mac.Write([]byte(cookie.Name + "=" + cookie.Value))
	who.CSRF = hex.EncodeToString(mac.Sum(nil))
	if r.Method == "POST" {
		token, err := r.Cookie(csrfCookie)
		if err != nil || r.Header.Get("Origin") != a.origin || !hmac.Equal([]byte(token.Value), []byte(who.CSRF)) || !hmac.Equal([]byte(r.Header.Get("X-Plus-CSRF")), []byte(who.CSRF)) {
			return who, status(403)
		}
	}
	read := func(path string, dest any) error {
		return a.ask(r.Context(), cookie, who.CSRF, path, dest)
	}
	var me struct {
		User        account
		Permissions struct {
			Admin   bool
			Modules map[string]string
		}
	}
	if err = read("auth/me", &me); err != nil {
		return who, err
	}
	if me.User.ID <= 0 {
		return who, status(401)
	}
	access := me.Permissions.Modules["ext:"+module]
	who.Write = access == "write"
	who.Admin = who.Write && me.Permissions.Admin
	if !who.Write && (access != "read" || r.Method == "POST") {
		return who, status(403)
	}
	if module == adminModule && !who.Admin {
		return who, status(403)
	}
	var modules struct {
		Data []struct {
			ID, Status, Version string
			Enabled             bool
		}
	}
	if err = read("modules", &modules); err != nil {
		return who, err
	}
	enabled := func(id string) bool {
		for _, m := range modules.Data {
			if m.ID == id && m.Status == "enabled" && m.Enabled {
				return true
			}
		}
		return false
	}
	if !enabled(module) {
		return who, status(403)
	}
	who.Actor = person{me.User.ID, me.User.Name}
	if module == adminModule {
		who.installed = make(map[string]string)
		for _, m := range modules.Data {
			who.installed[m.ID] = m.Version
		}
		for _, f := range features {
			if enabled(f.id) && me.Permissions.Modules["ext:"+f.id] == "write" {
				who.writable = append(who.writable, f.id)
			}
		}
	}
	if !members {
		return who, nil
	}
	who.Members = []person{who.Actor}
	if who.Admin || me.Permissions.Modules["family"] != "none" {
		var roster struct{ Data []account }
		if err = read("family/members", &roster); err != nil {
			if !who.Admin && errors.Is(err, status(403)) {
				return who, nil
			}
			return who, err
		}
		for _, m := range roster.Data {
			if m.ID != who.Actor.ID {
				who.Members = append(who.Members, person{m.ID, m.Name})
			}
		}
	}
	return who, nil
}

// Serve one feature request and return the state to send with its CSRF token.
func (a *app) serve(r *http.Request) (any, string, error) {
	path, ok := strings.CutPrefix(r.URL.Path, apiRoot)
	id, action, _ := strings.Cut(path, "/")
	f, known := findFeature(id)
	if !ok || !known || action != "state" && !slices.Contains(f.writes, action) {
		return nil, "", status(404)
	}
	if action == "state" && r.Method != "GET" || action != "state" && r.Method != "POST" {
		return nil, "", status(405)
	}
	who, err := a.authenticate(r, f.id, f.members)
	if err != nil {
		return nil, "", err
	}
	var body []byte
	if action != "state" {
		if err = checkContract(r, f.contract); err != nil {
			return nil, "", err
		}
		if body, err = readJSON(r, f.maxBody); err != nil {
			return nil, "", err
		}
	}
	state, err := f.handle(a, who, action, body)
	return state, who.CSRF, err
}

func setCSRFCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{Name: csrfCookie, Value: token, Secure: true, HttpOnly: true, Path: "/", SameSite: http.SameSiteStrictMode})
}

func (a *app) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.URL.Path == "/health" && r.Method == "GET" {
		io.WriteString(w, `{"ok":true}`)
		return
	}
	if r.URL.Path == adminPrefix+"updates" {
		if err := a.updates(w, r); err != nil {
			writeError(w, err)
		}
		return
	}
	if r.URL.Path == adminPrefix+"backup" || r.URL.Path == adminPrefix+"restore" {
		if err := a.transfer(w, r); err != nil {
			writeError(w, err)
		}
		return
	}
	state, csrf, err := a.serve(r)
	if err != nil {
		writeError(w, err)
		return
	}
	setCSRFCookie(w, csrf)
	json.NewEncoder(w).Encode(state)
}

func origin(key string) string {
	raw := os.Getenv(key)
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || raw != u.Scheme+"://"+u.Host || !(u.Scheme == "https" || key == "YUVOMI_URL" && u.Scheme == "http") {
		log.Fatal("Invalid origin for ", key)
	}
	return raw
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "health" {
		client := http.Client{Timeout: 3 * time.Second}
		resp, err := client.Get("http://127.0.0.1:8080/health")
		if err != nil || resp.StatusCode != 200 {
			os.Exit(1)
		}
		resp.Body.Close()
		return
	}
	syscall.Umask(0077)
	tz := os.Getenv("TZ")
	loc, err := time.LoadLocation(tz)
	if err != nil || tz == "" || tz == "Local" {
		log.Fatal("Set TZ to the household IANA time zone")
	}
	today := func() int { return civilDay(time.Now().In(loc)) }
	public, internal := origin("PUBLIC_ORIGIN"), origin("YUVOMI_URL")
	path := os.Getenv("DATA_FILE")
	if path == "" {
		path = "/data/plus.sqlite"
	}
	db, err := openDB(path, today())
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	srv := &http.Server{Addr: ":8080", Handler: newApp(db, public, internal, today), ReadTimeout: 10 * time.Second, WriteTimeout: 25 * time.Second, IdleTimeout: 60 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	done := make(chan struct{})
	go func() {
		<-ctx.Done()
		deadline, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		srv.Shutdown(deadline)
		close(done)
	}()
	log.Print("Yuvomi Plus listening on port 8080")
	if err = srv.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatal(err)
	}
	<-done
}

func writeError(w http.ResponseWriter, err error) {
	var code status
	if !errors.As(err, &code) {
		log.Printf("Plus request unavailable (%T)", err)
		code = 503
	}
	w.WriteHeader(int(code))
	json.NewEncoder(w).Encode(map[string]int{"status": int(code)})
}
