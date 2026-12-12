import AppKit
import SwiftUI

// MARK: - Cevap biçimi: madde, kalın, LaTeX formül (hafif: web görünümü yok, yerel metin)

/// Modelin cevabındaki küçük Markdown alt kümesini ve LaTeX'i biçimli metne çevirir.
/// Madde (- / * / 1.), **kalın**, `kod`, $satır içi$ ve $$ayrı satır$$ formüller. Formüller kalın gösterilir;
/// LaTeX kaynağı ipucu (tooltip) olarak durur.
enum AnswerFormat {
    static let size = NSFont.systemFontSize + 1
    static let body = NSFont.systemFont(ofSize: size)
    static let bold = NSFont.boldSystemFont(ofSize: size)
    static let math: NSFont = {
        let base = NSFont.systemFont(ofSize: size, weight: .bold)
        return base.fontDescriptor.withDesign(.serif).flatMap { NSFont(descriptor: $0, size: size) } ?? base
    }()
    static let displayMath: NSFont = {
        let base = NSFont.systemFont(ofSize: size + 2, weight: .bold)
        return base.fontDescriptor.withDesign(.serif).flatMap { NSFont(descriptor: $0, size: size + 2) } ?? base
    }()
    static let code = NSFont.monospacedSystemFont(ofSize: size - 1, weight: .regular)

