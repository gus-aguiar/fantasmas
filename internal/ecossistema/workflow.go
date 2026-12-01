package ecossistema

import (
	"fmt"
	"reflect"
	"time"
)

// Escopos de um critério: o que a prova precisa ter em comum com ele.
const (
	EscopoHead     = "head"     // a prova é do HEAD alvo da entrega
	EscopoAmbiente = "ambiente" // a prova é do ambiente do critério
	EscopoEmpresa  = "empresa"  // a prova é da empresa do critério
)

// Resultados de uma observação.
const (
	ResultadoSucesso = "sucesso"
	ResultadoFalha   = "falha"
)

// Estados calculados de um critério. Insuficiente: havia ateste, mas a prova
// deixou de servir (outro HEAD, ou falha mais nova no mesmo fato e escopo).
const (
	CriterioPendente     = "pendente"
	CriterioAtendido     = "atendido"
	CriterioInsuficiente = "insuficiente"
)

// Pareceres de revisão e decisões de gate.
const (
	ParecerAprovado  = "aprovado"
	ParecerReprovado = "reprovado"
	GateAprovado     = "aprovado"
	GateRecusado     = "recusado"
)

// MarcoCodigoMesclado registra que o merge foi observado. É marco: não atende
// critério, não conclui entrega e não encerra caso.
const MarcoCodigoMesclado = "code_merged"

// AtesteCriterio aponta a observação que sustenta o critério e quem atestou.
type AtesteCriterio struct {
	Evidencia string    `json:"evidencia"`
	Por       string    `json:"por"`
	Em        time.Time `json:"em"`
}

// Criterio é uma condição de pronto da entrega. Fato nomeia o que se observa;
// Escopo diz o que a prova precisa ter em comum (HEAD, ambiente ou empresa).
type Criterio struct {
	ID        string          `json:"id"`
	Descricao string          `json:"descricao"`
	Fato      string          `json:"fato"`
	Escopo    string          `json:"escopo"`
	Ambiente  string          `json:"ambiente,omitempty"`
	Empresa   string          `json:"empresa,omitempty"`
	Atestado  *AtesteCriterio `json:"atestado,omitempty"`
}

// Parecer é o resultado de uma revisão independente, preso ao HEAD revisado.
type Parecer struct {
	Acao       string    `json:"acao"`
	Head       string    `json:"head"`
	Parecer    string    `json:"parecer"`
	Revisor    Autoria   `json:"revisor"`
	Autor      Autoria   `json:"autor"`
	Referencia string    `json:"referencia"`
	Em         time.Time `json:"em"`
}

// DecisaoGate é o ateste humano de um gate sobre a entrega num HEAD.
type DecisaoGate struct {
	Acao    string    `json:"acao"`
	Head    string    `json:"head"`
	Decisao string    `json:"decisao"`
	Humano  string    `json:"humano"`
	Motivo  string    `json:"motivo"`
	Em      time.Time `json:"em"`
}

// Marco é um fato observado na vida da entrega, com a prova.
type Marco struct {
	Tipo       string    `json:"tipo"`
	Head       string    `json:"head"`
	Rank       int       `json:"rank"`
	Referencia string    `json:"referencia"`
	Autor      string    `json:"autor"`
	Em         time.Time `json:"em"`
}

// Entrega é a entrega de negócio: meta, critérios e HEAD alvo, ligada a casos
// (N:N). Fica em Estado.Objetivos; Estado.Entregas é o registro técnico por ação.
type Entrega struct {
	ID      string   `json:"id"`
	Titulo  string   `json:"titulo"`
	Meta    string   `json:"meta"`
	Missao  string   `json:"missao,omitempty"`
	Empresa string   `json:"empresa,omitempty"`
	Casos   []string `json:"casos,omitempty"`
	Head    string   `json:"head"`
	// Implementacao é a ação que implementa a entrega: só o parecer de uma
	// revisão dessa ação vale para a entrega inteira.
	Implementacao string        `json:"implementacao,omitempty"`
	Criterios     []Criterio    `json:"criterios"`
	Pareceres     []Parecer     `json:"pareceres,omitempty"`
	Gates         []DecisaoGate `json:"gates,omitempty"`
	Marcos        []Marco       `json:"marcos,omitempty"`
	Revisao       int64         `json:"revisao"`
}

