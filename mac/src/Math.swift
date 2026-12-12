import AppKit
import CoreText

// MARK: - LaTeX dizgisi (yerel, hafif): STIX Two yazı tipleriyle kutu düzeni

/// Bir formül parçası: genişlik, taban çizgisi üstü (ascent) ve altı (descent); çizim taban çizgisine göre.
final class MathBox {
    let width: CGFloat
    let ascent: CGFloat
    let descent: CGFloat
    let paint: (CGContext, CGFloat, CGFloat) -> Void  // (bağlam, x, taban y) — y yukarı doğru artar

    init(width: CGFloat, ascent: CGFloat, descent: CGFloat, paint: @escaping (CGContext, CGFloat, CGFloat) -> Void) {
        self.width = width
        self.ascent = ascent
        self.descent = descent
        self.paint = paint
    }

    static func space(_ width: CGFloat) -> MathBox { MathBox(width: width, ascent: 0, descent: 0) { _, _, _ in } }

    /// Yan yana dizilim.
    static func row(_ boxes: [MathBox]) -> MathBox {
        let width = boxes.reduce(0) { $0 + $1.width }
        return MathBox(width: width, ascent: boxes.map(\.ascent).max() ?? 0, descent: boxes.map(\.descent).max() ?? 0) {
            context, x, y in
            var cursor = x
            for box in boxes {
                box.paint(context, cursor, y)
                cursor += box.width
            }
        }
    }
}

/// Atom türü: TeX'teki boşluk kuralları için.
enum MathKind { case ord, op, bin, rel, open, close, punct }

struct MathItem {
    var box: MathBox
    var kind: MathKind
    var limits = false  // görüntü stilinde sınırlar üstte/altta (∑, lim); ∫ yanda
}

enum MathStyle: Int {
    case display, text, script, scriptScript
    var scale: CGFloat { [1, 1, 0.74, 0.58][rawValue] }
    var smaller: MathStyle { [.text, .script, .scriptScript, .scriptScript][rawValue] }
    var script: MathStyle { [.script, .script, .scriptScript, .scriptScript][rawValue] }
    var cramped: Bool { rawValue >= 2 }
}

enum MathFont {
    static func italic(_ size: CGFloat) -> CTFont { CTFontCreateWithName("STIXTwoText-Italic" as CFString, size, nil) }
    static func upright(_ size: CGFloat) -> CTFont { CTFontCreateWithName("STIXTwoText" as CFString, size, nil) }
    static func bold(_ size: CGFloat) -> CTFont { CTFontCreateWithName("STIXTwoText_Bold" as CFString, size, nil) }
    static func symbol(_ size: CGFloat) -> CTFont { CTFontCreateWithName("STIXTwoMath-Regular" as CFString, size, nil) }
}

/// Bir yazı parçasını kutuya çevirir. Yükseklik glifin gerçek sınırından alınır (kesirler sıkı durur).
func mathText(_ string: String, font: CTFont, tight: Bool = true) -> MathBox {
    let attributed = NSAttributedString(string: string, attributes: [
        NSAttributedString.Key(kCTFontAttributeName as String): font,
        NSAttributedString.Key(kCTForegroundColorFromContextAttributeName as String): true])
    let line = CTLineCreateWithAttributedString(attributed)
    var typoAscent: CGFloat = 0, typoDescent: CGFloat = 0
    let width = CGFloat(CTLineGetTypographicBounds(line, &typoAscent, &typoDescent, nil))
    let bounds = CTLineGetBoundsWithOptions(line, .useGlyphPathBounds)
    let size = CTFontGetSize(font)
    // Küçük harflerde bile en az x-yüksekliği kadar; boş bırakılan "taban altı" sıfır.
    let ascent = tight ? max(bounds.maxY, CTFontGetXHeight(font)) : typoAscent
    let descent = tight ? max(-bounds.minY, 0) : typoDescent
    _ = size
    return MathBox(width: width, ascent: ascent, descent: descent) { context, x, y in
        context.textMatrix = .identity
        context.textPosition = CGPoint(x: x, y: y)
        CTLineDraw(line, context)
    }
}

/// LaTeX → kutu. Yaygın komutları kapsar; bilinmeyen komut düz yazıyla gösterilir.
struct MathParser {
    private let characters: [Character]
    private var index = 0
    let size: CGFloat

    init(_ latex: String, size: CGFloat) {
        characters = Array(latex)
        self.size = size
    }

