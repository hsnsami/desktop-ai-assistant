// LaTeX → RTF: üst/alt simge, kesir, kök, Yunan harfleri ve işaretler. Cambria Math ile çizilir.
// Mac'teki tam dizgi (STIX Two) kadar değil; cevaplardaki kısa formüller için okunaklı bir karşılık.
package main

import (
	"strings"
	"unicode/utf8"
)

var mathSymbols = map[string]string{
	"alpha": "α", "beta": "β", "gamma": "γ", "delta": "δ", "epsilon": "ε", "varepsilon": "ε", "zeta": "ζ",
	"eta": "η", "theta": "θ", "vartheta": "ϑ", "iota": "ι", "kappa": "κ", "lambda": "λ", "mu": "μ", "nu": "ν",
	"xi": "ξ", "pi": "π", "rho": "ρ", "sigma": "σ", "tau": "τ", "upsilon": "υ", "phi": "φ", "varphi": "φ",
	"chi": "χ", "psi": "ψ", "omega": "ω", "Gamma": "Γ", "Delta": "Δ", "Theta": "Θ", "Lambda": "Λ", "Xi": "Ξ",
	"Pi": "Π", "Sigma": "Σ", "Phi": "Φ", "Psi": "Ψ", "Omega": "Ω",
	"cdot": "·", "times": "×", "div": "÷", "pm": "±", "mp": "∓", "le": "≤", "leq": "≤", "ge": "≥", "geq": "≥",
	"neq": "≠", "ne": "≠", "approx": "≈", "sim": "∼", "simeq": "≃", "equiv": "≡", "propto": "∝", "infty": "∞",
	"to": "→", "rightarrow": "→", "leftarrow": "←", "Rightarrow": "⇒", "Leftarrow": "⇐", "leftrightarrow": "↔",
	"Leftrightarrow": "⇔", "implies": "⇒", "iff": "⇔", "mapsto": "↦",
	"sum": "∑", "prod": "∏", "int": "∫", "iint": "∬", "oint": "∮", "partial": "∂", "nabla": "∇",
	"in": "∈", "notin": "∉", "subset": "⊂", "subseteq": "⊆", "supset": "⊃", "cup": "∪", "cap": "∩",
	"emptyset": "∅", "forall": "∀", "exists": "∃", "neg": "¬", "land": "∧", "lor": "∨", "angle": "∠",
	"perp": "⊥", "parallel": "∥", "degree": "°", "circ": "∘", "ldots": "…", "cdots": "⋯", "dots": "…",
	"hbar": "ħ", "ell": "ℓ", "Re": "ℜ", "Im": "ℑ", "langle": "⟨", "rangle": "⟩", "lfloor": "⌊", "rfloor": "⌋",
	"lceil": "⌈", "rceil": "⌉", "star": "⋆", "ast": "∗", "bullet": "•", "prime": "′",
	"sin": "sin", "cos": "cos", "tan": "tan", "cot": "cot", "sec": "sec", "csc": "csc", "log": "log", "ln": "ln",
	"exp": "exp", "lim": "lim", "max": "max", "min": "min", "det": "det", "arcsin": "arcsin", "arccos": "arccos",
	"arctan": "arctan", "sinh": "sinh", "cosh": "cosh", "tanh": "tanh",
	"{": "{", "}": "}", "%": "%", "$": "$", "&": "&", "#": "#", "_": "_", "|": "‖", "\\": "\n",
	",": " ", ";": " ", ":": " ", "!": "", " ": " ", "quad": "  ", "qquad": "    ",
}

// Komut adından sonra gelen grubu olduğu gibi gösterenler.
var mathText = map[string]bool{"text": true, "mathrm": true, "mathit": true, "operatorname": true, "textrm": true,
	"mathsf": true, "mathcal": true, "mathbb": true, "boldsymbol": true, "textit": true, "mbox": true, "displaystyle": false}

type mathParser struct {
	src string
	pos int
}

func (p *mathParser) peek() byte {
	if p.pos < len(p.src) {
		return p.src[p.pos]
	}
	return 0
}

func (p *mathParser) command() string {
	start := p.pos
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			p.pos++
			continue
		}
		break
	}
	if p.pos == start && p.pos < len(p.src) { // tek karakterli komut: \, \{ \\ …
		p.pos++
	}
	return p.src[start:p.pos]
}

func (p *mathParser) skipSpace() {
	for p.pos < len(p.src) && p.src[p.pos] == ' ' {
		p.pos++
	}
}

// group: { … } ya da tek öğe; düz metin olarak (iç biçimiyle) döner.
func (p *mathParser) group() (rtf string, plain string) {
	p.skipSpace()
	if p.peek() == '{' {
		depth, start := 0, p.pos+1
		for p.pos < len(p.src) {
			switch p.src[p.pos] {
			case '\\':
				p.pos++
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					inner := p.src[start:p.pos]
					p.pos++
					return mathBody(inner), mathPlain(inner)
				}
			}
			p.pos++
		}
		inner := p.src[start:]
		return mathBody(inner), mathPlain(inner)
	}
	start := p.pos
	p.atom()
	inner := p.src[start:p.pos]
	return mathBody(inner), mathPlain(inner)
}

