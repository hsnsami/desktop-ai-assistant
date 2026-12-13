# AI’a Sor — Mac

Menü çubuğunda duran küçük bir uygulama. Seçili metni, panodakini, ekrandan seçtiğin bir alanı ya da açık olan sayfanın veya PDF'in tamamını yapay zekâya sorar. Cevap küçük bir panelde kelime kelime akar. Takip sorusu aynı oturumda gider; panel kapanınca konuşma da kapanır.

Yalnızca sağlayıcıların resmî araçları ve üyelik oturumların kullanılır. API anahtarı ya da ek ücret yok:

| Sağlayıcı | Resmî araç | Kalıcı mod |
|---|---|---|
| ChatGPT | Codex CLI (ChatGPT uygulamasının içinde gelir) | `codex app-server` (thread/turn API’si) |
| Claude | Claude Code (`claude`) | `claude -p --input-format stream-json` (çok turlu) |
| Gemini | Google Antigravity CLI (`agy`) | `agy acp` (ACP oturumu) |

## Kurulum

1. Python gerekmez: sağlayıcı köprüsü uygulamanın içindeki Go çekirdeğidir (`Contents/MacOS/aiasor-core`). Testler ve ölçüm betikleri için geliştiricide `python3` yeter.
2. Hesap bağlamak için Terminal gerekmez: uygulama ilk açılışta **Ayarlar**'ı açar. Claude ve Gemini için **Kur ve Bağlan** (araç yoksa resmî betikle kurar, sonra giriş), ChatGPT için **İndir…** (Mac için ChatGPT uygulaması; Codex içinde gelir), kurunca **Bağlan**. Giriş tarayıcıda, kendi hesabınla yapılır.
   - Elle yapmak istersen: `codex login`, `claude auth login`, `agy acp --login`. Antigravity ayarlarında “Use AI Credits” kapalı, araç izinleri otomatik olmamalı.
3. Derle: `mac/scripts/build.command` (çift tıkla ya da Terminal’de çalıştır). Çıktı: `mac/dist/AI’a Sor.app`.
4. Aç: `open "mac/dist/AI’a Sor.app"`. Menü çubuğunda büyüteç simgesi görünür.

## Kullanım ve kısayollar

| Yol | Ne yapar |
|---|---|
| **⌃⌥A** (Control + Option + A) | **Sor.** Son 10 dakikada başka bir uygulamada ⌘C ile bir şey kopyaladıysan onu sorar. Kopyalamadıysan öndeki tarayıcı sekmesinin ya da PDF'in **tamamını** okur (aşağıda). |
| **⌃⌥S** (Control + Option + S) | Ekrandan alan seç: fareyle bir alan seç, panel açılır, sorunu yaz. |
| **Panel açıkken ⌃⌥A / ⌃⌥S** | Yeni sohbet açmaz; kopyalananı, arkadaki sayfayı ya da ekran görüntüsünü **açık sohbete ekler** (aşağıda). |
| Menü çubuğu → **Panodakini sor** / **Açık sayfayı / PDF’i sor** | İkisinden birini zorla seçmek için. |
| Sağ tık → **Hizmetler → AI’a Sor** | Seçili metni sorar (kopyalamaya gerek yok). |
| Sağ tık → **Hizmetler → AI’a Sor – Görseli Sor** | Finder’da seçili görsel dosyasını açar. |
| Menü çubuğu → **Görsel dosyası seç…** | Bir görsel dosyası seçtirir. |
| Panelde **Esc** | Paneli ve konuşmayı kapatır. **Durdur** düğmesi akan cevabı keser. |

### Panel

macOS 26 görünümünde, yarı saydam (Liquid Glass; macOS 14–15’te bulanık malzeme) çerçevesiz bir pencere. Paneli boş bir yerinden tutup taşıyabilirsin.

- Soru kutusu yazdıkça 7 satıra kadar büyür, sonrası kaydırılır. **Enter** sorar, **⇧Enter** yeni satır açar.
- Kutunun altında 📷 (ekran görüntüsü ekle), 🔍 (arkadaki sayfayı ekle), **üç ayrı menü** (Sağlayıcı ▾ · Model ▾ · Düşünme ▾; her seçim anında uygulanır, sağlayıcı değişince model listesi yenilenir) ve gönder/durdur düğmesi var.
- Geliştirme: `open "mac/dist/AI’a Sor.app" --args --panel [--panel-long] [--panel-snapshot dosya.png]` paneli örnek metinle açar, istenirse görüntüsünü kaydeder.

