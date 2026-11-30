package ecossistema

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// SemInformacao é o valor explícito de um campo que a fonte não informou. Campo
// vazio é recusado: desconhecido precisa estar escrito, para não virar "nada".
const SemInformacao = "desconhecido"

// Vias de entrada de um ticket. Nada entra sem revisão de uma pessoa ou sem um
// conector identificado.
const (
	ViaManualRevisada = "manual_reviewed"
	ViaConector       = "connector"
)

// Tipos de vínculo de um ticket. Só existem os fornecidos na importação.
const (
	LinkJira = "jira"
	LinkPR   = "pr"
	LinkAcao = "acao"
	LinkURL  = "url"
)

// Estados de um caso.
const (
	CasoAberto    = "aberto"
	CasoAgrupado  = "agrupado"
	CasoEncerrado = "encerrado"
)

// Link é um vínculo explícito. Ref de LinkAcao é o ID de uma ação existente.
type Link struct {
	Tipo string `json:"tipo"`
	Ref  string `json:"ref"`
}

// Fonte registra a observação mais recente recebida de um sistema de origem.
type Fonte struct {
	ID          string    `json:"id"`
	ObservadaEm time.Time `json:"observada_em"`
	Via         string    `json:"via"`
	Autor       string    `json:"autor"`
	Revisao     int64     `json:"revisao"`
}

// Ticket é a última observação revisada de um pedido num portal.
type Ticket struct {
	ID          string    `json:"id"`
	Fonte       string    `json:"fonte"`
	Portal      string    `json:"portal"`
	Numero      string    `json:"numero"`
	Titulo      string    `json:"titulo"`
	Situacao    string    `json:"situacao"`
	Empresa     string    `json:"empresa"`
	Etapa       string    `json:"etapa"`
	Via         string    `json:"via"`
	Autor       string    `json:"autor"`
	ObservadoEm time.Time `json:"observado_em"`
	Links       []Link    `json:"links,omitempty"`
	Caso        string    `json:"caso"`
	Revisao     int64     `json:"revisao"`
}

// DecisaoHumana é o ateste local de uma pessoa: quem, por quê e quando. É
// registro auditável de uma CLI local, não autenticação.
type DecisaoHumana struct {
	Humano string    `json:"humano"`
	Motivo string    `json:"motivo"`
	Em     time.Time `json:"em"`
}

// Agrupamento registra a junção de casos: a proposta atestada e a decisão.
type Agrupamento struct {
	Origens  []string      `json:"origens"`
	Proposta Prova         `json:"proposta"`
	Decisao  DecisaoHumana `json:"decisao"`
}

// Caso reúne tickets da mesma demanda. Agrupado aponta para o caso que o absorveu.
type Caso struct {
	ID           string         `json:"id"`
	Titulo       string         `json:"titulo"`
	Empresa      string         `json:"empresa"`
	Missao       string         `json:"missao,omitempty"`
	Estado       string         `json:"estado"`
	Tickets      []string       `json:"tickets"`
	AgrupadoEm   string         `json:"agrupado_em,omitempty"`
	Agrupamentos []Agrupamento  `json:"agrupamentos,omitempty"`
	Encerramento *DecisaoHumana `json:"encerramento,omitempty"`
	Revisao      int64          `json:"revisao"`
}

// DadosTicketImportar é uma observação revisada de um ticket.
type DadosTicketImportar struct {
	Fonte       string    `json:"fonte"`
	Portal      string    `json:"portal"`
	Numero      string    `json:"numero"`
	Titulo      string    `json:"titulo"`
	Situacao    string    `json:"situacao"`
	Empresa     string    `json:"empresa"`
	Etapa       string    `json:"etapa"`
	Missao      string    `json:"missao,omitempty"`
	Via         string    `json:"via"`
	Autor       string    `json:"autor"`
	ObservadoEm time.Time `json:"observado_em"`
	Links       []Link    `json:"links,omitempty"`
	Agora       time.Time `json:"agora"`
}

// ResultadoImportar diz se a observação mudou o ticket e, se não, por quê.
type ResultadoImportar struct {
	Ticket   string `json:"ticket"`
	Caso     string `json:"caso"`
	Aplicada bool   `json:"aplicada"`
	Motivo   string `json:"motivo,omitempty"`
	Revisao  int64  `json:"revisao"`
}

// DadosCasoAgrupar junta casos abertos num destino. Revisoes traz a revisão
// própria esperada de cada caso tocado.
type DadosCasoAgrupar struct {
	Destino  string           `json:"destino"`
	Origens  []string         `json:"origens"`
	Revisoes map[string]int64 `json:"revisoes"`
	Proposta Prova            `json:"proposta"`
	Humano   string           `json:"humano"`
	Motivo   string           `json:"motivo"`
	Agora    time.Time        `json:"agora"`
}

