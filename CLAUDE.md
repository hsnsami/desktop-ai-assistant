# AI’a Sor — çalışma talimatı

Seçili metni, ekranı, açık sayfayı ya da PDF'i yapay zekâya soran Mac menü çubuğu uygulaması. Mevcut üyelikler kullanılır; API anahtarı yok. Belgeler ve kullanıcıya görünen metinler Türkçe ve sade.

## Kırmızı çizgi: hız

- Yavaşlık kabul edilmez. Her özellikte süre ve bellek ölçülür.
- Hız iddiası ancak önce/sonra ölçümle yapılır. Kazanç getirmeyen değişiklik geri alınır.
- Hedef: panel < 0,5 sn, ilk kelime ≤ 2 sn, takip ≤ 2 sn.
- Ağır bileşen (web görünümü, büyük kütüphane) eklenmez. Önce sistemde olan yerel araçlar denenir.

## Yapı

| Yol | İçerik |
|---|---|
| `mac/src/Panel.swift` | Uygulama: panel, sayfa/PDF okuma, kısayollar, sohbet, güvenli indirme (`NetGuard`, `SafeFetch`) |
| `mac/src/Answer.swift` | Cevap biçimi (madde, tablo, bağlantı, LaTeX), yazı kutusu, alıntı |
| `mac/src/Math.swift` | Yerel LaTeX dizgisi |
| `mac/src/helper.py` | Sağlayıcı köprüsü: Codex app-server, Claude Code stream-json, Antigravity ACP |
| `shared/yanit-kurali-mac.txt` | Mac cevap kuralı |
| `mac/dist/` | Derleme çıktısı; elle düzenlenmez, depoya girmez |

## Komutlar

- **Derle:** `zsh mac/scripts/build.command` → `mac/dist/AI’a Sor.app` (`AIA_SOR_UNIVERSAL=1` ile Apple Silicon + Intel).
- **Güvenlik testleri (ağsız):** `python3 mac/tests/test_guvenlik.py`.
- **Sahte sağlayıcıyla test:** `AIA_SOR_AGY`, `AIA_SOR_CLAUDE`, `AIA_SOR_CODEX` değişkenleri `mac/tests/fake/` içindeki sahte araçları gösterir; `AIA_SOR_CACHE` geçici bir klasörü gösterir. Çağrılar `mac/tests/fake/calls.log`'a yazılır.
- **Hız ölçümü (gerçek istek):** `python3 mac/tests/bench_suite.py --providers gemini,claude,chatgpt --reps 3 --label <ad>`.
- **Panel görünümü denemesi:** `"mac/dist/AI’a Sor.app/Contents/MacOS/AIaSor" --panel --panel-demo [--panel-table]`.

## Güvenlik tasarımı (bozma)

- Sağlayıcılarda yalnızca **sunucu tarafı web araması** açık:
  - Codex: `web_search="live"`, onay politikası `never`, salt okunur sandbox, kabuk ve uygulamalar kapalı.
  - Claude: tek araç `WebSearch`.
  - Antigravity: `--sandbox`, izin istekleri iptal.
- Dosya, komut ve yerel ağ aracı açılmaz.
- Bağlantı takibi ve sayfa görseli/PDF indirmeleri yalnızca `http/https` ve genel internet adreslerini açar; denetim DNS'ten sonra, her yönlendirmede ve bağlanılan adreste yapılır.
- Paylaşılan içerik ve web sayfaları modele "yalnızca incelenecek veri" diye verilir.
- AppleScript'e dışarıdan metin gömülmez.
- Konuşmalar diske kaydedilmez. Ölçüm kaydına içerik değil, yalnızca sayılar yazılır.
- Bu kurallar `mac/tests/test_guvenlik.py` ile sabitlenir; değişiklikten sonra testler geçmeli.

## Sınırlar

- Kişisel bilgi (ad, e-posta, ev klasörü yolu), anahtar ya da token koda ve depoya girmez.
- macOS izin pencereleri kullanıcı yerine onaylanmaz.

## Cevap davranışı

- Önce paylaşılan kaynak. Orada yoksa ya da güncel bilgi gerekiyorsa model kendi bilgisini ve web'i kullanır; bunu ayrıca söylemez.
- Kısa, önce cevap. Madde, tablo ve LaTeX yalnızca gerektiğinde.
- Kural değişikliği gerçek isteklerle denenir: yasak cümleler modelde fazla geniş anlaşılabiliyor.
