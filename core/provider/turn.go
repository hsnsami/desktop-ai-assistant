package provider

import (
	"regexp"
	"strings"
	"sync"
	"time"

	"aiasor/core/protocol"
)

const (
	FirstTokenTimeout = 60 * time.Second
	TurnTimeout       = 150 * time.Second
	FirstTokenRetry   = 15 * time.Second // bu sürede ilk kelime gelmezse süreç yenilenir, soru bir kez yeniden gönderilir
)

// Directive: modelin bağlantı isteği ("[[AÇ 3]]", "[[AÇ 3, 7]]").
var Directive = regexp.MustCompile(`(?i)^[` + wsClass + `]*\[\[[` + wsClass + `]*A[ÇC][` + wsClass + `]*([0-9,` + wsClass + `]+)\]\][` + wsClass + `]*$`)

const wsClass = `\t\n\v\f\r\x1c-\x1f \x{85}\p{Z}`

type event struct {
	kind  string
	value string
	isNil bool
}

// Turn: bir sorunun cevap akışı: sağlayıcı okuyucusu olay koyar, ask goroutine'i yayınlar.
type Turn struct {
	ID   any    // isteğin kimliği (JSON değeri olduğu gibi geri gönderilir)
	Conv string // konuşma
	Gate bool   // true: "[[AÇ n]]" isteği panele akmasın diye cevabın başı tutulur

	mu     sync.Mutex
	queue  []event
	signal chan struct{}
	text   []string
	cancel func()
}

func NewTurn(id any, conv string) *Turn {
	return &Turn{ID: id, Conv: conv, signal: make(chan struct{}, 1)}
}

func (t *Turn) put(e event) {
	t.mu.Lock()
	t.queue = append(t.queue, e)
	t.mu.Unlock()
	select {
	case t.signal <- struct{}{}:
	default:
	}
}

func (t *Turn) get(timeout time.Duration) (event, bool) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		t.mu.Lock()
		if len(t.queue) > 0 {
			e := t.queue[0]
			t.queue = t.queue[1:]
			t.mu.Unlock()
			return e, true
		}
		t.mu.Unlock()
		select {
		case <-t.signal:
		case <-timer.C:
			return event{}, false
		}
	}
}

func (t *Turn) Delta(text string) {
	if text != "" {
		t.put(event{kind: "delta", value: text})
	}
}

// Done: cevap bitti; final nil ise sağlayıcı son metni vermedi.
func (t *Turn) Done(final *string) {
	if final == nil {
		t.put(event{kind: "done", isNil: true})
	} else {
		t.put(event{kind: "done", value: *final})
	}
}

// Activity: model web'de arıyor: panelde durum gösterilir, ilk kelime süresi uzatılır.
func (t *Turn) Activity(text string) { t.put(event{kind: "status", value: text}) }

func (t *Turn) Error(message string) { t.put(event{kind: "error", value: message}) }

func (t *Turn) SetCancel(cancel func()) {
	t.mu.Lock()
	t.cancel = cancel
	t.mu.Unlock()
}

// Cancel: varsa sağlayıcıya durdurma gönderir (hatalar yutulur).
func (t *Turn) Cancel() bool {
	t.mu.Lock()
	cancel := t.cancel
	t.mu.Unlock()
	if cancel == nil {
		return false
	}
	func() {
		defer func() { _ = recover() }()
		cancel()
	}()
	return true
}

func (t *Turn) emitDelta(text string) {
	protocol.Emit(Obj{{"type", "delta"}, {"id", t.ID}, {"text", text}})
}

// Pump: olayları yayınlar; tam cevabı ve ilk kelime zamanını döndürür.
func (t *Turn) Pump(started time.Time, firstWait time.Duration) (string, *time.Time, error) {
	var first *time.Time
	deadline := started.Add(firstWait)
	for {
		wait := time.Until(deadline)
		if wait < 50*time.Millisecond {
			wait = 50 * time.Millisecond
		}
		e, ok := t.get(wait)
		if !ok {
			t.Cancel()
			if first == nil {
				return "", nil, &Fail{Msg: "Yanıt bekleme süresi doldu. Tekrar dene.", Timeout: true}
			}
			return "", first, newFail("Yanıt bekleme süresi doldu. Tekrar dene.")
		}
		switch e.kind {
		case "delta":
			if first == nil {
				now := time.Now()
				first = &now
				deadline = started.Add(TurnTimeout)
			}
			t.text = append(t.text, e.value)
			if t.Gate {
				head := protocol.LStrip(strings.Join(t.text, ""))
				if strings.HasPrefix(head, "[[") || strings.HasPrefix("[[", head) {
					continue // bağlantı isteği olabilir: bekle
				}
				t.Gate = false
				t.emitDelta(strings.Join(t.text, ""))
				continue
			}
			t.emitDelta(e.value)
		case "status":
			protocol.Emit(Obj{{"type", "status"}, {"id", t.ID}, {"text", e.value}})
			if first == nil { // arama sürüyor: takıldı sanıp soruyu yeniden gönderme
				if later := time.Now().Add(FirstTokenTimeout); later.After(deadline) {
					deadline = later
				}
			}
		case "error":
			return "", first, newFail(e.value)
		default:
			full := protocol.Strip(strings.Join(t.text, ""))
			final := protocol.Strip(e.value)
			if t.Gate {
				if final != "" {
					full = final
				}
				if full != "" && !Directive.MatchString(full) {
					t.emitDelta(full)
				}
				if full == "" {
					return "", first, newFail("Sağlayıcı boş yanıt verdi. Tekrar dene.")
				}
				return full, first, nil
			}
			if final != "" && final != full {
				if strings.HasPrefix(final, full) {
					if rest := final[len(full):]; rest != "" {
						t.emitDelta(rest)
					}
				}
				full = final
			}
			if full == "" {
				return "", first, newFail("Sağlayıcı boş yanıt verdi. Tekrar dene.")
			}
			return full, first, nil
		}
	}
}
