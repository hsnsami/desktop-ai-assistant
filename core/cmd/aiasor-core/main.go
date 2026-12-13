// aiasor-core: AI’a Sor sağlayıcı köprüsü (helper.py'nin Go karşılığı).
//
// Arayüz çekirdeği bir kez başlatır; stdin'den JSON satırları okunur, stdout'a JSON olayları yazılır.
// Test komutları (ağsız güvenlik testleri için, Swift uygulamasıyla aynı biçim):
//
//	aiasor-core --net-check url…                    izin/engel (ad düzeyinde, DNS yok)
//	aiasor-core --net-fetch url [--test-origin h:p]  indi/engel + sayfa (yalnızca test kaynağına izin)
package main

import (
	"fmt"
	"net/url"
	"os"
	"strings"

	"aiasor/core/fetch"
	"aiasor/core/protocol"
	"aiasor/core/provider"
	"aiasor/core/server"
)

func netCheck(urls []string) {
	for _, raw := range urls {
		ok := false
		if u, err := url.Parse(raw); err == nil {
			scheme := strings.ToLower(u.Scheme)
			ok = (scheme == "http" || scheme == "https") && fetch.PublicHost(u.Hostname())
		}
		verdict := "engel"
		if ok {
			verdict = "izin"
		}
		fmt.Printf("%s %s\n", verdict, raw)
	}
}

func netFetch(args []string) {
	target, origin := "", ""
	for i := 0; i < len(args); i++ {
		if args[i] == "--test-origin" && i+1 < len(args) {
			origin = args[i+1]
			i++
		} else if target == "" {
			target = args[i]
		}
	}
	page := (&fetch.Fetcher{Origin: origin}).FetchPage(target)
	verdict := "indi"
	if strings.HasPrefix(page.Text, "(Sayfa açıl") {
		verdict = "engel"
	}
	fmt.Printf("%s %s\n", verdict, protocol.MustMarshal(page))
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--net-check":
			netCheck(os.Args[2:])
			return
		case "--net-fetch":
			netFetch(os.Args[2:])
			return
		}
	}
	if err := provider.Init(); err != nil {
		fmt.Fprintf(os.Stderr, "aiasor-core: %v\n", err)
		os.Exit(1)
	}
	server.Run(os.Stdin)
}
