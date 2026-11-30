package ecossistema

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPLeituraSegura(t *testing.T) {
	p := Projetar(Demo(agoraTeste), agoraTeste)
	p.Resumo = &ResumoProjetado{Texto: "<script>alert(1)</script>"}
	h := Handler(func(context.Context) (Projecao, error) { return p, nil })
	for _, tc := range []struct {
		metodo, caminho, host string
		codigo                int
	}{{"GET", "/", "localhost:7482", 200}, {"HEAD", "/", "127.0.0.1:7482", 200}, {"POST", "/api/projecao", "localhost", 405}, {"GET", "/inexistente", "localhost", 404}, {"GET", "/api/item?id=nada", "localhost", 404}, {"GET", "/api/projecao", "evil.invalid", 403}} {
		r := httptest.NewRequest(tc.metodo, tc.caminho, nil)
		r.Host = tc.host
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.codigo {
			t.Errorf("%s %s: %d, quer%d", tc.metodo, tc.caminho, w.Code, tc.codigo)
		}
		if w.Header().Get("Content-Security-Policy") == "" {
			t.Error("CSP ausente")
		}
		if tc.metodo == "HEAD" && w.Body.Len() != 0 {
			t.Error("HEAD com body")
		}
		if tc.caminho == "/" && strings.Contains(w.Body.String(), "<script>alert") {
			t.Error("HTML não escapado")
		}
	}
	h = Handler(func(context.Context) (Projecao, error) { return Projecao{}, errors.New("segredo /caminho/privado") })
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/projecao", nil)
	r.Host = "localhost"
	h.ServeHTTP(w, r)
	if w.Code != 503 || strings.Contains(w.Body.String(), "privado") {
		t.Fatalf("erro vazado: %d %s", w.Code, w.Body)
	}
}
func TestHTTPBinding(t *testing.T) {
	for _, s := range []string{"0.0.0.0:1", ":7482", "example.org:1", "127.0.0.1:0", "localhost:99999"} {
		if ValidarEndereco(s) == nil {
			t.Errorf("aceitou %s", s)
		}
	}
	for _, s := range []string{"127.0.0.1:7482", "localhost:7482", "[::1]:7482"} {
		if err := ValidarEndereco(s); err != nil {
			t.Errorf("recusou %s: %v", s, err)
		}
	}
}
func TestPainelDetalheFiltros(t *testing.T) {
	p := Projetar(Demo(agoraTeste), agoraTeste)
	it := p.Casos[0]
	h := Handler(func(context.Context) (Projecao, error) { return p, nil })
	for _, path := range []string{"/?id=" + it.Chave, "/?missao=nao-existe", "/api/item?id=" + it.Chave} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", path, nil)
		r.Host = "localhost"
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
		if strings.HasPrefix(path, "/?id=") && !strings.Contains(w.Body.String(), "Próximo passo") {
			t.Fatal("detalhe ausente")
		}
	}
}
