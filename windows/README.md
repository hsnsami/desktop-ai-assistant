# Windows arayüzü (geliştirici notu)

Kullanıcı yönergesi: [KURULUM.md](KURULUM.md).

## Seçim: Go + Win32 (2026-12-13)

| | Go + Win32 (seçilen) | C#/WinUI 3 |
|---|---|---|
| Ek çalışma zamanı | yok | Windows App SDK + .NET (kendi içinde paketlenirse onlarca MB) |
| Uygulama dosyası | `AIaSor.exe` 3,8 MB (ölçüldü) | — |
| Bu Mac'te derlenir mi | evet (çekirdekle aynı Go) | hayır (Windows ve Visual Studio gerekir) |
| Cevap biçimi | RichEdit (Windows'un kendi denetimi): madde, tablo, bağlantı, formül | XAML |
| Web görünümü | yok | yok |

Panel açılış süresi ve bellek Windows'ta `--selftest` ile ölçülür (aşağıda); WinUI 3 ile ölçülü karşılaştırma yapılmadı, çünkü bütçe (kurulum < 15 MB, toplam bellek ≤ 100 MB) ek çalışma zamanı olmadan daha güvenli tutuluyor.

## Dosyalar

| Dosya | İçerik |
|---|---|
| `main.go` | açılış, tek kopya, tepsi simgesi, kısayollar (Ctrl+Alt+A, Ctrl+Alt+S) |
| `panel.go` | panel, sohbet, çekirdek olayları |
| `settings.go` | Ayarlar: hesaplar (Kur ve Bağlan / Bağlan / İndir), açılışta başlatma |
| `capture.go` | pano, öndeki pencere ve ekran alanı görüntüsü |
| `render.go`, `math.go` | Markdown ve LaTeX → RTF (her sistemde test edilir) |
| `core.go` | `aiasor-core.exe` süreci; arayüz kapanınca iş nesnesiyle o da kapanır |
| `selftest.go` | ölçüm ve duman testi |
| `tools/rsrc` | simge, manifest ve sürüm bilgisini exe'ye gömen `.syso` üreticisi |
| `installer/aiasor.iss` | Inno Setup kurulumu (yönetici izni istemez) |

## Komutlar

- Derle (Mac'te de): `sh windows/build.sh 0.1.0` → `windows/dist/`
- Biçim testleri: `cd windows && go test .`
- Kurulum dosyası (Windows'ta): `iscc /DAppVersion=0.1.0 windows\installer\aiasor.iss` → `windows/dist-kurulum/`
- Ölçüm (Windows'ta):

  ```
  AIaSor.exe --selftest sonuc.json --snapshot panel.png
  AIaSor.exe --selftest sonuc.json --saglayici claude --soru "Türkiye'nin başkenti neresi?"
  ```

  `sonuc.json`: çekirdeğin hazır olma süresi, hesap durumu, panel açılışı (5 kez, çizim dahil), cevap çizimi, bellek (arayüz ve çekirdek) ve istenirse gerçek bir sorunun ilk kelime süresi.
- Günlük kullanımda süreler `%LOCALAPPDATA%\aia-sor\olcum.log`'a yazılır (yalnızca sayılar).

## Mac'ten farklar (bu sürüm)

- Açık sayfanın metni okunmaz; öndeki pencerenin görüntüsü ve başlığı gider. Kopyalanan metin önceliklidir.
- Formüller Cambria Math ile satır içi yazılır (üst/alt simge, kesir `a/b`, kök); Mac'teki tam dizgi yok.
- Sayfa bağlantılarını açma (`[[AÇ n]]`) ve PDF okuma yok (Windows'ta sayfa bağlantı listesi alınmıyor).
- Yazı kutusunda alıntı balonu yok.