// DadosCasoEncerrar encerra um caso por decisão explícita de uma pessoa.
type DadosCasoEncerrar struct {
	Caso    string    `json:"caso"`
	Revisao int64     `json:"revisao"`
	Humano  string    `json:"humano"`
	Motivo  string    `json:"motivo"`
	Agora   time.Time `json:"agora"`
}

// ResultadoCaso é o Resultado dos comandos de caso.
type ResultadoCaso struct {
	Caso    string `json:"caso"`
	Estado  string `json:"estado"`
	Revisao int64  `json:"revisao"`
}

// ChaveTicket é o ID do ticket: fonte, portal e número. O mesmo número em outro
// portal é outro ticket.
func ChaveTicket(fonte, portal, numero string) string {
	return fonte + "/" + portal + "/" + numero
}

// parteDeChave diz se o texto serve como parte da chave do ticket.
func parteDeChave(s string) bool {
	return s != "" && !strings.ContainsAny(s, "/ \t\n")
}

// conferirHumano exige que a decisão seja comandada pela própria pessoa e que
// essa pessoa não seja um bot conhecido. É ateste local auditável: impede relato
// de agente em nome de alguém por engano, não um usuário mal-intencionado.
func conferirHumano(e Estado, c Comando, humano string) error {
	if humano == "" {
		return invalido("%s exige a pessoa que decide", c.Tipo)
	}
	if c.Autor != humano {
		return invalido("%s: decisão de %q não é relatada por %q; a própria pessoa comanda", c.Tipo, humano, c.Autor)
	}
	for id, b := range e.Bots {
		if humano == id || humano == b.Autoria {
			return invalido("%s: %q é identidade de bot, não de pessoa", c.Tipo, humano)
		}
	}
	return nil
}

// acaoViva diz se a ação ainda está em jogo.
func acaoViva(a Acao) bool {
	return a.Estado == AcaoAberta || a.Estado == AcaoReivindicada || a.Estado == AcaoReconciliar
}

// ticketImportar grava uma observação revisada de um ticket. Ticket novo cria o
// caso individual. Observação mais antiga ou igual à guardada é aceita como
// comando (fica no histórico), mas não muda o ticket.
func ticketImportar(e *Estado, c Comando) (any, error) {
	var d DadosTicketImportar
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	switch {
	case d.Via != ViaManualRevisada && d.Via != ViaConector:
		return nil, invalido("ticket: via %q não serve; use %s ou %s", d.Via, ViaManualRevisada, ViaConector)
	case d.Autor == "" || d.ObservadoEm.IsZero():
		return nil, invalido("ticket: importação exige autor e data da observação")
	case !parteDeChave(d.Fonte) || !parteDeChave(d.Portal) || !parteDeChave(d.Numero):
		return nil, invalido("ticket: fonte, portal e número são obrigatórios, sem espaço nem barra")
	case d.Titulo == "" || d.Situacao == "" || d.Empresa == "" || d.Etapa == "":
		return nil, invalido("ticket: título, situação, empresa e etapa não ficam vazios; o que a fonte não informa entra como %q", SemInformacao)
	}
	if err := marcarRelogio(e, d.Agora); err != nil {
		return nil, err
	}
	if d.ObservadoEm.After(d.Agora) {
		return nil, invalido("ticket: observação datada no futuro")
	}
	vistos := map[Link]bool{}
	for _, lk := range d.Links {
		switch lk.Tipo {
		case LinkJira, LinkPR, LinkAcao, LinkURL:
		default:
			return nil, invalido("ticket: vínculo de tipo %q desconhecido", lk.Tipo)
		}
		if lk.Ref == "" || vistos[lk] {
			return nil, invalido("ticket: vínculo %s sem alvo ou repetido", lk.Tipo)
		}
		if _, ok := e.Acoes[lk.Ref]; lk.Tipo == LinkAcao && !ok {
			return nil, invalido("ticket: vínculo com ação desconhecida %q", lk.Ref)
		}
		vistos[lk] = true
	}

	if f := e.Fontes[d.Fonte]; !d.ObservadoEm.Before(f.ObservadaEm) {
		e.Fontes[d.Fonte] = Fonte{ID: d.Fonte, ObservadaEm: d.ObservadoEm, Via: d.Via, Autor: d.Autor, Revisao: f.Revisao + 1}
	}
	id := ChaveTicket(d.Fonte, d.Portal, d.Numero)
	atual, existe := e.Tickets[id]
	if existe && !d.ObservadoEm.After(atual.ObservadoEm) {
		motivo := "observação mais antiga que a guardada"
		if d.ObservadoEm.Equal(atual.ObservadoEm) {
			motivo = "observação da mesma data já guardada"
		}
		return ResultadoImportar{Ticket: id, Caso: atual.Caso, Motivo: motivo, Revisao: atual.Revisao}, nil
	}
	tk := Ticket{ID: id, Fonte: d.Fonte, Portal: d.Portal, Numero: d.Numero, Titulo: d.Titulo, Situacao: d.Situacao,
		Empresa: d.Empresa, Etapa: d.Etapa, Via: d.Via, Autor: d.Autor, ObservadoEm: d.ObservadoEm, Links: d.Links,
		Caso: atual.Caso, Revisao: atual.Revisao + 1}
	if !existe {
		tk.Caso = "caso:" + id
		if _, ocupado := e.Casos[tk.Caso]; ocupado {
			return nil, invalido("caso %s já existe sem o ticket", tk.Caso)
		}
		e.Casos[tk.Caso] = Caso{ID: tk.Caso, Titulo: d.Titulo, Empresa: d.Empresa, Missao: d.Missao, Estado: CasoAberto,
			Tickets: []string{id}, Revisao: 1}
	}
	e.Tickets[id] = tk
	return ResultadoImportar{Ticket: id, Caso: tk.Caso, Aplicada: true, Revisao: tk.Revisao}, nil
}

