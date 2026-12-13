import AppKit
import Carbon.HIToolbox
import CoreGraphics
import PDFKit
import SwiftUI
import UniformTypeIdentifiers

// MARK: - Veri

private let providers = [("chatgpt", "ChatGPT"), ("gemini", "Gemini"), ("claude", "Claude")]
private let cacheDirectory = FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask)[0]
    .appendingPathComponent("local.aia-sor.panel", isDirectory: true)

struct ReasoningLevel: Codable, Identifiable, Hashable {
    let id: String
    let name: String
}

struct ProviderModel: Codable, Identifiable {
    let id: String
    let name: String
    let efforts: [ReasoningLevel]
    let defaultEffort: String
    var fastEffort: String?
    let image: Bool
}

struct CatalogFile: Codable {
    var provider: String
    var fetchedAt: Double
    var models: [ProviderModel]
    var fastModel: String
}

/// Yardımcı süreçten gelen her olay (JSON satırı).
struct HelperEvent: Decodable {
    let type: String
    var id: String?
    var provider: String?
    var text: String?
    var message: String?
    var model: String?
    var modelName: String?
    var effort: String?
    var ok: Bool?
    var error: String?
    var models: [ProviderModel]?
    var fastModel: String?
    var firstMs: Int?
    var totalMs: Int?
    var accounts: [AccountState]?
}

private func linksJSON(_ links: [[String]]) -> String {
    guard !links.isEmpty, let data = try? JSONSerialization.data(withJSONObject: links) else { return "" }
    return String(decoding: data, as: UTF8.self)
}

/// Açık sohbete sonradan eklenen sayfa, metin ya da görsel (bir sonraki soruyla gider).
/// PDF'in kendisi: diskteki dosyanın yolu ya da tarayıcıdan indirilen ham bayt (yeniden kodlanmaz).
enum PDFSource {
    case file(URL)
    case bytes(Data)
    var kilobytes: Int {
        switch self {
        case .file(let url): return ((try? url.resourceValues(forKeys: [.fileSizeKey]).fileSize) ?? 0) / 1024
        case .bytes(let data): return data.count / 1024
        }
    }
}

/// Küçük önizleme: bir kez küçültülüp saklanır; her çizimde görsel yeniden açılmaz.
func thumbnail(_ data: Data, side: CGFloat = 120) -> NSImage? {
    guard let source = CGImageSourceCreateWithData(data as CFData, nil),
          let image = CGImageSourceCreateThumbnailAtIndex(source, 0, [
              kCGImageSourceCreateThumbnailFromImageAlways: true,
              kCGImageSourceThumbnailMaxPixelSize: side,
              kCGImageSourceCreateThumbnailWithTransform: true] as CFDictionary) else { return nil }
    return NSImage(cgImage: image, size: NSSize(width: image.width, height: image.height))
}

struct Attachment: Identifiable {
    let id = UUID()
    var title: String
    var text = ""
    var image: Data?
    var links: [[String]] = []
    var visuals: [Data] = []   // eklenen sayfanın/PDF'in görselleri
    var thumb: NSImage?
}

struct Entry: Identifiable {
    let id = UUID()
    let question: String
    var answer = ""
    var configuration: String
    var finished = false
    var attachments: [Attachment] = []
    var status = ""           // ör. "Bağlantı açılıyor: …"
    var opened: [String] = [] // bu cevap için açılan bağlantılar
    var parts: [MessagePart] = []  // soru, alıntılar yazıldığı yerde (sohbette aynı sırayla gösterilir)
    var prompt = ""           // modele giden soru (geçmiş için); boşsa question
}

// MARK: - Açık sayfa / belge okuma (⌃⌥D)

/// Öndeki pencerenin içeriği: tarayıcıda sayfanın tüm metni ve bağlantıları, PDF/dosyada belgenin metni.
/// Metin yoksa görseller (taranmış PDF sayfaları, görsel dosyaları ya da pencerenin görüntüsü).
struct PageContent: Sendable {
    var title = ""
    var address = ""
    var text = ""
    var links: [[String]] = []   // [bağlantı metni, adres]
    var images: [Data] = []      // içerik görüntüden ibaretse (pencere görüntüsü, görsel dosyası)
    var visuals: [Data] = []     // ek görseller: PDF'in görselli sayfaları, sayfadaki görseller, görünen kısım
    var pdf: PDFSource?          // PDF dosyasının kendisi (Claude doğrudan okur); kopyalanmaz, yeniden kodlanmaz
    var notice = ""
    var route = ""               // ölçüm kaydı için (içerik yazılmaz)
}

private final class DataBox: @unchecked Sendable {
    var data = Data()
}

enum PageReader {
    static let maxCharacters = 150_000
    static let maxLinks = 300
    static let maxPageImages = 4      // görselli PDF sayfası (hız: her görsel ilk cevabı geciktirir)
    static let maxScannedPages = 6    // taranmış PDF'te ilk sayfalar
    static let maxWebImages = 4
    private static let separator = "\u{1F}"
    private static let jsOff = "§JS-KAPALI§"
    static let safari: Set<String> = ["com.apple.Safari", "com.apple.SafariTechnologyPreview"]
    static let chromium: Set<String> = ["com.google.Chrome", "com.google.Chrome.beta", "com.brave.Browser",
                                        "com.microsoft.edgemac", "company.thebrowser.Browser",
                                        "com.vivaldi.Vivaldi", "com.operasoftware.Opera"]
    static let acrobat: Set<String> = ["com.adobe.Acrobat.Pro", "com.adobe.Reader"]
    private static let documentExtensions = "pdf|docx?|rtfd?|txt|md|markdown|csv|html?|odt|pages|key|numbers|png|jpe?g|heic|gif|tiff?|webp"

    enum ScriptError: Error {
        case notAllowed
        case failed(String)
    }

    /// Arka plan kuyruğunda çağrılır: AppleScript, dosya okuma ve ekran görüntüsü ana iş parçacığını bekletmez.
    static func read(bundleID: String, pid: pid_t, appName: String) -> PageContent {
        var page = PageContent()
        var fallback = ""
        var files: [URL] = []
        var webExtras: (images: [[String]], buttons: [String])?
        do {
            if safari.contains(bundleID) {
                page.route = "safari"
                // "text" sayfanın tüm metni, "source" HTML'i (bağlantılar için); JavaScript izni gerekmez.
                let parts = try run("""
                    tell application id "\(bundleID)"
                        set d to front document
                        set u to ""
                        set x to ""
                        set h to ""
                        try
                            set u to URL of d
                        end try
                        try
                            set x to text of d
                        end try
                        try
                            set h to source of d
                        end try
                        return u & (character id 31) & (name of d) & (character id 31) & x & (character id 31) & h
                    end tell
                    """).components(separatedBy: separator)
                page.address = parts.first ?? ""
                page.title = parts.count > 1 ? parts[1] : ""
                page.text = parts.count > 2 ? parts[2] : ""
                if parts.count > 3, let base = URL(string: page.address) {
                    let html = parts[3...].joined(separator: separator)
                    page.links = links(inHTML: html, base: base)
                    webExtras = (images(inHTML: html, base: base), buttons(inHTML: html))
                }
            } else if chromium.contains(bundleID) {
                page.route = "chromium"
                let script = "JSON.stringify({t: document.body ? document.body.innerText : '', l: Array.from(document.links).slice(0, 600).map(function (a) { return [(a.innerText || a.title || '').trim().slice(0, 100), a.href]; }), i: Array.from(document.images).filter(function (m) { return m.naturalWidth >= 400 && m.naturalHeight >= 250; }).slice(0, 40).map(function (m) { return [(m.alt || '').slice(0, 120), m.currentSrc || m.src]; }), b: Array.from(document.querySelectorAll('button, [role=button], input[type=submit], input[type=button]')).slice(0, 150).map(function (e) { return (e.innerText || e.value || e.getAttribute('aria-label') || '').trim().slice(0, 60); }).filter(function (x) { return x; })})"
                let parts = try run("""
                    tell application id "\(bundleID)"
                        set t to active tab of front window
                        set x to ""
                        try
                            set x to execute t javascript "\(script)"
                        on error
                            set x to "\(jsOff)"
                        end try
                        return (URL of t) & (character id 31) & (title of t) & (character id 31) & x
                    end tell
                    """).components(separatedBy: separator)
                page.address = parts.first ?? ""
                page.title = parts.count > 1 ? parts[1] : ""
                let payload = parts.dropFirst(2).joined(separator: separator)
                if payload == jsOff {
                    fallback = "Sayfanın tamamı ve bağlantıları için \(appName)’da Görünüm › Geliştirici › “Apple Events’ten JavaScript’e İzin Ver”i aç. Şimdilik yalnızca görünen kısım soruluyor."
                } else if let data = payload.data(using: .utf8),
                          let object = try? JSONSerialization.jsonObject(with: data) as? [String: Any] {
                    page.text = object["t"] as? String ?? ""
                    page.links = (object["l"] as? [[String]] ?? []).filter { $0.count == 2 }
                    webExtras = ((object["i"] as? [[String]] ?? []).filter { $0.count == 2 }, object["b"] as? [String] ?? [])
                }
            } else if bundleID == "com.apple.finder" {
                page.route = "finder"
                // Seçili dosyalar (Hızlı Bakış'ta açık olan da seçilidir).
                let paths = try run("""
                    tell application id "com.apple.finder"
                        set out to ""
                        repeat with f in (selection as alias list)
                            set out to out & (POSIX path of f) & (character id 31)
                        end repeat
                        return out
                    end tell
                    """).components(separatedBy: separator).filter { !$0.isEmpty }
                files = paths.map { URL(fileURLWithPath: $0) }
            } else if acrobat.contains(bundleID) {
                page.route = "acrobat"
                let parts = try run("""
                    tell application id "\(bundleID)"
                        set p to ""
                        set n to ""
                        try
                            set p to POSIX path of (file alias of active doc as alias)
                        end try
                        if p is "" then
                            try
                                set p to POSIX path of (file alias of document 1 as alias)
                            end try
                        end if
                        try
                            set n to name of active doc
                        end try
                        return p & (character id 31) & n
                    end tell
                    """).components(separatedBy: separator)
                if let path = parts.first, !path.isEmpty { files = [URL(fileURLWithPath: path)] }
                page.title = parts.count > 1 ? parts[1] : ""
            } else if bundleID == "com.apple.Preview" {
                page.route = "preview"
                let path = try run("""
                    tell application id "com.apple.Preview" to return path of front document
                    """)
                if !path.isEmpty { files = [URL(fileURLWithPath: path)] }
            }
        } catch ScriptError.notAllowed {
            fallback = "Okumak için Sistem Ayarları › Gizlilik ve Güvenlik › Otomasyon’da AI’a Sor altındaki \(appName)’i aç. Şimdilik yalnızca görünen kısım soruluyor."
            page.route += "-izin-yok"
        } catch {
            page.route += "-hata"
        }
        // Betikle dosya bulunamadıysa: pencere başlığındaki dosya adını Spotlight'ta ara (Acrobat, Önizleme,
        // Hızlı Bakış, Word, Pages…). Başlık, Ekran Kaydı izniyle okunur.
        if files.isEmpty, page.text.isEmpty, !safari.contains(bundleID), !chromium.contains(bundleID),
           let file = fileFromWindowTitle(pid: pid) {
            files = [file]
            page.route += "+baslik"
            fallback = ""
        }
        if !files.isEmpty {
            read(files: files, into: &page)
        }
        // Tarayıcıda PDF: adres .pdf ise ya da sayfanın metni boşsa (uzantısız PDF adresleri).
        if files.isEmpty, let url = URL(string: page.address),
           url.pathExtension.lowercased() == "pdf" || page.text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
           let (document, raw) = pdfDocument(url) {
            readPDF(document, into: &page)
            if page.pdf != nil { page.pdf = raw.flatMap { $0.count <= 20 * 1024 * 1024 ? .bytes($0) : nil } }
            page.route += "+pdf"
        }
        page.text = tidy(page.text)
        // Web: sayfanın şu an görünen kısmı + sayfadaki büyük görseller (infografik, şekil) + buton adları.
        if let extras = webExtras, !page.text.isEmpty {
            var described: [String] = []
            if let screen = windowImage(pid: pid) {
                page.visuals.append(screen)
                described.append("\(described.count + 1)) Tarayıcı penceresinin şu an görünen kısmı")
            }
            for (alt, url, data) in download(images: extras.images) {
                page.visuals.append(data)
                described.append("\(described.count + 1)) Sayfadaki görsel\(alt.isEmpty ? "" : ": \(alt)") — \(url)")
            }
            let names = Array(NSOrderedSet(array: extras.buttons.map { $0.replacingOccurrences(of: "\n", with: " ") })
                .compactMap { $0 as? String }.prefix(80))
            if !names.isEmpty { page.text += "\n\nSayfadaki butonlar: " + names.joined(separator: " · ") }
            if !described.isEmpty { page.text += "\n\nEkteki görseller (sırayla):\n" + described.joined(separator: "\n") }
            page.route += "+gorsel\(page.visuals.count)"
        }
        if page.title.isEmpty { page.title = appName }
        if page.links.count > maxLinks { page.links = Array(page.links.prefix(maxLinks)) }
        if page.text.isEmpty && page.images.isEmpty && page.visuals.isEmpty {
            if let image = windowImage(pid: pid) { page.images = [image] }
            page.route += "+ekran"
            page.notice = !fallback.isEmpty ? fallback
                : page.images.isEmpty ? "Bu pencerenin içeriği okunamadı."
                : "Bu pencerenin metni okunamadı; görünen kısmın görüntüsü soruluyor."
        } else if page.text.count > maxCharacters {
            page.text = String(page.text.prefix(maxCharacters)) + "\n…(belgenin geri kalanı kesildi)"
            page.notice = "Belge uzun; ilk \(maxCharacters / 1000) bin karakteri soruluyor."
        }
        return page
    }

