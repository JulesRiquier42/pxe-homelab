package server

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var web embed.FS

type Config struct{ Listen, BaseURL, DataDir, Assistant, Cert, Key string }
type Event struct {
	Time      time.Time `json:"time"`
	Message   string    `json:"message"`
	MessageEN string    `json:"messageEn"`
	Level     string    `json:"level"`
}
type Job struct {
	ID      string    `json:"id"`
	Host    string    `json:"host"`
	Release string    `json:"release"`
	Status  string    `json:"status"`
	Error   string    `json:"error,omitempty"`
	ErrorEN string    `json:"errorEn,omitempty"`
	Plan    Plan      `json:"-"`
	Image   Release   `json:"-"`
	Expires time.Time `json:"-"`
}
type codeEntry struct {
	JobID   string
	Expires time.Time
}
type credential struct {
	Salt       string `json:"salt"`
	Hash       string `json:"hash"`
	Iterations int    `json:"iterations"`
}
type App struct {
	cfg               Config
	ctx               context.Context
	cancel            context.CancelFunc
	lock              *os.File
	http              *http.Server
	mu                sync.Mutex
	credential        credential
	sessions          map[string]time.Time
	codes             map[string]codeEntry
	jobs              map[string]*Job
	catalog           map[string]Release
	extra             map[string]Release
	discoveryMu       sync.Mutex
	discoveryUntil    time.Time
	discoveryWarnings []string
	local             map[string]Release
	busy              map[string]chan struct{}
	lengths           sync.Map // release ID to in-flight HTTP content length
	events            []Event
	watchers          map[chan Event]bool
	attempts          map[string][]time.Time
	refreshing        bool
	catalogErrors     []string
	updated           time.Time
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}

const (
	// Files written before the count was stored always used this value.
	legacyIterations  = 310000
	defaultIterations = 600000
	maxIterations     = 10000000
)

// PBKDF2-HMAC-SHA256 with a 32-byte key.
func derive(password string, salt []byte, iterations int) ([]byte, error) {
	return pbkdf2.Key(sha256.New, password, salt, iterations, 32)
}
func parseCredential(b []byte) (credential, error) {
	cred := credential{Iterations: legacyIterations}
	if e := json.Unmarshal(b, &cred); e != nil {
		return cred, e
	}
	if cred.Iterations < legacyIterations || cred.Iterations > maxIterations {
		return cred, fmt.Errorf("admin.json : nombre d’itérations invalide")
	}
	return cred, nil
}
func makeCredential(password string) credential {
	salt := make([]byte, 16)
	if _, e := rand.Read(salt); e != nil {
		panic(e)
	}
	hash, e := derive(password, salt, defaultIterations)
	if e != nil {
		panic(e)
	}
	return credential{hex.EncodeToString(salt), hex.EncodeToString(hash), defaultIterations}
}
func (a *App) validPassword(p string) bool {
	a.mu.Lock()
	cred := a.credential
	a.mu.Unlock()
	s, e := hex.DecodeString(cred.Salt)
	if e != nil {
		return false
	}
	h, e := hex.DecodeString(cred.Hash)
	if e != nil {
		return false
	}
	got, e := derive(p, s, cred.Iterations)
	return e == nil && subtle.ConstantTimeCompare(h, got) == 1
}

