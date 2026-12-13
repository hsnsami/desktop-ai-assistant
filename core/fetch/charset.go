package fetch

import (
	"strings"
	"unicode/utf8"
)

// Decode: data.decode(charset, "replace"). Yalnızca standart kütüphane: UTF-8, ASCII, Latin-1,
// Windows-1252, ISO-8859-9 ve Windows-1254 (Türkçe) çözülür; bilinmeyen kodlama UTF-8 sayılır.
func Decode(data []byte, charset string) string {
	name := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(charset)), "_", "-")
	switch name {
	case "iso-8859-1", "latin-1", "latin1", "iso8859-1", "l1", "iso-latin-1":
		return single(data, nil)
	case "windows-1252", "cp1252":
		return single(data, &cp1252)
	case "iso-8859-9", "latin5", "latin-5", "iso8859-9", "l5":
		return single(data, &latin5)
	case "windows-1254", "cp1254":
		table := cp1252
		for k, v := range latin5 {
			if v != 0 {
				table[k] = v
			}
		}
		table[0x8e-0x80], table[0x9e-0x80] = utf8.RuneError, utf8.RuneError
		return single(data, &table)
	case "us-ascii", "ascii":
		var b strings.Builder
		for _, c := range data {
			if c < 0x80 {
				b.WriteByte(c)
			} else {
				b.WriteRune(utf8.RuneError)
			}
		}
		return b.String()
	}
	return decodeUTF8(data)
}

func decodeUTF8(data []byte) string {
	if utf8.Valid(data) {
		return string(data)
	}
	var b strings.Builder
	for len(data) > 0 {
		r, size := utf8.DecodeRune(data)
		b.WriteRune(r) // geçersiz bayt: U+FFFD
		data = data[size:]
	}
	return b.String()
}

// single: tek baytlı kodlama; table 0x80-0xFF için (nil: Latin-1), ayrıca latin5 farkları.
func single(data []byte, table *[128]rune) string {
	var b strings.Builder
	for _, c := range data {
		if c >= 0x80 && table != nil && table[c-0x80] != 0 {
			b.WriteRune(table[c-0x80])
		} else {
			b.WriteRune(rune(c))
		}
	}
	return b.String()
}

var latin5 = func() [128]rune {
	var t [128]rune
	t[0xD0-0x80], t[0xDD-0x80], t[0xDE-0x80] = 'Ğ', 'İ', 'Ş'
	t[0xF0-0x80], t[0xFD-0x80], t[0xFE-0x80] = 'ğ', 'ı', 'ş'
	return t
}()

var cp1252 = func() [128]rune {
	var t [128]rune
	upper := []rune{'€', utf8.RuneError, '‚', 'ƒ', '„', '…', '†', '‡', 'ˆ', '‰', 'Š', '‹', 'Œ', utf8.RuneError, 'Ž', utf8.RuneError,
		utf8.RuneError, '‘', '’', '“', '”', '•', '–', '—', '˜', '™', 'š', '›', 'œ', utf8.RuneError, 'ž', 'Ÿ'}
	copy(t[:], upper)
	return t
}()
