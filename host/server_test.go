package main

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func startCloudTest(t *testing.T, dur time.Duration) (*CloudServer, *http.Client, string) {
	t.Helper()
	dir := t.TempDir()
	ip := net.IPv4(127, 0, 0, 1).To4()
	n := &net.IPNet{IP: ip, Mask: net.CIDRMask(8, 32)}
	s, e := startBoundCloud(ip, n, dir, dur)
	if e != nil {
		t.Fatal(e)
	}
	// Trust the exact in-memory DER from the session's self-signed certificate,
	// never the system-wide trust store or blanket TLS verification exceptions.
	conn, e := tls.Dial("tcp", s.listener.Addr().String(), &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true, VerifyConnection: func(cs tls.ConnectionState) error {
		if len(cs.PeerCertificates) != 1 {
			return fmt.Errorf("certificate count")
		}
		c := cs.PeerCertificates[0]
		sum := sha256.Sum256(c.Raw)
		if hex.EncodeToString(sum[:]) != s.Pin {
			return fmt.Errorf("fingerprint mismatch")
		}
		return c.VerifyHostname("127.0.0.1")
	}})
	if e != nil {
		t.Fatal(e)
	}
	der := conn.ConnectionState().PeerCertificates[0]
	conn.Close()
	roots := x509.NewCertPool()
	roots.AddCert(der)
	cl := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots}}, Timeout: 4 * time.Second}
	t.Cleanup(func() { cl.CloseIdleConnections(); s.Stop() })
	return s, cl, dir
}
func cloudReq(t *testing.T, cl *http.Client, method, endpoint, token, body string) (int, []byte) {
	t.Helper()
	req, e := http.NewRequest(method, endpoint, strings.NewReader(body))
	if e != nil {
		t.Fatal(e)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, e := cl.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	out, e := io.ReadAll(res.Body)
	if e != nil {
		t.Fatal(e)
	}
	return res.StatusCode, out
}
func TestCloudExchange(t *testing.T) {
	s, c, dir := startCloudTest(t, time.Minute)
	for _, p := range []string{"info", "list", "download", "mkdir", "upload", "unknown"} {
		if code, b := cloudReq(t, c, "GET", s.URL+"/api/"+p, "", ""); code != 401 || bytes.Contains(b, []byte("entries")) {
			t.Fatalf("%s unauthorized: %d %q", p, code, b)
		}
	}
	code, b := cloudReq(t, c, "GET", s.URL+"/api/info", s.Token, "")
	var i struct {
		Root      string `json:"root"`
		FreeBytes int64  `json:"free_bytes"`
		MaxUpload int64  `json:"max_upload"`
		ExpiresAt string `json:"expires_at"`
	}
	if e := json.Unmarshal(b, &i); code != 200 || e != nil || i.Root != filepath.Base(dir) || i.MaxUpload != 2147483648 || i.FreeBytes <= 0 {
		t.Fatalf("info: %s", b)
	}
	if _, e := time.Parse(time.RFC3339, i.ExpiresAt); e != nil {
		t.Fatal(e)
	}
	q := url.Values{"dir": {""}, "name": {"Лекции"}}
	if c0, b0 := cloudReq(t, c, "POST", s.URL+"/api/mkdir?"+q.Encode(), s.Token, ""); c0 != 201 {
		t.Fatalf("mkdir: %d %s", c0, b0)
	}
	q = url.Values{"dir": {"Лекции"}, "name": {"слайд 1.txt"}}
	up := s.URL + "/api/upload?" + q.Encode()
	if c0, b0 := cloudReq(t, c, "POST", up, s.Token, "test file"); c0 != 201 {
		t.Fatalf("upload: %d %s", c0, b0)
	}
	if c0, _ := cloudReq(t, c, "POST", up, s.Token, "replace"); c0 != 409 {
		t.Fatalf("overwrite %d", c0)
	}
	into := filepath.Join(dir, "Лекции", "слайд 1.txt")
	d, e := os.ReadFile(into)
	if e != nil || string(d) != "test file" {
		t.Fatalf("saved %s %v", d, e)
	}
	q = url.Values{"path": {"Лекции"}}
	code, b = cloudReq(t, c, "GET", s.URL+"/api/list?"+q.Encode(), s.Token, "")
	var rows struct {
		Path    string
		Entries []cloudEntry
	}
	if e = json.Unmarshal(b, &rows); e != nil || code != 200 || len(rows.Entries) != 1 || rows.Entries[0].Path != "Лекции/слайд 1.txt" || rows.Entries[0].Size != 9 || rows.Entries[0].MtimeMs <= 0 {
		t.Fatalf("list: %s", b)
	}
	q = url.Values{"path": {"Лекции/слайд 1.txt"}}
	down := s.URL + "/api/download?" + q.Encode()
	if code, b = cloudReq(t, c, "GET", down, s.Token, ""); code != 200 || string(b) != "test file" {
		t.Fatalf("download: %d %q", code, b)
	}
	req, _ := http.NewRequest("GET", down, nil)
	req.Header.Set("Authorization", "Bearer "+s.Token)
	req.Header.Set("Range", "bytes=0-3")
	res, e := c.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	b, e = io.ReadAll(res.Body)
	res.Body.Close()
	if e != nil || res.StatusCode != 206 || string(b) != "test" {
		t.Fatalf("range %s", b)
	}
}
func TestCloudBoundaryInputs(t *testing.T) {
	for _, p := range []string{".", "..", "/a", "a//b", "../../b", "a/../b", `a\b`, "x/file:stream", "nul.txt", "con", "COM¹.txt", "a/space.", "x/.homecloud-part-test", "bad~1", "abc\tname", "zero\u0000byte"} {
		if _, e := cloudPath(p); e == nil {
			t.Errorf("accepted %q", p)
		}
	}
	for _, p := range []string{"", "Фото", "Видео/Рейс 01 (ночь).mp4"} {
		if _, e := cloudPath(p); e != nil {
			t.Errorf("rejected %q", p)
		}
	}
	for _, ip := range []string{"0.0.0.0", "127.0.0.1", "127.1", "1.1.1.1", "localhost", "[::1]", "::ffff:192.168.1.1", "100.64.1.5"} {
		if s, e := StartServer(ip, t.TempDir(), time.Hour); e == nil {
			s.Stop()
			t.Fatalf("unexpected address %s", ip)
		}
	}
	s, c, dir := startCloudTest(t, time.Minute)
	os.WriteFile(filepath.Join(dir, stagePrefix+"fixture"), []byte("partial"), 0600)
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "private"), []byte("fixture"), 0600)
	if e := os.Symlink(outside, filepath.Join(dir, "link")); e != nil {
		t.Logf("symlink unavailable: %v", e)
	} else {
		for _, path := range []string{"/api/list?path=link", "/api/download?path=link%2Fprivate"} {
			if code, _ := cloudReq(t, c, "GET", s.URL+path, s.Token, ""); code != 403 {
				t.Fatalf("symlink %s %d", path, code)
			}
		}
	}
	_, b := cloudReq(t, c, "GET", s.URL+"/api/list", s.Token, "")
	if bytes.Contains(b, []byte("link")) || bytes.Contains(b, []byte(stagePrefix)) {
		t.Fatalf("private files in list: %s", b)
	}
}
func TestCloudConcurrentPublish(t *testing.T) {
	s, c, dir := startCloudTest(t, time.Minute)
	var wg sync.WaitGroup
	codeCh := make(chan int, 2)
	eCh := make(chan error, 2)
	for _, b := range []string{"first", "other"} {
		wg.Add(1)
		go func(b string) {
			defer wg.Done()
			req, _ := http.NewRequest("POST", s.URL+"/api/upload?name=work.txt", strings.NewReader(b))
			req.Header.Set("Authorization", "Bearer "+s.Token)
			res, e := c.Do(req)
			if e != nil {
				eCh <- e
				return
			}
			io.Copy(io.Discard, res.Body)
			res.Body.Close()
			codeCh <- res.StatusCode
		}(b)
	}
	wg.Wait()
	close(eCh)
	close(codeCh)
	for e := range eCh {
		t.Fatal(e)
	}
	counts := map[int]int{}
	for code := range codeCh {
		counts[code]++
	}
	if counts[201] != 1 || counts[409] != 1 {
		t.Fatalf("race %v", counts)
	}
	entries, e := os.ReadDir(dir)
	if e != nil || len(entries) != 1 || entries[0].Name() != "work.txt" {
		t.Fatalf("temporary files %v %v", entries, e)
	}
}
func TestCloudRevocation(t *testing.T) {
	s, c, _ := startCloudTest(t, time.Minute)
	s.Stop()
	select {
	case <-s.Done:
	default:
		t.Fatal("not revoked")
	}
	if res, e := c.Get(s.URL + "/api/info"); e == nil {
		res.Body.Close()
		t.Fatal("listener still open")
	}
	s1, _, _ := startCloudTest(t, time.Minute)
	if s.Pin == s1.Pin || s.Token == s1.Token {
		t.Fatal("session secrets reused")
	}
}
func TestCloudTimedExpiry(t *testing.T) {
	s, _, _ := startCloudTest(t, 600*time.Millisecond)
	select {
	case <-s.Done:
	case <-time.After(4 * time.Second):
		t.Fatal("expiration failed")
	}
}

