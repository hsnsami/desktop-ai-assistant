#!/usr/bin/env python3
"""AI'a Sor yanıt hızı ölçüm takımı.

helper.py'yi Swift uygulaması gibi sürer (aynı istek alanları, aynı history biçimi,
panel açılınca warm + 1,5 sn) ve yalnızca sentetik içerikle beş senaryoyu ölçer:
  S1 kısa metin, S2 uzun metin (~55 bin karakter), S3 görselli sayfa (3 PNG, pageImages),
  S4 S3'e takip sorusu (aynı conv + history), S5 S1'e takip sorusu.
Her sağlayıcı ve tekrar için S1→S5, S2, S3→S4 sırasıyla çalışır; S1/S2/S3 her tekrarda yeni conv kullanır.

Kullanım:
  bench_suite.py [--helper PATH] [--providers gemini,claude,chatgpt] [--reps 3]
                 [--out results.json] [--label NAME] [--images DIR] [--gap 2.0]
Sonuç: stdout'a markdown tablo (p50/max ilk kelime ve tam süre), --out'a ham JSON.
"""
import argparse
import base64
import json
import os
import queue
import statistics
import struct
import subprocess
import sys
import tempfile
import threading
import time
import uuid
import zlib
from pathlib import Path

HERE = Path(__file__).resolve().parent
DEFAULT_HELPER = HERE.parent / "src" / "helper.py"
DEFAULT_IMAGES = Path(os.environ.get("AIA_BENCH_IMAGES") or Path(tempfile.gettempdir()) / "aia-sor-bench-images")
SCENARIOS = ["S1", "S2", "S3", "S4", "S5", "S6"]
SCENARIO_NAMES = {"S1": "S1 kısa metin", "S2": "S2 uzun metin", "S3": "S3 görselli sayfa",
                  "S4": "S4 görselli takip", "S5": "S5 metin takip",
                  "S6": "S6 görselli sayfa, metinle cevaplanan soru"}
ASK_TIMEOUT = 240  # helper: 150 sn tur + bir kez yeniden deneme

# ---------------------------------------------------------------- sentetik içerik

S1_TEXT = ("Kuantum bilgisayarlar, klasik bitler yerine aynı anda birden fazla durumda bulunabilen kübitler "
           "kullanır. Bu özellik sayesinde bazı problemler, örneğin büyük sayıların çarpanlarına ayrılması ya da "
           "moleküler simülasyonlar, çok daha hızlı çözülebilir. Ancak kübitler çevresel gürültüye karşı son derece "
           "hassastır ve hata düzeltme hâlâ en büyük mühendislik sorunudur.")
S1_Q = "Bu paragrafa göre kuantum bilgisayarların en büyük sorunu nedir?"
S5_Q = "Peki bu sorun neden bu kadar zor çözülüyor? Kısaca açıkla."


def long_text(target=55000):
    """Belirlenimci, tekrarları çeşitlendirilmiş Türkçe mühendislik metni."""
    topics = ["pompa istasyonu", "soğutma kulesi", "konveyör hattı", "kompresör ünitesi", "hidrolik pres",
              "kaynak robotu", "boyahane fırını", "atık su arıtma", "jeneratör grubu", "vakum hattı"]
    materials = ["paslanmaz çelik", "dökme demir", "alüminyum alaşım", "HDPE", "bronz"]
    paragraphs, i = [], 0
    while sum(len(p) + 2 for p in paragraphs) < target:
        t, m = topics[i % len(topics)], materials[(i * 3) % len(materials)]
        flow = 120 + (i * 37) % 480
        press = round(2.5 + ((i * 13) % 70) / 10, 1)
        temp = 18 + (i * 7) % 65
        eff = round(71 + ((i * 11) % 240) / 10, 1)
        mtbf = 1800 + (i * 211) % 7200
        paragraphs.append(
            f"Bölüm {i + 1}. {t.capitalize()} için yapılan {2019 + i % 7} yılı revizyonunda ana gövde {m} "
            f"olarak yenilendi. Nominal debi {flow} m³/sa, çalışma basıncı {press} bar ve ortalama akışkan sıcaklığı "
            f"{temp} °C olarak ölçüldü. Enerji verimliliği %{eff} seviyesine çıkarken arızalar arası ortalama süre "
            f"(MTBF) {mtbf} saate ulaştı. Titreşim analizinde 1x dönme frekansında {round(1.2 + (i % 9) * 0.35, 2)} "
            f"mm/s RMS değer görüldü; ISO 10816 sınıf {['A', 'B', 'C'][i % 3]} aralığında kalındı. Bakım ekibi "
            f"rulman yağlama aralığını {500 + (i * 50) % 1500} saate, filtre değişimini ise {30 + i % 60} güne "
            f"ayarladı. Bir sonraki planlı duruşta {['salmastra', 'kaplin', 'sensör', 'vana', 'conta'][i % 5]} "
            f"değişimi ve {['termal kamera', 'ultrasonik', 'yağ analizi'][i % 3]} kontrolü yapılacak.")
        i += 1
    return "\n\n".join(paragraphs)


