<img src="shared/simge/aiasor-1024.png" width="96" alt="">

# AI’a Sor

Seçtiğin metni, ekranın bir bölümünü ya da açık olan sayfayı veya PDF'i yapay zekâya sor. Cevap küçük bir panelde, Türkçe ve kısa gelir. Takip sorusu sorabilir, kapatıp kaldığın yere dönebilirsin.

- **Mac** (macOS 14 Sonoma ve sonrası, Apple Silicon ve Intel) menü çubuğunda, **Windows** (10 ve 11, 64 bit) görev çubuğunun bildirim alanında çalışır.
- **Claude, ChatGPT ve Gemini** ile çalışır. Mevcut üyeliğini kullanır; API anahtarı ya da ek ücret yok.
- Konuşmalar kaydedilmez. Uygulamanın kendi sunucusu yok; içerik yalnızca senin seçtiğin yapay zekâya gider.

## Hangi dosyayı indireyim?

| Bilgisayarın | İndir | Ne yaparsın |
|---|---|---|
|  Mac | `AIaSor-….dmg` ya da aşağıdaki tek satır | Uygulamalar klasörüne sürükle |
| ⊞ Windows | `AI-a-Sor-…-Windows-Kurulum.exe` | Çift tıkla, **İleri › Kur** |

İki dosya da [Sürümler](https://github.com/hsnsami/desktop-ai-assistant/releases/latest) sayfasında. Başka hiçbir şey kurman gerekmez: Python, Node, Git ya da Homebrew istemez. Yapay zekâ araçları da gerektiğinde uygulamanın içinden tek tıkla kurulur.

## Mac'e kurulum

### Yol 1 — tek satır (önerilen)

1. **Terminal**'i aç: ⌘ + Boşluk, "Terminal" yaz, Enter.
2. Aşağıdaki satırı kopyala, Terminal'e yapıştır, Enter'a bas:

```bash
/bin/bash -c "$(curl -fsSL https://github.com/hsnsami/desktop-ai-assistant/releases/latest/download/kur.sh)"
```

Uygulama kurulur ve açılır. Menü çubuğunda büyüteç simgesi görünür.

Bu satır ne yapar? Son sürümün dosyasını GitHub'dan yalnızca HTTPS ile indirir, **SHA-256 özetini doğrular** (tutmazsa hiçbir şey kurmaz), uygulamayı Uygulamalar klasörüne koyar. Parola (`sudo`) istemez, veri göndermez. Betiğin tamamı: [`mac/scripts/kur.sh`](mac/scripts/kur.sh).

### Yol 2 — DMG ile

1. [Sürümler](https://github.com/hsnsami/desktop-ai-assistant/releases/latest) sayfasından `AIaSor-….dmg` dosyasını indir.
2. Aç ve **AI’a Sor**'u **Applications** (Uygulamalar) klasörüne sürükle.
3. Uygulamayı aç. macOS "doğrulanamadı" der: **Bitti** (ya da Tamam) de.
4. **Sistem Ayarları › Gizlilik ve Güvenlik**'e git. Aşağıda "AI’a Sor engellendi" yazısının yanındaki **Yine de Aç**'a bas, parolanı gir. (macOS 14'te kısa yol: uygulamaya sağ tık › **Aç**.)

Tek satırlık kurulumda (Yol 1) bu uyarı hiç çıkmaz.

Bu adım bir kez yapılır. Neden gerekiyor? Uygulama ücretsiz ve açık kaynak; Apple'ın ücretli geliştirici imzası yok. Kodun tamamı bu sayfada ve her sürüm GitHub'ın kendi makinesinde bu koddan derleniyor.

## Windows'a kurulum

1. [Sürümler](https://github.com/hsnsami/desktop-ai-assistant/releases/latest) sayfasından `AI-a-Sor-…-Windows-Kurulum.exe` dosyasını indir ve çift tıkla.
2. Mavi bir **"Windows bilgisayarınızı korudu"** penceresi çıkarsa: **Ek bilgi**'ye, sonra altta beliren **Yine de çalıştır**'a bas.
3. Kurulumda **İleri › Kur › Son**. Yönetici parolası istemez; yalnızca senin kullanıcına kurulur.
4. AI’a Sor açılır, görev çubuğunun sağındaki simgeler arasında büyüteç belirir (görünmüyorsa **^** okuna bas). İlk açılışta **Ayarlar** kendiliğinden gelir.

Mavi uyarı neden çıkıyor? Uygulama ücretsiz ve imzasız; Windows yeni ve az indirilen her programda bu uyarıyı gösterir. Kodun tamamı bu sayfada, kurulum dosyası GitHub'ın kendi makinesinde bu koddan derleniyor. Ayrıntı ve kaldırma: [`windows/KURULUM.md`](windows/KURULUM.md).

## İlk kullanım: hesap bağlama

Uygulama ilk açılışta **Ayarlar** penceresini kendiliğinden açar (sonra büyüteç simgesi › Ayarlar, ya da paneldeki ⚙︎). Ayarlar'da **Nasıl bağlanır?** düğmesi bu adımları uygulamanın içinde de gösterir.

<img src="docs/gorsel/ayarlar-mac.png" width="380" alt="Ayarlar penceresi: hesaplar, Bağlan ve Hesabı değiştir düğmeleri">

1. **Bir hesap bağla.** En az biri yeter; mevcut üyeliğin kullanılır.

   | Kullandığın | Ne gerekir | Ayarlar'da |
   |---|---|---|
   | Claude | Claude Code ya da Mac için Claude uygulaması | **Kur ve Bağlan** (Claude Code'u resmî betikle kurar) ya da **Bağlan** |
   | ChatGPT | Mac için ChatGPT uygulaması (Codex içinde gelir) | **İndir…**, kurunca **Bağlan** |
   | Gemini | Google Antigravity CLI | **Kur ve Bağlan** |

   Düğmeye basınca bir pencere açılır (Mac'te Terminal, Windows'ta PowerShell). Resmî kurulum ve giriş komutu orada kendiliğinden çalışır; **hiçbir şey yazman gerekmez**, yalnızca açılan tarayıcıda hesabınla girersin. Birkaç saniye içinde durum "Hazır" olur.

   Windows'ta ChatGPT de **Kur ve Bağlan** ile kurulur; ayrı uygulama gerekmez.

   **Başka bir hesaba geçmek** (yeni üyelik, başka e-posta): bağlı hesabın yanındaki **Hesabı değiştir**'e bas. Önce şimdiki hesaptan çıkılır, sonra tarayıcıda yeni hesabınla girersin.

2. **İzinler (yalnızca Mac; hepsi isteğe bağlı, macOS sorar, sen verirsin).** Windows ek izin istemez.

   | İzin | Ne için | Gerekli mi |
   |---|---|---|
   | Ekran Kaydı | ⌃⌥S ile ekrandan alan sormak; pencere başlığından açık PDF'i bulmak | Yalnızca bu özellikler için |
   | Otomasyon | Safari, Chrome, Acrobat, Finder ya da Önizleme'deki sayfayı/PDF'i okumak (her uygulama için bir kez sorulur) | Yalnızca sayfa/PDF okumak için |
   | Dosyalar ve Klasörler | İndirilenler ya da Belgeler'deki bir PDF'i okumak | Yalnızca o anda |
   | Giriş Öğeleri | Bilgisayar açılınca başlatmak (Ayarlar'da sen açarsan) | Hayır |

   Kopyaladığını **⌃⌥A** ile sormak hiçbir izin istemez. AI’a Sor **mikrofon, kamera, Erişilebilirlik, Giriş İzleme, kişiler, konum ya da bildirim izni istemez.**

   macOS ekran iznini "Ekran ve Sistem Sesi Kaydı" diye adlandırır ve uyarısında sesten de söz eder. Bu macOS'un tek ve ortak izin adıdır: AI’a Sor ses kaydetmez, yalnızca seçtiğin alanın görüntüsünü alır.

3. **Chrome kullanıyorsan** (isteğe bağlı): Görünüm › Geliştirici › "Apple Events'ten JavaScript'e İzin Ver". Açmazsan sayfanın yalnızca görünen kısmı sorulur.

## Kullanım

| Mac | Windows | Ne yapar |
|---|---|---|
| **⌃⌥A** (Control + Option + A) | **Ctrl + Alt + A** | Az önce kopyaladığını ya da öndeki sayfayı/pencereyi sorar. |
| **⌃⌥S** (Control + Option + S) | **Ctrl + Alt + S** | Ekrandan bir alan seçersin, onu sorar. |
| Panel açıkken ⌃⌥A / ⌃⌥S | Yeni sohbet açmaz; sayfayı ya da görüntüyü açık sohbete ekler. |

Ayrıntılı kullanım: [`mac/README.md`](mac/README.md), [`windows/README.md`](windows/README.md).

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
gh attestation verify AIaSor-*.zip --repo hsnsami/desktop-ai-assistant
```

## Geliştirenler için

| Yol | İçerik |
|---|---|
| `mac/src/` | Uygulama (Swift), simgeler; `helper.py` eski köprü (yalnızca testler) |
| `core/` | Sağlayıcı köprüsü (Go, dış bağımlılık yok): `Contents/MacOS/aiasor-core`, Windows'ta `aiasor-core.exe` |
| `windows/` | Windows uygulaması (Go + Win32, web görünümü yok) ve Inno Setup kurulumu |
| `mac/scripts/` | Derleme, paketleme ve kurulum betikleri |
| `mac/tests/` | Ağsız testler (sahte sağlayıcılar) ve hız ölçümü |
| `shared/` | Cevap kuralları, logo ve simgeler (`shared/simge/`) |
| `docs/` | Mimari |

- Gerekenler: Xcode Komut Satırı Araçları (`xcode-select --install`) ve Go 1.27.
- Derle: `zsh mac/scripts/build.command` → `mac/dist/AI’a Sor.app`
- Simgeleri logodan yeniden üret: `zsh mac/scripts/simgeler.command`
- Güvenlik testleri: `python3 mac/tests/test_guvenlik.py`
- Sürüm: `v1.0` gibi bir etiket gönderilince GitHub Actions derler ve taslak sürüm açar (`.github/workflows/surum.yml`).

## Lisans

[MIT](LICENSE).
