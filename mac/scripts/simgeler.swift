// AI’a Sor — simgeleri logodan üretir (elle çizim yok, tek kaynak: shared/simge/buyutec.svg).
// Çalıştır: zsh mac/scripts/simgeler.command
//   mac/src/AppIcon.icns              uygulama simgesi (macOS kare-yuvarlak döşeme)
//   mac/src/MenuIconTemplate*.png     menü çubuğu (şablon: sistem açık/koyu renge boyar)
//   shared/simge/aiasor.ico           Windows simgesi
//   shared/simge/aiasor-1024.png      README için
//   mac/src/dmg-arka-plan.tiff        DMG penceresi (660×400 pt, 1x + 2x)
import AppKit

let arguments = CommandLine.arguments
guard arguments.count == 4 else {
    print("kullanım: simgeler <buyutec.svg> <mac/src> <shared/simge>")
    exit(2)
}
guard let glyph = NSImage(contentsOf: URL(fileURLWithPath: arguments[1])) else {
    print("logo okunamadı")
    exit(1)
}
let macDir = URL(fileURLWithPath: arguments[2], isDirectory: true)
let sharedDir = URL(fileURLWithPath: arguments[3], isDirectory: true)
let tile = NSColor(srgbRed: 0x11 / 255.0, green: 0x11 / 255.0, blue: 0x11 / 255.0, alpha: 1)

/// Büyüteci verilen renkte çizer (SVG siyah; kaynak-içi boyama ile istenen renge döner).
func drawGlyph(in rect: NSRect, color: NSColor) {
    guard let tinted = glyph.copy() as? NSImage else { return }
    tinted.lockFocus()
    color.set()
    NSRect(origin: .zero, size: tinted.size).fill(using: .sourceIn)
    tinted.unlockFocus()
    tinted.draw(in: rect, from: .zero, operation: .sourceOver, fraction: 1)
}

func render(_ pixels: Int, _ draw: (CGFloat) -> Void) -> Data {
    let bitmap = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: pixels, pixelsHigh: pixels,
                                  bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false,
                                  colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
    bitmap.size = NSSize(width: pixels, height: pixels)
    NSGraphicsContext.saveGraphicsState()
    let context = NSGraphicsContext(bitmapImageRep: bitmap)!
    context.imageInterpolation = .high
    NSGraphicsContext.current = context
    draw(CGFloat(pixels))
    NSGraphicsContext.restoreGraphicsState()
    return bitmap.representation(using: .png, properties: [:])!
}

/// macOS simgesi: 1024 tuvalde 824'lük yuvarlak kare (Apple simge ızgarası), ortada beyaz büyüteç.
func macIcon(_ size: CGFloat) {
    let inset = size * 100 / 1024
    let body = NSRect(x: inset, y: inset, width: size - 2 * inset, height: size - 2 * inset)
    let radius = size * 185.4 / 1024
    NSGraphicsContext.saveGraphicsState()
    let shadow = NSShadow()
    shadow.shadowColor = NSColor.black.withAlphaComponent(0.28)
    shadow.shadowOffset = NSSize(width: 0, height: -size * 10 / 1024)
    shadow.shadowBlurRadius = size * 18 / 1024
    shadow.set()
    tile.setFill()
    NSBezierPath(roundedRect: body, xRadius: radius, yRadius: radius).fill()
    NSGraphicsContext.restoreGraphicsState()
    let side = body.width * 0.62
    drawGlyph(in: NSRect(x: body.midX - side / 2, y: body.midY - side / 2, width: side, height: side), color: .white)
}

/// Windows simgesi: döşeme tüm alanı kaplar (küçük boyutlarda okunur kalsın diye büyüteç %70).
func windowsIcon(_ size: CGFloat) {
    let radius = size * 0.18
    tile.setFill()
    NSBezierPath(roundedRect: NSRect(x: 0, y: 0, width: size, height: size), xRadius: radius, yRadius: radius).fill()
    let side = size * 0.70
    drawGlyph(in: NSRect(x: (size - side) / 2, y: (size - side) / 2, width: side, height: side), color: .white)
}

func write(_ data: Data, _ url: URL) {
    try! data.write(to: url)
}

// 1. Uygulama simgesi (.icns): iconutil ile.
let iconset = FileManager.default.temporaryDirectory.appendingPathComponent("AppIcon-\(UUID().uuidString).iconset")
try! FileManager.default.createDirectory(at: iconset, withIntermediateDirectories: true)
for base in [16, 32, 128, 256, 512] {
    write(render(base, macIcon), iconset.appendingPathComponent("icon_\(base)x\(base).png"))
    write(render(base * 2, macIcon), iconset.appendingPathComponent("icon_\(base)x\(base)@2x.png"))
}
let iconutil = Process()
iconutil.executableURL = URL(fileURLWithPath: "/usr/bin/iconutil")
iconutil.arguments = ["-c", "icns", iconset.path, "-o", macDir.appendingPathComponent("AppIcon.icns").path]
try! iconutil.run()
iconutil.waitUntilExit()
try? FileManager.default.removeItem(at: iconset)
guard iconutil.terminationStatus == 0 else { print("iconutil başarısız"); exit(1) }

// 2. Menü çubuğu şablonu: 18×18 pt, büyüteç 15 pt (sistem simgeleriyle aynı görsel ağırlık).
for (scale, suffix) in [(1, ""), (2, "@2x")] {
    let data = render(18 * scale) { size in
        let side = size * 15 / 18
        drawGlyph(in: NSRect(x: (size - side) / 2, y: (size - side) / 2, width: side, height: side), color: .black)
    }
    write(data, macDir.appendingPathComponent("MenuIconTemplate\(suffix).png"))
}