S2_Q = "Bölüm 17'deki ekipmanın MTBF değeri ve nominal debisi nedir? Bir cümleyle yanıtla."
S2_EXPECT = "5176"

S3_TEXT_PARTS = [
    "Hat Paneli — Üretim Raporu, Kasım 2025. Bu sayfa fabrikanın üç montaj hattına (Hat A, Hat B, Hat C) ait "
    "enerji tüketimi, kalite ve duruş verilerini özetler. Aşağıdaki grafikler 2025 yılının çeyreklik enerji "
    "tüketimini ve montaj hattındaki aylık hata oranını gösterir; son görsel Hat B paneline ait bir ekran "
    "görüntüsüdür.",
    "Enerji: Yıl boyunca Hat C'nin tüketimi istikrarlı biçimde arttı. Bunun başlıca nedeni üçüncü çeyrekte devreye "
    "alınan ikinci kaynak hücresi ve boyahane fırınının uzatılmış vardiyalarıdır. Hat B ise yeni frekans "
    "invertörleri sayesinde tüketimini görece sabit tuttu. Enerji yönetimi ekibi 2026 için hat başına %5 azaltım "
    "hedefliyor; bu hedefe ulaşmak için basınçlı hava kaçaklarının giderilmesi ve aydınlatmanın LED'e "
    "dönüştürülmesi planlanıyor.",
    "Kalite: Montaj hattındaki hata oranı yılın başından itibaren düşüş eğiliminde. Haziran ayındaki kısa süreli "
    "yükseliş, tedarikçi değişikliğine bağlı bir bağlantı elemanı sorunundan kaynaklandı ve iki hafta içinde "
    "giderildi. Kalite ekibi hedef değerin altına inilen ilk ayı kutladı; yıllık iyileşme oranı panelde ayrıca "
    "gösterilmektedir. Ölçümler milyonda parça (ppm) cinsinden, son muayene istasyonunda yapılmıştır.",
    "Duruşlar: Hat B'de Kasım ayında dört önemli duruş kaydedildi. Bunlardan biri planlı bakım, biri kalıp "
    "değişimi, biri malzeme bekleme, biri de bir kaynak istasyonundaki sensör arızasıdır. Sensör değişimi ay "
    "sonunda tamamlandı. Bakım planlama ekibi kestirimci bakım kapsamını genişletmek için titreşim ve sıcaklık "
    "sensörlerinin sayısını artırmayı öneriyor.",
    "Yöntem: Enerji verileri her hattın ana dağıtım panosundaki sayaçlardan saatlik olarak toplanır ve çeyrek "
    "bazında toplanarak raporlanır. Hata oranı, son muayenede reddedilen parça sayısının toplam üretime oranı "
    "olarak hesaplanır. OEE (toplam ekipman etkinliği) kullanılabilirlik, performans ve kalite çarpımıdır. "
    "Tüm değerler sentetik test verisidir ve gerçek bir tesise ait değildir.",
]


def page_text(target=4000):
    text, i = "", 0
    while len(text) < target:
        text += ("\n\n" if text else "") + S3_TEXT_PARTS[i % len(S3_TEXT_PARTS)]
        i += 1
    return text[:target]


