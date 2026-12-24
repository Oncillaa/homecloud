// Package main: single-folder, LAN-only exchange. The controller explicitly starts
// and stops each session; no third-party service or persistent credentials.
package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"math/big"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const maxUploadBytes int64 = 2 << 30
const stagePrefix = ".homecloud-part-"

type CloudServer struct {
	URL, Token, Pin          string
	ExpiresAt                time.Time
	Done                     <-chan struct{}
	done                     chan struct{}
	root                     *os.Root
	rootPath, rootName, name string
	network                  *net.IPNet
	srv                      *http.Server
	listener                 net.Listener
	timer                    *time.Timer
	mu                       sync.Mutex
	closed                   bool
	once                     sync.Once
	wg                       sync.WaitGroup
	uploads                  chan struct{}
	downloads                chan struct{}
}
type cloudEntry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Dir     bool   `json:"dir"`
	Size    int64  `json:"size"`
	MtimeMs int64  `json:"mtime_ms"`
}
type cloudError struct {
	status int
	msg    string
}

func (e cloudError) Error() string { return e.msg }

var badPath = cloudError{http.StatusBadRequest, "Недопустимый путь или имя"}

// The address must be assigned to an active local interface. The server never
// binds wildcard, loopback, public, CGNAT, link-local, or arbitrary DNS names.
func StartServer(ip string, folder string, duration time.Duration) (*CloudServer, error) {
	addr := net.ParseIP(ip)
	if addr == nil || addr.To4() == nil || !addr.IsPrivate() || addr.To4().String() != ip {
		return nil, errors.New("выбери частный IPv4-адрес своей сети")
	}
	if duration <= 0 || duration > 8*time.Hour {
		return nil, errors.New("время сеанса должно быть от одной секунды до восьми часов")
	}
	ifs, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	for _, iface := range ifs {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, e := iface.Addrs()
		if e != nil {
			continue
		}
		for _, na := range addrs {
			n, ok := na.(*net.IPNet)
			if !ok || !n.IP.Equal(addr) {
				continue
			}
			return startBoundCloud(addr.To4(), n, folder, duration)
		}
	}
	return nil, errors.New("этот адрес не принадлежит активному сетевому интерфейсу")
}
func cloudRandom(n int) (string, error) {
	b := make([]byte, n)
	_, e := rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b), e
}
func cloudTLS(ip net.IP, expiration time.Time) (tls.Certificate, string, error) {
	var zero tls.Certificate
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		return zero, "", e
	}
	serial, e := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if e != nil {
		return zero, "", e
	}
	if serial.Sign() == 0 {
		serial.SetInt64(1)
	}
	t := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "HomeCloud LAN"}, NotBefore: time.Now().Add(-10 * time.Minute), NotAfter: expiration.Add(5 * time.Minute), BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, IPAddresses: []net.IP{ip}}
	der, e := x509.CreateCertificate(rand.Reader, t, t, &key.PublicKey, key)
	if e != nil {
		return zero, "", e
	}
	digest := sha256.Sum256(der)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, hex.EncodeToString(digest[:]), nil
}
func startBoundCloud(ip net.IP, n *net.IPNet, folder string, duration time.Duration) (*CloudServer, error) {
	if strings.TrimSpace(folder) == "" || !filepath.IsAbs(folder) {
		return nil, errors.New("выбери отдельную локальную папку")
	}
	clean := filepath.Clean(folder)
	if filepath.Dir(clean) == clean || strings.HasPrefix(clean, `\\`) || strings.HasPrefix(clean, "//") {
		return nil, errors.New("корень диска и сетевые папки нельзя открыть")
	}
	if home, e := os.UserHomeDir(); e == nil && strings.EqualFold(filepath.Clean(home), clean) {
		return nil, errors.New("выбери отдельную папку, а не весь профиль")
	}
	fi, e := os.Lstat(clean)
	if e != nil || !fi.IsDir() || cloudLink(fi) {
		return nil, errors.New("обычная локальная папка не найдена")
	}
	canonical, e := filepath.EvalSymlinks(clean)
	if e != nil {
		return nil, errors.New("не удалось открыть папку")
	}
	// Do not open a shared folder reached through an alias/junction. Use the
	// resolved local path rather than accepting a destination that can move later.
	if !strings.EqualFold(filepath.Clean(canonical), clean) {
		return nil, errors.New("выбери настоящую папку, а не ссылку")
	}
	root, e := os.OpenRoot(clean)
	if e != nil {
		return nil, e
	}
	expires := time.Now().Add(duration).UTC()
	cert, pin, e := cloudTLS(ip, expires)
	if e != nil {
		root.Close()
		return nil, e
	}
	tok, e := cloudRandom(32)
	if e != nil {
		root.Close()
		return nil, e
	}
	ln, e := net.Listen("tcp4", net.JoinHostPort(ip.String(), "0"))
	if e != nil {
		root.Close()
		return nil, e
	}
	done := make(chan struct{})
	dev, _ := os.Hostname()
	if dev == "" {
		dev = "Компьютер"
	}
	s := &CloudServer{URL: "https://" + ln.Addr().String(), Token: tok, Pin: pin, ExpiresAt: expires, Done: done, done: done, root: root, rootPath: clean, rootName: filepath.Base(clean), name: dev, network: n, listener: ln, uploads: make(chan struct{}, 2), downloads: make(chan struct{}, 4)}
	gate := &cloudLANListener{Listener: ln, network: n}
	s.srv = &http.Server{Handler: http.HandlerFunc(s.serve), ReadHeaderTimeout: 8 * time.Second, IdleTimeout: 45 * time.Second, MaxHeaderBytes: 16 << 10, ErrorLog: log.New(io.Discard, "", 0)}
	cfg := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}}
	s.timer = time.NewTimer(duration)
	go func() {
		select {
		case <-s.timer.C:
			_ = s.Stop()
		case <-done:
		}
	}()
	go func() { _ = s.srv.Serve(tls.NewListener(gate, cfg)); _ = s.Stop() }()
	return s, nil
}

