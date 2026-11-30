package ecossistema

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

// chavesDe devolve as chaves dos itens, na ordem.
func chavesDe(itens []Item) []string {
	chaves := []string{}
	for _, it := range itens {
		chaves = append(chaves, it.Chave)
	}
	return chaves
}

// acharItem devolve o item de ID dado numa lista.
func acharItem(itens []Item, id string) (Item, bool) {
	for _, it := range itens {
		if it.ID == id {
			return it, true
		}
	}
	return Item{}, false
}

func TestProjecaoConsistente(t *testing.T) {
	t.Run("seções calculadas pelo domínio, sem sumir nem duplicar", func(t *testing.T) {
		dev := botTeste("dev", "")
		dev.PerfilAplicado = &ProvaPerfil{Versao: 1, Hash: HashPerfil(dev.PerfilDeclarado), Fonte: "verificador-sintetico",
			Conferida: true, ConferidoEm: agoraTeste, ValidaAte: agoraTeste.Add(ValidadePerfil)}
		e := estadoCom([]Bot{dev}, []Acao{
			{ID: "pronto", Ator: AtorHumano, Missao: "m1"},
			{ID: "nao-pronto", Ator: AtorHumano, Condicao: &Condicao{Descricao: "revisão concluída"}},
			{ID: "viva", Bot: "dev", Estado: AcaoReivindicada},
			{ID: "vencida", Bot: "dev", Estado: AcaoReivindicada},
			{ID: "semdono"},
			{ID: "ext", Ator: AtorOrgao, Comunicador: "cx"},
			{ID: "fila-baixa", Bot: "dev", Prioridade: 1},
			{ID: "fila-alta", Bot: "dev", Prioridade: 9},
			{ID: "presa", Bot: "dev", Estado: AcaoReconciliar},
			{ID: "fora", Bot: "dev", Estado: AcaoCancelada},
		})
		e.Tentativas["t-viva"] = Tentativa{ID: "t-viva", Acao: "viva", Bot: "dev", Estado: TentativaAtiva, LeaseAte: agoraTeste.Add(time.Minute)}
		e.Tentativas["t-vencida"] = Tentativa{ID: "t-vencida", Acao: "vencida", Bot: "dev", Estado: TentativaAtiva, LeaseAte: agoraTeste.Add(-time.Minute)}
		antes, _ := json.Marshal(e)

		p := Projetar(e, agoraTeste)

		if depois, _ := json.Marshal(e); string(depois) != string(antes) {
			t.Fatalf("Projetar alterou o estado")
		}
		if p.Revisao != e.Revisao || !p.GeradoEm.Equal(agoraTeste) {
			t.Errorf("revisão/data = %d/%s", p.Revisao, p.GeradoEm)
		}
		quer := map[string][]string{
			"atencao":   {"acao:pronto"},
			"andamento": {"acao:viva"},
			"espera":    {"acao:ext", "acao:nao-pronto"},
			"fila":      {"acao:fila-alta", "acao:fila-baixa"},
			"triagem":   {"acao:presa", "acao:semdono", "acao:vencida"},
		}
		tem := map[string][]string{"atencao": chavesDe(p.Atencao), "andamento": chavesDe(p.Andamento), "espera": chavesDe(p.Espera),
			"fila": chavesDe(p.Fila), "triagem": chavesDe(p.Triagem)}
		if !reflect.DeepEqual(tem, quer) {
			t.Fatalf("seções = %v\nquer   %v", tem, quer)
		}
		for secao, itens := range map[string][]Item{"atencao": p.Atencao, "andamento": p.Andamento, "espera": p.Espera, "fila": p.Fila, "triagem": p.Triagem} {
			for _, it := range itens {
				if it.Secao != secao || it.Tipo != TipoAcao || it.Titulo == "" || it.Estado == "" || it.QuemAge == "" || it.ProximoPasso == "" {
					t.Errorf("item incompleto em %s: %+v", secao, it)
				}
			}
		}
		semdono, _ := acharItem(p.Triagem, "semdono")
		if !strings.Contains(semdono.ProximoPasso, "atribuir") {
			t.Errorf("ação sem bot: próximo passo = %q", semdono.ProximoPasso)
		}
		if vencida, _ := acharItem(p.Triagem, "vencida"); vencida.Causa == "" {
			t.Errorf("claim vencido sem causa: %+v", vencida)
		}
		if np, _ := acharItem(p.Espera, "nao-pronto"); np.Causa != MotivoCondicao || np.QuemAge != AtorHumano {
			t.Errorf("humano não pronto = %+v", np)
		}
		if ext, _ := acharItem(p.Espera, "ext"); ext.QuemAge != AtorOrgao {
			t.Errorf("espera externa = %+v", ext)
		}

		// Detalhe uniforme por ID, com o tipo quando há colisão.
		porChave, ok1 := p.Item("acao:pronto")
		porID, ok2 := p.Item("pronto")
		if !ok1 || !ok2 || !reflect.DeepEqual(porChave, porID) || porChave.Missao != "m1" {
			t.Fatalf("Item por chave/ID = %+v (%v) / %+v (%v)", porChave, ok1, porID, ok2)
		}
		if fora, ok := p.Item("acao:fora"); !ok || fora.Estado != AcaoCancelada || fora.Secao != "" {
			t.Errorf("ação cancelada some do índice ou entra em seção: %+v (%v)", fora, ok)
		}
		if _, ok := p.Item("nao-existe"); ok {
			t.Errorf("item inexistente foi achado")
		}
		if _, ok := p.Item("dev"); !ok {
			t.Errorf("bot não consultável por ID")
		}
		e.Bots["pronto"] = botTeste("pronto", "")
		p = Projetar(e, agoraTeste)
		if _, ok := p.Item("pronto"); ok {
			t.Errorf("ID ambíguo devolveu um item sem pedir o tipo")
		}
		if it, ok := p.Item("bot:pronto"); !ok || it.Tipo != TipoBot {
			t.Errorf("colisão não resolvida pelo tipo: %+v (%v)", it, ok)
		}
	})

	t.Run("listas vazias são [] e fonte ausente aparece", func(t *testing.T) {
		p := Projetar(estadoVazio(), agoraTeste)
		bruto, _ := json.Marshal(p)
		if strings.Contains(string(bruto), "null") {
			t.Errorf("projeção vazia tem null: %s", bruto)
		}
		if len(p.Fontes) != 1 || p.Fontes[0].Estado != FonteAusente || p.Fontes[0].Causa == "" {
			t.Fatalf("sem fonte observada = %+v", p.Fontes)
		}
		s := SemFonte(agoraTeste, "banco ausente")
		if len(s.Fontes) != 1 || s.Fontes[0].Estado != FonteAusente || s.Fontes[0].Causa != "banco ausente" || !s.GeradoEm.Equal(agoraTeste) {
			t.Fatalf("SemFonte = %+v", s)
		}
	})

	t.Run("fonte antiga e resumo velho ficam visíveis", func(t *testing.T) {
		l, _ := abrirTemp(t)
		velho := ticketDe("101", agoraTeste.Add(-ValidadeFonte-time.Hour))
		exigir(t, l, CmdTicketImportar, velho)
		outra := ticketDe("202", agoraTeste.Add(-time.Minute))
		outra.Fonte = "outra-fonte"
		exigir(t, l, CmdTicketImportar, outra)
		exigir(t, l, CmdResumoPublicar, DadosResumoPublicar{Texto: "tudo em ordem", Agora: agoraTeste})
		p := Projetar(estadoDe(t, l), agoraTeste)
		if p.Resumo == nil || p.Resumo.Desatualizado || p.Resumo.Revisao != p.Revisao {
			t.Fatalf("resumo recém-publicado = %+v", p.Resumo)
		}
		estados := map[string]string{}
		for _, f := range p.Fontes {
			estados[f.ID] = f.Estado
		}
		if estados["portal-sintetico"] != FonteAntiga || estados["outra-fonte"] != FonteAtual {
			t.Fatalf("fontes = %+v", p.Fontes)
		}
		tk, ok := p.Item(TipoTicket + ":" + ChaveTicket("portal-sintetico", "portal-a", "101"))
		if !ok || !strings.Contains(tk.Causa, "antiga") || tk.Empresa != "empresa-ficticia" {
			t.Fatalf("ticket de fonte antiga = %+v (%v)", tk, ok)
		}
		if len(p.Casos) != 2 || len(p.Tickets) != 2 {
			t.Fatalf("casos/tickets = %d/%d", len(p.Casos), len(p.Tickets))
		}

		salvarAcao(t, l, Acao{ID: "a", Resumo: "a", Ator: AtorHumano})
		p = Projetar(estadoDe(t, l), agoraTeste)
		if !p.Resumo.Desatualizado || p.Resumo.RevisoesDepois != 1 || p.Resumo.Texto != "tudo em ordem" {
			t.Fatalf("resumo depois de outra mudança = %+v", p.Resumo)
		}
	})

	t.Run("resultado usa a data da prova", func(t *testing.T) {
		l, _ := abrirTemp(t)
		dev := botPronto(t, l, botTeste("dev", ""))
		salvarAcao(t, l, acaoNossa("a", "dev"))
		salvarAcao(t, l, Acao{ID: "ext", Resumo: "cliente confirma", Ator: AtorCliente})
		prova := agoraTeste.Add(-3 * time.Hour)
		exigir(t, l, CmdTentativaClaim, claimDe("t1", "a", dev, agoraTeste))
		exigir(t, l, CmdTentativaConcluir, DadosConcluir{Tentativa: "t1", Fence: 1, Autor: autorDe(dev), Agora: agoraTeste,
			Evidencia: evidenciaDe("a", "h1", prova)})
		exigir(t, l, CmdAcaoAtestar, DadosAcaoAtestar{Acao: "ext", Revisao: 1, Agora: agoraTeste,
			Evidencia: Evidencia{Rank: RankAteste, Escopo: "ext", Referencia: "resposta-sintetica", Autor: pessoaTeste, Em: prova.Add(time.Hour)}})
		p := Projetar(estadoDe(t, l), agoraTeste.Add(time.Hour))
		if got := chavesDe(p.Resultados); !reflect.DeepEqual(got, []string{"acao:ext", "acao:a"}) {
			t.Fatalf("resultados = %v", got)
		}
		if r := p.Resultados[1]; r.Em == nil || !r.Em.Equal(prova) || len(r.Detalhes) == 0 {
			t.Fatalf("resultado sem a data da prova: %+v", r)
		}
	})

	t.Run("demo sintética", func(t *testing.T) {
		e := Demo(agoraTeste)
		if err := validarEstado(e); err != nil {
			t.Fatalf("Demo inválida: %v", err)
		}
		if !reflect.DeepEqual(e, Demo(agoraTeste)) {
			t.Fatalf("Demo não é determinística")
		}
		p := Projetar(e, agoraTeste)
		if len(p.Papeis) != 8 || len(p.Bots) >= 8 || len(e.Tentativas) > len(p.Bots) {
			t.Fatalf("papéis são catálogo, não processos: %d papéis, %d bots, %d tentativas", len(p.Papeis), len(p.Bots), len(e.Tentativas))
		}
		for _, papel := range p.Papeis {
			if papel.ID == "" || papel.Nome == "" || papel.Responsabilidade == "" || papel.NaoFaz == "" {
				t.Errorf("papel incompleto: %+v", papel)
			}
		}
		abertos, doisTickets := 0, false
		for _, c := range e.Casos {
			if c.Estado == CasoAberto {
				abertos++
				doisTickets = len(c.Tickets) == 2
			}
		}
		if abertos != 1 || !doisTickets || len(e.Objetivos) != 1 {
			t.Fatalf("demo quer um caso aberto com dois tickets e uma entrega: %+v", e.Casos)
		}
		emRevisao, gate, externa, divergente, antiga := false, false, false, false, false
		for _, it := range p.Andamento {
			emRevisao = emRevisao || e.Acoes[it.ID].Revisa != nil
		}
		for _, it := range p.Espera {
			gate = gate || e.Acoes[it.ID].Gate
			externa = externa || externo(e.Acoes[it.ID].Ator)
		}
		for _, it := range p.Bots {
			divergente = divergente || it.Estado == PerfilDivergente
		}
		for _, f := range p.Fontes {
			antiga = antiga || f.Estado == FonteAntiga
		}
		if !emRevisao || !gate || !externa || !divergente || !antiga || len(p.Atencao) == 0 || len(p.Triagem) == 0 || len(p.Fila) == 0 {
			t.Fatalf("demo incompleta: revisão=%v gate=%v externa=%v divergente=%v antiga=%v atenção=%d triagem=%d fila=%d",
				emRevisao, gate, externa, divergente, antiga, len(p.Atencao), len(p.Triagem), len(p.Fila))
		}
		if p.Resumo == nil || !p.Resumo.Desatualizado || len(p.Rotinas) == 0 || len(p.Sinais) == 0 || len(p.Entregas) != 1 || len(p.Entregas[0].Detalhes) == 0 {
			t.Fatalf("demo sem resumo velho, rotina, sinal ou detalhe de entrega: %+v", p.Resumo)
		}
		for _, r := range p.Rotinas {
			if r.Estado != RotinaDesabilitada {
				t.Errorf("rotina da demo = %+v", r)
			}
		}
		vistos := map[string]string{}
		for secao, itens := range map[string][]Item{"atencao": p.Atencao, "andamento": p.Andamento, "espera": p.Espera, "fila": p.Fila,
			"triagem": p.Triagem, "resultados": p.Resultados} {
			for _, it := range itens {
				if outra, ok := vistos[it.Chave]; ok {
					t.Errorf("%s aparece em %s e em %s", it.Chave, outra, secao)
				}
				vistos[it.Chave] = secao
			}
		}
	})
}
