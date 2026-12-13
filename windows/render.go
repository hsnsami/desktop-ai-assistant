// Cevap biçimi: Markdown (madde, tablo, bağlantı, kalın/italik, kod, LaTeX) → RTF.
// Windows'un kendi RichEdit denetimi (Msftedit.dll) çizer; web görünümü yok. Sistemden bağımsız: Mac'te de test edilir.
package main

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Entry: panel sohbetindeki tek soru-cevap.
type Entry struct {
	Question string
	Config   string // "Claude · Haiku 4.5 · Düşük"
	Attach   string // "Ekran görüntüsü", "Kopyalanan metin"
	Answer   string
	Status   string
	Error    string
	Opened   []string
}

// Renk tablosu sırası: 1 metin, 2 bağlantı, 3 gri, 4 çizgi, 5 tablo başlığı, 6 hata.
const rtfHeader = `{\rtf1\ansi\ansicpg1252\deff0\uc1` +
	`{\fonttbl{\f0\fswiss Segoe UI;}{\f1\fmodern Consolas;}{\f2\froman Cambria Math;}{\f3\fswiss Segoe UI Symbol;}}` +
	`{\colortbl ;\red28\green28\blue30;\red0\green95\blue184;\red110\green110\blue115;\red205\green205\blue210;\red242\green242\blue245;\red185\green28\blue28;}` +
	`\viewkind4\pard\f0\fs21\cf1\sa60 `

// safeLink: cevaptaki bağlantı yalnızca http, https ya da mailto ise tıklanabilir (güvenlik tasarımı).
func safeLink(link string) bool {
	lower := strings.ToLower(strings.TrimSpace(link))
	if strings.ContainsAny(link, " \t\r\n\"<>") || utf8.RuneCountInString(link) > 2048 {
		return false
	}
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "mailto:")
}

// rtfEscape: düz metni RTF'e çevirir; ASCII dışı her karakter \uN? olur (kod sayfasından bağımsız).
func rtfEscape(text string) string {
	var b strings.Builder
	for _, r := range text {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case r == '{':
			b.WriteString(`\{`)
		case r == '}':
			b.WriteString(`\}`)
		case r == '\t':
			b.WriteString(`\tab `)
		case r == '\n':
			b.WriteString(`\line `)
		case r == '\r':
		case r < 0x20:
		case r < 0x80:
			b.WriteRune(r)
		case r < 0x10000:
			fmt.Fprintf(&b, `\u%d?`, int16(r))
		default:
			r -= 0x10000
			fmt.Fprintf(&b, `\u%d?\u%d?`, int16(0xD800+(r>>10)), int16(0xDC00+(r&0x3FF)))
		}
	}
	return b.String()
}

// ---------------------------------------------------------------- satır içi

var (
	bareURL = regexp.MustCompile(`^https?://[^\s<>"()\[\]]+`)
	mdLink  = regexp.MustCompile(`^\[([^\]\n]{1,300})\]\(\s*<?([^)\s>]+)>?(?:\s+"[^"]*")?\s*\)`)
)

