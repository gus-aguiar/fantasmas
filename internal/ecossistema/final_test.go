package ecossistema

import (
	"testing"
	"time"
)

// I3 da revisão final: entrega que só atende caso encerrado não recebe ação
// nova, por criação nem por troca de objetivo. Entrega sem caso segue livre.
func TestAcaoViaObjetivoNaoEntraEmCasoEncerrado(t *testing.T) {
	l, _ := abrirTemp(t)
	antes := agoraTeste.Add(-time.Hour)
	exigir(t, l, CmdTicketImportar, ticketDe("101", antes))
	c1 := "caso:" + ChaveTicket("portal-sintetico", "portal-a", "101")
	criterios := []Criterio{{ID: "ci", Descricao: "d", Fato: "f", Escopo: EscopoHead}}
	exigir(t, l, CmdEntregaSalvar, Entrega{ID: "ent", Titulo: "t", Meta: "m", Head: "h1", Casos: []string{c1}, Criterios: criterios})
	exigir(t, l, CmdEntregaSalvar, Entrega{ID: "livre", Titulo: "t", Meta: "m", Head: "h1", Criterios: criterios})
	salvarAcao(t, l, Acao{ID: "solta", Resumo: "solta", Ator: AtorHumano})

	exigirComo(t, l, pessoaTeste, CmdCasoEncerrar, DadosCasoEncerrar{Caso: c1, Revisao: estadoDe(t, l).Casos[c1].Revisao,
		Humano: pessoaTeste, Motivo: "resolvido", Agora: agoraTeste})

	recusar(t, l, "ação nova na entrega do caso encerrado", CmdAcaoSalvar,
		Acao{ID: "x", Resumo: "x", Ator: AtorHumano, Objetivo: "ent"}, ErrInvalido)
	troca := estadoDe(t, l).Acoes["solta"]
	troca.Objetivo = "ent"
	recusar(t, l, "troca de objetivo para a entrega do caso encerrado", CmdAcaoSalvar, troca, ErrInvalido)
	salvarAcao(t, l, Acao{ID: "y", Resumo: "y", Ator: AtorHumano, Objetivo: "livre"})
}

// N-m1: o encerramento que libera novo spawn não pode ser anterior à intenção
// nem datado depois do relógio do comando.
func TestEfeitoEncerramentoComData(t *testing.T) {
	l, _ := abrirTemp(t)
	dev := botPronto(t, l, botTeste("dev", ""))
	salvarAcao(t, l, acaoNossa("a", "dev"))
	exigir(t, l, CmdTentativaClaim, claimDe("t1", "a", dev, agoraTeste))
	exigir(t, l, CmdEfeitoPreparar, DadosEfeitoPreparar{Efeito: "efeito-1", Tentativa: "t1", Fence: 1, Autor: autorDe(dev),
		Agora: agoraTeste, Adapter: "falso", Tipo: TipoEfeitoInicio})
	vencido := agoraTeste.Add(6 * time.Minute)
	exigir(t, l, CmdTentativaExpirar, DadosExpirar{Tentativa: "t1", Agora: vencido})
	com := func(id string, em time.Time) error {
		_, err := l.Executar(ctxTeste, comando(id, "gengar", estadoDe(t, l).Revisao, CmdEfeitoReconciliar, DadosEfeitoReconciliar{
			Efeito: "efeito-1", Agora: vencido, Resultado: EfeitoFalhou, Humano: "gengar",
			Prova: provaTeste("r", vencido), Encerramento: provaTeste("cancelamento-sintetico", em)}))
		return err
	}
	exigirErro(t, com("antes-da-intencao", agoraTeste.Add(-time.Minute)), ErrInvalido)
	exigirErro(t, com("no-futuro", vencido.Add(time.Hour)), ErrInvalido)
	if e := estadoDe(t, l); e.Acoes["a"].Estado != AcaoReconciliar {
		t.Fatalf("encerramento com data impossível liberou a ação: %s", e.Acoes["a"].Estado)
	}
	if err := com("valido", vencido); err != nil {
		t.Fatalf("encerramento com data coerente recusado: %v", err)
	}
	if e := estadoDe(t, l); e.Acoes["a"].Estado != AcaoAberta {
		t.Fatalf("encerramento coerente não liberou a ação: %s", e.Acoes["a"].Estado)
	}
}

