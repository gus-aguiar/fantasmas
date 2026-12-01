package ecossistema

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

// entregaRevisada monta a entrega "ent" no HEAD h1 com a implementação e a
// revisão independente concluídas, ainda sem parecer registrado.
func entregaRevisada(t *testing.T) (*Loja, Bot, Bot) {
	t.Helper()
	l, _ := abrirTemp(t)
	dev := botPronto(t, l, botTeste("dev", ""))
	revisor := botPronto(t, l, botTeste("revisor", ""))
	exigir(t, l, CmdEntregaSalvar, Entrega{ID: "ent", Titulo: "correção sintética", Meta: "pedido aceito", Head: "h1", Implementacao: "impl",
		Criterios: []Criterio{{ID: "ci", Descricao: "verificação passa", Fato: "ci-verde", Escopo: EscopoHead}}})
	salvarAcao(t, l, Acao{ID: "impl", Resumo: "implementar", Ator: AtorNosso, Bot: "dev", Objetivo: "ent"})
	salvarAcao(t, l, Acao{ID: "rev", Resumo: "revisar", Ator: AtorNosso, Bot: "revisor", Objetivo: "ent",
		Revisa: &AlvoRevisao{Entrega: "impl", Head: "h1"}, Dependencias: []string{"impl"}})
	for _, p := range []struct {
		tentativa, acao string
		bot             Bot
	}{{"ti", "impl", dev}, {"tr", "rev", revisor}} {
		exigir(t, l, CmdTentativaClaim, claimDe(p.tentativa, p.acao, p.bot, agoraTeste))
		exigir(t, l, CmdTentativaConcluir, DadosConcluir{Tentativa: p.tentativa, Fence: estadoDe(t, l).Tentativas[p.tentativa].Fence,
			Autor: autorDe(p.bot), Agora: agoraTeste, Evidencia: evidenciaDe(p.acao, "h1", agoraTeste)})
	}
	return l, dev, revisor
}

// cancelar cancela uma ação aberta pela edição comum.
func cancelar(t *testing.T, l *Loja, id string) {
	t.Helper()
	a := estadoDe(t, l).Acoes[id]
	a.Estado = AcaoCancelada
	salvarAcao(t, l, a)
}

// I1: o parecer é de quem revisou, não de quem comanda em nome dele.
func TestWorkflowParecerEDoRevisor(t *testing.T) {
	l, dev, revisor := entregaRevisada(t)
	parecer := DadosRevisaoRegistrar{Entrega: "ent", Revisao: 1, Acao: "rev", Parecer: ParecerAprovado, Agora: agoraTeste}
	recusarComo(t, l, "quem implementou aprova em nome do revisor", dev.Autoria, CmdRevisaoRegistrar, parecer, ErrInvalido)
	recusarComo(t, l, "coordenador relata o parecer", "gengar", CmdRevisaoRegistrar, parecer, ErrInvalido)
	recusarComo(t, l, "ID do bot não é a identidade do revisor", revisor.ID, CmdRevisaoRegistrar, parecer, ErrInvalido)
	if p := estadoDe(t, l).Objetivos["ent"].Pareceres; len(p) != 0 {
		t.Fatalf("recusa ocupou o parecer: %+v", p)
	}
	parecer.Parecer = ParecerReprovado
	exigirComo(t, l, revisor.Autoria, CmdRevisaoRegistrar, parecer)
	e := estadoDe(t, l)
	if p := e.Objetivos["ent"].Pareceres; len(p) != 1 || p[0].Parecer != ParecerReprovado || p[0].Revisor.Identidade != revisor.Autoria {
		t.Fatalf("parecer do revisor = %+v", p)
	}
	if ok, _ := RevisaoValida(e, "ent"); ok {
		t.Fatalf("parecer reprovado do revisor deixou a revisão válida")
	}
}

