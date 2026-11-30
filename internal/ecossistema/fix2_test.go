package ecossistema

import "testing"

// N1: reabilitar um bot válido sem ferramentas continua possível pelo caminho
// protegido, sem transformar uma ferramenta não autorizada em cenário verde.
func TestQualidadeReabilitarSemFerramentas(t *testing.T) {
	l, _ := abrirTemp(t)
	cru := botTeste("sem-tools", "m1")
	cru.PerfilDeclarado.Ferramentas = nil
	bot := botPronto(t, l, cru)
	desligado := estadoDe(t, l).Bots[bot.ID]
	desligado.Habilitado = false
	salvarBot(t, l, desligado)
	novo := ConfigDe(estadoDe(t, l).Bots[bot.ID])
	novo.Habilitado = true

	proposta := DadosPerfilPropor{ID: "reativar", Bot: bot.ID, Novo: novo, Causa: "retomar trabalho sem tools", Rollback: "desabilitar",
		Cenarios: []Cenario{
			{ID: "admitir", Tipo: "acao", Missao: "m1", Permitido: true},
			{ID: "nao-escrever", Ferramenta: "escrever", Missao: "m1", Permitido: false},
			{ID: "fora-escopo", Tipo: "acao", Missao: "m2", Permitido: false},
		}, Agora: agoraTeste}
	ambigua := proposta
	ambigua.ID = "ambigua"
	ambigua.Cenarios = []Cenario{{ID: "acao-com-tool", Tipo: "acao", Ferramenta: "escrever", Missao: "m1", Permitido: true}}
	recusar(t, l, "tipo ação não oculta ferramenta", CmdPerfilPropor, ambigua, ErrInvalido)
	irrelevante := proposta
	irrelevante.ID = "irrelevante"
	irrelevante.Cenarios = []Cenario{{ID: "nao-escrever", Ferramenta: "escrever", Missao: "m1", Permitido: false}}
	recusar(t, l, "ferramenta recusada não observa reabilitação", CmdPerfilPropor, irrelevante, ErrInvalido)
	exigir(t, l, CmdPerfilPropor, proposta)
	exigir(t, l, CmdAvaliacaoRegistrar, DadosAvaliacaoRegistrar{ID: "av-reativar", Proposta: proposta.ID, Agora: agoraTeste})
	av := estadoDe(t, l).Avaliacoes["av-reativar"]
	if av.Veredito != AvaliacaoConforme || !av.Resultados[0].Discrimina || av.Resultados[0].Antes.Permitido || !av.Resultados[0].Depois.Permitido {
		t.Fatalf("avaliação de reabilitação sem requisitos = %+v", av)
	}
	if av.Resultados[1].Discrimina || av.Resultados[1].Depois.Permitido || av.Resultados[2].Depois.Permitido {
		t.Fatalf("cenários de ferramenta/escopo foram liberados: %+v", av.Resultados)
	}
	exigirComo(t, l, pessoaTeste, CmdPerfilAprovar, DadosPerfilAprovar{Proposta: proposta.ID, Revisao: 1, Decisao: GateAprovado,
		Humano: pessoaTeste, Motivo: "admissão conferida", Agora: agoraTeste})
	conferir(t, l, bot.ID, agoraTeste)
	salvarAcao(t, l, Acao{ID: "sem-requisito", Resumo: "análise", Missao: "m1", Ator: AtorNosso, Bot: bot.ID})
	salvarAcao(t, l, Acao{ID: "com-requisito", Resumo: "escrever", Missao: "m1", Ator: AtorNosso, Bot: bot.ID, Ferramentas: []string{"escrever"}})
	recusar(t, l, "ferramenta não autorizada continua recusada", CmdTentativaClaim, claimDe("tool-negada", "com-requisito", bot, agoraTeste), ErrAdmissao)
	exigir(t, l, CmdTentativaClaim, claimDe("sem-tool", "sem-requisito", bot, agoraTeste))
	if a := estadoDe(t, l).Acoes["sem-requisito"]; a.Estado != AcaoReivindicada {
		t.Fatalf("ação sem requisitos não foi admitida: %+v", a)
	}
}
