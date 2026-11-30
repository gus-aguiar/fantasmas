package ecossistema

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

// runnerFalso grava cada argv e responde pelo par subcomando/verbo.
type runnerFalso struct {
	chamadas [][]string
	saidas   map[string]string
	erros    map[string]error
}

func (r *runnerFalso) Run(_ context.Context, argv ...string) (string, error) {
	r.chamadas = append(r.chamadas, append([]string(nil), argv...))
	chave := strings.Join(argv, " ")
	if len(argv) >= 3 {
		chave = argv[1] + " " + argv[2]
	}
	return r.saidas[chave], r.erros[chave]
}

type verificadorFalso struct{ chamadas int }

func (v *verificadorFalso) PerfilObservado(_ context.Context, b Bot) (ObservacaoPerfil, error) {
	v.chamadas++
	return observado(b), nil
}

const saidaTabCreate = `{"result":{"root_pane":{"pane_id":"pane-9"},"tab":{"tab_id":"tab-7"}}}`

func herdrTeste(r *runnerFalso) *AdapterHerdr {
	return &AdapterHerdr{Runner: r, Habilitado: true, Workspace: "ws-1", Dir: "/tmp/raiz-sintetica",
		Harness: "claude", ComandoVersao: []string{"herdr", "--version"}, Verificador: &verificadorFalso{}}
}

func pedidoExec() PedidoExecucao {
	return PedidoExecucao{Chave: "chave-1", Tentativa: "t1", Acao: "a", Bot: "dev", Fence: 3,
		Resumo: "arrumar o `id` de $(touch /tmp/p); echo 'oi'"}
}