// 3. Windows .ico (PNG gömülü; Vista ve sonrası).
let sizes = [16, 24, 32, 48, 64, 256]
let images = sizes.map { render($0, windowsIcon) }
var ico = Data([0, 0, 1, 0, UInt8(sizes.count), 0])
var offset = 6 + 16 * sizes.count
func le16(_ value: Int) -> [UInt8] { [UInt8(value & 0xff), UInt8(value >> 8 & 0xff)] }
func le32(_ value: Int) -> [UInt8] { le16(value & 0xffff) + le16(value >> 16) }
for (size, png) in zip(sizes, images) {
    let edge = UInt8(size >= 256 ? 0 : size)
    ico.append(contentsOf: [edge, edge, 0, 0] + le16(1) + le16(32) + le32(png.count) + le32(offset))
    offset += png.count
}
images.forEach { ico.append($0) }
write(ico, sharedDir.appendingPathComponent("aiasor.ico"))

// 4. Büyük PNG (README, DMG arka planı).
write(render(1024, macIcon), sharedDir.appendingPathComponent("aiasor-1024.png"))
// 5. DMG arka planı: sürükle oku ve "Açılmazsa" kartı. Simgeler (uygulama ve Uygulamalar) Finder'da
//    x=170 ve x=490'a, y=170'e yerleşir (paketle.command); burada yalnızca ok ve yazılar çizilir.
func dmgBackground(_ scale: CGFloat) -> Data {
    let width = 660 * scale, height = 400 * scale
    let bitmap = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: Int(width), pixelsHigh: Int(height),
                                  bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false,
                                  colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
    bitmap.size = NSSize(width: 660, height: 400)
    NSGraphicsContext.saveGraphicsState()
    NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: bitmap)
    NSColor(srgbRed: 0.965, green: 0.965, blue: 0.97, alpha: 1).setFill()
    NSRect(x: 0, y: 0, width: 660, height: 400).fill()
    func text(_ string: String, _ size: CGFloat, _ weight: NSFont.Weight, _ color: NSColor, _ rect: NSRect,
              _ alignment: NSTextAlignment = .center) {
        let style = NSMutableParagraphStyle()
        style.alignment = alignment
        style.lineSpacing = 2
        string.draw(in: rect, withAttributes: [.font: NSFont.systemFont(ofSize: size, weight: weight),
                                               .foregroundColor: color, .paragraphStyle: style])
    }
    text("AI’a Sor’u Uygulamalar klasörüne sürükle", 17, .semibold, .black, NSRect(x: 0, y: 340, width: 660, height: 26))
    text("Drag AI’a Sor to Applications", 12, .regular, NSColor(white: 0.45, alpha: 1), NSRect(x: 0, y: 320, width: 660, height: 18))
    // Ok: iki simgenin arası (y=230: Finder'daki 170'in alttan karşılığı).
    let arrow = NSBezierPath()
    arrow.lineWidth = 3
    arrow.lineCapStyle = .round
    arrow.lineJoinStyle = .round
    arrow.move(to: NSPoint(x: 270, y: 230))
    arrow.line(to: NSPoint(x: 390, y: 230))
    arrow.move(to: NSPoint(x: 376, y: 242))
    arrow.line(to: NSPoint(x: 392, y: 230))
    arrow.line(to: NSPoint(x: 376, y: 218))
    NSColor(white: 0.55, alpha: 1).setStroke()
    arrow.stroke()
    // Açılmazsa kartı.
    let card = NSRect(x: 30, y: 22, width: 600, height: 92)
    NSColor.white.setFill()
    NSBezierPath(roundedRect: card, xRadius: 12, yRadius: 12).fill()
    NSColor(white: 0.85, alpha: 1).setStroke()
    NSBezierPath(roundedRect: card.insetBy(dx: 0.5, dy: 0.5), xRadius: 12, yRadius: 12).stroke()
    text("İlk açılışta “doğrulanamadı” uyarısı çıkarsa", 13, .semibold, .black,
         NSRect(x: 50, y: 84, width: 560, height: 20), .left)
    text("Uyarıyı kapat › Sistem Ayarları › Gizlilik ve Güvenlik › en altta “Yine de Aç”. (macOS 14’te: sağ tık › Aç.) Uygulama imzasız olduğu için bir kez gerekir; kaynak kodu GitHub’da açık.",
         11.5, .regular, NSColor(white: 0.25, alpha: 1), NSRect(x: 50, y: 30, width: 560, height: 52), .left)
    NSGraphicsContext.restoreGraphicsState()
    return bitmap.tiffRepresentation(using: .lzw, factor: 0)!
}
let background1 = FileManager.default.temporaryDirectory.appendingPathComponent("dmg-1x-\(UUID().uuidString).tiff")
let background2 = FileManager.default.temporaryDirectory.appendingPathComponent("dmg-2x-\(UUID().uuidString).tiff")
write(dmgBackground(1), background1)
write(dmgBackground(2), background2)
let tiffutil = Process()
tiffutil.executableURL = URL(fileURLWithPath: "/usr/bin/tiffutil")
tiffutil.arguments = ["-cathidpicheck", background1.path, background2.path, "-out",
                      macDir.appendingPathComponent("dmg-arka-plan.tiff").path]
tiffutil.standardError = FileHandle.nullDevice
try! tiffutil.run()
tiffutil.waitUntilExit()
try? FileManager.default.removeItem(at: background1)
try? FileManager.default.removeItem(at: background2)
print("Simgeler üretildi.")
