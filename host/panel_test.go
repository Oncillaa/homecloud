package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func panelTest(t *testing.T) *panel {
	t.Helper()
	p, e := newPanel("127.0.0.1:48227")
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func panelReq(p *panel, path, body string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "http://"+p.host+path, strings.NewReader(body))
	r.RemoteAddr = "127.0.0.1:31337"
	r.Header.Set("Origin", "http://"+p.host)
	r.Header.Set("X-Panel-Key", p.secret)
	r.Header.Set("Content-Type", "application/json")
	return r
}
func TestPanelLocalGuards(t *testing.T) {
	p := panelTest(t)
	for name, edit := range map[string]func(*http.Request){"no key": func(r *http.Request) { r.Header.Del("X-Panel-Key") }, "no origin": func(r *http.Request) { r.Header.Del("Origin") }, "foreign origin": func(r *http.Request) { r.Header.Set("Origin", "http://example.test") }, "foreign host": func(r *http.Request) { r.Host = "bad-name.test" }, "nonloopback remote": func(r *http.Request) { r.RemoteAddr = "192.168.10.8:8080" }, "get": func(r *http.Request) { r.Method = "GET" }, "fetch-site": func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }, "query": func(r *http.Request) { r.URL.RawQuery = "a=b" }, "form": func(r *http.Request) { r.Header.Set("Content-Type", "application/x-www-form-urlencoded") }} {
		t.Run(name, func(t *testing.T) {
			r := panelReq(p, "/control/state", "{}")
			edit(r)
			w := httptest.NewRecorder()
			p.ServeHTTP(w, r)
			if w.Code < 400 {
				t.Fatalf("unexpected %d", w.Code)
			}
		})
	}
}
func TestPanelUnlockAndNoneByDefault(t *testing.T) {
	p := panelTest(t)
	w := httptest.NewRecorder()
	p.ServeHTTP(w, panelReq(p, "/control/unlock", `{"code":"WRONG"}`))
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
	p.lastTry = time.Time{}
	w = httptest.NewRecorder()
	r := panelReq(p, "/control/unlock", `{"code":"`+p.code[:5]+"-"+p.code[5:]+`"}`)
	r.Header.Del("X-Panel-Key")
	p.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), p.secret) {
		t.Fatal(w.Code)
	}
	w = httptest.NewRecorder()
	p.ServeHTTP(w, panelReq(p, "/control/state", "{}"))
	if w.Code != 200 || strings.Contains(w.Body.String(), "pair") || !strings.Contains(w.Body.String(), `"active":false`) {
		t.Fatal(w.Body.String())
	}
	w = httptest.NewRecorder()
	p.ServeHTTP(w, panelReq(p, "/control/start", `{"hours":9}`))
	if w.Code != 400 {
		t.Fatal(w.Code)
	}
	w = httptest.NewRecorder()
	p.ServeHTTP(w, panelReq(p, "/control/start", `{"hours":1,"ip":"127.0.0.1"}`))
	if w.Code != 400 {
		t.Fatal(w.Code)
	}
}
func TestPanelFrontEnd(t *testing.T) {
	p := panelTest(t)
	for _, path := range []string{"/", "/panel.js", "/qr.js", "/panel.css", "/NOTICE.txt"} {
		w := httptest.NewRecorder()
		r := panelReq(p, path, "")
		r.Method = "GET"
		p.ServeHTTP(w, r)
		if w.Code != 200 || w.Body.Len() < 200 || strings.Contains(w.Body.String(), p.secret) || strings.Contains(w.Body.String(), p.code) {
			t.Fatal(path, w.Code)
		}
		if w.Header().Get("Referrer-Policy") != "no-referrer" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Fatal("headers")
		}
	}
}
func TestPanelFilesystem(t *testing.T) {
	p := panelTest(t)
	h, e := os.UserHomeDir()
	if e != nil {
		t.Fatal(e)
	}
	for _, s := range []string{filepath.Dir(h), h, filepath.Join(h, "Documents"), filepath.Join(h, ".ssh"), "relative", string(os.PathSeparator)} {
		if _, e = p.prepareFolder(s, false); e == nil {
			t.Error("allowed non-isolated folder", s)
		}
	}
	f := t.TempDir()
	if _, e = p.prepareFolder(f, false); e != nil {
		t.Fatal(e)
	}
	target := filepath.Join(f, "real")
	if e = os.Mkdir(target, 0700); e != nil {
		t.Fatal(e)
	}
	if e = os.Symlink(target, filepath.Join(f, "link")); e == nil {
		if _, e = p.prepareFolder(filepath.Join(f, "link"), false); e == nil {
			t.Fatal("symlink root accepted")
		}
	}
}
func TestPanelPairFormat(t *testing.T) {
	p := panelTest(t)
	d := make(chan struct{})
	p.cloud = &CloudServer{URL: "https://192.168.1.3:50444", Token: "sample12345", Pin: strings.Repeat("a", 64), Done: d, ExpiresAt: time.Now().Add(time.Hour)}
	s := p.state()
	u, e := url.Parse(s["pair"].(string))
	if e != nil || u.Scheme != "homecloud" || u.Host != "pair" || u.Query().Get("v") != "1" || u.Query().Get("url") != p.cloud.URL || u.Query().Get("pin") != p.cloud.Pin || u.Query().Get("token") != p.cloud.Token {
		t.Fatal("pair format")
	}
	close(d)
	b, _ := json.Marshal(p.state())
	if strings.Contains(string(b), "pair") || p.cloud != nil {
		t.Fatal("expired state")
	}
}