func TestCloudAbortMidTransfer(t *testing.T) {
	s, c, dir := startCloudTest(t, time.Minute)
	rd, wr := io.Pipe()
	req, _ := http.NewRequest("POST", s.URL+"/api/upload?name=unfinished.mov", rd)
	req.Header.Set("Authorization", "Bearer "+s.Token)
	clientDone := make(chan struct{})
	go func() {
		defer close(clientDone)
		resp, e := c.Do(req)
		if e == nil {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
	}()
	if _, e := wr.Write([]byte("incomplete")); e != nil {
		t.Fatal(e)
	}
	started := false
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		a, _ := os.ReadDir(dir)
		if len(a) > 0 {
			started = true
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !started {
		wr.Close()
		t.Fatal("transfer never started")
	}
	s.Stop()
	wr.CloseWithError(io.ErrUnexpectedEOF)
	select {
	case <-clientDone:
	case <-time.After(5 * time.Second):
		t.Fatal("client still transferring")
	}
	a, e := os.ReadDir(dir)
	if e != nil || len(a) != 0 {
		t.Fatalf("temporary/partial file after disconnect: %v %v", a, e)
	}
}
func TestCloudUploadSizeGuard(t *testing.T) {
	s, _, dir := startCloudTest(t, time.Minute)
	req, _ := http.NewRequest("POST", s.URL+"/api/upload?name=big.bin", strings.NewReader("x"))
	req.ContentLength = maxUploadBytes + 1
	req.Header.Set("Authorization", "Bearer "+s.Token)
	w := httptest.NewRecorder()
	s.serve(w, req)
	if w.Code != 413 {
		t.Fatalf("got %d", w.Code)
	}
	a, e := os.ReadDir(dir)
	if e != nil || len(a) != 0 {
		t.Fatalf("unexpected file %v", a)
	}
}
