package api

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"litepan/internal/offlinedownload"
)

func TestAssistantConfirmTicketIsSingleUse(t *testing.T) {
	var tickets assistantTickets
	v := assistantTicket{owner: "admin1", expires: time.Now().Add(time.Minute)}
	key, err := tickets.add(v)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := tickets.take(key, "admin2"); ok {
		t.Fatal("ticket accepted for other session")
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, ok := tickets.take(key, v.owner); ok {
				wins.Add(1)
			}
		})
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal(wins.Load())
	}
	v.expires = time.Now().Add(-time.Second)
	key, err = tickets.add(v)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := tickets.take(key, v.owner); ok {
		t.Fatal("expired ticket accepted")
	}
}
func TestAssistantTransferRestrictedToDriver(t *testing.T) {
	caps := offlinedownload.Capabilities{SupportsURLs: true, URLSchemes: []string{"magnet"}, SupportsShareLinks: true, ShareLinkHosts: []string{"share.example"}}
	for input, want := range map[string]string{"https://share.example/s/1": "share", "magnet:?xt=urn:btih:123": "url", "https://xshare.example": "", "ftp://share.example/file": "", "https://share.example:9000": "", "https://user@share.example": "", "ed2k://abc": ""} {
		if got := assistantLinkMode(input, caps); got != want {
			t.Errorf("%s = %s, want %s", input, got, want)
		}
	}
}
