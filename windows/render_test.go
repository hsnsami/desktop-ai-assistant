package main

import (
	"strings"
	"testing"
)

func TestEscapeNonASCII(t *testing.T) {
	got := rtfEscape("ğ{}\\😀")
	if got != `\u287?\{\}\\\u-10179?\u-8704?` {
		t.Fatalf("got %q", got)
	}
}

func TestInlineAndLinks(t *testing.T) {
	got := inline("**Ohm** yasası [kaynak](https://example.com/a) ve javascript:alert(1) `kod`")
	for _, want := range []string{`{\b Ohm}`, `HYPERLINK "https://example.com/a"`, `{\f1\fs19 kod}`} {
		if !strings.Contains(got, want) {
			t.Errorf("%q yok: %s", want, got)
		}
	}
	if strings.Contains(inline("[x](javascript:alert(1))"), "HYPERLINK") {
		t.Error("javascript bağlantısı tıklanabilir olmamalı")
	}
	if strings.Contains(inline("[x](file:///C:/a)"), "HYPERLINK") {
		t.Error("file bağlantısı tıklanabilir olmamalı")
	}
}

func TestCurrencyIsNotMath(t *testing.T) {
	if strings.Contains(inline("5$ ve 10$ arası"), `\f2`) {
		t.Error("para birimi formül sayıldı")
	}
	if !strings.Contains(inline("$x^2$ değeri"), `{\super 2}`) {
		t.Error("üst simge yok")
	}
}

func TestMath(t *testing.T) {
	got := mathBody(`V = I \cdot R, \frac{a+b}{2}, \sqrt{x}, 30^\circ, \Omega`)
	for _, want := range []string{`\u183?`, `(a+b)/2`, `\u8730?x`, `30\u176?`, `\u937?`} {
		if !strings.Contains(got, want) {
			t.Errorf("%q yok: %s", want, got)
		}
	}
}

func TestTableAndLists(t *testing.T) {
	md := "Karşılaştırma:\n\n| Model | Hız |\n|---|--:|\n| A | 1 sn |\n| B | 2 sn |\n\n- **bir**\n- iki\n1. üç\n\n$$E = mc^2$$"
	got := renderTranscript([]Entry{{Question: "Soru?", Config: "Claude", Answer: md}}, "", 7000)
	for _, want := range []string{`\trowd`, `\cellx7000`, `\qr`, `\u8226?`, `{\super 2}`, `\row`} {
		if !strings.Contains(got, want) {
			t.Errorf("%q yok", want)
		}
	}
	if strings.Count(got, "{")-strings.Count(got, `\{`) != strings.Count(got, "}")-strings.Count(got, `\}`) {
		t.Error("süslü parantezler dengesiz")
	}
	for _, r := range got {
		if r > 127 {
			t.Fatalf("RTF ASCII dışı karakter içeriyor: %q", r)
		}
	}
}

func TestFindLink(t *testing.T) {
	answer := "Bak: [Belge](https://example.com/x) ve [Kötü](javascript:alert(1))"
	if findLink(answer, "Belge") != "https://example.com/x" || findLink(answer, "Kötü") != "" {
		t.Fatal("findLink yanlış")
	}
}

func TestInlineDisplayMathAndShortSeparator(t *testing.T) {
	got := markdown("Yasa: $$V = I \\cdot R$$ budur.\n\n| A | B |\n|:-:|-|\n| 1 | 2 |", 7000)
	if strings.Contains(got, "$") {
		t.Errorf("$ kaldı: %s", got)
	}
	if !strings.Contains(got, `\trowd`) {
		t.Errorf("tablo tanınmadı: %s", got)
	}
}
