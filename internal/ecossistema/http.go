package ecossistema

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
)

//go:embed painel.html painel.css
var arquivosPainel embed.FS

// ValidarEndereco aceita apenas interfaces locais explícitas e porta válida.
func ValidarEndereco(endereco string) error {
	host, porta, err := net.SplitHostPort(endereco)
	if err != nil || !hostLocal(host) {
		return fmt.Errorf("endereço deve ser loopback explícito: 127.0.0.1, [::1] ou localhost")
	}
	n, err := strconv.Atoi(porta)
	if err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("porta deve ficar entre 1 e 65535")
	}
	return nil
}
func hostLocal(host string) bool { return host == "localhost" || host == "127.0.0.1" || host == "::1" }
func hostPermitido(host string) bool {
	if hostLocal(host) {
		return true
	}
	h, _, err := net.SplitHostPort(host)
	return err == nil && hostLocal(h)
}
func linkSeguro(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	return u.String()
}

type secaoPainel struct {
	Nome  string
	Itens []Item
}
type paginaPainel struct {
	Projecao                                  Projecao
	Secoes                                    []secaoPainel
	Selecionado                               *Item
	Missao, Ator, Empresa, Papel              string
	OpMissoes, OpAtores, OpEmpresas, OpPapeis []string
}

func opcoes(itens []Item, campo func(Item) string) []string {
	vistos := map[string]bool{}
	out := []string{}
	for _, it := range itens {
		v := campo(it)
		if v != "" && !vistos[v] {
			vistos[v] = true
			out = append(out, v)
		}
	}
	sort.Strings(out)
	return out
}

// Handler serve uma projeção única, sem comandos HTTP nem efeitos na leitura.
func Handler(ler func(context.Context) (Projecao, error)) http.Handler {
	css, _ := arquivosPainel.ReadFile("painel.css")
	soma := sha256.Sum256(css)
	csp := "default-src 'none'; style-src 'sha256-" + base64.StdEncoding.EncodeToString(soma[:]) + "'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"
	bruto, _ := arquivosPainel.ReadFile("painel.html")
	tpl := template.Must(template.New("painel").Funcs(template.FuncMap{"urlsegura": linkSeguro, "data": func(t interface{ Format(string) string }) string { return t.Format("02/01/2006 15:04:05 MST") }, "css": func() template.CSS { return template.CSS(css) }}).Parse(string(bruto)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", csp)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		erro := func(status int, msg string) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(status)
			if r.Method != "HEAD" {
				fmt.Fprintln(w, msg)
			}
		}
		if !hostPermitido(r.Host) {
			erro(http.StatusForbidden, "host não permitido")
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			w.Header().Set("Allow", "GET, HEAD")
			erro(405, "somente leitura: use GET ou HEAD")
			return
		}
		if r.URL.Path != "/" && r.URL.Path != "/api/projecao" && r.URL.Path != "/api/item" {
			erro(404, "não encontrado")
			return
		}
		p, err := ler(r.Context())
		if err != nil {
			erro(503, "fonte indisponível; confira o banco pelo comando local")
			return
		}
		var corpo bytes.Buffer
		if r.URL.Path != "/" {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			var valor any = p
			if r.URL.Path == "/api/item" {
				it, ok := p.Item(r.URL.Query().Get("id"))
				if !ok {
					erro(404, "item não encontrado ou ID ambíguo")
					return
				}
				valor = it
			}
			if err := json.NewEncoder(&corpo).Encode(valor); err != nil {
				erro(503, "projeção indisponível")
				return
			}
		} else {
			q := r.URL.Query()
			pg := paginaPainel{Projecao: p, Missao: q.Get("missao"), Ator: q.Get("ator"), Empresa: q.Get("empresa"), Papel: q.Get("papel")}
			pg.OpMissoes = opcoes(p.Itens, func(i Item) string { return i.Missao })
			pg.OpAtores = opcoes(p.Itens, func(i Item) string { return i.QuemAge })
			pg.OpEmpresas = opcoes(p.Itens, func(i Item) string { return i.Empresa })
			pg.OpPapeis = opcoes(p.Itens, func(i Item) string { return i.Papel })
			for _, s := range []secaoPainel{{"Precisam de você", p.Atencao}, {"Em andamento", p.Andamento}, {"Em espera", p.Espera}, {"Fila elegível", p.Fila}, {"Triagem e reconciliação", p.Triagem}, {"Entregas", p.Entregas}, {"Casos", p.Casos}, {"Bots e perfis", p.Bots}, {"Resultados", p.Resultados}, {"Supervisão", p.Sinais}, {"Rotinas desabilitadas", p.Rotinas}} {
				filtrados := []Item{}
				for _, it := range s.Itens {
					if (pg.Missao == "" || it.Missao == pg.Missao) && (pg.Ator == "" || it.QuemAge == pg.Ator) && (pg.Empresa == "" || it.Empresa == pg.Empresa) && (pg.Papel == "" || it.Papel == pg.Papel) {
						filtrados = append(filtrados, it)
					}
				}
				s.Itens = filtrados
				pg.Secoes = append(pg.Secoes, s)
			}
			if id := q.Get("id"); id != "" {
				it, ok := p.Item(id)
				if !ok {
					erro(404, "item não encontrado ou ID ambíguo")
					return
				}
				pg.Selecionado = &it
			}
			if err := tpl.Execute(&corpo, pg); err != nil {
				erro(503, "painel indisponível")
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
		}
		w.WriteHeader(200)
		if r.Method != "HEAD" {
			_, _ = w.Write(corpo.Bytes())
		}
	})
}
