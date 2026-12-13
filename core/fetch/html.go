package fetch

import (
	"html"
	"net/url"
	"regexp"
	"strings"
)

// Python html.parser.HTMLParser (convert_charrefs=True) davranışına yakın, küçük bir ayrıştırıcı:
// helper.py PageText sınıfıyla aynı metin, başlık ve bağlantı çıkarımı.

var skipTags = map[string]bool{"script": true, "style": true, "noscript": true, "template": true, "svg": true, "head": true}

var blockTags = map[string]bool{"p": true, "div": true, "br": true, "li": true, "tr": true, "h1": true, "h2": true,
	"h3": true, "h4": true, "h5": true, "h6": true, "section": true, "article": true, "header": true, "footer": true,
	"table": true, "ul": true, "ol": true, "blockquote": true, "pre": true, "dd": true, "dt": true}

// Parsed: ayrıştırma sonucu.
type Parsed struct {
	Title string
	Text  string
	Links [][2]string
}

type pageText struct {
	base    *url.URL
	baseRaw string
	parts   []string
	links   [][2]string
	title   strings.Builder
	skip    int
	inTitle bool
	anchor  *struct {
		href string
		text []string
	}
}

func (p *pageText) start(tag string, attrs map[string]string) {
	if skipTags[tag] {
		p.skip++
	}
	if tag == "title" {
		p.inTitle = true
	}
	if blockTags[tag] {
		p.parts = append(p.parts, "\n")
	}
	if tag == "a" {
		href := attrs["href"]
		if href != "" && !strings.HasPrefix(href, "#") && !strings.HasPrefix(href, "javascript:") &&
			!strings.HasPrefix(href, "mailto:") && !strings.HasPrefix(href, "tel:") {
			p.anchor = &struct {
				href string
				text []string
			}{href: p.join(href)}
		}
	}
}

func (p *pageText) join(href string) string {
	if p.base == nil {
		return href
	}
	ref, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return href
	}
	return p.base.ResolveReference(ref).String()
}

func (p *pageText) end(tag string) {
	if skipTags[tag] && p.skip > 0 {
		p.skip--
	}
	if tag == "title" {
		p.inTitle = false
	}
	if blockTags[tag] {
		p.parts = append(p.parts, "\n")
	}
	if tag == "a" && p.anchor != nil {
		p.links = append(p.links, [2]string{joinFields(strings.Join(p.anchor.text, "")), p.anchor.href})
		p.anchor = nil
	}
}

func (p *pageText) data(text string) {
	if text == "" {
		return
	}
	if p.inTitle {
		p.title.WriteString(text)
	}
	if p.skip > 0 {
		return
	}
	p.parts = append(p.parts, text)
	if p.anchor != nil {
		p.anchor.text = append(p.anchor.text, text)
	}
}

const ws = `\t\n\v\f\r\x1c-\x1f \x{85}\p{Z}`

var (
	reSpaces   = regexp.MustCompile(`[ \t\r\f\v\x{a0}]+`)
	reLineEdge = regexp.MustCompile(` *\n *`)
	reBlank    = regexp.MustCompile(`\n[` + ws + `]*\n[` + ws + `]*(\n[` + ws + `]*)+`)
)

func (p *pageText) text() string {
	joined := reSpaces.ReplaceAllString(strings.Join(p.parts, ""), " ")
	return strings.TrimFunc(reBlank.ReplaceAllString(reLineEdge.ReplaceAllString(joined, "\n"), "\n\n"), isSpace)
}

func joinFields(s string) string { return strings.Join(strings.FieldsFunc(s, isSpace), " ") }

var (
	reTagName = regexp.MustCompile(`^[a-zA-Z][^\t\n\r\f />\x00]*`)
	reAttr    = regexp.MustCompile(`([^\s/>][^\s/=>]*)(\s*=+\s*('[^']*'|"[^"]*"|[^'"\s>][^>\s]*|))?(?:\s|/)*`)
)

// tagEnd: "<" konumundan başlayan etiketin ">" konumu (tırnaklar atlanır); yoksa -1.
func tagEnd(s string, i int) int {
	quote := byte(0)
	for j := i + 1; j < len(s); j++ {
		c := s[j]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			// yalnızca öznitelik değeri başında tırnak sayılır
			if j > 0 && (s[j-1] == '=' || isASCIISpace(s[j-1])) {
				quote = c
			}
		case c == '>':
			return j
		}
	}
	return -1
}

func isASCIISpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }

// ParseHTML: sayfanın metni, başlığı ve bağlantıları.
func ParseHTML(source, base string) Parsed {
	p := &pageText{baseRaw: base}
	if u, err := url.Parse(base); err == nil {
		p.base = u
	}
	s := source
	i, n := 0, len(s)
	cdata := ""
	for i < n {
		if cdata != "" {
			// script/style: ham içerik, "</etiket" görülene kadar
			lower := strings.ToLower(s[i:])
			j := strings.Index(lower, "</"+cdata)
			if j < 0 {
				break // tamamlanmamış: Python feed() gibi bekletilir (bırakılır)
			}
			p.data(s[i : i+j])
			i += j
			cdata = ""
		}
		j := strings.IndexByte(s[i:], '<')
		if j < 0 {
			p.data(html.UnescapeString(s[i:]))
			break
		}
		if j > 0 {
			p.data(html.UnescapeString(s[i : i+j]))
		}
		i += j
		rest := s[i:]
		switch {
		case len(rest) > 1 && isLetter(rest[1]):
			k := tagEnd(s, i)
			if k < 0 {
				i = n
				break
			}
			inner := s[i+1 : k]
			name := strings.ToLower(reTagName.FindString(inner))
			attrText := inner[len(name):]
			selfClosing := strings.HasSuffix(strings.TrimRight(inner, " \t\n\r\f"), "/")
			attrs := map[string]string{}
			for _, m := range reAttr.FindAllStringSubmatch(attrText, -1) {
				key := strings.ToLower(m[1])
				value := m[3]
				if len(value) >= 2 && (value[0] == '\'' && value[len(value)-1] == '\'' || value[0] == '"' && value[len(value)-1] == '"') {
					value = value[1 : len(value)-1]
				}
				attrs[key] = html.UnescapeString(value)
			}
			p.start(name, attrs)
			if selfClosing {
				p.end(name)
			} else if name == "script" || name == "style" {
				cdata = name
			}
			i = k + 1
		case strings.HasPrefix(rest, "</"):
			k := strings.IndexByte(rest, '>')
			if k < 0 {
				i = n
				break
			}
			if name := reTagName.FindString(rest[2:k]); name != "" {
				p.end(strings.ToLower(name))
			}
			i += k + 1
		case strings.HasPrefix(rest, "<!--"):
			k := strings.Index(rest[4:], "-->")
			if k < 0 {
				i = n
				break
			}
			i += 4 + k + 3
		case strings.HasPrefix(rest, "<?") || strings.HasPrefix(rest, "<!"):
			k := strings.IndexByte(rest, '>')
			if k < 0 {
				i = n
				break
			}
			i += k + 1
		case len(rest) > 1:
			p.data("<")
			i++
		default:
			i = n
		}
	}
	links := p.links
	if links == nil {
		links = [][2]string{}
	}
	return Parsed{Title: joinFields(p.title.String()), Text: p.text(), Links: links}
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
