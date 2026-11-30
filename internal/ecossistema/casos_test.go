package ecossistema

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

// pessoaTeste é a pessoa sintética que decide nos testes.
const pessoaTeste = "pessoa-dona"

// tentarComo executa um comando com o autor dado, na revisão global atual.
func tentarComo(t *testing.T, l *Loja, autor, tipo string, dados any) (Recibo, error) {
	t.Helper()
	e := estadoDe(t, l)
	return l.Executar(ctxTeste, comando(fmt.Sprintf("t3-%d", seqTeste.Add(1)), autor, e.Revisao, tipo, dados))
}

// exigirComo executa um comando com o autor dado e exige sucesso.
func exigirComo(t *testing.T, l *Loja, autor, tipo string, dados any) Recibo {
	t.Helper()
	r, err := tentarComo(t, l, autor, tipo, dados)
	if err != nil {
		t.Fatalf("%s por %s: %v", tipo, autor, err)
	}
	return r
}

// recusarComo executa um comando com o autor dado e exige o erro, sem mudança.
func recusarComo(t *testing.T, l *Loja, nome, autor, tipo string, dados any, quer error) {
	t.Helper()
	antes := estadoDe(t, l).Revisao
	_, err := tentarComo(t, l, autor, tipo, dados)
	if !errors.Is(err, quer) {
		t.Errorf("%s: erro = %v, quer %v", nome, err, quer)
	}
	if depois := estadoDe(t, l).Revisao; depois != antes {
		t.Errorf("%s: recusa mudou a revisão de %d para %d", nome, antes, depois)
	}
}

func ticketDe(numero string, em time.Time) DadosTicketImportar {
	return DadosTicketImportar{Fonte: "portal-sintetico", Portal: "portal-a", Numero: numero, Titulo: "pedido " + numero,
		Situacao: "aberto", Empresa: "empresa-ficticia", Etapa: SemInformacao, Via: ViaManualRevisada,
		Autor: "pessoa-revisora", ObservadoEm: em, Agora: agoraTeste}
}