func TestAdapterHerdr(t *testing.T) {
	t.Run("desabilitado por padrão não chama nada", func(t *testing.T) {
		r := &runnerFalso{}
		ad := &AdapterHerdr{Runner: r, Workspace: "ws-1", Dir: "/tmp/x", Harness: "claude"}
		_, err := ad.Iniciar(ctxTeste, pedidoExec())
		exigirErro(t, err, ErrRecusado)
		caps, err := ad.Capacidades(ctxTeste)
		if err != nil || caps.Habilitado || caps.Observadas || caps.Motivo == "" {
			t.Errorf("capacidades do desabilitado = %+v, %v", caps, err)
		}
		if len(r.chamadas) != 0 {
			t.Errorf("adapter desabilitado chamou o runner: %v", r.chamadas)
		}
	})

	t.Run("capacidades e versão só valem observadas", func(t *testing.T) {
		r := &runnerFalso{saidas: map[string]string{"herdr --version": "herdr 9.9-sintetico\n"}}
		ad := herdrTeste(r)
		caps, err := ad.Capacidades(ctxTeste)
		if err != nil || !caps.Observadas || caps.Versao != "herdr 9.9-sintetico" || !caps.Habilitado || !caps.Consulta {
			t.Errorf("capacidades = %+v, %v", caps, err)
		}
		if !reflect.DeepEqual(r.chamadas, [][]string{{"herdr", "--version"}}) {
			t.Errorf("chamadas = %v", r.chamadas)
		}

		semComando := herdrTeste(&runnerFalso{})
		semComando.ComandoVersao = nil
		if caps, _ := semComando.Capacidades(ctxTeste); caps.Observadas || caps.Versao != "" || caps.Motivo == "" {
			t.Errorf("sem comando de versão = %+v", caps)
		}
		falha := herdrTeste(&runnerFalso{erros: map[string]error{"herdr --version": errors.New("não achei")}})
		if caps, _ := falha.Capacidades(ctxTeste); caps.Observadas || caps.Versao != "" {
			t.Errorf("versão com erro = %+v", caps)
		}
		vazia := herdrTeste(&runnerFalso{saidas: map[string]string{"herdr --version": "  \n"}})
		if caps, _ := vazia.Capacidades(ctxTeste); caps.Observadas {
			t.Errorf("versão vazia = %+v", caps)
		}
	})

	t.Run("perfil exige verificador externo", func(t *testing.T) {
		ad := herdrTeste(&runnerFalso{})
		v := ad.Verificador.(*verificadorFalso)
		b := botTeste("dev", "")
		o, err := ad.PerfilAplicado(ctxTeste, b)
		if err != nil || o.Hash != HashPerfil(b.PerfilDeclarado) || v.chamadas != 1 {
			t.Errorf("com verificador = %+v, %v", o, err)
		}
		ad.Verificador = nil
		_, err = ad.PerfilAplicado(ctxTeste, b)
		exigirErro(t, err, ErrSemProva)
	})

	t.Run("inicia sem foco, com correlação e texto literal", func(t *testing.T) {
		r := &runnerFalso{saidas: map[string]string{"tab create": saidaTabCreate}}
		ad := herdrTeste(r)
		res, err := ad.Iniciar(ctxTeste, pedidoExec())
		if err != nil || res.Estado != EfeitoConfirmado || res.Prova == nil {
			t.Fatalf("Iniciar = %+v, %v", res, err)
		}
		if !strings.Contains(res.Prova.Referencia, "tab-7") || !strings.Contains(res.Prova.Referencia, "pane-9") || res.Prova.Fonte == "" {
			t.Errorf("prova = %+v", res.Prova)
		}
		if len(r.chamadas) != 2 {
			t.Fatalf("chamadas = %v", r.chamadas)
		}
		querCriar := []string{"herdr", "tab", "create", "--workspace", "ws-1", "--cwd", "/tmp/raiz-sintetica",
			"--label", "eco-chave-1", "--env", "ECOSSISTEMA_CHAVE=chave-1", "--no-focus"}
		if !reflect.DeepEqual(r.chamadas[0], querCriar) {
			t.Errorf("tab create = %q\nquer        %q", r.chamadas[0], querCriar)
		}
		querLinha := `claude 'Ecossistema: chave chave-1, ação a, tentativa t1, fence 3. arrumar o ` + "`id`" +
			` de $(touch /tmp/p); echo '\''oi'\'''`
		querRodar := []string{"herdr", "pane", "run", "pane-9", querLinha}
		if !reflect.DeepEqual(r.chamadas[1], querRodar) {
			t.Errorf("pane run = %q\nquer      %q", r.chamadas[1], querRodar)
		}
	})

	t.Run("recusa antes de qualquer efeito", func(t *testing.T) {
		casos := map[string]func(*AdapterHerdr, *PedidoExecucao){
			"harness fora da lista":      func(a *AdapterHerdr, _ *PedidoExecucao) { a.Harness = "sh -c" },
			"sem workspace":              func(a *AdapterHerdr, _ *PedidoExecucao) { a.Workspace = "" },
			"sem diretório":              func(a *AdapterHerdr, _ *PedidoExecucao) { a.Dir = "" },
			"chave insegura":             func(_ *AdapterHerdr, p *PedidoExecucao) { p.Chave = "x; rm -rf" },
			"chave vazia":                func(_ *AdapterHerdr, p *PedidoExecucao) { p.Chave = "" },
			"sem runner":                 func(a *AdapterHerdr, _ *PedidoExecucao) { a.Runner = nil },
			"resumo com quebra de linha": func(_ *AdapterHerdr, p *PedidoExecucao) { p.Resumo = "um\nrm -rf x" },
		}
		for nome, muda := range casos {
			r := &runnerFalso{saidas: map[string]string{"tab create": saidaTabCreate}}
			ad := herdrTeste(r)
			p := pedidoExec()
			muda(ad, &p)
			_, err := ad.Iniciar(ctxTeste, p)
			if !errors.Is(err, ErrRecusado) || len(r.chamadas) != 0 {
				t.Errorf("%s: erro = %v, chamadas = %v", nome, err, r.chamadas)
			}
		}
	})

	t.Run("falha ambígua fica incerta", func(t *testing.T) {
		casos := map[string]struct {
			r        *runnerFalso
			chamadas int
		}{
			"tab create com erro": {&runnerFalso{erros: map[string]error{"tab create": errors.New("timeout")}}, 1},
			"tab create sem pane": {&runnerFalso{saidas: map[string]string{"tab create": `{"result":{"tab":{"tab_id":"tab-7"}}}`}}, 1},
			"tab create ilegível": {&runnerFalso{saidas: map[string]string{"tab create": `<html>`}}, 1},
			"pane run com erro": {&runnerFalso{saidas: map[string]string{"tab create": saidaTabCreate},
				erros: map[string]error{"pane run": errors.New("pane sumiu")}}, 2},
		}
		for nome, c := range casos {
			res, err := herdrTeste(c.r).Iniciar(ctxTeste, pedidoExec())
			if err == nil || errors.Is(err, ErrRecusado) || res.Estado != EfeitoIncerto || res.Prova != nil || res.Detalhe == "" {
				t.Errorf("%s: res = %+v, erro = %v; quer incerto com erro ambíguo", nome, res, err)
			}
			if len(c.r.chamadas) != c.chamadas {
				t.Errorf("%s: chamadas = %v, quer %d (sem repetição)", nome, c.r.chamadas, c.chamadas)
			}
		}
	})

	t.Run("consulta por correlação nunca confirma sozinha", func(t *testing.T) {
		casos := map[string]string{
			"aba existe":           `{"result":{"tabs":[{"tab_id":"tab-7","label":"eco-chave-1"},{"tab_id":"tab-8","label":"outra"}]}}`,
			"aba ausente":          `{"result":{"tabs":[{"tab_id":"tab-8","label":"outra"}]}}`,
			"formato desconhecido": `{"itens":[{"nome":"eco-chave-1"}]}`,
			"ilegível":             `não é json`,
			"vazio":                ``,
		}
		for nome, saida := range casos {
			r := &runnerFalso{saidas: map[string]string{"tab list": saida}}
			res, err := herdrTeste(r).Consultar(ctxTeste, "chave-1")
			if err != nil || res.Estado != EfeitoIncerto || res.Prova != nil || res.Detalhe == "" {
				t.Errorf("%s: res = %+v, erro = %v; quer incerto sem prova", nome, res, err)
			}
			if !reflect.DeepEqual(r.chamadas, [][]string{{"herdr", "tab", "list", "--workspace", "ws-1"}}) {
				t.Errorf("%s: chamadas = %v", nome, r.chamadas)
			}
		}
		existe, _ := herdrTeste(&runnerFalso{saidas: map[string]string{"tab list": casos["aba existe"]}}).Consultar(ctxTeste, "chave-1")
		ausente, _ := herdrTeste(&runnerFalso{saidas: map[string]string{"tab list": casos["aba ausente"]}}).Consultar(ctxTeste, "chave-1")
		if !strings.Contains(existe.Detalhe, "tab-7") || existe.Detalhe == ausente.Detalhe {
			t.Errorf("detalhes não distinguem aba vista de ausente: %q / %q", existe.Detalhe, ausente.Detalhe)
		}
		r := &runnerFalso{erros: map[string]error{"tab list": errors.New("caiu")}}
		if _, err := herdrTeste(r).Consultar(ctxTeste, "chave-1"); err == nil {
			t.Error("erro do runner na consulta foi engolido")
		}
		r = &runnerFalso{}
		if _, err := herdrTeste(r).Consultar(ctxTeste, "x; rm"); err == nil || len(r.chamadas) != 0 {
			t.Errorf("chave insegura consultada: %v, %v", err, r.chamadas)
		}
	})
}