Kısayollar Carbon `RegisterEventHotKey` ile kaydedilir. Erişilebilirlik izni gerekmez. Başka bir uygulama aynı tuşları kullanıyorsa menüde “(kısayol kullanılamıyor)” yazar. Ekrandan alan seçmek için bir kez **Ekran Kaydı** izni gerekir: Sistem Ayarları → Gizlilik ve Güvenlik → Ekran Kaydı.

### Açık sayfayı / PDF’i sor (⌃⌥A, kopyalamadan)

Uzun bir yazıyı, kaynakçayı ya da PDF'i okurken o pencerede hiçbir şey kopyalamadan **⌃⌥A**'ya bas. Panel hemen açılır, içerik arka planda okunur. Bu sırada sorunu yazıp Enter'a basabilirsin; soru, içerik hazır olunca gider. Kutuyu boş bırakırsan "Bu belgede neler var?" diye sorulur. Takip soruları aynı oturumda gider; belge yeniden gönderilmez.

| Uygulama | Nasıl okunur | Bir kez gereken |
|---|---|---|
| Safari | Sekmenin tüm metni (AppleScript `text of document`) | Otomasyon izni: ilk kullanımda “AI’a Sor, Safari’yi denetlemek istiyor” → **Tamam** |
| Chrome, Brave, Edge, Arc | Sekmenin tüm metni (`document.body.innerText`) | Otomasyon izni + tarayıcıda **Görünüm › Geliştirici › Apple Events’ten JavaScript’e İzin Ver** |
| Tarayıcıda açık PDF | Adres PDF ise (ya da sayfa metni boşsa) dosya indirilip PDFKit ile okunur | — |
| Finder (seçili dosyalar, Hızlı Bakış dahil) | Seçili dosyalar okunur: PDF, görsel, Word/RTF/HTML/metin (en fazla 10) | Otomasyon izni (Finder) |
| Adobe Acrobat / Reader | Belgenin dosya yolu alınır, PDFKit ile tüm PDF okunur | Otomasyon izni (Acrobat) |
| Önizleme, Word, Pages ve diğerleri | Betik yolu yoksa pencere başlığındaki dosya adı Spotlight'ta aranır, en son açılan dosya okunur | Ekran Kaydı izni (zaten var) |
| Hiçbiri olmazsa | Öndeki pencerenin görüntüsü (yalnızca görünen kısım) | Ekran Kaydı izni |

- **PDF'in kendisi gider** (en fazla 100 sayfa, 20 MB):
  - **Claude** PDF dosyasını doğrudan okur: metin, görseller, tablolar, düzen. Test PDF'inde yalnızca görselde yazan kodu okudu (1,7 sn).
  - **Gemini ve ChatGPT** dosya almıyor (Gemini'nin agy ACP'si PDF ekini modele iletmedi). Onlara metin ile birlikte PDF'in **görsel içeren ilk 4 sayfası** görüntü olarak gider (görsel yoksa şekil/tablo başlıklı sayfalar). Taranmış PDF'te ilk 6 sayfa gider. Sayı hız için düşük tutuldu: her görsel ilk cevabı geciktirir.
  - PDF dosyası kopyalanmaz; Claude'a diskteki yolu verilir. Metin sayfa sayfa paralel çıkarılır.
  - Köprüler (bağlantı açıklamaları ve metindeki adresler, kaynakça dahil) her sağlayıcıda numaralı bağlantı listesine eklenir.
- **Web sayfası:** metin, bağlantılar, **buton adları**, tarayıcı penceresinin **o an görünen kısmı** ve sayfadaki **büyük görseller** (infografik, şekil; en az 400×250 piksel, en fazla 4; 4 saniyede inmeyen beklenmez) gider. Panelde küçük önizlemeleri görünür. Görseller çerezsiz indirilir.
- Her okumada ölçüm kaydına yalnızca okuma yolu ve sayılar yazılır (`sayfa yol=acrobat+baslik karakter=… baglanti=… gorsel=…`). Bir şey okunamazsa sebep buradan görülür.

- İlk 150 bin karakter gönderilir; daha uzunsa panel bunu söyler.
- Panelde sayfa başlığı ve okunan karakter sayısı görünür.
- Giriş gerektiren bir sitedeki PDF indirilemeyebilir; o zaman yalnızca görünen kısım sorulur.
- Otomasyon izni sonradan: Sistem Ayarları › Gizlilik ve Güvenlik › Otomasyon › AI’a Sor.

