package main

import "testing"

func TestCustomerInvalidationIsolation(t *testing.T) {
	host, first, second := make(chan struct{}, 1), make(chan struct{}, 1), make(chan struct{}, 1)
	feed := inventoryFeed{clients: map[chan struct{}]string{host: "", first: "1", second: "2"}}
	feed.signal("1")
	if len(host) != 1 || len(first) != 1 || len(second) != 0 {
		t.Fatal("customer signal escaped its account")
	}
	<-host
	<-first
	feed.signal("")
	if len(host) != 1 || len(first) != 0 || len(second) != 0 {
		t.Fatal("host-only signal escaped")
	}
	feed.signal("*")
	if len(first) != 1 || len(second) != 1 {
		t.Fatal("reconnect must synchronize each account")
	}
}