// New refuses a data directory that another instance already uses. Startup
// removes files that only a running instance can need, such as job copies.
func New(c Config) (*App, error) {
	if e := os.MkdirAll(c.DataDir, 0700); e != nil {
		return nil, e
	}
	lock, e := lockDataDir(c.DataDir)
	if e != nil {
		return nil, e
	}
	a, e := newApp(c)
	if e != nil {
		lock.Close()
		return nil, e
	}
	a.lock = lock
	return a, nil
}
func newApp(c Config) (*App, error) {
	u, e := url.Parse(c.BaseURL)
	if e != nil || (u.Scheme != "http" && u.Scheme != "https") || !regexp.MustCompile(`^https?://[a-zA-Z0-9.-]+(:[0-9]+)?$`).MatchString(c.BaseURL) {
		return nil, fmt.Errorf("base-url doit être une origine IPv4 ou DNS HTTP(S), sans chemin")
	}
	if (c.Cert == "") != (c.Key == "") {
		return nil, fmt.Errorf("certificat et clé TLS requis ensemble")
	}
	if e = os.MkdirAll(c.DataDir, 0700); e != nil {
		return nil, e
	}
	if e = os.MkdirAll(filepath.Join(c.DataDir, "media"), 0700); e != nil {
		return nil, e
	}
	if e = os.MkdirAll(filepath.Join(c.DataDir, "jobs"), 0700); e != nil {
		return nil, e
	}
	// Jobs only live in memory, so files left by a previous run are orphans.
	orphans, _ := os.ReadDir(filepath.Join(c.DataDir, "jobs"))
	for _, entry := range orphans {
		if e = os.RemoveAll(filepath.Join(c.DataDir, "jobs", entry.Name())); e != nil {
			return nil, e
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	a := &App{cfg: c, ctx: ctx, cancel: cancel, sessions: map[string]time.Time{}, codes: map[string]codeEntry{}, jobs: map[string]*Job{}, catalog: map[string]Release{}, local: map[string]Release{}, busy: map[string]chan struct{}{}, watchers: map[chan Event]bool{}, attempts: map[string][]time.Time{}}
	credPath := filepath.Join(c.DataDir, "admin.json")
	b, e := os.ReadFile(credPath)
	if os.IsNotExist(e) {
		password := randomHex(16)
		a.credential = makeCredential(password)
		// Write the bootstrap secret before the credential so an interrupted start can be recovered.
		if e = os.WriteFile(filepath.Join(c.DataDir, "bootstrap-password"), []byte(password+"\n"), 0600); e != nil {
			return nil, e
		}
		if e = writeJSON(credPath, a.credential); e != nil {
			return nil, e
		}
	} else if e != nil {
		return nil, e
	} else if a.credential, e = parseCredential(b); e != nil {
		return nil, e
	}
	if b, e = os.ReadFile(filepath.Join(c.DataDir, "catalog.json")); e == nil {
		var rs []Release
		if json.Unmarshal(b, &rs) == nil {
			for _, r := range rs {
				a.catalog[r.ID] = r
			}
		}
	}
	dirs, _ := os.ReadDir(filepath.Join(c.DataDir, "media"))
	for _, d := range dirs {
		if !d.IsDir() || !idRE.MatchString(d.Name()) {
			continue
		}
		b, e := os.ReadFile(filepath.Join(mediaDir(c.DataDir, d.Name()), "manifest.json"))
		var r Release
		if e == nil && json.Unmarshal(b, &r) == nil && r.ID == d.Name() {
			a.local[r.ID] = r
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", a.static)
	mux.HandleFunc("/api/", a.api)
	mux.HandleFunc("/boot/", a.boot)
	mux.HandleFunc("/media/", a.media)
	mux.HandleFunc("/seed/", a.seed)
	mux.HandleFunc("/report/", a.report)
	mux.HandleFunc("/agent/", a.agent)
	mux.HandleFunc("/job-media/", a.jobMedia)
	mux.HandleFunc("/pi/", a.pi)
	mux.HandleFunc("/client/", a.client)
	a.http = &http.Server{Addr: c.Listen, Handler: a.headers(mux), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second, MaxHeaderBytes: 1 << 20}
	go func() {
		a.refresh()
		t := time.NewTicker(6 * time.Hour)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				a.refresh()
			}
		}
	}()
	go a.cleanup()
	return a, nil
}
func (a *App) Serve() error {
	log.Printf("PXE Homelab listening on %s", a.cfg.Listen)
	var e error
	if a.cfg.Cert != "" {
		e = a.http.ListenAndServeTLS(a.cfg.Cert, a.cfg.Key)
	} else {
		e = a.http.ListenAndServe()
	}
	if e == http.ErrServerClosed {
		return nil
	}
	return e
}
func (a *App) Close() {
	a.cancel()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	a.http.Shutdown(ctx)
	if a.lock != nil {
		a.lock.Close()
	}
}

var (
	bodyTimeout = 30 * time.Second
	streamCheck = 20 * time.Second
)

func (a *App) headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		// Bound slow request bodies. net/http clears the deadline once a body is
		// complete, and an authenticated ISO import lifts it.
		if r.Body != nil && r.Body != http.NoBody {
			_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(bodyTimeout))
		}
		next.ServeHTTP(w, r)
	})
}
func (a *App) event(level, msg, en string) {
	e := Event{Time: time.Now().UTC(), Message: msg, MessageEN: en, Level: level}
	log.Printf("[%s] %s", level, msg)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, e)
	if len(a.events) > 500 {
		a.events = a.events[len(a.events)-500:]
	}
	for ch := range a.watchers {
		select {
		case ch <- e:
		default:
		}
	}
}
func (a *App) cleanup() {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case now := <-t.C:
			a.mu.Lock()
			for k, v := range a.sessions {
				if now.After(v) {
					delete(a.sessions, k)
				}
			}
			for k, v := range a.codes {
				if now.After(v.Expires) {
					delete(a.codes, k)
				}
			}
			for k, v := range a.jobs {
				if now.After(v.Expires) {
					delete(a.jobs, k)
					go os.RemoveAll(filepath.Join(a.cfg.DataDir, "jobs", k))
				}
			}
			for k, v := range a.attempts {
				if len(v) == 0 || now.Sub(v[len(v)-1]) > 5*time.Minute {
					delete(a.attempts, k)
				}
			}
			a.mu.Unlock()
		}
	}
}
func (a *App) refresh() {
	a.mu.Lock()
	if a.refreshing {
		a.mu.Unlock()
		return
	}
	a.refreshing = true
	a.mu.Unlock()
	a.event("info", "Actualisation du catalogue officiel", "Refreshing the official catalog")
	rs, errs := latestCatalog(a.ctx)
	a.mu.Lock()
	// Preserve previously known releases when an upstream source is temporarily unavailable.
	for _, r := range rs {
		// A rolling release may reuse a version label (e.g. Rocky's "latest").
		// Keep the cached build selectable and give the new one its own path.
		if cached, ok := a.local[r.ID]; ok && cached.SHA256 != r.SHA256 && len(r.SHA256) >= 12 {
			r.ID += "-" + r.SHA256[:12]
			r.Version += " [" + r.SHA256[:12] + "]"
		}
		for id, old := range a.catalog {
			if old.OS == r.OS && old.Arch == r.Arch && id != r.ID {
				delete(a.catalog, id)
			}
		}
		a.catalog[r.ID] = r
	}
	a.catalogErrors = errs
	a.updated = time.Now().UTC()
	a.refreshing = false
	all := make([]Release, 0, len(a.catalog))
	for _, r := range a.catalog {
		all = append(all, r)
	}
	a.mu.Unlock()
	if len(rs) > 0 {
		_ = writeJSON(filepath.Join(a.cfg.DataDir, "catalog.json"), all)
	}
	a.event("info", fmt.Sprintf("Catalogue actualisé, %d versions, %d avertissements", len(rs), len(errs)), fmt.Sprintf("Catalog refreshed, %d releases, %d warnings", len(rs), len(errs)))
}

var idRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,80}$`)

func (a *App) release(id string) (Release, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if r, ok := a.local[id]; ok {
		return r, true
	}
	r, ok := a.catalog[id]
	if !ok {
		r, ok = a.extra[id]
	}
	return r, ok
}

// Keep the cached file and the catalog entry separate. A manifest can
// survive a manual deletion, and an imported ISO may still need extraction.
type releaseEntry struct {
	Release
	Local bool `json:"local"`
	Busy  bool `json:"busy"`
}

func imagePath(dir string, r Release) string {
	if r.Format == "raw-xz" {
		return filepath.Join(dir, "image.img.xz")
	}
	return filepath.Join(dir, "image.iso")
}

func regularFile(name string) bool {
	st, err := os.Stat(name)
	return err == nil && st.Mode().IsRegular()
}

func (a *App) isLocal(r Release) bool {
	dir := mediaDir(a.cfg.DataDir, r.ID)
	return regularFile(imagePath(dir, r)) && (r.URL == "" || regularFile(filepath.Join(dir, ".ready")))
}

// All three interfaces must agree about which images are already available.
func (a *App) releases() []releaseEntry { return a.listReleases(false) }
func (a *App) listReleases(extended bool) []releaseEntry {
	a.mu.Lock()
	all := make(map[string]Release, len(a.catalog)+len(a.local))
	if extended {
		for id, r := range a.extra {
			all[id] = r
		}
	}
	for id, r := range a.catalog {
		all[id] = r
	}
	for id, r := range a.local {
		all[id] = r
	}
	list := make([]releaseEntry, 0, len(all))
	for id, r := range all {
		list = append(list, releaseEntry{Release: r, Busy: a.busy[id] != nil})
	}
	a.mu.Unlock()
	for i := range list {
		list[i].Local = a.isLocal(list[i].Release)
	}
	sort.Slice(list, func(i, j int) bool {
		x, y := list[i], list[j]
		if x.Local != y.Local {
			return x.Local
		}
		if x.Name != y.Name {
			return x.Name < y.Name
		}
		return x.ID < y.ID
	})
	return list
}

func (a *App) ensureMedia(r Release, allowDownload bool) error {
	a.mu.Lock()
	if ch, ok := a.busy[r.ID]; ok {
		a.mu.Unlock()
		select {
		case <-ch:
		case <-a.ctx.Done():
			return a.ctx.Err()
		}
		if !a.isLocal(r) || !regularFile(filepath.Join(mediaDir(a.cfg.DataDir, r.ID), ".ready")) {
			return fmt.Errorf("préparation précédente échouée")
		}
		return nil
	}
	a.busy[r.ID] = make(chan struct{})
	a.mu.Unlock()
	defer func() { a.mu.Lock(); close(a.busy[r.ID]); delete(a.busy, r.ID); a.mu.Unlock() }()
	dir := mediaDir(a.cfg.DataDir, r.ID)
	image := imagePath(dir, r)
	present := regularFile(image)
	if present && regularFile(filepath.Join(dir, ".ready")) {
		return nil
	}
	// Check again inside the preparation lock in case the cache changed
	// after selection. Official Debian preparation also needs netboot files.
	if !allowDownload && (!present || r.URL != "") {
		return fmt.Errorf("image indisponible, téléchargement explicite requis")
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	if !present {
		if r.URL == "" || r.SHA256 == "" {
			return fmt.Errorf("source ou somme absente")
		}
		// Invalidate orphaned markers before replacing a deleted file.
		if e := os.Remove(filepath.Join(dir, ".ready")); e != nil && !os.IsNotExist(e) {
			return e
		}
		a.event("info", "Téléchargement de "+r.Name+" "+r.Version+" "+r.Arch, "Downloading "+englishName(r)+" "+r.Version+" "+r.Arch)
		defer a.lengths.Delete(r.ID)
		e := downloadWithSize(a.ctx, r.URL, image, r.SHA256, func(size int64) {
			if size > 0 {
				a.lengths.Store(r.ID, size)
			}
		}, func(n int64) {
			a.event("info", fmt.Sprintf("%s %s : %d Mio", r.Name, r.Arch, n>>20), fmt.Sprintf("%s %s · %d MiB", englishName(r), r.Arch, n>>20))
		})
		if e != nil {
			return e
		}
		a.event("info", "SHA256 vérifié pour "+r.Name+" "+r.Arch, "SHA-256 verified for "+englishName(r)+" "+r.Arch)
	}
	a.event("info", "Préparation des fichiers de démarrage : "+r.Name+" "+r.Arch, "Preparing boot files for "+englishName(r)+" "+r.Arch)
	if r.Format != "raw-xz" {
		if e := prepareMedia(a.ctx, dir, r); e != nil {
			return e
		}
	}
	if e := writeJSON(filepath.Join(dir, "manifest.json"), r); e != nil {
		return e
	}
	if e := os.WriteFile(filepath.Join(dir, ".ready"), []byte("ready\n"), 0600); e != nil {
		return e
	}
	a.mu.Lock()
	a.local[r.ID] = r
	a.mu.Unlock()
	a.event("info", "Image disponible : "+r.Name+" "+r.Arch, "Image available · "+englishName(r)+" "+r.Arch)
	return nil
}

// Delete a cached image unless an installation may still read it.
func (a *App) deleteMedia(id string) error {
	a.mu.Lock()
	r, ok := a.local[id]
	if !ok || !idRE.MatchString(id) {
		a.mu.Unlock()
		return fmt.Errorf("version inconnue")
	}
	inUse := a.busy[id] != nil
	for _, j := range a.jobs {
		if j.Image.ID == id && time.Now().Before(j.Expires) && contains([]string{"preparing", "ready", "started"}, j.Status) {
			inUse = true
		}
	}
	if inUse {
		a.mu.Unlock()
		return fmt.Errorf("image utilisée par une installation en cours")
	}
	// Hold the preparation slot so nothing recreates the directory meanwhile.
	done := make(chan struct{})
	a.busy[id] = done
	a.mu.Unlock()
	e := os.RemoveAll(mediaDir(a.cfg.DataDir, id))
	a.mu.Lock()
	if e == nil {
		delete(a.local, id)
	}
	delete(a.busy, id)
	close(done)
	a.mu.Unlock()
	if e != nil {
		return fmt.Errorf("suppression impossible : %w", e)
	}
	a.event("info", "Image supprimée : "+r.Name+" "+r.Version+" "+r.Arch, "Image deleted · "+englishName(r)+" "+r.Version+" "+r.Arch)
	return nil
}

// Only a boot client that explicitly approved this exact image can opt in.
// Web jobs always pass an empty digest and use the cache exclusively.
func (a *App) beginJob(p Plan, downloadSHA string) (*Job, error) {
	r, ok := a.release(p.Release)
	if !ok {
		return nil, fmt.Errorf("version inconnue")
	}
	if downloadSHA != "" && downloadSHA != r.SHA256 {
		return nil, fmt.Errorf("la version a changé, confirme à nouveau le téléchargement")
	}
	allowDownload := downloadSHA != "" && r.URL != ""
	if !allowDownload && !a.isLocal(r) {
		return nil, fmt.Errorf("image absente du cache, télécharge-la ou importe-la avant de continuer")
	}
	if e := validatePlan(&p, r.OS); e != nil {
		return nil, e
	}
	id := randomHex(16)
	j := &Job{ID: id, Host: p.Host, Release: r.ID, Status: "preparing", Plan: p, Image: r, Expires: time.Now().Add(6 * time.Hour)}
	a.mu.Lock()
	a.jobs[id] = j
	a.mu.Unlock()
	a.event("info", "Installation demandée pour "+p.Host+" ("+r.Name+")", "Installation requested for "+p.Host+" ("+englishName(r)+")")
	go func() {
		e := a.ensureMedia(r, allowDownload)
		if e == nil && (r.OS == "pve" || r.OS == "pbs") {
			e = prepareProxmox(a.ctx, a.cfg.Assistant, filepath.Join(mediaDir(a.cfg.DataDir, r.ID), "image.iso"), filepath.Join(a.cfg.DataDir, "jobs", id), a.cfg.BaseURL+"/seed/"+id)
		}
		a.mu.Lock()
		if e != nil {
			j.Status = "failed"
			j.Error = e.Error()
			j.ErrorEN = englishError(j.Error)
		} else {
			j.Status = "ready"
		}
		a.mu.Unlock()
		if e != nil {
			a.event("error", "Échec de préparation pour "+p.Host+" : "+e.Error(), "Preparation failed for "+p.Host+" · "+englishError(e.Error()))
		} else {
			a.event("info", "Installation prête pour "+p.Host, "Installation ready for "+p.Host)
		}
	}()
	return j, nil
}

// The installation clients poll while the server is downloading the image.
func (a *App) downloadProgress(j Job) (int64, bool) {
	if j.Status != "preparing" {
		return 0, false
	}
	dir := mediaDir(a.cfg.DataDir, j.Image.ID)
	info, err := os.Stat(imagePath(dir, j.Image) + ".part")
	if err != nil {
		return 0, false
	}
	return info.Size() >> 20, true
}

func (a *App) static(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/" {
		r.URL.Path = "/index.html"
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name != "index.html" && name != "app.js" && name != "i18n.js" && name != "style.css" {
		http.NotFound(w, r)
		return
	}
	b, e := web.ReadFile("web/" + name)
	if e != nil {
		http.NotFound(w, r)
		return
	}
	if name == "index.html" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	} else if name == "app.js" || name == "i18n.js" {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	} else {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(b)
}
func jsonOut(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg, "errorEn": englishError(msg)})
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil {
		fail(w, 400, "Requête invalide")
		return false
	}
	return true
}
func remoteIP(r *http.Request) string {
	h, _, e := net.SplitHostPort(r.RemoteAddr)
	if e != nil {
		return r.RemoteAddr
	}
	return h
}
func (a *App) allowedAttempt(r *http.Request) bool {
	key := remoteIP(r)
	now := time.Now()
	a.mu.Lock()
	defer a.mu.Unlock()
	old := a.attempts[key]
	kept := old[:0]
	for _, t := range old {
		if now.Sub(t) < 5*time.Minute {
			kept = append(kept, t)
		}
	}
	if len(kept) >= 20 {
		a.attempts[key] = kept
		return false
	}
	a.attempts[key] = append(kept, now)
	return true
}
func (a *App) authenticated(r *http.Request) bool {
	c, e := r.Cookie("pxe_session")
	if e != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return time.Now().Before(a.sessions[c.Value])
}
func (a *App) api(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/")
	if r.Method != "GET" && r.Header.Get("X-PXE-Request") != "1" {
		fail(w, 403, "En-tête de requête requis")
		return
	}
	if path == "login" && r.Method == "POST" {
		if !a.allowedAttempt(r) {
			fail(w, 429, "Trop de tentatives")
			return
		}
		var in struct {
			Password string `json:"password"`
		}
		if !decode(w, r, &in) {
			return
		}
		if len(in.Password) > 256 || !a.validPassword(in.Password) {
			// allowedAttempt bounds these events per address.
			a.event("warning", "Échec de connexion à la console depuis "+remoteIP(r), "Failed console sign-in from "+remoteIP(r))
			fail(w, 401, "Identifiants invalides")
			return
		}
		token := randomHex(32)
		a.mu.Lock()
		a.sessions[token] = time.Now().Add(8 * time.Hour)
		a.mu.Unlock()
		http.SetCookie(w, &http.Cookie{Name: "pxe_session", Value: token, Path: "/", HttpOnly: true, Secure: strings.HasPrefix(a.cfg.BaseURL, "https://"), SameSite: http.SameSiteStrictMode, MaxAge: 28800})
		a.event("info", "Connexion à la console", "Signed in to the console")
		jsonOut(w, map[string]bool{"ok": true})
		return
	}
	if !a.authenticated(r) {
		fail(w, 401, "Connexion requise")
		return
	}
	switch {
	case path == "logout" && r.Method == "POST":
		c, _ := r.Cookie("pxe_session")
		a.mu.Lock()
		delete(a.sessions, c.Value)
		a.mu.Unlock()
		http.SetCookie(w, &http.Cookie{Name: "pxe_session", Path: "/", MaxAge: -1})
		jsonOut(w, map[string]bool{"ok": true})
	case path == "password" && r.Method == "POST":
		var in struct {
			Current string `json:"current"`
			New     string `json:"new"`
		}
		if !decode(w, r, &in) {
			return
		}
		if !a.allowedAttempt(r) || !a.validPassword(in.Current) || len(in.New) < 12 || len(in.New) > 256 {
			fail(w, 400, "Mot de passe actuel invalide ou nouveau mot de passe trop court")
			return
		}
		cred := makeCredential(in.New)
		if e := writeJSON(filepath.Join(a.cfg.DataDir, "admin.json"), cred); e != nil {
			fail(w, 500, "Écriture impossible")
			return
		}
		a.mu.Lock()
		a.credential = cred
		a.sessions = map[string]time.Time{}
		a.mu.Unlock()
		os.Remove(filepath.Join(a.cfg.DataDir, "bootstrap-password"))
		jsonOut(w, map[string]bool{"ok": true})
	case path == "state" && r.Method == "GET":
		list := a.releases()
		a.mu.Lock()
		jobs := []Job{}
		for _, j := range a.jobs {
			jobs = append(jobs, *j)
		}
		events := append([]Event(nil), a.events...)
		errs := append([]string(nil), a.catalogErrors...)
		updated := a.updated
		refreshing := a.refreshing
		a.mu.Unlock()
		jsonOut(w, map[string]any{"releases": list, "jobs": jobs, "events": events, "warnings": errs, "updated": updated, "refreshing": refreshing, "base": a.cfg.BaseURL})
	case path == "refresh" && r.Method == "POST":
		go a.refresh()
		jsonOut(w, map[string]bool{"ok": true})
	case path == "fetch" && r.Method == "POST":
		var in struct {
			ID     string `json:"id"`
			SHA256 string `json:"sha256"`
		}
		if !decode(w, r, &in) {
			return
		}
		rel, ok := a.release(in.ID)
		if !ok {
			fail(w, 404, "Version inconnue")
			return
		}
		if in.SHA256 != "" && in.SHA256 != rel.SHA256 {
			fail(w, 409, "La version a changé, actualise le catalogue et confirme à nouveau")
			return
		}
		if rel.URL == "" {
			fail(w, 400, "Cette image doit être importée")
			return
		}
		go func() {
			if e := a.ensureMedia(rel, true); e != nil {
				a.event("error", "Téléchargement ou préparation échoué : "+e.Error(), "Download or preparation failed · "+englishError(e.Error()))
			}
		}()
		jsonOut(w, map[string]bool{"ok": true})
	case path == "delete" && r.Method == "POST":
		var in struct {
			ID string `json:"id"`
		}
		if !decode(w, r, &in) {
			return
		}
		if e := a.deleteMedia(in.ID); e != nil {
			fail(w, 409, e.Error())
			return
		}
		jsonOut(w, map[string]bool{"ok": true})
	case path == "codes" && r.Method == "POST":
		code := strings.ToUpper(randomHex(6))
		a.mu.Lock()
		a.codes[code] = codeEntry{Expires: time.Now().Add(20 * time.Minute)}
		a.mu.Unlock()
		a.event("info", "Code de configuration client créé", "Client setup code created")
		jsonOut(w, map[string]string{"code": code})
	case path == "jobs" && r.Method == "POST":
		var p Plan
		if !decode(w, r, &p) {
			return
		}
		j, e := a.beginJob(p, "")
		if e != nil {
			fail(w, 400, e.Error())
			return
		}
		code := strings.ToUpper(randomHex(6))
		a.mu.Lock()
		a.codes[code] = codeEntry{JobID: j.ID, Expires: time.Now().Add(2 * time.Hour)}
		a.mu.Unlock()
		jsonOut(w, map[string]string{"code": code, "id": j.ID})
	case path == "import" && r.Method == "POST":
		a.importISO(w, r)
	case path == "events" && r.Method == "GET":
		a.stream(w, r)
	default:
		fail(w, 404, "Route inconnue")
	}
}
func (a *App) stream(w http.ResponseWriter, r *http.Request) {
	f, ok := w.(http.Flusher)
	if !ok {
		fail(w, 500, "Flux indisponible")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	ch := make(chan Event, 32)
	a.mu.Lock()
	a.watchers[ch] = true
	a.mu.Unlock()
	defer func() { a.mu.Lock(); delete(a.watchers, ch); a.mu.Unlock() }()
	fmt.Fprint(w, ": connected\n\n")
	f.Flush()
	t := time.NewTicker(streamCheck)
	defer t.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-a.ctx.Done():
			return
		case e := <-ch:
			// Stop after logout, expiry or a password change.
			if !a.authenticated(r) {
				return
			}
			b, _ := json.Marshal(e)
			fmt.Fprintf(w, "data: %s\n\n", b)
			f.Flush()
		case <-t.C:
			if !a.authenticated(r) {
				return
			}
			fmt.Fprint(w, ": keepalive\n\n")
			f.Flush()
		}
	}
}
func (a *App) importISO(w http.ResponseWriter, r *http.Request) {
	osName, arch, version := r.URL.Query().Get("os"), r.URL.Query().Get("arch"), r.URL.Query().Get("version")
	if !regexp.MustCompile(`^[a-zA-Z0-9._-]{1,40}$`).MatchString(version) || (arch != "amd64" && arch != "arm64") || !contains([]string{"debian", "ubuntu", "arch", "rocky", "pve", "pbs"}, osName) {
		fail(w, 400, "Métadonnées invalides")
		return
	}
	if osName == "arch" && arch != "amd64" {
		fail(w, 400, "Arch officiel est disponible en amd64")
		return
	}
	id := "custom-" + randomHex(8)
	dir := mediaDir(a.cfg.DataDir, id)
	if e := os.MkdirAll(dir, 0700); e != nil {
		fail(w, 500, "Stockage indisponible")
		return
	}
	success := false
	defer func() {
		if !success {
			os.RemoveAll(dir)
		}
	}()
	if e := requireSpace(dir, r.ContentLength); e != nil {
		fail(w, 507, e.Error())
		return
	}
	f, e := os.OpenFile(filepath.Join(dir, "image.iso"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		fail(w, 500, "Écriture impossible")
		return
	}
	h := sha256.New()
	// Large uploads may take hours. Recorders in tests do not support deadlines.
	_ = http.NewResponseController(w).SetReadDeadline(time.Time{})
	_, e = io.Copy(io.MultiWriter(f, h), http.MaxBytesReader(w, r.Body, 32<<30))
	ce := f.Close()
	if e != nil || ce != nil {
		fail(w, 400, "Import interrompu ou trop volumineux")
		return
	}
	iso, e := os.Open(filepath.Join(dir, "image.iso"))
	if e != nil {
		fail(w, 500, "Lecture impossible")
		return
	}
	buf := make([]byte, 5)
	_, e = iso.ReadAt(buf, 32769)
	iso.Close()
	if e != nil || string(buf) != "CD001" {
		fail(w, 400, "Image ISO 9660 invalide")
		return
	}
	rel := Release{ID: id, Name: map[string]string{"debian": "Debian", "ubuntu": "Ubuntu Server", "arch": "Arch Linux", "rocky": "Rocky Linux", "pve": "Proxmox VE", "pbs": "Proxmox Backup Server"}[osName], OS: osName, Arch: arch, Version: version, SHA256: hex.EncodeToString(h.Sum(nil))}
	if osName == "rocky" {
		major := regexp.MustCompile(`^[0-9]+`).FindString(version)
		if major == "" {
			fail(w, 400, "Version majeure Rocky requise")
			return
		}
		machine := "x86_64"
		if arch == "arm64" {
			machine = "aarch64"
		}
		rel.Repo = "https://download.rockylinux.org/pub/rocky/" + major + "/BaseOS/" + machine + "/os/"
	}
	if e = writeJSON(filepath.Join(dir, "manifest.json"), rel); e != nil {
		fail(w, 500, "Écriture impossible")
		return
	}
	a.mu.Lock()
	a.local[id] = rel
	a.mu.Unlock()
	success = true
	a.event("info", "ISO importée : "+rel.Name+" "+version, "ISO imported · "+englishName(rel)+" "+version)
	jsonOut(w, rel)
}
func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
