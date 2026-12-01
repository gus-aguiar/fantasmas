package ecossistema

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

// TestCicloMVPIntegrado percorre um ciclo curto pelos comandos reais da Loja,
// reabre o banco e confere que a projeção é a mesma por qualquer caminho de
// leitura: Estado depois de reabrir, Ler (só leitura) e o endpoint HTTP. Não há
// rede, modelo, adapter nem Herdr.
func TestCicloMVPIntegrado(t *testing.T) {
	l, caminho := abrirTemp(t)
	agora := time.Date(2030, 1, 2, 12, 0, 0, 0, time.UTC)
	cedo, recente := agora.Add(-2*time.Hour), agora.Add(-2*time.Minute)
	n := 0
	cmd := func(autor, tipo string, dados any) {
		t.Helper()
		e := estadoDe(t, l)
		n++
		if _, err := l.Executar(ctxTeste, comando(fmt.Sprintf("ciclo-%d", n), autor, e.Revisao, tipo, dados)); err != nil {
			t.Fatalf("%s: %v", tipo, err)
		}
	}

	cmd("pessoa", CmdPoliticaDefinir, DadosPoliticaDefinir{CapacidadeGlobal: 1, Humano: "pessoa", Agora: cedo})
	cmd("conector", CmdTicketImportar, DadosTicketImportar{Fonte: "portal", Portal: "p", Numero: "1", Titulo: "Pedido sintético", Situacao: "aberto",
		Empresa: "empresa-x", Etapa: SemInformacao, Missao: "m", Via: ViaConector, Autor: "conector", ObservadoEm: cedo, Agora: cedo})
	perfil := Perfil{Versao: 1, Modelo: "m", Instrucoes: "dev", Ferramentas: []string{"ler"}}
	cmd("gengar", CmdBotSalvar, Bot{ID: "bot-dev", Papel: "desenvolvimento", Autoria: "id-dev", Habilitado: true, Capacidade: 1, PerfilDeclarado: perfil})
	cmd("gengar", CmdAcaoSalvar, Acao{ID: "implementar", Resumo: "Implementar a correção", Ator: AtorNosso, Bot: "bot-dev", Missao: "m", Prioridade: 1})

	e := estadoDe(t, l)
	bruto, _ := json.Marshal(DadosPerfilAplicar{Bot: "bot-dev", Revisao: e.Bots["bot-dev"].Revisao, Agora: recente,
		Observado: ObservacaoPerfil{Versao: 1, Hash: HashPerfil(perfil), Fonte: "verificador-teste", ConferidoEm: recente}})
	if _, err := l.Executar(ctxTeste, Comando{ID: "ciclo-conferir", Autor: "verificador-teste", Revisao: e.Revisao, Tipo: cmdPerfilConferir, Dados: bruto, conferido: true}); err != nil {
		t.Fatalf("conferir perfil: %v", err)
	}
	dev := Autoria{Identidade: "id-dev", Sessao: "sessao-1"}
	cmd("bot-dev", CmdTentativaClaim, DadosClaim{Tentativa: "t1", Acao: "implementar", Bot: "bot-dev", Autor: dev, Agora: recente,
		DuracaoSeg: int(LeasePadrao / time.Second), CapacidadeGlobal: 1})
	cmd("bot-dev", CmdTentativaConcluir, DadosConcluir{Tentativa: "t1", Fence: estadoDe(t, l).Tentativas["t1"].Fence, Autor: dev, Agora: recente,
		Evidencia: Evidencia{Rank: RankArtefato, Escopo: "implementar", Head: "h1", Referencia: "commit-1", Autor: "verificador-teste", Em: recente}})
	cmd("gengar", CmdResumoPublicar, DadosResumoPublicar{Texto: "Ciclo curto concluído.", Agora: recente})

	antes := estadoDe(t, l)
	if antes.Acoes["implementar"].Estado != AcaoConcluida {
		t.Fatalf("o ciclo não concluiu a ação: %+v", antes.Acoes["implementar"])
	}
	if err := l.Fechar(); err != nil {
		t.Fatal(err)
	}

	reaberta, err := Abrir(caminho)
	if err != nil {
		t.Fatalf("reabrir: %v", err)
	}
	defer reaberta.Fechar()
	depois, err := reaberta.Estado(ctxTeste)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(antes, depois) {
		t.Fatal("o estado mudou ao reabrir o banco")
	}
	lido, err := Ler(ctxTeste, caminho)
	if err != nil {
		t.Fatalf("Ler: %v", err)
	}
	p1, p2, p3 := Projetar(antes, agora), Projetar(depois, agora), Projetar(lido, agora)
	if !reflect.DeepEqual(p1, p2) || !reflect.DeepEqual(p1, p3) {
		t.Fatal("as projeções de antes de fechar, depois de reabrir e do Ler divergem")
	}
	if p1.Revisao != antes.Revisao || len(p1.Resultados) != 1 || len(p1.Atencao) != 0 {
		t.Errorf("projeção inesperada: revisão %d (quer %d), resultados %d (quer 1), atenção %d (quer 0)", p1.Revisao, antes.Revisao, len(p1.Resultados), len(p1.Atencao))
	}

	// o endpoint serve exatamente a mesma projeção
	srv := httptest.NewServer(Handler(func(context.Context) (Projecao, error) { return p1, nil }))
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/api/projecao")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var api Projecao
	if err := json.NewDecoder(resp.Body).Decode(&api); err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(api)
	b, _ := json.Marshal(p1)
	if string(a) != string(b) {
		t.Errorf("o endpoint serve outra projeção:\nendpoint: %s\ndireta:   %s", a, b)
	}
}
