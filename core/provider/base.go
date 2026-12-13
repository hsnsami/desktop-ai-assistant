package provider

import (
	"errors"
	"os"
	"sync"
	"time"

	"aiasor/core/protocol"
)

const (
	IdleStopOther = 2 * 60.0  // seçili olmayan sağlayıcının boştaki süreci bu kadar sonra kapatılır (RAM)
	IdleRestart   = 10 * 60.0 // bu kadar boşta kalan sağlayıcı süreci yenilenir (uyku sonrası bağlantı bozulabiliyor)
)

// Session: bir konuşmanın sağlayıcı oturumu.
type Session struct {
	Gen     int
	Thread  string         // Codex
	Process *ClaudeProcess // Claude
	Gemini  *geminiSession // Antigravity
	First   bool           // Antigravity: kural ilk mesaja eklenir
}

// Provider: üç sağlayıcının ortak yüzü.
type Provider interface {
	B() *Base
	Restart()
	Ensure() error
	EnsureCatalog() error
	Catalog() ([]Model, error)
	Warm(model, effort string) error
	Session(model, effort string) (*Session, error)
	Run(s *Session, t *Turn, text string, images []string, model, effort string) error
	Release(s *Session)
	Running() bool
	StopAll()
}

// Now: duvar saati (saniye); uyku süresi de sayılır.
func Now() float64 { return float64(time.Now().UnixNano()) / 1e9 }

// Base: ortak durum.
type Base struct {
	Key           string
	LoginHint     string
	PerTurnModel  bool
	Lock          sync.Mutex
	Workdir       string
	catalogModels []Model
	catalogLock   sync.Mutex
	Generation    int     // süreç her yenilendiğinde artar; eski oturumlar geçersiz olur
	Used          float64 // duvar saati
	Inflight      int
}

func newBase(key, hint string) Base {
	dir, err := os.MkdirTemp("", "aia-sor-"+key+"-")
	if err != nil {
		dir = os.TempDir()
	}
	return Base{Key: key, LoginHint: hint, Workdir: dir, Used: Now()}
}

func (b *Base) B() *Base { return b }

func (b *Base) models() []Model {
	b.catalogLock.Lock()
	defer b.catalogLock.Unlock()
	return b.catalogModels
}

func (b *Base) setModels(models []Model) {
	b.catalogLock.Lock()
	b.catalogModels = models
	b.catalogLock.Unlock()
}

func (b *Base) noteCatalog(models []Model, notes map[string]any) {
	if len(models) == 0 {
		return
	}
	b.setModels(models)
	data := WriteCatalog(b.Key, models, notes)
	protocol.Emit(Obj{{"type", "catalog"}, {"provider", b.Key}, {"models", models},
		{"fastModel", data.FastModel}, {"notes", data.Notes}})
}

// cachedModels: önbellekteki katalog; yoksa nil. Isınma ağdan katalog çekmez.
func (b *Base) cachedModels() []Model {
	if len(b.models()) == 0 {
		if catalog := ReadCatalog(b.Key); catalog != nil && len(catalog.Models) > 0 {
			b.setModels(catalog.Models)
		}
	}
	return b.models()
}

// Resolve: istenen model/düzey; yoksa katalogdan en hızlısı ve en düşük düzeyi.
func (b *Base) Resolve(model, effort string, needImage bool) (string, string, string) {
	models := b.models()
	if len(models) == 0 {
		if catalog := ReadCatalog(b.Key); catalog != nil {
			models = catalog.Models
		}
	}
	var chosen *Model
	for i := range models {
		if models[i].ID == model {
			chosen = &models[i]
			break
		}
	}
	if chosen == nil && len(models) > 0 {
		chosen = PickFast(models, needImage)
	}
	if chosen == nil {
		return model, effort, model
	}
	if effort != "" {
		found := false
		for _, e := range chosen.Efforts {
			if e.ID == effort {
				found = true
			}
		}
		if !found {
			effort = ""
		}
	}
	if effort == "" || model == "" || model != chosen.ID {
		effort = chosen.FastEffort
	}
	return chosen.ID, effort, chosen.Name
}

// Refresh: uzun süre boşta kalan (ör. uyku sonrası) ya da takılan süreci yeniler.
func Refresh(p Provider, force bool) {
	b := p.B()
	b.Lock.Lock()
	defer b.Lock.Unlock()
	if force || (b.Inflight == 0 && Now()-b.Used > IdleRestart) {
		p.Restart()
		b.Generation++
	}
	b.Used = Now()
}

// ensureCatalog: önbellekte yoksa katalog çekilir.
func ensureCatalog(p Provider) error {
	if len(p.B().cachedModels()) == 0 {
		_, err := p.Catalog()
		return err
	}
	return nil
}

var (
	errUnavailable = errors.New("Unavailable")
	errUnexpected  = errors.New("beklenmeyen yanıt")
)