// N-m2: se a gravação do resultado falha, o despacho não diz "confirmado": o
// efeito segue preparado no estado durável e a saída diz o mesmo.
func TestDespacharNaoDizConfirmadoSeAGravacaoFalhou(t *testing.T) {
	l, caminho := abrirTemp(t)
	dev := botPronto(t, l, botTeste("dev", ""))
	salvarAcao(t, l, acaoNossa("a", "dev"))
	exigir(t, l, CmdTentativaClaim, claimDe("t1", "a", dev, agoraTeste))
	ad := &adapterFalso{caps: capsProntas(), iniciar: confirmaInicio}
	ad.aoIniciar = func(PedidoExecucao) {
		_, err := bruto(t, caminho).Exec(`CREATE TRIGGER falha_confirmar BEFORE INSERT ON eventos
			WHEN NEW.tipo = 'efeito.confirmar' BEGIN SELECT RAISE(ABORT, 'falha injetada'); END`)
		if err != nil {
			t.Errorf("criar gatilho: %v", err)
		}
	}
	res, err := Despachar(ctxTeste, l, ad, pedidoDe("d1", "t1", "efeito-1", 1, dev, agoraTeste))
	if err == nil {
		t.Fatalf("a gravação falhou e o despacho não devolveu erro: %+v", res)
	}
	if res.Estado != EfeitoPreparado || !res.Iniciou {
		t.Errorf("saída = %+v; quer estado preparado e iniciou", res)
	}
	if ef := estadoDe(t, l).Efeitos["efeito-1"]; ef.Estado != EfeitoPreparado {
		t.Errorf("estado durável = %s, quer preparado", ef.Estado)
	}
}

// M2 (Task3): prova de ambiente sem HEAD não sobrevive à troca de HEAD, e falha
// sem HEAD derruba prova de critério de escopo HEAD.
func TestCriterioEscopoSemHead(t *testing.T) {
	novaEntrega := func(t *testing.T) *Loja {
		l, _ := abrirTemp(t)
		exigir(t, l, CmdEntregaSalvar, Entrega{ID: "ent", Titulo: "t", Meta: "m", Head: "h1", Criterios: []Criterio{
			{ID: "ci", Descricao: "verificação passa", Fato: "ci-verde", Escopo: EscopoHead},
			{ID: "disp", Descricao: "disponível", Fato: "disponivel", Escopo: EscopoAmbiente, Ambiente: "homolog-sintetico"},
		}})
		return l
	}
	atestar := func(t *testing.T, l *Loja, criterio, evidencia string) {
		t.Helper()
		exigir(t, l, CmdCriterioAtestar, DadosCriterioAtestar{Entrega: "ent", Criterio: criterio, Evidencia: evidencia,
			Revisao: estadoDe(t, l).Objetivos["ent"].Revisao, Agora: agoraTeste})
	}
	antes := agoraTeste.Add(-time.Hour)

	t.Run("prova de ambiente sem HEAD não vale no HEAD novo", func(t *testing.T) {
		l := novaEntrega(t)
		d := obsDe("amb", "disp", "", antes)
		d.Ambiente = "homolog-sintetico"
		exigir(t, l, CmdEvidenciaRegistrar, d)
		atestar(t, l, "disp", "amb")
		if est, causa := EstadoCriterio(estadoDe(t, l), "ent", "disp"); est != CriterioAtendido {
			t.Fatalf("antes da troca: %s (%s)", est, causa)
		}
		o := estadoDe(t, l).Objetivos["ent"]
		o.Head = "h2"
		o.Criterios = append([]Criterio{}, o.Criterios...)
		for i := range o.Criterios {
			o.Criterios[i].Atestado = nil
		}
		exigir(t, l, CmdEntregaSalvar, o)
		if est, causa := EstadoCriterio(estadoDe(t, l), "ent", "disp"); est != CriterioInsuficiente {
			t.Fatalf("prova sem HEAD sobreviveu à troca de HEAD: %s (%s)", est, causa)
		}
	})

	t.Run("falha sem HEAD derruba prova de critério de HEAD", func(t *testing.T) {
		l := novaEntrega(t)
		exigir(t, l, CmdEvidenciaRegistrar, obsDe("ok", "ci", "h1", antes))
		atestar(t, l, "ci", "ok")
		falha := obsDe("falha", "ci", "", agoraTeste.Add(-time.Minute))
		falha.Resultado = ResultadoFalha
		exigir(t, l, CmdEvidenciaRegistrar, falha)
		if est, causa := EstadoCriterio(estadoDe(t, l), "ent", "ci"); est != CriterioInsuficiente {
			t.Fatalf("falha sem HEAD foi ignorada: %s (%s)", est, causa)
		}
	})
}

