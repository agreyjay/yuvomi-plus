package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type manifestTransport func(*http.Request) (*http.Response, error)

func (f manifestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Keep all version checks in the test suite offline.
func mockManifests(a *app, cleaning string) {
	a.client.Transport = manifestTransport(func(r *http.Request) (*http.Response, error) {
		if strings.HasPrefix(r.URL.String(), a.upstream+"/") {
			return http.DefaultTransport.RoundTrip(r)
		}
		if len(r.Header.Values("Cookie")) > 0 || r.Header.Get("Authorization") != "" || r.Method != "GET" {
			return nil, status(403)
		}
		var body string
		switch r.URL.String() {
		case "https://raw.githubusercontent.com/agreyjay/yuvomi-plus/main/modules/yuvomi-plus/module.json":
			body = `{"id":"yuvomi-plus","version":"0.7.0"}`
		case "https://raw.githubusercontent.com/agreyjay/yuvomi-plus/main/modules/expenses/module.json":
			body = `{"id":"expenses","version":"0.1.0"}`
		case "https://raw.githubusercontent.com/agreyjay/yuvomi-plus/main/modules/zone-cleaning/module.json":
			body = cleaning
		default:
			return nil, status(404)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})
}

func TestUpdateChecks(t *testing.T) {
	a := fixture(t)
	mockManifests(a, `{"id":"zone-cleaning","version":"0.10.0"}`)
	check := func(user, method, site string, want int) map[string]moduleVersion {
		t.Helper()
		req := httptest.NewRequest(method, adminPrefix+"updates", nil)
		if user != "" {
			req.AddCookie(&http.Cookie{Name: "yuvomi.sid", Value: user})
		}
		req.Header.Set("Sec-Fetch-Site", site)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d", user, method, w.Code, want)
		}
		var rows map[string]moduleVersion
		if want == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &rows); err != nil {
				t.Fatal(err)
			}
			if len(rows) != 3 || rows[expenseModule].Latest != "0.1.0" || rows[adminModule].Latest != "0.7.0" {
				t.Fatal(rows)
			}
		}
		return rows
	}
	check("", "GET", "", 401)
	for _, user := range []string{"member", "plus-reader", "plus-off", "cleaning-only"} {
		check(user, "GET", "", 403)
	}
	check("admin", "GET", "cross-site", 403)
	check("admin", "POST", "", 405)
	for _, user := range []string{"admin", "disabled", "plus-only"} {
		row := check(user, "GET", "same-origin", 200)[cleaningModule]
		if row.Installed == nil || *row.Installed != "0.9.0" || row.Latest != "0.10.0" {
			t.Fatal(row)
		}
	}
	for _, bad := range []string{"", `{"id":"another","version":"1.0.0"}`, `{"id":"zone-cleaning","version":"bad"}`, strings.Repeat(" ", 65537)} {
		mockManifests(a, bad)
		if check("admin", "GET", "", 200)[cleaningModule].Latest != "" {
			t.Fatal("accepted invalid manifest")
		}
	}
}