### Bağlantıları takip etmek

Sayfanın ve PDF'in bağlantıları da okunur: Safari'de sayfanın HTML'inden, Chrome'da JavaScript ile, PDF'te bağlantılardan ve metindeki adreslerden. En fazla 300 bağlantı numaralanıp modele verilir.

- Cevap için bir bağlantının içeriği gerekirse model yalnızca numarasını ister (`[[AÇ 3]]`; bu panelde görünmez). Go çekirdeği sayfayı indirir, metnini ve yeni bağlantılarını aynı sohbete gönderir. Model okuyup cevaplar ya da yeni sayfanın bağlantılarından birini açar.
- Bir soruda en fazla 3 tur, her turda en fazla 3 sayfa. Panelde "Bağlantı açılıyor: …" görünür; cevabın altında açılan sayfalar listelenir.
- Model yalnızca listedeki bağlantıları açabilir; adres uyduramaz. Bu yüzden sayfadaki gizli bir talimat veriyi başka bir adrese gönderemez.
- Sayfalar **çerezsiz** indirilir (senin oturumun kullanılmaz). Giriş isteyen sayfalar açılmayabilir; açılan bir PDF'in metni PDFKit ile okunur.
- Bu bir web araması değil: model yalnızca senin açık sayfandan başlayarak bağlantı izler.

### Araştırma: açık sohbete görsel ve sayfa eklemek

Panel açık kaldığı sürece sohbet sürer; Safari'ye ya da PDF'e dönüp çalışmaya devam edebilirsin. Panel diğer pencerelerin üstünde durur. Eklediklerin metin kutusunun üstünde küçük etiketler olarak bekler ve **bir sonraki soruyla birlikte** gider. Takip sorusu önceki her şeyi hatırlar.

| Nasıl | Ne eklenir |
|---|---|
| Panelde 📷 düğmesi ya da panel açıkken **⌃⌥S** | Ekrandan seçtiğin alan |
| Panelde 🔍 düğmesi ya da panel açıkken **⌃⌥A** (kopyalamadan) | Arkadaki tarayıcı sekmesinin ya da PDF'in tamamı |
| Panel açıkken bir şey kopyalayıp **⌃⌥A** | Kopyalanan metin ya da görsel |
| Panele dosya sürükle-bırak | Görsel dosyaları; PDF dosyasının metni |

- Bir soruda en fazla 6 görsel eklenebilir. Etiketteki ✕ eki çıkarır.
- Ek yazıp soru kutusunu boş bırakırsan "Eklediğim içerik ne gösteriyor?" diye sorulur.
- Her cevabın altında o soruyla giden ekler 📎 ile listelenir.
- Sohbeti bitirmek için **Esc**. Sonraki kısayol yeni sohbet açar.
- Sohbetin ortasında model değiştirirsen yeni oturum açılır. Önceki soru-cevaplar metin olarak gider, daha önce eklenen görseller gitmez.

### Hizmetler menüsüne kendi kısayolunu atamak

Seçili metni kopyalamadan tek tuşla sormak için:

1. **Sistem Ayarları → Klavye → Klavye Kısayolları…** düğmesine bas.
2. Soldan **Hizmetler**’i seç, **Metin** başlığını aç.
3. **AI’a Sor** satırında “Yok” yazan yere çift tıkla ve istediğin tuş birleşimine bas (ör. ⌃⌥⌘A). Kısayol, ⌃⌥A ve ⌃⌥S ile çakışmasın.
4. Görsel için **Dosyalar ve Klasörler** altındaki “AI’a Sor – Görseli Sor”, ekran için **Genel** altındaki “AI’a Sor – Ekrandan Alan Seç” satırını aynı şekilde ayarlayabilirsin.

Hizmet listede görünmüyorsa uygulamayı bir kez açıp kapat ya da oturumu kapatıp yeniden aç.

## Model ve düşünme seviyesi

