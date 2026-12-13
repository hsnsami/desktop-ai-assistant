// Package fetch: güvenli sayfa getirme (SSRF koruması).
//
// Bağlantı takibi modelin seçtiği adresleri açar. Kötü niyetli bir sayfa modeli yerel ağa (modem,
// yazıcı, bu bilgisayardaki servisler) yönlendirmesin diye: yalnızca http/https, yalnızca genel
// (internet) IP adresleri. Denetim DNS çözümünden sonra, bağlanılan adresin kendisinde yapılır; her
// yönlendirme yeni bir bağlantı olduğu için o da denetlenir. Vekil sunucu ve çerez kullanılmaz.
package fetch

import (
	"net/netip"
	"regexp"
	"strings"
	"unicode"
)

var localSuffixes = []string{".local", ".localhost", ".localdomain", ".internal", ".intranet", ".lan", ".home",
	".home.arpa", ".corp", ".private"}

func prefixes(list ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(list))
	for i, text := range list {
		out[i] = netip.MustParsePrefix(text)
	}
	return out
}

// helper.py (Python 3.12 ipaddress) ile aynı tablo: is_global değil ya da özel, geri döngü,
// bağlantı-yerel, çoklu yayın, ayrılmış, belirtilmemiş, site-yerel.
var blocked4 = prefixes("0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16",
	"172.16.0.0/12", "192.0.0.0/29", "192.0.0.170/31", "192.0.2.0/24", "192.168.0.0/16", "198.18.0.0/15",
	"198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4")

var blocked6 = prefixes(
	// ayrılmış (::/8 içinde ::1, ::, ::ffff:0:0/96 ve 64:ff9b::/96 de var)
	"::/8", "100::/8", "200::/7", "400::/6", "800::/5", "1000::/4", "4000::/3", "6000::/3", "8000::/3",
	"a000::/3", "c000::/3", "e000::/4", "f000::/5", "f800::/6", "fe00::/9",
	// özel / genel olmayan
	"2001::/23", "2001:2::/48", "2001:db8::/32", "2001:10::/28", "fc00::/7", "fe80::/10", "fec0::/10",
	"ff00::/8")

var (
	nat64     = netip.MustParsePrefix("64:ff9b::/96")
	sixToFour = netip.MustParsePrefix("2002::/16")
	teredo    = netip.MustParsePrefix("2001::/32")
)

func embedded(ip netip.Addr) (netip.Addr, bool) {
	b := ip.As16()
	switch {
	case ip.Is4In6():
		return ip.Unmap(), true
	case sixToFour.Contains(ip):
		return netip.AddrFrom4([4]byte{b[2], b[3], b[4], b[5]}), true
	case teredo.Contains(ip):
		return netip.AddrFrom4([4]byte{^b[12], ^b[13], ^b[14], ^b[15]}), true
	case nat64.Contains(ip):
		return netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]}), true
	}
	return netip.Addr{}, false
}

// PublicAddress: yalnızca internette yönlendirilebilen tek tek IP adresleri (IPv4 ve IPv6).
func PublicAddress(ip netip.Addr) bool {
	if !ip.IsValid() {
		return false
	}
	ip = ip.WithZone("")
	if ip.Is4() {
		for _, p := range blocked4 {
			if p.Contains(ip) {
				return false
			}
		}
		return true
	}
	if inner, ok := embedded(ip); ok && !PublicAddress(inner) {
		return false
	}
	for _, p := range blocked6 {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

// PublicAddressText: metin olarak verilen adres ("%" bölge eki atılır).
func PublicAddressText(text string) bool {
	text, _, _ = strings.Cut(text, "%")
	ip, err := netip.ParseAddr(text)
	if err != nil {
		return false
	}
	return PublicAddress(ip)
}

var numericPart = regexp.MustCompile(`^(0x[0-9a-f]*|[0-9]+)$`)

// PublicHost: ad düzeyinde ön eleme (DNS'ten önce): localhost, .local ve tek parçalı ağ içi adlar.
func PublicHost(host string) bool {
	name := strings.ToLower(strings.TrimRight(strings.TrimFunc(host, isSpace), "."))
	if name == "" || name == "localhost" {
		return false
	}
	for _, suffix := range localSuffixes {
		if strings.HasSuffix(name, suffix) {
			return false
		}
	}
	literal := strings.Trim(name, "[]")
	address, _, _ := strings.Cut(literal, "%")
	if _, err := netip.ParseAddr(address); err == nil {
		return PublicAddressText(literal)
	}
	// Ad: en az iki parça; "127.1", "2130706433", "0x7f.0.0.1" gibi sayısal kısaltmalar ad sayılmaz.
	if !strings.Contains(name, ".") {
		return false
	}
	digits := strings.ReplaceAll(name, ".", "")
	allDigits := digits != ""
	for _, r := range digits {
		if !unicode.IsDigit(r) {
			allDigits = false
			break
		}
	}
	if allDigits {
		return false
	}
	numeric := true
	for _, part := range strings.Split(name, ".") {
		if !numericPart.MatchString(part) {
			numeric = false
			break
		}
	}
	return !numeric
}

func isSpace(r rune) bool { return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f) }