    static let binaries: Set<String> = ["+", "−", "-", "*", "·", "×", "÷", "±", "∓", "∪", "∩", "∧", "∨", "∘", "⋆"]
    static let relations: Set<String> = ["=", "<", ">", "≤", "≥", "≠", "≈", "∼", "≃", "≡", "∝", "→", "←", "⇒", "⇐",
                                         "↔", "⇔", "↦", "↑", "↓", "∈", "∉", "⊂", "⊆", "⊥", "∥", ":", "≔"]
    static let bigOperators: [String: String] = ["sum": "∑", "prod": "∏", "int": "∫", "iint": "∬", "iiint": "∭",
                                                 "oint": "∮", "bigcup": "⋃", "bigcap": "⋂", "coprod": "∐"]
    static let functions: Set<String> = ["sin", "cos", "tan", "cot", "sec", "csc", "log", "ln", "exp", "lim", "max",
                                         "min", "det", "arcsin", "arccos", "arctan", "sinh", "cosh", "tanh", "sup",
                                         "inf", "arg", "deg", "dim", "gcd", "lg", "Pr", "mod"]
    static let limitFunctions: Set<String> = ["lim", "max", "min", "sup", "inf", "det", "gcd", "Pr"]
    static let uprightGreek: Set<String> = ["Gamma", "Delta", "Theta", "Lambda", "Xi", "Pi", "Sigma", "Upsilon", "Phi",
                                            "Psi", "Omega"]

    mutating func parse(style: MathStyle) -> MathBox {
        layout(list(style: style, until: nil), style: style)
    }

    // MARK: Dizilim ve boşluklar

    func layout(_ items: [MathItem], style: MathStyle) -> MathBox {
        let em = size * style.scale
        var boxes: [MathBox] = []
        var previous: MathKind?
        var items = items
        // Başta ya da açılış/ilişki/işlemden sonra gelen ikili işlem tekli olur (−x).
        for index in items.indices where items[index].kind == .bin {
            let before = index == 0 ? nil : items[index - 1].kind
            if before == nil || [.bin, .rel, .open, .punct, .op].contains(before!) { items[index].kind = .ord }
            if index == items.count - 1 { items[index].kind = .ord }
        }
        for item in items {
            if let previous {
                let gap = spacing(previous, item.kind, script: style.cramped)
                if gap > 0 { boxes.append(.space(gap * em)) }
            }
            boxes.append(item.box)
            previous = item.kind
        }
        return .row(boxes)
    }

    private func spacing(_ left: MathKind, _ right: MathKind, script: Bool) -> CGFloat {
        let thin: CGFloat = 3 / 18, medium: CGFloat = 4 / 18, thick: CGFloat = 5 / 18
        switch (left, right) {
        case (_, .bin), (.bin, _): return script ? 0 : medium
        case (_, .rel), (.rel, _): return script ? 0 : thick
        case (.punct, _): return script ? 0 : thin
        case (.op, .ord), (.ord, .op), (.op, .op), (.close, .op): return thin
        default: return 0
        }
    }

    // MARK: Ayrıştırma

    private var atEnd: Bool { index >= characters.count }
    private var current: Character? { atEnd ? nil : characters[index] }

    private mutating func skipSpaces() {
        while let character = current, character.isWhitespace { index += 1 }
    }

    private mutating func list(style: MathStyle, until end: Character?, stopAtRight: Bool = false) -> [MathItem] {
        var items: [MathItem] = []
        while true {
            skipSpaces()
            guard let character = current else { break }
            if let end, character == end { index += 1; break }
            if stopAtRight, character == "\\", lookahead("right") { break }
            if character == "^" || character == "_" {
                // Tabansız üs/alt simge: boş tabana bağlanır.
                items.append(scripts(on: MathItem(box: .space(0), kind: .ord), style: style))
                continue
            }
            guard var item = atom(style: style) else { continue }
            skipSpaces()
            if current == "^" || current == "_" || current == "'" { item = scripts(on: item, style: style) }
            items.append(item)
        }
        return items
    }

    private func lookahead(_ word: String) -> Bool {
        let letters = Array(word)
        guard index + letters.count < characters.count else { return false }
        for (offset, letter) in letters.enumerated() where characters[index + 1 + offset] != letter { return false }
        let after = index + 1 + letters.count
        return after >= characters.count || !characters[after].isLetter
    }