// atom: tek bir öğeyi geçer (komut ya da karakter).
func (p *mathParser) atom() {
	if p.pos >= len(p.src) {
		return
	}
	if p.src[p.pos] == '\\' {
		p.pos++
		p.command()
		return
	}
	_, size := utf8.DecodeRuneInString(p.src[p.pos:])
	p.pos += size
}

func simple(plain string) bool {
	return utf8.RuneCountInString(strings.TrimSpace(plain)) <= 1 || !strings.ContainsAny(plain, "+-−·×/ =")
}

func wrap(rtf, plain string) string {
	if simple(plain) {
		return rtf
	}
	return "(" + rtf + ")"
}

// mathBody: formülün RTF'i (yazı tipi grubu olmadan).
func mathBody(src string) string {
	p := &mathParser{src: src}
	var b strings.Builder
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		switch {
		case c == '\\':
			p.pos++
			name := p.command()
			switch {
			case name == "frac" || name == "dfrac" || name == "tfrac":
				numerator, np := p.group()
				denominator, dp := p.group()
				b.WriteString(wrap(numerator, np) + "/" + wrap(denominator, dp))
			case name == "sqrt":
				p.skipSpace()
				index := ""
				if p.peek() == '[' {
					end := strings.IndexByte(p.src[p.pos:], ']')
					if end > 0 {
						index = p.src[p.pos+1 : p.pos+end]
						p.pos += end + 1
					}
				}
				body, plain := p.group()
				if index != "" {
					b.WriteString(`{\super ` + rtfEscape(index) + `}`)
				}
				b.WriteString(rtfEscape("√"))
				if simple(plain) && utf8.RuneCountInString(plain) <= 2 {
					b.WriteString(body)
				} else {
					b.WriteString("(" + body + ")")
				}
			case mathText[name]:
				body, _ := p.group()
				b.WriteString(body)
			case name == "mathbf" || name == "textbf" || name == "bf":
				body, _ := p.group()
				b.WriteString(`{\b ` + body + `}`)
			case name == "left" || name == "right" || name == "big" || name == "Big" || name == "bigl" ||
				name == "bigr" || name == "Bigl" || name == "Bigr" || name == "displaystyle" || name == "limits":
				if (name == "left" || name == "right") && p.peek() == '.' {
					p.pos++
				}
			case name == "overline" || name == "bar" || name == "vec" || name == "hat" || name == "dot" ||
				name == "tilde" || name == "underline":
				body, _ := p.group()
				marks := map[string]string{"overline": "̅", "bar": "̄", "vec": "⃗", "hat": "̂",
					"dot": "̇", "tilde": "̃", "underline": "̲"}
				b.WriteString(body + rtfEscape(marks[name]))
			case name == "begin" || name == "end":
				p.group() // ortam adı (matrix, cases…): içerik satır satır yazılır
			default:
				if symbol, ok := mathSymbols[name]; ok {
					b.WriteString(rtfEscape(symbol))
					if p.peek() == ' ' && len(name) > 1 {
						p.pos++
						b.WriteByte(' ')
					}
				} else {
					b.WriteString(rtfEscape(name))
				}
			}
		case c == '^' || c == '_':
			p.pos++
			p.skipSpace()
			if c == '^' && strings.HasPrefix(p.src[p.pos:], `\circ`) {
				p.pos += 5
				b.WriteString(rtfEscape("°"))
				continue
			}
			body, _ := p.group()
			if c == '^' {
				b.WriteString(`{\super ` + body + `}`)
			} else {
				b.WriteString(`{\sub ` + body + `}`)
			}
		case c == '{' || c == '}':
			if c == '{' {
				body, _ := p.group()
				b.WriteString(body)
				continue
			}
			p.pos++
		case c == '&':
			p.pos++
			b.WriteString("  ")
		case c == '-':
			p.pos++
			b.WriteString(rtfEscape("−"))
		case c == '*':
			p.pos++
			b.WriteString(rtfEscape("·"))
		default:
			r, size := utf8.DecodeRuneInString(p.src[p.pos:])
			p.pos += size
			b.WriteString(rtfEscape(string(r)))
		}
	}
	return b.String()
}

// mathPlain: parantez kararı için kaba düz metin.
func mathPlain(src string) string {
	replacer := strings.NewReplacer(`\cdot`, "·", `\times`, "×", "{", "", "}", "", `\left`, "", `\right`, "")
	return replacer.Replace(src)
}

// mathRTF: satır içi ya da ayrı satır formül.
func mathRTF(src string, display bool) string {
	src = strings.TrimSpace(src)
	size := ""
	if display {
		size = `\fs24`
	}
	return `{\f2` + size + ` ` + mathBody(src) + `}`
}