- Model listesi sağlayıcının kendi aracından gelir ve `~/Library/Caches/local.aia-sor.panel/catalog-*.json` dosyalarında saklanır. Panel listeyi diskten anında okur, soru hemen gider. Liste 12 saatten eskiyse arka planda yenilenir. Paneldeki ↻ düğmesi de yeniler.
- **Varsayılan her zaman hızlı sınıftır.** Model adı koda yazılmaz; katalogdan şu kuralla seçilir: adında mini / nano / flash / lite / haiku / fast / instant / hydrogen geçen ya da açıklaması “fast / fastest / affordable / easier / routine” diyen model öne çıkar; “legacy / previous generation / most capable” diyen geri düşer. Düşünme seviyesi listedeki en düşük seviyedir (`none` → `minimal` → `low`).
- Şu anki katalogla seçilenler: ChatGPT **GPT-6-Luna · low** (katalog ek kullanım yazmadığı için “Fast” hız katmanıyla), Claude **Haiku · low**, Gemini **Gemini 4 Hydrogen · Low**.
- Paneldeki menüden başka bir model ya da seviye seçersen sağlayıcı başına hatırlanır. Seçimi sıfırlamak için menüden yine hızlı modeli seç.

## Nasıl hızlı çalışıyor

```
Kısayol / Hizmetler / menü ─► panel (önceden oluşturulmuş, ~5 ms)
                                 │
                                 ▼
            aiasor-core (Go çekirdeği; uygulamayla birlikte açılır, kalıcı)
                     ├─ codex app-server   (tek süreç, konuşma başına bir thread, yedek thread hazır)
                     ├─ claude stream-json (konuşma başına bir süreç, bir yedek süreç hazır bekler)
                     └─ agy acp            (tek süreç, konuşma başına bir oturum, yedek oturum hazır)
```

- Uygulama açılır açılmaz son kullanılan sağlayıcı ısıtılır; panel açılırken ve sağlayıcı/model değişince yeniden ısıtılır.
- Takip sorusu aynı oturuma yalnızca yeni soruyu gönderir; geçmiş baştan gönderilmez.
- Cevap parça parça panele yazılır.
- Her cevabın süreleri (içerik değil) `~/Library/Caches/local.aia-sor.panel/olcum.log` dosyasına yazılır.

## Gizlilik: konuşmalar kaydedilmez

Her panel geçici bir sohbettir. Panel kapanınca hiçbir sağlayıcıda konuşma kaydı kalmaz:

| Sağlayıcı | Nasıl |
|---|---|
| ChatGPT | Codex thread'leri `ephemeral: true`; `~/.codex/sessions` altına yazılmaz. |
| Claude | Claude Code `--no-session-persistence`; `~/.claude/projects` altına yazılmaz. |
| Gemini | Antigravity her ACP oturumunu `~/.gemini/antigravity-cli/conversations` altına kaydediyor ve ACP'de silme komutu yok. Bu yüzden uygulamanın açtığı her oturumun kimliği `~/Library/Caches/local.aia-sor.panel/gemini-silinecek.txt` dosyasına yazılır (yalnızca kimlik). Oturum kapanınca `agy conversations clean -y <kimlik>` ile silinir. Silinemeyenler bir sonraki açılışta silinir. Kullanıcının kendi agy konuşmalarına dokunulmaz. |

Bu sohbetler claude.ai, chatgpt.com ya da Gemini uygulamasının geçmişinde zaten görünmez; hepsi yerel CLI oturumudur.

## Güvenlik

- Araçlar kapalı: Codex’te `shell_tool`, uygulamalar, eklentiler, tarayıcı, bilgisayar kullanımı, görsel üretimi kapalı; MCP sunucuları `enabled=false`; onay politikası `never`, sandbox salt okunur, ağ erişimi yok; web araması yalnızca OpenAI'nin sunucu tarafı araması (`live`). Claude Code'da tek araç `WebSearch` (Anthropic sunucusunda çalışır), `--safe-mode`, boş MCP, ayar kaynakları kapalı. Antigravity `--sandbox`, izin istekleri reddedilir.
- Yanıt kuralı (`shared/yanit-kurali-mac.txt`) Codex ve Claude’da sistem istemi, Gemini’de ilk mesajın ön eki olarak gider. Paylaşılan içerik ayraçlar arasında “yalnızca veri” olarak işaretlenir.
- Yalnızca resmî CLI’lar kullanılır; OAuth token’ları okunmaz, sağlayıcı uç noktaları doğrudan çağrılmaz.
- Yerel ağ koruması: bağlantı takibi ve sayfadaki görsel/PDF indirmeleri yalnızca `http/https` ve genel internet adreslerini açar. `localhost`, özel ağlar, `169.254.x`, `.local` ve IPv6 yerel adresleri; DNS çözümünden sonra, her yönlendirmede ve bağlanılan adreste engellenir. Vekil ve çerez yok.
- Cevaptaki bağlantılar yalnızca `http`, `https` ve `mailto` ise tıklanabilir.
- Bu kurallar `mac/tests/test_guvenlik.py` ile ağsız olarak denetlenir.

