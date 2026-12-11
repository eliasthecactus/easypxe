package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"v0.2.0", "v0.1.0", true},
		{"v0.1.0", "v0.1.0", false},
		{"v0.1.0", "v0.2.0", false},
		{"v0.10.0", "v0.9.3", true},
		{"v0.2.0", "v0.2.0-rc1", true},
		{"v0.2.0-rc1", "v0.2.0", false},
		{"v1.0.0", "dev", false},
	}
	for _, c := range cases {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%s, %s) = %v", c.a, c.b, got)
		}
	}
}

func TestCheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != "easypxe/v0.1.0" {
			t.Errorf("user agent %q", r.Header.Get("User-Agent"))
		}
		w.Write([]byte(`{"tag_name":"v0.2.0","html_url":"https://github.com/eliasthecactus/easypxe/releases/tag/v0.2.0"}`))
	}))
	defer srv.Close()
	c := New("v0.1.0", true)
	c.url = srv.URL
	c.Check(context.Background())
	st := c.Status()
	if !st.Available || st.Latest != "v0.2.0" || st.Error != "" {
		t.Fatalf("%+v", st)
	}
	if New("dev", true).Status().Enabled {
		t.Fatal("a development build must not check")
	}
}