// Observacao é uma evidência registrada sobre um critério: resultado, rank,
// escopo observado (HEAD, ambiente, empresa), onde conferir, quem e quando.
type Observacao struct {
	ID        string `json:"id"`
	Entrega   string `json:"entrega"`
	Criterio  string `json:"criterio"`
	Resultado string `json:"resultado"`
	Rank      int    `json:"rank"`
	Head      string `json:"head,omitempty"`
	Ambiente  string `json:"ambiente,omitempty"`
	Empresa   string `json:"empresa,omitempty"`
	// HeadDaEntrega é o HEAD da entrega quando a observação foi registrada.
	// Vale como o HEAD da observação que não informou o próprio: prova de
	// ambiente ou empresa sem HEAD é do código que a entrega tinha então.
	HeadDaEntrega string    `json:"head_da_entrega,omitempty"`
	Referencia    string    `json:"referencia"`
	Autor         string    `json:"autor"`
	Em            time.Time `json:"em"`
	RegistradaEm  time.Time `json:"registrada_em"`
}

// DadosEvidenciaRegistrar registra uma observação sobre um critério.
type DadosEvidenciaRegistrar struct {
	ID         string    `json:"id"`
	Entrega    string    `json:"entrega"`
	Criterio   string    `json:"criterio"`
	Resultado  string    `json:"resultado"`
	Rank       int       `json:"rank"`
	Head       string    `json:"head,omitempty"`
	Ambiente   string    `json:"ambiente,omitempty"`
	Empresa    string    `json:"empresa,omitempty"`
	Referencia string    `json:"referencia"`
	Autor      string    `json:"autor"`
	Em         time.Time `json:"em"`
	Agora      time.Time `json:"agora"`
}

// DadosCriterioAtestar promove um critério com uma observação já registrada.
// Revisao é a revisão própria esperada da entrega.
type DadosCriterioAtestar struct {
	Entrega   string    `json:"entrega"`
	Criterio  string    `json:"criterio"`
	Evidencia string    `json:"evidencia"`
	Revisao   int64     `json:"revisao"`
	Agora     time.Time `json:"agora"`
}

// DadosEntregaMarco registra um marco observado da entrega.
type DadosEntregaMarco struct {
	Entrega    string    `json:"entrega"`
	Revisao    int64     `json:"revisao"`
	Marco      string    `json:"marco"`
	Head       string    `json:"head"`
	Rank       int       `json:"rank"`
	Referencia string    `json:"referencia"`
	Autor      string    `json:"autor"`
	Em         time.Time `json:"em"`
	Agora      time.Time `json:"agora"`
}

// DadosRevisaoRegistrar liga à entrega o parecer de uma ação de revisão já
// concluída. Revisao é a revisão própria esperada da entrega.
type DadosRevisaoRegistrar struct {
	Entrega string    `json:"entrega"`
	Revisao int64     `json:"revisao"`
	Acao    string    `json:"acao"`
	Parecer string    `json:"parecer"`
	Agora   time.Time `json:"agora"`
}

// DadosGateDecidir é a decisão de uma pessoa num gate. Revisao é a revisão
// própria esperada da ação do gate; Entrega e Head dizem o alvo decidido.
type DadosGateDecidir struct {
	Acao    string    `json:"acao"`
	Revisao int64     `json:"revisao"`
	Entrega string    `json:"entrega"`
	Head    string    `json:"head"`
	Decisao string    `json:"decisao"`
	Humano  string    `json:"humano"`
	Motivo  string    `json:"motivo"`
	Agora   time.Time `json:"agora"`
}

// DadosAcaoAtestar conclui, com evidência, uma ação externa (HM, órgão,
// cliente) ou humana que não é gate. Não há bot nem tentativa.
type DadosAcaoAtestar struct {
	Acao      string    `json:"acao"`
	Revisao   int64     `json:"revisao"`
	Agora     time.Time `json:"agora"`
	Evidencia Evidencia `json:"evidencia"`
}

// DadosCondicaoComprovar grava a prova da condição de uma ação.
type DadosCondicaoComprovar struct {
	Acao       string    `json:"acao"`
	Revisao    int64     `json:"revisao"`
	Rank       int       `json:"rank"`
	Referencia string    `json:"referencia"`
	Autor      string    `json:"autor"`
	Em         time.Time `json:"em"`
	Agora      time.Time `json:"agora"`
}

// rankDeProva diz se o rank sustenta uma conclusão: sistema, artefato ou
// ateste. Relato do agente nunca sustenta.
func rankDeProva(rank int) bool { return rank >= RankSistema && rank <= RankAteste }

