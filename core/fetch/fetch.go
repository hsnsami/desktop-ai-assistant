package fetch

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	Timeout   = 12 * time.Second
	MaxBytes  = 4 * 1024 * 1024
	MaxRedirs = 5
	UserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 " +
		"(KHTML, like Gecko) Version/26.0 Safari/605.1.15"
)

// Page: açılan sayfa (helper.py fetch_page ile aynı alanlar).
type Page struct {
	URL   string      `json:"url"`
	Title string      `json:"title"`
	Text  string      `json:"text"`
	Links [][2]string `json:"links"`
}

// Blocked: yerel ya da özel ağ adresi: açılmaz.
type Blocked struct{ What string }

func (b *Blocked) Error() string { return b.What }

// Resolver: DNS çözümü (testlerde değiştirilir).
type Resolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

// Fetcher: güvenli indirici. Origin yalnızca test içindir ("127.0.0.1:port": bu tek adrese izin).
type Fetcher struct {
	Resolver Resolver
	Origin   string
	// PDFText: PDF baytlarından metin (uygulamanın PDFKit aracı); nil ise boş.
	PDFText func([]byte) string
}

func (f *Fetcher) resolver() Resolver {
	if f.Resolver != nil {
		return f.Resolver
	}
	return net.DefaultResolver
}

func (f *Fetcher) allowedOrigin(host, port string) bool {
	return f.Origin != "" && net.JoinHostPort(strings.Trim(host, "[]"), port) == f.Origin
}

// hostAllowed: ad düzeyinde denetim (yönlendirmede de kullanılır).
func (f *Fetcher) hostAllowed(host, port string) bool {
	return f.allowedOrigin(host, port) || PublicHost(host)
}

// dial: adres çözülür, hepsi genel değilse hiç bağlanılmaz; bağlanılan adres doğrulanmış IP'dir.
func (f *Fetcher) dial(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	origin := f.allowedOrigin(host, port)
	if !origin && !PublicHost(host) {
		return nil, &Blocked{"yerel ağ adresi: " + host}
	}
	var addresses []netip.Addr
	if literal, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		addresses = []netip.Addr{literal}
	} else {
		infos, err := f.resolver().LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		for _, info := range infos {
			ip, ok := netip.AddrFromSlice(info.IP)
			if !ok {
				continue
			}
			if info.IP.To4() != nil {
				ip = ip.Unmap()
			}
			addresses = append(addresses, ip.WithZone(info.Zone))
		}
	}
	if len(addresses) == 0 {
		return nil, &Blocked{"yerel ağ adresi: " + host}
	}
	for _, ip := range addresses {
		if !(origin && ip.String() == strings.Trim(host, "[]")) && !PublicAddress(ip) {
			return nil, &Blocked{"yerel ağ adresi: " + host}
		}
	}
	dialer := &net.Dialer{Timeout: Timeout}
	var lastErr error = fmt.Errorf("bağlanılamadı: %s", host)
	for _, ip := range addresses {
		conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(ip.String(), port))
		if err == nil {
			return &deadlineConn{conn}, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

// deadlineConn: her okuma/yazma için ayrı süre (Python soket zaman aşımı gibi).
type deadlineConn struct{ net.Conn }

func (c *deadlineConn) Read(p []byte) (int, error) {
	_ = c.Conn.SetReadDeadline(time.Now().Add(Timeout))
	return c.Conn.Read(p)
}

func (c *deadlineConn) Write(p []byte) (int, error) {
	_ = c.Conn.SetWriteDeadline(time.Now().Add(Timeout))
	return c.Conn.Write(p)
}

func (f *Fetcher) client() *http.Client {
	transport := &http.Transport{
		Proxy:                  nil, // vekil yok: doğrudan bağlantı
		DialContext:            f.dial,
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:    Timeout,
		ResponseHeaderTimeout:  Timeout,
		DisableKeepAlives:      true,
		DisableCompression:     true,
		MaxResponseHeaderBytes: 1 << 20,
	}
	return &http.Client{
		Transport: transport,
		Jar:       nil, // çerez yok
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse // yönlendirmeler elle denetlenir
		},
	}
}