func TestImportacaoRevisada(t *testing.T) {
	antes := agoraTeste.Add(-time.Hour)

	t.Run("recusa entrada sem revisão ou incompleta", func(t *testing.T) {
		l, _ := abrirTemp(t)
		for nome, estraga := range map[string]func(*DadosTicketImportar){
			"via desconhecida":       func(d *DadosTicketImportar) { d.Via = "raspagem" },
			"sem via":                func(d *DadosTicketImportar) { d.Via = "" },
			"sem autor":              func(d *DadosTicketImportar) { d.Autor = "" },
			"sem data":               func(d *DadosTicketImportar) { d.ObservadoEm = time.Time{} },
			"data futura":            func(d *DadosTicketImportar) { d.ObservadoEm = agoraTeste.Add(time.Minute) },
			"sem fonte":              func(d *DadosTicketImportar) { d.Fonte = "" },
			"sem portal":             func(d *DadosTicketImportar) { d.Portal = "" },
			"sem número":             func(d *DadosTicketImportar) { d.Numero = "" },
			"etapa vazia":            func(d *DadosTicketImportar) { d.Etapa = "" },
			"empresa vazia":          func(d *DadosTicketImportar) { d.Empresa = "" },
			"situação vazia":         func(d *DadosTicketImportar) { d.Situacao = "" },
			"vínculo de tipo vago":   func(d *DadosTicketImportar) { d.Links = []Link{{Tipo: "talvez", Ref: "x"}} },
			"vínculo sem alvo":       func(d *DadosTicketImportar) { d.Links = []Link{{Tipo: LinkJira}} },
			"vínculo a ação ausente": func(d *DadosTicketImportar) { d.Links = []Link{{Tipo: LinkAcao, Ref: "nao-existe"}} },
		} {
			d := ticketDe("101", antes)
			estraga(&d)
			recusar(t, l, nome, CmdTicketImportar, d, ErrInvalido)
		}
		if e := estadoDe(t, l); len(e.Tickets) != 0 || len(e.Casos) != 0 || len(e.Fontes) != 0 {
			t.Fatalf("recusas criaram ticket, caso ou fonte: %+v", e)
		}
	})

	t.Run("cria ticket e caso individual pela chave fonte+portal+ticket", func(t *testing.T) {
		l, _ := abrirTemp(t)
		exigir(t, l, CmdTicketImportar, ticketDe("101", antes))
		outroPortal := ticketDe("101", antes)
		outroPortal.Portal = "portal-b"
		outroPortal.Via = ViaConector
		exigir(t, l, CmdTicketImportar, outroPortal)
		e := estadoDe(t, l)
		id := ChaveTicket("portal-sintetico", "portal-a", "101")
		tk, ok := e.Tickets[id]
		if !ok || len(e.Tickets) != 2 {
			t.Fatalf("tickets = %+v", e.Tickets)
		}
		c, ok := e.Casos[tk.Caso]
		if !ok || len(c.Tickets) != 1 || c.Tickets[0] != id || c.Estado != CasoAberto || c.Empresa != "empresa-ficticia" {
			t.Fatalf("caso individual = %+v (%v)", c, ok)
		}
		if tk.Etapa != SemInformacao || tk.Via != ViaManualRevisada || tk.Autor != "pessoa-revisora" || !tk.ObservadoEm.Equal(antes) {
			t.Errorf("ticket perdeu origem ou campo desconhecido explícito: %+v", tk)
		}
		if len(tk.Links) != 0 {
			t.Errorf("vínculo inferido sem ser fornecido: %+v", tk.Links)
		}
		if f := e.Fontes["portal-sintetico"]; !f.ObservadaEm.Equal(antes) || f.Via != ViaConector {
			t.Errorf("fonte = %+v", f)
		}
	})

	t.Run("observação velha não sobrescreve e a mesma não duplica", func(t *testing.T) {
		l, _ := abrirTemp(t)
		exigir(t, l, CmdTicketImportar, ticketDe("101", antes))
		id := ChaveTicket("portal-sintetico", "portal-a", "101")

		nova := ticketDe("101", antes.Add(10*time.Minute))
		nova.Situacao = "em análise"
		nova.Links = []Link{{Tipo: LinkJira, Ref: "SINT-1"}}
		exigir(t, l, CmdTicketImportar, nova)
		atual := estadoDe(t, l).Tickets[id]
		if atual.Situacao != "em análise" || atual.Revisao != 2 || len(atual.Links) != 1 {
			t.Fatalf("observação nova não entrou: %+v", atual)
		}

		velha := ticketDe("101", antes.Add(5*time.Minute))
		velha.Situacao = "aberto"
		var res ResultadoImportar
		r := exigir(t, l, CmdTicketImportar, velha)
		decodificarTeste(t, r, &res)
		if res.Aplicada || res.Motivo == "" {
			t.Errorf("observação velha foi aplicada: %+v", res)
		}
		r = exigir(t, l, CmdTicketImportar, nova)
		decodificarTeste(t, r, &res)
		if res.Aplicada {
			t.Errorf("mesma observação foi aplicada de novo: %+v", res)
		}
		e := estadoDe(t, l)
		if tk := e.Tickets[id]; tk.Situacao != "em análise" || tk.Revisao != 2 || len(tk.Links) != 1 || len(e.Tickets) != 1 || len(e.Casos) != 1 {
			t.Fatalf("ticket regrediu ou duplicou: %+v (%d tickets, %d casos)", tk, len(e.Tickets), len(e.Casos))
		}
		if f := e.Fontes["portal-sintetico"]; !f.ObservadaEm.Equal(antes.Add(10 * time.Minute)) {
			t.Errorf("data da fonte regrediu: %+v", f)
		}
	})

	t.Run("vínculos entram inteiros ou não entram", func(t *testing.T) {
		l, _ := abrirTemp(t)
		salvarAcao(t, l, Acao{ID: "analisar", Resumo: "analisar", Ator: AtorHumano})
		d := ticketDe("202", antes)
		d.Links = []Link{{Tipo: LinkAcao, Ref: "analisar"}, {Tipo: LinkAcao, Ref: "nao-existe"}}
		recusar(t, l, "um vínculo quebrado", CmdTicketImportar, d, ErrInvalido)
		if e := estadoDe(t, l); len(e.Tickets) != 0 {
			t.Fatalf("ticket entrou com vínculo pela metade: %+v", e.Tickets)
		}
		d.Links = []Link{{Tipo: LinkAcao, Ref: "analisar"}, {Tipo: LinkPR, Ref: "repo-sintetico#7"}}
		exigir(t, l, CmdTicketImportar, d)
		if tk := estadoDe(t, l).Tickets[ChaveTicket("portal-sintetico", "portal-a", "202")]; len(tk.Links) != 2 {
			t.Fatalf("vínculos explícitos = %+v", tk.Links)
		}
	})
}

// decodificarTeste lê o resultado de um recibo.
func decodificarTeste(t *testing.T, r Recibo, destino any) {
	t.Helper()
	if err := decodificar(r.Resultado, destino); err != nil {
		t.Fatalf("resultado %s: %v", r.Resultado, err)
	}
}