    /// Bir argüman: {grup} ya da tek öğe.
    private mutating func argument(style: MathStyle) -> MathBox {
        skipSpaces()
        guard let character = current else { return .space(0) }
        if character == "{" {
            index += 1
            return layout(list(style: style, until: "}"), style: style)
        }
        return atom(style: style)?.box ?? .space(0)
    }

    private mutating func rawGroup() -> String {
        skipSpaces()
        guard current == "{" else {
            if let character = current { index += 1; return String(character) }
            return ""
        }
        index += 1
        var depth = 1, text = ""
        while let character = current {
            index += 1
            if character == "{" { depth += 1 }
            if character == "}" { depth -= 1; if depth == 0 { break } }
            text.append(character)
        }
        return text
    }

    private mutating func atom(style: MathStyle) -> MathItem? {
        guard let character = current else { return nil }
        let em = size * style.scale
        index += 1
        switch character {
        case "{":
            return MathItem(box: layout(list(style: style, until: "}"), style: style), kind: .ord)
        case "}":
            return nil
        case "\\":
            return command(style: style)
        case "~":
            return MathItem(box: .space(em * 0.33), kind: .ord)
        case "&":
            return MathItem(box: .space(em * 0.5), kind: .ord)
        case "'":
            return MathItem(box: mathText("′", font: MathFont.upright(em)), kind: .ord)
        default:
            if character.isNumber {
                var number = String(character)
                while let next = current, next.isNumber || (next == "." && index + 1 < characters.count
                                                             && characters[index + 1].isNumber) {
                    number.append(next)
                    index += 1
                }
                return MathItem(box: mathText(number, font: MathFont.upright(em)), kind: .ord)
            }
            if character.isLetter {
                return MathItem(box: mathText(String(character), font: MathFont.italic(em)), kind: .ord)
            }
            let symbol = character == "-" ? "−" : character == "*" ? "∗" : String(character)
            let kind: MathKind = Self.binaries.contains(symbol) ? .bin : Self.relations.contains(symbol) ? .rel
                : "([".contains(character) ? .open : ")]".contains(character) ? .close
                : ",;".contains(character) ? .punct : .ord
            return MathItem(box: mathText(symbol, font: MathFont.symbol(em)), kind: kind)
        }
    }