// I2: caso agrupado ou encerrado não recebe trabalho, e o agrupamento leva
// junto as ações e as entregas que já apontavam para a origem.
func TestWorkflowCasoFechadoNaoRecebeTrabalho(t *testing.T) {
	l, _ := abrirTemp(t)
	antes := agoraTeste.Add(-time.Hour)
	exigir(t, l, CmdTicketImportar, ticketDe("101", antes))
	exigir(t, l, CmdTicketImportar, ticketDe("102", antes))
	c1 := "caso:" + ChaveTicket("portal-sintetico", "portal-a", "101")
	c2 := "caso:" + ChaveTicket("portal-sintetico", "portal-a", "102")
	salvarAcao(t, l, Acao{ID: "na-origem", Resumo: "analisar", Ator: AtorHumano, Caso: c2})
	exigir(t, l, CmdEntregaSalvar, Entrega{ID: "ent", Titulo: "t", Meta: "m", Head: "h1", Casos: []string{c2},
		Criterios: []Criterio{{ID: "ci", Descricao: "d", Fato: "f", Escopo: EscopoHead}}})
	salvarAcao(t, l, Acao{ID: "da-entrega", Resumo: "conferir", Ator: AtorHumano, Objetivo: "ent"})
	salvarAcao(t, l, Acao{ID: "solta", Resumo: "solta", Ator: AtorHumano})

	exigirComo(t, l, pessoaTeste, CmdCasoAgrupar, DadosCasoAgrupar{Destino: c1, Origens: []string{c2}, Revisoes: map[string]int64{c1: 1, c2: 1},
		Proposta: Prova{Referencia: "analise-sintetica", Autor: "bot-atendimento", Em: antes}, Humano: pessoaTeste, Motivo: "mesma causa", Agora: agoraTeste})
	e := estadoDe(t, l)
	if e.Acoes["na-origem"].Caso != c1 || !reflect.DeepEqual(e.Objetivos["ent"].Casos, []string{c1}) {
		t.Fatalf("agrupamento não levou ação e entrega: ação em %q, entrega em %v", e.Acoes["na-origem"].Caso, e.Objetivos["ent"].Casos)
	}

	recusar(t, l, "ação nova em caso agrupado", CmdAcaoSalvar, Acao{ID: "x", Resumo: "x", Ator: AtorHumano, Caso: c2}, ErrInvalido)
	troca := e.Acoes["solta"]
	troca.Caso = c2
	recusar(t, l, "troca de caso para agrupado", CmdAcaoSalvar, troca, ErrInvalido)

	encerrar := func() DadosCasoEncerrar {
		return DadosCasoEncerrar{Caso: c1, Revisao: estadoDe(t, l).Casos[c1].Revisao, Humano: pessoaTeste, Motivo: "resolvido", Agora: agoraTeste}
	}
	recusarComo(t, l, "encerrar com a ação migrada viva", pessoaTeste, CmdCasoEncerrar, encerrar(), ErrInvalido)
	cancelar(t, l, "na-origem")
	recusarComo(t, l, "encerrar com ação viva da entrega migrada", pessoaTeste, CmdCasoEncerrar, encerrar(), ErrInvalido)
	cancelar(t, l, "da-entrega")
	exigirComo(t, l, pessoaTeste, CmdCasoEncerrar, encerrar())
	recusar(t, l, "ação nova em caso encerrado", CmdAcaoSalvar, Acao{ID: "y", Resumo: "y", Ator: AtorHumano, Caso: c1}, ErrInvalido)
	troca.Caso = c1
	recusar(t, l, "troca de caso para encerrado", CmdAcaoSalvar, troca, ErrInvalido)
}