// M3 (Task3): o parecer vale para a entrega só se a revisão mira a ação que a
// implementa; revisar uma ação trivial da entrega não aprova a entrega.
func TestParecerSoDaImplementacao(t *testing.T) {
	l, dev, revisor := entregaRevisada(t)
	salvarAcao(t, l, Acao{ID: "extra", Resumo: "ajuste trivial", Ator: AtorNosso, Bot: "dev", Objetivo: "ent"})
	salvarAcao(t, l, Acao{ID: "rev-extra", Resumo: "revisar o ajuste", Ator: AtorNosso, Bot: "revisor", Objetivo: "ent",
		Revisa: &AlvoRevisao{Entrega: "extra", Head: "h1"}, Dependencias: []string{"extra"}})
	for _, p := range []struct {
		tentativa, acao string
		bot             Bot
	}{{"te", "extra", dev}, {"tre", "rev-extra", revisor}} {
		exigir(t, l, CmdTentativaClaim, claimDe(p.tentativa, p.acao, p.bot, agoraTeste))
		exigir(t, l, CmdTentativaConcluir, DadosConcluir{Tentativa: p.tentativa, Fence: estadoDe(t, l).Tentativas[p.tentativa].Fence,
			Autor: autorDe(p.bot), Agora: agoraTeste, Evidencia: evidenciaDe(p.acao, "h1", agoraTeste)})
	}
	parecer := func(acao string) DadosRevisaoRegistrar {
		return DadosRevisaoRegistrar{Entrega: "ent", Revisao: estadoDe(t, l).Objetivos["ent"].Revisao, Acao: acao, Parecer: ParecerAprovado, Agora: agoraTeste}
	}
	recusarComo(t, l, "parecer da revisão de ação trivial", revisor.Autoria, CmdRevisaoRegistrar, parecer("rev-extra"), ErrInvalido)
	if ok, _ := RevisaoValida(estadoDe(t, l), "ent"); ok {
		t.Fatal("revisar a ação trivial aprovou a entrega")
	}
	exigirComo(t, l, revisor.Autoria, CmdRevisaoRegistrar, parecer("rev"))
	if ok, causa := RevisaoValida(estadoDe(t, l), "ent"); !ok {
		t.Fatalf("parecer da revisão da implementação não valeu: %s", causa)
	}
	// Depois de haver parecer, a implementação declarada não troca.
	o := estadoDe(t, l).Objetivos["ent"]
	o.Implementacao = "extra"
	recusar(t, l, "trocar a implementação depois do parecer", CmdEntregaSalvar, o, ErrInvalido)
}
