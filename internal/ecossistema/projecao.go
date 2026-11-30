package ecossistema

import (
	"fmt"
	"sort"
	"time"
)

// ValidadeFonte é a idade a partir da qual a última observação de uma fonte é
// mostrada como antiga.
const ValidadeFonte = 24 * time.Hour

// Estados de uma fonte na projeção.
const (
	FonteAtual   = "atual"
	FonteAntiga  = "antiga"
	FonteAusente = "ausente"
)

// Tipos de item da projeção. A chave de um item é "<tipo>:<id>".
const (
	TipoAcao     = "acao"
	TipoCaso     = "caso"
	TipoTicket   = "ticket"
	TipoEntrega  = "entrega"
	TipoBot      = "bot"
	TipoProposta = "proposta"
	TipoRotina   = "rotina"
	TipoSinal    = "sinal"
)

// Seções em que um item de trabalho pode cair. Cada item cai em no máximo uma.
const (
	SecaoAtencao    = "atencao"    // depende de uma pessoa e já pode ser feito
	SecaoAndamento  = "andamento"  // tentativa viva dentro do lease
	SecaoEspera     = "espera"     // ator externo, ou retido por dependência ou condição
	SecaoFila       = "fila"       // nosso, com bot, liberado
	SecaoTriagem    = "triagem"    // precisa de arrumação antes de andar
	SecaoResultados = "resultados" // concluído com prova
)

// Estados calculados de uma entrega de negócio. Nenhum é "concluída": entrega
// e caso só terminam por decisão explícita.
const (
	EntregaEmAndamento        = "em_andamento"
	EntregaInsuficiente       = "insuficiente"
	EntregaCriteriosAtendidos = "criterios_atendidos"
)

// Estados de um sinal na projeção e o estado fixo das rotinas.
const (
	SinalNovo          = "novo"
	SinalAvisado       = "avisado"
	SinalEscalado      = "escalado"
	RotinaDesabilitada = "desabilitada"
)

// Vínculos que a projeção acrescenta aos itens (além dos de ticket).
const (
	LinkCaso    = "caso"
	LinkEntrega = "entrega"
	LinkTicket  = "ticket"
)

// Detalhe é uma linha curta do detalhe de um item: critério, evidência,
// dependência, parecer. Em é a data do fato, não a da leitura.
type Detalhe struct {
	Rotulo     string     `json:"rotulo"`
	Valor      string     `json:"valor"`
	Estado     string     `json:"estado,omitempty"`
	Causa      string     `json:"causa,omitempty"`
	Referencia string     `json:"referencia,omitempty"`
	Em         *time.Time `json:"em,omitempty"`
}

// Item é a forma única de qualquer entidade na projeção. Estado, seção, quem
// age, próximo passo e causa são calculados pelo domínio: o cliente só mostra.
type Item struct {
	Chave        string    `json:"chave"`
	ID           string    `json:"id"`
	Tipo         string    `json:"tipo"`
	Titulo       string    `json:"titulo"`
	Estado       string    `json:"estado"`
	Secao        string    `json:"secao,omitempty"`
	QuemAge      string    `json:"quem_age"`
	ProximoPasso string    `json:"proximo_passo"`
	Causa        string    `json:"causa,omitempty"`
	Missao       string    `json:"missao,omitempty"`
	Empresa      string    `json:"empresa,omitempty"`
	Papel        string    `json:"papel,omitempty"`
	Links        []Link    `json:"links"`
	Detalhes     []Detalhe `json:"detalhes"`
	// Em é a data da prova (resultado) ou da observação (ticket, sinal).
	Em *time.Time `json:"em,omitempty"`
}

// FonteProjetada diz de quando é a última observação de uma fonte.
type FonteProjetada struct {
	ID          string     `json:"id"`
	Estado      string     `json:"estado"`
	Causa       string     `json:"causa,omitempty"`
	ObservadaEm *time.Time `json:"observada_em,omitempty"`
	Via         string     `json:"via,omitempty"`
	Autor       string     `json:"autor,omitempty"`
}

// ResumoProjetado é a síntese publicada e o quanto ela ficou para trás.
type ResumoProjetado struct {
	Texto          string    `json:"texto"`
	Autor          string    `json:"autor"`
	Revisao        int64     `json:"revisao"`
	Em             time.Time `json:"em"`
	Desatualizado  bool      `json:"desatualizado"`
	RevisoesDepois int64     `json:"revisoes_depois"`
}

// Papel é uma linha do catálogo de papéis, com os bots que o cobrem hoje.
type Papel struct {
	ID               string   `json:"id"`
	Nome             string   `json:"nome"`
	Responsabilidade string   `json:"responsabilidade"`
	NaoFaz           string   `json:"nao_faz"`
	Bots             []string `json:"bots"`
}

