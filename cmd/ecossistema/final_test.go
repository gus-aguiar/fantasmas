package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fantasmas/internal/ecossistema"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestCLILimiteDeEntrada: a entrada acima de 1 MiB é recusada antes de virar
// comando. Sem o limite, o mesmo JSON seria um acao.salvar válido.
func TestCLILimiteDeEntrada(t *testing.T) {
	banco := filepath.Join(t.TempDir(), "p", "b.db")
	chamar(t, banco, "", "--autor", "pessoa", "--confirmar", "init")
	args := []string{"--autor", "pessoa", "--confirmar", "comando"}
	envelope := func(id string, tamanho int) string {
		return `{"id":"` + id + `","autor":"pessoa","revisao":0,"tipo":"acao.salvar","dados":{"id":"a","resumo":"` +
			strings.Repeat("x", tamanho) + `","ator":"humano"}}`
	}
	rc, _, er := chamar(t, banco, envelope("grande", 1<<20+1), args...)
	if rc == 0 || !strings.Contains(er, "excede 1 MiB") {
		t.Fatalf("entrada acima do limite: rc %d, stderr %.200q", rc, er)
	}
	if e, err := ecossistema.Ler(context.Background(), banco); err != nil || e.Revisao != 0 {
		t.Fatalf("a recusa mudou o banco: revisão %d, %v", e.Revisao, err)
	}
	// Logo abaixo do limite o mesmo comando entra: o teto é de 1 MiB, não menor.
	if rc, _, er := chamar(t, banco, envelope("cabe", 1<<19), args...); rc != 0 {
		t.Fatalf("entrada dentro do limite recusada: %.200q", er)
	}
}

// TestCLIReplayComRelogioDoHost: repetir o comando com o relógio do host em
// outra hora devolve o mesmo recibo, não reaplica e não avança o relógio.
func TestCLIReplayComRelogioDoHost(t *testing.T) {
	banco := filepath.Join(t.TempDir(), "p", "b.db")
	chamar(t, banco, "", "--autor", "pessoa", "--confirmar", "init")
	cmd := `{"id":"p","autor":"pessoa","revisao":0,"tipo":"politica.definir","dados":{"capacidade_global":2,"revisao":0,"humano":"pessoa"}}`
	args := []string{"--autor", "pessoa", "--confirmar", "--ateste-humano", "pessoa", "comando"}
	rodarEm := func(hora time.Time) (int, string, string) {
		var out, er bytes.Buffer
		rc := rodar(append([]string{"--banco", banco}, args...), strings.NewReader(cmd), &out, &er,
			dependencias{agora: func() time.Time { return hora }})
		return rc, out.String(), er.String()
	}
	h1 := time.Date(2030, 1, 2, 12, 0, 0, 0, time.UTC)
	rc, primeiro, er := rodarEm(h1)
	if rc != 0 {
		t.Fatal(er)
	}
	rc, replay, er := rodarEm(h1.Add(5 * time.Minute))
	if rc != 0 || replay != primeiro {
		t.Fatalf("replay em outra hora: rc %d, recibo %q (primeiro %q), %s", rc, replay, primeiro, er)
	}
	e, err := ecossistema.Ler(context.Background(), banco)
	if err != nil || e.Revisao != 1 || !e.Relogio.Equal(h1) {
		t.Fatalf("replay reaplicou ou avançou o relógio: revisão %d, relógio %s, %v", e.Revisao, e.Relogio, err)
	}
}

// adapterConfirma é o adapter de teste cuja consulta devolve prova.
type adapterConfirma struct{ adapterTeste }

func (a *adapterConfirma) Consultar(context.Context, string) (ecossistema.ResultadoExecucao, error) {
	return ecossistema.ResultadoExecucao{Estado: ecossistema.EfeitoConfirmado,
		Prova: &ecossistema.ProvaEfeito{Referencia: "sessao-sintetica", Fonte: "fake-observado", Em: a.em}}, nil
}

// prepararEfeitoIncerto monta um banco com um bot, uma ação, a tentativa e um
// efeito incerto (o início do adapter falso volta ambíguo).
func prepararEfeitoIncerto(t *testing.T) (banco string, agora time.Time, ad *adapterTeste) {
	t.Helper()
	banco = filepath.Join(t.TempDir(), "p", "b.db")
	agora = time.Date(2030, 1, 2, 12, 0, 0, 0, time.UTC)
	l, err := ecossistema.Abrir(banco)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Fechar()
	n := 0
	exec := func(tipo, autor string, d any) {
		t.Helper()
		n++
		e, _ := l.Estado(context.Background())
		b, _ := json.Marshal(d)
		if _, err := l.Executar(context.Background(), ecossistema.Comando{ID: strings.Repeat("y", n), Autor: autor, Revisao: e.Revisao, Tipo: tipo, Dados: b}); err != nil {
			t.Fatal(err)
		}
	}
	exec(ecossistema.CmdBotSalvar, "pessoa", ecossistema.Bot{ID: "dev", Autoria: "id-dev", Papel: "desenvolvimento", Habilitado: true, Capacidade: 1, PerfilDeclarado: ecossistema.Perfil{Versao: 1}})
	exec(ecossistema.CmdAcaoSalvar, "pessoa", ecossistema.Acao{ID: "a", Resumo: "exemplo", Ator: ecossistema.AtorNosso, Bot: "dev"})
	ad = &adapterTeste{em: agora}
	if _, err := ecossistema.AplicarPerfil(context.Background(), l, ad, ecossistema.PedidoPerfil{Comando: "perfil", Autor: "pessoa", Bot: "dev", Agora: agora}); err != nil {
		t.Fatal(err)
	}
	exec(ecossistema.CmdTentativaClaim, "id-dev", ecossistema.DadosClaim{Tentativa: "t", Acao: "a", Bot: "dev", Autor: ecossistema.Autoria{Identidade: "id-dev", Sessao: "s"}, Agora: agora, DuracaoSeg: 300, CapacidadeGlobal: 1})
	return banco, agora, ad
}

