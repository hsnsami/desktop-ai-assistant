package provider

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"aiasor/core/protocol"
)

// Effort: düşünme düzeyi seçeneği.
type Effort struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Model: katalogdaki bir model (helper.py model_info ile aynı alanlar).
type Model struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Description   string   `json:"description"`
	Efforts       []Effort `json:"efforts"`
	DefaultEffort string   `json:"defaultEffort"`
	Image         bool     `json:"image"`
	FastEffort    string   `json:"fastEffort"`
	FastTier      *string  `json:"fastTier,omitempty"` // yalnızca Codex
}

// Catalog: catalog-<sağlayıcı>.json dosyası.
type Catalog struct {
	Provider  string         `json:"provider"`
	FetchedAt float64        `json:"fetchedAt"`
	Models    []Model        `json:"models"`
	FastModel string         `json:"fastModel"`
	Notes     map[string]any `json:"notes"`
}

// Hızlı sınıfı belirten ad parçaları. "hydrogen": Antigravity katalogunda açıklama yok;
// Gemini 4 Hydrogen kullanıcı tarafından hızlı/hafif sınıf olarak belirtildi.
var fastNames = []string{"mini", "nano", "flash", "lite", "haiku", "fast", "instant", "turbo", "hydrogen"}

var fastWords = map[string]int{"fastest": 3, "fast": 2, "quick": 2, "speed": 1, "affordable": 1, "cheap": 1,
	"efficient": 1, "lightweight": 1, "easier": 1, "simple": 1, "simpler": 1, "routine": 1}

var slowWords = []string{"legacy", "previous generation", "deprecated", "most capable", "hardest", "complex"}

var lowEfforts = []string{"none", "minimal", "low"}

var (
	fastNameRes = func() []*regexp.Regexp {
		out := make([]*regexp.Regexp, len(fastNames))
		for i, token := range fastNames {
			out[i] = regexp.MustCompile(`(^|[^a-z])` + token + `([^a-z]|$)`)
		}
		return out
	}()
	wordRe = regexp.MustCompile(`[a-z]+`)
)

func fastScore(m Model) int {
	name := strings.ToLower(m.ID + " " + m.Name)
	words := wordRe.FindAllString(strings.ToLower(m.Description), -1)
	score := 0
	for _, re := range fastNameRes {
		if re.MatchString(name) {
			score += 4
		}
	}
	seen := map[string]bool{}
	for _, word := range words {
		if !seen[word] {
			seen[word] = true
			score += fastWords[word]
		}
	}
	text := strings.Join(words, " ")
	for _, word := range slowWords {
		if strings.Contains(text, word) {
			score -= 3
		}
	}
	return score
}

// PickFast: katalogdan kuralla en hızlı model; ad koda yazılmaz.
func PickFast(models []Model, needImage bool) *Model {
	var pool []Model
	for _, m := range models {
		if m.Image || !needImage {
			pool = append(pool, m)
		}
	}
	if len(pool) == 0 {
		pool = models
	}
	if len(pool) == 0 {
		return nil
	}
	best := 0
	for i := 1; i < len(pool); i++ {
		if fastScore(pool[i]) > fastScore(pool[best]) {
			best = i
		}
	}
	chosen := pool[best]
	return &chosen
}

// LowestEffort: en düşük düşünme düzeyi.
func LowestEffort(efforts []Effort) string {
	for _, wanted := range lowEfforts {
		for _, effort := range efforts {
			if strings.ToLower(effort.ID) == wanted || strings.ToLower(effort.Name) == wanted {
				return effort.ID
			}
		}
	}
	if len(efforts) > 0 {
		return efforts[0].ID
	}
	return ""
}

// effortsFrom: dize ya da {"id","name"} listesi.
func effortsFrom(values []any) []Effort {
	out := []Effort{}
	for _, value := range values {
		switch v := value.(type) {
		case string:
			out = append(out, Effort{v, v})
		case map[string]any:
			out = append(out, Effort{protocol.GetS(v, "id"), protocol.GetS(v, "name")})
		}
	}
	return out
}

func modelInfo(id, name string, efforts []Effort, def string, image bool, description string) Model {
	if efforts == nil {
		efforts = []Effort{}
	}
	return Model{ID: id, Name: name, Description: description, Efforts: efforts, DefaultEffort: def,
		Image: image, FastEffort: LowestEffort(efforts)}
}

func catalogPath(provider string) string { return filepath.Join(Cache, "catalog-"+provider+".json") }

// writeFileAtomic: geçici dosyaya yazıp yerine taşır.
func writeFileAtomic(target, temporary string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(temporary, data, 0o666); err != nil {
		return err
	}
	return os.Rename(temporary, target)
}

// WriteCatalog: catalog-<sağlayıcı>.json (Swift de okur).
func WriteCatalog(provider string, models []Model, notes map[string]any) Catalog {
	fast := PickFast(models, false)
	if notes == nil {
		notes = map[string]any{}
	}
	data := Catalog{Provider: provider, FetchedAt: float64(time.Now().UnixNano()) / 1e9, Models: models, Notes: notes}
	if fast != nil {
		data.FastModel = fast.ID
	}
	if err := os.MkdirAll(Cache, 0o700); err == nil {
		if encoded, err := protocol.Marshal(data); err == nil {
			target := catalogPath(provider)
			_ = writeFileAtomic(target, strings.TrimSuffix(target, ".json")+".tmp", encoded)
		}
	}
	return data
}

// ReadCatalog: önbellekteki katalog; yoksa nil.
func ReadCatalog(provider string) *Catalog {
	data, err := os.ReadFile(catalogPath(provider))
	if err != nil {
		return nil
	}
	var catalog Catalog
	if json.Unmarshal(data, &catalog) != nil {
		return nil
	}
	return &catalog
}