    private mutating func command(style: MathStyle) -> MathItem? {
        let em = size * style.scale
        guard let first = current else { return nil }
        guard first.isLetter else {
            index += 1
            switch first {
            case ",": return MathItem(box: .space(em * 3 / 18), kind: .ord)
            case ":", ">": return MathItem(box: .space(em * 4 / 18), kind: .ord)
            case ";": return MathItem(box: .space(em * 5 / 18), kind: .ord)
            case " ": return MathItem(box: .space(em * 0.33), kind: .ord)
            case "!": return MathItem(box: .space(-em * 3 / 18), kind: .ord)
            case "\\": return MathItem(box: .space(em), kind: .ord)
            case "{": return MathItem(box: mathText("{", font: MathFont.symbol(em)), kind: .open)
            case "}": return MathItem(box: mathText("}", font: MathFont.symbol(em)), kind: .close)
            case "|": return MathItem(box: mathText("‖", font: MathFont.symbol(em)), kind: .ord)
            default: return MathItem(box: mathText(String(first), font: MathFont.upright(em)), kind: .ord)
            }
        }
        var name = ""
        while let character = current, character.isLetter {
            name.append(character)
            index += 1
        }
        switch name {
        case "frac", "dfrac", "tfrac", "cfrac", "binom":
            let inner: MathStyle = name == "dfrac" ? .text : name == "tfrac" ? .script : style.smaller
            let top = argument(style: inner), bottom = argument(style: inner)
            let box = fraction(top, bottom, style: style, rule: name != "binom")
            if name == "binom" {
                return MathItem(box: fenced(box, open: "(", close: ")", style: style), kind: .ord)
            }
            return MathItem(box: box, kind: .ord)
        case "sqrt":
            var degree: MathBox?
            skipSpaces()
            if current == "[" {
                index += 1
                degree = layout(list(style: .scriptScript, until: "]"), style: .scriptScript)
            }
            return MathItem(box: radical(argument(style: style), degree: degree, style: style), kind: .ord)
        case "text", "textrm", "mbox", "mathrm", "operatorname", "textnormal", "unit", "si", "textup":
            let raw = rawGroup()
            let font = name.hasPrefix("text") || name == "mbox" ? MathFont.upright(em) : MathFont.upright(em)
            let text = name == "mathrm" || name == "operatorname" ? raw.replacingOccurrences(of: " ", with: "") : raw
            return MathItem(box: mathText(text.replacingOccurrences(of: "\\", with: ""), font: font),
                            kind: name == "operatorname" ? .op : .ord)
        case "textbf", "mathbf", "boldsymbol", "bm":
            return MathItem(box: mathText(rawGroup().replacingOccurrences(of: "\\", with: ""), font: MathFont.bold(em)),
                            kind: .ord)
        case "textit", "mathit", "mathsf", "mathtt", "mathcal", "mathscr", "mathfrak", "emph":
            return MathItem(box: mathText(rawGroup(), font: MathFont.italic(em)), kind: .ord)
        case "mathbb":
            let map: [Character: String] = ["R": "ℝ", "N": "ℕ", "Z": "ℤ", "Q": "ℚ", "C": "ℂ", "P": "ℙ"]
            return MathItem(box: mathText(rawGroup().map { map[$0] ?? String($0) }.joined(), font: MathFont.symbol(em)),
                            kind: .ord)
        case "left":
            let open = delimiter()
            let inner = layout(list(style: style, until: nil, stopAtRight: true), style: style)
            var close = ""
            if current == "\\", lookahead("right") {
                index += 6
                close = delimiter()
            }
            return MathItem(box: fenced(inner, open: open, close: close, style: style), kind: .ord)
        case "right":
            _ = delimiter()
            return nil
        case "big", "Big", "bigg", "Bigg", "bigl", "bigr", "Bigl", "Bigr", "biggl", "biggr", "Biggl", "Biggr":
            let symbol = delimiter()
            let factor: CGFloat = name.hasPrefix("Bigg") ? 2.4 : name.hasPrefix("bigg") ? 2.0 : name.hasPrefix("Big") ? 1.6 : 1.25
            let box = stretched(symbol, height: em * factor, style: style)
            return MathItem(box: box, kind: name.hasSuffix("l") ? .open : name.hasSuffix("r") ? .close : .ord)
        case "begin", "end":
            _ = rawGroup()
            return nil
        case "vec", "hat", "widehat", "bar", "overline", "dot", "ddot", "tilde", "widetilde", "underline":
            return MathItem(box: accent(name, argument(style: style), style: style), kind: .ord)
        case "quad": return MathItem(box: .space(em), kind: .ord)
        case "qquad": return MathItem(box: .space(em * 2), kind: .ord)
        case "displaystyle", "textstyle", "limits", "nolimits", "mathrel", "mathbin", "mathop":
            return nil
        default:
            if let symbol = Self.bigOperators[name] {
                let display = style == .display
                let scale: CGFloat = display ? (name.contains("int") ? 1.75 : 1.45) : (name.contains("int") ? 1.25 : 1.05)
                return MathItem(box: centered(mathText(symbol, font: MathFont.symbol(em * scale)), style: style), kind: .op,
                                limits: !name.contains("int"))
            }
            if Self.functions.contains(name) {
                return MathItem(box: mathText(name, font: MathFont.upright(em)), kind: .op,
                                limits: Self.limitFunctions.contains(name))
            }
            if let symbol = LatexText.symbols[name] {
                let italic = !Self.uprightGreek.contains(name) && name.first?.isLowercase == true
                    && symbol.unicodeScalars.first.map { (0x3B1...0x3C9).contains($0.value) || $0.value == 0x3D1 } == true
                let font = italic ? MathFont.italic(em) : MathFont.symbol(em)
                let kind: MathKind = Self.binaries.contains(symbol) ? .bin : Self.relations.contains(symbol) ? .rel
                    : ["langle", "lfloor", "lceil"].contains(name) ? .open
                    : ["rangle", "rfloor", "rceil"].contains(name) ? .close : .ord
                if symbol.trimmingCharacters(in: .whitespaces).isEmpty {
                    return MathItem(box: .space(em * CGFloat(symbol.count) / 2), kind: .ord)
                }
                return MathItem(box: mathText(symbol, font: font), kind: kind)
            }
            return MathItem(box: mathText(name, font: MathFont.upright(em)), kind: .ord)
        }
    }