// Closed before TLS: non-local clients cannot receive session credentials or
// obtain an HTTP handler when the machine also has other network interfaces.
type cloudLANListener struct {
	net.Listener
	network *net.IPNet
}

func (l *cloudLANListener) Accept() (net.Conn, error) {
	for {
		c, e := l.Listener.Accept()
		if e != nil {
			return nil, e
		}
		a, ok := c.RemoteAddr().(*net.TCPAddr)
		if ok && a.IP.To4() != nil && l.network.Contains(a.IP) && (a.IP.IsPrivate() || (a.IP.IsLoopback() && l.network.IP.IsLoopback())) {
			return c, nil
		}
		c.Close()
	}
}
func (s *CloudServer) Stop() error {
	s.once.Do(func() {
		s.mu.Lock()
		s.closed = true
		s.mu.Unlock()
		s.timer.Stop()
		_ = s.listener.Close()
		_ = s.srv.Close()
		s.wg.Wait()
		_ = s.root.Close()
		close(s.done)
	})
	return nil
}
func (s *CloudServer) enter() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || !time.Now().Before(s.ExpiresAt) {
		return false
	}
	s.wg.Add(1)
	return true
}
func cloudJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func cloudFail(w http.ResponseWriter, e error) {
	code, msg := 500, "Действие не выполнено"
	var ce cloudError
	switch {
	case errors.As(e, &ce):
		code, msg = ce.status, ce.msg
	case errors.Is(e, fs.ErrExist):
		code, msg = 409, "Такое имя уже занято"
	case errors.Is(e, fs.ErrNotExist):
		code, msg = 404, "Файл или папка не найдены"
	case errors.Is(e, fs.ErrPermission):
		code, msg = 403, "Папка недоступна"
	}
	cloudJSON(w, code, map[string]string{"error": msg})
}
func (s *CloudServer) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	auth := r.Header.Values("Authorization")
	if len(auth) != 1 || subtle.ConstantTimeCompare([]byte(auth[0]), []byte("Bearer "+s.Token)) != 1 {
		cloudFail(w, cloudError{401, "Требуется подключение по коду с компьютера"})
		return
	}
	// No browser CORS, cross-origin requests or HTML endpoints.
	if r.Header.Get("Origin") != "" {
		cloudFail(w, cloudError{403, "Запрос из браузера запрещён"})
		return
	}
	if !s.enter() {
		cloudFail(w, cloudError{410, "Время сеанса истекло"})
		return
	}
	defer s.wg.Done()
	q, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil {
		cloudFail(w, badPath)
		return
	}
	for _, v := range q {
		if len(v) != 1 {
			cloudFail(w, badPath)
			return
		}
	}
	want := "GET"
	switch r.URL.Path {
	case "/api/info", "/api/list", "/api/download":
	case "/api/upload", "/api/mkdir":
		want = "POST"
	default:
		cloudFail(w, cloudError{404, "Нет такого действия"})
		return
	}
	if r.Method != want {
		w.Header().Set("Allow", want)
		cloudFail(w, cloudError{405, "Метод не поддерживается"})
		return
	}
	switch r.URL.Path {
	case "/api/info":
		cloudJSON(w, 200, map[string]any{"name": s.name, "root": s.rootName, "free_bytes": cloudFreeSpace(s.rootPath), "max_upload": maxUploadBytes, "expires_at": s.ExpiresAt.Format(time.RFC3339)})
	case "/api/list":
		e = s.list(w, q.Get("path"))
	case "/api/download":
		select {
		case s.downloads <- struct{}{}:
			defer func() { <-s.downloads }()
		default:
			cloudFail(w, cloudError{429, "Слишком много передач"})
			return
		}
		e = s.download(w, r, q.Get("path"))
	case "/api/upload":
		select {
		case s.uploads <- struct{}{}:
			defer func() { <-s.uploads }()
		default:
			cloudFail(w, cloudError{429, "Слишком много передач"})
			return
		}
		e = s.upload(w, r, q.Get("dir"), q.Get("name"))
	case "/api/mkdir":
		e = s.mkdir(w, r.Context(), q.Get("dir"), q.Get("name"))
	}
	if e != nil {
		cloudFail(w, e)
	}
}
func cloudValidName(s string) bool {
	if s == "" || len(s) > 255 || !utf8.ValidString(s) || strings.HasPrefix(s, ".") || strings.HasSuffix(s, ".") || strings.HasSuffix(s, " ") || strings.ContainsAny(s, `\/:*?"<>|~`) {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) {
			return false
		}
	}
	stem, _, _ := strings.Cut(s, ".")
	stem = strings.ToUpper(strings.TrimRight(stem, " "))
	switch stem {
	case "CON", "CONIN$", "CONOUT$", "PRN", "AUX", "NUL", "CLOCK$":
		return false
	}
	if strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT") {
		tail := stem[3:]
		if len([]rune(tail)) == 1 && strings.Contains("0123456789¹²³", tail) {
			return false
		}
	}
	return true
}
func cloudPath(p string) (string, error) {
	if p == "" {
		return ".", nil
	}
	parts := strings.Split(p, "/")
	if len(p) > 2048 || len(parts) > 64 {
		return "", badPath
	}
	for _, n := range parts {
		if !cloudValidName(n) {
			return "", badPath
		}
	}
	return filepath.FromSlash(p), nil
}
func cloudJoin(dir, name string) string {
	if dir == "" {
		return name
	}
	return dir + "/" + name
}
func (s *CloudServer) inspect(p string, dir bool) (fs.FileInfo, string, error) {
	native, e := cloudPath(p)
	if e != nil {
		return nil, "", e
	}
	if p == "" {
		if !dir {
			return nil, "", badPath
		}
		f, e := s.root.Stat(".")
		return f, native, e
	}
	segments := strings.Split(p, "/")
	cur := ""
	var fi fs.FileInfo
	for i, n := range segments {
		cur = filepath.Join(cur, n)
		fi, e = s.root.Lstat(cur)
		if e != nil {
			return nil, "", e
		}
		if cloudLink(fi) {
			return nil, "", cloudError{403, "Ссылки и точки перенаправления недоступны"}
		}
		wantDir := i < len(segments)-1 || dir
		if (wantDir && !fi.IsDir()) || (!wantDir && !fi.Mode().IsRegular()) {
			return nil, "", cloudError{404, "Файл или папка не найдены"}
		}
	}
	return fi, native, nil
}
func cloudEntryFrom(name, p string, fi fs.FileInfo) cloudEntry {
	n := fi.Size()
	if fi.IsDir() {
		n = 0
	}
	return cloudEntry{name, p, fi.IsDir(), n, fi.ModTime().UnixMilli()}
}
func (s *CloudServer) list(w http.ResponseWriter, p string) error {
	_, path, e := s.inspect(p, true)
	if e != nil {
		return e
	}
	f, e := s.root.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	rows := make([]cloudEntry, 0)
	for {
		items, readErr := f.ReadDir(256)
		for _, d := range items {
			n := d.Name()
			if !cloudValidName(n) || d.Type()&os.ModeSymlink != 0 {
				continue
			}
			fi, e := d.Info()
			if e != nil || cloudLink(fi) || (!fi.IsDir() && !fi.Mode().IsRegular()) {
				continue
			}
			if len(rows) >= 10000 {
				return cloudError{422, "В папке слишком много файлов. Выбери вложенную папку."}
			}
			rows = append(rows, cloudEntryFrom(n, cloudJoin(p, n), fi))
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Dir != rows[j].Dir {
			return rows[i].Dir
		}
		a, b := strings.ToLower(rows[i].Name), strings.ToLower(rows[j].Name)
		if a == b {
			return rows[i].Name < rows[j].Name
		}
		return a < b
	})
	cloudJSON(w, 200, map[string]any{"path": p, "entries": rows})
	return nil
}
func (s *CloudServer) download(w http.ResponseWriter, r *http.Request, p string) error {
	_, native, e := s.inspect(p, false)
	if e != nil {
		return e
	}
	f, e := s.root.Open(native)
	if e != nil {
		return e
	}
	defer f.Close()
	fi, e := f.Stat()
	if e != nil {
		return e
	}
	if !fi.Mode().IsRegular() {
		return badPath
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filepath.Base(native)}))
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, r, filepath.Base(native), fi.ModTime(), f)
	return nil
}
func (s *CloudServer) target(dir, name string) (string, string, error) {
	if !cloudValidName(name) {
		return "", "", badPath
	}
	if _, _, e := s.inspect(dir, true); e != nil {
		return "", "", e
	}
	p := cloudJoin(dir, name)
	native, e := cloudPath(p)
	if e != nil {
		return "", "", e
	}
	if _, e = s.root.Lstat(native); e == nil {
		return "", "", fs.ErrExist
	} else if !errors.Is(e, fs.ErrNotExist) {
		return "", "", e
	}
	return p, native, nil
}
func (s *CloudServer) activeMutation(ctx context.Context, fn func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || !time.Now().Before(s.ExpiresAt) || ctx.Err() != nil {
		return cloudError{410, "Сеанс завершён"}
	}
	return fn()
}
func (s *CloudServer) mkdir(w http.ResponseWriter, ctx context.Context, dir, name string) error {
	p, native, e := s.target(dir, name)
	if e != nil {
		return e
	}
	e = s.activeMutation(ctx, func() error { return s.root.Mkdir(native, 0700) })
	if e != nil {
		return e
	}
	fi, e := s.root.Lstat(native)
	if e != nil {
		return e
	}
	cloudJSON(w, 201, cloudEntryFrom(name, p, fi))
	return nil
}
func (s *CloudServer) upload(w http.ResponseWriter, r *http.Request, dir, name string) error {
	if r.ContentLength > maxUploadBytes {
		return cloudError{413, "Файл больше 2 ГиБ"}
	}
	p, native, e := s.target(dir, name)
	if e != nil {
		return e
	}
	suffix, e := cloudRandom(18)
	if e != nil {
		return e
	}
	tmp := filepath.Join(filepath.Dir(native), stagePrefix+suffix)
	f, e := s.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	defer s.root.Remove(tmp)
	data := http.MaxBytesReader(w, r.Body, maxUploadBytes)
	n, copyErr := io.Copy(f, data)
	if copyErr == nil {
		copyErr = f.Sync()
	}
	closeErr := f.Close()
	if copyErr != nil {
		var limit *http.MaxBytesError
		if errors.As(copyErr, &limit) {
			return cloudError{413, "Файл больше 2 ГиБ"}
		}
		return cloudError{400, "Передача прервана, файл не сохранён"}
	}
	if closeErr != nil {
		return closeErr
	}
	if r.ContentLength >= 0 && n != r.ContentLength {
		return cloudError{400, "Данные получены не полностью"}
	}
	// Link creates a new directory entry atomically and never replaces an existing
	// one. Unsupported disk formats are rejected instead of unsafe overwrite.
	e = s.activeMutation(r.Context(), func() error { return cloudPublish(s.root, tmp, native) })
	if e != nil {
		return e
	}
	fi, e := s.root.Lstat(native)
	if e != nil {
		return e
	}
	cloudJSON(w, 201, cloudEntryFrom(name, p, fi))
	return nil
}
