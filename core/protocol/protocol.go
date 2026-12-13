// Package protocol: arayüzle (Swift) konuşma şeması. stdin'den JSON satırları okunur,
// stdout'a JSON olayları yazılır. Mesajlar helper.py ile birebir aynıdır; yeni istekler
// (accounts) "v" alanıyla protokol sürümünü taşır.
package protocol

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
	"sync"
)

// Version: protokol sürümü (yeni olaylarda "v" alanı).
const Version = 1

// KV ve Obj: alan sırası korunan JSON nesnesi (Python sözlüğü gibi).
type KV = [2]any

type Obj []KV

func (o Obj) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, kv := range o {
		if i > 0 {
			buf.WriteByte(',')
		}
		key, err := Marshal(kv[0])
		if err != nil {
			return nil, err
		}
		buf.Write(key)
		buf.WriteByte(':')
		value, err := Marshal(kv[1])
		if err != nil {
			return nil, err
		}
		buf.Write(value)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// Marshal: json.Dumps(ensure_ascii=False) gibi; <, >, & kaçırılmaz.
func Marshal(v any) ([]byte, error) {
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// MustMarshal: hata olursa "null".
func MustMarshal(v any) string {
	data, err := Marshal(v)
	if err != nil {
		return "null"
	}
	return string(data)
}

var (
	outLock sync.Mutex
	out     io.Writer = os.Stdout
)

// SetOutput: testler için.
func SetOutput(w io.Writer) {
	outLock.Lock()
	out = w
	outLock.Unlock()
}

// Emit: bir olayı tek satır olarak yazar.
func Emit(event Obj) {
	data, err := Marshal(event)
	if err != nil {
		return
	}
	outLock.Lock()
	defer outLock.Unlock()
	_, _ = out.Write(append(data, '\n'))
}

// Fail: kullanıcıya gösterilecek Türkçe hata. Timeout: ilk kelime süresinde gelmedi.
type Fail struct {
	Msg     string
	Timeout bool
}

func (f *Fail) Error() string { return f.Msg }

func NewFail(msg string) *Fail { return &Fail{Msg: msg} }

// SubprocessError: alt süreç zaman aşımı (Python subprocess.SubprocessError karşılığı).
type SubprocessError struct{ Err error }

func (e *SubprocessError) Error() string { return "subprocess: " + e.Err.Error() }

// Failure: sağlayıcı hatasını Türkçe kullanıcı mesajına çevirir.
func Failure(text, loginHint string) string {
	details := strings.ToLower(text)
	has := func(terms ...string) bool {
		for _, term := range terms {
			if strings.Contains(details, term) {
				return true
			}
		}
		return false
	}
	if has("usage limit", "rate limit", "quota", "credit balance", "429") {
		return "Üyelik kullanım sınırına ulaşıldı. Daha sonra tekrar dene."
	}
	if has("not logged in", "unauthorized", "authentication", "please log in", "/login", "401", "login required") {
		return loginHint
	}
	if has("network", "connection", "stream disconnected", "timed out", "resolve host", "offline") {
		return "Sağlayıcıya bağlanılamadı. İnternet bağlantını kontrol edip tekrar dene."
	}
	return "Sağlayıcı yanıt veremedi. Hesabını ve resmî uygulamanın güncel olduğunu kontrol et."
}

// SearchStatus: "Web'de aranıyor: …" durum metni.
func SearchStatus(query any) string {
	text := ""
	if Truthy(query) {
		text = PyStr(query)
	}
	text = Truncate(JoinFields(text), 80)
	if text != "" {
		return "Web'de aranıyor: " + text
	}
	return "Web'de aranıyor…"
}