// I3: gate aprovado trava o HEAD da entrega; antes do gate o HEAD muda e
// deixa a prova antiga insuficiente.
func TestWorkflowHeadTravadoDepoisDoGate(t *testing.T) {
	outroHead := func(t *testing.T, l *Loja) Entrega {
		o := estadoDe(t, l).Objetivos["ent"]
		o.Head = "h2"
		o.Pareceres, o.Gates, o.Marcos = nil, nil, nil
		o.Criterios = append([]Criterio{}, o.Criterios...)
		for i := range o.Criterios {
			o.Criterios[i].Atestado = nil
		}
		return o
	}

	t.Run("sem gate, HEAD novo deixa revisão e critério insuficientes", func(t *testing.T) {
		l, _, revisor := entregaRevisada(t)
		exigirComo(t, l, revisor.Autoria, CmdRevisaoRegistrar, DadosRevisaoRegistrar{Entrega: "ent", Revisao: 1, Acao: "rev", Parecer: ParecerAprovado, Agora: agoraTeste})
		exigir(t, l, CmdEvidenciaRegistrar, obsDe("ok", "ci", "h1", agoraTeste))
		exigir(t, l, CmdCriterioAtestar, DadosCriterioAtestar{Entrega: "ent", Criterio: "ci", Evidencia: "ok", Revisao: 2, Agora: agoraTeste})
		exigir(t, l, CmdEntregaSalvar, outroHead(t, l))
		e := estadoDe(t, l)
		if ok, causa := RevisaoValida(e, "ent"); ok || causa == "" {
			t.Fatalf("revisão do HEAD antigo segue valendo no novo")
		}
		if est, _ := EstadoCriterio(e, "ent", "ci"); est != CriterioInsuficiente {
			t.Fatalf("critério no HEAD novo = %q, quer insuficiente", est)
		}
		if o := e.Objetivos["ent"]; len(o.Pareceres) != 1 || o.Criterios[0].Atestado == nil {
			t.Fatalf("histórico se perdeu na troca de HEAD: %+v", o)
		}
	})

	t.Run("com gate aprovado, o HEAD não troca", func(t *testing.T) {
		l, _, revisor := entregaRevisada(t)
		exigirComo(t, l, revisor.Autoria, CmdRevisaoRegistrar, DadosRevisaoRegistrar{Entrega: "ent", Revisao: 1, Acao: "rev", Parecer: ParecerAprovado, Agora: agoraTeste})
		salvarAcao(t, l, Acao{ID: "gate", Resumo: "aprovar", Ator: AtorHumano, Gate: true, Objetivo: "ent", Dependencias: []string{"rev"}})
		salvarAcao(t, l, Acao{ID: "publicar", Resumo: "publicar", Ator: AtorNosso, Bot: "dev", Dependencias: []string{"gate"}})
		exigirComo(t, l, pessoaTeste, CmdGateDecidir, DadosGateDecidir{Acao: "gate", Revisao: 1, Entrega: "ent", Head: "h1", Decisao: GateAprovado,
			Humano: pessoaTeste, Motivo: "conferido", Agora: agoraTeste})
		if id, _ := escolhida(t, estadoDe(t, l), "dev", ""); id != "publicar" {
			t.Fatalf("dependente do gate aprovado = %q, quer publicar", id)
		}
		fotoAntes, _ := json.Marshal(estadoDe(t, l))
		_, err := tentar(t, l, CmdEntregaSalvar, outroHead(t, l))
		exigirErro(t, err, ErrInvalido)
		if err == nil || !strings.Contains(err.Error(), "nova entrega") {
			t.Errorf("erro não aponta o caminho (nova entrega e novo gate): %v", err)
		}
		if fotoDepois, _ := json.Marshal(estadoDe(t, l)); string(fotoDepois) != string(fotoAntes) {
			t.Fatalf("troca de HEAD recusada mudou o estado")
		}
		// Edição que mantém o HEAD continua passando.
		mesma := outroHead(t, l)
		mesma.Head, mesma.Meta = "h1", "pedido aceito e conferido"
		exigir(t, l, CmdEntregaSalvar, mesma)
	})
}