    private static let display = try! NSRegularExpression(pattern: #"\$\$([\s\S]+?)\$\$|\\\[([\s\S]+?)\\\]"#)
    private static let inline = try! NSRegularExpression(
        pattern: #"\$(?=\S)([^$\n]+?)(?<=\S)\$(?!\d)|\\\((.+?)\\\)|\*\*(.+?)\*\*|`([^`\n]+)`|\[([^\]\n]+)\]\((https?://[^\s)]+)\)"#)
    private static let tableRule = try! NSRegularExpression(pattern: #"^\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?$"#)
    private static let sourcesHeading = try! NSRegularExpression(pattern: #"^(\*\*)?(Kaynaklar|Kaynak|Sources)(\*\*)?:?(\*\*)?$"#,
                                                                 options: .caseInsensitive)
    static let small = NSFont.systemFont(ofSize: size - 2)
    static let cellFont = NSFont.systemFont(ofSize: size - 1)
    static let cellBold = NSFont.boldSystemFont(ofSize: size - 1)
    private static let numbered = try! NSRegularExpression(pattern: #"^(\d{1,2})[.)]\s+"#)

    static func attributed(_ text: String) -> NSAttributedString {
        let output = NSMutableAttributedString()
        let source = text as NSString
        var cursor = 0
        for match in display.matches(in: text, range: NSRange(location: 0, length: source.length)) {
            appendLines(source.substring(with: NSRange(location: cursor, length: match.range.location - cursor)), to: output)
            let groupRange = match.range(at: 1).location != NSNotFound ? match.range(at: 1) : match.range(at: 2)
            appendDisplay(source.substring(with: groupRange), to: output)
            cursor = match.range.location + match.range.length
        }
        appendLines(source.substring(from: cursor), to: output)
        // Sondaki boş satırlar atılır.
        while output.length > 0, output.string.hasSuffix("\n") {
            output.deleteCharacters(in: NSRange(location: output.length - 1, length: 1))
        }
        return output
    }

    private static func paragraph(indent: CGFloat = 0, spacing: CGFloat = 4, center: Bool = false) -> NSParagraphStyle {
        let style = NSMutableParagraphStyle()
        style.paragraphSpacing = spacing
        style.lineSpacing = 1.5
        if indent > 0 {
            style.headIndent = indent
            style.firstLineHeadIndent = 0
            style.tabStops = [NSTextTab(textAlignment: .left, location: indent)]
        }
        if center { style.alignment = .center }
        return style
    }

    /// Formül kaynağı: kopyalarken ve alıntılarken görüntünün yerine bu yazılır.
    static let latexKey = NSAttributedString.Key("aiaLatex")

    static func formula(_ latex: String, display: Bool) -> NSAttributedString {
        let rendered = MathRenderer.render(latex, display: display, size: display ? size + 3 : size + 1.5)
        let attachment = NSTextAttachment()
        attachment.image = rendered.image
        attachment.bounds = CGRect(x: 0, y: -rendered.descent, width: rendered.image.size.width,
                                   height: rendered.image.size.height)
        let result = NSMutableAttributedString(attachment: attachment)
        let source = latex.trimmingCharacters(in: .whitespacesAndNewlines)
        result.addAttributes([.toolTip: "LaTeX: " + source, latexKey: display ? "$$\(source)$$" : "$\(source)$",
                              .font: body], range: NSRange(location: 0, length: result.length))
        return result
    }

    /// Seçilen kısmın düz metni; formül görüntüleri LaTeX kaynağıyla değiştirilir.
    static func plain(_ text: NSAttributedString, range: NSRange) -> String {
        var output = ""
        text.enumerateAttribute(latexKey, in: range) { value, part, _ in
            if let source = value as? String {
                output += source
            } else {
                output += (text.string as NSString).substring(with: part)
            }
        }
        return output.replacingOccurrences(of: "\u{FFFC}", with: "")
    }

    private static func appendDisplay(_ latex: String, to output: NSMutableAttributedString) {
        if output.length > 0, !output.string.hasSuffix("\n") { output.append(NSAttributedString(string: "\n")) }
        let line = NSMutableAttributedString(attributedString: formula(latex, display: true))
        line.append(NSAttributedString(string: "\n", attributes: [.font: body]))
        line.addAttribute(.paragraphStyle, value: paragraph(spacing: 6, center: true),
                          range: NSRange(location: 0, length: line.length))
        output.append(line)
    }

    private static func appendLines(_ chunk: String, to output: NSMutableAttributedString) {
        guard !chunk.isEmpty else { return }
        let lines = chunk.components(separatedBy: "\n")
        var skipUntil = 0
        var sources = false  // "Kaynaklar:" başlığından sonrası küçük ve soluk
        var afterTable = false
        for (index, raw) in lines.enumerated() {
            if index < skipUntil { continue }
            let last = index == lines.count - 1
            var line = raw.trimmingCharacters(in: .whitespaces)
            if line.hasPrefix("|"), index + 1 < lines.count, isTableRule(lines[index + 1]) {
                var rows = [cells(line)]
                var next = index + 2
                while next < lines.count, lines[next].trimmingCharacters(in: .whitespaces).hasPrefix("|") {
                    rows.append(cells(lines[next]))
                    next += 1
                }
                appendTable(rows, to: output)
                afterTable = true
                skipUntil = next
                continue
            }
            if sourcesHeading.firstMatch(in: line, range: NSRange(line.startIndex..., in: line)) != nil { sources = true }
            if line.isEmpty {
                if !last && output.length > 0 && !output.string.hasSuffix("\n") { output.append(NSAttributedString(string: "\n")) }
                continue
            }
            var style = paragraph()
            var prefix = ""
            var font = sources ? small : body
            if line.hasPrefix("- ") || line.hasPrefix("* ") || line.hasPrefix("• ") {
                line = String(line.dropFirst(2))
                prefix = "•\t"
                style = paragraph(indent: 16, spacing: 3)
            } else if let match = numbered.firstMatch(in: line, range: NSRange(line.startIndex..., in: line)),
                      let range = Range(match.range, in: line), let number = Range(match.range(at: 1), in: line) {
                prefix = "\(line[number]).\t"
                line = String(line[range.upperBound...])
                style = paragraph(indent: 20, spacing: 3)
            } else if line.hasPrefix("#") {
                line = line.drop { $0 == "#" }.trimmingCharacters(in: .whitespaces)
                font = bold
            }
            let piece = NSMutableAttributedString()
            if !prefix.isEmpty {
                piece.append(NSAttributedString(string: prefix, attributes: [.font: body, .foregroundColor: NSColor.secondaryLabelColor]))
            }
            appendInline(line, font: font, to: piece)
            if afterTable, let copy = style.mutableCopy() as? NSMutableParagraphStyle {
                copy.paragraphSpacingBefore = 8
                style = copy
                afterTable = false
            }
            if sources {
                piece.addAttribute(.foregroundColor, value: NSColor.secondaryLabelColor, range: NSRange(location: 0, length: piece.length))
            }
            piece.addAttribute(.paragraphStyle, value: style, range: NSRange(location: 0, length: piece.length))
            output.append(piece)
            // Satır sonu: chunk ayrı satır formülle bitiyorsa son satıra da \n eklenmez (formül kendi satırını açar).
            if !last { output.append(NSAttributedString(string: "\n", attributes: [.paragraphStyle: style])) }
        }
    }

    private static func isTableRule(_ line: String) -> Bool {
        let trimmed = line.trimmingCharacters(in: .whitespaces)
        return trimmed.contains("-") && tableRule.firstMatch(in: trimmed, range: NSRange(trimmed.startIndex..., in: trimmed)) != nil
    }

    private static func cells(_ line: String) -> [String] {
        var text = line.trimmingCharacters(in: .whitespaces)
        if text.hasPrefix("|") { text.removeFirst() }
        if text.hasSuffix("|") { text.removeLast() }
        return text.components(separatedBy: "|").map { $0.trimmingCharacters(in: .whitespaces) }
    }

    /// Markdown tablo: yerel NSTextTable (ince çizgi, başlık satırı kalın ve hafif zeminli).
    private static func appendTable(_ rows: [[String]], to output: NSMutableAttributedString) {
        let columns = rows.map(\.count).max() ?? 0
        guard columns > 0 else { return }
        if output.length > 0, !output.string.hasSuffix("\n") { output.append(NSAttributedString(string: "\n")) }
        let table = NSTextTable()
        table.numberOfColumns = columns
        table.layoutAlgorithm = .automaticLayoutAlgorithm
        table.collapsesBorders = true
        table.hidesEmptyCells = false
        table.setWidth(6, type: .absoluteValueType, for: .margin, edge: .minY)  // üstteki ve alttaki metinden boşluk
        table.setWidth(6, type: .absoluteValueType, for: .margin, edge: .maxY)
        for (row, values) in rows.enumerated() {
            for column in 0..<columns {
                let block = NSTextTableBlock(table: table, startingRow: row, rowSpan: 1, startingColumn: column, columnSpan: 1)
                block.setWidth(0.5, type: .absoluteValueType, for: .border)
                block.setBorderColor(NSColor.separatorColor)
                block.setWidth(3, type: .absoluteValueType, for: .padding, edge: .minY)
                block.setWidth(3, type: .absoluteValueType, for: .padding, edge: .maxY)
                block.setWidth(6, type: .absoluteValueType, for: .padding, edge: .minX)
                block.setWidth(6, type: .absoluteValueType, for: .padding, edge: .maxX)
                block.verticalAlignment = .middleAlignment
                if row == 0 { block.backgroundColor = NSColor.labelColor.withAlphaComponent(0.06) }
                let style = NSMutableParagraphStyle()
                style.textBlocks = [block]
                style.lineSpacing = 1
                let cell = NSMutableAttributedString()
                appendInline(column < values.count ? values[column] : "", font: row == 0 ? cellBold : cellFont, to: cell)
                cell.append(NSAttributedString(string: "\n", attributes: [.font: cellFont]))
                cell.addAttribute(.paragraphStyle, value: style, range: NSRange(location: 0, length: cell.length))
                output.append(cell)
            }
        }
    }

    private static func appendInline(_ text: String, font: NSFont, to output: NSMutableAttributedString) {
        let source = text as NSString
        var cursor = 0
        let plain: (String) -> Void = { string in
            guard !string.isEmpty else { return }
            output.append(NSAttributedString(string: string, attributes: [.font: font, .foregroundColor: NSColor.labelColor]))
        }
        for match in inline.matches(in: text, range: NSRange(location: 0, length: source.length)) {
            plain(source.substring(with: NSRange(location: cursor, length: match.range.location - cursor)))
            if match.range(at: 1).location != NSNotFound || match.range(at: 2).location != NSNotFound {
                let range = match.range(at: 1).location != NSNotFound ? match.range(at: 1) : match.range(at: 2)
                output.append(formula(source.substring(with: range), display: false))
            } else if match.range(at: 3).location != NSNotFound {
                appendInline(source.substring(with: match.range(at: 3)), font: NSFontManager.shared.convert(font, toHaveTrait: .boldFontMask), to: output)
            } else if match.range(at: 5).location != NSNotFound {
                // [başlık](adres): yalnızca başlık görünür, tıklayınca tarayıcıda açılır. Yalnızca web ve e-posta
                // adresleri bağlantı olur: model file:// ya da bir uygulama şemasıyla bir şey açtıramaz.
                let title = source.substring(with: match.range(at: 5))
                if let url = URL(string: source.substring(with: match.range(at: 6))),
                   ["http", "https", "mailto"].contains(url.scheme?.lowercased() ?? "") {
                    output.append(NSAttributedString(string: title, attributes: [
                        .font: font, .link: url, .toolTip: url.absoluteString]))
                } else {
                    plain(title)
                }
            } else {
                output.append(NSAttributedString(string: source.substring(with: match.range(at: 4)), attributes: [
                    .font: code, .foregroundColor: NSColor.labelColor,
                    .backgroundColor: NSColor.quaternaryLabelColor.withAlphaComponent(0.25)]))
            }
            cursor = match.range.location + match.range.length
        }
        plain(source.substring(from: cursor))
    }
}

/// LaTeX'i okunur Unicode matematiğe çevirir (V = I·R, x², √(a), α, ∑, ≤ …). Tam bir dizgici değil;
/// yaygın komutları kapsar, bilinmeyeni olduğu gibi bırakır.
enum LatexText {
    static let symbols: [String: String] = [
        "alpha": "α", "beta": "β", "gamma": "γ", "delta": "δ", "epsilon": "ε", "varepsilon": "ε", "zeta": "ζ",
        "eta": "η", "theta": "θ", "vartheta": "ϑ", "iota": "ι", "kappa": "κ", "lambda": "λ", "mu": "μ", "nu": "ν",
        "xi": "ξ", "pi": "π", "rho": "ρ", "sigma": "σ", "tau": "τ", "upsilon": "υ", "phi": "φ", "varphi": "φ",
        "chi": "χ", "psi": "ψ", "omega": "ω", "Gamma": "Γ", "Delta": "Δ", "Theta": "Θ", "Lambda": "Λ", "Xi": "Ξ",
        "Pi": "Π", "Sigma": "Σ", "Phi": "Φ", "Psi": "Ψ", "Omega": "Ω",
        "cdot": "·", "times": "×", "div": "÷", "pm": "±", "mp": "∓", "le": "≤", "leq": "≤", "ge": "≥", "geq": "≥",
        "neq": "≠", "ne": "≠", "approx": "≈", "sim": "∼", "simeq": "≃", "equiv": "≡", "propto": "∝", "infty": "∞",
        "sum": "∑", "prod": "∏", "int": "∫", "iint": "∬", "oint": "∮", "partial": "∂", "nabla": "∇",
        "to": "→", "rightarrow": "→", "leftarrow": "←", "Rightarrow": "⇒", "Leftarrow": "⇐", "leftrightarrow": "↔",
        "Leftrightarrow": "⇔", "mapsto": "↦", "uparrow": "↑", "downarrow": "↓",
        "in": "∈", "notin": "∉", "subset": "⊂", "subseteq": "⊆", "cup": "∪", "cap": "∩", "emptyset": "∅",
        "forall": "∀", "exists": "∃", "neg": "¬", "land": "∧", "lor": "∨", "angle": "∠", "perp": "⊥",
        "parallel": "∥", "circ": "∘", "degree": "°", "ldots": "…", "cdots": "⋯", "dots": "…", "prime": "′",
        "hbar": "ℏ", "ell": "ℓ", "Re": "ℜ", "Im": "ℑ", "langle": "⟨", "rangle": "⟩", "lfloor": "⌊", "rfloor": "⌋",
        "lceil": "⌈", "rceil": "⌉", "star": "⋆", "bullet": "•", "therefore": "∴", "because": "∵", "ohm": "Ω",
        "sin": "sin", "cos": "cos", "tan": "tan", "cot": "cot", "sec": "sec", "csc": "csc", "log": "log", "ln": "ln",
        "exp": "exp", "lim": "lim", "max": "max", "min": "min", "det": "det", "arcsin": "arcsin", "arccos": "arccos",
        "arctan": "arctan", "sinh": "sinh", "cosh": "cosh", "tanh": "tanh",
        "quad": "  ", "qquad": "    ", "displaystyle": "", "textstyle": "", "limits": "", "nolimits": "",
    ]
    static let accents: [String: String] = ["vec": "\u{20D7}", "hat": "\u{0302}", "bar": "\u{0304}",
                                            "overline": "\u{0305}", "dot": "\u{0307}", "ddot": "\u{0308}",
                                            "tilde": "\u{0303}"]
    static let superscripts: [Character: Character] = [
        "0": "⁰", "1": "¹", "2": "²", "3": "³", "4": "⁴", "5": "⁵", "6": "⁶", "7": "⁷", "8": "⁸", "9": "⁹",
        "+": "⁺", "-": "⁻", "−": "⁻", "=": "⁼", "(": "⁽", ")": "⁾", "a": "ᵃ", "b": "ᵇ", "c": "ᶜ", "d": "ᵈ", "e": "ᵉ",
        "f": "ᶠ", "g": "ᵍ", "h": "ʰ", "i": "ⁱ", "j": "ʲ", "k": "ᵏ", "l": "ˡ", "m": "ᵐ", "n": "ⁿ", "o": "ᵒ", "p": "ᵖ",
        "r": "ʳ", "s": "ˢ", "t": "ᵗ", "u": "ᵘ", "v": "ᵛ", "w": "ʷ", "x": "ˣ", "y": "ʸ", "z": "ᶻ", "T": "ᵀ",
        "∘": "°", "°": "°", "′": "′", "'": "′", " ": " "]
    static let subscripts: [Character: Character] = [
        "0": "₀", "1": "₁", "2": "₂", "3": "₃", "4": "₄", "5": "₅", "6": "₆", "7": "₇", "8": "₈", "9": "₉",
        "+": "₊", "-": "₋", "−": "₋", "=": "₌", "(": "₍", ")": "₎", "a": "ₐ", "e": "ₑ", "h": "ₕ", "i": "ᵢ", "j": "ⱼ",
        "k": "ₖ", "l": "ₗ", "m": "ₘ", "n": "ₙ", "o": "ₒ", "p": "ₚ", "r": "ᵣ", "s": "ₛ", "t": "ₜ", "u": "ᵤ", "v": "ᵥ",
        "x": "ₓ", "β": "ᵦ", "γ": "ᵧ", "ρ": "ᵨ", "φ": "ᵩ", "χ": "ᵪ", " ": " "]

    static let superscriptValues = Set(superscripts.values.filter { $0 != " " })
    static let subscriptValues = Set(subscripts.values.filter { $0 != " " })
    /// İki yanına boşluk konan işlemler/ilişkiler (P · t, a ≤ b).
    static let operators: Set<String> = ["cdot", "times", "div", "pm", "mp", "le", "leq", "ge", "geq", "neq", "ne",
                                         "approx", "sim", "simeq", "equiv", "propto", "to", "rightarrow", "leftarrow",
                                         "Rightarrow", "Leftarrow", "leftrightarrow", "Leftrightarrow", "mapsto",
                                         "in", "notin", "subset", "subseteq", "cup", "cap", "land", "lor", "perp", "parallel"]

    static func render(_ latex: String) -> String {
        var parser = Parser(Array(latex.trimmingCharacters(in: .whitespacesAndNewlines)))
        return parser.expression(until: nil)
            .replacingOccurrences(of: "  +", with: " ", options: .regularExpression)
            .replacingOccurrences(of: "([(\\[]) ", with: "$1", options: .regularExpression)
            .replacingOccurrences(of: " ([)\\]])", with: "$1", options: .regularExpression)
            .trimmingCharacters(in: .whitespaces)
    }

    private struct Parser {
        let characters: [Character]
        var index = 0
        init(_ characters: [Character]) { self.characters = characters }

        mutating func expression(until end: Character?) -> String {
            var output = ""
            while index < characters.count {
                let character = characters[index]
                if let end, character == end { index += 1; return output }
                output += token()
            }
            return output
        }

        /// Tek bir öğe: grup, komut, üs/alt simge ya da karakter.
        mutating func token() -> String {
            let character = characters[index]
            index += 1
            switch character {
            case "{": return expression(until: "}")
            case "}": return ""
            case "~": return " "
            case "^": return script(argument(), table: LatexText.superscripts, marker: "^")
            case "_": return script(argument(), table: LatexText.subscripts, marker: "_")
            case "\\": return command()
            case "&": return " "
            default: return String(character)
            }
        }

        mutating func argument() -> String {
            while index < characters.count, characters[index] == " " { index += 1 }
            guard index < characters.count else { return "" }
            return token()
        }

        mutating func command() -> String {
            guard index < characters.count else { return "" }
            let first = characters[index]
            guard first.isLetter else {
                index += 1
                switch first {
                case ",", ";", ":", " ": return " "
                case "!": return ""
                case "\\": return " "
                default: return String(first)
                }
            }
            var name = ""
            while index < characters.count, characters[index].isLetter {
                name.append(characters[index])
                index += 1
            }
            // Harfli komutla harf arasındaki boşluk yutulur (\Delta Q → ΔQ); "\omega = " gibi boşluklar kalır.
            var look = index
            while look < characters.count, characters[look] == " " { look += 1 }
            if look < characters.count, characters[look].isLetter { index = look }
            switch name {
            case "frac", "dfrac", "tfrac", "cfrac":
                let top = argument(), bottom = argument()
                return "\(wrap(top))/\(wrap(bottom))"
            case "sqrt":
                var degree = ""
                if index < characters.count, characters[index] == "[" {
                    index += 1
                    degree = expression(until: "]")
                }
                let body = argument()
                let root = degree == "3" ? "∛" : degree == "4" ? "∜" : (degree.isEmpty ? "" : script(degree, table: LatexText.superscripts, marker: "^")) + "√"
                return root + wrap(body)
            case "text", "mathrm", "mathbf", "mathit", "mathsf", "mathcal", "mathbb", "textbf", "textit",
                 "operatorname", "boldsymbol", "mbox", "textrm", "unit", "si":
                return argument()
            case "left", "right", "big", "Big", "bigg", "Bigg", "bigl", "bigr", "Bigl", "Bigr":
                guard index < characters.count else { return "" }
                if characters[index] == "." { index += 1; return "" }
                return token()
            case "begin", "end":
                _ = argument()
                return ""
            default:
                if let accent = LatexText.accents[name] { return argument() + accent }
                if LatexText.operators.contains(name), let symbol = LatexText.symbols[name] { return " \(symbol) " }
                if let symbol = LatexText.symbols[name] {
                    // Fonksiyon adlarından sonra boşluk: sin x, log n
                    return symbol.first?.isLetter == true && symbol.count > 1 ? symbol + " " : symbol
                }
                return name
            }
        }

        func wrap(_ text: String) -> String {
            let trimmed = text.trimmingCharacters(in: .whitespaces)
            let simple = trimmed.count <= 1 || trimmed.allSatisfy { $0.isNumber || $0 == "." || $0 == "," }
                || trimmed.allSatisfy { $0.isLetter || $0.isNumber || LatexText.superscriptValues.contains($0)
                    || LatexText.subscriptValues.contains($0) }
            return simple ? trimmed : "(\(trimmed))"
        }

        func script(_ text: String, table: [Character: Character], marker: String) -> String {
            let trimmed = text.trimmingCharacters(in: .whitespaces)
            if !trimmed.isEmpty, trimmed.allSatisfy({ table[$0] != nil }) {
                return String(trimmed.map { table[$0]! })
            }
            return trimmed.count <= 1 ? marker + trimmed : "\(marker)(\(trimmed))"
        }
    }
}

// MARK: - Mesaj parçaları: yazı ve alıntı (alıntı, sorunun içinde yazıldığı yerde durur)

enum MessagePart: Equatable {
    case text(String)
    case quote(String)
}

extension Array where Element == MessagePart {
    var hasQuotes: Bool { contains { if case .quote = $0 { return true } else { return false } } }

    /// Modele giden metin: alıntılar yerinde, işaretli.
    var prompt: String {
        map { part -> String in
            switch part {
            case .text(let text): return text
            case .quote(let quote): return "\n[Alıntı: «\(quote)»]\n"
            }
        }.joined(separator: " ")
        .replacingOccurrences(of: " *\n *", with: "\n", options: .regularExpression)
        .trimmingCharacters(in: .whitespacesAndNewlines)
    }

    var plainText: String {
        map { part -> String in
            switch part {
            case .text(let text): return text
            case .quote(let quote): return "«\(quote)»"
            }
        }.joined(separator: " ").trimmingCharacters(in: .whitespacesAndNewlines)
    }
}

// MARK: - Yazı kutusu: alıntılar imlecin olduğu yere yerleşir

/// Taslak: yazı kutusunun içeriği (yazı + alıntı çipleri). SwiftUI'ye hiçbir şey yayımlamaz;
/// yazarken panelin hiçbir parçası yeniden çizilmez.
final class Draft {
    weak var view: ComposerTextView?
    static let quoteKey = NSAttributedString.Key("aiaQuote")

    var parts: [MessagePart] {
        guard let storage = view?.textStorage else { return [] }
        var parts: [MessagePart] = []
        var buffer = ""
        storage.enumerateAttribute(Self.quoteKey, in: NSRange(location: 0, length: storage.length)) { value, range, _ in
            if let quote = value as? String {
                let text = buffer.replacingOccurrences(of: "\u{FFFC}", with: "").trimmingCharacters(in: .whitespacesAndNewlines)
                if !text.isEmpty { parts.append(.text(text)) }
                buffer = ""
                parts.append(.quote(quote))
            } else {
                buffer += (storage.string as NSString).substring(with: range)
            }
        }
        let text = buffer.replacingOccurrences(of: "\u{FFFC}", with: "").trimmingCharacters(in: .whitespacesAndNewlines)
        if !text.isEmpty { parts.append(.text(text)) }
        return parts
    }

    /// Düz yazı (alıntılar «…» olarak). Atanınca kutu bu yazıyla değişir.
    var text: String {
        get { parts.plainText }
        set {
            guard let view else { return }
            view.textStorage?.setAttributedString(NSAttributedString(string: newValue, attributes: view.baseAttributes))
            view.setSelectedRange(NSRange(location: (newValue as NSString).length, length: 0))
            view.contentChanged()
        }
    }

    func clear() { text = "" }

    func focus() {
        guard let view, let window = view.window else { return }
        window.makeFirstResponder(view)
    }

    /// Alıntıyı imlecin olduğu yere çip olarak koyar; imleç çipin arkasına geçer, yazmaya devam edilir.
    func insertQuote(_ quote: String) {
        guard let view, let storage = view.textStorage else { return }
        let cleaned = String(quote.replacingOccurrences(of: "\\s+", with: " ", options: .regularExpression)
            .trimmingCharacters(in: .whitespaces).prefix(800))
        guard !cleaned.isEmpty else { return }
        var range = view.selectedRange()
        if range.location == NSNotFound || range.location > storage.length { range = NSRange(location: storage.length, length: 0) }
        let insert = NSMutableAttributedString()
        let before = range.location > 0 ? (storage.string as NSString).substring(with: NSRange(location: range.location - 1, length: 1)) : "\n"
        if !before.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            insert.append(NSAttributedString(string: " ", attributes: view.baseAttributes))
        }
        insert.append(QuoteChip.make(cleaned, font: view.baseFont))
        insert.append(NSAttributedString(string: " ", attributes: view.baseAttributes))
        storage.replaceCharacters(in: range, with: insert)
        view.setSelectedRange(NSRange(location: range.location + insert.length, length: 0))
        view.typingAttributes = view.baseAttributes
        view.contentChanged()
        focus()
    }
}

/// Yazı kutusundaki alıntı çipi: kısa önizleme; tam alıntı özniteliğinde saklanır.
enum QuoteChip {
    static func make(_ quote: String, font: NSFont) -> NSAttributedString {
        let preview = quote.count > 42 ? String(quote.prefix(40)) + "…" : quote
        let label = NSAttributedString(string: "❝ " + preview, attributes: [
            .font: NSFont.systemFont(ofSize: font.pointSize - 2, weight: .medium)])
        let textSize = label.size()
        let size = NSSize(width: ceil(textSize.width) + 14, height: ceil(textSize.height) + 4)
        let image = NSImage(size: size, flipped: false) { rect in
            NSColor.controlAccentColor.withAlphaComponent(0.22).setFill()
            NSBezierPath(roundedRect: rect.insetBy(dx: 0.5, dy: 0.5), xRadius: 6, yRadius: 6).fill()
            let colored = NSMutableAttributedString(attributedString: label)
            colored.addAttribute(.foregroundColor, value: NSColor.labelColor.withAlphaComponent(0.85),
                                 range: NSRange(location: 0, length: colored.length))
            colored.draw(at: NSPoint(x: 7, y: (rect.height - textSize.height) / 2))
            return true
        }
        let attachment = NSTextAttachment()
        attachment.image = image
        attachment.bounds = CGRect(x: 0, y: font.descender - 1, width: size.width, height: size.height)
        let result = NSMutableAttributedString(attachment: attachment)
        result.addAttributes([Draft.quoteKey: quote, .toolTip: quote, .font: font],
                             range: NSRange(location: 0, length: result.length))
        return result
    }
}

final class ComposerTextView: NSTextView {
    var onSend: (() -> Void)?
    var placeholder = "" { didSet { if placeholder != oldValue { needsDisplay = true } } }
    var maxLines = 7
    let baseFont = NSFont.systemFont(ofSize: NSFont.systemFontSize + 1)
    var baseAttributes: [NSAttributedString.Key: Any] { [.font: baseFont, .foregroundColor: NSColor.labelColor] }

    /// İçerik değişti: yükseklik yeniden hesaplanır, yer tutucu güncellenir.
    func contentChanged() {
        enclosingScrollView?.invalidateIntrinsicContentSize()
        needsDisplay = true
    }

    override func didChangeText() {
        super.didChangeText()
        contentChanged()
    }

    override func keyDown(with event: NSEvent) {
        let isReturn = event.keyCode == 36 || event.keyCode == 76
        if isReturn, !hasMarkedText() {
            let flags = event.modifierFlags.intersection(.deviceIndependentFlagsMask)
            if flags.contains(.shift) || flags.contains(.option) {
                insertNewlineIgnoringFieldEditor(nil)
            } else {
                onSend?()
            }
            return
        }
        super.keyDown(with: event)
    }

    /// Yapıştırılan biçimli metin düz yazıya çevrilir.
    override func paste(_ sender: Any?) { pasteAsPlainText(sender) }

    override func draw(_ dirtyRect: NSRect) {
        super.draw(dirtyRect)
        if string.isEmpty, !placeholder.isEmpty {
            NSAttributedString(string: placeholder, attributes: [.font: baseFont, .foregroundColor: NSColor.placeholderTextColor])
                .draw(at: NSPoint(x: textContainerOrigin.x + (textContainer?.lineFragmentPadding ?? 0), y: textContainerOrigin.y))
        }
    }
}

/// Kaydırma kutusu: içerik kadar uzar, maxLines satırdan sonra kayar.
final class ComposerScrollView: NSScrollView {
    override var intrinsicContentSize: NSSize {
        guard let view = documentView as? ComposerTextView, let layout = view.layoutManager,
              let container = view.textContainer else { return NSSize(width: NSView.noIntrinsicMetric, height: 20) }
        layout.ensureLayout(for: container)
        let line = ceil(layout.defaultLineHeight(for: view.baseFont))
        let used = ceil(layout.usedRect(for: container).height)
        let height = min(max(used, line), line * CGFloat(view.maxLines))
        return NSSize(width: NSView.noIntrinsicMetric, height: height)
    }
}

struct ComposerField: NSViewRepresentable {
    let draft: Draft
    let placeholder: String
    let send: () -> Void

    func makeNSView(context: Context) -> ComposerScrollView {
        let scroll = ComposerScrollView()
        scroll.drawsBackground = false
        scroll.hasVerticalScroller = true
        scroll.autohidesScrollers = true
        scroll.borderType = .noBorder
        let view = ComposerTextView(frame: .zero)
        view.isRichText = true
        view.importsGraphics = false
        view.allowsUndo = true
        view.drawsBackground = false
        view.isAutomaticQuoteSubstitutionEnabled = false
        view.isAutomaticDashSubstitutionEnabled = false
        view.textContainerInset = .zero
        view.textContainer?.lineFragmentPadding = 0
        view.textContainer?.widthTracksTextView = true
        view.isVerticallyResizable = true
        view.isHorizontallyResizable = false
        view.autoresizingMask = [.width]
        view.minSize = .zero
        view.maxSize = NSSize(width: CGFloat.greatestFiniteMagnitude, height: CGFloat.greatestFiniteMagnitude)
        view.font = view.baseFont
        view.typingAttributes = view.baseAttributes
        view.setAccessibilityLabel("Soru")
        scroll.documentView = view
        scroll.setContentHuggingPriority(.defaultHigh, for: .vertical)
        draft.view = view
        return scroll
    }

    func updateNSView(_ scroll: ComposerScrollView, context: Context) {
        guard let view = scroll.documentView as? ComposerTextView else { return }
        view.onSend = send
        view.placeholder = placeholder
        if draft.view !== view { draft.view = view }
    }
}

// MARK: - Seçilebilir cevap metni ve seçimin üstünde beliren "Alıntıla ve sor"

final class AnswerTextView: NSTextView {
    var onQuote: ((String) -> Void)?
    private weak var observedClip: NSClipView?

    var selectedPlain: String {
        let range = selectedRange()
        guard range.length > 0, let storage = textStorage else { return "" }
        return AnswerFormat.plain(storage, range: range).trimmingCharacters(in: .whitespacesAndNewlines)
    }

    override func menu(for event: NSEvent) -> NSMenu? {
        let menu = super.menu(for: event) ?? NSMenu()
        if selectedRange().length > 0 {
            let item = NSMenuItem(title: "Alıntıla ve sor", action: #selector(quoteSelection), keyEquivalent: "")
            item.target = self
            item.image = NSImage(systemSymbolName: "arrowshape.turn.up.left", accessibilityDescription: nil)
            menu.insertItem(item, at: 0)
            menu.insertItem(.separator(), at: 1)
        }
        return menu
    }

    @objc func quoteSelection() {
        let text = selectedPlain
        guard !text.isEmpty else { return }
        QuoteBubble.shared.hide()
        onQuote?(text)
        setSelectedRange(NSRange(location: selectedRange().location + selectedRange().length, length: 0))
    }

    /// Fare bırakılınca (seçim bitince) düğme seçimin hemen üstünde belirir.
    override func mouseDown(with event: NSEvent) {
        QuoteBubble.shared.hide()
        super.mouseDown(with: event)  // seçim takibi fare bırakılana kadar burada sürer
        showBubbleIfNeeded()
    }

    override func keyUp(with event: NSEvent) {
        super.keyUp(with: event)
        if event.modifierFlags.contains(.shift) { showBubbleIfNeeded() }
    }

    func showBubbleIfNeeded() {
        let range = selectedRange()
        guard range.length > 0, !selectedPlain.isEmpty, let window, let layout = layoutManager,
              let container = textContainer else {
            QuoteBubble.shared.hide()
            return
        }
        watchScrolling()
        let glyphs = layout.glyphRange(forCharacterRange: range, actualCharacterRange: nil)
        // Seçimin ilk satırı: düğme onun üstünde, seçimin başladığı yerde.
        var firstLine = NSRect.zero
        layout.enumerateEnclosingRects(forGlyphRange: glyphs, withinSelectedGlyphRange: glyphs, in: container) { rect, stop in
            firstLine = rect
            stop.pointee = true
        }
        let whole = layout.boundingRect(forGlyphRange: glyphs, in: container)
        let origin = textContainerOrigin
        let top = convert(firstLine.offsetBy(dx: origin.x, dy: origin.y), to: nil)
        let bottom = convert(whole.offsetBy(dx: origin.x, dy: origin.y), to: nil)
        // Görünür alanın dışına taşmasın (yukarı kaydırılmış seçim).
        var visible = convert(visibleRect, to: nil)
        if visible.isEmpty { visible = convert(bounds, to: nil) }
        QuoteBubble.shared.show(anchorTop: window.convertToScreen(top), anchorBottom: window.convertToScreen(bottom),
                                visible: window.convertToScreen(visible), parent: window) { [weak self] in
            self?.quoteSelection()
        }
    }

    private func watchScrolling() {
        guard let clip = enclosingScrollView?.contentView, clip !== observedClip else { return }
        observedClip = clip
        clip.postsBoundsChangedNotifications = true
        NotificationCenter.default.addObserver(forName: NSView.boundsDidChangeNotification, object: clip, queue: .main) { _ in
            MainActor.assumeIsolated { QuoteBubble.shared.hide() }
        }
    }
}

/// Seçimin üstünde beliren küçük "↪ Alıntıla ve sor" düğmesi (panelin alt penceresi; odağı çalmaz).
@MainActor
final class QuoteBubble {
    static let shared = QuoteBubble()
    private var panel: NSPanel?
    private var action: (() -> Void)?

    private final class FirstMouseButton: NSButton {
        override func acceptsFirstMouse(for event: NSEvent?) -> Bool { true }
    }

    private func make() -> NSPanel {
        let button = FirstMouseButton(title: " Alıntıla ve sor", target: self, action: #selector(clicked))
        button.isBordered = false
        button.image = NSImage(systemSymbolName: "arrowshape.turn.up.left", accessibilityDescription: nil)
        button.imagePosition = .imageLeading
        button.font = NSFont.systemFont(ofSize: NSFont.systemFontSize, weight: .medium)
        button.contentTintColor = .labelColor
        button.sizeToFit()
        let size = NSSize(width: button.frame.width + 26, height: button.frame.height + 12)
        let effect = NSVisualEffectView(frame: NSRect(origin: .zero, size: size))
        effect.material = .popover
        effect.state = .active
        effect.blendingMode = .behindWindow
        effect.wantsLayer = true
        effect.layer?.cornerRadius = size.height / 2
        effect.layer?.masksToBounds = true
        button.frame.origin = NSPoint(x: 13, y: 6)
        effect.addSubview(button)
        let panel = NSPanel(contentRect: NSRect(origin: .zero, size: size), styleMask: [.borderless, .nonactivatingPanel],
                            backing: .buffered, defer: true)
        panel.isOpaque = false
        panel.backgroundColor = .clear
        panel.hasShadow = true
        panel.becomesKeyOnlyIfNeeded = true
        panel.isReleasedWhenClosed = false
        panel.contentView = effect
        return panel
    }

    func show(anchorTop: NSRect, anchorBottom: NSRect, visible: NSRect, parent: NSWindow, action: @escaping () -> Void) {
        let panel = self.panel ?? make()
        self.panel = panel
        self.action = action
        let size = panel.frame.size
        var x = anchorTop.minX - 6
        x = min(max(x, parent.frame.minX + 8), parent.frame.maxX - size.width - 8)
        var y = anchorTop.maxY + 4                       // seçimin hemen üstü
        if y + size.height > visible.maxY {               // üstte yer yoksa seçimin altına
            y = anchorBottom.minY - size.height - 4
        }
        y = min(max(y, visible.minY), visible.maxY - size.height)
        panel.setFrameOrigin(NSPoint(x: x, y: y))
        if panel.parent !== parent {
            panel.parent?.removeChildWindow(panel)
            parent.addChildWindow(panel, ordered: .above)
        }
        panel.orderFront(nil)
    }

    func hide() {
        guard let panel, panel.isVisible else { return }
        panel.parent?.removeChildWindow(panel)
        panel.orderOut(nil)
    }

    @objc private func clicked() {
        let action = self.action
        hide()
        action?()
    }
}

/// Cevap metni: biçimli, seçilebilir. Metin değişmedikçe yeniden kurulmaz (seçim korunur).
struct AnswerText: NSViewRepresentable {
    let text: String
    let onQuote: (String) -> Void

    func makeCoordinator() -> Coordinator { Coordinator() }

    func makeNSView(context: Context) -> AnswerTextView {
        let view = AnswerTextView(frame: .zero)
        view.isEditable = false
        view.isSelectable = true
        view.drawsBackground = false
        view.isRichText = true
        view.textContainerInset = .zero
        view.textContainer?.lineFragmentPadding = 0
        view.textContainer?.widthTracksTextView = false
        view.isVerticallyResizable = false
        view.isHorizontallyResizable = false
        view.delegate = context.coordinator
        view.setAccessibilityLabel("Cevap")
        return view
    }

    func updateNSView(_ view: AnswerTextView, context: Context) {
        view.onQuote = onQuote
        guard context.coordinator.rendered != text else { return }
        context.coordinator.rendered = text
        context.coordinator.updating = true
        view.textStorage?.setAttributedString(AnswerFormat.attributed(text))
        context.coordinator.updating = false
    }

    func sizeThatFits(_ proposal: ProposedViewSize, nsView: AnswerTextView, context: Context) -> CGSize? {
        let width = max(proposal.width ?? 420, 40)
        guard let container = nsView.textContainer, let layout = nsView.layoutManager else { return nil }
        if container.containerSize.width != width {
            container.containerSize = NSSize(width: width, height: .greatestFiniteMagnitude)
        }
        layout.ensureLayout(for: container)
        return CGSize(width: width, height: max(ceil(layout.usedRect(for: container).height), 1))
    }

    final class Coordinator: NSObject, NSTextViewDelegate {
        var rendered = ""
        var updating = false

        func textViewDidChangeSelection(_ notification: Notification) {
            guard !updating, let view = notification.object as? NSTextView, view.selectedRange().length == 0 else { return }
            DispatchQueue.main.async { MainActor.assumeIsolated { QuoteBubble.shared.hide() } }
        }
    }
}