// casoAgrupar junta casos abertos no destino: tickets, ações e entregas mudam
// de caso na mesma transação. Exige a proposta atestada e a decisão de uma
// pessoa. Nada é mesclado na fonte.
func casoAgrupar(e *Estado, c Comando) (any, error) {
	var d DadosCasoAgrupar
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	if err := conferirHumano(*e, c, d.Humano); err != nil {
		return nil, err
	}
	switch {
	case d.Motivo == "":
		return nil, invalido("agrupar exige o motivo da decisão")
	case d.Proposta.Referencia == "" || d.Proposta.Autor == "" || d.Proposta.Em.IsZero():
		return nil, invalido("agrupar exige a proposta atestada: referência, autor e data")
	case d.Destino == "" || len(d.Origens) == 0:
		return nil, invalido("agrupar exige o caso destino e pelo menos uma origem")
	}
	if err := marcarRelogio(e, d.Agora); err != nil {
		return nil, err
	}
	if d.Proposta.Em.After(d.Agora) {
		return nil, invalido("proposta de agrupamento datada no futuro")
	}
	vistos := map[string]bool{d.Destino: true}
	for i, id := range append([]string{d.Destino}, d.Origens...) {
		caso, ok := e.Casos[id]
		switch {
		case !ok:
			return nil, invalido("caso %q desconhecido", id)
		case i > 0 && vistos[id]:
			return nil, invalido("caso %q repetido no agrupamento", id)
		case caso.Estado != CasoAberto:
			return nil, invalido("caso %s está %s e não entra em agrupamento", id, caso.Estado)
		}
		if esperada, tem := d.Revisoes[id]; !tem || esperada != caso.Revisao {
			return nil, fmt.Errorf("%w: caso %s está na revisão %d", ErrRevisao, id, caso.Revisao)
		}
		vistos[id] = true
	}
	destino := e.Casos[d.Destino]
	for _, id := range d.Origens {
		origem := e.Casos[id]
		for _, t := range origem.Tickets {
			tk := e.Tickets[t]
			tk.Caso = destino.ID
			e.Tickets[t] = tk
			destino.Tickets = append(destino.Tickets, t)
		}
		origem.Tickets, origem.Estado, origem.AgrupadoEm = []string{}, CasoAgrupado, destino.ID
		origem.Revisao++
		e.Casos[id] = origem
		for aid, a := range e.Acoes {
			if a.Caso == id {
				a.Caso = destino.ID
				a.Revisao++
				e.Acoes[aid] = a
			}
		}
		for oid, o := range e.Objetivos {
			casos, mudou := []string{}, false
			tem := map[string]bool{}
			for _, cid := range o.Casos {
				if cid == id {
					cid, mudou = destino.ID, true
				}
				if !tem[cid] {
					casos = append(casos, cid)
				}
				tem[cid] = true
			}
			if mudou {
				o.Casos = casos
				o.Revisao++
				e.Objetivos[oid] = o
			}
		}
	}
	sort.Strings(destino.Tickets)
	destino.Agrupamentos = append(destino.Agrupamentos, Agrupamento{Origens: d.Origens, Proposta: d.Proposta,
		Decisao: DecisaoHumana{Humano: d.Humano, Motivo: d.Motivo, Em: d.Agora}})
	destino.Revisao++
	e.Casos[destino.ID] = destino
	return ResultadoCaso{Caso: destino.ID, Estado: destino.Estado, Revisao: destino.Revisao}, nil
}