func linkField(url, label string) string {
	if !safeLink(url) {
		return rtfEscape(label)
	}
	quoted := strings.NewReplacer(`"`, "%22", `\`, "%5C", "{", "%7B", "}", "%7D").Replace(url)
	return `{\field{\*\fldinst{HYPERLINK "` + rtfEscape(quoted) + `"}}{\fldrslt{\cf2\ul ` + rtfEscape(label) + `}}}`
}

// inline: kalın, italik, kod, bağlantı ve satır içi formül.
func inline(text string) string {
	var b strings.Builder
	plain := strings.Builder{}
	flush := func() {
		if plain.Len() > 0 {
			b.WriteString(rtfEscape(plain.String()))
			plain.Reset()
		}
	}
	i := 0
	for i < len(text) {
		rest := text[i:]
		switch {
		case strings.HasPrefix(rest, `\$`):
			plain.WriteByte('$')
			i += 2
			continue
		case strings.HasPrefix(rest, "**") || strings.HasPrefix(rest, "__"):
			marker := rest[:2]
			if end := strings.Index(rest[2:], marker); end > 0 && !unicode.IsSpace(rune(rest[2])) {
				flush()
				b.WriteString(`{\b ` + inline(rest[2:2+end]) + `}`)
				i += 4 + end
				continue
			}
		case rest[0] == '*' && len(rest) > 2 && rest[1] != ' ' && rest[1] != '*':
			if end := strings.IndexByte(rest[1:], '*'); end > 0 && rest[end] != ' ' {
				flush()
				b.WriteString(`{\i ` + inline(rest[1:1+end]) + `}`)
				i += 2 + end
				continue
			}
		case rest[0] == '`':
			if end := strings.IndexByte(rest[1:], '`'); end >= 0 {
				flush()
				b.WriteString(`{\f1\fs19 ` + rtfEscape(rest[1:1+end]) + `}`)
				i += 2 + end
				continue
			}
		case rest[0] == '[':
			if m := mdLink.FindStringSubmatch(rest); m != nil {
				flush()
				b.WriteString(linkField(m[2], m[1]))
				i += len(m[0])
				continue
			}
		case strings.HasPrefix(rest, "http://") || strings.HasPrefix(rest, "https://"):
			if m := bareURL.FindString(rest); m != "" {
				m = strings.TrimRight(m, ".,;:!?'")
				flush()
				b.WriteString(linkField(m, m))
				i += len(m)
				continue
			}
		case strings.HasPrefix(rest, `\(`):
			if end := strings.Index(rest[2:], `\)`); end >= 0 {
				flush()
				b.WriteString(mathRTF(rest[2:2+end], false))
				i += 4 + end
				continue
			}
		case strings.HasPrefix(rest, "$$"): // paragraf içindeki ayrı formül: kendi satırında
			if end := strings.Index(rest[2:], "$$"); end > 0 {
				flush()
				b.WriteString(`\line ` + mathRTF(rest[2:2+end], true) + `\line `)
				i += 4 + end
				continue
			}
		case rest[0] == '$':
			if end := inlineMathEnd(rest); end > 0 {
				flush()
				b.WriteString(mathRTF(rest[1:end], false))
				i += end + 1
				continue
			}
		}
		r, size := utf8.DecodeRuneInString(rest)
		plain.WriteRune(r)
		i += size
	}
	flush()
	return b.String()
}

// inlineMathEnd: "$x^2$" biçimi; para birimi ("5$ ve 10$") formül sayılmaz.
func inlineMathEnd(rest string) int {
	if len(rest) < 3 || rest[1] == ' ' {
		return -1
	}
	for j := 1; j < len(rest); j++ {
		switch rest[j] {
		case '\n':
			return -1
		case '\\':
			j++
		case '$':
			if rest[j-1] == ' ' {
				return -1
			}
			if j+1 < len(rest) && rest[j+1] >= '0' && rest[j+1] <= '9' {
				return -1
			}
			return j
		}
	}
	return -1
}

// ---------------------------------------------------------------- bloklar

var (
	headingRe  = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	bulletRe   = regexp.MustCompile(`^(\s*)[-*•+]\s+(.*)$`)
	numberRe   = regexp.MustCompile(`^(\s*)(\d{1,3})[.)]\s+(.*)$`)
	separator  = regexp.MustCompile(`^\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$`)
	quoteRe    = regexp.MustCompile(`^>\s?(.*)$`)
	ruleLineRe = regexp.MustCompile(`^(\*\s*){3,}$|^(-\s*){3,}$|^(_\s*){3,}$`)
)

func splitRow(line string) []string {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "|")
	line = strings.TrimSuffix(line, "|")
	var cells []string
	var cell strings.Builder
	for i := 0; i < len(line); i++ {
		if line[i] == '\\' && i+1 < len(line) && line[i+1] == '|' {
			cell.WriteByte('|')
			i++
			continue
		}
		if line[i] == '|' {
			cells = append(cells, strings.TrimSpace(cell.String()))
			cell.Reset()
			continue
		}
		cell.WriteByte(line[i])
	}
	return append(cells, strings.TrimSpace(cell.String()))
}