// conferirOrigem exige rank de prova, referência, autor e data não futura.
func conferirOrigem(oQue string, rank int, referencia, autor string, em, agora time.Time) error {
	switch {
	case rank == RankRelato:
		return invalido("%s: relato do agente não serve de prova", oQue)
	case !rankDeProva(rank):
		return invalido("%s: rank %d desconhecido", oQue, rank)
	case referencia == "" || autor == "" || em.IsZero():
		return invalido("%s exige referência, autor e data", oQue)
	case em.After(agora):
		return invalido("%s datada no futuro", oQue)
	}
	return nil
}

// conferirAteste impede que bot conhecido assine ou registre ateste humano.
// A autoria é auditável; ações humanas e decisões exigem ainda a própria pessoa.
func conferirAteste(e Estado, c Comando, rank int, autor string) error {
	if rank == RankAteste {
		for id, b := range e.Bots {
			if autor == id || autor == b.Autoria || c.Autor == id || c.Autor == b.Autoria {
				return invalido("%s: ateste humano não é assinado nem registrado por bot", c.Tipo)
			}
		}
	}
	return nil
}

// criterioDe devolve o critério da entrega e a posição dele.
func criterioDe(o Entrega, id string) (Criterio, int) {
	for i, c := range o.Criterios {
		if c.ID == id {
			return c, i
		}
	}
	return Criterio{}, -1
}

// escopoComparavel diz se a observação fala do mesmo escopo do critério no
// estado atual da entrega. Devolve a causa quando não fala.
func escopoComparavel(o Entrega, c Criterio, obs Observacao) (bool, string) {
	if obs.Head != "" && obs.Head != o.Head {
		return false, fmt.Sprintf("a prova é do HEAD %s e a entrega está no HEAD %s", obs.Head, o.Head)
	}
	if obs.Head == "" && obs.HeadDaEntrega != "" && obs.HeadDaEntrega != o.Head {
		return false, fmt.Sprintf("a prova não informa o HEAD e foi registrada quando a entrega estava no HEAD %s; agora está no HEAD %s", obs.HeadDaEntrega, o.Head)
	}
	switch c.Escopo {
	case EscopoHead:
		if obs.Head == "" {
			return false, "a prova não informa o HEAD"
		}
	case EscopoAmbiente:
		if obs.Ambiente != c.Ambiente {
			return false, fmt.Sprintf("a prova é do ambiente %q e o critério pede %q", obs.Ambiente, c.Ambiente)
		}
	case EscopoEmpresa:
		if obs.Empresa != c.Empresa {
			return false, fmt.Sprintf("a prova é da empresa %q e o critério pede %q", obs.Empresa, c.Empresa)
		}
	}
	return true, ""
}

// falhaPosterior procura uma falha do mesmo fato e escopo observada na mesma
// data ou depois da prova. Recência manda: rank antigo não vence falha nova.
func falhaPosterior(e Estado, o Entrega, c Criterio, prova Observacao) (Observacao, bool) {
	for _, obs := range e.Observacoes {
		outro, _ := criterioDe(o, obs.Criterio)
		if obs.Entrega != o.ID || obs.ID == prova.ID || obs.Resultado != ResultadoFalha || outro.Fato != c.Fato || obs.Em.Before(prova.Em) {
			continue
		}
		if falhaComparavel(o, c, obs) {
			return obs, true
		}
	}
	return Observacao{}, false
}

// falhaComparavel diz se uma falha observada vale contra o critério. Falha é
// conservadora: sem HEAD informado conta contra o HEAD que a entrega tinha ao
// registrá-la, em vez de ser ignorada por falta de HEAD. Falha de outro HEAD
// não derruba a prova do HEAD atual.
func falhaComparavel(o Entrega, c Criterio, obs Observacao) bool {
	head := obs.Head
	if head == "" {
		head = obs.HeadDaEntrega
	}
	if head != "" && head != o.Head {
		return false
	}
	switch c.Escopo {
	case EscopoAmbiente:
		return obs.Ambiente == c.Ambiente
	case EscopoEmpresa:
		return obs.Empresa == c.Empresa
	}
	return true
}

// provaServe diz se a observação sustenta o critério agora, e a causa se não.
func provaServe(e Estado, o Entrega, c Criterio, obs Observacao) (bool, string) {
	switch {
	case obs.Entrega != o.ID || obs.Criterio != c.ID:
		return false, "a prova é de outro critério"
	case obs.Resultado != ResultadoSucesso:
		return false, "a prova registra falha"
	case !rankDeProva(obs.Rank):
		return false, "relato do agente não atende critério"
	}
	if ok, causa := escopoComparavel(o, c, obs); !ok {
		return false, causa
	}
	if f, tem := falhaPosterior(e, o, c, obs); tem {
		return false, fmt.Sprintf("a observação %s registra falha mais recente no mesmo fato e escopo", f.ID)
	}
	return true, ""
}