// Projecao é o documento único de leitura, calculado de um Estado. As listas
// nunca são nulas. Itens é o índice de tudo; as seções repetem os mesmos itens.
type Projecao struct {
	Revisao    int64            `json:"revisao"`
	GeradoEm   time.Time        `json:"gerado_em"`
	Fontes     []FonteProjetada `json:"fontes"`
	Resumo     *ResumoProjetado `json:"resumo,omitempty"`
	Atencao    []Item           `json:"atencao"`
	Andamento  []Item           `json:"andamento"`
	Espera     []Item           `json:"espera"`
	Fila       []Item           `json:"fila"`
	Triagem    []Item           `json:"triagem"`
	Resultados []Item           `json:"resultados"`
	Casos      []Item           `json:"casos"`
	Tickets    []Item           `json:"tickets"`
	Entregas   []Item           `json:"entregas"`
	Bots       []Item           `json:"bots"`
	Rotinas    []Item           `json:"rotinas"`
	Sinais     []Item           `json:"sinais"`
	Papeis     []Papel          `json:"papeis"`
	Itens      []Item           `json:"itens"`
}

// catalogoPapeis é o catálogo fixo de papéis. Papel não é processo: poucos
// bots podem cobrir vários.
var catalogoPapeis = []Papel{
	{ID: "gengar", Nome: "Gengar", Responsabilidade: "prioriza, define entregas, coordena e leva decisões à pessoa", NaoFaz: "ser executor e único vigia de todas as frentes"},
	{ID: "haunter", Nome: "Haunter", Responsabilidade: "responde pela missão e aceita entregas contra o pronto", NaoFaz: "esconder bloqueios ou substituir aprovação humana"},
	{ID: "atendimento", Nome: "Bot de atendimento", Responsabilidade: "analisa o caso e prepara a próxima ação e a orientação", NaoFaz: "contatar ou encerrar atendimento sem autorização"},
	{ID: "desenvolvimento", Nome: "Bot de desenvolvimento", Responsabilidade: "executa a fatia aprovada e apresenta resultado e prova", NaoFaz: "aprovar o próprio trabalho ou mergear"},
	{ID: "revisao", Nome: "Bot de revisão/homologação", Responsabilidade: "confere fonte e critérios e prende o parecer ao HEAD testado", NaoFaz: "declarar resultado só pelo relatório do autor"},
	{ID: "supervisao", Nome: "Bot de supervisão", Responsabilidade: "detecta bloqueio e espera sem dono, cobra com limite e escalada", NaoFaz: "virar gerente genérico, implementar ou fazer merge"},
	{ID: "qualidade", Nome: "Bot de qualidade dos bots", Responsabilidade: "revisa papéis e comportamento, propõe melhoria e verifica a aplicação", NaoFaz: "autoeditar escopo, modelo ou permissões de outros bots"},
	{ID: "ambiente", Nome: "Bot de ambiente/adapters", Responsabilidade: "investiga falha de ferramenta e divergência de integração", NaoFaz: "contornar permissões ou mexer em produção por conta própria"},
}

// ChaveItem monta a chave de um item: tipo e ID.
func ChaveItem(tipo, id string) string { return tipo + ":" + id }

// Item devolve o item pela chave ("tipo:id") ou pelo ID. ID que existe em mais
// de um tipo não devolve nada: é preciso dizer o tipo.
func (p Projecao) Item(ref string) (Item, bool) {
	var achado Item
	n := 0
	for _, it := range p.Itens {
		if it.Chave == ref {
			return it, true
		}
		if it.ID == ref {
			achado = it
			n++
		}
	}
	return achado, n == 1
}

// SemFonte é a projeção de quando não há o que ler (banco ausente ou
// ilegível): vazia e com a fonte marcada ausente, nunca um estado verde.
func SemFonte(agora time.Time, causa string) Projecao {
	p := Projetar(estadoVazio(), agora)
	p.Fontes = []FonteProjetada{{ID: "ecossistema", Estado: FonteAusente, Causa: causa}}
	return p
}

// novoItem cria um item com as listas prontas.
func novoItem(tipo, id, titulo, estado string) Item {
	return Item{Chave: ChaveItem(tipo, id), ID: id, Tipo: tipo, Titulo: titulo, Estado: estado, Links: []Link{}, Detalhes: []Detalhe{}}
}

