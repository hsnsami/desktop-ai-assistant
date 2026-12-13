package fetch

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type fakeResolver map[string][]string

func (f fakeResolver) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	var out []net.IPAddr
	for _, address := range f[host] {
		out = append(out, net.IPAddr{IP: net.ParseIP(address)})
	}
	if out == nil {
		return nil, errors.New("no such host")
	}
	return out, nil
}

// Ad genel görünür ama DNS yerel adres döndürür: bağlanmadan engellenir.
func TestDNSResultChecked(t *testing.T) {
	f := &Fetcher{Resolver: fakeResolver{"ornek.example": {"192.168.1.1"}, "karisik.example": {"8.8.8.8", "10.0.0.1"},
		"localtest.me": {"127.0.0.1"}}}
	for _, host := range []string{"ornek.example", "karisik.example", "localtest.me"} {
		_, err := f.dial(context.Background(), "tcp", host+":80")
		var blocked *Blocked
		if !errors.As(err, &blocked) {
			t.Errorf("%s: engellenmedi: %v", host, err)
		}
		if page := f.FetchPage("http://" + host + "/"); page.Text != "(Sayfa açılmadı: yerel ağ adresine gidiyor.)" {
			t.Errorf("%s: %q", host, page.Text)
		}
	}
}

func TestSchemes(t *testing.T) {
	f := &Fetcher{Resolver: fakeResolver{}}
	for _, raw := range []string{"file:///etc/hosts", "ftp://example.com/", "data:text/plain,x", "http://127.0.0.1:9/",
		"http://[::1]/", "http://169.254.169.254/latest/meta-data/", "http://router/", "http://0x7f.0.0.1/"} {
		if text := f.FetchPage(raw).Text; !strings.Contains(text, "Sayfa açılmadı") {
			t.Errorf("%s: %q", raw, text)
		}
	}
}

func TestRedirects(t *testing.T) {
	var mu sync.Mutex
	var hits []string
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits = append(hits, r.URL.Path)
		mu.Unlock()
		port := server.Listener.Addr().(*net.TCPAddr).Port
		targets := map[string]string{"/yerel": fmt.Sprintf("http://localhost:%d/gizli", port),
			"/ozel": "http://10.255.255.1/gizli", "/dosya": "file:///etc/hosts",
			"/baska-port": "http://127.0.0.1:9/gizli", "/ipv6": fmt.Sprintf("http://[::1]:%d/gizli", port),
			"/dongu": "/dongu2", "/dongu2": "/dongu3", "/dongu3": "/dongu4", "/dongu4": "/dongu5", "/dongu5": "/dongu6",
			"/dongu6": "/dongu7"}
		if target, ok := targets[r.URL.Path]; ok {
			http.Redirect(w, r, target, http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<html><head><title>Tamam</title></head><body><p>merhaba &amp; <a href="/x">Bağ</a></p><script>gizli()</script></body></html>`)
	}))
	defer server.Close()
	origin := server.Listener.Addr().String()
	f := &Fetcher{Origin: origin}
	page := f.FetchPage(server.URL + "/tamam")
	if page.Title != "Tamam" || page.Text != "merhaba & Bağ" || len(page.Links) != 1 || page.Links[0][1] != server.URL+"/x" {
		t.Fatalf("sayfa: %+v", page)
	}
	for _, path := range []string{"/yerel", "/ozel", "/baska-port", "/ipv6"} {
		if text := f.FetchPage(server.URL + path).Text; text != "(Sayfa açılmadı: yerel ağ adresine gidiyor.)" {
			t.Errorf("%s: %q", path, text)
		}
	}
	if text := f.FetchPage(server.URL + "/dosya").Text; text != "(Sayfa açılamadı: HTTP 302)" {
		t.Errorf("dosya: %q", text)
	}
	if text := f.FetchPage(server.URL + "/dongu").Text; text != "(Sayfa açılamadı: HTTP 302)" {
		t.Errorf("en fazla 5 yönlendirme: %q", text)
	}
	if text := (&Fetcher{}).FetchPage(server.URL + "/tamam").Text; !strings.HasPrefix(text, "(Sayfa açılmadı") {
		t.Errorf("test izni olmadan yerel sunucu açıldı: %q", text)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, hit := range hits {
		if hit == "/gizli" {
			t.Fatal("yerel hedefe istek gitti")
		}
	}
}

func TestDecode(t *testing.T) {
	if got := Decode([]byte{0xDD, 0xFE, 0x80}, "windows-1254"); got != "İş€" {
		t.Errorf("windows-1254: %q", got)
	}
	if got := Decode([]byte{0xE9}, "iso-8859-1"); got != "é" {
		t.Errorf("latin-1: %q", got)
	}
}