// table: RTF tablosu. width: kullanılabilir genişlik (twip).
func table(rows [][]string, aligns []string, width int) string {
	columns := 0
	for _, row := range rows {
		if len(row) > columns {
			columns = len(row)
		}
	}
	if columns == 0 {
		return ""
	}
	weights := make([]int, columns)
	total := 0
	for c := 0; c < columns; c++ {
		longest := 3
		for _, row := range rows {
			if c < len(row) {
				if n := utf8.RuneCountInString(row[c]); n > longest {
					longest = n
				}
			}
		}
		if longest > 40 {
			longest = 40
		}
		weights[c] = longest
		total += longest
	}
	var b strings.Builder
	for r, row := range rows {
		b.WriteString(`\trowd\trgaph90\trleft0`)
		edge := 0
		for c := 0; c < columns; c++ {
			edge += width * weights[c] / total
			if c == columns-1 {
				edge = width
			}
			b.WriteString(`\clbrdrt\brdrs\brdrw10\brdrcf4\clbrdrl\brdrs\brdrw10\brdrcf4\clbrdrb\brdrs\brdrw10\brdrcf4\clbrdrr\brdrs\brdrw10\brdrcf4`)
			if r == 0 {
				b.WriteString(`\clcbpat5`)
			}
			fmt.Fprintf(&b, `\cellx%d`, edge)
		}
		b.WriteString(`\pard\intbl\sa0 `)
		for c := 0; c < columns; c++ {
			align := `\ql`
			if c < len(aligns) {
				align = aligns[c]
			}
			cell := ""
			if c < len(row) {
				cell = row[c]
			}
			b.WriteString(align + ` `)
			if r == 0 {
				b.WriteString(`{\b ` + inline(cell) + `}`)
			} else {
				b.WriteString(inline(cell))
			}
			b.WriteString(`\cell `)
		}
		b.WriteString(`\row `)
	}
	b.WriteString(`\pard\sa60 `)
	return b.String()
}

func alignments(sep string) []string {
	var out []string
	for _, cell := range splitRow(sep) {
		left, right := strings.HasPrefix(cell, ":"), strings.HasSuffix(cell, ":")
		switch {
		case left && right:
			out = append(out, `\qc`)
		case right:
			out = append(out, `\qr`)
		default:
			out = append(out, `\ql`)
		}
	}
	return out
}

// markdown: cevap metnini RTF gövdesine çevirir (başlık/kapanış olmadan).
func markdown(text string, width int) string {
	var b strings.Builder
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	paragraph := []string{}
	flush := func() {
		if len(paragraph) == 0 {
			return
		}
		b.WriteString(`\pard\sa60 ` + inline(strings.Join(paragraph, "\n")) + `\par `)
		paragraph = paragraph[:0]
	}
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "```"):
			flush()
			var code []string
			for i++; i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), "```"); i++ {
				code = append(code, lines[i])
			}
			b.WriteString(`\pard\li240\sa60{\f1\fs19 ` + rtfEscape(strings.Join(code, "\n")) + `}\par `)
		case strings.HasPrefix(trimmed, "$$") || strings.HasPrefix(trimmed, `\[`):
			flush()
			closer := "$$"
			if strings.HasPrefix(trimmed, `\[`) {
				closer = `\]`
			}
			body := strings.TrimSpace(trimmed[2:])
			after := ""
			if end := strings.Index(body, closer); end >= 0 {
				body, after = body[:end], strings.TrimSpace(body[end+2:])
			} else {
				var parts []string
				if body != "" {
					parts = append(parts, body)
				}
				for i++; i < len(lines); i++ {
					current := lines[i]
					if end := strings.Index(current, closer); end >= 0 {
						parts = append(parts, current[:end])
						after = strings.TrimSpace(current[end+2:])
						break
					}
					parts = append(parts, current)
				}
				body = strings.Join(parts, " ")
			}
			b.WriteString(`\pard\qc\sa60 ` + mathRTF(body, true) + `\par `)
			if after != "" {
				paragraph = append(paragraph, after)
			}
		case trimmed == "":
			flush()
		case strings.HasPrefix(trimmed, "|") && i+1 < len(lines) && separator.MatchString(strings.TrimSpace(lines[i+1])):
			flush()
			rows := [][]string{splitRow(trimmed)}
			aligns := alignments(strings.TrimSpace(lines[i+1]))
			for i += 2; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|"); i++ {
				rows = append(rows, splitRow(lines[i]))
			}
			i--
			b.WriteString(table(rows, aligns, width))
		case headingRe.MatchString(trimmed):
			flush()
			m := headingRe.FindStringSubmatch(trimmed)
			b.WriteString(`\pard\sa60{\b\fs23 ` + inline(m[2]) + `}\par `)
		case ruleLineRe.MatchString(trimmed):
			flush()
			b.WriteString(rule(width))
		case bulletRe.MatchString(line):
			flush()
			m := bulletRe.FindStringSubmatch(line)
			level := len(strings.ReplaceAll(m[1], "\t", "  ")) / 2
			if level > 3 {
				level = 3
			}
			indent := 360 * (level + 1)
			fmt.Fprintf(&b, `\pard\fi-240\li%d\tx%d\sa30 \u8226?\tab %s\par `, indent, indent, inline(m[2]))
		case numberRe.MatchString(line):
			flush()
			m := numberRe.FindStringSubmatch(line)
			level := len(strings.ReplaceAll(m[1], "\t", "  ")) / 2
			if level > 3 {
				level = 3
			}
			indent := 360*(level+1) + 60
			fmt.Fprintf(&b, `\pard\fi-300\li%d\tx%d\sa30 %s.\tab %s\par `, indent, indent, m[2], inline(m[3]))
		case quoteRe.MatchString(trimmed):
			flush()
			m := quoteRe.FindStringSubmatch(trimmed)
			b.WriteString(`\pard\li300\sa60{\cf3 ` + inline(m[1]) + `}\par `)
		default:
			paragraph = append(paragraph, trimmed)
		}
	}
	flush()
	return b.String()
}