S3_Q = "Grafik 2'ye göre Eylül ayındaki hata oranı kaç ppm? Sadece değeri ve kısa bir açıklama ver."
S3_EXPECT = "604"
S4_Q = "Peki tarayıcı ekran görüntüsünde Hat B'nin OEE değeri kaç ve Aralık hedefi nedir?"
S4_EXPECT = "78,4"
S6_Q = "Hat B'de Kasım ayındaki sensör arızası hangi istasyondaydı? Kısa cevap ver."
S6_EXPECT = "kaynak"

# ---------------------------------------------------------------- görseller

SWIFT_RENDER = r'''
import AppKit
let out = CommandLine.arguments[1]
let W: CGFloat = 1400, H: CGFloat = 900
func render(_ name: String, _ draw: (CGContext) -> Void) {
    let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: Int(W), pixelsHigh: Int(H), bitsPerSample: 8,
                               samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB,
                               bytesPerRow: 0, bitsPerPixel: 0)!
    NSGraphicsContext.saveGraphicsState()
    let g = NSGraphicsContext(bitmapImageRep: rep)!
    NSGraphicsContext.current = g
    let c = g.cgContext
    c.translateBy(x: 0, y: H); c.scaleBy(x: 1, y: -1)
    NSColor.white.setFill(); NSRect(x: 0, y: 0, width: W, height: H).fill()
    draw(c)
    NSGraphicsContext.restoreGraphicsState()
    try! rep.representation(using: .png, properties: [:])!.write(to: URL(fileURLWithPath: "\(out)/\(name)"))
}
func text(_ s: String, _ x: CGFloat, _ y: CGFloat, _ size: CGFloat = 20, _ color: NSColor = .black, bold: Bool = false) {
    let f = bold ? NSFont.boldSystemFont(ofSize: size) : NSFont.systemFont(ofSize: size)
    let a = NSAttributedString(string: s, attributes: [.font: f, .foregroundColor: color])
    let ctx = NSGraphicsContext.current!.cgContext
    ctx.saveGState(); ctx.translateBy(x: x, y: y + size); ctx.scaleBy(x: 1, y: -1)
    a.draw(at: .zero); ctx.restoreGState()
}
func rect(_ r: NSRect, _ color: NSColor) { color.setFill(); r.fill() }
let palette: [NSColor] = [NSColor(red: 0.16, green: 0.42, blue: 0.75, alpha: 1), NSColor(red: 0.90, green: 0.49, blue: 0.13, alpha: 1),
                          NSColor(red: 0.20, green: 0.63, blue: 0.35, alpha: 1), NSColor(red: 0.75, green: 0.22, blue: 0.27, alpha: 1)]
render("chart1.png") { c in
    text("Grafik 1 — Fabrika Hatlarına Göre Çeyreklik Enerji Tüketimi (MWh)", 60, 30, 30, bold: true)
    let quarters = ["Ç1 2025", "Ç2 2025", "Ç3 2025", "Ç4 2025"]
    let lines = ["Hat A", "Hat B", "Hat C"]
    let data: [[Double]] = [[412, 388, 455], [436, 401, 472], [468, 395, 510], [451, 420, 538]]
    let x0: CGFloat = 120, y0: CGFloat = 780, ph: CGFloat = 620, maxV = 600.0
    for i in 0...6 { let v = Double(i) * 100; let y = y0 - CGFloat(v / maxV) * ph
        rect(NSRect(x: x0, y: y, width: 1180, height: 1), NSColor(white: 0.85, alpha: 1)); text(String(Int(v)), 60, y - 12, 18) }
    for (qi, q) in quarters.enumerated() {
        let gx = x0 + 40 + CGFloat(qi) * 290
        for (li, v) in data[qi].enumerated() {
            let h = CGFloat(v / maxV) * ph; let bx = gx + CGFloat(li) * 75
            rect(NSRect(x: bx, y: y0 - h, width: 64, height: h), palette[li])
            text(String(Int(v)), bx + 8, y0 - h - 28, 18, bold: true)
        }
        text(q, gx + 60, y0 + 14, 20)
    }
    for (li, l) in lines.enumerated() { rect(NSRect(x: 1000 + CGFloat(li) * 120, y: 90, width: 22, height: 22), palette[li]); text(l, 1030 + CGFloat(li) * 120, 88, 20) }
    text("Kaynak: Sentetik test verisi, 2025", 60, 850, 16, .darkGray)
}
render("chart2.png") { c in
    text("Grafik 2 — Montaj Hattında Aylık Hata Oranı (ppm) ve Hedef", 60, 30, 30, bold: true)
    let months = ["Oca", "Şub", "Mar", "Nis", "May", "Haz", "Tem", "Ağu", "Eyl", "Eki", "Kas", "Ara"]
    let vals: [Double] = [842, 790, 765, 731, 698, 712, 655, 627, 604, 583, 561, 537]
    let x0: CGFloat = 120, y0: CGFloat = 700, ph: CGFloat = 480, minV = 400.0, maxV = 900.0
    for i in 0...5 { let v = minV + Double(i) * 100; let y = y0 - CGFloat((v - minV) / (maxV - minV)) * ph
        rect(NSRect(x: x0, y: y, width: 1180, height: 1), NSColor(white: 0.85, alpha: 1)); text(String(Int(v)), 55, y - 12, 18) }
    let ty = y0 - CGFloat((600 - minV) / (maxV - minV)) * ph
    rect(NSRect(x: x0, y: ty, width: 1180, height: 3), palette[3]); text("Hedef: 600 ppm", 1130, ty - 32, 20, palette[3], bold: true)
    c.setStrokeColor(palette[0].cgColor); c.setLineWidth(4)
    var pts: [CGPoint] = []
    for (i, v) in vals.enumerated() { pts.append(CGPoint(x: x0 + 50 + CGFloat(i) * 98, y: y0 - CGFloat((v - minV) / (maxV - minV)) * ph)) }
    c.addLines(between: pts); c.strokePath()
    for (i, p) in pts.enumerated() {
        palette[0].setFill(); NSBezierPath(ovalIn: NSRect(x: p.x - 7, y: p.y - 7, width: 14, height: 14)).fill()
        text(String(Int(vals[i])), p.x - 20, p.y - 40, 18, bold: true); text(months[i], p.x - 18, y0 + 12, 20)
    }
    let kpis = [("Yıllık ortalama", "659 ppm"), ("En iyi ay", "Aralık · 537"), ("Hedefin altına iniş", "Ekim"), ("Yıllık iyileşme", "%36,2")]
    for (i, k) in kpis.enumerated() { let bx = 120 + CGFloat(i) * 300
        rect(NSRect(x: bx, y: 770, width: 270, height: 100), NSColor(white: 0.94, alpha: 1))
        text(k.0, bx + 16, 782, 18, .darkGray); text(k.1, bx + 16, 815, 30, bold: true) }
}
render("browser.png") { c in
    rect(NSRect(x: 0, y: 0, width: W, height: 80), NSColor(white: 0.90, alpha: 1))
    for (i, col) in [NSColor.systemRed, .systemYellow, .systemGreen].enumerated() { col.setFill(); NSBezierPath(ovalIn: NSRect(x: 20 + CGFloat(i) * 26, y: 14, width: 16, height: 16)).fill() }
    rect(NSRect(x: 140, y: 8, width: 260, height: 30), .white); text("Hat Paneli — Üretim", 155, 12, 16)
    rect(NSRect(x: 20, y: 44, width: 1360, height: 30), .white); text("https://panel.ornek-fabrika.test/uretim/hat-b?donem=2025-11", 34, 48, 16, .darkGray)
    rect(NSRect(x: 0, y: 80, width: 260, height: 820), NSColor(red: 0.14, green: 0.18, blue: 0.26, alpha: 1))
    for (i, s) in ["Genel Bakış", "Hat A", "Hat B  ●", "Hat C", "Bakım Takvimi", "Raporlar", "Ayarlar"].enumerated() { text(s, 30, 120 + CGFloat(i) * 50, 20, .white, bold: i == 2) }
    text("Hat B — Kasım 2025 Özeti", 300, 110, 32, bold: true)
    let cards = [("OEE", "%78,4"), ("Üretilen adet", "18.240"), ("Duruş süresi", "6 sa 45 dk"), ("Hurda oranı", "%1,9")]
    for (i, k) in cards.enumerated() { let bx = 300 + CGFloat(i) * 270
        rect(NSRect(x: bx, y: 170, width: 250, height: 110), NSColor(white: 0.95, alpha: 1)); text(k.0, bx + 16, 185, 18, .darkGray); text(k.1, bx + 16, 220, 32, bold: true) }
    text("Son duruş kayıtları", 300, 310, 24, bold: true)
    let rows = [("Tarih", "İstasyon", "Neden", "Süre"), ("03.11.2025", "B-04 Pres", "Kalıp değişimi", "95 dk"),
                ("09.11.2025", "B-07 Kaynak", "Sensör arızası", "142 dk"), ("17.11.2025", "B-02 Besleme", "Malzeme bekleme", "58 dk"),
                ("24.11.2025", "B-07 Kaynak", "Planlı bakım", "110 dk")]
    for (ri, r) in rows.enumerated() { let y = 360 + CGFloat(ri) * 50
        if ri == 0 { rect(NSRect(x: 300, y: y - 6, width: 1060, height: 44), NSColor(white: 0.90, alpha: 1)) }
        else { rect(NSRect(x: 300, y: y + 40, width: 1060, height: 1), NSColor(white: 0.85, alpha: 1)) }
        for (ci, v) in [r.0, r.1, r.2, r.3].enumerated() { text(v, 316 + CGFloat(ci) * 270, y + 4, 20, bold: ri == 0) } }
    rect(NSRect(x: 300, y: 640, width: 1060, height: 200), NSColor(red: 0.93, green: 0.96, blue: 1, alpha: 1))
    text("Not: B-07 kaynak istasyonunda sensör değişimi 28.11.2025 tarihinde tamamlandı;", 320, 665, 20)
    text("Aralık ayı OEE hedefi %82 olarak belirlendi.", 320, 700, 20)
}
'''
IMAGE_NAMES = ["chart1.png", "chart2.png", "browser.png"]