// I5: ateste (rank 3) não é assinado nem comandado por bot conhecido; sistema
// e artefato continuam valendo como referência auditável.
func TestWorkflowAtesteNaoEDeBot(t *testing.T) {
	l, dev, _ := entregaRevisada(t)
	salvarAcao(t, l, Acao{ID: "cond", Resumo: "com condição", Ator: AtorNosso, Bot: "dev", Condicao: &Condicao{Descricao: "ambiente no ar"}})
	salvarAcao(t, l, Acao{ID: "ext", Resumo: "órgão responde", Ator: AtorOrgao})
	salvarAcao(t, l, Acao{ID: "hum", Resumo: "pessoa confere", Ator: AtorHumano})

	comprovar := func(autor string) DadosCondicaoComprovar {
		return DadosCondicaoComprovar{Acao: "cond", Revisao: 1, Rank: RankAteste, Referencia: "ateste-sintetico", Autor: autor, Em: agoraTeste, Agora: agoraTeste}
	}
	recusar(t, l, "condição atestada pela identidade do bot", CmdCondicaoComprovar, comprovar(dev.Autoria), ErrInvalido)
	recusar(t, l, "condição atestada pelo ID do bot", CmdCondicaoComprovar, comprovar(dev.ID), ErrInvalido)
	recusarComo(t, l, "bot comanda ateste em nome de pessoa", dev.Autoria, CmdCondicaoComprovar, comprovar(pessoaTeste), ErrInvalido)
	exigir(t, l, CmdCondicaoComprovar, comprovar(pessoaTeste))

	atestar := func(acao, autor string) DadosAcaoAtestar {
		return DadosAcaoAtestar{Acao: acao, Revisao: 1, Agora: agoraTeste,
			Evidencia: Evidencia{Rank: RankAteste, Escopo: acao, Referencia: "resposta-sintetica", Autor: autor, Em: agoraTeste}}
	}
	recusar(t, l, "ação externa atestada por bot", CmdAcaoAtestar, atestar("ext", dev.Autoria), ErrInvalido)
	recusarComo(t, l, "bot comanda ateste externo em nome de pessoa", dev.Autoria, CmdAcaoAtestar, atestar("ext", pessoaTeste), ErrInvalido)
	exigir(t, l, CmdAcaoAtestar, atestar("ext", pessoaTeste))

	obs := obsDe("ateste-bot", "ci", "h1", agoraTeste)
	obs.Rank, obs.Autor = RankAteste, dev.Autoria
	recusar(t, l, "critério com ateste assinado por bot", CmdEvidenciaRegistrar, obs, ErrInvalido)
	obs.Rank = RankArtefato // artefato produzido pelo bot é referência conferível
	exigir(t, l, CmdEvidenciaRegistrar, obs)
	exigir(t, l, CmdCriterioAtestar, DadosCriterioAtestar{Entrega: "ent", Criterio: "ci", Evidencia: "ateste-bot", Revisao: 1, Agora: agoraTeste})

	// Ação humana que não é gate: só a própria pessoa atesta.
	recusarComo(t, l, "agente relata a conclusão da pessoa", "gengar", CmdAcaoAtestar, atestar("hum", pessoaTeste), ErrInvalido)
	recusarComo(t, l, "bot atesta ação humana", dev.Autoria, CmdAcaoAtestar, atestar("hum", dev.Autoria), ErrInvalido)
	exigirComo(t, l, pessoaTeste, CmdAcaoAtestar, atestar("hum", pessoaTeste))
	if a := estadoDe(t, l).Acoes["hum"]; a.Estado != AcaoConcluida {
		t.Fatalf("ação humana atestada pela pessoa = %+v", a)
	}
}

