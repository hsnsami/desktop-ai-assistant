// Package provider: sağlayıcı köprüsü. Resmî CLI'lar kalıcı modda sıcak tutulur:
// Codex app-server (JSON-RPC), Claude Code stream-json, Antigravity ACP (JSON-RPC 2.0).
package provider

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
)

func isSpace(r rune) bool { return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f) }

// Yapılandırma: Init ile bir kez doldurulur.
var (
	Rule       string   // cevap kuralı (shared/yanit-kurali*.txt)
	Home       string   // kullanıcı klasörü
	Cache      string   // katalog ve silinecek-listesi klasörü (AIA_SOR_CACHE)
	Env        []string // alt süreçlere giden ortam (yalnızca izin verilen anahtarlar + PATH)
	SearchPath string   // araç arama yolu
	AppBinary  string   // PDF metni için uygulama ("AIaSor --pdf-text dosya")
	ExeDir     string
)

// envWith: Env'e ek anahtarlar.
func envWith(extra ...string) []string {
	return append(append([]string{}, Env...), extra...)
}

// ruleCandidates: helper.py ile aynı sıra; ayrıca uygulama paketi (Contents/Resources).
func ruleCandidates(dir string) []string {
	var out []string
	for _, name := range []string{"yanit-kurali-mac.txt", "yanit-kurali.txt"} {
		out = append(out,
			filepath.Join(dir, name),
			filepath.Join(dir, "..", "Resources", name),
			filepath.Join(dir, "..", "..", "shared", name))
	}
	// helper.py sırası: önce Mac kuralı (yanında, sonra shared), sonra ortak kural.
	return out
}

// Init: yürütülebilir dosyanın yerine göre kuralı ve yolları belirler.
func Init() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	ExeDir = filepath.Dir(exe)
	var ruleFile string
	for _, candidate := range ruleCandidates(ExeDir) {
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			ruleFile = candidate
			break
		}
	}
	if ruleFile == "" {
		return errors.New("cevap kuralı dosyası bulunamadı (yanit-kurali-mac.txt)")
	}
	data, err := os.ReadFile(ruleFile)
	if err != nil {
		return err
	}
	Rule = strings.TrimFunc(string(data), isSpace)
	Home, _ = os.UserHomeDir()
	if home := os.Getenv("HOME"); home != "" {
		Home = home
	}
	Cache = os.Getenv("AIA_SOR_CACHE")
	if Cache == "" {
		Cache = defaultCache(Home)
	}
	SearchPath = defaultPath(Home)
	Env = nil
	for _, key := range envKeys {
		if value, ok := os.LookupEnv(key); ok {
			Env = append(Env, key+"="+value)
		}
	}
	Env = append(Env, "PATH="+SearchPath)
	AppBinary = filepath.Join(ExeDir, "..", "MacOS", "AIaSor")
	return nil
}

// Which: shutil.which(name, path=SearchPath).
func Which(name string) string {
	for _, dir := range filepath.SplitList(SearchPath) {
		for _, candidate := range executableNames(filepath.Join(dir, name)) {
			if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() && executable(info) {
				return candidate
			}
		}
	}
	return ""
}

// firstTool: listedeki ilk çalıştırılabilir dosya.
func firstTool(paths []string) string {
	for _, path := range paths {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && executable(info) {
			return path
		}
	}
	return ""
}

// versionLess: "2.1.9" < "2.1.10" (sayısal karşılaştırma; sayı olmayan parça 0 sayılır).
func versionLess(a, b string) bool {
	left, right := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(left) || i < len(right); i++ {
		var x, y int
		if i < len(left) {
			x, _ = strconv.Atoi(left[i])
		}
		if i < len(right) {
			y, _ = strconv.Atoi(right[i])
		}
		if x != y {
			return x < y
		}
	}
	return false
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
