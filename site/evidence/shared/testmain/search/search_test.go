package search

import (
	"os"
	"testing"

	"example.com/shop/shared/db"
)

var url string

func TestMain(m *testing.M) {
	srv := db.Start()
	url = srv.URL
	code := m.Run()
	srv.Close()
	os.Exit(code)
}

func TestStore(t *testing.T) {
	if err := db.Put(url, t.Name(), "search"); err != nil {
		t.Fatal(err)
	}
	if got, err := db.Get(url, t.Name()); err != nil || got != "search" {
		t.Fatalf("got %q, %v", got, err)
	}
}