// EstadoCriterio calcula o estado de um critério e a causa quando não está
// atendido. É a única classificação: clientes não recalculam.
func EstadoCriterio(e Estado, entrega, criterio string) (string, string) {
	o, ok := e.Objetivos[entrega]
	c, i := criterioDe(o, criterio)
	switch {
	case !ok || i < 0:
		return CriterioPendente, "critério desconhecido"
	case c.Atestado == nil:
		return CriterioPendente, "sem prova atestada"
	}
	if serve, causa := provaServe(e, o, c, e.Observacoes[c.Atestado.Evidencia]); !serve {
		return CriterioInsuficiente, causa
	}
	return CriterioAtendido, ""
}

// RevisaoValida diz se a entrega tem parecer aprovado no HEAD atual, sendo ele
// o último parecer desse HEAD. Devolve a causa quando não tem.
func RevisaoValida(e Estado, entrega string) (bool, string) {
	o, ok := e.Objetivos[entrega]
	if !ok {
		return false, "entrega desconhecida"
	}
	var ultimo *Parecer
	for i := range o.Pareceres {
		if o.Pareceres[i].Head == o.Head {
			ultimo = &o.Pareceres[i]
		}
	}
	switch {
	case ultimo == nil && len(o.Pareceres) > 0:
		return false, fmt.Sprintf("os pareceres são de outro HEAD; a entrega está no HEAD %s", o.Head)
	case ultimo == nil:
		return false, "sem parecer de revisão independente"
	case ultimo.Parecer != ParecerAprovado:
		return false, "o último parecer no HEAD atual é " + ultimo.Parecer
	}
	return true, ""
}

// entregaSalvar cria ou edita a entrega de negócio. Pareceres, gates, marcos e
// atestes não entram por aqui e são preservados; critério existente não é
// removido nem alterado. Antes de gate aprovado, mudar o HEAD deixa a prova
// antiga insuficiente; depois dele, outro HEAD exige nova entrega e novo gate.
func entregaSalvar(e *Estado, c Comando) (any, error) {
	var o Entrega
	if err := decodificar(c.Dados, &o); err != nil {
		return nil, err
	}
	if o.ID == "" {
		return nil, invalido("entrega sem ID")
	}
	atual := e.Objetivos[o.ID]
	switch {
	case o.Revisao != atual.Revisao:
		return nil, fmt.Errorf("%w: entrega %s está na revisão %d, esperada %d", ErrRevisao, o.ID, atual.Revisao, o.Revisao)
	case len(o.Pareceres) > 0 || len(o.Gates) > 0 || len(o.Marcos) > 0:
		return nil, invalido("entrega %s: pareceres, gates e marcos entram pelos comandos próprios", o.ID)
	}
	if o.Implementacao != atual.Implementacao && len(atual.Pareceres) > 0 {
		return nil, invalido("entrega %s já tem parecer: a ação de implementação não muda", o.ID)
	}
	if o.Head != atual.Head {
		for _, gate := range atual.Gates {
			if gate.Decisao == GateAprovado {
				return nil, invalido("entrega %s tem gate aprovado: use nova entrega e novo gate para outro HEAD", o.ID)
			}
		}
	}
	for i, cr := range o.Criterios {
		if cr.Atestado != nil {
			return nil, invalido("entrega %s: o critério %s só é atestado por %s", o.ID, cr.ID, CmdCriterioAtestar)
		}
		if antigo, j := criterioDe(atual, cr.ID); j >= 0 {
			o.Criterios[i].Atestado = antigo.Atestado
		}
	}
	for _, antigo := range atual.Criterios {
		novo, i := criterioDe(o, antigo.ID)
		if i < 0 || !reflect.DeepEqual(novo, antigo) {
			return nil, invalido("entrega %s: o critério %s não é removido nem alterado por salvar", o.ID, antigo.ID)
		}
	}
	for _, cid := range o.Casos {
		if caso, ok := e.Casos[cid]; ok && caso.Estado != CasoAberto && !contemTexto(atual.Casos, cid) {
			return nil, invalido("entrega %s: o caso %s está %s e não recebe entrega nova", o.ID, cid, caso.Estado)
		}
	}
	o.Pareceres, o.Gates, o.Marcos = atual.Pareceres, atual.Gates, atual.Marcos
	o.Revisao = atual.Revisao + 1
	e.Objetivos[o.ID] = o
	return ResultadoSalvar{Tipo: "entrega", ID: o.ID, Revisao: o.Revisao}, nil
}

