package vendor

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestReadOpencodeLimit(t *testing.T) {
	body := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
	defer srv.Close()
	const list = `{"data":[{"id":"m","providerID":"p","limit":{"input":5}},{"id":"n","providerID":"p","limit":{"context":9}}]}`
	for _, c := range []struct {
		body, model string
		limit       int
		loaded      bool
	}{
		{`{"data":[]}`, "p/m", 0, false},
		{list, "p/m", 5, true},
		{list, "p/n", 0, true},
		{list, "p/absent", 0, true},
		{list, "other/m", 0, false},
	} {
		body = c.body
		limit, loaded, err := readOpencodeLimit(context.Background(), srv.URL, "x", c.model)
		if err != nil || limit != c.limit || loaded != c.loaded {
			t.Errorf("%s in %s: %d %v %v, want %d %v", c.model, c.body, limit, loaded, err, c.limit, c.loaded)
		}
	}
}