// TestCLIPerfilConferirEReconciliar: os dois subcomandos passam pelo adapter e
// pela guarda de autor; sem prova do adapter nada é resolvido.
func TestCLIPerfilConferirEReconciliar(t *testing.T) {
	banco, agora, ad := prepararEfeitoIncerto(t)
	deps := func(a ecossistema.Adapter) dependencias {
		return dependencias{agora: func() time.Time { return agora }, adapter: func(opcoes) ecossistema.Adapter { return a }}
	}
	rodarCom := func(a ecossistema.Adapter, entrada string, args ...string) (int, string, string) {
		var out, er bytes.Buffer
		rc := rodar(append([]string{"--banco", banco}, args...), strings.NewReader(entrada), &out, &er, deps(a))
		return rc, out.String(), er.String()
	}

	// perfil-conferir: autor do pedido tem de ser o de --autor, e exige --confirmar.
	perfil := `{"comando":"conferir-1","autor":"pessoa","bot":"dev"}`
	if rc, _, er := rodarCom(ad, perfil, "--autor", "outra", "--confirmar", "perfil-conferir"); rc == 0 || !strings.Contains(er, "autor do pedido difere") {
		t.Fatalf("perfil-conferir com autor divergente: rc %d, %q", rc, er)
	}
	if rc, _, _ := rodarCom(ad, perfil, "--autor", "pessoa", "perfil-conferir"); rc == 0 {
		t.Fatal("perfil-conferir sem --confirmar aceito")
	}
	if rc, out, er := rodarCom(ad, perfil, "--autor", "pessoa", "--confirmar", "perfil-conferir"); rc != 0 {
		t.Fatalf("perfil-conferir: %s %s", out, er)
	}
	e, err := ecossistema.Ler(context.Background(), banco)
	if err != nil || e.Bots["dev"].PerfilAplicado == nil || !e.Bots["dev"].PerfilAplicado.Conferida {
		t.Fatalf("perfil não ficou conferido pelo adapter: %+v %v", e.Bots["dev"].PerfilAplicado, err)
	}

	// despachar deixa o efeito incerto; reconciliar com consulta sem prova não resolve.
	despacho := `{"comando":"despacho","autor":"id-dev","tentativa":"t","fence":1,"sessao":{"identidade":"id-dev","sessao":"s"},"efeito":"efeito"}`
	if rc, _, er := rodarCom(ad, despacho, "--autor", "id-dev", "--confirmar", "--habilitar-herdr", "despachar"); rc != 0 {
		t.Fatal(er)
	}
	rec := `{"comando":"rec-1","autor":"id-dev","efeito":"efeito"}`
	if rc, _, er := rodarCom(ad, rec, "--autor", "outra", "--confirmar", "reconciliar"); rc == 0 || !strings.Contains(er, "autor do pedido difere") {
		t.Fatalf("reconciliar com autor divergente: rc %d, %q", rc, er)
	}
	rc, out, er := rodarCom(ad, rec, "--autor", "id-dev", "--confirmar", "reconciliar")
	if rc != 0 || !strings.Contains(out, `"incerto"`) {
		t.Fatalf("reconciliar sem prova: rc %d, %s %s", rc, out, er)
	}
	if e, _ := ecossistema.Ler(context.Background(), banco); e.Efeitos["efeito"].Estado != ecossistema.EfeitoIncerto {
		t.Fatalf("reconciliar sem prova resolveu o efeito: %+v", e.Efeitos["efeito"])
	}

	// Com prova do adapter, o efeito é resolvido.
	rc, out, er = rodarCom(&adapterConfirma{*ad}, `{"comando":"rec-2","autor":"id-dev","efeito":"efeito"}`, "--autor", "id-dev", "--confirmar", "reconciliar")
	if rc != 0 || !strings.Contains(out, `"confirmado"`) {
		t.Fatalf("reconciliar com prova: rc %d, %s %s", rc, out, er)
	}
	if e, _ := ecossistema.Ler(context.Background(), banco); e.Efeitos["efeito"].Estado != ecossistema.EfeitoConfirmado {
		t.Fatalf("efeito não foi confirmado: %+v", e.Efeitos["efeito"])
	}
}