    private mutating func delimiter() -> String {
        skipSpaces()
        guard let character = current else { return "" }
        index += 1
        if character == "." { return "" }
        if character == "\\" {
            var name = ""
            while let next = current, next.isLetter { name.append(next); index += 1 }
            if name.isEmpty, let next = current { index += 1; return next == "|" ? "‖" : String(next) }
            return ["langle": "⟨", "rangle": "⟩", "lfloor": "⌊", "rfloor": "⌋", "lceil": "⌈", "rceil": "⌉",
                    "vert": "|", "Vert": "‖", "lbrace": "{", "rbrace": "}"][name] ?? ""
        }
        return String(character)
    }

    // MARK: Yapılar

    private func axis(_ style: MathStyle) -> CGFloat { size * style.scale * 0.25 }

    /// Ana eksene ortalanmış büyük işlem (∑, ∫).
    private func centered(_ box: MathBox, style: MathStyle) -> MathBox {
        let middle = (box.ascent - box.descent) / 2
        let shift = axis(style) - middle
        return MathBox(width: box.width, ascent: box.ascent + shift, descent: box.descent - shift) { context, x, y in
            box.paint(context, x, y + shift)
        }
    }

    private func fraction(_ top: MathBox, _ bottom: MathBox, style: MathStyle, rule: Bool) -> MathBox {
        let em = size * style.scale
        let thickness = rule ? max(em * 0.05, 0.9) : 0
        let gap = style == .display ? em * 0.16 : em * 0.1
        let side = em * 0.12
        let width = max(top.width, bottom.width) + side * 2
        let axisHeight = axis(style)
        let topBase = axisHeight + thickness / 2 + gap + top.descent
        let bottomBase = axisHeight - thickness / 2 - gap - bottom.ascent
        return MathBox(width: width, ascent: topBase + top.ascent, descent: -bottomBase + bottom.descent) { context, x, y in
            top.paint(context, x + (width - top.width) / 2, y + topBase)
            bottom.paint(context, x + (width - bottom.width) / 2, y + bottomBase)
            if thickness > 0 {
                context.fill(CGRect(x: x + side * 0.5, y: y + axisHeight - thickness / 2,
                                    width: width - side, height: thickness))
            }
        }
    }

    private func radical(_ body: MathBox, degree: MathBox?, style: MathStyle) -> MathBox {
        let em = size * style.scale
        let thickness = max(em * 0.05, 0.9)
        let gap = em * 0.12
        let top = body.ascent + gap + thickness / 2
        let bottom = -(body.descent + em * 0.04)
        let signWidth = em * 0.56
        let lead = degree.map { max($0.width - signWidth * 0.45, 0) } ?? 0
        let width = lead + signWidth + body.width + em * 0.08
        return MathBox(width: width, ascent: top + thickness, descent: -bottom) { context, x, y in
            let start = x + lead
            let middle = y + bottom + (top - bottom) * 0.42
            context.saveGState()
            context.setLineWidth(thickness)
            context.setLineJoin(.round)
            context.setLineCap(.round)
            context.move(to: CGPoint(x: start + em * 0.04, y: middle - em * 0.02))
            context.addLine(to: CGPoint(x: start + em * 0.15, y: middle + em * 0.05))
            context.strokePath()
            context.setLineWidth(thickness * 1.5)
            context.move(to: CGPoint(x: start + em * 0.15, y: middle + em * 0.04))
            context.addLine(to: CGPoint(x: start + em * 0.29, y: y + bottom))
            context.strokePath()
            context.setLineWidth(thickness)
            context.move(to: CGPoint(x: start + em * 0.29, y: y + bottom))
            context.addLine(to: CGPoint(x: start + signWidth, y: y + top))
            context.addLine(to: CGPoint(x: start + signWidth + body.width + em * 0.08, y: y + top))
            context.strokePath()
            context.restoreGState()
            body.paint(context, start + signWidth, y)
            if let degree {
                degree.paint(context, max(x, start + signWidth * 0.45 - degree.width), middle + em * 0.08 + degree.descent)
            }
        }
    }