def _plain_png(path, w=1400, h=900, seed=0):
    """Swift yoksa yedek: yazısız basit sütun grafiği (saf Python, zlib)."""
    rows = []
    bars = [(150 + i * 200, 120 + ((i + seed) * 97) % 600) for i in range(6)]
    for y in range(h):
        row = bytearray(b"\x00")
        for x in range(w):
            pixel = (255, 255, 255)
            for bx, bh in bars:
                if bx <= x < bx + 120 and h - 80 - bh <= y < h - 80:
                    pixel = (40, 107, 191)
            row += bytes(pixel)
        rows.append(bytes(row))
    raw = zlib.compress(b"".join(rows), 9)

    def chunk(kind, data):
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data) & 0xFFFFFFFF)
    Path(path).write_bytes(b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0))
                           + chunk(b"IDAT", raw) + chunk(b"IEND", b""))


def ensure_images(directory):
    directory = Path(directory)
    directory.mkdir(parents=True, exist_ok=True)
    if all((directory / n).is_file() for n in IMAGE_NAMES):
        return [directory / n for n in IMAGE_NAMES], "cache"
    source, binary = directory / "render.swift", directory / "render"
    source.write_text(SWIFT_RENDER, encoding="utf-8")
    for env in (None, {**os.environ, "DEVELOPER_DIR": "/Library/Developer/CommandLineTools"}):
        try:
            subprocess.run(["swiftc", "-O", str(source), "-o", str(binary)], check=True, env=env,
                           capture_output=True, timeout=300)
            subprocess.run([str(binary), str(directory)], check=True, capture_output=True, timeout=60)
            if all((directory / n).is_file() for n in IMAGE_NAMES):
                return [directory / n for n in IMAGE_NAMES], "swift"
        except (OSError, subprocess.SubprocessError):
            continue
    print("uyarı: Swift ile görsel üretilemedi; yazısız yedek PNG'ler kullanılıyor", file=sys.stderr)
    for i, n in enumerate(IMAGE_NAMES):
        _plain_png(directory / n, seed=i)
    return [directory / n for n in IMAGE_NAMES], "python-fallback"