// casoEncerrar encerra um caso por decisão explícita de uma pessoa, sem ação
// viva no caso nem nas entregas dele. Merge, etapa ou rótulo não encerram nada.
func casoEncerrar(e *Estado, c Comando) (any, error) {
	var d DadosCasoEncerrar
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	if err := conferirHumano(*e, c, d.Humano); err != nil {
		return nil, err
	}
	if d.Motivo == "" {
		return nil, invalido("encerrar exige o motivo da decisão")
	}
	if err := marcarRelogio(e, d.Agora); err != nil {
		return nil, err
	}
	caso, ok := e.Casos[d.Caso]
	switch {
	case !ok:
		return nil, invalido("caso %q desconhecido", d.Caso)
	case d.Revisao != caso.Revisao:
		return nil, fmt.Errorf("%w: caso %s está na revisão %d, esperada %d", ErrRevisao, caso.ID, caso.Revisao, d.Revisao)
	case caso.Estado != CasoAberto:
		return nil, invalido("caso %s está %s", caso.ID, caso.Estado)
	}
	for _, a := range e.Acoes {
		if acaoViva(a) && (a.Caso == caso.ID || entregaDoCaso(*e, a.Objetivo, caso.ID)) {
			return nil, invalido("caso %s tem a ação %s ainda %s", caso.ID, a.ID, a.Estado)
		}
	}
	caso.Estado = CasoEncerrado
	caso.Encerramento = &DecisaoHumana{Humano: d.Humano, Motivo: d.Motivo, Em: d.Agora}
	caso.Revisao++
	e.Casos[caso.ID] = caso
	return ResultadoCaso{Caso: caso.ID, Estado: caso.Estado, Revisao: caso.Revisao}, nil
}

// entregaDoCaso diz se a entrega de negócio atende o caso.
func entregaDoCaso(e Estado, entrega, caso string) bool {
	for _, c := range e.Objetivos[entrega].Casos {
		if c == caso {
			return true
		}
	}
	return false
}

// validarCasos confere fontes, tickets e casos e os vínculos entre eles.
func validarCasos(e Estado) error {
	for id, f := range e.Fontes {
		if id == "" || f.ID != id || f.ObservadaEm.IsZero() {
			return invalido("fonte %q guardada sob a chave %q ou sem data", f.ID, id)
		}
	}
	for id, tk := range e.Tickets {
		caso, ok := e.Casos[tk.Caso]
		switch {
		case id == "" || tk.ID != id || id != ChaveTicket(tk.Fonte, tk.Portal, tk.Numero):
			return invalido("ticket %q guardado sob a chave %q", tk.ID, id)
		case tk.Via != ViaManualRevisada && tk.Via != ViaConector:
			return invalido("ticket %s com via %q desconhecida", id, tk.Via)
		case tk.Autor == "" || tk.ObservadoEm.IsZero() || tk.Revisao < 1:
			return invalido("ticket %s sem autor, data ou revisão", id)
		case !ok || !contemTexto(caso.Tickets, id):
			return invalido("ticket %s aponta para o caso %q, que não o contém", id, tk.Caso)
		}
	}
	for id, caso := range e.Casos {
		switch {
		case id == "" || caso.ID != id || caso.Revisao < 1:
			return invalido("caso %q guardado sob a chave %q ou sem revisão", caso.ID, id)
		case caso.Estado != CasoAberto && caso.Estado != CasoAgrupado && caso.Estado != CasoEncerrado:
			return invalido("caso %s com estado %q desconhecido", id, caso.Estado)
		case (caso.Estado == CasoAgrupado) != (caso.AgrupadoEm != ""):
			return invalido("caso %s: agrupado exige o destino, e só agrupado o tem", id)
		case caso.Estado == CasoEncerrado && caso.Encerramento == nil:
			return invalido("caso %s encerrado sem decisão", id)
		}
		if _, ok := e.Casos[caso.AgrupadoEm]; caso.AgrupadoEm != "" && !ok {
			return invalido("caso %s agrupado em caso desconhecido %q", id, caso.AgrupadoEm)
		}
		for _, t := range caso.Tickets {
			if e.Tickets[t].Caso != id {
				return invalido("caso %s lista o ticket %q, que não aponta para ele", id, t)
			}
		}
	}
	return nil
}

// contemTexto diz se a lista tem o texto.
func contemTexto(lista []string, s string) bool {
	for _, x := range lista {
		if x == s {
			return true
		}
	}
	return false
}
