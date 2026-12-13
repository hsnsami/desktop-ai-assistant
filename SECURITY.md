# Güvenlik

## Açık bildirmek

Bir güvenlik açığı bulduysan lütfen herkese açık bir "issue" açma. Bu depodaki **Security › Report a vulnerability** düğmesiyle gizli olarak bildir. Mümkünse şunları yaz:

- Açığın kısa tarifi ve etkisi,
- Yeniden üretme adımları,
- Uygulama sürümü ve işletim sistemi sürümü (macOS ya da Windows).

Bildirime birkaç gün içinde dönülür. Düzeltme yayımlanınca, istersen adınla teşekkür edilir.

## Desteklenen sürüm

Yalnızca en son sürüm güncellenir.

## Tasarım

AI’a Sor kendi sunucusu olmayan bir masaüstü uygulamasıdır (Mac'te menü çubuğunda, Windows'ta görev çubuğu simgelerinde durur). Sağlayıcıların resmî komut satırı araçlarını (Claude Code, Codex, Antigravity) kullanıcının kendi oturumuyla çalıştırır. Bu araçları iki platformda da aynı Go çekirdeği (`core/`) aynı kısıtlarla başlatır.

| Konu | Nasıl korunuyor |
|---|---|
| Modelin bilgisayardaki yetkisi | Yalnızca sağlayıcının sunucusunda çalışan web araması açık. Claude Code'da tek araç `WebSearch`; Codex'te kabuk, uygulama, eklenti ve tarayıcı araçları kapalı, sandbox salt okunur, onay politikası `never`; Antigravity `--sandbox` ile çalışır. Komut, dosya ve araç izin istekleri reddedilir. |
| Yerel ağ (SSRF) | Bağlantı takibi ve sayfa görseli/PDF indirmeleri yalnızca `http/https` ve yalnızca genel internet adreslerini açar. `localhost`, özel ağlar (10/8, 172.16/12, 192.168/16), bağlantı-yerel (169.254/16), `.local` ve IPv6 yerel/ULA adresleri engellenir. Denetim DNS çözümünden sonra, her yönlendirmede ve bağlanılan gerçek adreste yapılır. Vekil sunucu ve çerez kullanılmaz. |
| İstem enjeksiyonu | Paylaşılan içerik ve web sayfaları modele "yalnızca incelenecek veri" diye ayraçlar içinde verilir. Model yalnızca listedeki bağlantıları numarasıyla isteyebilir; adres uyduramaz. Cevaptaki bağlantılar yalnızca `http`, `https` ve `mailto` ise tıklanabilir. |
| AppleScript (Mac) | Betiklere dışarıdan gelen metin gömülmez; yalnızca sabitler ve izin listesindeki uygulama kimlikleri kullanılır. |
| Veri | Konuşmalar diske kaydedilmez. Geçici klasörler yalnızca kullanıcıya açık (0700) ve kapanınca silinir. Ölçüm kaydında içerik yok. |
| Dağıtım | Sürümler GitHub Actions'ta etiketten derlenir. Eylemler commit SHA'sıyla sabit, izinler en az. Her dosyanın SHA-256 özeti ve derleme kaynağı kanıtı (build provenance) yayımlanır. `kur.sh` yalnızca HTTPS kullanır, SHA-256 doğrular, `sudo` istemez. |

Bu kuralların bir kısmı `mac/tests/test_guvenlik.py` ile otomatik olarak denetlenir.