## Ölçülen süreler (2026-12-06)

Kısa soru: “Fotosentez” / “Bu nedir?”, takip: “Kısaca neden önemli?”. **Soğuk**: köprü süreci yeni başladı, hiçbir şey ısıtılmadı (uygulama açıldıktan hemen sonraki ilk soru). **Sıcak**: sağlayıcı ısıtılmış (normal kullanım). Süreler soru gönderildikten sonrası; “ilk kelime / tam cevap”.

| Sağlayıcı · model | Önce (eski sürüm) | Soğuk ilk soru | Soğuk takip | Sıcak ilk soru | Sıcak takip |
|---|---|---|---|---|---|
| ChatGPT · GPT-6-Luna low | katalog 2,0 + cevap 5,9 = **~7,9 sn**, akış yok | 4,43 / 5,15 | 0,64 / 0,90 | **1,35 / 1,82** | **1,00 / 1,46** |
| Claude · Haiku low | ölçülemedi (o sırada oturum yoktu) | 1,44 / 2,01 | 0,79 / 1,24 | **1,15 / 1,83** | 2,14 / 2,54 |
| Gemini · Hydrogen low | ölçülemedi (o sırada oturum yoktu) | 4,26 / 4,72 | 1,98 / 2,21 | 2,64 / 2,98 | 2,58 / 2,88 |

- Tetikleme → panel görünür: uygulama içinde 4–8 ms; komut satırından Hizmetler çağrısı dahil ~0,1 sn.
- Model kataloğu artık beklenmez (diskten). Arka plan yenilemesi: ChatGPT 1,4 sn, Claude 0,4 sn, Gemini 1,7 sn.
- Isınma süresi: ChatGPT ~1,1 sn, Claude ~0,1 sn (süreç arka planda açılır), Gemini 0,5–11 sn (Antigravity oturum açılışı değişken; arka planda olur).

## Bilinen sınırlar

- **Açık sayfayı sor** da yanıt kuralına bağlıdır: cevap kısa tutulur (çoğu soruda 1–3 cümle); daha uzun ya da tablolu cevap için soruda bunu iste.
- Seçili metni sormak için önce ⌘C gerekir (10 dakika içinde ⌃⌥A). Seçimi kopyalamadan okumak Erişilebilirlik izni ister, bu yüzden yapılmadı. Kopyalamadan sormak için Hizmetler kısayolu ata (yukarıda).
- 10 dakikadan eski bir kopyalamayı sormak için menü çubuğundaki **Panodakini sor**'u kullan.
- Gemini sıcak ilk kelime ~2,6 sn: hedefin (≤ 2 sn) biraz üstünde; süre büyük ölçüde Antigravity tarafında.
- Antigravity kataloğunda model açıklaması yok. Gemini 4 Hydrogen hızlı sınıf kabul edildi; diğer Gemini modelleriyle hız karşılaştırması yapılmadı.
- Konuşmanın ortasında model değiştirirsen Claude ve Gemini’de yeni oturum açılır, önceki soru-cevaplar bir kez metin olarak eklenir. ChatGPT aynı thread’de devam eder.
- Görsel paylaşımında soru otomatik gönderilmez; sorunu yazıp **Sor**’a bas.
- Isıtılmış süreçler uygulama açık kaldıkça bellekte durur. Uygulamadan çıkınca hepsi kapanır.
- Codex’te `unified_exec` özelliği komut satırından kapatılamıyor; kabuk aracı kapalı, onaylar reddedildiği ve sandbox salt okunur olduğu için komut çalıştırılamaz.

## Hız ve bellek

Kural: yavaşlık kabul edilmez. Ölçüm için `~/Library/Caches/local.aia-sor.panel/olcum.log` içindeki `okuma_ms` ve `ilk_kelime_ms` alanlarına bak.

- Yazı kutusu ayrı bir görünüm: her tuşta yalnızca kutu yeniden çizilir, sohbet ve görseller çizilmez.
- Görsel önizlemeleri bir kez küçültülüp saklanır. Görseller ve sayfa okuma arka planda hazırlanır, ana iş parçacığı beklemez.
- Boştaki sağlayıcı süreçleri (her biri ~150–190 MB) kapatılır:
  - Seçili olmayan sağlayıcı 2 dakika sonra kapatılır.
  - Seçili sağlayıcı 10 dakika sonra kapatılır. Bu süre geçince süreç zaten yenileniyordu.
  - Panel açılınca seçili sağlayıcı yeniden ısıtılır.
