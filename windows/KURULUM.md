# AI’a Sor’u Windows’a kurmak

Windows 10 (1809 ve sonrası) ya da Windows 11, 64 bit. Yönetici izni gerekmez.

## 1. Kurulum dosyasını aç

`AI-a-Sor-…-Windows-Kurulum.exe` dosyasına çift tıkla.

Uygulama henüz imzalı olmadığı için Windows bir kez uyarır:

1. Mavi **“Windows bilgisayarınızı korudu”** penceresi çıkar.
2. **Ek bilgi**’ye tıkla.
3. Altta çıkan **Yine de çalıştır** düğmesine bas.

Bu uyarı yalnızca kurulumda bir kez çıkar. Tarayıcı indirirken de “sık indirilmiyor” diyebilir: indirilenlerde dosyanın yanındaki **⋯ › Koru** ile sakla.

## 2. Bir hesap bağla

Kurulum bitince AI’a Sor açılır. Hiç hesap hazır değilse **Ayarlar** kendiliğinden gelir.

- En az birini bağlaman yeter: **ChatGPT**, **Claude** ya da **Gemini**. Mevcut üyeliğin kullanılır; API anahtarı gerekmez.
- **Kur ve Bağlan**’a bas. Bir PowerShell penceresi açılır; resmî kurulum ve giriş orada kendiliğinden çalışır.
- Tarayıcı açılınca hesabınla gir. Pencerede “Bitti” yazınca Enter’a basıp kapat.
- Ayarlar’da durum birkaç saniye içinde **Hazır** olur.
- Takılırsan Ayarlar’daki **Nasıl bağlanır?** düğmesi bu adımları gösterir.
- Ek bir program (Git, Node, Python) kurman gerekmez; resmî kurulumlar kendi dosyalarını getirir.

**Başka bir hesaba geçmek** (yeni üyelik, başka e-posta): hesabın yanındaki **Hesabı değiştir**’e bas. Önce şimdiki hesaptan çıkılır, sonra tarayıcıda yeni hesabınla girersin.

## 3. Sor

| Kısayol | Ne yapar |
|---|---|
| **Ctrl+Alt+A** | Son 10 dakikada kopyaladığın metni ya da görseli sorar. Kopyalamadıysan öndeki pencerenin görüntüsünü sorar. |
| **Ctrl+Alt+S** | Ekranda bir alan seçtirir, onu sorar. Esc ile vazgeçilir. |

Panelde sorunu yaz, **Enter**’a bas. Boş bırakırsan “Bu ne anlama geliyor?” diye sorulur. Takip soruları aynı sohbette devam eder; **Yeni** temiz sohbet açar, **Esc** paneli gizler.

Tepsideki büyüteç simgesine tıklayınca da panel açılır; sağ tıkla Ayarlar ve Çık.

## Sık sorulanlar

- **Kısayol çalışmıyor:** başka bir uygulama aynı tuşları kullanıyor olabilir. AI’a Sor açılışta bunu bildirir; tepsi simgesinden sorabilirsin.
- **AltGr ile yazdığım bir harf çıkmıyor:** Windows'ta Ctrl+Alt ile AltGr aynı tuştur. Klavyende AltGr+A ya da AltGr+S bir harf yazıyorsa (ör. Lehçe ą, ś), AI’a Sor açıkken o harf yerine panel açılır.
- **Konuşmalar kaydediliyor mu?** Hayır. Bilgisayarda yalnızca model listesi, seçimlerin ve sayısal süre ölçümleri (`%LOCALAPPDATA%\aia-sor`) kalır.
- **Kaldırmak:** Ayarlar › Uygulamalar › AI’a Sor › Kaldır.