type httpError struct{ code int }

func (e *httpError) Error() string { return fmt.Sprintf("HTTP %d", e.code) }

// open: GET + elle yönlendirme (en fazla 5; her adımda şema ve ad denetimi, bağlantıda IP denetimi).
func (f *Fetcher) open(raw, accept string) (*http.Response, string, error) {
	client := f.client()
	current := raw
	visited := map[string]int{}
	for {
		request, err := http.NewRequest(http.MethodGet, current, nil)
		if err != nil {
			return nil, current, err
		}
		request.Header.Set("User-Agent", UserAgent)
		request.Header.Set("Accept-Language", "tr,en;q=0.8")
		request.Header.Set("Accept-Encoding", "identity")
		if accept != "" {
			request.Header.Set("Accept", accept)
		}
		response, err := client.Do(request)
		if err != nil {
			return nil, current, err
		}
		code := response.StatusCode
		if code >= 200 && code < 300 {
			return response, current, nil
		}
		location := response.Header.Get("Location")
		if location == "" {
			location = response.Header.Get("Uri")
		}
		redirect := code == 301 || code == 302 || code == 303 || code == 307 || code == 308
		response.Body.Close()
		if !redirect || location == "" {
			return nil, current, &httpError{code}
		}
		base, _ := url.Parse(current)
		target, err := url.Parse(location)
		if err != nil {
			return nil, current, &httpError{code}
		}
		next := base.ResolveReference(target)
		if next.Path == "" && next.Host != "" {
			next.Path = "/"
		}
		scheme := strings.ToLower(next.Scheme)
		if scheme != "http" && scheme != "https" && scheme != "ftp" && scheme != "" {
			return nil, current, &httpError{code} // urllib: bu şemaya yönlendirme yok
		}
		if (scheme != "http" && scheme != "https") || !f.hostAllowed(next.Hostname(), portOf(next)) {
			return nil, current, &Blocked{fmt.Sprintf("yönlendirme engellendi: %s://%s", scheme, next.Hostname())}
		}
		nextText := next.String()
		if len(visited) >= MaxRedirs || visited[nextText] >= 4 {
			return nil, current, &httpError{code}
		}
		visited[nextText]++
		current = nextText
	}
}

func portOf(u *url.URL) string {
	if port := u.Port(); port != "" {
		return port
	}
	if strings.ToLower(u.Scheme) == "https" {
		return "443"
	}
	return "80"
}

// errorName: Python'daki hata sınıfı adına yakın kısa ad.
func errorName(err error) string {
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "TimeoutError"
	}
	return "URLError"
}

// FetchPage: bağlantıyı çerezsiz indirir: başlık, metin ve yeni bağlantılar.
func (f *Fetcher) FetchPage(raw string) Page {
	page := Page{URL: raw, Links: [][2]string{}}
	parts, err := url.Parse(raw)
	scheme := ""
	if err == nil {
		scheme = strings.ToLower(parts.Scheme)
	}
	if err != nil || (scheme != "http" && scheme != "https") || !f.hostAllowed(parts.Hostname(), portOf(parts)) {
		page.Text = "(Sayfa açılmadı: yerel ağ ya da desteklenmeyen adres.)"
		return page
	}
	response, final, err := f.open(raw, "")
	var data []byte
	kind, charset := "text/plain", "utf-8"
	if err == nil {
		page.URL = final
		kind, charset = contentType(response.Header.Get("Content-Type"))
		data, err = io.ReadAll(io.LimitReader(response.Body, MaxBytes))
		response.Body.Close()
	}
	if err != nil {
		var statusErr *httpError
		var blockedErr *Blocked
		switch {
		case errors.As(err, &statusErr):
			page.Text = fmt.Sprintf("(Sayfa açılamadı: HTTP %d)", statusErr.code)
		case errors.As(err, &blockedErr):
			page.Text = "(Sayfa açılmadı: yerel ağ adresine gidiyor.)"
		default:
			page.Text = fmt.Sprintf("(Sayfa açılamadı: %s)", errorName(err))
		}
		return page
	}
	head := bytes.ToLower(bytes.TrimLeft(data, " \t\n\r\v\f"))
	if len(head) > 15 {
		head = head[:15]
	}
	switch {
	case kind == "application/pdf" || bytes.HasPrefix(data, []byte("%PDF")):
		if f.PDFText != nil {
			page.Text = f.PDFText(data)
		}
		if page.Text == "" {
			page.Text = "(PDF metni okunamadı.)"
		}
		trimmed := strings.TrimRight(page.URL, "/")
		last := trimmed[strings.LastIndex(trimmed, "/")+1:]
		if unquoted, err := url.PathUnescape(last); err == nil {
			last = unquoted
		}
		page.Title = last
	case strings.Contains(kind, "html") || bytes.HasPrefix(head, []byte("<!doctype")) || bytes.HasPrefix(head, []byte("<html")):
		parsed := ParseHTML(Decode(data, charset), page.URL)
		page.Title = parsed.Title
		page.Text = parsed.Text
		page.Links = parsed.Links
	case strings.HasPrefix(kind, "text/") || kind == "application/json" || kind == "application/xml":
		page.Text = Decode(data, charset)
	default:
		page.Text = fmt.Sprintf("(Bu bağlantı metin değil: %s)", kind)
	}
	return page
}

