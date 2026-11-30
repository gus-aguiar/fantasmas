package ecossistema

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestCLIPoliticaPersistida(t *testing.T) {
	l, _ := abrirTemp(t)
	b := botPronto(t, l, botTeste("dev", ""))
	salvarAcao(t, l, Acao{ID: "a", Resumo: "a", Ator: AtorNosso, Bot: b.ID})
	d := claimDe("t", "a", b, agoraTeste)
	d.CapacidadeGlobal = 999
	_, err := tentar(t, l, CmdTentativaClaim, d)
	if !errors.Is(err, ErrAdmissao) {
		t.Fatalf("teto arbitrário aceito: %v", err)
	}
	d.CapacidadeGlobal = 1
	exigir(t, l, CmdTentativaClaim, d)
	outro := botPronto(t, l, botTeste("outro", ""))
	salvarAcao(t, l, Acao{ID: "b", Resumo: "b", Ator: AtorNosso, Bot: outro.ID})
	segundo := claimDe("t2", "b", outro, agoraTeste)
	segundo.CapacidadeGlobal = 2
	recusar(t, l, "teto divergente", CmdTentativaClaim, segundo, ErrAdmissao)
	dados := DadosPoliticaDefinir{CapacidadeGlobal: 2, Humano: "pessoa", Agora: agoraTeste}
	_, err = l.Executar(ctxTeste, comando("politica-bot", outro.Autoria, estadoDe(t, l).Revisao, CmdPoliticaDefinir, dados))
	exigirErro(t, err, ErrInvalido)
	_, err = l.Executar(ctxTeste, comando("politica-pessoa", "pessoa", estadoDe(t, l).Revisao, CmdPoliticaDefinir, dados))
	if err != nil {
		t.Fatal(err)
	}
	exigir(t, l, CmdTentativaClaim, segundo)
	dados.CapacidadeGlobal = 3
	_, err = l.Executar(ctxTeste, comando("politica-stale", "pessoa", estadoDe(t, l).Revisao, CmdPoliticaDefinir, dados))
	exigirErro(t, err, ErrRevisao)
}

func TestCLIEventoGuardaHoraAplicada(t *testing.T) {
	l, caminho := abrirTemp(t)
	c := comando("hora", "pessoa", 0, CmdPoliticaDefinir, DadosPoliticaDefinir{CapacidadeGlobal: 2, Humano: "pessoa", Agora: agoraTeste.Add(-time.Hour)})
	r, err := l.ExecutarAgora(ctxTeste, c, agoraTeste)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := l.ExecutarAgora(ctxTeste, c, agoraTeste.Add(time.Hour))
	if err != nil || r.Revisao != replay.Revisao {
		t.Fatal("replay", err)
	}
	var raw string
	if err := bruto(t, caminho).QueryRow("SELECT dados FROM eventos WHERE comando='hora'").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var d DadosPoliticaDefinir
	if err := json.Unmarshal([]byte(raw), &d); err != nil || !d.Agora.Equal(agoraTeste) {
		t.Fatalf("evento não guarda comando aplicado: %s %v", raw, err)
	}
}
