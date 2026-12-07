package report

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPatternEscapaComodines(t *testing.T) {
	for q, want := range map[string]string{"deploy": "%deploy%", "100%": `%100\\%%`, "a_b": `%a\\_b%`, `c:\x`: `%c:\\\\x%`} {
		if got := pattern(q); got != want {
			t.Errorf("%q: %q, esperaba %q", q, got, want)
		}
	}
}

func TestSearchNoPegaElTextoEnElSQL(t *testing.T) {
	var query, param string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query, param = r.URL.Query().Get("query"), r.URL.Query().Get("param_pattern")
	}))
	defer srv.Close()
	w := httptest.NewRecorder()
	ClickHouse{URL: srv.URL}.Search(w, httptest.NewRequest("GET", "/api/search?q=%27%20OR%201", nil))
	if w.Code != 200 || query != searchQuery || param != "%' OR 1%" || w.Body.String() != "[]\n" {
		t.Fatalf("%d %q %q", w.Code, param, w.Body)
	}
}
