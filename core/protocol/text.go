package protocol

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"unicode"
)

// Python'daki str yöntemlerinin karşılıkları (uzunluklar kod noktası olarak sayılır).

// IsSpace: Python str.isspace() ile aynı karakterler.
func IsSpace(r rune) bool {
	return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f)
}

// Strip / LStrip: Python strip() / lstrip().
func Strip(s string) string  { return strings.TrimFunc(s, IsSpace) }
func LStrip(s string) string { return strings.TrimLeftFunc(s, IsSpace) }

// JoinFields: " ".join(s.split()).
func JoinFields(s string) string { return strings.Join(strings.FieldsFunc(s, IsSpace), " ") }

// Truncate: s[:n] (kod noktası).
func Truncate(s string, n int) string {
	count := 0
	for index := range s {
		if count == n {
			return s[:index]
		}
		count++
	}
	return s
}

// RuneLen: len(s) (kod noktası).
func RuneLen(s string) int { return len([]rune(s)) }

// Truthy: Python doğruluk değeri (JSON değerleri için).
func Truthy(v any) bool {
	switch value := v.(type) {
	case nil:
		return false
	case bool:
		return value
	case string:
		return value != ""
	case json.Number:
		f, err := value.Float64()
		return err != nil || f != 0
	case float64:
		return value != 0
	case int:
		return value != 0
	case []any:
		return len(value) > 0
	case map[string]any:
		return len(value) > 0
	}
	return true
}

// PyStr: str(v) (JSON değerleri için yaklaşık).
func PyStr(v any) string {
	switch value := v.(type) {
	case nil:
		return "None"
	case bool:
		if value {
			return "True"
		}
		return "False"
	case string:
		return value
	case json.Number:
		return value.String()
	case float64:
		return strconv.FormatFloat(value, 'g', -1, 64)
	}
	return MustMarshal(v)
}

// M: JSON nesnesi.
type M = map[string]any

// GetM: m.get(k) or {} (nesne değilse boş).
func GetM(m M, key string) M {
	if m == nil {
		return M{}
	}
	if value, ok := m[key].(map[string]any); ok {
		return value
	}
	return M{}
}

// GetS: yalnızca dize ise değeri.
func GetS(m M, key string) string {
	if m == nil {
		return ""
	}
	value, _ := m[key].(string)
	return value
}

// GetL: yalnızca liste ise değeri.
func GetL(m M, key string) []any {
	if m == nil {
		return nil
	}
	value, _ := m[key].([]any)
	return value
}

// Decode: JSON satırını sayıları koruyarak çözer.
func Decode(data []byte) (M, bool) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, false
	}
	if decoder.More() {
		return nil, false
	}
	m, ok := value.(map[string]any)
	return m, ok
}