func TestAdapterHerdrDespacho(t *testing.T) {
	l, _ := abrirTemp(t)
	dev := botPronto(t, l, botTeste("dev", ""))
	salvarAcao(t, l, acaoNossa("a", "dev"))
	exigir(t, l, CmdTentativaClaim, claimDe("t1", "a", dev, agoraTeste))

	// Sem verificador de perfil, o Herdr não prova o runtime: fica bloqueado.
	r := &runnerFalso{saidas: map[string]string{"herdr --version": "herdr 9.9-sintetico", "tab create": saidaTabCreate}}
	ad := herdrTeste(r)
	ad.Verificador = nil
	_, err := Despachar(ctxTeste, l, ad, pedidoDe("h0", "t1", "chave-1", 1, dev, agoraTeste))
	exigirErro(t, err, ErrBloqueado)
	for _, c := range r.chamadas {
		if len(c) > 1 && c[1] != "--version" {
			t.Fatalf("bloqueado, mas chamou %v", c)
		}
	}
	if len(estadoDe(t, l).Efeitos) != 0 {
		t.Fatal("bloqueio gravou efeito")
	}
	_, err = AplicarPerfil(ctxTeste, l, ad, PedidoPerfil{Comando: "p0", Autor: "gengar", Bot: "dev", Agora: agoraTeste})
	exigirErro(t, err, ErrSemProva)

	// Com verificador: aplicar perfil grava o que o adapter observou.
	ad.Verificador = &verificadorFalso{}
	rec, err := AplicarPerfil(ctxTeste, l, ad, PedidoPerfil{Comando: "p1", Autor: "gengar", Bot: "dev", Agora: agoraTeste})
	if err != nil || rec.Revisao == 0 {
		t.Fatalf("AplicarPerfil = %+v, %v", rec, err)
	}
	if p := estadoDe(t, l).Bots["dev"].PerfilAplicado; p == nil || p.Fonte != "verificador-sintetico" || p.Divergencia != "" {
		t.Fatalf("perfil aplicado = %+v", p)
	}

	// Falha ambígua no pane run: incerto; novo despacho consulta e não cria outra aba.
	r.erros = map[string]error{"pane run": errors.New("timeout")}
	res, err := Despachar(ctxTeste, l, ad, pedidoDe("h1", "t1", "chave-1", 1, dev, agoraTeste))
	if err != nil || res.Estado != EfeitoIncerto {
		t.Fatalf("despacho ambíguo = %+v, %v", res, err)
	}
	r.erros = nil
	r.saidas["tab list"] = `{"result":{"tabs":[{"tab_id":"tab-7","label":"eco-chave-1"}]}}`
	res, err = Despachar(ctxTeste, l, ad, pedidoDe("h2", "t1", "chave-2", 1, dev, agoraTeste))
	if err != nil || res.Estado != EfeitoIncerto || res.Iniciou {
		t.Fatalf("redespacho = %+v, %v", res, err)
	}
	criadas, listadas := 0, 0
	for _, c := range r.chamadas {
		if len(c) > 2 && c[1] == "tab" && c[2] == "create" {
			criadas++
		}
		if len(c) > 2 && c[1] == "tab" && c[2] == "list" {
			listadas++
		}
	}
	if criadas != 1 || listadas != 1 {
		t.Errorf("abas criadas = %d (quer 1), consultas = %d (quer 1)", criadas, listadas)
	}
	if ef := estadoDe(t, l).Efeitos["chave-1"]; ef.Estado != EfeitoIncerto {
		t.Errorf("aba existente confirmou o efeito: %+v", ef)
	}
}