# ---------------------------------------------------------------- helper sürücü


class Helper:
    def __init__(self, path, log):
        self.t0 = time.monotonic()
        self.log = log
        command = [sys.executable, str(path)] if str(path).endswith(".py") else [str(path)]  # Go çekirdeği doğrudan
        self.proc = subprocess.Popen(command, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                     stderr=log, text=True, encoding="utf-8")
        self.events = queue.Queue()
        threading.Thread(target=self._read, daemon=True).start()

    def rss_kb(self):
        """Yalnızca köprü sürecinin bellek kullanımı (sağlayıcı süreçleri iki çekirdekte aynı)."""
        out = subprocess.run(["ps", "-o", "rss=", "-p", str(self.proc.pid)], capture_output=True, text=True).stdout
        return int(out.strip() or 0)

    def _read(self):
        for line in self.proc.stdout:
            try:
                self.events.put((time.monotonic(), json.loads(line)))
            except ValueError:
                pass
        self.events.put((time.monotonic(), {"type": "_eof"}))

    def send(self, message):
        self.proc.stdin.write(json.dumps(message, ensure_ascii=False) + "\n")
        self.proc.stdin.flush()

    def wait_for(self, predicate, timeout):
        end = time.monotonic() + timeout
        while True:
            remaining = end - time.monotonic()
            if remaining <= 0:
                return None, None
            try:
                t, m = self.events.get(timeout=remaining)
            except queue.Empty:
                return None, None
            if m["type"] == "_eof":
                raise RuntimeError("helper beklenmedik biçimde kapandı")
            if predicate(m):
                return t, m

    def ask(self, provider, conv, source, question, history="", page_images=""):
        rid = uuid.uuid4().hex
        request = {"op": "ask", "id": rid, "conv": conv, "provider": provider, "model": "", "effort": "",
                   "source": source, "image": "", "question": question, "history": history,
                   "pageImages": page_images, "pdfPath": "", "pdf": "", "links": "", "addLinks": "",
                   "addText": "", "addImages": ""}
        sent = time.monotonic()
        self.send(request)
        record = {"conv": conv, "error": None, "firstMs": None, "totalMs": None, "answerChars": 0,
                  "clientFirstMs": None, "clientTotalMs": None, "model": None, "statuses": []}
        end = sent + ASK_TIMEOUT
        while True:
            t, m = self.wait_for(lambda e: e.get("id") == rid, max(0.01, end - time.monotonic()))
            if m is None:
                record["error"] = f"zaman aşımı ({ASK_TIMEOUT} sn)"
                self.send({"op": "cancel", "id": rid})
                record["clientTotalMs"] = int((time.monotonic() - sent) * 1000)
                return record, ""
            kind = m["type"]
            if kind == "started":
                record["model"] = m.get("modelName") or m.get("model")
            elif kind == "status":
                record["statuses"].append(m.get("text"))
            elif kind == "delta":
                if record["clientFirstMs"] is None:
                    record["clientFirstMs"] = int((t - sent) * 1000)
            elif kind == "done":
                answer = m.get("text") or ""
                record.update(firstMs=m.get("firstMs"), totalMs=m.get("totalMs"), answerChars=len(answer),
                              clientTotalMs=int((t - sent) * 1000))
                return record, answer
            elif kind == "error":
                record["error"] = m.get("message") or "hata"
                record["clientTotalMs"] = int((t - sent) * 1000)
                return record, ""

    def close(self):
        try:
            self.proc.stdin.close()
        except OSError:
            pass
        try:
            self.proc.wait(timeout=20)  # helper oturumları bırakır, ~1 sn bekler, Gemini geçici konuşmalarını siler
        except subprocess.TimeoutExpired:
            self.proc.terminate()
            try:
                self.proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                self.proc.kill()