    /// Dosyaları okur: PDF (metin + bağlantılar; taranmışsa sayfa görüntüleri), görsel, Word/RTF/HTML/metin.
    static func read(files: [URL], into page: inout PageContent) {
        var parts: [String] = []
        for file in files.prefix(10) {
            let type = UTType(filenameExtension: file.pathExtension.lowercased())
            if page.title.isEmpty || files.count > 1 {
                page.title = files.count > 1 ? "\(files.count) dosya" : file.lastPathComponent
            }
            if page.address.isEmpty && files.count == 1 { page.address = file.absoluteString }
            if type?.conforms(to: .pdf) == true, let document = PDFDocument(url: file) {
                var single = PageContent()
                readPDF(document, into: &single)
                page.links += single.links
                page.visuals += single.visuals
                if files.count == 1 { page.pdf = single.pdf }
                if !single.notice.isEmpty { page.notice = single.notice }
                if !single.text.isEmpty {
                    parts.append(files.count > 1 ? "Dosya: \(file.lastPathComponent)\n\(single.text)" : single.text)
                }
            } else if type?.conforms(to: .image) == true, let data = try? Data(contentsOf: file) {
                page.images.append(data)
            } else if let text = documentText(file), !text.isEmpty {
                parts.append(files.count > 1 ? "Dosya: \(file.lastPathComponent)\n\(text)" : text)
            }
        }
        if !parts.isEmpty { page.text = parts.joined(separator: "\n\n---\n\n") }
    }

    /// PDF metni + içindeki bağlantılar (bağlantı açıklamaları ve metindeki adresler, ör. kaynakça).
    /// Metin yoksa (taranmış belge) ilk sayfalar görüntü olarak eklenir.
    private static func readPDF(_ document: PDFDocument, into page: inout PageContent) {
        page.text = fastText(document)
        if let title = document.documentAttributes?[PDFDocumentAttribute.titleAttribute] as? String,
           !title.isEmpty, page.title.isEmpty {
            page.title = title
        }
        var found: [[String]] = []
        for index in 0..<min(document.pageCount, 500) {
            for annotation in document.page(at: index)?.annotations ?? [] {
                if let url = annotation.url, ["http", "https"].contains(url.scheme?.lowercased() ?? "") {
                    found.append([annotation.contents ?? "", url.absoluteString])
                }
            }
        }
        if let detector = try? NSDataDetector(types: NSTextCheckingResult.CheckingType.link.rawValue) {
            let text = page.text
            for match in detector.matches(in: text, range: NSRange(text.startIndex..., in: text)).prefix(maxLinks) {
                if let url = match.url, ["http", "https"].contains(url.scheme?.lowercased() ?? "") {
                    found.append(["", url.absoluteString])
                }
            }
        }
        page.links += found
        // Dosyanın kendisi: Claude PDF'i görselleri ve düzeniyle doğrudan okur (en fazla 100 sayfa, 20 MB).
        // Yalnızca yolu gönderilir; dosya kopyalanmaz (indirilen PDF'te ham bayt sonradan eklenir).
        if document.pageCount <= 100 {
            if let url = document.documentURL, url.isFileURL {
                let size = (try? url.resourceValues(forKeys: [.fileSizeKey]).fileSize) ?? .max
                if size <= 20 * 1024 * 1024 { page.pdf = .file(url) }
            } else {
                page.pdf = .bytes(Data())  // yer tutucu: çağıran ham baytı koyar
            }
        }
        // Diğer sağlayıcılar için: görsel/şekil içeren sayfalar görüntü olarak (metinsiz PDF'te ilk sayfalar).
        let scanned = page.text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        let indexes = scanned ? Array(0..<min(document.pageCount, maxScannedPages)) : visualPages(document)
        for index in indexes {
            guard let pdfPage = document.page(at: index) else { continue }
            let bounds = pdfPage.bounds(for: .mediaBox)
            let scale = 1024 / max(bounds.width, bounds.height, 1)
            let image = pdfPage.thumbnail(of: NSSize(width: bounds.width * scale, height: bounds.height * scale),
                                          for: .mediaBox)
            if let cgImage = image.cgImage(forProposedRect: nil, context: nil, hints: nil),
               let jpeg = NSBitmapImageRep(cgImage: cgImage)
                .representation(using: .jpeg, properties: [.compressionFactor: 0.7]) {
                page.visuals.append(jpeg)
            }
        }
        if scanned && !page.visuals.isEmpty {
            page.text = "(PDF taranmış; metin katmanı yok. Sayfalar ekte görüntü olarak.)"
            page.notice = "PDF taranmış görünüyor; ilk \(page.visuals.count) sayfası görüntü olarak soruluyor."
        } else if !indexes.isEmpty {
            page.text += "\n\nEkteki görseller: PDF'in şu sayfaları: " + indexes.map { String($0 + 1) }.joined(separator: ", ")
        }
    }

    /// PDF metni sayfa sayfa, paralel çıkarılır (her iş parçacığı kendi belge kopyasıyla; PDFKit güvenli).
    /// 57 sayfalık PDF'te 1,9 sn → 0,55 sn. Kısa PDF'te tek parça okunur.
    private static func fastText(_ document: PDFDocument) -> String {
        let count = document.pageCount
        guard count >= 8 else { return document.string ?? "" }
        let url = document.documentURL
        let data = url == nil ? document.dataRepresentation() : nil
        let workers = min(max(ProcessInfo.processInfo.activeProcessorCount - 2, 2), 6)
        final class Parts: @unchecked Sendable {
            var items: [String]
            let lock = NSLock()
            init(_ count: Int) { items = Array(repeating: "", count: count) }
        }
        let parts = Parts(count)
        DispatchQueue.concurrentPerform(iterations: workers) { worker in
            guard let copy = url.flatMap({ PDFDocument(url: $0) }) ?? data.flatMap({ PDFDocument(data: $0) }) else { return }
            for index in stride(from: worker, to: count, by: workers) {
                let text = copy.page(at: index)?.string ?? ""
                parts.lock.lock()
                parts.items[index] = text
                parts.lock.unlock()
            }
        }
        let joined = parts.items.joined(separator: "\n")
        return joined.isEmpty ? (document.string ?? "") : joined
    }

    /// Görsel (resim) ya da şekil/tablo başlığı içeren sayfalar; en fazla maxPageImages.
    private static func visualPages(_ document: PDFDocument) -> [Int] {
        let caption = try? NSRegularExpression(pattern: "(?i)\\b(fig(ure)?\\.?|şekil|grafik|tablo|table|chart|görsel)\\s*\\d")
        var result: [Int] = []
        // 1) Gerçek görsel içeren sayfalar (sayfa metni çıkarılmaz; hızlı).
        for index in 0..<document.pageCount where result.count < maxPageImages {
            guard let dictionary = document.page(at: index)?.pageRef?.dictionary else { continue }
            var resources: CGPDFDictionaryRef?
            if CGPDFDictionaryGetDictionary(dictionary, "Resources", &resources), let resources,
               hasImage(resources, depth: 0) {
                result.append(index)
            }
        }
        // 2) Görsel yoksa: şekil/tablo başlığı olan sayfalar (vektör grafikler), ilk 40 sayfada.
        if result.isEmpty, let caption {
            for index in 0..<min(document.pageCount, 40) where result.count < maxPageImages {
                if let text = document.page(at: index)?.string,
                   caption.firstMatch(in: text, range: NSRange(text.startIndex..., in: text)) != nil {
                    result.append(index)
                }
            }
        }
        return result
    }

    private static func hasImage(_ resources: CGPDFDictionaryRef, depth: Int) -> Bool {
        var objects: CGPDFDictionaryRef?
        guard depth < 3, CGPDFDictionaryGetDictionary(resources, "XObject", &objects), let objects else { return false }
        var found = false
        CGPDFDictionaryApplyBlock(objects, { _, object, _ in
            var stream: CGPDFStreamRef?
            guard CGPDFObjectGetValue(object, .stream, &stream), let stream,
                  let dictionary = CGPDFStreamGetDictionary(stream) else { return true }
            var subtype: UnsafePointer<CChar>?
            guard CGPDFDictionaryGetName(dictionary, "Subtype", &subtype), let subtype else { return true }
            switch String(cString: subtype) {
            case "Image":
                var width: CGPDFInteger = 0, height: CGPDFInteger = 0
                CGPDFDictionaryGetInteger(dictionary, "Width", &width)
                CGPDFDictionaryGetInteger(dictionary, "Height", &height)
                if width >= 150 && height >= 150 { found = true }  // küçük logo/simgeler sayılmaz
            case "Form":
                var inner: CGPDFDictionaryRef?
                if CGPDFDictionaryGetDictionary(dictionary, "Resources", &inner), let inner,
                   hasImage(inner, depth: depth + 1) {
                    found = true
                }
            default:
                break
            }
            return !found
        }, nil)
        return found
    }

    /// Sayfadaki görseller (HTML): [alt, adres]. Küçük simgeler indirildikten sonra elenir.
    static func images(inHTML html: String, base: URL) -> [[String]] {
        guard let tag = try? NSRegularExpression(pattern: "<img\\b[^>]*>", options: .caseInsensitive) else { return [] }
        let source = html as NSString
        var result: [[String]] = []
        var seen = Set<String>()
        for match in tag.matches(in: html, range: NSRange(location: 0, length: source.length)) {
            let element = source.substring(with: match.range)
            func attribute(_ name: String) -> String? {
                guard let pattern = try? NSRegularExpression(pattern: "\\b\(name)\\s*=\\s*([\"'])(.*?)\\1",
                                                             options: [.caseInsensitive, .dotMatchesLineSeparators]),
                      let found = pattern.firstMatch(in: element, range: NSRange(element.startIndex..., in: element)),
                      let range = Range(found.range(at: 2), in: element) else { return nil }
                return String(element[range]).replacingOccurrences(of: "&amp;", with: "&")
            }
            // srcset'te en büyük aday; yoksa data-src / src.
            var candidate = attribute("srcset").flatMap { set in
                set.split(separator: ",").last.map { String($0).trimmingCharacters(in: .whitespaces).split(separator: " ").first.map(String.init) ?? "" }
            } ?? ""
            if candidate.isEmpty { candidate = attribute("data-src") ?? attribute("src") ?? "" }
            guard !candidate.isEmpty, !candidate.hasPrefix("data:"), !candidate.lowercased().hasSuffix(".svg"),
                  let url = URL(string: candidate, relativeTo: base)?.absoluteURL,
                  ["http", "https"].contains(url.scheme?.lowercased() ?? ""),
                  seen.insert(url.absoluteString).inserted else { continue }
            result.append([String((attribute("alt") ?? "").prefix(120)), url.absoluteString])
            if result.count >= 40 { break }
        }
        return result
    }

    static func buttons(inHTML html: String) -> [String] {
        guard let pattern = try? NSRegularExpression(
            pattern: "<button\\b[^>]*>(.*?)</button>|<input\\b[^>]*type\\s*=\\s*[\"'](?:submit|button)[\"'][^>]*value\\s*=\\s*[\"']([^\"']*)[\"']",
            options: [.caseInsensitive, .dotMatchesLineSeparators]) else { return [] }
        let source = html as NSString
        var result: [String] = []
        for match in pattern.matches(in: html, range: NSRange(location: 0, length: source.length)).prefix(300) {
            for group in [1, 2] where match.range(at: group).location != NSNotFound {
                let label = source.substring(with: match.range(at: group))
                    .replacingOccurrences(of: "<[^>]+>", with: " ", options: .regularExpression)
                    .replacingOccurrences(of: "\\s+", with: " ", options: .regularExpression)
                    .trimmingCharacters(in: .whitespaces)
                if !label.isEmpty { result.append(String(label.prefix(60))) }
            }
        }
        return result
    }

    /// Görselleri paralel indirir (her biri en fazla 8 sn, 6 MB); en az 400×250 piksel olan en büyük
    /// maxWebImages görsel sayfadaki sırasıyla döner. Çerez yok; yerel ağ adresleri açılmaz (SafeFetch).
    private static func download(images: [[String]]) -> [(String, String, Data)] {
        final class Results: @unchecked Sendable {
            var items: [Int: (String, String, Data, Int)] = [:]
            let lock = NSLock()
        }
        let results = Results(), group = DispatchGroup()
        for (index, item) in images.prefix(40).enumerated() {
            guard let url = URL(string: item[1]) else { continue }
            group.enter()
            var request = URLRequest(url: url, timeoutInterval: 4)
            request.setValue("image/*", forHTTPHeaderField: "Accept")
            SafeFetch.shared.get(request, limit: 6 * 1024 * 1024) { data, _ in
                defer { group.leave() }
                guard let data, let bitmap = NSBitmapImageRep(data: data),
                      bitmap.pixelsWide >= 400, bitmap.pixelsHigh >= 250 else { return }
                results.lock.lock()
                results.items[index] = (item[0], item[1], data, bitmap.pixelsWide * bitmap.pixelsHigh)
                results.lock.unlock()
            }
        }
        _ = group.wait(timeout: .now() + 4)  // yavaş görseller beklenmez
        results.lock.lock()
        let items = results.items
        results.lock.unlock()
        let largest = items.sorted { $0.value.3 > $1.value.3 }.prefix(maxWebImages).map(\.key)
        return largest.sorted().compactMap { items[$0] }.map { ($0.0, $0.1, $0.2) }
    }

    private static func documentText(_ file: URL) -> String? {
        if let attributed = try? NSAttributedString(url: file, options: [:], documentAttributes: nil) {
            return attributed.string
        }
        return try? String(contentsOf: file, encoding: .utf8)
    }

    /// Bağlantılar (HTML'den): <a href="…">metin</a>. Göreli adresler sayfa adresine göre çözülür.
    static func links(inHTML html: String, base: URL) -> [[String]] {
        guard let pattern = try? NSRegularExpression(
            pattern: "<a\\b[^>]*?\\bhref\\s*=\\s*([\"'])(.*?)\\1[^>]*>(.*?)</a>",
            options: [.caseInsensitive, .dotMatchesLineSeparators]) else { return [] }
        var result: [[String]] = []
        var seen = Set<String>()
        let source = html as NSString
        for match in pattern.matches(in: html, range: NSRange(location: 0, length: source.length)) {
            let href = source.substring(with: match.range(at: 2))
                .replacingOccurrences(of: "&amp;", with: "&")
            guard !href.hasPrefix("#"), !href.lowercased().hasPrefix("javascript:"),
                  let url = URL(string: href, relativeTo: base)?.absoluteURL,
                  ["http", "https"].contains(url.scheme?.lowercased() ?? "") else { continue }
            let address = url.absoluteString
            guard seen.insert(address).inserted else { continue }
            let label = source.substring(with: match.range(at: 3))
                .replacingOccurrences(of: "<[^>]+>", with: " ", options: .regularExpression)
                .replacingOccurrences(of: "&amp;", with: "&").replacingOccurrences(of: "&nbsp;", with: " ")
                .replacingOccurrences(of: "\\s+", with: " ", options: .regularExpression)
                .trimmingCharacters(in: .whitespaces)
            result.append([String(label.prefix(100)), address])
            if result.count >= maxLinks * 2 { break }
        }
        return result
    }