// rule: yatay çizgi. Paragraf kenarlığını RichEdit her sürümde çizmiyor; ince çizgi karakterleri kullanılır.
func rule(width int) string {
	count := width / 125
	if count < 10 {
		count = 10
	}
	return `\pard\sa60\sb40{\fs12\cf4 ` + strings.Repeat(`\u9472?`, count) + `}\par `
}

// renderTranscript: paneldeki bütün sohbet. width: metin alanının genişliği (twip).
func renderTranscript(entries []Entry, notice string, width int) string {
	var b strings.Builder
	b.WriteString(rtfHeader)
	if width < 2000 {
		width = 2000
	}
	if notice != "" {
		b.WriteString(`\pard\sa60{\cf3 ` + rtfEscape(notice) + `}\par `)
	}
	for index, entry := range entries {
		if index > 0 {
			b.WriteString(rule(width))
		}
		if entry.Config != "" || entry.Attach != "" {
			meta := entry.Config
			if entry.Attach != "" {
				if meta != "" {
					meta += " · "
				}
				meta += entry.Attach
			}
			b.WriteString(`\pard\sa20{\fs17\cf3 ` + rtfEscape(meta) + `}\par `)
		}
		if entry.Question != "" {
			b.WriteString(`\pard\sa60{\b ` + rtfEscape(entry.Question) + `}\par `)
		}
		for _, opened := range entry.Opened {
			b.WriteString(`\pard\sa20{\fs17\cf3 ` + rtfEscape(opened) + `}\par `)
		}
		if entry.Answer != "" {
			b.WriteString(markdown(entry.Answer, width))
		}
		if entry.Status != "" {
			b.WriteString(`\pard\sa60{\i\cf3 ` + rtfEscape(entry.Status) + `}\par `)
		}
		if entry.Error != "" {
			b.WriteString(`\pard\sa60{\cf6 ` + rtfEscape(entry.Error) + `}\par `)
		}
	}
	b.WriteString(`}`)
	return b.String()
}

var anyLink = regexp.MustCompile(`\[([^\]\n]{1,300})\]\(\s*<?([^)\s>]+)>?(?:\s+"[^"]*")?\s*\)`)

// findLink: cevaptaki [ad](adres) bağlantılarından görünen adı eşleşenin adresi (yalnızca güvenli olanlar).
func findLink(answer, label string) string {
	for _, m := range anyLink.FindAllStringSubmatch(answer, -1) {
		if m[1] == label && safeLink(m[2]) {
			return m[2]
		}
	}
	return ""
}
