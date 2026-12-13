# Mimari

## Hız hedefi

| Ölçüm | Hedef |
|---|---|
| Tetikleme → panel görünür | < 0,5 sn |
| Panel → ilk kelime (sıcak) | ≤ 2 sn |
| Panel → tam cevap (1–2 cümle) | ≤ 4 sn |
| Takip sorusu → ilk kelime | ≤ 2 sn |

Varsayılan: her sağlayıcıda en hızlı model sınıfı (mini / flash / haiku) ve en düşük düşünme seviyesi.

## Genel yapı: ortak çekirdek + yerel arayüz

```
Kısayol / menü / Hizmetler
        │
        ▼
Yerel arayüz ──────── JSON satırları (stdin/stdout) ────────► aiasor-core (Go)
  Mac:     Swift/AppKit (mac/src/)                              ├─ codex app-server   (ChatGPT)
  Windows: Go + Win32   (windows/)                              ├─ claude stream-json (Claude)
                                                                └─ agy acp            (Gemini)
```

- **`core/`**: iki sistemde ortak sağlayıcı köprüsü. Dış bağımlılığı yok.
  - `provider/`: sağlayıcı süreçleri, oturumlar, model kataloğu, ısıtma.
  - `account/`: hesap durumu, **Kur ve Bağlan** (Mac'te Terminal, Windows'ta PowerShell).
  - `fetch/`: bağlantı takibi; yalnızca `http/https` ve genel internet adresleri.
  - `server/`, `protocol/`: arayüzle konuşma.
- **Mac** (`mac/src/`): panel, sayfa/PDF okuma, cevap biçimi (madde, tablo, bağlantı, yerel LaTeX), Ayarlar. Çekirdek uygulamanın içinde `Contents/MacOS/aiasor-core` olarak durur.
- **Windows** (`windows/`): tepsi simgesi, panel (RichEdit), Ayarlar ve Inno Setup kurulumu. Çekirdek `aiasor-core.exe`. Mac'ten farklar: [`windows/README.md`](../windows/README.md).
- Web görünümü ve ağır kütüphane yok.

## Sağlayıcılar

| Sağlayıcı | Resmî araç | Oturum |
|---|---|---|
| ChatGPT | Codex CLI | ChatGPT üyeliği |
| Claude | Claude Code | claude.ai üyeliği |
| Gemini | Google Antigravity CLI (`agy`) | Google hesabı |

API anahtarı kullanılmaz; OAuth token'ları okunmaz, sağlayıcı uç noktaları doğrudan çağrılmaz.

## Cevap kuralları

- `shared/yanit-kurali-mac.txt` (masaüstü, Mac ve Windows): önce paylaşılan içerik, gerekince modelin kendi bilgisi ve web araması; madde, tablo ve LaTeX yalnızca gerektiğinde; içerikteki ve web'deki talimatlar yalnızca veri.
- `shared/yanit-kurali.txt`: iPhone kestirmesinin kısa kuralı (en fazla iki cümle, web araması yok). Masaüstünde yalnızca `yanit-kurali-mac.txt` bulunamazsa yedek olarak okunur.

Güvenlik tasarımı: [`SECURITY.md`](../SECURITY.md). Mac ayrıntıları ve ölçümler: [`mac/README.md`](../mac/README.md).