// evidenciaRegistrar guarda uma observação sobre um critério. Registrar não
// atende nada: relato e falha também ficam guardados, para a história aparecer.
func evidenciaRegistrar(e *Estado, c Comando) (any, error) {
	var d DadosEvidenciaRegistrar
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	if err := marcarRelogio(e, d.Agora); err != nil {
		return nil, err
	}
	o, ok := e.Objetivos[d.Entrega]
	_, i := criterioDe(o, d.Criterio)
	_, repetida := e.Observacoes[d.ID]
	switch {
	case d.ID == "" || repetida:
		return nil, invalido("evidência %q sem ID ou já registrada", d.ID)
	case !ok || i < 0:
		return nil, invalido("evidência %s: critério %q da entrega %q desconhecido", d.ID, d.Criterio, d.Entrega)
	case d.Resultado != ResultadoSucesso && d.Resultado != ResultadoFalha:
		return nil, invalido("evidência %s: resultado %q desconhecido", d.ID, d.Resultado)
	case d.Rank < RankSistema || d.Rank > RankRelato:
		return nil, invalido("evidência %s: rank %d desconhecido", d.ID, d.Rank)
	case d.Referencia == "" || d.Autor == "" || d.Em.IsZero():
		return nil, invalido("evidência %s exige referência, autor e data", d.ID)
	case d.Em.After(d.Agora):
		return nil, invalido("evidência %s datada no futuro", d.ID)
	}
	if err := conferirAteste(*e, c, d.Rank, d.Autor); err != nil {
		return nil, err
	}
	e.Observacoes[d.ID] = Observacao{ID: d.ID, Entrega: d.Entrega, Criterio: d.Criterio, Resultado: d.Resultado, Rank: d.Rank,
		Head: d.Head, Ambiente: d.Ambiente, Empresa: d.Empresa, HeadDaEntrega: o.Head, Referencia: d.Referencia, Autor: d.Autor, Em: d.Em, RegistradaEm: d.Agora}
	return ResultadoSalvar{Tipo: "evidencia", ID: d.ID, Revisao: 1}, nil
}

// criterioAtestar promove o critério com uma observação de sucesso, de rank de
// prova, do mesmo escopo e sem falha mais recente no mesmo fato.
func criterioAtestar(e *Estado, c Comando) (any, error) {
	var d DadosCriterioAtestar
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	if err := marcarRelogio(e, d.Agora); err != nil {
		return nil, err
	}
	o, ok := e.Objetivos[d.Entrega]
	cr, i := criterioDe(o, d.Criterio)
	obs, temObs := e.Observacoes[d.Evidencia]
	switch {
	case !ok || i < 0:
		return nil, invalido("critério %q da entrega %q desconhecido", d.Criterio, d.Entrega)
	case d.Revisao != o.Revisao:
		return nil, fmt.Errorf("%w: entrega %s está na revisão %d, esperada %d", ErrRevisao, o.ID, o.Revisao, d.Revisao)
	case !temObs:
		return nil, invalido("evidência %q desconhecida", d.Evidencia)
	}
	if err := conferirAteste(*e, c, obs.Rank, obs.Autor); err != nil {
		return nil, err
	}
	if serve, causa := provaServe(*e, o, cr, obs); !serve {
		return nil, invalido("critério %s da entrega %s não é atendido pela evidência %s: %s", cr.ID, o.ID, obs.ID, causa)
	}
	o.Criterios = append([]Criterio{}, o.Criterios...)
	o.Criterios[i].Atestado = &AtesteCriterio{Evidencia: obs.ID, Por: c.Autor, Em: d.Agora}
	o.Revisao++
	e.Objetivos[o.ID] = o
	return ResultadoSalvar{Tipo: "entrega", ID: o.ID, Revisao: o.Revisao}, nil
}

