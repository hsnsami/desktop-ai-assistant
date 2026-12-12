# AI’a Sor

Seçtiğin metni, ekranın bir bölümünü ya da açık olan sayfayı veya PDF'i yapay zekâya sor. Cevap küçük bir panelde, Türkçe ve kısa gelir. Takip sorusu sorabilir, kapatıp kaldığın yere dönebilirsin.

- Mac'in menü çubuğunda çalışır.
- **Claude, ChatGPT ve Gemini** ile çalışır. Mevcut üyeliğini kullanır; API anahtarı ya da ek ücret yok.
- Konuşmalar kaydedilmez. Uygulamanın kendi sunucusu yok; içerik yalnızca senin seçtiğin yapay zekâya gider.

## Kurulum

### Yol 1 — tek satır (önerilen)

1. **Terminal**'i aç: ⌘ + Boşluk, "Terminal" yaz, Enter.
2. Aşağıdaki satırı kopyala, Terminal'e yapıştır, Enter'a bas:

```bash
/bin/bash -c "$(curl -fsSL https://github.com/hsnsami/menubar-ai-assistant/releases/latest/download/kur.sh)"
```

Uygulama kurulur ve açılır. Menü çubuğunda **AI’a Sor** yazısını görürsün.

Bu satır ne yapar? Son sürümün dosyasını GitHub'dan yalnızca HTTPS ile indirir, **SHA-256 özetini doğrular** (tutmazsa hiçbir şey kurmaz), uygulamayı Uygulamalar klasörüne koyar. Parola (`sudo`) istemez, veri göndermez. Betiğin tamamı: [`mac/scripts/kur.sh`](mac/scripts/kur.sh).

### Yol 2 — DMG ile

1. [Sürümler](https://github.com/hsnsami/menubar-ai-assistant/releases/latest) sayfasından `AIaSor-….dmg` dosyasını indir.
2. Aç ve **AI’a Sor**'u **Applications** (Uygulamalar) klasörüne sürükle.
3. Uygulamayı aç. macOS "açılamadı" der: **Tamam**'a bas.
4. **Sistem Ayarları › Gizlilik ve Güvenlik**'e git. Aşağıda "AI’a Sor engellendi" yazısının yanındaki **Yine de Aç**'a bas, parolanı gir.

Bu adım bir kez yapılır. Neden gerekiyor? Uygulama ücretsiz ve açık kaynak; Apple'ın ücretli geliştirici imzası yok. Kodun tamamı bu sayfada ve her sürüm GitHub'ın kendi makinesinde bu koddan derleniyor.

## İlk kullanım

1. **En az bir yapay zekâ aracını kur ve bir kez giriş yap** (Terminal'de):

   | Kullandığın | Kur | Giriş |
   |---|---|---|
   | Claude | [Claude Code](https://docs.claude.com/en/docs/claude-code/setup) | `claude auth login` |
   | ChatGPT | Mac için ChatGPT uygulaması (Codex içinde gelir) | `codex login` |
   | Gemini | Google Antigravity CLI | `agy acp --login` |

2. **İzinler** (macOS sorar, sen verirsin):
   - **Ekran Kaydı:** ekrandan alan sormak (⌃⌥S) ve pencere görüntüsü için.
   - **Otomasyon:** Safari, Chrome, Acrobat, Finder ya da Önizleme'deki sayfayı/PDF'i okumak için.
   - **Chrome kullanıyorsan:** Görünüm › Geliştirici › "Apple Events'ten JavaScript'e İzin Ver".

3. **Python 3:** Uygulama şimdilik Python kullanıyor. Kurulum yoksa Apple'ın ücretsiz geliştirici araçlarını önerir; açılan pencerede "Yükle"ye bas.

## Kullanım

| Kısayol | Ne yapar |
|---|---|
| **⌃⌥A** (Control + Option + A) | Az önce ⌘C ile kopyaladığını ya da öndeki sayfanın/PDF'in tamamını sorar. |
| **⌃⌥S** (Control + Option + S) | Ekrandan bir alan seçersin, onu sorar. |
| Panel açıkken ⌃⌥A / ⌃⌥S | Yeni sohbet açmaz; sayfayı ya da görüntüyü açık sohbete ekler. |

Ayrıntılı kullanım: [`mac/README.md`](mac/README.md).

## Gizlilik ve güvenlik

- Konuşmalar diske kaydedilmez. Ölçüm kaydına içerik değil, yalnızca süreler yazılır.
- Yapay zekâ bu Mac'te **dosya okuyamaz, komut çalıştıramaz, yerel ağa erişemez**. Yalnızca sağlayıcının kendi sunucusunda web araması yapabilir. Bunu otomatik testler denetler.
- Sayfadaki bağlantılar ve görseller açılırken modem, yazıcı ya da bu Mac'teki servisler gibi **yerel ağ adresleri engellenir**.
- Paylaşılan içerik ve web sayfaları modele "yalnızca incelenecek veri" olarak verilir.
- Bir güvenlik açığı bulursan: [SECURITY.md](SECURITY.md).

### İndirdiğin dosyayı doğrulamak (isteğe bağlı)

Her sürümde `SHA256SUMS.txt` ve GitHub'ın derleme kaynağı kanıtı (build provenance) bulunur:

```bash
shasum -a 256 AIaSor-*.zip
```

```bash
gh attestation verify AIaSor-*.zip --repo hsnsami/menubar-ai-assistant
```

## Geliştirenler için

| Yol | İçerik |
|---|---|
| `mac/src/` | Uygulama (Swift) ve sağlayıcı köprüsü (`helper.py`) |
| `mac/scripts/` | Derleme, paketleme ve kurulum betikleri |
| `mac/tests/` | Ağsız testler (sahte sağlayıcılar) ve hız ölçümü |
| `shared/` | Cevap kuralları |
| `docs/` | Mimari |

- Derle: `zsh mac/scripts/build.command` → `mac/dist/AI’a Sor.app`
- Güvenlik testleri: `python3 mac/tests/test_guvenlik.py`
- Sürüm: `v1.0` gibi bir etiket gönderilince GitHub Actions derler ve taslak sürüm açar (`.github/workflows/surum.yml`).

## Lisans

[MIT](LICENSE).