    /// Öndeki pencerenin başlığındaki dosya adını Spotlight'ta arar; en son açılan eşleşmeyi döndürür.
    private static func fileFromWindowTitle(pid: pid_t) -> URL? {
        guard let window = frontWindow(pid: pid), let title = window[kCGWindowName as String] as? String,
              !title.isEmpty,
              let pattern = try? NSRegularExpression(pattern: "([^/:\\n]+?\\.(\(documentExtensions)))\\b",
                                                     options: .caseInsensitive),
              let match = pattern.firstMatch(in: title, range: NSRange(title.startIndex..., in: title)),
              let range = Range(match.range(at: 1), in: title) else { return nil }
        let name = title[range].trimmingCharacters(in: .whitespaces)
        let escaped = name.replacingOccurrences(of: "\\", with: "\\\\").replacingOccurrences(of: "\"", with: "\\\"")
        let search = Process()
        search.executableURL = URL(fileURLWithPath: "/usr/bin/mdfind")
        search.arguments = ["kMDItemFSName == \"\(escaped)\""]
        let output = Pipe()
        search.standardOutput = output
        search.standardError = FileHandle.nullDevice
        guard (try? search.run()) != nil else { return nil }
        let data = output.fileHandleForReading.readDataToEndOfFile()
        search.waitUntilExit()
        let candidates = String(decoding: data, as: UTF8.self).split(separator: "\n").map { URL(fileURLWithPath: String($0)) }
        return candidates.max { a, b in
            let first = (try? a.resourceValues(forKeys: [.contentAccessDateKey]).contentAccessDate) ?? .distantPast
            let second = (try? b.resourceValues(forKeys: [.contentAccessDateKey]).contentAccessDate) ?? .distantPast
            return first < second
        }
    }

    private static func frontWindow(pid: pid_t) -> [String: Any]? {
        let list = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements],
                                              kCGNullWindowID) as? [[String: Any]] ?? []
        return list.first {
            ($0[kCGWindowOwnerPID as String] as? Int).map(pid_t.init) == pid
                && ($0[kCGWindowLayer as String] as? Int) == 0
        }
    }

    /// osascript ayrı süreçte çalışır: zaman aşımı uygulanabilir. İzin sorusu (Otomasyon) ilk kullanımda çıkar.
    private static func run(_ source: String, timeout: TimeInterval = 30) throws -> String {
        let process = Process()
        process.executableURL = URL(fileURLWithPath: "/usr/bin/osascript")
        process.arguments = ["-e", source]
        let output = Pipe(), errors = Pipe()
        process.standardOutput = output
        process.standardError = errors
        try process.run()
        let box = DataBox(), group = DispatchGroup()
        group.enter()
        DispatchQueue.global().async {
            box.data = output.fileHandleForReading.readDataToEndOfFile()
            group.leave()
        }
        if group.wait(timeout: .now() + timeout) == .timedOut {
            process.terminate()
            throw ScriptError.failed("zaman aşımı")
        }
        process.waitUntilExit()
        let message = String(decoding: errors.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self)
        guard process.terminationStatus == 0 else {
            if message.contains("-1743") { throw ScriptError.notAllowed }
            throw ScriptError.failed(message)
        }
        var text = String(decoding: box.data, as: UTF8.self)
        if text.hasSuffix("\n") { text.removeLast() }
        return text
    }

    /// Yerel dosya doğrudan; web adresi ise indirilir (yalnızca PDF ise kullanılır, en fazla 60 MB; yerel ağ adresi açılmaz).
    private static func pdfDocument(_ url: URL) -> (PDFDocument, Data?)? {
        if url.isFileURL { return PDFDocument(url: url).map { ($0, nil) } }
        guard ["http", "https"].contains(url.scheme?.lowercased() ?? "") else { return nil }
        var request = URLRequest(url: url, timeoutInterval: 20)
        request.setValue("application/pdf,*/*;q=0.5", forHTTPHeaderField: "Accept")
        let box = DataBox(), done = DispatchSemaphore(value: 0)
        SafeFetch.shared.get(request, limit: 60 * 1024 * 1024) { data, response in
            let type = (response as? HTTPURLResponse)?.mimeType?.lowercased() ?? ""
            if let data, type.contains("pdf") || data.starts(with: Data("%PDF".utf8)) {
                box.data = data
            }
            done.signal()
        }
        _ = done.wait(timeout: .now() + 25)
        guard !box.data.isEmpty, let document = PDFDocument(data: box.data) else { return nil }
        return (document, box.data)
    }

    private static func tidy(_ text: String) -> String {
        text.replacingOccurrences(of: "\r\n?", with: "\n", options: .regularExpression)
            .replacingOccurrences(of: "[ \t\u{00A0}]+", with: " ", options: .regularExpression)
            .replacingOccurrences(of: " *\n *", with: "\n", options: .regularExpression)
            .replacingOccurrences(of: "\n{3,}", with: "\n\n", options: .regularExpression)
            .trimmingCharacters(in: .whitespacesAndNewlines)
    }

    /// Uygulamanın en öndeki penceresi (Ekran Kaydı izniyle).
    private static func windowImage(pid: pid_t) -> Data? {
        guard CGPreflightScreenCaptureAccess(), let window = frontWindow(pid: pid),
              let number = window[kCGWindowNumber as String] as? Int else { return nil }
        let path = FileManager.default.temporaryDirectory.appendingPathComponent("\(UUID().uuidString).png")
        defer { try? FileManager.default.removeItem(at: path) }
        let capture = Process()
        capture.executableURL = URL(fileURLWithPath: "/usr/sbin/screencapture")
        capture.arguments = ["-x", "-o", "-l", String(number), path.path]
        guard (try? capture.run()) != nil else { return nil }
        capture.waitUntilExit()
        return try? Data(contentsOf: path)
    }
}

// MARK: - Güvenli indirme (yerel ağ koruması)

/// Sayfadan gelen adresler (görseller, PDF) yalnızca http/https ve yalnızca genel internet adresleriyle açılır.
/// Böylece kötü niyetli bir sayfa uygulamayı modeme, yazıcıya ya da bu Mac'teki servislere yönlendiremez.
/// Denetim dört yerde: adın kendisi, DNS'in döndürdüğü her adres, her yönlendirme ve bağlanılan gerçek adres.
enum NetGuard {
    private static let localSuffixes = [".local", ".localhost", ".localdomain", ".internal", ".intranet", ".lan",
                                        ".home", ".home.arpa", ".corp", ".private"]
    /// Yalnızca komut satırı testi (--net-fetch … --test-origin 127.0.0.1:PORT): yönlendirme denetimini ağsız
    /// denemek için tek bir yerel sunucuya izin verir. Uygulamanın kendisi bunu hiç ayarlamaz.
    nonisolated(unsafe) static var testOrigin: String?

    static func isPublic(ipv4 b: [UInt8]) -> Bool {
        guard b.count == 4 else { return false }
        switch (b[0], b[1]) {
        case (0, _), (10, _), (127, _), (169, 254), (192, 168), (172, 16...31), (100, 64...127), (198, 18...19):
            return false
        case (192, 0) where b[2] == 0 || b[2] == 2, (198, 51) where b[2] == 100, (203, 0) where b[2] == 113:
            return false
        default:
            return b[0] < 224  // çok noktaya yayın ve ayrılmış blok dışarıda
        }
    }

    static func isPublic(ipv6 b: [UInt8]) -> Bool {
        guard b.count == 16 else { return false }
        let v4 = Array(b[12...15])
        if b[0..<10].allSatisfy({ $0 == 0 }) && b[10] == 0xff && b[11] == 0xff { return isPublic(ipv4: v4) }  // ::ffff:a.b.c.d
        if b[0..<12].allSatisfy({ $0 == 0 }) { return false }  // ::, ::1, ::a.b.c.d
        if b[0] == 0x00 && b[1] == 0x64 && b[2] == 0xff && b[3] == 0x9b {  // NAT64
            return b[4..<12].allSatisfy { $0 == 0 } && isPublic(ipv4: v4)
        }
        if b[0] == 0x20 && b[1] == 0x02 { return isPublic(ipv4: Array(b[2...5])) }  // 6to4
        if b[0] == 0x20 && b[1] == 0x01 && b[2] == 0x00 && b[3] == 0x00 { return false }  // Teredo
        if b[0] == 0x20 && b[1] == 0x01 && b[2] == 0x0d && b[3] == 0xb8 { return false }  // belgeleme
        return b[0] & 0xe0 == 0x20  // yalnızca küresel adresler (2000::/3); fc00::/7, fe80::/10, ff00::/8 dışarıda
    }

    static func isPublic(address text: String) -> Bool {
        let bare = text.split(separator: "%", maxSplits: 1).first.map(String.init) ?? text
        var v4 = in_addr(), v6 = in6_addr()
        if inet_pton(AF_INET, bare, &v4) == 1 { return isPublic(ipv4: withUnsafeBytes(of: &v4) { Array($0) }) }
        if inet_pton(AF_INET6, bare, &v6) == 1 { return isPublic(ipv6: withUnsafeBytes(of: &v6) { Array($0) }) }
        return false
    }

    /// Ad düzeyinde ön eleme (DNS'ten önce): localhost, .local, tek parçalı ağ içi adlar, sayısal kısaltmalar.
    static func isPublic(host raw: String?) -> Bool {
        var name = (raw ?? "").lowercased().trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
        while name.hasSuffix(".") { name.removeLast() }
        guard !name.isEmpty, name != "localhost", !localSuffixes.contains(where: { name.hasSuffix($0) }) else { return false }
        let bare = name.split(separator: "%", maxSplits: 1).first.map(String.init) ?? name
        var v4 = in_addr(), v6 = in6_addr()
        if inet_pton(AF_INET, bare, &v4) == 1 || inet_pton(AF_INET6, bare, &v6) == 1 { return isPublic(address: bare) }
        return name.contains(".") && !name.allSatisfy { $0.isNumber || $0 == "." }
    }

    /// Şema, ad ve DNS'in döndürdüğü tüm adresler genel mi? Ağ bekler; ana iş parçacığında çağrılmaz.
    static func allows(_ url: URL?) -> Bool {
        if let origin = testOrigin, let url, url.scheme == "http", "\(url.host ?? ""):\(url.port ?? 80)" == origin { return true }
        guard let url, ["http", "https"].contains(url.scheme?.lowercased() ?? ""), isPublic(host: url.host) else { return false }
        let host = (url.host ?? "").trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
        var hints = addrinfo()
        hints.ai_socktype = SOCK_STREAM
        var list: UnsafeMutablePointer<addrinfo>?
        guard getaddrinfo(host, nil, &hints, &list) == 0, let first = list else { return false }
        defer { freeaddrinfo(first) }
        var found = false
        for entry in sequence(first: first, next: { $0.pointee.ai_next }) {
            guard let address = entry.pointee.ai_addr else { continue }
            var buffer = [CChar](repeating: 0, count: Int(NI_MAXHOST))
            guard getnameinfo(address, entry.pointee.ai_addrlen, &buffer, socklen_t(buffer.count), nil, 0, NI_NUMERICHOST) == 0,
                  isPublic(address: String(cString: buffer)) else { return false }
            found = true
        }
        return found
    }
}

/// Çerezsiz, önbelleksiz indirici: önce NetGuard; her yönlendirme yeniden denetlenir, bağlanılan gerçek
/// adres (DNS yeniden bağlama saldırısına karşı) bittiğinde bir kez daha denetlenir.
final class SafeFetch: NSObject, URLSessionDataDelegate, @unchecked Sendable {
    static let shared = SafeFetch()

    private final class Job {
        let limit: Int
        let done: @Sendable (Data?, URLResponse?) -> Void
        var data = Data(), response: URLResponse?
        var blocked = false, finished = false, measured = false
        init(limit: Int, done: @escaping @Sendable (Data?, URLResponse?) -> Void) { self.limit = limit; self.done = done }
    }

    private var jobs: [Int: Job] = [:]
    private let lock = NSLock()
    private var session: URLSession!

    override private init() {
        super.init()
        let configuration = URLSessionConfiguration.ephemeral
        configuration.httpCookieAcceptPolicy = .never
        configuration.httpShouldSetCookies = false
        configuration.httpCookieStorage = nil
        configuration.urlCache = nil
        configuration.urlCredentialStorage = nil
        session = URLSession(configuration: configuration, delegate: self, delegateQueue: nil)
    }

    /// Bitince bir kez çağrılır; engellenen, hatalı ya da 2xx olmayan yanıtta veri nil.
    func get(_ request: URLRequest, limit: Int, done: @escaping @Sendable (Data?, URLResponse?) -> Void) {
        DispatchQueue.global(qos: .userInitiated).async {
            guard NetGuard.allows(request.url) else { done(nil, nil); return }
            let task = self.session.dataTask(with: request)
            self.lock.lock()
            self.jobs[task.taskIdentifier] = Job(limit: limit, done: done)
            self.lock.unlock()
            task.resume()
        }
    }

    private func update(_ task: URLSessionTask, _ change: (Job) -> Void) {
        lock.lock()
        if let job = jobs[task.taskIdentifier] { change(job) }
        lock.unlock()
    }

    private func finishIfReady(_ task: URLSessionTask) {
        lock.lock()
        guard let job = jobs[task.taskIdentifier], job.finished, job.measured else { lock.unlock(); return }
        jobs[task.taskIdentifier] = nil
        lock.unlock()
        let success = (job.response as? HTTPURLResponse).map { (200..<300).contains($0.statusCode) } ?? false
        job.done(!job.blocked && success ? job.data : nil, job.response)
    }

    func urlSession(_ session: URLSession, dataTask: URLSessionDataTask, didReceive response: URLResponse,
                    completionHandler: @escaping (URLSession.ResponseDisposition) -> Void) {
        update(dataTask) { $0.response = response }
        completionHandler(.allow)
    }

    func urlSession(_ session: URLSession, dataTask: URLSessionDataTask, didReceive data: Data) {
        var tooLarge = false
        update(dataTask) { job in
            job.data.append(data)
            if job.data.count > job.limit { job.blocked = true; tooLarge = true }
        }
        if tooLarge { dataTask.cancel() }
    }