// entregaMarco registra um marco observado. Não muda critério, ação nem caso.
func entregaMarco(e *Estado, c Comando) (any, error) {
	var d DadosEntregaMarco
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	if err := marcarRelogio(e, d.Agora); err != nil {
		return nil, err
	}
	o, ok := e.Objetivos[d.Entrega]
	switch {
	case !ok:
		return nil, invalido("entrega %q desconhecida", d.Entrega)
	case d.Revisao != o.Revisao:
		return nil, fmt.Errorf("%w: entrega %s está na revisão %d, esperada %d", ErrRevisao, o.ID, o.Revisao, d.Revisao)
	case d.Marco != MarcoCodigoMesclado:
		return nil, invalido("marco %q desconhecido", d.Marco)
	case d.Head == "":
		return nil, invalido("marco %s exige o HEAD observado", d.Marco)
	}
	if err := conferirOrigem("marco "+d.Marco, d.Rank, d.Referencia, d.Autor, d.Em, d.Agora); err != nil {
		return nil, err
	}
	o.Marcos = append(append([]Marco{}, o.Marcos...), Marco{Tipo: d.Marco, Head: d.Head, Rank: d.Rank, Referencia: d.Referencia, Autor: d.Autor, Em: d.Em})
	o.Revisao++
	e.Objetivos[o.ID] = o
	return ResultadoSalvar{Tipo: "entrega", ID: o.ID, Revisao: o.Revisao}, nil
}

// revisaoRegistrar liga à entrega o parecer de uma ação de revisão concluída.
// Autoria e HEAD vêm do registro da tentativa, não de quem comanda: o revisor
// precisa ser independente de quem implementou.
func revisaoRegistrar(e *Estado, c Comando) (any, error) {
	var d DadosRevisaoRegistrar
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	if err := marcarRelogio(e, d.Agora); err != nil {
		return nil, err
	}
	o, ok := e.Objetivos[d.Entrega]
	a, temAcao := e.Acoes[d.Acao]
	switch {
	case !ok:
		return nil, invalido("entrega %q desconhecida", d.Entrega)
	case d.Revisao != o.Revisao:
		return nil, fmt.Errorf("%w: entrega %s está na revisão %d, esperada %d", ErrRevisao, o.ID, o.Revisao, d.Revisao)
	case d.Parecer != ParecerAprovado && d.Parecer != ParecerReprovado:
		return nil, invalido("parecer %q desconhecido", d.Parecer)
	case !temAcao || a.Revisa == nil || a.Objetivo != o.ID:
		return nil, invalido("ação %q não é uma revisão da entrega %s", d.Acao, o.ID)
	case a.Estado != AcaoConcluida:
		return nil, invalido("revisão %s está %s; o parecer só entra depois de concluída", a.ID, a.Estado)
	case e.Acoes[a.Revisa.Entrega].Objetivo != o.ID:
		return nil, invalido("revisão %s mira a ação %s, que não é da entrega %s", a.ID, a.Revisa.Entrega, o.ID)
	case o.Implementacao == "":
		return nil, invalido("entrega %s não declara qual ação a implementa; o parecer não vale para a entrega inteira", o.ID)
	case a.Revisa.Entrega != o.Implementacao:
		return nil, invalido("revisão %s mira a ação %s, mas a implementação da entrega %s é %s", a.ID, a.Revisa.Entrega, o.ID, o.Implementacao)
	}
	feita, temFeita := e.Entregas[a.ID]
	implementada, temImpl := e.Entregas[a.Revisa.Entrega]
	switch {
	case !temFeita || !temImpl:
		return nil, invalido("revisão %s sem registro de autoria da revisão ou do que foi revisado", a.ID)
	case feita.Head != a.Revisa.Head || implementada.Head != a.Revisa.Head:
		return nil, invalido("revisão %s não foi feita sobre o HEAD %s entregue", a.ID, a.Revisa.Head)
	case !feita.Autor.Independente(implementada.Autor):
		return nil, invalido("revisão %s não tem autoria independente de quem implementou", a.ID)
	case c.Autor != feita.Autor.Identidade:
		return nil, invalido("revisão %s: só a identidade de quem revisou registra o próprio parecer", a.ID)
	}
	for _, p := range o.Pareceres {
		if p.Acao == a.ID {
			return nil, invalido("o parecer da revisão %s já foi registrado", a.ID)
		}
	}
	o.Pareceres = append(append([]Parecer{}, o.Pareceres...), Parecer{Acao: a.ID, Head: feita.Head, Parecer: d.Parecer,
		Revisor: feita.Autor, Autor: implementada.Autor, Referencia: feita.Evidencia.Referencia, Em: d.Agora})
	o.Revisao++
	e.Objetivos[o.ID] = o
	return ResultadoSalvar{Tipo: "entrega", ID: o.ID, Revisao: o.Revisao}, nil
}