// I4: a política avaliada é a que admite o claim, e o veredito só é conforme
// quando a bancada observa a mudança.
func TestQualidadeAvaliacaoMedeAPolitica(t *testing.T) {
	l, _ := abrirTemp(t)
	cru := botTeste("dev", "")
	cru.PerfilDeclarado = Perfil{Versao: 1, Modelo: "modelo-sintetico", Instrucoes: "faça x", Ferramentas: []string{"ler"}}
	dev := botPronto(t, l, cru)
	salvarAcao(t, l, Acao{ID: "a", Resumo: "registrar o parecer", Ator: AtorNosso, Bot: "dev", Ferramentas: []string{"escrever"}})
	recusar(t, l, "claim de ação que requer ferramenta fora do perfil", CmdTentativaClaim, claimDe("t1", "a", dev, agoraTeste), ErrAdmissao)
	if id, _ := escolhida(t, estadoDe(t, l), "dev", ""); id != "" {
		t.Fatalf("fila liberou ferramenta fora do perfil: %s", id)
	}
	if it, _ := Projetar(estadoDe(t, l), agoraTeste).Item("acao:a"); it.Secao != SecaoTriagem || it.Causa == "" {
		t.Fatalf("ação não permitida não aparece em triagem com causa: %+v", it)
	}
	semRequisito := estadoDe(t, l).Acoes["a"]
	semRequisito.Ferramentas = nil
	recusar(t, l, "retirar a ferramenta requerida por salvar", CmdAcaoSalvar, semRequisito, ErrInvalido)

	// Mudança de ferramentas exige cenário que distinga antes e depois.
	novo := ConfigDe(dev)
	novo.Perfil.Ferramentas = []string{"ler", "escrever"}
	propor := func(id string, c ConfigBot, cenarios ...Cenario) DadosPerfilPropor {
		return DadosPerfilPropor{ID: id, Bot: "dev", Novo: c, Causa: "causa sintética", Rollback: "voltar", Cenarios: cenarios, Agora: agoraTeste}
	}
	recusar(t, l, "ferramentas mudam e nenhum cenário distingue", CmdPerfilPropor,
		propor("p-fraca", novo, Cenario{ID: "nada", Ferramenta: "ferramenta-inexistente", Permitido: false}), ErrInvalido)
	exigir(t, l, CmdPerfilPropor, propor("p1", novo, Cenario{ID: "escreve", Ferramenta: "escrever", Permitido: true}))
	exigir(t, l, CmdAvaliacaoRegistrar, DadosAvaliacaoRegistrar{ID: "av1", Proposta: "p1", Agora: agoraTeste})
	if av := estadoDe(t, l).Avaliacoes["av1"]; av.Veredito != AvaliacaoConforme || !av.Resultados[0].Discrimina || len(av.NaoObservado) != 0 {
		t.Fatalf("avaliação de mudança de ferramentas = %+v", av)
	}
	aprovar := func(p string, reconhece bool) DadosPerfilAprovar {
		return DadosPerfilAprovar{Proposta: p, Revisao: 1, Decisao: GateAprovado, Humano: pessoaTeste, Motivo: "ok", ReconheceLimite: reconhece, Agora: agoraTeste}
	}
	exigirComo(t, l, pessoaTeste, CmdPerfilAprovar, aprovar("p1", false))
	conferir(t, l, "dev", agoraTeste)
	// O cenário previu "escrever permitido depois": o motor agora admite.
	exigir(t, l, CmdTentativaClaim, claimDe("t1", "a", dev, agoraTeste))

	// Mudança só de instruções: a bancada não observa, e nunca dá conforme.
	inst := ConfigDe(estadoDe(t, l).Bots["dev"])
	inst.Perfil.Instrucoes = "faça y"
	exigir(t, l, CmdPerfilPropor, propor("p2", inst, Cenario{ID: "ler-segue", Ferramenta: "ler", Permitido: true}))
	exigir(t, l, CmdAvaliacaoRegistrar, DadosAvaliacaoRegistrar{ID: "av2", Proposta: "p2", Agora: agoraTeste})
	av := estadoDe(t, l).Avaliacoes["av2"]
	if av.Veredito != AvaliacaoNaoAvaliada || av.Resultados[0].Discrimina || !reflect.DeepEqual(av.NaoObservado, []string{"instrucoes"}) {
		t.Fatalf("avaliação de mudança só de instruções = %+v", av)
	}
	it, ok := Projetar(estadoDe(t, l), agoraTeste).Item(TipoProposta + ":p2")
	if !ok || it.Secao != SecaoAtencao || !strings.Contains(it.ProximoPasso, "limite") || strings.Contains(it.ProximoPasso+it.Causa, "conforme") {
		t.Fatalf("proposta não avaliada na projeção = %+v (%v)", it, ok)
	}
	verde := false
	for _, d := range it.Detalhes {
		verde = verde || d.Estado == AvaliacaoConforme
	}
	if verde {
		t.Fatalf("projeção mostra conforme para mudança não observada: %+v", it.Detalhes)
	}
	recusarComo(t, l, "aprovar sem reconhecer o limite", pessoaTeste, CmdPerfilAprovar, aprovar("p2", false), ErrInvalido)
	exigirComo(t, l, pessoaTeste, CmdPerfilAprovar, aprovar("p2", true))
	if p := estadoDe(t, l).Propostas["p2"]; p.Estado != PropostaAprovada || !p.LimiteReconhecido {
		t.Fatalf("aprovação com limite reconhecido = %+v", p)
	}

	// Mudança mista: a parte observável passa, o resto exige o reconhecimento.
	mista := ConfigDe(estadoDe(t, l).Bots["dev"])
	mista.Perfil.Ferramentas, mista.Perfil.Modelo = []string{"ler"}, "outro-modelo-sintetico"
	exigir(t, l, CmdPerfilPropor, propor("p3", mista, Cenario{ID: "nao-escreve", Ferramenta: "escrever", Permitido: false}))
	exigir(t, l, CmdAvaliacaoRegistrar, DadosAvaliacaoRegistrar{ID: "av3", Proposta: "p3", Agora: agoraTeste})
	if av := estadoDe(t, l).Avaliacoes["av3"]; av.Veredito != AvaliacaoParcial || !reflect.DeepEqual(av.NaoObservado, []string{"modelo"}) {
		t.Fatalf("avaliação de mudança mista = %+v", av)
	}
	recusarComo(t, l, "aprovar mudança mista sem reconhecer o limite", pessoaTeste, CmdPerfilAprovar, aprovar("p3", false), ErrInvalido)
}