// Download: bir dosyayı (sayfa görseli, PDF) aynı korumayla indirir: yalnızca http/https, genel
// internet adresleri; ad, DNS sonucu ve her yönlendirme bağlanmadan önce denetlenir, vekil ve çerez yok.
// limit baytı aşan dosya indirilmez. Dönen tür Content-Type'ın kendisidir ("image/png" gibi).
func (f *Fetcher) Download(raw, accept string, limit int64) ([]byte, string, error) {
	parts, err := url.Parse(raw)
	if err != nil {
		return nil, "", err
	}
	scheme := strings.ToLower(parts.Scheme)
	if (scheme != "http" && scheme != "https") || !f.hostAllowed(parts.Hostname(), portOf(parts)) {
		return nil, "", &Blocked{"yerel ağ ya da desteklenmeyen adres"}
	}
	response, _, err := f.open(raw, accept)
	if err != nil {
		return nil, "", err
	}
	defer response.Body.Close()
	if response.ContentLength > limit {
		return nil, "", errors.New("dosya çok büyük")
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, "", err
	}
	if int64(len(data)) > limit {
		return nil, "", errors.New("dosya çok büyük")
	}
	kind, _ := contentType(response.Header.Get("Content-Type"))
	return data, kind, nil
}

// contentType: Python email get_content_type()/get_content_charset() gibi.
func contentType(header string) (string, string) {
	kind, params, err := mime.ParseMediaType(header)
	if err != nil {
		main := strings.ToLower(strings.TrimSpace(strings.SplitN(header, ";", 2)[0]))
		if strings.Count(main, "/") != 1 {
			return "text/plain", "utf-8"
		}
		kind = main
		params = map[string]string{}
	}
	if strings.Count(kind, "/") != 1 {
		kind = "text/plain"
	}
	charset := strings.ToLower(params["charset"])
	if charset == "" {
		charset = "utf-8"
	}
	return kind, charset
}

// PDFTextWith: uygulamanın PDFKit aracıyla ("AIaSor --pdf-text dosya") metin çıkarır.
func PDFTextWith(binary string, env []string) func([]byte) string {
	return func(data []byte) string {
		if info, err := os.Stat(binary); err != nil || !info.Mode().IsRegular() {
			return ""
		}
		file, err := os.CreateTemp("", "*.pdf")
		if err != nil {
			return ""
		}
		defer os.Remove(file.Name())
		_, err = file.Write(data)
		file.Close()
		if err != nil {
			return ""
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		command := exec.CommandContext(ctx, binary, "--pdf-text", file.Name())
		command.Env = env
		output, err := command.Output()
		if ctx.Err() != nil {
			return ""
		}
		return strings.TrimSpace(strings.ToValidUTF8(string(output), "\uFFFD"))
	}
}