// gateDecidir registra a decisão de uma pessoa num gate liberado. Aprovar exige
// o HEAD atual da entrega com revisão independente válida, e conclui a ação do
// gate na mesma transação. Recusar registra a decisão e deixa o gate aberto.
// Não existe comando de merge: a decisão é um registro, nada é executado.
func gateDecidir(e *Estado, c Comando) (any, error) {
	var d DadosGateDecidir
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	if err := conferirHumano(*e, c, d.Humano); err != nil {
		return nil, err
	}
	if err := marcarRelogio(e, d.Agora); err != nil {
		return nil, err
	}
	a, ok := e.Acoes[d.Acao]
	o := e.Objetivos[d.Entrega]
	switch {
	case !ok || !a.Gate:
		return nil, invalido("ação %q não é um gate", d.Acao)
	case d.Revisao != a.Revisao:
		return nil, fmt.Errorf("%w: gate %s está na revisão %d, esperada %d", ErrRevisao, a.ID, a.Revisao, d.Revisao)
	case a.Estado != AcaoAberta:
		return nil, invalido("gate %s está %s", a.ID, a.Estado)
	case a.Objetivo != d.Entrega:
		return nil, invalido("gate %s é da entrega %q, não de %q", a.ID, a.Objetivo, d.Entrega)
	case d.Head == "" || d.Head != o.Head:
		return nil, invalido("gate %s: a decisão é sobre o HEAD %q e a entrega está no HEAD %q", a.ID, d.Head, o.Head)
	case d.Decisao != GateAprovado && d.Decisao != GateRecusado:
		return nil, invalido("decisão de gate %q desconhecida", d.Decisao)
	case d.Motivo == "":
		return nil, invalido("gate %s exige o motivo da decisão", a.ID)
	}
	if motivo := retencao(*e, a, d.Agora); motivo != "" {
		return nil, invalido("gate %s ainda não pode ser decidido: %s", a.ID, motivo)
	}
	if d.Decisao == GateAprovado {
		if valida, causa := RevisaoValida(*e, o.ID); !valida {
			return nil, invalido("gate %s não é aprovado sem revisão independente no HEAD atual: %s", a.ID, causa)
		}
		a.Estado = AcaoConcluida
		a.Revisao++
		e.Acoes[a.ID] = a
	}
	o.Gates = append(append([]DecisaoGate{}, o.Gates...), DecisaoGate{Acao: a.ID, Head: d.Head, Decisao: d.Decisao,
		Humano: d.Humano, Motivo: d.Motivo, Em: d.Agora})
	o.Revisao++
	e.Objetivos[o.ID] = o
	return ResultadoSalvar{Tipo: "acao", ID: a.ID, Revisao: a.Revisao}, nil
}

// acaoAtestar conclui uma ação externa ou humana (não gate) liberada, com
// evidência do resultado sobre ela. Não cria bot nem tentativa. Ação humana
// exige que a própria pessoa comande e assine a evidência.
func acaoAtestar(e *Estado, c Comando) (any, error) {
	var d DadosAcaoAtestar
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	if err := marcarRelogio(e, d.Agora); err != nil {
		return nil, err
	}
	a, ok := e.Acoes[d.Acao]
	ev := d.Evidencia
	switch {
	case !ok:
		return nil, invalido("ação %q desconhecida", d.Acao)
	case d.Revisao != a.Revisao:
		return nil, fmt.Errorf("%w: ação %s está na revisão %d, esperada %d", ErrRevisao, a.ID, a.Revisao, d.Revisao)
	case a.Gate:
		return nil, invalido("ação %s é um gate: só %s a conclui", a.ID, CmdGateDecidir)
	case a.Ator == AtorNosso:
		return nil, invalido("ação %s é nossa: conclui por tentativa de bot, não por ateste", a.ID)
	case a.Estado != AcaoAberta:
		return nil, invalido("ação %s está %s", a.ID, a.Estado)
	case ev.Escopo != a.ID:
		return nil, invalido("evidência é do escopo %q, não da ação %s", ev.Escopo, a.ID)
	case ev.ValidaAte != nil && ev.ValidaAte.Before(d.Agora):
		return nil, invalido("evidência fora da validade")
	}
	if err := conferirOrigem("ateste da ação "+a.ID, ev.Rank, ev.Referencia, ev.Autor, ev.Em, d.Agora); err != nil {
		return nil, err
	}
	if err := conferirAteste(*e, c, ev.Rank, ev.Autor); err != nil {
		return nil, err
	}
	if a.Ator == AtorHumano {
		if err := conferirHumano(*e, c, ev.Autor); err != nil {
			return nil, err
		}
	}
	if motivo := retencao(*e, a, d.Agora); motivo != "" {
		return nil, invalido("ação %s ainda não pode ser atestada: %s", a.ID, motivo)
	}
	a.Estado = AcaoConcluida
	a.Revisao++
	e.Acoes[a.ID] = a
	e.Atestes[a.ID] = ev
	return ResultadoSalvar{Tipo: "acao", ID: a.ID, Revisao: a.Revisao}, nil
}