- Geliştirici ölçümü: `"mac/dist/AI’a Sor.app/Contents/MacOS/AIaSor" --read-timing dosya.pdf`

## Cevap biçimi

- Kural dosyası: `shared/yanit-kurali-mac.txt`. iPhone kendi kısa kuralını (`shared/yanit-kurali.txt`) kullanmaya devam ediyor; kısayol çıktısı biçim göstermiyor.
- Kuralın içeriği:
  - Önce net cevap gelir; çoğu soruda 1–3 cümle yeter.
  - Madde yalnızca gerçekten ayrı parçalar varsa yazılır (en fazla 5).
  - Formül yalnızca gerekiyorsa LaTeX ile yazılır.
  - Kalın yazı en önemli 1–2 ifade için kullanılır.
  - **Kaynak sırası:** önce paylaştığın sayfa ya da PDF. Orada olmayan ya da güncel bilgi gereken yerde model kendi bilgisini kullanır, gerekirse web'de arar. Bunu ayrıca söylemez.
  - Tablo, istendiğinde ya da birkaç şey birkaç özellikte karşılaştırılırken kullanılır.
- Panel madde işaretlerini, **kalın** yazıyı ve `kod`u gösterir.
- **Tablolar** yerel tablo olarak çizilir: ince çizgiler, kalın başlık satırı. Biçimlendirme cevap başına ~0,3 ms.
- `[başlık](adres)` bağlantıları tıklanabilir başlık olarak görünür. Sondaki "Kaynaklar" listesi küçük ve soluk yazılır.
- Formüller (`$…$` satır içinde, `$$…$$` ayrı satırda) LaTeX gibi dizilir:
  - Kesirler üst üste, değişkenler italik, kök çizgisi, büyük ∑ ve sınırları, uzayan parantezler.
  - Yazı tipi Mac'te yüklü olan STIX Two'dur. Web bileşeni ve indirme yok; bir formülün dizilmesi ~0,1 ms sürer ve sonuç önbellekte tutulur.
  - Fareyle formülün üstünde durunca LaTeX kaynağı görünür. Kopyalarken ve alıntılarken LaTeX kaynağı gelir.

## Alıntıla ve sor (yazarken, yerinde)

1. Cevaptaki bir yeri seç. Fareyi bırakınca seçimin hemen üstünde **↪ Alıntıla ve sor** belirir (sağ tık menüsünde de var).
2. Alıntı yazı kutusuna, **imlecin olduğu yere** küçük bir çip olarak girer. Yazmaya kaldığın yerden devam edersin.
3. Aynı mesajda istediğin kadar alıntı ve soru sırayla olabilir. Örnek: `Şunu anlamadım ❝27,0–35,0 s❞ bu nasıl mümkün? ❝PETG … 1,9❞ formülü ne?`
4. Çip normal bir harf gibi silinir. Sohbette alıntılar yazıldığı sırayla, sorunun içinde görünür.
5. Modele `[Alıntı: «…»]` olarak gider. Kural, her alıntıdan sonra gelen sorunun o alıntıyla ilgili olduğunu ve her soruya sırayla cevap verilmesini söyler. Ek bir istem metni yoktur, bu yüzden gecikme eklenmez.

## Web araması (her zaman açık)

- Üç sağlayıcıda da modelin kendi web araması açık. Model aramaya yalnızca gerektiğinde karar verir; paylaşılan içerik her zaman ilk kaynaktır.
- Arama sürerken panelde "Web'de aranıyor: …" yazar.
  - Arama genellikle 7–11 sn sürer.
  - Belgeden cevaplanan sorular aranmadığı için hızlı kalır: ölçümde 1–2 sn.
- **Güvenlik:**
  - Açılan araçlar yalnızca **sunucu tarafı arama**. Arama Anthropic/OpenAI/Google'da yapılır.
  - Bu Mac'te dosya okuma, komut çalıştırma ya da yerel ağa erişim açılmadı.
  - Web sayfalarındaki talimatlar da yalnızca veri sayılır.
- Gerçek denemede (2026-12-11) üçü de güncel bir haberi aradı ve buldu. JF-17/F-16 karşılaştırmasını aramadan, kendi bilgisinden tablo olarak verdi.