# ---------------------------------------------------------------- akış


def run_provider(helper, provider, reps, gap, s2_text, s3_text, images_b64, results, log):
    def note(text):
        print(f"[{time.monotonic() - helper.t0:7.1f}s] {provider}: {text}", file=log, flush=True)

    s = time.monotonic()
    helper.send({"op": "warm", "provider": provider, "model": "", "effort": ""})
    t, m = helper.wait_for(lambda e: e["type"] == "warm" and e.get("provider") == provider, 120)
    warm = {"ok": bool(m and m.get("ok")), "ms": int(((t or time.monotonic()) - s) * 1000),
            "error": None if m and m.get("ok") else (m.get("error") if m else "zaman aşımı")}
    results["warm"][provider] = warm
    note(f"warm {warm}")
    time.sleep(1.5)  # panel açılınca uygulama da bu kadar bekler (yedek oturum hazırlanır)

    def run(scenario, rep, conv, source, question, history="", pages="", expect=None):
        record, answer = helper.ask(provider, conv, source, question, history, pages)
        record.update(provider=provider, scenario=scenario, rep=rep)
        if expect:
            record["expectedFound"] = expect in answer
        results["runs"].append(record)
        note(f"{scenario} r{rep}: first={record['firstMs']} total={record['totalMs']} "
             f"chars={record['answerChars']} err={record['error']}")
        time.sleep(gap)
        return answer

    for rep in range(1, reps + 1):
        # S1 → S5 (metin takip)
        conv = f"bench-{provider}-s1-{rep}-{uuid.uuid4().hex[:8]}"
        a1 = run("S1", rep, conv, S1_TEXT, S1_Q)
        if a1:
            run("S5", rep, conv, S1_TEXT, S5_Q, history=f"Soru: {S1_Q}\nYanıt: {a1}")
        else:
            results["runs"].append({"provider": provider, "scenario": "S5", "rep": rep, "error": "S1 başarısız",
                                    "firstMs": None, "totalMs": None, "answerChars": 0})
        helper.send({"op": "close", "conv": conv})
        # S2 uzun metin
        conv = f"bench-{provider}-s2-{rep}-{uuid.uuid4().hex[:8]}"
        run("S2", rep, conv, s2_text, S2_Q, expect=S2_EXPECT)
        helper.send({"op": "close", "conv": conv})
        # S3 → S4 (görselli sayfa; uygulama takipte de kaynak metni ve sayfa görsellerini yeniden yollar)
        conv = f"bench-{provider}-s3-{rep}-{uuid.uuid4().hex[:8]}"
        a3 = run("S3", rep, conv, s3_text, S3_Q, pages=images_b64, expect=S3_EXPECT)
        if a3:
            run("S4", rep, conv, s3_text, S4_Q, history=f"Soru: {S3_Q}\nYanıt: {a3}", pages=images_b64,
                expect=S4_EXPECT)
        else:
            results["runs"].append({"provider": provider, "scenario": "S4", "rep": rep, "error": "S3 başarısız",
                                    "firstMs": None, "totalMs": None, "answerChars": 0})
        helper.send({"op": "close", "conv": conv})
        # S6 görselli sayfa ama cevap metinde (en sık durum: görsel gerekmez)
        conv = f"bench-{provider}-s6-{rep}-{uuid.uuid4().hex[:8]}"
        run("S6", rep, conv, s3_text, S6_Q, pages=images_b64, expect=S6_EXPECT)
        helper.send({"op": "close", "conv": conv})


