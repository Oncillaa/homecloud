package main

// HomeCloud: the Windows console owns the lifetime of a loopback-only authoring panel.
import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/base32"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed control/*
var panelFiles embed.FS

type panelNet struct {
	IP   string `json:"ip"`
	Name string `json:"name"`
}
type panel struct {
	mu                                  sync.Mutex
	host, code, secret, initial, folder string
	cloud                               *CloudServer
	lastTry                             time.Time
}

func panelRand(n int) []byte {
	b := make([]byte, n)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return b
}
func newPanel(host string) (*panel, error) {
	home, e := os.UserHomeDir()
	if e != nil {
		return nil, e
	}
	initial := filepath.Join(home, "Documents", "Домашнее облако")
	return &panel{host: host, initial: initial, folder: initial, code: base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(panelRand(6)), secret: base64.RawURLEncoding.EncodeToString(panelRand(32))}, nil
}
func panelMatch(a, b string) bool       { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
func panelEx(e error) map[string]string { return map[string]string{"error": e.Error()} }
func panelJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func panelErr(w http.ResponseWriter, status int, msg string) {
	panelJSON(w, status, panelEx(errors.New(msg)))
}
func panelSame(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}
func panelAtOrUnder(p, base string) bool {
	if base == "" {
		return false
	}
	rel, e := filepath.Rel(base, p)
	return e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}
func allowedFolder(p string) error {
	if !filepath.IsAbs(p) || strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, "//") {
		return errors.New("Выбери абсолютный путь к локальной папке, не сетевой диск.")
	}
	home, e := os.UserHomeDir()
	if e != nil {
		return e
	}
	if panelSame(p, filepath.Dir(p)) || panelAtOrUnder(home, p) {
		return errors.New("Весь диск и профиль нельзя открыть для обмена. Создай отдельную папку.")
	}
	for _, d := range []string{"Documents", "Desktop", "Downloads", "Pictures", "Music", "Videos", "OneDrive"} {
		if panelSame(p, filepath.Join(home, d)) {
			return errors.New("Создай отдельную папку внутри выбранного раздела.")
		}
	}
	for _, d := range []string{os.Getenv("SystemRoot"), os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramData"), os.Getenv("APPDATA"), os.Getenv("LOCALAPPDATA"), filepath.Join(home, ".ssh"), filepath.Join(home, ".aws"), filepath.Join(home, ".gnupg"), filepath.Join(home, "AppData")} {
		if d != "" && (panelAtOrUnder(p, d) || panelAtOrUnder(d, p)) {
			return errors.New("Системные папки и папки с настройками недоступны для обмена.")
		}
	}
	if runtime.GOOS == "windows" {
		v := filepath.VolumeName(p)
		if len(v) != 2 || v[1] != ':' || strings.Contains(p[len(v):], ":") {
			return errors.New("Поддерживаются только обычные папки локального диска.")
		}
	}
	return nil
}
func (p *panel) prepareFolder(s string, create bool) (string, error) {
	if len(s) > 2048 || strings.ContainsAny(s, "\x00\r\n") {
		return "", errors.New("Неверный путь к папке.")
	}
	path := filepath.Clean(strings.TrimSpace(s))
	if e := allowedFolder(path); e != nil {
		return "", e
	}
	real, e := filepath.EvalSymlinks(path)
	if e != nil && os.IsNotExist(e) && create && panelSame(path, p.initial) {
		// Resolve the nearest existing parent before creating the dedicated default.
		parent := filepath.Dir(path)
		for {
			if _, se := os.Lstat(parent); se == nil {
				break
			} else if !os.IsNotExist(se) {
				return "", se
			}
			next := filepath.Dir(parent)
			if next == parent {
				return "", errors.New("Не найдена родительская папка.")
			}
			parent = next
		}
		actual, se := filepath.EvalSymlinks(parent)
		if se != nil || !panelSame(actual, parent) {
			return "", errors.New("Путь содержит перенаправление. Выбери папку напрямую.")
		}
		if se = os.MkdirAll(path, 0700); se != nil {
			return "", se
		}
		real, e = filepath.EvalSymlinks(path)
	}
	if e != nil {
		return "", errors.New("Не удалось открыть папку. Укажи существующую локальную папку.")
	}
	if !panelSame(real, path) {
		return "", errors.New("Ссылки и перенаправленные пути нельзя открывать для обмена. Выбери реальную папку.")
	}
	if e = allowedFolder(real); e != nil {
		return "", e
	}
	info, e := os.Stat(real)
	if e != nil || !info.IsDir() {
		return "", errors.New("Выбери папку, а не файл.")
	}
	if runtime.GOOS == "windows" {
		if e = panelFixedDrive(real); e != nil {
			return "", e
		}
	}
	return real, nil
}
func panelNetworks() ([]panelNet, error) {
	ifs, e := net.Interfaces()
	if e != nil {
		return nil, e
	}
	var allowed map[int]bool
	if runtime.GOOS == "windows" {
		allowed, e = panelPhysical()
		if e != nil {
			return nil, e
		}
	}
	result := make([]panelNet, 0)
	for _, nic := range ifs {
		if nic.Flags&net.FlagUp == 0 || nic.Flags&net.FlagLoopback != 0 || (allowed != nil && !allowed[nic.Index]) {
			continue
		}
		addrs, e := nic.Addrs()
		if e != nil {
			continue
		}
		for _, a := range addrs {
			ip, _, e := net.ParseCIDR(a.String())
			if e != nil || ip.To4() == nil || !ip.IsPrivate() {
				continue
			}
			result = append(result, panelNet{ip.String(), nic.Name})
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name || result[i].Name == result[j].Name && result[i].IP < result[j].IP
	})
	return result, nil
}
func panelPair(c *CloudServer) string {
	return "homecloud://pair?v=1&url=" + url.QueryEscape(c.URL) + "&token=" + url.QueryEscape(c.Token) + "&pin=" + url.QueryEscape(c.Pin)
}
func (p *panel) syncState() {
	if p.cloud != nil {
		select {
		case <-p.cloud.Done:
			p.cloud = nil
		default:
		}
	}
}
func (p *panel) state() map[string]any {
	p.syncState()
	v := map[string]any{"active": p.cloud != nil, "folder": p.folder}
	if c := p.cloud; c != nil {
		v["expires"] = c.ExpiresAt.Unix()
		v["address"] = c.URL
		v["pair"] = panelPair(c)
	}
	return v
}
func (p *panel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self'; frame-ancestors 'none'; form-action 'none'; base-uri 'none'; object-src 'none'")
	w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	h, _, e := net.SplitHostPort(r.RemoteAddr)
	if e != nil || net.ParseIP(h) == nil || !net.ParseIP(h).IsLoopback() || r.Host != p.host {
		panelErr(w, 403, "Недоступно.")
		return
	}
	assets := map[string]string{"/": "index.html", "/panel.js": "panel.js", "/panel.css": "panel.css", "/qr.js": "qr.js", "/NOTICE.txt": "NOTICE.txt"}
	if f, ok := assets[r.URL.Path]; ok {
		if r.Method != "GET" || r.URL.RawQuery != "" {
			http.NotFound(w, r)
			return
		}
		mime := map[string]string{".js": "application/javascript; charset=utf-8", ".css": "text/css; charset=utf-8", ".txt": "text/plain; charset=utf-8", ".html": "text/html; charset=utf-8"}
		w.Header().Set("Content-Type", mime[filepath.Ext(f)])
		b, e := panelFiles.ReadFile("control/" + f)
		if e != nil {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(b)
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/control/") {
		http.NotFound(w, r)
		return
	}
	if r.Method != "POST" || r.URL.RawQuery != "" || r.Header.Get("Origin") != "http://"+p.host || r.Header.Get("Content-Type") != "application/json" || (r.Header.Get("Sec-Fetch-Site") != "" && r.Header.Get("Sec-Fetch-Site") != "same-origin") {
		panelErr(w, 403, "Запрос отклонён.")
		return
	}
	var input struct {
		Code   string `json:"code"`
		IP     string `json:"ip"`
		Folder string `json:"folder"`
		Hours  int    `json:"hours"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	dec.DisallowUnknownFields()
	if e = dec.Decode(&input); e != nil || dec.Decode(new(any)) != io.EOF {
		panelErr(w, 400, "Некорректный запрос.")
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if r.URL.Path == "/control/unlock" {
		if time.Since(p.lastTry) < time.Second {
			panelErr(w, 429, "Подожди секунду.")
			return
		}
		p.lastTry = time.Now()
		supplied := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(input.Code), "-", ""))
		if !panelMatch(supplied, p.code) {
			panelErr(w, 403, "Код не совпал. Посмотри в окне программы на ПК.")
			return
		}
		panelJSON(w, 200, map[string]string{"session": p.secret})
		return
	}
	if !panelMatch(r.Header.Get("X-Panel-Key"), p.secret) {
		panelErr(w, 401, "Введи код из окна программы.")
		return
	}
	p.syncState()
	switch r.URL.Path {
	case "/control/state":
		panelJSON(w, 200, p.state())
	case "/control/options":
		nets, e := panelNetworks()
		if e != nil {
			panelErr(w, 503, e.Error())
			return
		}
		panelJSON(w, 200, map[string]any{"networks": nets, "default": p.initial})
	case "/control/pick":
		if p.cloud != nil {
			panelErr(w, 409, "Сначала выключи доступ.")
			return
		}
		path, e := panelPick()
		if e != nil {
			panelErr(w, 400, e.Error())
			return
		}
		if path != "" {
			path, e = p.prepareFolder(path, false)
			if e != nil {
				panelErr(w, 400, e.Error())
				return
			}
		}
		panelJSON(w, 200, map[string]string{"folder": path})
	case "/control/start":
		if p.cloud != nil {
			panelErr(w, 409, "Доступ уже включён.")
			return
		}
		if input.Hours != 1 && input.Hours != 4 && input.Hours != 8 {
			panelErr(w, 400, "Выбери 1, 4 или 8 часов.")
			return
		}
		addr := net.ParseIP(input.IP)
		if addr == nil || addr.To4() == nil || !addr.IsPrivate() || addr.To4().String() != input.IP {
			panelErr(w, 400, "Выбери частный IPv4-адрес домашнего роутера.")
			return
		}
		nets, e := panelNetworks()
		if e != nil {
			panelErr(w, 503, e.Error())
			return
		}
		ok := false
		for _, n := range nets {
			if n.IP == input.IP {
				ok = true
				break
			}
		}
		if !ok {
			panelErr(w, 400, "Выбери активное подключение к домашнему роутеру.")
			return
		}
		folder, e := p.prepareFolder(input.Folder, true)
		if e != nil {
			panelErr(w, 400, e.Error())
			return
		}
		c, e := StartServer(input.IP, folder, time.Duration(input.Hours)*time.Hour)
		if e != nil {
			panelErr(w, 500, "Не удалось включить локальный доступ: "+e.Error())
			return
		}
		p.cloud = c
		p.folder = folder
		panelJSON(w, 200, p.state())
	case "/control/stop":
		if p.cloud != nil {
			if e := p.cloud.Stop(); e != nil {
				panelErr(w, 500, "Не удалось остановить доступ. Закрой окно программы.")
				return
			}
			p.cloud = nil
		}
		panelJSON(w, 200, p.state())
	case "/control/open":
		if p.cloud == nil {
			panelErr(w, 409, "Сначала выбери папку и включи доступ.")
			return
		}
		folder, e := p.prepareFolder(p.folder, false)
		if e != nil {
			panelErr(w, 400, e.Error())
			return
		}
		if runtime.GOOS != "windows" {
			panelErr(w, 400, "Проводник доступен в Windows.")
			return
		}
		cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"), folder)
		if e = cmd.Start(); e != nil {
			panelErr(w, 500, "Не удалось открыть Проводник.")
			return
		}
		go cmd.Wait()
		panelJSON(w, 200, map[string]bool{"ok": true})
	default:
		http.NotFound(w, r)
	}
}
func (p *panel) close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cloud != nil {
		_ = p.cloud.Stop()
		p.cloud = nil
	}
}
func main() {
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		log.Fatal("Не удалось запустить локальную панель: ", e)
	}
	defer ln.Close()
	p, e := newPanel(ln.Addr().String())
	if e != nil {
		log.Fatal(e)
	}
	defer p.close()
	addr := "http://" + p.host + "/"
	fmt.Printf("\n   ДОМАШНЕЕ ОБЛАКО  /  WI-FI\n\n   Панель этого ПК: %s\n   Код входа на ПК: %s-%s\n\n   Введи этот код в браузере на этом компьютере.\n   Код для телефона появится позже в панели.\n   Чтобы полностью выключить доступ, закрой это окно.\n\n", addr, p.code[:5], p.code[5:])
	srv := &http.Server{Handler: p, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 12 * time.Second, WriteTimeout: 5 * time.Minute, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	if runtime.GOOS == "windows" {
		cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "rundll32.exe"), "url.dll,FileProtocolHandler", addr)
		if e = cmd.Start(); e == nil {
			go cmd.Wait()
		}
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	go func() { <-ctx.Done(); _ = srv.Close() }()
	if e = srv.Serve(ln); e != nil && !errors.Is(e, http.ErrServerClosed) {
		log.Print(e)
	}
}