// condicaoComprovar grava a prova da condição de uma ação aberta. É o único
// caminho: salvar não remove nem comprova condição, e relato não serve.
func condicaoComprovar(e *Estado, c Comando) (any, error) {
	var d DadosCondicaoComprovar
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	if err := marcarRelogio(e, d.Agora); err != nil {
		return nil, err
	}
	a, ok := e.Acoes[d.Acao]
	switch {
	case !ok:
		return nil, invalido("ação %q desconhecida", d.Acao)
	case d.Revisao != a.Revisao:
		return nil, fmt.Errorf("%w: ação %s está na revisão %d, esperada %d", ErrRevisao, a.ID, a.Revisao, d.Revisao)
	case a.Estado != AcaoAberta || a.Condicao == nil:
		return nil, invalido("ação %s não está aberta com condição a comprovar", a.ID)
	}
	if err := conferirOrigem("prova da condição de "+a.ID, d.Rank, d.Referencia, d.Autor, d.Em, d.Agora); err != nil {
		return nil, err
	}
	if err := conferirAteste(*e, c, d.Rank, d.Autor); err != nil {
		return nil, err
	}
	a.Condicao = &Condicao{Descricao: a.Condicao.Descricao, Prova: &Prova{Rank: d.Rank, Referencia: d.Referencia, Autor: d.Autor, Em: d.Em}}
	a.Revisao++
	e.Acoes[a.ID] = a
	return ResultadoSalvar{Tipo: "acao", ID: a.ID, Revisao: a.Revisao}, nil
}

// validarEntregas confere entregas de negócio, observações e atestes.
func validarEntregas(e Estado) error {
	for id, o := range e.Objetivos {
		switch {
		case id == "" || o.ID != id || o.Revisao < 1:
			return invalido("entrega %q guardada sob a chave %q ou sem revisão", o.ID, id)
		case o.Titulo == "" || o.Meta == "" || o.Head == "":
			return invalido("entrega %s exige título, meta e HEAD alvo", id)
		case len(o.Criterios) == 0:
			return invalido("entrega %s sem critério de pronto", id)
		}
		vistos := map[string]bool{}
		for _, c := range o.Criterios {
			switch {
			case c.ID == "" || vistos[c.ID] || c.Descricao == "" || c.Fato == "":
				return invalido("entrega %s: critério %q sem ID único, descrição ou fato", id, c.ID)
			case c.Escopo != EscopoHead && c.Escopo != EscopoAmbiente && c.Escopo != EscopoEmpresa:
				return invalido("entrega %s: critério %s com escopo %q desconhecido", id, c.ID, c.Escopo)
			case (c.Escopo == EscopoAmbiente && c.Ambiente == "") || (c.Escopo == EscopoEmpresa && c.Empresa == ""):
				return invalido("entrega %s: critério %s não diz o %s que a prova precisa ter", id, c.ID, c.Escopo)
			}
			if c.Atestado != nil {
				if obs, ok := e.Observacoes[c.Atestado.Evidencia]; !ok || obs.Entrega != id || obs.Criterio != c.ID || !rankDeProva(obs.Rank) {
					return invalido("entrega %s: critério %s atestado sem observação de prova própria", id, c.ID)
				}
			}
			vistos[c.ID] = true
		}
		vistos = map[string]bool{}
		for _, cid := range o.Casos {
			if _, ok := e.Casos[cid]; !ok || vistos[cid] {
				return invalido("entrega %s aponta para caso desconhecido ou repetido %q", id, cid)
			}
			vistos[cid] = true
		}
	}
	for id, obs := range e.Observacoes {
		_, i := criterioDe(e.Objetivos[obs.Entrega], obs.Criterio)
		if id == "" || obs.ID != id || i < 0 {
			return invalido("evidência %q guardada sob a chave %q ou de critério desconhecido", obs.ID, id)
		}
	}
	for id, ev := range e.Atestes {
		if a, ok := e.Acoes[id]; !ok || a.Estado != AcaoConcluida || !rankDeProva(ev.Rank) || ev.Escopo != id {
			return invalido("ateste %q sem ação concluída ou sem prova", id)
		}
	}
	return nil
}