// ptr copia a data para um ponteiro; data zero vira nil.
func ptr(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// chavesOrdenadas devolve as chaves de um mapa em ordem.
func chavesOrdenadas[V any](m map[string]V) []string {
	chaves := make([]string, 0, len(m))
	for k := range m {
		chaves = append(chaves, k)
	}
	sort.Strings(chaves)
	return chaves
}

// Projetar calcula a leitura única do estado na hora dada. É pura: não toca
// disco, rede nem o estado recebido. A hora é a do relógio de quem lê.
func Projetar(e Estado, agora time.Time) Projecao {
	p := Projecao{Revisao: e.Revisao, GeradoEm: agora, Fontes: []FonteProjetada{}, Atencao: []Item{}, Andamento: []Item{},
		Espera: []Item{}, Fila: []Item{}, Triagem: []Item{}, Resultados: []Item{}, Casos: []Item{}, Tickets: []Item{},
		Entregas: []Item{}, Bots: []Item{}, Rotinas: []Item{}, Sinais: []Item{}, Papeis: []Papel{}, Itens: []Item{}}

	for _, id := range chavesOrdenadas(e.Fontes) {
		f := e.Fontes[id]
		fp := FonteProjetada{ID: id, Estado: FonteAtual, ObservadaEm: ptr(f.ObservadaEm), Via: f.Via, Autor: f.Autor}
		if agora.Sub(f.ObservadaEm) > ValidadeFonte {
			fp.Estado, fp.Causa = FonteAntiga, "última observação em "+f.ObservadaEm.Format(time.RFC3339)
		}
		p.Fontes = append(p.Fontes, fp)
	}
	if len(p.Fontes) == 0 {
		p.Fontes = append(p.Fontes, FonteProjetada{ID: "tickets", Estado: FonteAusente, Causa: "nenhuma fonte de tickets foi observada"})
	}
	if r := e.Resumo; r != nil {
		p.Resumo = &ResumoProjetado{Texto: r.Texto, Autor: r.Autor, Revisao: r.Revisao, Em: r.Em,
			Desatualizado: e.Revisao > r.Revisao, RevisoesDepois: e.Revisao - r.Revisao}
	}

	// Ações: cada uma cai em no máximo uma seção.
	acoes := make([]Acao, 0, len(e.Acoes))
	for _, a := range e.Acoes {
		acoes = append(acoes, a)
	}
	sort.Slice(acoes, func(i, j int) bool { return antes(acoes[i], acoes[j]) })
	for _, a := range acoes {
		it := itemDeAcao(e, a, agora)
		switch it.Secao {
		case SecaoAtencao:
			p.Atencao = append(p.Atencao, it)
		case SecaoAndamento:
			p.Andamento = append(p.Andamento, it)
		case SecaoEspera:
			p.Espera = append(p.Espera, it)
		case SecaoFila:
			p.Fila = append(p.Fila, it)
		case SecaoTriagem:
			p.Triagem = append(p.Triagem, it)
		case SecaoResultados:
			p.Resultados = append(p.Resultados, it)
		}
		p.Itens = append(p.Itens, it)
	}
	porID := func(l []Item) { sort.SliceStable(l, func(i, j int) bool { return l[i].Chave < l[j].Chave }) }
	porID(p.Andamento)
	porID(p.Triagem)
	sort.SliceStable(p.Resultados, func(i, j int) bool {
		x, y := p.Resultados[i], p.Resultados[j]
		switch {
		case x.Em == nil || y.Em == nil:
			return x.Em != nil && y.Em == nil
		case !x.Em.Equal(*y.Em):
			return x.Em.After(*y.Em)
		}
		return x.Chave < y.Chave
	})

	for _, id := range chavesOrdenadas(e.Casos) {
		it := itemDeCaso(e, e.Casos[id])
		p.Casos = append(p.Casos, it)
		p.Itens = append(p.Itens, it)
	}
	for _, id := range chavesOrdenadas(e.Tickets) {
		it := itemDeTicket(e, e.Tickets[id], agora)
		p.Tickets = append(p.Tickets, it)
		p.Itens = append(p.Itens, it)
	}
	for _, id := range chavesOrdenadas(e.Objetivos) {
		it := itemDeEntrega(e, e.Objetivos[id])
		p.Entregas = append(p.Entregas, it)
		p.Itens = append(p.Itens, it)
	}
	for _, id := range chavesOrdenadas(e.Bots) {
		it := itemDeBot(e, e.Bots[id], agora)
		p.Bots = append(p.Bots, it)
		p.Itens = append(p.Itens, it)
	}
	for _, id := range chavesOrdenadas(e.Propostas) {
		pr := e.Propostas[id]
		it := itemDeProposta(e, pr)
		switch it.Secao {
		case SecaoAtencao:
			p.Atencao = append(p.Atencao, it)
		case SecaoTriagem:
			p.Triagem = append(p.Triagem, it)
		}
		p.Itens = append(p.Itens, it)
	}
	for _, id := range chavesOrdenadas(e.Rotinas) {
		r := e.Rotinas[id]
		it := novoItem(TipoRotina, id, r.Titulo, RotinaDesabilitada)
		it.QuemAge, it.ProximoPasso = AtorHumano, "nenhum: rotinas ficam declaradas, sem agendador nem execução"
		it.Detalhes = append(it.Detalhes, Detalhe{Rotulo: "descrição", Valor: r.Descricao}, Detalhe{Rotulo: "cadência declarada", Valor: r.Cadencia})
		p.Rotinas = append(p.Rotinas, it)
		p.Itens = append(p.Itens, it)
	}
	for _, s := range Sinais(e, agora) {
		it := novoItem(TipoSinal, s.Chave, s.Texto, SinalNovo)
		it.QuemAge, it.ProximoPasso = "supervisao", "registrar em "+CmdSupervisaoVerificar
		it.Detalhes = append(it.Detalhes, Detalhe{Rotulo: "alvo", Valor: s.Alvo, Estado: s.Tipo})
		if al, ok := e.Alertas[s.Chave]; ok && !al.Resolvido {
			it.Estado, it.Em = SinalAvisado, ptr(al.Desde)
			it.ProximoPasso = "resolver a causa; a supervisão cala até o próximo intervalo"
			it.Detalhes = append(it.Detalhes, Detalhe{Rotulo: "avisos", Valor: fmt.Sprint(al.Avisos), Em: ptr(al.UltimoAviso)})
			if al.Escalado {
				it.Estado, it.Secao, it.QuemAge = SinalEscalado, SecaoAtencao, AtorHumano
				it.ProximoPasso = "decidir o que fazer: o alerta escalou depois de " + fmt.Sprint(al.Avisos) + " avisos"
			}
		}
		if it.Secao == SecaoAtencao {
			p.Atencao = append(p.Atencao, it)
		} else {
			p.Sinais = append(p.Sinais, it)
		}
		p.Itens = append(p.Itens, it)
	}
	for _, papel := range catalogoPapeis {
		papel.Bots = []string{}
		for _, id := range chavesOrdenadas(e.Bots) {
			if e.Bots[id].Papel == papel.ID {
				papel.Bots = append(papel.Bots, id)
			}
		}
		p.Papeis = append(p.Papeis, papel)
	}
	sort.SliceStable(p.Itens, func(i, j int) bool { return p.Itens[i].Chave < p.Itens[j].Chave })
	return p
}

// tentativaVivaDe devolve a tentativa viva da ação, se houver.
func tentativaVivaDe(e Estado, acao string) (Tentativa, bool) {
	for _, id := range chavesOrdenadas(e.Tentativas) {
		if t := e.Tentativas[id]; t.Acao == acao && t.viva() {
			return t, true
		}
	}
	return Tentativa{}, false
}

// provaDaAcao devolve a evidência que concluiu a ação: da tentativa, do ateste
// externo ou da decisão do gate.
func provaDaAcao(e Estado, a Acao) (Detalhe, bool) {
	if ent, ok := e.Entregas[a.ID]; ok {
		return Detalhe{Rotulo: "evidência", Valor: fmt.Sprintf("rank %d por %s, HEAD %s", ent.Evidencia.Rank, ent.Evidencia.Autor, ent.Head),
			Referencia: ent.Evidencia.Referencia, Em: ptr(ent.Evidencia.Em)}, true
	}
	if ev, ok := e.Atestes[a.ID]; ok {
		return Detalhe{Rotulo: "ateste", Valor: fmt.Sprintf("rank %d por %s", ev.Rank, ev.Autor), Referencia: ev.Referencia, Em: ptr(ev.Em)}, true
	}
	for _, g := range e.Objetivos[a.Objetivo].Gates {
		if g.Acao == a.ID && g.Decisao == GateAprovado {
			return Detalhe{Rotulo: "decisão do gate", Valor: g.Humano + ": " + g.Motivo, Estado: g.Decisao, Referencia: "HEAD " + g.Head, Em: ptr(g.Em)}, true
		}
	}
	return Detalhe{}, false
}

// itemDeAcao classifica a ação: seção, quem age, próximo passo e causa.
func itemDeAcao(e Estado, a Acao, agora time.Time) Item {
	it := novoItem(TipoAcao, a.ID, a.Resumo, a.Estado)
	it.Missao, it.QuemAge = a.Missao, a.Ator
	if a.Bot != "" {
		it.QuemAge, it.Papel = a.Bot, e.Bots[a.Bot].Papel
	}
	if a.Caso != "" {
		it.Links = append(it.Links, Link{Tipo: LinkCaso, Ref: a.Caso})
		it.Empresa = e.Casos[a.Caso].Empresa
	}
	if a.Objetivo != "" {
		it.Links = append(it.Links, Link{Tipo: LinkEntrega, Ref: a.Objetivo})
		if it.Empresa == "" {
			it.Empresa = e.Objetivos[a.Objetivo].Empresa
		}
	}
	for _, d := range a.Dependencias {
		it.Detalhes = append(it.Detalhes, Detalhe{Rotulo: "depende de", Valor: d, Estado: e.Acoes[d].Estado})
	}
	if c := a.Condicao; c != nil {
		d := Detalhe{Rotulo: "condição", Valor: c.Descricao, Estado: "não comprovada"}
		if comprovada(c, agora) {
			d.Estado, d.Referencia, d.Em = "comprovada", c.Prova.Referencia, ptr(c.Prova.Em)
		}
		it.Detalhes = append(it.Detalhes, d)
	}
	if a.Comunicador != "" {
		it.Detalhes = append(it.Detalhes, Detalhe{Rotulo: "comunicador", Valor: a.Comunicador})
	}
	if a.Revisa != nil {
		it.Detalhes = append(it.Detalhes, Detalhe{Rotulo: "revisa", Valor: a.Revisa.Entrega, Referencia: "HEAD " + a.Revisa.Head})
	}
	if a.Prazo != nil {
		it.Detalhes = append(it.Detalhes, Detalhe{Rotulo: "prazo", Valor: a.Prazo.Format(time.RFC3339), Em: a.Prazo})
	}

	switch a.Estado {
	case AcaoConcluida:
		it.Secao, it.ProximoPasso = SecaoResultados, "nenhum: concluída com prova"
		if d, ok := provaDaAcao(e, a); ok {
			it.Detalhes = append(it.Detalhes, d)
			it.Em = d.Em
		} else {
			it.Causa = "concluída sem prova registrada"
		}
	case AcaoCancelada:
		it.ProximoPasso = "nenhum: cancelada"
	case AcaoReconciliar:
		it.Secao, it.QuemAge = SecaoTriagem, AtorHumano
		it.Causa = "lease vencido com efeito externo sem encerramento conferido"
		it.ProximoPasso = "reconciliar o efeito com prova; nada é disparado de novo sozinho"
	case AcaoReivindicada:
		t, viva := tentativaVivaDe(e, a.ID)
		switch {
		case !viva:
			it.Secao, it.QuemAge = SecaoTriagem, AtorHumano
			it.Causa, it.ProximoPasso = "reivindicada sem tentativa viva", "conferir o estado da ação"
		case t.Estado == TentativaAtiva && !agora.After(t.LeaseAte):
			it.Secao, it.ProximoPasso = SecaoAndamento, "concluir com evidência ou renovar o lease"
			it.Detalhes = append(it.Detalhes, Detalhe{Rotulo: "tentativa", Valor: t.ID, Estado: t.Estado, Em: ptr(t.LeaseAte)})
		default:
			it.Secao, it.QuemAge = SecaoTriagem, AtorHumano
			it.Causa = "lease da tentativa " + t.ID + " venceu em " + t.LeaseAte.Format(time.RFC3339)
			it.ProximoPasso = "registrar a expiração com " + CmdTentativaExpirar
		}
	default: // aberta
		motivo := retencao(e, a, agora)
		switch {
		case motivo != "":
			it.Secao, it.Causa, it.ProximoPasso = SecaoEspera, motivo, "aguardar: "+motivo
			if motivo == MotivoCondicao {
				it.ProximoPasso = "comprovar a condição com " + CmdCondicaoComprovar
			}
		case a.Ator == AtorHumano:
			it.Secao, it.ProximoPasso = SecaoAtencao, "atestar a conclusão com "+CmdAcaoAtestar
			if a.Gate {
				it.ProximoPasso = "decidir o gate com " + CmdGateDecidir
				if ok, causa := RevisaoValida(e, a.Objetivo); !ok {
					it.Causa = "aprovar exige revisão independente no HEAD atual: " + causa
				}
			}
		case externo(a.Ator):
			it.Secao, it.ProximoPasso = SecaoEspera, "aguardar "+a.Ator+" e atestar a resposta com "+CmdAcaoAtestar
			it.Causa = "espera externa"
			if a.Prazo != nil && a.Prazo.Before(agora) {
				it.Causa = "espera externa com prazo vencido"
			}
		case a.Bot == "":
			it.Secao, it.QuemAge = SecaoTriagem, AtorHumano
			it.Causa, it.ProximoPasso = "ação nossa sem bot", "atribuir bot com "+CmdAcaoSalvar
		case !e.Bots[a.Bot].Habilitado:
			it.Secao, it.Causa, it.ProximoPasso = SecaoTriagem, "bot "+a.Bot+" desabilitado", "atribuir outro bot ou propor a reabilitação"
		case !acaoPermitida(e.Bots[a.Bot], a):
			_, causa := politicaAcao(e.Bots[a.Bot], a)
			it.Secao, it.QuemAge, it.Causa = SecaoTriagem, AtorHumano, causa
			it.ProximoPasso = "atribuir bot com as ferramentas e o escopo requeridos, ou propor mudança de perfil"
		default:
			it.Secao, it.ProximoPasso = SecaoFila, "bot "+a.Bot+" reivindica com "+CmdTentativaClaim
			if estado, causa := EstadoPerfil(e.Bots[a.Bot], agora); estado != PerfilConforme {
				it.Causa, it.ProximoPasso = "perfil do bot "+estado+": "+causa, "conferir o perfil do bot no adapter antes do claim"
			}
		}
	}
	return it
}

// itemDeCaso resume o caso, os tickets e as ações vivas dele.
func itemDeCaso(e Estado, c Caso) Item {
	it := novoItem(TipoCaso, c.ID, c.Titulo, c.Estado)
	it.Missao, it.Empresa, it.QuemAge = c.Missao, c.Empresa, AtorHumano
	vivas := 0
	for _, id := range chavesOrdenadas(e.Acoes) {
		if a := e.Acoes[id]; acaoViva(a) && (a.Caso == c.ID || entregaDoCaso(e, a.Objetivo, c.ID)) {
			vivas++
		}
	}
	switch {
	case c.Estado == CasoAgrupado:
		it.Causa, it.ProximoPasso = "agrupado em "+c.AgrupadoEm, "acompanhar pelo caso "+c.AgrupadoEm
		it.Links = append(it.Links, Link{Tipo: LinkCaso, Ref: c.AgrupadoEm})
	case c.Estado == CasoEncerrado:
		it.ProximoPasso = "nenhum: encerrado por decisão de " + c.Encerramento.Humano
		it.Em = ptr(c.Encerramento.Em)
	case vivas > 0:
		it.ProximoPasso = fmt.Sprintf("acompanhar %d ações em aberto", vivas)
	default:
		it.ProximoPasso = "encerrar por decisão humana com " + CmdCasoEncerrar + ", ou abrir a próxima ação"
	}
	for _, t := range c.Tickets {
		tk := e.Tickets[t]
		it.Links = append(it.Links, Link{Tipo: LinkTicket, Ref: t})
		it.Detalhes = append(it.Detalhes, Detalhe{Rotulo: "ticket", Valor: tk.Portal + " " + tk.Numero + ": " + tk.Titulo, Estado: tk.Situacao, Em: ptr(tk.ObservadoEm)})
	}
	for _, id := range chavesOrdenadas(e.Objetivos) {
		if entregaDoCaso(e, id, c.ID) {
			it.Links = append(it.Links, Link{Tipo: LinkEntrega, Ref: id})
		}
	}
	for _, g := range c.Agrupamentos {
		it.Detalhes = append(it.Detalhes, Detalhe{Rotulo: "agrupamento", Valor: fmt.Sprintf("%v por %s: %s", g.Origens, g.Decisao.Humano, g.Decisao.Motivo),
			Referencia: g.Proposta.Referencia, Em: ptr(g.Decisao.Em)})
	}
	return it
}

// itemDeTicket mostra a última observação revisada e a idade da fonte.
func itemDeTicket(e Estado, tk Ticket, agora time.Time) Item {
	it := novoItem(TipoTicket, tk.ID, tk.Titulo, tk.Situacao)
	it.Empresa, it.Missao, it.Em = tk.Empresa, e.Casos[tk.Caso].Missao, ptr(tk.ObservadoEm)
	it.QuemAge, it.ProximoPasso = AtorHumano, "acompanhar pelo caso "+tk.Caso
	if agora.Sub(tk.ObservadoEm) > ValidadeFonte {
		it.Causa = "observação antiga: " + tk.ObservadoEm.Format(time.RFC3339)
		it.ProximoPasso = "importar uma observação nova de " + tk.Fonte
	}
	it.Links = append(append(it.Links, Link{Tipo: LinkCaso, Ref: tk.Caso}), tk.Links...)
	it.Detalhes = append(it.Detalhes,
		Detalhe{Rotulo: "origem", Valor: tk.Fonte + " / " + tk.Portal + " / " + tk.Numero},
		Detalhe{Rotulo: "etapa", Valor: tk.Etapa},
		Detalhe{Rotulo: "entrada", Valor: tk.Via + " por " + tk.Autor, Em: ptr(tk.ObservadoEm)})
	return it
}

// itemDeEntrega calcula o estado da entrega: critérios, revisão e gate no HEAD.
func itemDeEntrega(e Estado, o Entrega) Item {
	it := novoItem(TipoEntrega, o.ID, o.Titulo, EntregaEmAndamento)
	it.Missao, it.Empresa, it.QuemAge = o.Missao, o.Empresa, AtorHumano
	it.Detalhes = append(it.Detalhes, Detalhe{Rotulo: "meta", Valor: o.Meta, Referencia: "HEAD " + o.Head})
	for _, c := range o.Casos {
		it.Links = append(it.Links, Link{Tipo: LinkCaso, Ref: c})
		if it.Empresa == "" {
			it.Empresa = e.Casos[c].Empresa
		}
	}
	pendente, insuficiente := "", ""
	for _, c := range o.Criterios {
		estado, causa := EstadoCriterio(e, o.ID, c.ID)
		d := Detalhe{Rotulo: "critério " + c.ID, Valor: c.Descricao, Estado: estado, Causa: causa}
		if c.Atestado != nil {
			obs := e.Observacoes[c.Atestado.Evidencia]
			d.Referencia, d.Em = obs.Referencia, ptr(obs.Em)
		}
		it.Detalhes = append(it.Detalhes, d)
		switch {
		case estado == CriterioInsuficiente && insuficiente == "":
			insuficiente = c.ID + ": " + causa
		case estado == CriterioPendente && pendente == "":
			pendente = c.ID
		}
	}
	revisada, causaRevisao := RevisaoValida(e, o.ID)
	it.Detalhes = append(it.Detalhes, Detalhe{Rotulo: "revisão independente", Valor: "HEAD " + o.Head, Estado: map[bool]string{true: "válida", false: "insuficiente"}[revisada], Causa: causaRevisao})
	for _, p := range o.Pareceres {
		it.Detalhes = append(it.Detalhes, Detalhe{Rotulo: "parecer", Valor: p.Revisor.Identidade + " sobre o HEAD " + p.Head, Estado: p.Parecer, Referencia: p.Referencia, Em: ptr(p.Em)})
	}
	aprovada := false
	for _, g := range o.Gates {
		it.Detalhes = append(it.Detalhes, Detalhe{Rotulo: "gate", Valor: g.Humano + ": " + g.Motivo, Estado: g.Decisao, Referencia: "HEAD " + g.Head, Em: ptr(g.Em)})
		if g.Head == o.Head {
			aprovada = g.Decisao == GateAprovado
		}
	}
	for _, m := range o.Marcos {
		it.Detalhes = append(it.Detalhes, Detalhe{Rotulo: "marco " + m.Tipo, Valor: "HEAD " + m.Head + "; não conclui entrega nem caso", Referencia: m.Referencia, Em: ptr(m.Em)})
	}
	for _, id := range chavesOrdenadas(e.Observacoes) {
		if obs := e.Observacoes[id]; obs.Entrega == o.ID {
			it.Detalhes = append(it.Detalhes, Detalhe{Rotulo: "evidência " + obs.ID, Valor: fmt.Sprintf("critério %s, rank %d por %s", obs.Criterio, obs.Rank, obs.Autor),
				Estado: obs.Resultado, Referencia: obs.Referencia, Em: ptr(obs.Em)})
		}
	}
	switch {
	case insuficiente != "":
		it.Estado, it.Causa, it.ProximoPasso = EntregaInsuficiente, "critério "+insuficiente, "registrar prova nova e atestar o critério"
	case !revisada && len(o.Pareceres) > 0:
		it.Estado, it.Causa, it.ProximoPasso = EntregaInsuficiente, causaRevisao, "revisão independente no HEAD atual"
	case !revisada:
		it.Causa, it.ProximoPasso = causaRevisao, "concluir a revisão independente e registrar o parecer"
	case !aprovada:
		it.Causa, it.ProximoPasso = "sem decisão humana aprovada no HEAD atual", "decidir o gate com "+CmdGateDecidir
	case pendente != "":
		it.Causa, it.ProximoPasso = "critério "+pendente+" sem prova atestada", "registrar a prova e atestar com "+CmdCriterioAtestar
	default:
		it.Estado = EntregaCriteriosAtendidos
		it.ProximoPasso = "encerrar os casos por decisão humana; critérios atendidos não encerram nada sozinhos"
	}
	return it
}

// itemDeBot mostra o perfil declarado contra o aplicado e a auditoria.
func itemDeBot(e Estado, b Bot, agora time.Time) Item {
	estado, causa := EstadoPerfil(b, agora)
	it := novoItem(TipoBot, b.ID, b.ID, estado)
	it.Papel, it.Missao, it.Causa, it.QuemAge = b.Papel, b.Missao, causa, AtorHumano
	it.ProximoPasso = "conferir o perfil no adapter; declarado não é aplicado"
	switch {
	case !b.Habilitado:
		it.Estado, it.Causa, it.ProximoPasso = "desabilitado", "bot desabilitado", "reabilitar só por proposta aprovada"
	case estado == PerfilConforme:
		it.QuemAge, it.ProximoPasso = b.ID, "nenhum: perfil conferido até "+b.PerfilAplicado.ValidaAte.Format(time.RFC3339)
	}
	it.Detalhes = append(it.Detalhes, Detalhe{Rotulo: "perfil declarado", Valor: fmt.Sprintf("versão %d, %d ferramentas", b.PerfilDeclarado.Versao, len(b.PerfilDeclarado.Ferramentas)),
		Referencia: HashPerfil(b.PerfilDeclarado)})
	if p := b.PerfilAplicado; p != nil {
		it.Detalhes = append(it.Detalhes, Detalhe{Rotulo: "perfil aplicado", Valor: fmt.Sprintf("versão %d, %s", p.Versao, p.Resumo), Estado: estado,
			Causa: p.Divergencia, Referencia: p.Fonte, Em: ptr(p.ConferidoEm)})
	}
	it.Detalhes = append(it.Detalhes, Detalhe{Rotulo: "capacidade", Valor: fmt.Sprint(b.Capacidade)})
	for _, a := range Auditoria(e, b.ID, agora).Achados {
		it.Detalhes = append(it.Detalhes, Detalhe{Rotulo: "auditoria", Valor: a.Texto, Estado: a.Tipo, Referencia: a.Referencia, Em: ptr(a.Em)})
	}
	return it
}

// itemDeProposta mostra a proposta e o que falta para a decisão.
func itemDeProposta(e Estado, p PropostaPerfil) Item {
	it := novoItem(TipoProposta, p.ID, "mudança do bot "+p.Bot, p.Estado)
	it.QuemAge, it.Causa, it.Em = AtorHumano, p.Causa, ptr(p.Em)
	it.Links = append(it.Links, Link{Tipo: TipoBot, Ref: p.Bot})
	it.Detalhes = append(it.Detalhes, Detalhe{Rotulo: "rollback", Valor: p.Rollback}, Detalhe{Rotulo: "proponente", Valor: p.Proponente, Em: ptr(p.Em)})
	for _, id := range chavesOrdenadas(e.Avaliacoes) {
		if av := e.Avaliacoes[id]; av.Proposta == p.ID {
			it.Detalhes = append(it.Detalhes, Detalhe{Rotulo: "avaliação sintética", Valor: fmt.Sprintf("%d cenários sobre a política, sem rede", len(av.Resultados)),
				Estado: av.Veredito, Causa: fmt.Sprintf("campos não observados: %v", av.NaoObservado), Referencia: av.Prova, Em: ptr(av.Em)})
		}
	}
	switch {
	case p.Estado != PropostaAberta:
		it.ProximoPasso = "nenhum: " + p.Estado + " por " + p.Decisao.Humano
		if p.Estado == PropostaAprovada {
			it.ProximoPasso = "conferir no adapter a versão " + fmt.Sprint(p.Versao) + " declarada"
		}
	case baseDe(e.Bots[p.Bot]) != p.Base:
		it.Secao, it.ProximoPasso = SecaoTriagem, "propor de novo: a configuração do bot mudou desde a proposta"
	case avaliacaoConforme(e, p):
		it.Secao, it.ProximoPasso = SecaoAtencao, "aprovar ou recusar com "+CmdPerfilAprovar
	case avaliacaoDecidivel(e, p):
		it.Secao, it.ProximoPasso = SecaoAtencao, "reconhecer o limite da avaliação antes de aprovar, ou recusar com "+CmdPerfilAprovar
	default:
		it.Secao, it.ProximoPasso = SecaoTriagem, "rodar a avaliação sintética com "+CmdAvaliacaoRegistrar
	}
	return it
}