    func urlSession(_ session: URLSession, task: URLSessionTask, willPerformHTTPRedirection response: HTTPURLResponse,
                    newRequest request: URLRequest, completionHandler: @escaping @Sendable (URLRequest?) -> Void) {
        // DNS beklemesi temsilci kuyruğunu (diğer indirmeleri) durdurmasın.
        DispatchQueue.global(qos: .userInitiated).async {
            if NetGuard.allows(request.url) {
                completionHandler(request)
            } else {
                self.update(task) { $0.blocked = true }
                completionHandler(nil)
            }
        }
    }

    func urlSession(_ session: URLSession, task: URLSessionTask, didFinishCollecting metrics: URLSessionTaskMetrics) {
        let addresses = metrics.transactionMetrics.filter { !$0.isProxyConnection }.compactMap { item in
            item.remoteAddress.map { ($0, item.remotePort ?? 0) }
        }
        update(task) { job in
            if addresses.contains(where: { !NetGuard.isPublic(address: $0.0) && NetGuard.testOrigin != "\($0.0):\($0.1)" }) {
                job.blocked = true
            }
            job.measured = true
        }
        finishIfReady(task)
    }

    func urlSession(_ session: URLSession, task: URLSessionTask, didCompleteWithError error: Error?) {
        update(task) { job in
            job.finished = true
            if error != nil { job.blocked = true }
        }
        finishIfReady(task)
    }
}

// MARK: - Yardımcı süreç (kalıcı, sıcak)

/// stdout satırlarını arka plan kuyruğunda toplar; yalnızca o kuyruktan erişilir.
private final class LineReader: @unchecked Sendable {
    private var buffer = Data()

    func lines(from chunk: Data) -> [Data] {
        buffer.append(chunk)
        var result: [Data] = []
        while let end = buffer.firstIndex(of: 0x0A) {
            result.append(buffer[buffer.startIndex..<end])
            buffer.removeSubrange(buffer.startIndex...end)
        }
        return result
    }
}

@MainActor
final class Helper {
    static let shared = Helper()

    var onEvent: ((HelperEvent) -> Void)?
    var onExit: (() -> Void)?
    private var process: Process?
    private var input: FileHandle?

    var running: Bool { process?.isRunning == true }

    func start() {
        guard !running else { return }
        // Sağlayıcı köprüsü: paketteki Go çekirdeği (Contents/MacOS/aiasor-core). Python gerekmez.
        guard let core = Bundle.main.url(forAuxiliaryExecutable: "aiasor-core"),
              FileManager.default.isExecutableFile(atPath: core.path) else {
            onEvent?(HelperEvent(type: "fatal", message: "Uygulamanın yardımcı dosyası bulunamadı. AI’a Sor’u yeniden kur."))
            return
        }
        let process = Process()
        let stdin = Pipe()
        let stdout = Pipe()
        process.executableURL = core
        process.standardInput = stdin
        process.standardOutput = stdout
        process.standardError = FileHandle.nullDevice
        let reader = LineReader()
        stdout.fileHandleForReading.readabilityHandler = { handle in
            let chunk = handle.availableData
            if chunk.isEmpty {
                handle.readabilityHandler = nil
                return
            }
            let events = reader.lines(from: chunk).compactMap { try? JSONDecoder().decode(HelperEvent.self, from: $0) }
            guard !events.isEmpty else { return }
            DispatchQueue.main.async {
                MainActor.assumeIsolated {
                    for event in events { Helper.shared.onEvent?(event) }
                }
            }
        }
        process.terminationHandler = { _ in
            DispatchQueue.main.async {
                MainActor.assumeIsolated { Helper.shared.exited() }
            }
        }
        do {
            try process.run()
            self.process = process
            input = stdin.fileHandleForWriting
        } catch {
            onEvent?(HelperEvent(type: "fatal", message: "Yardımcı süreç başlatılamadı."))
        }
    }

    private func exited() {
        process = nil
        input = nil
        onExit?()
    }

    func send(_ request: [String: String]) {
        start()
        guard let input, let data = try? JSONSerialization.data(withJSONObject: request) else { return }
        do {
            try input.write(contentsOf: data + Data([0x0A]))
        } catch {
            process?.terminate()
        }
    }

    func stop() {
        try? input?.close()
    }
}

// MARK: - Model kataloğu (diskten anında, arka planda yenilenir)

@MainActor
final class Catalogs {
    static let shared = Catalogs()
    private(set) var files: [String: CatalogFile] = [:]
    private var refreshing: Set<String> = []

    init() {
        for (provider, _) in providers {
            let url = cacheDirectory.appendingPathComponent("catalog-\(provider).json")
            if let data = try? Data(contentsOf: url), let file = try? JSONDecoder().decode(CatalogFile.self, from: data) {
                files[provider] = file
            }
        }
    }

    func update(_ event: HelperEvent) {
        guard let provider = event.provider else { return }
        refreshing.remove(provider)
        guard let models = event.models, !models.isEmpty else { return }
        files[provider] = CatalogFile(provider: provider, fetchedAt: Date().timeIntervalSince1970,
                                      models: models, fastModel: event.fastModel ?? "")
    }

    func refresh(_ provider: String, force: Bool = false) {
        let age = Date().timeIntervalSince1970 - (files[provider]?.fetchedAt ?? 0)
        guard force || age > 12 * 3600, !refreshing.contains(provider) else { return }
        refreshing.insert(provider)
        Helper.shared.send(["op": "catalog", "provider": provider])
    }

    func isRefreshing(_ provider: String) -> Bool { refreshing.contains(provider) }
}

// MARK: - Konuşma

@MainActor
final class Conversation: ObservableObject {
    @Published var source = ""
    @Published var sourceTitle = ""
    @Published var sourceAddress = ""
    @Published var sourceLinks: [[String]] = []
    @Published var sourceVisuals: [Data] = []   // PDF'in görselli sayfaları, sayfadaki görseller, görünen kısım
    @Published var sourceThumbs: [NSImage] = []
    var sourcePDF: PDFSource?
    @Published private(set) var pendingLoads = 0      // ana içerik (⌃⌥A ile açılan sayfa)
    @Published private(set) var attachmentLoads = 0   // sohbete eklenen sayfalar
    @Published var attachments: [Attachment] = []
    @Published var image: Data?
    let draft = Draft()
    var question: String {
        get { draft.text }
        set { draft.text = newValue }
    }
    @Published var entries: [Entry] = []
    @Published var error = ""
    @Published var notice = ""
    @Published private(set) var busy = false
    @Published private(set) var waitingFirstWord = false
    @Published private(set) var provider = "chatgpt"
    @Published private(set) var models: [ProviderModel] = []
    @Published private(set) var modelID = ""
    @Published private(set) var effort = ""
    @Published var focusToken = 0

    private var conversationID = UUID().uuidString
    private var open = false
    private var requestID = ""
    private var openedAt = Date()
    private var sentAt = Date()
    private var firstWordAt: Date?
    private var triggeredAt = Date()
    private var panelMs = 0
    private var sendWhenReady = false

    var label: String { providers.first { $0.0 == provider }?.1 ?? "ChatGPT" }
    var model: ProviderModel? { models.first { $0.id == modelID } }
    var loadingSource: Bool { pendingLoads + attachmentLoads > 0 }
    /// Panel açık ve içinde bir sohbet var: kısayollar yeni sohbet açmak yerine buna ekler.
    var hasContent: Bool { !source.isEmpty || image != nil || !entries.isEmpty || !attachments.isEmpty }
    var canSend: Bool {
        !busy && !loadingSource
            && (!source.isEmpty || image != nil || !attachments.isEmpty || !entries.isEmpty)
    }

    /// Cevaptan seçilen kısım yazı kutusunda imlecin olduğu yere alıntı olarak girer.
    func addQuote(_ text: String) {
        draft.insertQuote(text)
    }
    var hasVisuals: Bool {
        image != nil || !sourceVisuals.isEmpty || attachments.contains { $0.image != nil || !$0.visuals.isEmpty }
    }
    /// Sayfa okunurken de Sor'a basılabilir: soru içerik hazır olunca gider.
    var canSubmit: Bool { canSend || (loadingSource && !busy) }

    static var savedProvider: String {
        let saved = UserDefaults.standard.string(forKey: "LastProvider")
        return providers.first { $0.0 == saved }?.0 ?? "chatgpt"
    }

    /// Kullanıcının açıkça seçtiği model; yoksa katalogdaki hızlı model.
    static func preferredSelection(for provider: String) -> (model: String, effort: String) {
        guard let file = Catalogs.shared.files[provider] else { return ("", "") }
        let saved = UserDefaults.standard.string(forKey: "LastModel.\(provider)")
        let chosen = file.models.first { $0.id == saved }
            ?? file.models.first { $0.id == file.fastModel } ?? file.models.first
        guard let chosen else { return ("", "") }
        let savedEffort = UserDefaults.standard.string(forKey: "LastEffort.\(provider).\(chosen.id)")
        let effort = chosen.efforts.contains { $0.id == savedEffort } ? savedEffort ?? ""
            : chosen.fastEffort ?? chosen.efforts.first?.id ?? ""
        return (chosen.id, effort)
    }

    func reset(text: String = "", image: Data? = nil, triggeredAt: Date = Date()) {
        close()
        source = text
        sourceTitle = ""
        sourceAddress = ""
        sourceLinks = []
        sourceVisuals = []
        sourceThumbs = []
        sourcePDF = nil
        pendingLoads = 0
        attachmentLoads = 0
        attachments = []
        sendWhenReady = false
        // Yeni sohbette yazı kutusu da boşalır: gönderilmemiş eski alıntı ya da yazı yeni soruya karışmasın (F-064).
        draft.clear()
        QuoteBubble.shared.hide()
        self.image = image
        question = ""
        entries = []
        error = ""
        notice = ""
        busy = false
        waitingFirstWord = false
        conversationID = UUID().uuidString
        self.triggeredAt = triggeredAt
        provider = Self.savedProvider
        applyCatalog()
        focusToken += 1
    }

    /// ⌃⌥D: panel boş açılır, sayfa arka planda okunur. Dönen değer bu konuşmanın kimliğidir.
    func beginLoadingSource(title: String) -> String {
        sourceTitle = title
        pendingLoads += 1
        return conversationID
    }

    /// Açık sohbete sayfa eklemeye başlar (araştırma sırasında).
    func beginLoadingAttachment() -> String {
        attachmentLoads += 1
        return conversationID
    }

    func finishLoadingAttachment(token: String, page: PageContent, images: [Data], visuals: [Data] = []) {
        guard token == conversationID, attachmentLoads > 0 else { return }
        attachmentLoads -= 1
        if !page.notice.isEmpty { notice = page.notice }
        if !page.text.isEmpty {
            var title = page.title
            if !visuals.isEmpty { title += " (+\(visuals.count) görsel)" }
            attachments.append(Attachment(title: title, text: Self.header(page) + page.text, links: page.links,
                                          visuals: visuals, thumb: visuals.first.flatMap { thumbnail($0, side: 44) }))
        }
        for (index, data) in images.enumerated() {
            let title = page.text.isEmpty && images.count == 1 && page.route.hasSuffix("+ekran")
                ? "Görünen kısım: \(page.title)" : images.count > 1 ? "\(page.title) \(index + 1)" : page.title
            attachments.append(Attachment(title: title, image: data, thumb: thumbnail(data, side: 44)))
        }
        sendIfReady()
    }

    private static func header(_ page: PageContent) -> String {
        var header = "Başlık: \(page.title)\n"
        if !page.address.isEmpty { header += "Adres: \(page.address)\n" }
        return header + "\n"
    }

    func addImage(_ data: Data, title: String = "Ekran görüntüsü") {
        let count = attachments.filter { $0.image != nil }.count + 1
        attachments.append(Attachment(title: count > 1 ? "\(title) \(count)" : title, image: data,
                                      thumb: thumbnail(data, side: 44)))
        focusToken += 1
    }

