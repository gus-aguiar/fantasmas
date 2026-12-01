package ecossistema

import (
	"testing"
	"time"
)

// TestEfeitoReconciliarEncerramentoExigePessoa (I2 da Task4): o encerramento
// que libera a ação presa só entra pela decisão de uma pessoa; o bot que seria
// o executor duplicado não libera a própria ação.
func TestEfeitoReconciliarEncerramentoExigePessoa(t *testing.T) {
	l, _ := abrirTemp(t)
	dev := botPronto(t, l, botTeste("dev", ""))
	salvarAcao(t, l, acaoNossa("a", "dev"))
	exigir(t, l, CmdTentativaClaim, claimDe("t1", "a", dev, agoraTeste))
	exigir(t, l, CmdEfeitoPreparar, DadosEfeitoPreparar{Efeito: "efeito-1", Tentativa: "t1", Fence: 1, Autor: autorDe(dev),
		Agora: agoraTeste, Adapter: "falso", Tipo: TipoEfeitoInicio})
	vencido := agoraTeste.Add(6 * time.Minute)
	exigir(t, l, CmdTentativaExpirar, DadosExpirar{Tentativa: "t1", Agora: vencido})
	base := DadosEfeitoReconciliar{Efeito: "efeito-1", Agora: vencido, Resultado: EfeitoFalhou,
		Prova: provaTeste("r", vencido), Encerramento: provaTeste("cancelamento-sintetico", vencido)}
	tenta := func(id, autor, humano string) error {
		d := base
		d.Humano = humano
		_, err := l.Executar(ctxTeste, comando(id, autor, estadoDe(t, l).Revisao, CmdEfeitoReconciliar, d))
		return err
	}
	exigirErro(t, tenta("rec-bot", dev.Autoria, dev.Autoria), ErrInvalido) // o bot por si
	exigirErro(t, tenta("rec-id-bot", "gengar", dev.ID), ErrInvalido)      // humano que é ID de bot
	exigirErro(t, tenta("rec-sem", "gengar", ""), ErrInvalido)             // ninguém decidiu
	exigirErro(t, tenta("rec-outro", "gengar", "outra-pessoa"), ErrInvalido)
	if e := estadoDe(t, l); e.Acoes["a"].Estado != AcaoReconciliar || e.Tentativas["t1"].Estado != TentativaReconciliar {
		t.Fatalf("recusas liberaram a ação: %s / %s", e.Acoes["a"].Estado, e.Tentativas["t1"].Estado)
	}
	if err := tenta("rec-pessoa", "gengar", "gengar"); err != nil {
		t.Fatalf("pessoa recusada: %v", err)
	}
	if e := estadoDe(t, l); e.Acoes["a"].Estado != AcaoAberta || e.Tentativas["t1"].Estado != TentativaAbandonada {
		t.Fatalf("pessoa não liberou: %s / %s", e.Acoes["a"].Estado, e.Tentativas["t1"].Estado)
	}
}