    /// Yüksekliğe göre uzatılmış ayraç: glif dikeyde ölçeklenir.
    private func stretched(_ symbol: String, height: CGFloat, style: MathStyle) -> MathBox {
        guard !symbol.isEmpty else { return .space(size * style.scale * 0.1) }
        let em = size * style.scale
        let glyph = mathText(symbol, font: MathFont.symbol(em))
        let natural = glyph.ascent + glyph.descent
        guard natural > 0, height > natural * 1.05 else { return centered(glyph, style: style) }
        let scaleY = height / natural
        let scaleX = min(1 + (scaleY - 1) * 0.25, 1.6)
        let middle = axis(style)
        let width = glyph.width * scaleX
        return MathBox(width: width, ascent: middle + height / 2, descent: height / 2 - middle) { context, x, y in
            context.saveGState()
            // Glifin dikey ortası eksene gelsin.
            let glyphMiddle = (glyph.ascent - glyph.descent) / 2
            context.translateBy(x: x, y: y + middle)
            context.scaleBy(x: scaleX, y: scaleY)
            glyph.paint(context, 0, -glyphMiddle)
            context.restoreGState()
        }
    }

    private func fenced(_ inner: MathBox, open: String, close: String, style: MathStyle) -> MathBox {
        let middle = axis(style)
        let height = max(inner.ascent - middle, inner.descent + middle) * 2 + size * style.scale * 0.1
        var boxes: [MathBox] = []
        if !open.isEmpty { boxes.append(stretched(open, height: height, style: style)) }
        boxes.append(.space(size * style.scale * 0.04))
        boxes.append(inner)
        boxes.append(.space(size * style.scale * 0.04))
        if !close.isEmpty { boxes.append(stretched(close, height: height, style: style)) }
        return .row(boxes)
    }

    private func accent(_ name: String, _ base: MathBox, style: MathStyle) -> MathBox {
        let em = size * style.scale
        let thickness = max(em * 0.05, 0.9)
        if ["bar", "overline", "underline"].contains(name) {
            let under = name == "underline"
            let rise = under ? -(base.descent + em * 0.12) : base.ascent + em * 0.1
            return MathBox(width: base.width, ascent: under ? base.ascent : rise + thickness,
                           descent: under ? -rise + thickness : base.descent) { context, x, y in
                base.paint(context, x, y)
                context.fill(CGRect(x: x + em * 0.04, y: y + rise, width: base.width - em * 0.08, height: thickness))
            }
        }
        if name == "vec" {
            let mark = mathText("→", font: MathFont.symbol(em * 0.62))
            let rise = base.ascent + em * 0.06 + mark.descent
            let width = max(base.width, mark.width)
            return MathBox(width: width, ascent: rise + mark.ascent, descent: base.descent) { context, x, y in
                base.paint(context, x + (width - base.width) / 2, y)
                mark.paint(context, x + (width - mark.width) / 2 + em * 0.05, y + rise)
            }
        }
        // Şapka, dalga ve nokta çizgiyle çizilir (glif metrikleri yazı tipleri arasında tutarsız).
        let wide = name.hasPrefix("wide")
        let markWidth = wide ? max(base.width * 0.9, em * 0.4) : em * 0.32
        let markHeight = em * (name.contains("dot") ? 0.08 : 0.11)
        let rise = base.ascent + em * 0.08
        return MathBox(width: base.width, ascent: rise + markHeight + thickness, descent: base.descent) { context, x, y in
            base.paint(context, x, y)
            let center = x + base.width / 2 + em * 0.04  // italik eğim için hafif sağa
            let left = center - markWidth / 2, top = y + rise + markHeight
            context.saveGState()
            context.setLineWidth(thickness)
            context.setLineCap(.round)
            context.setLineJoin(.round)
            switch name {
            case "dot", "ddot":
                let radius = em * 0.045
                let centers = name == "dot" ? [center] : [center - em * 0.09, center + em * 0.09]
                for dotX in centers {
                    context.fillEllipse(in: CGRect(x: dotX - radius, y: y + rise, width: radius * 2, height: radius * 2))
                }
            case "tilde", "widetilde":
                context.move(to: CGPoint(x: left, y: y + rise))
                context.addCurve(to: CGPoint(x: left + markWidth, y: top),
                                 control1: CGPoint(x: left + markWidth * 0.35, y: top + markHeight),
                                 control2: CGPoint(x: left + markWidth * 0.65, y: y + rise - markHeight))
                context.strokePath()
            default:
                context.move(to: CGPoint(x: left, y: y + rise))
                context.addLine(to: CGPoint(x: center, y: top))
                context.addLine(to: CGPoint(x: left + markWidth, y: y + rise))
                context.strokePath()
            }
            context.restoreGState()
        }
    }