    func addText(_ text: String, title: String = "Kopyalanan metin") {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return }
        let preview = trimmed.prefix(40).replacingOccurrences(of: "\n", with: " ")
        attachments.append(Attachment(title: "\(title): \(preview)\(trimmed.count > 40 ? "…" : "")",
                                      text: String(trimmed.prefix(PageReader.maxCharacters))))
        focusToken += 1
    }

    func removeAttachment(_ id: UUID) {
        attachments.removeAll { $0.id == id }
    }

    private func sendIfReady() {
        guard sendWhenReady, !loadingSource else { return }
        sendWhenReady = false
        if canSend { send() }
    }

    func finishLoadingSource(token: String, page: PageContent, images: [Data], visuals: [Data] = []) {
        guard token == conversationID, pendingLoads > 0 else { return }
        pendingLoads -= 1
        sourceTitle = page.title
        sourceAddress = page.address
        sourceLinks = page.links
        sourceVisuals = visuals
        sourceThumbs = visuals.compactMap { thumbnail($0) }
        sourcePDF = page.pdf
        notice = page.notice
        var rest = images
        if !page.text.isEmpty {
            source = Self.header(page) + page.text
        } else if !rest.isEmpty {
            image = rest.removeFirst()
        }
        for (index, data) in rest.enumerated() {
            attachments.append(Attachment(title: "\(page.title) \(index + 2)", image: data, thumb: thumbnail(data, side: 44)))
        }
        if source.isEmpty && self.image == nil && attachments.isEmpty {
            sendWhenReady = false
            if notice.isEmpty { notice = "Bu pencerenin içeriği okunamadı." }
            return
        }
        sendIfReady()
    }

    func panelShown() {
        openedAt = Date()
        panelMs = Int(openedAt.timeIntervalSince(triggeredAt) * 1000)
        let shownAt = Int(openedAt.timeIntervalSince1970 * 1000)
        appendLog("\(ISO8601DateFormatter().string(from: openedAt))\tpanel\tpanel_ms=\(panelMs)\tepoch_ms=\(shownAt)\n")
    }

    func applyCatalog() {
        models = Catalogs.shared.files[provider]?.models ?? []
        let selection = Self.preferredSelection(for: provider)
        modelID = selection.model
        effort = selection.effort
    }

    func warm() {
        Helper.shared.send(["op": "warm", "provider": provider, "model": modelID, "effort": effort])
        Catalogs.shared.refresh(provider)
    }

    func selectProvider(_ value: String) {
        guard value != provider, !busy else { return }
        provider = value
        UserDefaults.standard.set(value, forKey: "LastProvider")
        applyCatalog()
        warm()
    }

    func selectModel(_ value: String) {
        guard let selected = models.first(where: { $0.id == value }) else { return }
        modelID = value
        UserDefaults.standard.set(value, forKey: "LastModel.\(provider)")
        let saved = UserDefaults.standard.string(forKey: "LastEffort.\(provider).\(value)")
        effort = selected.efforts.contains { $0.id == saved } ? saved ?? ""
            : selected.fastEffort ?? selected.efforts.first?.id ?? ""
        warm()
    }

    func selectEffort(_ value: String) {
        effort = value
        UserDefaults.standard.set(value, forKey: "LastEffort.\(provider).\(modelID)")
        warm()
    }

    func refreshCatalog() {
        Catalogs.shared.refresh(provider, force: true)
        notice = "Model listesi yenileniyor…"
    }

    func catalogUpdated(_ event: HelperEvent) {
        guard event.provider == provider else { return }
        if let message = event.error {
            if notice == "Model listesi yenileniyor…" { notice = message }
            return
        }
        if notice == "Model listesi yenileniyor…" { notice = "" }
        let previous = (modelID, effort)
        applyCatalog()
        if busy || !entries.isEmpty, models.contains(where: { $0.id == previous.0 }) {
            (modelID, effort) = previous
        }
    }

    func send() {
        if loadingSource && !busy {
            sendWhenReady = true
            return
        }
        guard canSend else { return }
        let typed = draft.parts
        let input = typed.hasQuotes ? typed.prompt : typed.plainText
        let added = attachments
        let addedText = added.map(\.text).filter { !$0.isEmpty }.joined(separator: "\n\n---\n\n")
        let addedImages = (added.compactMap(\.image) + added.flatMap(\.visuals))
            .prefix(14).map { $0.base64EncodedString() }.joined(separator: ",")
        let displayQuestion = !input.isEmpty ? input
            : !added.isEmpty ? (entries.isEmpty && source.isEmpty && image == nil
                                ? "Bu ne gösteriyor?" : "Eklediğim içerik ne gösteriyor?")
            : image != nil ? "Bu görsel ne anlatıyor?"
            : sourceAddress.isEmpty ? "Bu ne anlama geliyor?" : "Bu belgede neler var?"
        let history = entries.filter(\.finished).suffix(8)
            .map { "Soru: \($0.prompt.isEmpty ? $0.question : $0.prompt)\nYanıt: \($0.answer)" }.joined(separator: "\n\n")
        let prompt = input.isEmpty ? displayQuestion : input
        var requestModel = modelID
        if hasVisuals, model?.image == false { requestModel = "" }
        requestID = UUID().uuidString
        let payload = ["op": "ask", "id": requestID, "conv": conversationID, "provider": provider,
                       "model": requestModel, "effort": requestModel.isEmpty ? "" : effort,
                       "source": source, "image": image?.base64EncodedString() ?? "",
                       "question": prompt, "history": history,
                       "addText": addedText, "addImages": addedImages,
                       "links": linksJSON(sourceLinks), "addLinks": linksJSON(added.flatMap(\.links)),
                       "pageImages": sourceVisuals.map { $0.base64EncodedString() }.joined(separator: ","),
                       "pdfPath": { if case .file(let url) = sourcePDF { return url.path } else { return "" } }(),
                       "pdf": { if case .bytes(let data) = sourcePDF { return data.base64EncodedString() } else { return "" } }()]
        let configuration = [label, model?.name ?? "Otomatik (hızlı)",
                             model?.efforts.first { $0.id == effort }?.name].compactMap { $0 }.joined(separator: " · ")
        entries.append(Entry(question: typed.hasQuotes ? "" : displayQuestion, configuration: configuration,
                             attachments: added, parts: typed.hasQuotes ? typed : [], prompt: typed.hasQuotes ? prompt : ""))
        attachments = []
        draft.clear()
        QuoteBubble.shared.hide()
        busy = true
        waitingFirstWord = true
        error = ""
        sentAt = Date()
        firstWordAt = nil
        open = true
        Helper.shared.send(payload)
    }

    func stop() {
        guard busy else { return }
        Helper.shared.send(["op": "cancel", "id": requestID])
    }

    func handle(_ event: HelperEvent) {
        guard event.id == requestID, busy, let index = entries.indices.last else { return }
        switch event.type {
        case "started":
            let names = Catalogs.shared.files[event.provider ?? provider]?.models
            let chosen = names?.first { $0.id == event.model }
            let modelName = chosen?.name ?? event.modelName ?? event.model ?? ""
            let effortName = chosen?.efforts.first { $0.id == event.effort }?.name ?? event.effort ?? ""
            entries[index].configuration = [label, modelName, effortName].filter { !$0.isEmpty }
                .joined(separator: " · ")
        case "status":
            entries[index].status = event.text ?? ""
            if let text = event.text, text.hasPrefix("Bağlantı") { entries[index].opened.append(text) }
        case "delta":
            entries[index].status = ""
            if firstWordAt == nil { firstWordAt = Date() }
            waitingFirstWord = false
            entries[index].answer += event.text ?? ""
        case "done":
            entries[index].answer = event.text ?? entries[index].answer
            entries[index].finished = true
            busy = false
            waitingFirstWord = false
            logTiming(followUp: index > 0)
        default:
            busy = false
            waitingFirstWord = false
            if entries[index].answer.isEmpty {
                attachments = entries[index].attachments + attachments  // eklenenler kaybolmasın
                entries.remove(at: index)
            } else {
                entries[index].finished = true
            }
            error = event.message ?? "Yanıt okunamadı. Tekrar dene."
        }
    }

    func helperExited() {
        open = false
        guard busy else { return }
        handle(HelperEvent(type: "error", id: requestID,
                           message: "Yardımcı süreç beklenmedik biçimde kapandı. Tekrar dene."))
    }

    func close() {
        guard open else { return }
        open = false
        if busy { Helper.shared.send(["op": "cancel", "id": requestID]) }
        Helper.shared.send(["op": "close", "conv": conversationID])
        busy = false
        waitingFirstWord = false
    }

    /// Yalnızca süreler yazılır (içerik yazılmaz): ~/Library/Caches/local.aia-sor.panel/olcum.log
    private func logTiming(followUp: Bool) {
        let now = Date()
        let first = Int((firstWordAt ?? now).timeIntervalSince(sentAt) * 1000)
        let total = Int(now.timeIntervalSince(sentAt) * 1000)
        let line = "\(ISO8601DateFormatter().string(from: now))\t\(provider)\t\(modelID)\t\(effort)"
            + "\tpanel_ms=\(followUp ? 0 : panelMs)\tilk_kelime_ms=\(first)\ttam_ms=\(total)"
            + "\ttakip=\(followUp ? "evet" : "hayir")\n"
        appendLog(line)
    }

    func log(_ line: String) { appendLog(line) }

    private func appendLog(_ line: String) {
        let url = cacheDirectory.appendingPathComponent("olcum.log")
        try? FileManager.default.createDirectory(at: cacheDirectory, withIntermediateDirectories: true)
        if let handle = try? FileHandle(forWritingTo: url) {
            _ = try? handle.seekToEnd()
            try? handle.write(contentsOf: Data(line.utf8))
            try? handle.close()
        } else {
            try? Data(line.utf8).write(to: url)
        }
    }
}

// MARK: - Panel görünümü

struct PanelView: View {
    @ObservedObject var chat: Conversation

    var body: some View {
        VStack(spacing: 10) {
            header
            if !chat.notice.isEmpty {
                Label(chat.notice, systemImage: "info.circle").font(.callout).foregroundStyle(.secondary)
                    .textSelection(.enabled).frame(maxWidth: .infinity, alignment: .leading)
            }
            transcript
            composer
        }
        .padding(14)
        .frame(width: 480, height: 540)
        .onDrop(of: [.fileURL, .image], isTargeted: nil) { providers in
            AppDelegate.current?.dropped(providers) ?? false
        }
        .onAppear { [chat] in DispatchQueue.main.async { chat.draft.focus() } }
        .onChange(of: chat.focusToken) { _, _ in DispatchQueue.main.async { [chat] in chat.draft.focus() } }
    }

    private var header: some View {
        HStack(spacing: 8) {
            Image(systemName: "sparkle").foregroundStyle(.tint)
            Text("AI’a Sor").font(.headline)
            Spacer()
            Button {
                AppDelegate.current?.openSettings()
            } label: {
                Image(systemName: "gearshape")
            }.buttonStyle(.borderless).help("Ayarlar: hesaplar ve izinler (⌘,)").accessibilityLabel("Ayarlar")
            Button {
                chat.refreshCatalog()
            } label: {
                Image(systemName: "arrow.clockwise")
            }.buttonStyle(.borderless).help("Model listesini yenile")
                .accessibilityLabel("Model listesini yenile").disabled(chat.busy)
            Button {
                AppDelegate.current?.closePanel()
            } label: {
                Image(systemName: "xmark")
            }.buttonStyle(.borderless).help("Kapat (Esc)").accessibilityLabel("Paneli kapat")
        }.foregroundStyle(.secondary)
    }

    private var transcript: some View {
        ScrollViewReader { scroll in
            ScrollView {
                VStack(alignment: .leading, spacing: 14) {
                    if chat.image != nil || !chat.sourceTitle.isEmpty || !chat.source.isEmpty {
                        sourceCard
                    }
                    ForEach(chat.entries) { entry in entryView(entry) }
                    if chat.waitingFirstWord && chat.entries.last?.status.isEmpty != false {
                        ProgressView().controlSize(.small).accessibilityLabel("Yanıt bekleniyor")
                    }
                    if !chat.error.isEmpty {
                        Label(chat.error, systemImage: "exclamationmark.triangle").foregroundStyle(.red)
                            .font(.callout).textSelection(.enabled)
                    }
                    Color.clear.frame(height: 1).id("end")
                }.frame(maxWidth: .infinity, alignment: .leading).padding(.vertical, 2)
            }
            .scrollIndicators(.automatic)
            .onChange(of: chat.entries.last?.answer.count) { _, _ in scroll.scrollTo("end") }
            .onChange(of: chat.entries.count) { _, _ in scroll.scrollTo("end") }
            .onChange(of: chat.error) { _, _ in scroll.scrollTo("end") }
        }
    }

