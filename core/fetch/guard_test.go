package fetch

import (
	"strings"
	"testing"
)

// hosts: mac/tests/test_guvenlik.py HOSTS tablosunun aynısı (adres, açılmalı mı).
var hosts = []struct {
	host string
	ok   bool
}{
	{"example.com", true}, {"8.8.8.8", true}, {"172.32.0.1", true}, {"[2606:4700:4700::1111]", true},
	{"localhost", false}, {"LOCALHOST.", false}, {"foo.local", false}, {"yazici.lan", false}, {"x.home.arpa", false},
	{"router", false}, {"127.0.0.1", false}, {"127.1", false}, {"2130706433", false}, {"0.0.0.0", false},
	{"10.0.0.1", false}, {"172.16.5.5", false}, {"172.31.255.255", false}, {"192.168.1.1", false},
	{"169.254.169.254", false}, {"100.64.0.1", false}, {"224.0.0.1", false}, {"255.255.255.255", false},
	{"[::1]", false}, {"[::]", false}, {"[fe80::1]", false}, {"[fd00::1]", false}, {"[fc00::1]", false},
	{"[ff02::1]", false}, {"[::ffff:127.0.0.1]", false}, {"[::ffff:192.168.0.1]", false},
	{"[64:ff9b::7f00:1]", false}, {"[2002:c0a8:101::]", false},
	// Go çekirdeğinde ek: inet_aton sayısal biçimleri DNS'ten önce engellenir.
	{"0x7f.0.0.1", false}, {"0x7f000001", false}, {"0177.0.0.1", false},
}

func TestHosts(t *testing.T) {
	for _, c := range hosts {
		if got := PublicHost(strings.Trim(c.host, "[]")); got != c.ok {
			t.Errorf("PublicHost(%q) = %v, want %v", c.host, got, c.ok)
		}
	}
}

// Python 3.12 ipaddress ile karşılaştırılmış örnekler.
func TestAddresses(t *testing.T) {
	cases := map[string]bool{
		"192.0.0.9": true, "192.0.0.8": true, "192.0.0.1": false, "198.18.0.1": false, "203.0.113.5": false,
		"2001:4860::1": true, "2620:fe::fe": true, "2002:808:808::": true, "2001::1": false,
		"::ffff:8.8.8.8": false, "64:ff9b::808:808": false, "fec0::1": false, "2001:db8::1": false,
		"fe80::1%en0": false, "3fff::1": true,
	}
	for address, want := range cases {
		if got := PublicAddressText(address); got != want {
			t.Errorf("PublicAddressText(%q) = %v, want %v", address, got, want)
		}
	}
}
