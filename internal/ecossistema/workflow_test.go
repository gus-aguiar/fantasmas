package ecossistema

import (
	"testing"
	"time"
)

// obsDe é uma observação sintética de sucesso de sistema sobre um critério.
func obsDe(id, criterio, head string, em time.Time) DadosEvidenciaRegistrar {
	return DadosEvidenciaRegistrar{ID: id, Entrega: "ent", Criterio: criterio, Resultado: ResultadoSucesso, Rank: RankSistema,
		Head: head, Referencia: "check-sintetico-" + id, Autor: "verificador-sintetico", Em: em, Agora: agoraTeste}
}

// TestWorkflowComProva percorre um ciclo inteiro pelos comandos reais: dois
// tickets agrupados, uma entrega com implementação, revisão independente, gate
// humano, marco de merge, espera externa e encerramento explícito.
func TestWorkflowComProva(t *testing.T) {
	l, _ := abrirTemp(t)
	dev := botPronto(t, l, botTeste("dev", ""))
	revisor := botPronto(t, l, botTeste("revisor", ""))
	antes := agoraTeste.Add(-time.Hour)
	exigir(t, l, CmdTicketImportar, ticketDe("101", antes))
	exigir(t, l, CmdTicketImportar, ticketDe("102", antes))
	t1, t2 := ChaveTicket("portal-sintetico", "portal-a", "101"), ChaveTicket("portal-sintetico", "portal-a", "102")
	e := estadoDe(t, l)
	c1, c2 := e.Tickets[t1].Caso, e.Tickets[t2].Caso

	// Agrupamento: proposta atestada + decisão explícita de uma pessoa.
	agrupar := DadosCasoAgrupar{Destino: c1, Origens: []string{c2}, Revisoes: map[string]int64{c1: 1, c2: 1},
		Proposta: Prova{Referencia: "analise-sintetica-1", Autor: "bot-atendimento", Em: antes},
		Humano:   pessoaTeste, Motivo: "mesma causa", Agora: agoraTeste}
	semProposta := agrupar
	semProposta.Proposta = Prova{}
	recusarComo(t, l, "agrupar sem proposta atestada", pessoaTeste, CmdCasoAgrupar, semProposta, ErrInvalido)
	semMotivo := agrupar
	semMotivo.Motivo = ""
	recusarComo(t, l, "agrupar sem decisão", pessoaTeste, CmdCasoAgrupar, semMotivo, ErrInvalido)
	recusarComo(t, l, "decisão relatada por agente", "gengar", CmdCasoAgrupar, agrupar, ErrInvalido)
	porBot := agrupar
	porBot.Humano = dev.Autoria
	recusarComo(t, l, "decisão de bot", dev.Autoria, CmdCasoAgrupar, porBot, ErrInvalido)
	velho := agrupar
	velho.Revisoes = map[string]int64{c1: 1, c2: 7}
	recusarComo(t, l, "agrupar com revisão antiga", pessoaTeste, CmdCasoAgrupar, velho, ErrRevisao)
	exigirComo(t, l, pessoaTeste, CmdCasoAgrupar, agrupar)
	e = estadoDe(t, l)
	if e.Tickets[t2].Caso != c1 || len(e.Casos[c1].Tickets) != 2 || e.Casos[c2].Estado != CasoAgrupado || e.Casos[c2].AgrupadoEm != c1 {
		t.Fatalf("agrupamento não trocou os vínculos juntos: %+v / %+v", e.Tickets[t2], e.Casos)
	}
	if _, ok := e.Tickets[t2]; !ok || len(e.Tickets) != 2 {
		t.Fatalf("ticket agrupado sumiu: %+v", e.Tickets)
	}

	// Entrega de negócio: meta, critérios e HEAD alvo.
	ent := Entrega{ID: "ent", Titulo: "correção sintética", Meta: "pedido volta a ser aceito", Casos: []string{c1}, Head: "h1",
		Criterios: []Criterio{
			{ID: "ci", Descricao: "verificação automática passa", Fato: "ci-verde", Escopo: EscopoHead},
			{ID: "disp", Descricao: "disponível para a empresa", Fato: "disponivel", Escopo: EscopoAmbiente, Ambiente: "homolog-sintetico"},
		}}
	emAgrupado := ent
	emAgrupado.Casos = []string{c2}
	recusar(t, l, "entrega em caso agrupado", CmdEntregaSalvar, emAgrupado, ErrInvalido)
	semCriterio := ent
	semCriterio.Criterios = nil
	recusar(t, l, "entrega sem critério", CmdEntregaSalvar, semCriterio, ErrInvalido)
	comAteste := ent
	comAteste.Criterios = []Criterio{{ID: "ci", Descricao: "d", Fato: "ci-verde", Escopo: EscopoHead,
		Atestado: &AtesteCriterio{Evidencia: "x", Por: "y", Em: antes}}}
	recusar(t, l, "entrega já nasce atestada", CmdEntregaSalvar, comAteste, ErrInvalido)
	exigir(t, l, CmdEntregaSalvar, ent)

	salvarAcao(t, l, Acao{ID: "impl", Resumo: "implementar", Ator: AtorNosso, Bot: "dev", Objetivo: "ent"})
	salvarAcao(t, l, Acao{ID: "rev", Resumo: "revisar", Ator: AtorNosso, Bot: "revisor", Objetivo: "ent",
		Revisa: &AlvoRevisao{Entrega: "impl", Head: "h1"}, Dependencias: []string{"impl"}})
	salvarAcao(t, l, Acao{ID: "gate", Resumo: "aprovar a entrada", Ator: AtorHumano, Gate: true, Objetivo: "ent", Dependencias: []string{"rev"}})
	salvarAcao(t, l, Acao{ID: "externa", Resumo: "órgão responde", Ator: AtorOrgao, Comunicador: "cx", Caso: c1})
	salvarAcao(t, l, Acao{ID: "depois", Resumo: "seguir após a resposta", Ator: AtorNosso, Bot: "dev", Dependencias: []string{"externa"}})
	recusar(t, l, "gate sem entrega", CmdAcaoSalvar, Acao{ID: "g2", Resumo: "g", Ator: AtorHumano, Gate: true}, ErrInvalido)
	recusar(t, l, "gate de bot", CmdAcaoSalvar, Acao{ID: "g2", Resumo: "g", Ator: AtorNosso, Bot: "dev", Gate: true, Objetivo: "ent"}, ErrInvalido)
	recusar(t, l, "ação em caso desconhecido", CmdAcaoSalvar, Acao{ID: "x", Resumo: "x", Ator: AtorHumano, Caso: "nao-existe"}, ErrInvalido)

	// O gate não some por edição: nem a dependência, nem o próprio gate.
	semDep := estadoDe(t, l).Acoes["gate"]
	semDep.Dependencias = nil
	recusar(t, l, "remover a dependência do gate", CmdAcaoSalvar, semDep, ErrInvalido)
	semGate := estadoDe(t, l).Acoes["gate"]
	semGate.Gate = false
	recusar(t, l, "desmarcar o gate", CmdAcaoSalvar, semGate, ErrInvalido)

	gate := DadosGateDecidir{Acao: "gate", Revisao: 1, Entrega: "ent", Head: "h1", Decisao: GateAprovado,
		Humano: pessoaTeste, Motivo: "revisado e conferido", Agora: agoraTeste}
	recusarComo(t, l, "gate com dependência pendente", pessoaTeste, CmdGateDecidir, gate, ErrInvalido)
	recusar(t, l, "gate não é atestado como ação comum", CmdAcaoAtestar, DadosAcaoAtestar{Acao: "gate", Revisao: 1, Agora: agoraTeste,
		Evidencia: Evidencia{Rank: RankAteste, Escopo: "gate", Referencia: "r", Autor: pessoaTeste, Em: agoraTeste}}, ErrInvalido)

	// Implementação e revisão independente, presas ao HEAD.
	exigir(t, l, CmdTentativaClaim, claimDe("ti", "impl", dev, agoraTeste))
	exigir(t, l, CmdTentativaConcluir, DadosConcluir{Tentativa: "ti", Fence: 1, Autor: autorDe(dev), Agora: agoraTeste,
		Evidencia: evidenciaDe("impl", "h1", agoraTeste)})
	parecer := DadosRevisaoRegistrar{Entrega: "ent", Revisao: 1, Acao: "rev", Parecer: ParecerAprovado, Agora: agoraTeste}
	recusar(t, l, "parecer antes de a revisão concluir", CmdRevisaoRegistrar, parecer, ErrInvalido)
	naoRevisao := parecer
	naoRevisao.Acao = "impl"
	recusar(t, l, "parecer de quem implementou", CmdRevisaoRegistrar, naoRevisao, ErrInvalido)
	exigir(t, l, CmdTentativaClaim, claimDe("tr", "rev", revisor, agoraTeste))
	exigir(t, l, CmdTentativaConcluir, DadosConcluir{Tentativa: "tr", Fence: 2, Autor: autorDe(revisor), Agora: agoraTeste,
		Evidencia: evidenciaDe("rev", "h1", agoraTeste)})
	recusarComo(t, l, "gate sem parecer registrado", pessoaTeste, CmdGateDecidir, gate, ErrInvalido)
	exigir(t, l, CmdRevisaoRegistrar, parecer)
	e = estadoDe(t, l)
	if p := e.Objetivos["ent"].Pareceres; len(p) != 1 || p[0].Head != "h1" || p[0].Revisor.Identidade != revisor.Autoria ||
		p[0].Autor.Identidade != dev.Autoria {
		t.Fatalf("parecer = %+v", p)
	}
	if ok, causa := RevisaoValida(e, "ent"); !ok {
		t.Fatalf("revisão no HEAD deveria valer: %s", causa)
	}

	// Critérios: relato, HEAD antigo e escopo errado não satisfazem.
	exigir(t, l, CmdEvidenciaRegistrar, func() DadosEvidenciaRegistrar {
		d := obsDe("relato", "ci", "h1", antes)
		d.Rank = RankRelato
		return d
	}())
	exigir(t, l, CmdEvidenciaRegistrar, obsDe("antiga", "ci", "h0", antes))
	foraDoEscopo := obsDe("outro-ambiente", "disp", "h1", antes)
	foraDoEscopo.Ambiente = "outro-ambiente"
	exigir(t, l, CmdEvidenciaRegistrar, foraDoEscopo)
	exigir(t, l, CmdEvidenciaRegistrar, obsDe("ok", "ci", "h1", antes))
	recusar(t, l, "evidência de critério desconhecido", CmdEvidenciaRegistrar, obsDe("x", "nao-existe", "h1", antes), ErrInvalido)
	recusar(t, l, "evidência repetida", CmdEvidenciaRegistrar, obsDe("ok", "ci", "h1", antes), ErrInvalido)
	semFonte := obsDe("sem-fonte", "ci", "h1", antes)
	semFonte.Referencia = ""
	recusar(t, l, "evidência sem referência", CmdEvidenciaRegistrar, semFonte, ErrInvalido)

	revEnt := func() int64 { return estadoDe(t, l).Objetivos["ent"].Revisao }
	atestar := func(criterio, evidencia string) DadosCriterioAtestar {
		return DadosCriterioAtestar{Entrega: "ent", Criterio: criterio, Evidencia: evidencia, Revisao: revEnt(), Agora: agoraTeste}
	}
	recusar(t, l, "relato do agente", CmdCriterioAtestar, atestar("ci", "relato"), ErrInvalido)
	recusar(t, l, "evidência de HEAD antigo", CmdCriterioAtestar, atestar("ci", "antiga"), ErrInvalido)
	recusar(t, l, "evidência de outro ambiente", CmdCriterioAtestar, atestar("disp", "outro-ambiente"), ErrInvalido)
	recusar(t, l, "evidência de outro critério", CmdCriterioAtestar, atestar("disp", "ok"), ErrInvalido)
	velhoCrit := atestar("ci", "ok")
	velhoCrit.Revisao = 99
	recusar(t, l, "ateste com revisão antiga", CmdCriterioAtestar, velhoCrit, ErrRevisao)
	exigir(t, l, CmdCriterioAtestar, atestar("ci", "ok"))
	if est, _ := EstadoCriterio(estadoDe(t, l), "ent", "ci"); est != CriterioAtendido {
		t.Fatalf("critério ci = %q, quer atendido", est)
	}

	// Falha posterior no mesmo fato e escopo derruba o sucesso antigo.
	falha := obsDe("falhou", "ci", "h1", antes.Add(10*time.Minute))
	falha.Resultado = ResultadoFalha
	exigir(t, l, CmdEvidenciaRegistrar, falha)
	if est, causa := EstadoCriterio(estadoDe(t, l), "ent", "ci"); est != CriterioInsuficiente || causa == "" {
		t.Fatalf("critério ci após falha = %q (%s), quer insuficiente", est, causa)
	}
	recusar(t, l, "sucesso antigo depois de falha mais nova", CmdCriterioAtestar, atestar("ci", "ok"), ErrInvalido)
	exigir(t, l, CmdEvidenciaRegistrar, obsDe("ok2", "ci", "h1", antes.Add(20*time.Minute)))
	exigir(t, l, CmdCriterioAtestar, atestar("ci", "ok2"))
	if est, _ := EstadoCriterio(estadoDe(t, l), "ent", "ci"); est != CriterioAtendido {
		t.Fatalf("critério ci com sucesso mais novo = %q", est)
	}

	// Gate humano: só pessoa, no HEAD revisado, e conclui a ação junto.
	deBot := gate
	deBot.Humano = dev.Autoria
	recusarComo(t, l, "gate decidido por bot", dev.Autoria, CmdGateDecidir, deBot, ErrInvalido)
	recusarComo(t, l, "gate relatado por agente", "gengar", CmdGateDecidir, gate, ErrInvalido)
	outroHead := gate
	outroHead.Head = "h0"
	recusarComo(t, l, "gate em HEAD que não é o da entrega", pessoaTeste, CmdGateDecidir, outroHead, ErrInvalido)
	revAntiga := gate
	revAntiga.Revisao = 9
	recusarComo(t, l, "gate com revisão antiga", pessoaTeste, CmdGateDecidir, revAntiga, ErrRevisao)
	exigirComo(t, l, pessoaTeste, CmdGateDecidir, gate)
	e = estadoDe(t, l)
	if g := e.Objetivos["ent"].Gates; e.Acoes["gate"].Estado != AcaoConcluida || len(g) != 1 || g[0].Humano != pessoaTeste || g[0].Head != "h1" {
		t.Fatalf("gate = %+v / ação %+v", g, e.Acoes["gate"])
	}

	// Merge observado é marco: não atende critério nem encerra caso.
	marco := DadosEntregaMarco{Entrega: "ent", Revisao: revEnt(), Marco: MarcoCodigoMesclado, Head: "h1", Rank: RankSistema,
		Referencia: "merge-sintetico-9", Autor: "verificador-sintetico", Em: agoraTeste, Agora: agoraTeste}
	relatado := marco
	relatado.Rank = RankRelato
	recusar(t, l, "marco por relato", CmdEntregaMarco, relatado, ErrInvalido)
	exigir(t, l, CmdEntregaMarco, marco)
	e = estadoDe(t, l)
	if m := e.Objetivos["ent"].Marcos; len(m) != 1 || m[0].Tipo != MarcoCodigoMesclado {
		t.Fatalf("marcos = %+v", m)
	}
	if est, _ := EstadoCriterio(e, "ent", "disp"); est != CriterioPendente || e.Casos[c1].Estado != CasoAberto {
		t.Fatalf("merge fechou critério ou caso: disp=%q caso=%q", est, e.Casos[c1].Estado)
	}
	encerrar := DadosCasoEncerrar{Caso: c1, Revisao: e.Casos[c1].Revisao, Humano: pessoaTeste, Motivo: "resolvido", Agora: agoraTeste}
	recusarComo(t, l, "encerrar com ação aberta", pessoaTeste, CmdCasoEncerrar, encerrar, ErrInvalido)

	// Espera externa legítima → observação com prova → dependente pronta.
	if id, esc := escolhida(t, e, "dev", ""); id != "" || motivoDe(esc, "depois") != MotivoDependenciaPendente {
		t.Fatalf("dependente da espera externa: escolhida %q, retidas %v", id, esc.Retidas)
	}
	ateste := DadosAcaoAtestar{Acao: "externa", Revisao: 1, Agora: agoraTeste,
		Evidencia: Evidencia{Rank: RankAteste, Escopo: "externa", Referencia: "oficio-sintetico-3", Autor: pessoaTeste, Em: agoraTeste}}
	relato := ateste
	relato.Evidencia.Rank = RankRelato
	recusar(t, l, "espera externa concluída por relato", CmdAcaoAtestar, relato, ErrInvalido)
	outroEscopo := ateste
	outroEscopo.Evidencia.Escopo = "depois"
	recusar(t, l, "ateste de outra ação", CmdAcaoAtestar, outroEscopo, ErrInvalido)
	recusar(t, l, "ação nossa não é atestada", CmdAcaoAtestar, DadosAcaoAtestar{Acao: "depois", Revisao: 1, Agora: agoraTeste,
		Evidencia: Evidencia{Rank: RankAteste, Escopo: "depois", Referencia: "r", Autor: pessoaTeste, Em: agoraTeste}}, ErrInvalido)
	recusar(t, l, "salvar comum não conclui", CmdAcaoSalvar, Acao{ID: "externa", Resumo: "órgão responde", Ator: AtorOrgao,
		Comunicador: "cx", Caso: c1, Estado: AcaoConcluida, Revisao: 1}, ErrInvalido)
	exigir(t, l, CmdAcaoAtestar, ateste)
	e = estadoDe(t, l)
	if e.Acoes["externa"].Estado != AcaoConcluida || e.Atestes["externa"].Referencia != "oficio-sintetico-3" || len(e.Tentativas) != 2 {
		t.Fatalf("ateste externo: %+v / %+v / %d tentativas", e.Acoes["externa"], e.Atestes, len(e.Tentativas))
	}
	if id, _ := escolhida(t, e, "dev", ""); id != "depois" {
		t.Fatalf("dependente após o ateste = %q, quer depois", id)
	}

	// Cancelada não satisfaz dependente.
	salvarAcao(t, l, Acao{ID: "ext2", Resumo: "cliente confirma", Ator: AtorCliente})
	salvarAcao(t, l, Acao{ID: "dep2", Resumo: "após o cliente", Ator: AtorNosso, Bot: "dev", Dependencias: []string{"ext2"}})
	salvarAcao(t, l, Acao{ID: "ext2", Resumo: "cliente confirma", Ator: AtorCliente, Estado: AcaoCancelada, Revisao: 1})
	if _, esc := escolhida(t, estadoDe(t, l), "dev", ""); motivoDe(esc, "dep2") != MotivoDependenciaCancelada {
		t.Fatalf("dependente de cancelada: %v", esc.Retidas)
	}

	// Condição: não é removida nem comprovada por salvar, nem por relato.
	salvarAcao(t, l, Acao{ID: "cond", Resumo: "só com o ambiente no ar", Ator: AtorNosso, Bot: "dev", Prioridade: 9,
		Condicao: &Condicao{Descricao: "ambiente no ar"}})
	recusar(t, l, "remover a condição", CmdAcaoSalvar, Acao{ID: "cond", Resumo: "só com o ambiente no ar", Ator: AtorNosso,
		Bot: "dev", Prioridade: 9, Revisao: 1}, ErrInvalido)
	recusar(t, l, "comprovar a condição por salvar", CmdAcaoSalvar, Acao{ID: "cond", Resumo: "só com o ambiente no ar", Ator: AtorNosso,
		Bot: "dev", Prioridade: 9, Revisao: 1, Condicao: &Condicao{Descricao: "ambiente no ar",
			Prova: &Prova{Referencia: "eu vi", Autor: "dev", Em: agoraTeste}}}, ErrInvalido)
	comprovar := DadosCondicaoComprovar{Acao: "cond", Revisao: 1, Rank: RankSistema, Referencia: "consulta-sintetica-4",
		Autor: "verificador-sintetico", Em: agoraTeste, Agora: agoraTeste}
	porRelato := comprovar
	porRelato.Rank = RankRelato
	recusar(t, l, "condição por relato", CmdCondicaoComprovar, porRelato, ErrInvalido)
	if id, _ := escolhida(t, estadoDe(t, l), "dev", ""); id == "cond" {
		t.Fatalf("condição sem prova liberou a ação")
	}
	exigir(t, l, CmdCondicaoComprovar, comprovar)
	if id, _ := escolhida(t, estadoDe(t, l), "dev", ""); id != "cond" {
		t.Fatalf("condição comprovada não liberou: %q", id)
	}

	// HEAD novo deixa revisão e prova antigas visivelmente insuficientes.
	novoHead := estadoDe(t, l).Objetivos["ent"]
	semCi := novoHead
	semCi.Criterios = novoHead.Criterios[1:]
	semCi.Pareceres, semCi.Gates, semCi.Marcos = nil, nil, nil
	recusar(t, l, "remover critério por salvar", CmdEntregaSalvar, semCi, ErrInvalido)
	novoHead.Head = "h2"
	novoHead.Pareceres, novoHead.Gates, novoHead.Marcos = nil, nil, nil
	for i := range novoHead.Criterios {
		novoHead.Criterios[i].Atestado = nil
	}
	exigir(t, l, CmdEntregaSalvar, novoHead)
	e = estadoDe(t, l)
	if ok, causa := RevisaoValida(e, "ent"); ok || causa == "" {
		t.Fatalf("revisão do HEAD antigo segue valendo no novo")
	}
	if est, _ := EstadoCriterio(e, "ent", "ci"); est != CriterioInsuficiente {
		t.Fatalf("critério ci no HEAD novo = %q, quer insuficiente", est)
	}
	if o := e.Objetivos["ent"]; len(o.Pareceres) != 1 || len(o.Gates) != 1 || len(o.Marcos) != 1 || o.Criterios[0].Atestado == nil {
		t.Fatalf("histórico da entrega se perdeu na edição: %+v", o)
	}

	// Encerramento: só explícito, por pessoa, sem ação aberta.
	for _, id := range []string{"depois", "dep2", "cond"} {
		a := estadoDe(t, l).Acoes[id]
		a.Estado = AcaoCancelada
		salvarAcao(t, l, a)
	}
	encerrar.Revisao = estadoDe(t, l).Casos[c1].Revisao
	recusarComo(t, l, "encerrar por agente", "gengar", CmdCasoEncerrar, encerrar, ErrInvalido)
	exigirComo(t, l, pessoaTeste, CmdCasoEncerrar, encerrar)
	e = estadoDe(t, l)
	if c := e.Casos[c1]; c.Estado != CasoEncerrado || c.Encerramento == nil || c.Encerramento.Humano != pessoaTeste || len(c.Tickets) != 2 {
		t.Fatalf("caso encerrado = %+v", c)
	}
	recusarComo(t, l, "encerrar duas vezes", pessoaTeste, CmdCasoEncerrar, encerrar, ErrRevisao)
}