    private var sourceCard: some View {
        VStack(alignment: .leading, spacing: 8) {
            if let data = chat.image, let preview = NSImage(data: data) {
                Image(nsImage: preview).resizable().scaledToFit().frame(maxHeight: 130)
                    .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                    .accessibilityLabel("Paylaşılan görsel")
            }
            if !chat.sourceTitle.isEmpty {
                HStack(alignment: .top, spacing: 8) {
                    Image(systemName: chat.sourceAddress.lowercased().hasPrefix("file:")
                          || chat.sourceTitle.lowercased().hasSuffix(".pdf") ? "doc.richtext" : "globe")
                        .foregroundStyle(.tint)
                    VStack(alignment: .leading, spacing: 2) {
                        Text(chat.sourceTitle).font(.callout.weight(.medium)).lineLimit(2)
                        Text(sourceCaption).font(.caption).foregroundStyle(.secondary)
                    }
                    Spacer(minLength: 0)
                    if chat.pendingLoads > 0 { ProgressView().controlSize(.small) }
                }.accessibilityElement(children: .combine)
            } else if !chat.source.isEmpty {
                Text(chat.source).font(.callout).foregroundStyle(.secondary).lineLimit(4).textSelection(.enabled)
            }
            if !chat.sourceVisuals.isEmpty {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 6) {
                        ForEach(Array(chat.sourceThumbs.enumerated()), id: \.offset) { _, preview in
                            Image(nsImage: preview).resizable().scaledToFill().frame(width: 52, height: 40)
                                .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
                        }
                    }
                }.accessibilityLabel("\(chat.sourceVisuals.count) görsel eklendi")
            }
        }
        .padding(10).frame(maxWidth: .infinity, alignment: .leading)
        .background(.quaternary.opacity(0.6), in: RoundedRectangle(cornerRadius: 14, style: .continuous))
    }

    private var sourceCaption: String {
        if chat.pendingLoads > 0 { return "Okunuyor… yazmaya başlayabilirsin" }
        if chat.source.isEmpty { return chat.image == nil ? "İçerik yok" : "Görüntü olarak soruluyor" }
        var parts = ["\(chat.source.count.formatted()) karakter"]
        if !chat.sourceLinks.isEmpty { parts.append("\(chat.sourceLinks.count) bağlantı") }
        if !chat.sourceVisuals.isEmpty { parts.append("\(chat.sourceVisuals.count) görsel") }
        if chat.sourcePDF != nil { parts.append("PDF dosyası") }
        return parts.joined(separator: " · ")
    }

    private func entryView(_ entry: Entry) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            if !entry.parts.isEmpty {
                HStack {
                    Spacer(minLength: 48)
                    VStack(alignment: .leading, spacing: 6) {
                        ForEach(Array(entry.parts.enumerated()), id: \.offset) { _, part in
                            switch part {
                            case .text(let text):
                                Text(text).textSelection(.enabled)
                            case .quote(let quote):
                                HStack(alignment: .top, spacing: 6) {
                                    RoundedRectangle(cornerRadius: 1).fill(.tint.opacity(0.7)).frame(width: 2)
                                    Text(quote).font(.callout).foregroundStyle(.secondary).lineLimit(4)
                                }.fixedSize(horizontal: false, vertical: true)
                            }
                        }
                    }
                    .padding(.horizontal, 12).padding(.vertical, 7)
                    .background(Color.accentColor.opacity(0.18),
                                in: RoundedRectangle(cornerRadius: 14, style: .continuous))
                }
            }
            if !entry.question.isEmpty {
                HStack {
                    Spacer(minLength: 48)
                    Text(entry.question).textSelection(.enabled)
                        .padding(.horizontal, 12).padding(.vertical, 7)
                        .background(Color.accentColor.opacity(0.18),
                                    in: RoundedRectangle(cornerRadius: 14, style: .continuous))
                }
            }
            if !entry.attachments.isEmpty {
                HStack {
                    Spacer(minLength: 48)
                    Label(entry.attachments.map(\.title).joined(separator: ", "), systemImage: "paperclip")
                        .font(.caption).foregroundStyle(.secondary).lineLimit(2)
                }
            }
            if !entry.status.isEmpty {
                HStack(spacing: 6) {
                    ProgressView().controlSize(.small)
                    Label(entry.status, systemImage: "link").font(.caption).foregroundStyle(.secondary).lineLimit(2)
                }
            }
            if !entry.answer.isEmpty {
                AnswerText(text: entry.answer, onQuote: { [chat] in chat.addQuote($0) })
            }
            if entry.finished && !entry.opened.isEmpty {
                Label(entry.opened.map { $0.replacingOccurrences(of: "Bağlantı açılıyor: ", with: "") }
                        .joined(separator: " · "), systemImage: "link")
                    .font(.caption).foregroundStyle(.secondary).lineLimit(2)
            }
            Text(entry.configuration).font(.caption2).foregroundStyle(.tertiary)
        }
    }

    private var composer: some View {
        VStack(alignment: .leading, spacing: 8) {
            if !chat.attachments.isEmpty || chat.attachmentLoads > 0 {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 6) {
                        ForEach(chat.attachments) { item in chip(item) }
                        if chat.attachmentLoads > 0 {
                            ProgressView().controlSize(.small).accessibilityLabel("Sayfa okunuyor")
                        }
                    }
                }
            }
            ComposerField(draft: chat.draft,
                          placeholder: chat.entries.isEmpty ? "Sorunu yaz…" : "Takip sorusu yaz… (cevaptan seçip alıntılayabilirsin)",
                          send: { [chat] in chat.send() })
            HStack(spacing: 12) {
                Button {
                    AppDelegate.current?.addScreenshot()
                } label: {
                    Image(systemName: "camera.viewfinder")
                }.help("Ekran görüntüsü ekle (⌃⌥S)").accessibilityLabel("Ekran görüntüsü ekle")
                Button {
                    AppDelegate.current?.addPage()
                } label: {
                    Image(systemName: "doc.text.magnifyingglass")
                }.help("Arkadaki sayfayı / PDF’i ekle (⌃⌥A)").accessibilityLabel("Arkadaki sayfayı ekle")
                Spacer()
                modelMenu
                sendButton
            }.buttonStyle(.borderless).foregroundStyle(.secondary)
        }
        .padding(.horizontal, 12).padding(.vertical, 10)
        .background(.background.opacity(0.55), in: RoundedRectangle(cornerRadius: 18, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: 18, style: .continuous).strokeBorder(.separator.opacity(0.7)))
    }

    private func chip(_ item: Attachment) -> some View {
        HStack(spacing: 4) {
            if let preview = item.thumb {
                Image(nsImage: preview).resizable().scaledToFill().frame(width: 22, height: 22)
                    .clipShape(RoundedRectangle(cornerRadius: 4, style: .continuous))
            } else {
                Image(systemName: "doc.text")
            }
            Text(item.title).lineLimit(1).frame(maxWidth: 160, alignment: .leading)
            Button {
                chat.removeAttachment(item.id)
            } label: {
                Image(systemName: "xmark.circle.fill")
            }.buttonStyle(.plain).foregroundStyle(.secondary).help("Çıkar")
                .accessibilityLabel("\(item.title) ekini çıkar")
        }
        .font(.caption).padding(.horizontal, 7).padding(.vertical, 3)
        .background(.quaternary, in: Capsule())
    }

    /// Üç ayrı menü: her seçim anında uygulanır; sağlayıcı değişince model listesi hemen yenilenir.
    private var modelMenu: some View {
        HStack(spacing: 2) {
            Menu {
                Picker("Sağlayıcı", selection: Binding(get: { chat.provider }, set: chat.selectProvider)) {
                    ForEach(providers, id: \.0) { Text($0.1).tag($0.0) }
                }.pickerStyle(.inline).labelsHidden()
            } label: {
                Text(chat.label)
            }.help("Sağlayıcı")
            Text("·").foregroundStyle(.tertiary)
            Menu {
                Picker("Model", selection: Binding(get: { chat.modelID }, set: chat.selectModel)) {
                    if chat.models.isEmpty { Text("Otomatik (hızlı)").tag("") }
                    ForEach(chat.models) { Text($0.name).tag($0.id) }
                }.pickerStyle(.inline).labelsHidden()
            } label: {
                Text(chat.model?.name ?? "Otomatik")
            }.help("Model").disabled(chat.models.isEmpty)
            if chat.model?.efforts.isEmpty == false {
                Text("·").foregroundStyle(.tertiary)
                Menu {
                    Picker("Düşünme seviyesi", selection: Binding(get: { chat.effort }, set: chat.selectEffort)) {
                        if chat.effort.isEmpty { Text("Otomatik").tag("") }
                        ForEach(chat.model?.efforts ?? []) { Text($0.name).tag($0.id) }
                    }.pickerStyle(.inline).labelsHidden()
                } label: {
                    Text(chat.model?.efforts.first { $0.id == chat.effort }?.name ?? "Otomatik")
                }.help("Düşünme seviyesi")
            }
        }
        .font(.callout).lineLimit(1)
        .menuStyle(.borderlessButton).menuIndicator(.visible).fixedSize()
        .disabled(chat.busy)
    }

    private var sendButton: some View {
        Button {
            if chat.busy { chat.stop() } else { chat.send() }
        } label: {
            Image(systemName: chat.busy ? "stop.fill" : "arrow.up")
                .font(.system(size: 13, weight: .bold)).foregroundStyle(.white)
                .frame(width: 28, height: 28)
                .background(Circle().fill(Color.accentColor))
        }
        .buttonStyle(.plain)
        .opacity(chat.busy || chat.canSubmit ? 1 : 0.35)
        .disabled(!chat.busy && !chat.canSubmit)
        .help(chat.busy ? "Durdur" : "Sor (Enter) · Yeni satır: ⇧Enter")
        .accessibilityLabel(chat.busy ? "Durdur" : "Sor")
    }
}

final class AskPanel: NSPanel {
    override var canBecomeKey: Bool { true }

    override func cancelOperation(_ sender: Any?) { close() }
}

// MARK: - Global kısayollar (Carbon, Erişilebilirlik izni gerekmez)

private let hotKeySignature: OSType = 0x4149_4153 // "AIAS"

private func hotKeyHandler(_ next: EventHandlerCallRef?, _ event: EventRef?,
                           _ data: UnsafeMutableRawPointer?) -> OSStatus {
    var key = EventHotKeyID()
    let status = GetEventParameter(event, EventParamName(kEventParamDirectObject),
                                   EventParamType(typeEventHotKeyID), nil,
                                   MemoryLayout<EventHotKeyID>.size, nil, &key)
    guard status == noErr, key.signature == hotKeySignature else { return status }
    let identifier = key.id
    DispatchQueue.main.async {
        MainActor.assumeIsolated { AppDelegate.current?.hotKeyPressed(identifier) }
    }
    return noErr
}

struct HotKey {
    let id: UInt32
    let title: String
    let keyCode: Int
    let character: String
    let action: Selector
}

// MARK: - Uygulama