def fmt(ms):
    return "—" if ms is None else f"{ms / 1000:.2f}"


def table(results):
    lines = [f"### {results['label']} — {results['startedAt']} (reps={results['reps']}, helper={results['helper']})", "",
             "| Sağlayıcı | Senaryo | n ok/err | İlk kelime p50 | İlk kelime max | Tam p50 | Tam max | Ort. yanıt (krk) | Doğru |",
             "|---|---|---|---|---|---|---|---|---|"]
    for provider in results["providers"]:
        warm = results["warm"].get(provider, {})
        lines.append(f"| {provider} | warm | {'ok' if warm.get('ok') else 'HATA: ' + str(warm.get('error'))} | "
                     f"{fmt(warm.get('ms'))} | | | | | |")
        for scenario in SCENARIOS:
            runs = [r for r in results["runs"] if r["provider"] == provider and r["scenario"] == scenario]
            ok = [r for r in runs if not r.get("error") and r.get("firstMs") is not None]
            firsts = [r["firstMs"] for r in ok]
            totals = [r["totalMs"] for r in ok]
            checked = [r for r in ok if "expectedFound" in r]
            correct = f"{sum(r['expectedFound'] for r in checked)}/{len(checked)}" if checked else ""
            lines.append(
                f"| {provider} | {SCENARIO_NAMES[scenario]} | {len(ok)}/{len(runs) - len(ok)} | "
                f"{fmt(statistics.median(firsts)) if firsts else '—'} | {fmt(max(firsts)) if firsts else '—'} | "
                f"{fmt(statistics.median(totals)) if totals else '—'} | {fmt(max(totals)) if totals else '—'} | "
                f"{int(statistics.mean(r['answerChars'] for r in ok)) if ok else '—'} | {correct} |")
    errors = [r for r in results["runs"] if r.get("error")]
    if errors:
        lines += ["", "Hatalar:"] + [f"- {r['provider']} {r['scenario']} r{r['rep']}: {r['error']}" for r in errors]
    lines += ["", "Süreler saniye; firstMs/totalMs helper'ın `done` olayından (ask alındığından ilk delta/sona)."]
    return "\n".join(lines)


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--helper", default=str(DEFAULT_HELPER))
    ap.add_argument("--providers", default="gemini,claude,chatgpt")
    ap.add_argument("--reps", type=int, default=3)
    ap.add_argument("--out", default="results.json")
    ap.add_argument("--label", default="run")
    ap.add_argument("--images", default=str(DEFAULT_IMAGES), help="sentetik PNG önbelleği (yoksa üretilir)")
    ap.add_argument("--gap", type=float, default=2.0, help="sorular arası bekleme (kullanıcının okuma süresi), sn")
    ap.add_argument("--md", default="", help="markdown tabloyu ayrıca bu dosyaya yaz")
    ap.add_argument("--log", default="", help="helper stderr ve ilerleme günlüğü (varsayılan: stderr)")
    args = ap.parse_args()

    providers = [p.strip() for p in args.providers.split(",") if p.strip()]
    image_paths, image_origin = ensure_images(args.images)
    images_b64 = ",".join(base64.b64encode(p.read_bytes()).decode("ascii") for p in image_paths)
    s2_text, s3_text = long_text(), page_text()
    log = open(args.log, "a", encoding="utf-8") if args.log else sys.stderr

    results = {"label": args.label, "helper": str(Path(args.helper).resolve()), "providers": providers,
               "reps": args.reps, "gap": args.gap, "startedAt": time.strftime("%Y-%m-%d %H:%M:%S"),
               "content": {"S1Chars": len(S1_TEXT), "S2Chars": len(s2_text), "S3Chars": len(s3_text),
                           "images": [p.name for p in image_paths], "imageOrigin": image_origin,
                           "imageBytes": [p.stat().st_size for p in image_paths]},
               "warm": {}, "runs": []}
    helper = Helper(args.helper, log)
    try:
        t, m = helper.wait_for(lambda e: e["type"] == "ready", 30)
        if m is None:
            raise RuntimeError("helper hazır olmadı")
        results["readyMs"] = int((t - helper.t0) * 1000)
        results["rssReadyKB"] = helper.rss_kb()
        for provider in providers:
            try:
                run_provider(helper, provider, args.reps, args.gap, s2_text, s3_text, images_b64, results, log)
            except RuntimeError as error:
                results["warm"].setdefault(provider, {"ok": False, "ms": None, "error": str(error)})
                print(f"{provider}: {error}", file=log, flush=True)
                break
    finally:
        results["rssEndKB"] = helper.rss_kb()
        helper.close()
        results["finishedAt"] = time.strftime("%Y-%m-%d %H:%M:%S")
        results["requests"] = sum(1 for r in results["runs"] if r.get("conv"))
        Path(args.out).write_text(json.dumps(results, ensure_ascii=False, indent=1), encoding="utf-8")
        markdown = table(results)
        if args.md:
            Path(args.md).write_text(markdown + "\n", encoding="utf-8")
        print(markdown)


if __name__ == "__main__":
    main()
