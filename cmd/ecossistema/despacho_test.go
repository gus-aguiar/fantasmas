package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fantasmas/internal/ecossistema"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type adapterTeste struct {
	em      time.Time
	inicios int
}

func (a *adapterTeste) Capacidades(context.Context) (ecossistema.Capacidades, error) {
	return ecossistema.Capacidades{Adapter: "fake", Versao: "1", Observadas: true, Habilitado: true, Consulta: true}, nil
}
func (a *adapterTeste) PerfilAplicado(_ context.Context, b ecossistema.Bot) (ecossistema.ObservacaoPerfil, error) {
	return ecossistema.ObservacaoPerfil{Versao: b.PerfilDeclarado.Versao, Hash: ecossistema.HashPerfil(b.PerfilDeclarado), Fonte: "fake-observado", ConferidoEm: a.em}, nil
}
func (a *adapterTeste) Iniciar(context.Context, ecossistema.PedidoExecucao) (ecossistema.ResultadoExecucao, error) {
	a.inicios++
	return ecossistema.ResultadoExecucao{}, errors.New("resposta incerta")
}
func (a *adapterTeste) Consultar(context.Context, string) (ecossistema.ResultadoExecucao, error) {
	return ecossistema.ResultadoExecucao{Estado: ecossistema.EfeitoIncerto}, nil
}
func TestCLIDespachoComFake(t *testing.T) {
	banco := filepath.Join(t.TempDir(), "p", "b.db")
	agora := time.Date(2030, 1, 2, 12, 0, 0, 0, time.UTC)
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
		_, err := l.Executar(context.Background(), ecossistema.Comando{ID: strings.Repeat("x", n), Autor: autor, Revisao: e.Revisao, Tipo: tipo, Dados: b})
		if err != nil {
			t.Fatal(err)
		}
	}
	exec(ecossistema.CmdBotSalvar, "pessoa", ecossistema.Bot{ID: "dev", Autoria: "id-dev", Papel: "desenvolvimento", Habilitado: true, Capacidade: 1, PerfilDeclarado: ecossistema.Perfil{Versao: 1}})
	exec(ecossistema.CmdAcaoSalvar, "pessoa", ecossistema.Acao{ID: "a", Resumo: "exemplo", Ator: ecossistema.AtorNosso, Bot: "dev"})
	ad := &adapterTeste{em: agora}
	_, err = ecossistema.AplicarPerfil(context.Background(), l, ad, ecossistema.PedidoPerfil{Comando: "perfil", Autor: "pessoa", Bot: "dev", Agora: agora})
	if err != nil {
		t.Fatal(err)
	}
	exec(ecossistema.CmdTentativaClaim, "id-dev", ecossistema.DadosClaim{Tentativa: "t", Acao: "a", Bot: "dev", Autor: ecossistema.Autoria{Identidade: "id-dev", Sessao: "s"}, Agora: agora, DuracaoSeg: 300, CapacidadeGlobal: 1})
	p := `{"comando":"despacho","autor":"id-dev","tentativa":"t","fence":1,"sessao":{"identidade":"id-dev","sessao":"s"},"efeito":"efeito"}`
	var out, er bytes.Buffer
	d := dependencias{agora: func() time.Time { return agora }, adapter: func(opcoes) ecossistema.Adapter { return ad }}
	args := []string{"--banco", banco, "--autor", "id-dev", "--confirmar", "--habilitar-herdr", "despachar"}
	if rc := rodar(args, strings.NewReader(p), &out, &er, d); rc != 0 {
		t.Fatal(er.String())
	}
	if ad.inicios != 1 || !strings.Contains(out.String(), `"incerto"`) {
		t.Fatal(out.String(), ad.inicios)
	}
	out.Reset()
	if rc := rodar(args, strings.NewReader(p), &out, &er, d); rc != 0 {
		t.Fatal(er.String())
	}
	if ad.inicios != 1 {
		t.Fatal("retry duplicou efeito")
	}
}