@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate, NSWindowDelegate {
    static weak var current: AppDelegate?

    private let chat = Conversation()
    private var panel: AskPanel?
    private var status: NSStatusItem?
    private var captureInProgress = false
    private var hotKeyRefs: [EventHotKeyRef] = []
    private var lastExternalApp: NSRunningApplication?

    private let hotKeys = [
        HotKey(id: 1, title: "Sor (yeni kopyaladığın ya da açık sayfa / PDF)", keyCode: kVK_ANSI_A,
               character: "a", action: #selector(askSmart)),
        HotKey(id: 2, title: "Ekrandan alan seç", keyCode: kVK_ANSI_S, character: "s",
               action: #selector(captureScreen))
    ]
    /// Pano izleme: ⌃⌥A son 10 dk'da başka bir uygulamada kopyalanan şeyi sorar, yoksa açık sayfayı.
    private var clipboardCount = NSPasteboard.general.changeCount
    private var clipboardCopiedAt: Date?
    private static let freshCopy: TimeInterval = 600  // 60 sn kısaydı: okuyup düşünürken kopyalanan atlanıyordu (F-063)

    func applicationDidFinishLaunching(_ notification: Notification) {
        AppDelegate.current = self
        signal(SIGPIPE, SIG_IGN)
        migrateSettings()
        installMainMenu()
        NSApp.servicesProvider = self
        NSUpdateDynamicServices()
        Helper.shared.onEvent = { [weak self] event in self?.helperEvent(event) }
        Helper.shared.onExit = { [weak self] in self?.chat.helperExited() }
        Helper.shared.start()
        // Menüden çağrıldığında öndeki pencere bizim panelimiz olabilir: son kullanılan diğer uygulama hatırlanır.
        NSWorkspace.shared.notificationCenter.addObserver(
            forName: NSWorkspace.didActivateApplicationNotification, object: nil, queue: .main) { note in
            let app = note.userInfo?[NSWorkspace.applicationUserInfoKey] as? NSRunningApplication
            MainActor.assumeIsolated {
                if let app, app.processIdentifier != getpid() { AppDelegate.current?.lastExternalApp = app }
            }
        }
        // Başka bir uygulamada yapılan kopyalamanın zamanı (panelde kopyalanan cevap sayılmaz).
        Timer.scheduledTimer(withTimeInterval: 0.5, repeats: true) { _ in
            MainActor.assumeIsolated { AppDelegate.current?.watchClipboard() }
        }
        // Varsayılan sağlayıcıyı uygulama açılır açılmaz ısıt.
        let provider = Conversation.savedProvider
        let selection = Conversation.preferredSelection(for: provider)
        Helper.shared.send(["op": "warm", "provider": provider, "model": selection.model,
                            "effort": selection.effort])
        Catalogs.shared.refresh(provider)
        let registered = registerHotKeys()
        installStatusItem(registered: registered)
        SettingsModel.shared.shortcuts = hotKeys.map {
            .init(keys: "⌃⌥\($0.character.uppercased())", title: $0.title, ok: registered.contains($0.id))
        }
        // İlk denetim yalnızca yerel komutlarla; hiçbir hesap hazır değilse kurulum için Ayarlar açılır.
        SettingsModel.shared.onFirstResult = { model in
            if !model.anyReady { AppDelegate.current?.openSettings() }
        }
        SettingsModel.shared.refresh()
        // İndirilenler'den ya da DMG'den açıldıysa: Uygulamalar'a taşımayı öner (izinler ve güncelleme için).
        if !CommandLine.arguments.contains("--settings-snapshot") {
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.8) { SettingsModel.shared.offerMoveIfNeeded() }
        }
        if let index = CommandLine.arguments.firstIndex(of: "--settings-snapshot"), index + 1 < CommandLine.arguments.count {
            let path = CommandLine.arguments[index + 1]
            SettingsModel.shared.onFirstResult = nil
            SettingsWindow.shared.show()
            DispatchQueue.main.asyncAfter(deadline: .now() + 2.5) {
                SettingsWindow.shared.snapshot(to: path)
                NSApp.terminate(nil)
            }
        }
        let shortcuts = hotKeys.map { "⌃⌥\($0.character.uppercased()):\(registered.contains($0.id) ? "ok" : "mesgul")" }
        chat.log("\(ISO8601DateFormatter().string(from: Date()))\tbaslangic\tkisayollar=\(shortcuts.joined(separator: ","))\n")
        panel = makePanel()
        // Geliştirme: open "AI’a Sor.app" --args --panel → paneli örnek metinle açar (tasarım denetimi).
        if CommandLine.arguments.contains("--panel") {
            show(text: "Örnek: Fotosentez, bitkilerin ışık enerjisini kimyasal enerjiye çevirdiği süreçtir.",
                 autoSend: false)
            if CommandLine.arguments.contains("--panel-demo") {  // biçim + yerinde alıntı görünümü
                var first = Entry(question: "Gelecek değer ve beklenen değer formülleri?", configuration: "Gemini · Gemini 4 Hydrogen · Low")
                first.answer = "Batık fon katsayısı: $$(A/F, i, n) = \\frac{i}{(1+i)^n - 1}$$ "
                    + "Beklenen değer $E(X) = \\sum X p$ ile bulunur.\n"
                    + "- **Kök:** $x = \\frac{-b \\pm \\sqrt{b^2 - 4ac}}{2a}$\n- **Güç:** $P = I^2 R$ olarak harcanır."
                first.finished = true
                var second = Entry(question: "", configuration: "Gemini · Gemini 4 Hydrogen · Low",
                                   parts: [.text("Şunu anlamadım:"), .quote("(A/F, i, n) = i/((1+i)^n − 1)"),
                                           .text("n artınca ne olur?"), .quote("E(X) = ∑ X p"), .text("p neyi temsil ediyor?")])
                second.answer = "1) $n$ büyüdükçe payda büyür, katsayı küçülür.\n2) $p$, her $X$ sonucunun olasılığıdır; $\\sum p = 1$."
                second.finished = true
                chat.entries = [first, second]
                if CommandLine.arguments.contains("--panel-table") {  // tablo + bağlantı + kaynaklar görünümü
                    var table = Entry(question: "Kızılelma, JF-17 ve F-16 ölçülerini tablo yap", configuration: "Claude · Haiku · Low")
                    table.answer = "Üçü de benzer sınıfta; **Kızılelma** en kısa ve en hafif olanı.\n\n"
                        + "| Özellik | Kızılelma | JF-17 | F-16 |\n|---|---|---|---|\n"
                        + "| Uzunluk (m) | 14,5 | 14,9 | 15,1 |\n| Kanat açıklığı (m) | 10 | 9,4 | 9,8 |\n"
                        + "| Yükseklik (m) | 3,5 | 4,8 | 4,9 |\n| Azami kalkış (kg) | 8.500 | 12.700 | 19.200 |\n\n"
                        + "Oran: $L/b \\approx 1{,}45$.\n\nKaynaklar:\n- [Baykar — Kızılelma](https://baykartech.com)\n- [PAC JF-17](https://example.com/jf17)"
                    table.finished = true
                    chat.entries = [table]
                }
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.3) { [chat] in
                    chat.draft.text = "Peki faiz artarsa"
                    chat.addQuote("i/((1+i)^n − 1)")
                    if let view = chat.draft.view { view.insertText("katsayı nasıl değişir?", replacementRange: view.selectedRange()) }
                }
                if CommandLine.arguments.contains("--panel-bubble") {  // seçimin üstündeki düğmeyi göster
                    DispatchQueue.main.asyncAfter(deadline: .now() + 0.8) { [weak self] in
                        func answers(in view: NSView) -> [AnswerTextView] {
                            (view as? AnswerTextView).map { [$0] } ?? view.subviews.flatMap { answers(in: $0) }
                        }
                        guard let root = self?.panel?.contentView, let target = answers(in: root).last else { return }
                        target.setSelectedRange(NSRange(location: 3, length: 20))
                        target.showBubbleIfNeeded()
                    }
                }
            }
            if CommandLine.arguments.contains("--panel-long") {  // uzun soru: kutunun büyümesi ve kaydırma
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.3) { [chat] in
                    chat.question = String(repeating: "Bu uzun bir deneme sorusudur, satır kaydırmasını görmek için yazıldı. ", count: 12)
                }
            }
            // --panel-snapshot dosya.png: panelin gerçek (saydam) görüntüsünü kaydeder.
            if let index = CommandLine.arguments.firstIndex(of: "--panel-snapshot"),
               index + 1 < CommandLine.arguments.count, let number = panel?.windowNumber {
                let path = CommandLine.arguments[index + 1]
                DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) {
                    let capture = Process()
                    capture.executableURL = URL(fileURLWithPath: "/usr/sbin/screencapture")
                    capture.arguments = ["-x", "-l", String(number), path]
                    if CommandLine.arguments.contains("--panel-bubble"), let frame = self.panel?.frame,
                       let screen = NSScreen.screens.first {
                        let top = screen.frame.maxY - frame.maxY
                        capture.arguments = ["-x", "-R", "\(Int(frame.minX)),\(Int(top)),\(Int(frame.width)),\(Int(frame.height))", path]
                    }
                    try? capture.run()
                }
            }
        }
    }

    /// Sürüm 4, her gönderimde modeli kendiliğinden kaydediyordu (ör. hızlı olmayan bir model).
    /// Sürüm 5'te yalnızca kullanıcının açıkça seçtiği model hatırlanır; eski otomatik kayıtlar silinir.
    private func migrateSettings() {
        let defaults = UserDefaults.standard
        guard defaults.integer(forKey: "SettingsVersion") < 5 else { return }
        for key in defaults.dictionaryRepresentation().keys
        where key.hasPrefix("LastModel.") || key.hasPrefix("LastEffort.") {
            defaults.removeObject(forKey: key)
        }
        defaults.set(5, forKey: "SettingsVersion")
    }

    func applicationWillTerminate(_ notification: Notification) {
        Helper.shared.stop()
    }

    private func helperEvent(_ event: HelperEvent) {
        switch event.type {
        case "catalog":
            Catalogs.shared.update(event)
            chat.catalogUpdated(event)
        case "accounts":
            SettingsModel.shared.update(event.accounts ?? [])
        case "login":
            SettingsModel.shared.loginResult(event)
        case "fatal":
            chat.error = event.message ?? "Yardımcı süreç başlatılamadı."
        case "warm", "ready":
            if event.type == "warm", event.ok == false, event.provider == chat.provider,
               panel?.isVisible == true, chat.entries.isEmpty, let message = event.error {
                chat.notice = message
            }
        default:
            chat.handle(event)
        }
    }

    private func registerHotKeys() -> Set<UInt32> {
        var spec = EventTypeSpec(eventClass: OSType(kEventClassKeyboard), eventKind: UInt32(kEventHotKeyPressed))
        InstallEventHandler(GetApplicationEventTarget(), hotKeyHandler, 1, &spec, nil, nil)
        var registered: Set<UInt32> = []
        for key in hotKeys {
            var reference: EventHotKeyRef?
            let status = RegisterEventHotKey(UInt32(key.keyCode), UInt32(controlKey | optionKey),
                                             EventHotKeyID(signature: hotKeySignature, id: key.id),
                                             GetApplicationEventTarget(), 0, &reference)
            if status == noErr, let reference {
                hotKeyRefs.append(reference)
                registered.insert(key.id)
            }
        }
        return registered
    }

    func hotKeyPressed(_ identifier: UInt32) {
        switch identifier {
        case 1: askSmart()
        case 2: captureScreen()
        default: break
        }
    }

    private func installStatusItem(registered: Set<UInt32>) {
        let item = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
        if let icon = Bundle.main.image(forResource: "MenuIconTemplate") {
            icon.isTemplate = true
            icon.accessibilityDescription = "AI’a Sor"
            item.button?.image = icon
            item.button?.toolTip = "AI’a Sor"
        } else {
            item.button?.title = "AI’a Sor"
        }
        let menu = NSMenu()
        menu.autoenablesItems = false
        for key in hotKeys {
            let title = registered.contains(key.id) ? key.title : "\(key.title) (kısayol kullanılamıyor)"
            let entry = menu.addItem(withTitle: title, action: key.action,
                                     keyEquivalent: registered.contains(key.id) ? key.character : "")
            entry.keyEquivalentModifierMask = [.control, .option]
            entry.target = self
        }
        for (title, action) in [("Panodakini sor", #selector(askClipboard)),
                                ("Açık sayfayı / PDF’i sor", #selector(askPage)),
                                ("Görsel dosyası seç…", #selector(chooseImage)), ("Ayarlar…", #selector(openSettings)),
                                ("Çık", #selector(quit))] {
            menu.addItem(withTitle: title, action: action, keyEquivalent: "").target = self
        }
        item.menu = menu
        status = item
    }

    private func installMainMenu() {
        let main = NSMenu()
        let app = NSMenuItem()
        let appMenu = NSMenu()
        appMenu.addItem(withTitle: "Ayarlar…", action: #selector(openSettings), keyEquivalent: ",").target = self
        appMenu.addItem(withTitle: "AI’a Sor’dan Çık", action: #selector(quit), keyEquivalent: "q").target = self
        app.submenu = appMenu
        main.addItem(app)
        let edit = NSMenuItem()
        let editMenu = NSMenu(title: "Düzen")
        for (title, action, key) in [
            ("Kes", #selector(NSText.cut(_:)), "x"),
            ("Kopyala", #selector(NSText.copy(_:)), "c"),
            ("Yapıştır", #selector(NSText.paste(_:)), "v"),
            ("Tümünü Seç", #selector(NSText.selectAll(_:)), "a")
        ] {
            editMenu.addItem(withTitle: title, action: action, keyEquivalent: key)
        }
        edit.submenu = editMenu
        main.addItem(edit)
        NSApp.mainMenu = main
    }

    // MARK: Hizmetler menüsü

    @objc(askSelection:userData:error:)
    func askSelection(_ clipboard: NSPasteboard, userData: String?,
                      error: AutoreleasingUnsafeMutablePointer<NSString?>) {
        let triggered = Date()
        guard let text = clipboard.string(forType: .string), !text.isEmpty else {
            error.pointee = "Seçili metin alınamadı."
            return
        }
        show(text: text, autoSend: false, triggered: triggered)
    }

    private func imageFiles(in clipboard: NSPasteboard) -> [URL] {
        if let urls = clipboard.readObjects(forClasses: [NSURL.self],
                                            options: [.urlReadingFileURLsOnly: true]) as? [URL],
           !urls.isEmpty {
            return urls
        }
        let legacyType = NSPasteboard.PasteboardType("NSFilenamesPboardType")
        let paths = clipboard.propertyList(forType: legacyType) as? [String] ?? []
        return paths.map { URL(fileURLWithPath: $0) }
    }

    @objc(askImage:userData:error:)
    func askImage(_ clipboard: NSPasteboard, userData: String?,
                  error: AutoreleasingUnsafeMutablePointer<NSString?>) {
        let triggered = Date()
        guard let url = imageFiles(in: clipboard).first, showImageFile(url, triggered: triggered) else {
            error.pointee = "Görsel açılamadı. Bir görsel dosyası seç."
            return
        }
    }

    @objc(captureSelection:userData:error:)
    func captureSelection(_ clipboard: NSPasteboard, userData: String?,
                          error: AutoreleasingUnsafeMutablePointer<NSString?>) {
        captureScreen()
    }

    // MARK: Girdiler

    @objc private func chooseImage() {
        let picker = NSOpenPanel()
        picker.allowedContentTypes = [.image]
        picker.allowsMultipleSelection = false
        NSApp.activate()
        picker.begin { response in
            guard response == .OK, let url = picker.url else { return }
            if !self.showImageFile(url, triggered: Date()) {
                self.show(autoSend: false)
                self.chat.error = "Görsel dosyası okunamadı."
            }
        }
    }

    private func showImageFile(_ url: URL, triggered: Date) -> Bool {
        guard let image = NSImage(contentsOf: url),
              let tiff = image.tiffRepresentation,
              let bitmap = NSBitmapImageRep(data: tiff) else { return false }
        return showBitmap(bitmap, triggered: triggered)
    }

    /// Hız için: uzun kenar en fazla 1600 px (Retina ekran görüntüleri 3–5 kat büyük gelir; yükleme ve
    /// model işleme süresini uzatır). Yazı bu boyutta okunaklı kalır.
    nonisolated private static func shrunk(_ bitmap: NSBitmapImageRep, maxSide: Int = 1600) -> NSBitmapImageRep {
        let width = bitmap.pixelsWide, height = bitmap.pixelsHigh
        guard max(width, height) > maxSide else { return bitmap }
        let scale = Double(maxSide) / Double(max(width, height))
        let newWidth = max(1, Int(Double(width) * scale)), newHeight = max(1, Int(Double(height) * scale))
        guard let output = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: newWidth, pixelsHigh: newHeight,
                                            bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false,
                                            colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0),
              let context = NSGraphicsContext(bitmapImageRep: output) else { return bitmap }
        output.size = NSSize(width: newWidth, height: newHeight)
        NSGraphicsContext.saveGraphicsState()
        NSGraphicsContext.current = context
        context.imageInterpolation = .high
        bitmap.draw(in: NSRect(x: 0, y: 0, width: newWidth, height: newHeight))
        NSGraphicsContext.restoreGraphicsState()
        return output
    }

    /// Küçük PNG yazıyı keskin tutar; büyükse JPEG çok daha az veri gönderir. 8 MB üstü: nil.
    nonisolated static func encoded(_ original: NSBitmapImageRep) -> Data? {
        let bitmap = shrunk(original)
        if let png = bitmap.representation(using: .png, properties: [:]), png.count <= 1_500_000 {
            return png
        }
        if let jpeg = bitmap.representation(using: .jpeg, properties: [.compressionFactor: 0.85]),
           jpeg.count <= 8 * 1024 * 1024 {
            return jpeg
        }
        return nil
    }

    /// Zaten küçük olan JPEG/PNG olduğu gibi kalır (yeniden kodlamak yavaş ve gereksiz); büyükler küçültülür.
    /// Ek görseller (sayfa/PDF görselleri) 1024 px'e iner: model isterse gider, az işlemle okunur.
    nonisolated static func encoded(_ images: [Data], maxSide: Int = 1600) -> [Data] {
        images.compactMap { data in
            if data.count <= 700_000, let source = CGImageSourceCreateWithData(data as CFData, nil),
               let properties = CGImageSourceCopyPropertiesAtIndex(source, 0, nil) as? [CFString: Any],
               let width = properties[kCGImagePropertyPixelWidth] as? Int,
               let height = properties[kCGImagePropertyPixelHeight] as? Int, max(width, height) <= maxSide {
                return data
            }
            guard let bitmap = NSBitmapImageRep(data: data) else { return nil }
            let small = shrunk(bitmap, maxSide: min(1400, maxSide))
            return small.representation(using: .jpeg, properties: [.compressionFactor: 0.75])
        }
    }

    /// Ölçüm kaydına yalnızca okuma yolu ve sayılar yazılır (içerik yazılmaz).
    func logPage(_ page: PageContent, bundle: String, ms: Int = 0) {
        chat.log("\(ISO8601DateFormatter().string(from: Date()))\tsayfa\tuygulama=\(bundle)\tyol=\(page.route)"
                 + "\tkarakter=\(page.text.count)\tbaglanti=\(page.links.count)\tgorsel=\(page.images.count)"
                 + "\tek_gorsel=\(page.visuals.count)\tpdf_kb=\(page.pdf?.kilobytes ?? 0)\tokuma_ms=\(ms)\n")
    }

    private func showBitmap(_ original: NSBitmapImageRep, triggered: Date) -> Bool {
        guard let data = Self.encoded(original) else { return false }
        show(image: data, autoSend: false, triggered: triggered)
        return true
    }

    private func watchClipboard() {
        let count = NSPasteboard.general.changeCount
        guard count != clipboardCount else { return }
        clipboardCount = count
        clipboardCopiedAt = NSApp.isActive ? nil : Date()
    }

    /// Panel görünür ve içinde sohbet var: kısayollar yeni sohbet açmaz, bu sohbete ekler.
    /// Ayarlar için gizlenen panel de açık sayılır (yoksa kısayol korunan sohbeti silerdi).
    private var addingToOpenChat: Bool { (panel?.isVisible == true || panelHiddenForSettings) && chat.hasContent }

    /// ⌃⌥A: son 10 dk'da kopyaladığın metin/görsel varsa onu, yoksa öndeki sayfayı ya da PDF'i sorar.
    @objc private func askSmart() {
        watchClipboard()  // kısayoldan hemen önce yapılan kopyalama da sayılsın
        let fresh = clipboardCopiedAt.map { Date().timeIntervalSince($0) < Self.freshCopy } ?? false
        if fresh { clipboardCopiedAt = nil }
        if addingToOpenChat {
            if fresh { attachClipboard() } else { addPage() }
            reveal()
        } else if fresh {
            askClipboard()
        } else {
            askPage()
        }
    }

    private func reveal() {
        panelHiddenForSettings = false
        guard let panel else { return }
        NSApp.activate()
        panel.makeKeyAndOrderFront(nil)
        chat.focusToken += 1
    }

    private func attachClipboard() {
        let clipboard = NSPasteboard.general
        if let data = clipboard.data(forType: .png) ?? clipboard.data(forType: .tiff)
            ?? clipboard.data(forType: NSPasteboard.PasteboardType("public.jpeg")),
           let bitmap = NSBitmapImageRep(data: data), let encoded = Self.encoded(bitmap) {
            chat.addImage(encoded, title: "Kopyalanan görsel")
        } else if let file = imageFiles(in: clipboard).first, let encoded = imageData(file) {
            chat.addImage(encoded, title: file.deletingPathExtension().lastPathComponent)
        } else if let text = clipboard.string(forType: .string) {
            chat.addText(text)
        }
    }

    private func imageData(_ url: URL) -> Data? {
        guard let image = NSImage(contentsOf: url), let tiff = image.tiffRepresentation,
              let bitmap = NSBitmapImageRep(data: tiff) else { return nil }
        return Self.encoded(bitmap)
    }

    /// Panele sürüklenen görsel dosyaları ya da görseller sohbete eklenir.
    func dropped(_ items: [NSItemProvider]) -> Bool {
        var accepted = false
        for item in items {
            if item.canLoadObject(ofClass: URL.self) {
                accepted = true
                _ = item.loadObject(ofClass: URL.self) { url, _ in
                    guard let url else { return }
                    var page = PageContent()
                    PageReader.read(files: [url], into: &page)
                    page.text = String(page.text.prefix(PageReader.maxCharacters))
                    let images = AppDelegate.encoded(page.images), visuals = AppDelegate.encoded(page.visuals, maxSide: 1024)
                    DispatchQueue.main.async {
                        MainActor.assumeIsolated {
                            guard let delegate = AppDelegate.current else { return }
                            let token = delegate.chat.beginLoadingAttachment()
                            delegate.chat.finishLoadingAttachment(token: token, page: page, images: images,
                                                                  visuals: visuals)
                        }
                    }
                }
            } else if item.hasItemConformingToTypeIdentifier(UTType.image.identifier) {
                accepted = true
                item.loadDataRepresentation(forTypeIdentifier: UTType.image.identifier) { data, _ in
                    guard let data else { return }
                    DispatchQueue.main.async {
                        MainActor.assumeIsolated {
                            if let bitmap = NSBitmapImageRep(data: data), let encoded = AppDelegate.encoded(bitmap) {
                                AppDelegate.current?.chat.addImage(encoded, title: "Görsel")
                            }
                        }
                    }
                }
            }
        }
        return accepted
    }

    /// Panel düğmesi: ekran görüntüsünü açık sohbete ekler.
    func addScreenshot() {
        captureScreen()
    }

    /// Panel düğmesi / ⌃⌥A (panel açıkken): arkadaki sayfayı açık sohbete ekler.
    func addPage() {
        guard let app = targetApp() else {
            chat.notice = "Önce eklemek istediğin sayfanın ya da belgenin penceresine tıkla."
            return
        }
        let bundle = app.bundleIdentifier ?? "", pid = app.processIdentifier
        let name = app.localizedName ?? "Uygulama"
        let token = chat.beginLoadingAttachment()
        DispatchQueue.global(qos: .userInitiated).async {
            let started = Date()
            let page = PageReader.read(bundleID: bundle, pid: pid, appName: name)
            // Görseller arka planda hazırlanır: ana iş parçacığı (yazı kutusu) hiç beklemez.
            let images = AppDelegate.encoded(page.images), visuals = AppDelegate.encoded(page.visuals, maxSide: 1024)
            let ms = Int(Date().timeIntervalSince(started) * 1000)
            DispatchQueue.main.async {
                MainActor.assumeIsolated {
                    guard let delegate = AppDelegate.current else { return }
                    delegate.logPage(page, bundle: bundle, ms: ms)
                    delegate.chat.finishLoadingAttachment(token: token, page: page, images: images,
                                                          visuals: visuals)
                }
            }
        }
    }

    private func targetApp() -> NSRunningApplication? {
        let front = NSWorkspace.shared.frontmostApplication
        return front?.processIdentifier == getpid() ? lastExternalApp : front
    }

    /// Öndeki tarayıcı sekmesini ya da PDF'i okur; panel hemen açılır, soru yazılırken içerik gelir.
    @objc private func askPage() {
        let triggered = Date()
        guard let app = targetApp() else {
            show(autoSend: false)
            chat.error = "Önce sormak istediğin sayfanın ya da belgenin penceresine tıkla."
            return
        }
        let bundle = app.bundleIdentifier ?? "", pid = app.processIdentifier
        let name = app.localizedName ?? "Uygulama"
        show(autoSend: false, triggered: triggered)
        let token = chat.beginLoadingSource(title: name)
        DispatchQueue.global(qos: .userInitiated).async {
            let started = Date()
            let page = PageReader.read(bundleID: bundle, pid: pid, appName: name)
            // Görseller arka planda hazırlanır: ana iş parçacığı (yazı kutusu) hiç beklemez.
            let images = AppDelegate.encoded(page.images), visuals = AppDelegate.encoded(page.visuals, maxSide: 1024)
            let ms = Int(Date().timeIntervalSince(started) * 1000)
            DispatchQueue.main.async {
                MainActor.assumeIsolated {
                    guard let delegate = AppDelegate.current else { return }
                    delegate.logPage(page, bundle: bundle, ms: ms)
                    delegate.chat.finishLoadingSource(token: token, page: page, images: images,
                                                      visuals: visuals)
                }
            }
        }
    }

    @objc private func askClipboard() {
        let triggered = Date()
        let clipboard = NSPasteboard.general
        if let data = clipboard.data(forType: .png) ?? clipboard.data(forType: .tiff)
            ?? clipboard.data(forType: NSPasteboard.PasteboardType("public.jpeg")),
           let bitmap = NSBitmapImageRep(data: data) {
            if !showBitmap(bitmap, triggered: triggered) {
                show(autoSend: false)
                chat.error = "Görsel 8 MB sınırını aşıyor. Daha küçük bir alan kırp."
            }
        } else if let file = imageFiles(in: clipboard).first, showImageFile(file, triggered: triggered) {
            return
        } else if let text = clipboard.string(forType: .string), !text.isEmpty {
            show(text: text, autoSend: false, triggered: triggered)
        } else {
            show(autoSend: false)
            chat.error = "Önce bir metin veya görsel kopyala."
        }
    }

    @objc private func captureScreen() {
        guard !captureInProgress else { return }
        guard CGPreflightScreenCaptureAccess() || CGRequestScreenCaptureAccess() else {
            show(autoSend: false)
            chat.error = """
                Ekran Kaydı izni yok. Açılan ayarlarda AI’a Sor’u aç (listede varsa önce − ile silip + ile yeniden ekle), sonra menü çubuğundan Çık’a basıp uygulamayı yeniden aç. O zamana kadar: ⌃⇧⌘4 ile alanı panoya al, ⌃⌥A’ya bas.
                """
            if let url = URL(string: "x-apple.systempreferences:com.apple.preference.security?Privacy_ScreenCapture") {
                NSWorkspace.shared.open(url)
            }
            return
        }
        captureInProgress = true
        let adding = addingToOpenChat
        panel?.orderOut(nil)
        // Kullanıcı alanı seçerken sağlayıcıyı ısıt.
        let provider = Conversation.savedProvider
        let selection = Conversation.preferredSelection(for: provider)
        Helper.shared.send(["op": "warm", "provider": provider, "model": selection.model,
                            "effort": selection.effort])
        let path = FileManager.default.temporaryDirectory.appendingPathComponent("\(UUID().uuidString).png")
        let capture = Process()
        capture.executableURL = URL(fileURLWithPath: "/usr/sbin/screencapture")
        capture.arguments = ["-i", "-s", "-x", path.path]
        capture.terminationHandler = { _ in
            let data = try? Data(contentsOf: path)
            try? FileManager.default.removeItem(at: path)
            DispatchQueue.main.async {
                MainActor.assumeIsolated {
                    guard let delegate = AppDelegate.current else { return }
                    delegate.captureInProgress = false
                    if adding {
                        // Açık sohbete ekle; vazgeçilirse panel olduğu gibi geri gelir.
                        if let data, let bitmap = NSBitmapImageRep(data: data) {
                            if let encoded = AppDelegate.encoded(bitmap) {
                                delegate.chat.addImage(encoded)
                            } else {
                                delegate.chat.notice = "Görsel 8 MB sınırını aşıyor. Daha küçük bir alan kırp."
                            }
                        }
                        delegate.reveal()
                    } else if let data, let bitmap = NSBitmapImageRep(data: data),
                       !delegate.showBitmap(bitmap, triggered: Date()) {
                        delegate.show(autoSend: false)
                        delegate.chat.error = "Görsel 8 MB sınırını aşıyor. Daha küçük bir alan kırp."
                    }
                }
            }
        }
        do {
            try capture.run()
        } catch {
            captureInProgress = false
            show(autoSend: false)
            chat.error = "Ekran yakalama başlatılamadı."
        }
    }

    // MARK: Panel

    private func makePanel() -> AskPanel {
        let size = NSRect(x: 0, y: 0, width: 480, height: 540)
        let window = AskPanel(contentRect: size, styleMask: [.borderless], backing: .buffered, defer: false)
        window.isReleasedWhenClosed = false
        window.isFloatingPanel = true
        window.hidesOnDeactivate = false
        window.isOpaque = false
        window.backgroundColor = .clear
        window.hasShadow = true
        window.isMovableByWindowBackground = true
        window.collectionBehavior = [.moveToActiveSpace, .fullScreenAuxiliary]
        let hosting = NSHostingView(rootView: PanelView(chat: chat))
        hosting.frame = size
        // macOS 26: Liquid Glass; öncesi: yarı saydam malzeme.
        if #available(macOS 26.0, *) {
            let glass = NSGlassEffectView(frame: size)
            glass.cornerRadius = 24
            glass.contentView = hosting
            window.contentView = glass
        } else {
            let blur = NSVisualEffectView(frame: size)
            blur.material = .popover
            blur.blendingMode = .behindWindow
            blur.state = .active
            blur.wantsLayer = true
            blur.layer?.cornerRadius = 24
            blur.layer?.masksToBounds = true
            hosting.autoresizingMask = [.width, .height]
            blur.addSubview(hosting)
            window.contentView = blur
        }
        window.delegate = self
        return window
    }

    func closePanel() {
        QuoteBubble.shared.hide()
        panel?.close()
    }

    private func show(text: String = "", image: Data? = nil, autoSend: Bool, triggered: Date = Date()) {
        let window = panel ?? makePanel()
        panel = window
        panelHiddenForSettings = false
        chat.reset(text: text, image: image, triggeredAt: triggered)
        let mouse = NSEvent.mouseLocation
        if let frame = (NSScreen.screens.first { $0.frame.contains(mouse) } ?? NSScreen.main)?.visibleFrame {
            window.setFrameOrigin(NSPoint(x: min(max(mouse.x + 16, frame.minX), frame.maxX - window.frame.width),
                                          y: min(max(mouse.y - window.frame.height - 12, frame.minY),
                                                 frame.maxY - window.frame.height)))
        }
        NSApp.activate()
        window.makeKeyAndOrderFront(nil)
        chat.panelShown()
        if autoSend && chat.canSend {
            chat.send()
        } else {
            chat.warm()
        }
        Catalogs.shared.refresh(chat.provider)
    }

    func windowWillClose(_ notification: Notification) {
        panelHiddenForSettings = false
        chat.close()
    }

    @objc private func quit() { NSApp.terminate(nil) }

    /// Panel açıksa kapatılmaz (sohbet silinirdi): yalnızca gizlenir, Ayarlar kapanınca aynı sohbetle geri gelir.
    private var panelHiddenForSettings = false

    @objc func openSettings() {
        if panel?.isVisible == true {
            QuoteBubble.shared.hide()
            panel?.orderOut(nil)
            panelHiddenForSettings = true
        }
        SettingsWindow.shared.show()
    }

    func settingsClosed() {
        guard panelHiddenForSettings else { return }
        panelHiddenForSettings = false
        reveal()
    }
}

@main
struct Program {
    @MainActor
    static func main() {
        // Yardımcı süreç, açılan bağlantıdaki PDF'in metni için: AIaSor --pdf-text dosya.pdf
        let arguments = CommandLine.arguments
        if arguments.count == 3, arguments[1] == "--pdf-text" {
            let text = PDFDocument(url: URL(fileURLWithPath: arguments[2]))?.string ?? ""
            FileHandle.standardOutput.write(Data(text.prefix(400_000).utf8))
            exit(0)
        }
        if arguments.count >= 3, arguments[1] == "--net-check" {  // test: adres açılır mı (yerel ağ koruması)
            for address in arguments.dropFirst(2) {
                print(NetGuard.allows(URL(string: address)) ? "izin" : "engel", address)
            }
            exit(0)
        }
        if arguments.count == 3 || (arguments.count == 5 && arguments[3] == "--test-origin"), arguments[1] == "--net-fetch" {
            // test: güvenli indirme (yönlendirme ve bağlanılan adres denetimi), süre ve boyut
            if arguments.count == 5 { NetGuard.testOrigin = arguments[4] }
            let started = Date(), done = DispatchSemaphore(value: 0), box = DataBox()
            SafeFetch.shared.get(URLRequest(url: URL(string: arguments[2]) ?? URL(fileURLWithPath: "/"), timeoutInterval: 10),
                                 limit: 60 * 1024 * 1024) { data, _ in
                if let data { box.data = data }
                done.signal()
            }
            let finished = done.wait(timeout: .now() + 15) == .success
            print(finished && !box.data.isEmpty ? "indi" : "engel", "bayt=\(box.data.count)",
                  "ms=\(Int(Date().timeIntervalSince(started) * 1000))")
            exit(0)
        }
        if arguments.count == 3, arguments[1] == "--read-timing" {  // geliştirici: dosya okuma süresini ölçer
            let started = Date()
            var page = PageContent()
            PageReader.read(files: [URL(fileURLWithPath: arguments[2])], into: &page)
            let read = Date()
            let visuals = MainActor.assumeIsolated { AppDelegate.encoded(page.visuals, maxSide: 1024) }
            let end = Date()
            print("okuma_ms=\(Int(read.timeIntervalSince(started) * 1000)) kodlama_ms=\(Int(end.timeIntervalSince(read) * 1000))",
                  "karakter=\(page.text.count) baglanti=\(page.links.count) ek_gorsel=\(visuals.count)",
                  "gorsel_kb=\(visuals.reduce(0) { $0 + $1.count } / 1024) pdf_kb=\(page.pdf?.kilobytes ?? 0)")
            exit(0)
        }
        let app = NSApplication.shared
        let delegate = AppDelegate()
        app.setActivationPolicy(.accessory)
        app.delegate = delegate
        withExtendedLifetime(delegate) { app.run() }
    }
}
