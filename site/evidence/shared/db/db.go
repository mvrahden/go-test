// Package db is a small server in the place of a database. It notes every start.
package db

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
)

// Start runs a server that stores one value per path, and adds a line to
// $DB_LOG.
func Start() *httptest.Server {
	if f, err := os.OpenFile(os.Getenv("DB_LOG"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		fmt.Fprintln(f, "started")
		f.Close()
	}
	var rows sync.Map
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			body, _ := io.ReadAll(r.Body)
			rows.Store(r.URL.Path, string(body))
			return
		}
		v, _ := rows.Load(r.URL.Path)
		fmt.Fprint(w, v)
	}))
}

// Put stores a value under a key.
func Put(url, key, value string) error {
	req, err := http.NewRequest(http.MethodPut, url+"/"+key, strings.NewReader(value))
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	return res.Body.Close()
}

// Get reads a value.
func Get(url, key string) (string, error) {
	res, err := http.Get(url + "/" + key)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	return string(b), err
}

// DatabaseSharedFixture starts the server once for a whole run.
type DatabaseSharedFixture struct {
	URL string
	srv *httptest.Server
}

func (f *DatabaseSharedFixture) BeforeAll(ctx context.Context) error {
	f.srv = Start()
	f.URL = f.srv.URL
	return nil
}

func (f *DatabaseSharedFixture) AfterAll(ctx context.Context) error {
	f.srv.Close()
	return nil
}