    /// Üs ve alt simge; görüntü stilinde büyük işlemlerin sınırları üstte/altta.
    private mutating func scripts(on base: MathItem, style: MathStyle) -> MathItem {
        var superscript: MathBox?, subscriptBox: MathBox?
        let small = style.script
        while let character = current, character == "^" || character == "_" || character == "'" {
            index += 1
            if character == "'" {
                superscript = mathText("′", font: MathFont.upright(size * small.scale))
            } else if character == "^" {
                superscript = argument(style: small)
            } else {
                subscriptBox = argument(style: small)
            }
            skipSpaces()
        }
        let em = size * style.scale
        let limits = base.limits && style == .display
        if limits {
            return MathItem(box: stacked(base.box, above: superscript, below: subscriptBox, em: em), kind: .op)
        }
        var supShift = max(em * 0.42, base.box.ascent - em * 0.22)
        var subShift = max(em * 0.2, base.box.descent + em * 0.08)
        if let superscript, let subscriptBox {
            subShift = max(subShift, em * 0.28)
            let clearance = (supShift - superscript.descent) - (subscriptBox.ascent - subShift)
            if clearance < em * 0.12 { supShift += (em * 0.12 - clearance) / 2; subShift += (em * 0.12 - clearance) / 2 }
        }
        let gap = em * 0.04
        let scriptWidth = max(superscript?.width ?? 0, subscriptBox?.width ?? 0)
        let ascent = max(base.box.ascent, superscript.map { supShift + $0.ascent } ?? 0)
        let descent = max(base.box.descent, subscriptBox.map { subShift + $0.descent } ?? 0)
        let box = MathBox(width: base.box.width + gap + scriptWidth + em * 0.03, ascent: ascent, descent: descent) {
            context, x, y in
            base.box.paint(context, x, y)
            superscript?.paint(context, x + base.box.width + gap, y + supShift)
            subscriptBox?.paint(context, x + base.box.width + gap * 0.5, y - subShift)
        }
        return MathItem(box: box, kind: base.kind == .op ? .op : .ord)
    }

    private func stacked(_ base: MathBox, above: MathBox?, below: MathBox?, em: CGFloat) -> MathBox {
        let gap = em * 0.12
        let width = max(base.width, above?.width ?? 0, below?.width ?? 0)
        let upper = above.map { base.ascent + gap + $0.descent } ?? 0
        let lower = below.map { base.descent + gap + $0.ascent } ?? 0
        return MathBox(width: width, ascent: above.map { upper + $0.ascent } ?? base.ascent,
                       descent: below.map { lower + $0.descent } ?? base.descent) { context, x, y in
            base.paint(context, x + (width - base.width) / 2, y)
            if let above { above.paint(context, x + (width - above.width) / 2, y + upper) }
            if let below { below.paint(context, x + (width - below.width) / 2, y - lower) }
        }
    }
}

/// Formülü metin içine yerleşecek görüntüye çevirir; sonuç önbellekte tutulur (akış sırasında yeniden dizilmez).
enum MathRenderer {
    final class Rendered {
        let image: NSImage
        let descent: CGFloat
        init(image: NSImage, descent: CGFloat) { self.image = image; self.descent = descent }
    }

    nonisolated(unsafe) private static let cache = NSCache<NSString, Rendered>()

    static func render(_ latex: String, display: Bool, size: CGFloat) -> Rendered {
        let key = "\(display ? "D" : "T")\(size)|\(latex)" as NSString
        if let cached = cache.object(forKey: key) { return cached }
        var parser = MathParser(latex.trimmingCharacters(in: .whitespacesAndNewlines), size: size)
        let box = parser.parse(style: display ? .display : .text)
        let pad: CGFloat = display ? 3 : 1.5
        let imageSize = NSSize(width: ceil(box.width + pad * 2), height: ceil(box.ascent + box.descent + pad * 2))
        // Çizim her gösterimde yapılır: renk o anki görünüme (koyu/açık) uyar.
        let image = NSImage(size: imageSize, flipped: false) { _ in
            guard let context = NSGraphicsContext.current?.cgContext else { return false }
            let color = NSColor.labelColor.cgColor
            context.setFillColor(color)
            context.setStrokeColor(color)
            box.paint(context, pad, pad + box.descent)
            return true
        }
        let rendered = Rendered(image: image, descent: box.descent + pad)
        cache.setObject(rendered, forKey: key)
        return rendered
    }
}
