// aiasor-core: AI’a Sor sağlayıcı köprüsü (helper.py'nin Go karşılığı).
//
// Arayüz çekirdeği bir kez başlatır; stdin'den JSON satırları okunur, stdout'a JSON olayları yazılır.
// Test komutları (ağsız güvenlik testleri için, Swift uygulamasıyla aynı biçim):
//
//	aiasor-core --net-check url…                    izin/engel (ad düzeyinde, DNS yok)
//	aiasor-core --net-fetch url [--test-origin h:p]  indi/engel + sayfa (yalnızca test kaynağına izin)
//
// Mac uygulamasının sayfa görseli ve PDF indirmeleri de buradan geçer (Go'daki SSRF koruması tek yerde):
//
//	aiasor-core --download limit accept [--test-origin h:p] url…
//
// Her adres eşzamanlı indirilir; biten her biri için stdout'a bir JSON satırı yazılır:
// {"i":sıra,"ok":true,"type":"image/png","data":"base64"} ya da {"i":sıra,"ok":false}.
package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"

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

func download(args []string) {
	if len(args) < 2 {
		os.Exit(2)
	}
	limit, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil || limit <= 0 {
		os.Exit(2)
	}
	accept, rest := args[1], args[2:]
	fetcher := &fetch.Fetcher{}
	if len(rest) >= 2 && rest[0] == "--test-origin" {
		fetcher.Origin, rest = rest[1], rest[2:]
	}
	var out sync.Mutex
	var group sync.WaitGroup
	encoder := json.NewEncoder(os.Stdout)
	for index, raw := range rest {
		group.Add(1)
		go func(index int, raw string) {
			defer group.Done()
			type result struct {
				I    int    `json:"i"`
				OK   bool   `json:"ok"`
				Type string `json:"type,omitempty"`
				Data string `json:"data,omitempty"`
			}
			line := result{I: index}
			if data, kind, err := fetcher.Download(raw, accept, limit); err == nil {
				line = result{I: index, OK: true, Type: kind, Data: base64.StdEncoding.EncodeToString(data)}
			}
			out.Lock()
			_ = encoder.Encode(line)
			out.Unlock()
		}(index, raw)
	}
	group.Wait()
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
		case "--download":
			download(os.Args[2:])
			return
		}
	}
	if err := provider.Init(); err != nil {
		fmt.Fprintf(os.Stderr, "aiasor-core: %v\n", err)
		os.Exit(1)
	}
	server.Run(os.Stdin)
}
