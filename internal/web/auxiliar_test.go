package web

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

type gravadorTeste struct {
	h      http.Header
	status int
}

func (g *gravadorTeste) Header() http.Header         { return g.h }
func (g *gravadorTeste) Write(b []byte) (int, error) { return len(b), nil }
func (g *gravadorTeste) WriteHeader(n int)           { g.status = n }

func mustReq(m, u string) *http.Request { return httptest.NewRequest(m, u, nil) }

func redes(t *testing.T, l ...string) (r []*net.IPNet) {
	for _, x := range l {
		_, n, err := net.ParseCIDR(x)
		if err != nil {
			t.Fatal(err)
		}
		r = append(r, n)
	}
	return
}
