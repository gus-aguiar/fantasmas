package ecossistema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
)

// manipulador aplica um comando ao estado já carregado dentro da transação e
// devolve o Resultado do recibo. Pode alterar o estado recebido: em erro a
// transação é desfeita e o estado descartado.
type manipulador func(e *Estado, c Comando) (any, error)

// manipuladores é o roteador único de comandos. Comando novo entra aqui.
var manipuladores = map[string]manipulador{
	CmdPoliticaDefinir:   politicaDefinir,
	CmdBotSalvar:         botSalvar,
	CmdAcaoSalvar:        acaoSalvar,
	CmdPerfilAplicar:     perfilAplicar,
	cmdPerfilConferir:    perfilConferir,
	CmdTentativaClaim:    tentativaClaim,
	CmdTentativaRenovar:  tentativaRenovar,
	CmdTentativaConcluir: tentativaConcluir,
	CmdTentativaExpirar:  tentativaExpirar,
	CmdEfeitoPreparar:    efeitoPreparar,
	CmdEfeitoConfirmar:   efeitoConfirmar,
	CmdEfeitoReconciliar: efeitoReconciliar,

	CmdTicketImportar:     ticketImportar,
	CmdCasoAgrupar:        casoAgrupar,
	CmdCasoEncerrar:       casoEncerrar,
	CmdEntregaSalvar:      entregaSalvar,
	CmdEvidenciaRegistrar: evidenciaRegistrar,
	CmdCriterioAtestar:    criterioAtestar,
	CmdEntregaMarco:       entregaMarco,
	CmdRevisaoRegistrar:   revisaoRegistrar,
	CmdGateDecidir:        gateDecidir,
	CmdAcaoAtestar:        acaoAtestar,
	CmdCondicaoComprovar:  condicaoComprovar,

	CmdPerfilPropor:        perfilPropor,
	CmdPerfilAprovar:       perfilAprovar,
	CmdAvaliacaoRegistrar:  avaliacaoRegistrar,
	CmdLicaoRegistrar:      licaoRegistrar,
	CmdRotinaSalvar:        rotinaSalvar,
	CmdSupervisaoVerificar: supervisaoVerificar,
	CmdResumoPublicar:      resumoPublicar,
}

// conferirComando valida a forma do comando antes de tocar no banco e devolve
// os dados em JSON compacto, que é o que se compara num replay.
func conferirComando(c Comando) (string, error) {
	switch {
	case c.ID == "":
		return "", invalido("comando sem ID")
	case c.Autor == "":
		return "", invalido("comando %s sem autor", c.ID)
	case c.Revisao < 0:
		return "", invalido("comando %s com revisão esperada negativa", c.ID)
	case c.Tipo == cmdPerfilConferir && !c.conferido:
		return "", invalido("%s só é gravado por AplicarPerfil, depois de consultar o adapter", c.Tipo)
	case manipuladores[c.Tipo] == nil:
		return "", invalido("tipo de comando %q desconhecido", c.Tipo)
	case len(bytes.TrimSpace(c.Dados)) == 0:
		return "", invalido("comando %s sem dados", c.ID)
	}
	var compacto bytes.Buffer
	if err := json.Compact(&compacto, c.Dados); err != nil {
		return "", invalido("dados do comando %s não são JSON: %v", c.ID, err)
	}
	return compacto.String(), nil
}

// aplicar roteia o comando, sobe a revisão global e revalida o estado inteiro.
func aplicar(e *Estado, c Comando) (json.RawMessage, error) {
	resultado, err := manipuladores[c.Tipo](e, c)
	if err != nil {
		return nil, err
	}
	e.Revisao++
	if err := validarEstado(*e); err != nil {
		return nil, err
	}
	bruto, err := json.Marshal(resultado)
	if err != nil {
		return nil, fmt.Errorf("ecossistema: resultado de %s: %w", c.Tipo, err)
	}
	return bruto, nil
}

// botSalvar cria um bot ou o desabilita. O campo revisao dos dados é a revisão
// própria esperada (0 ao criar). O perfil aplicado não muda por aqui, e a
// configuração de um bot já criado só muda por proposta aprovada.
func botSalvar(e *Estado, c Comando) (any, error) {
	var b Bot
	if err := decodificar(c.Dados, &b); err != nil {
		return nil, err
	}
	if b.ID == "" {
		return nil, invalido("bot sem ID")
	}
	atual, existe := e.Bots[b.ID]
	if b.Revisao != atual.Revisao {
		return nil, fmt.Errorf("%w: bot %s está na revisão %d, esperada %d", ErrRevisao, b.ID, atual.Revisao, b.Revisao)
	}
	if b.PerfilAplicado != nil && !reflect.DeepEqual(b.PerfilAplicado, atual.PerfilAplicado) {
		return nil, invalido("bot %s: perfil aplicado só muda com prova conferida no runtime, não por salvar", b.ID)
	}
	if existe && b.PerfilDeclarado.Versao < atual.PerfilDeclarado.Versao {
		return nil, invalido("bot %s: versão do perfil declarado regrediu de %d para %d",
			b.ID, atual.PerfilDeclarado.Versao, b.PerfilDeclarado.Versao)
	}
	// Conteúdo do perfil só muda subindo a versão: senão uma prova da versão
	// antiga passaria a valer para instruções que ninguém conferiu.
	if existe && b.PerfilDeclarado.Versao == atual.PerfilDeclarado.Versao &&
		HashPerfil(b.PerfilDeclarado) != HashPerfil(atual.PerfilDeclarado) {
		return nil, invalido("bot %s: o conteúdo do perfil declarado mudou sem subir a versão %d",
			b.ID, atual.PerfilDeclarado.Versao)
	}
	// Depois de criado, perfil, identidade, escopo e permissão só mudam por
	// proposta aprovada por uma pessoa. Salvar só desliga o bot.
	if existe {
		pedido := ConfigDe(b)
		if atual.Habilitado && !b.Habilitado {
			pedido.Habilitado = true
		}
		if resumoDe(pedido) != resumoDe(ConfigDe(atual)) || b.PerfilDeclarado.Versao != atual.PerfilDeclarado.Versao {
			return nil, invalido("bot %s: perfil, identidade, escopo e permissão só mudam por %s e %s; salvar só desabilita",
				b.ID, CmdPerfilPropor, CmdPerfilAprovar)
		}
	}
	b.PerfilAplicado = atual.PerfilAplicado
	b.Revisao = atual.Revisao + 1
	e.Bots[b.ID] = b
	return ResultadoSalvar{Tipo: "bot", ID: b.ID, Revisao: b.Revisao}, nil
}

// acaoSalvar cria ou edita uma ação. Salvar só cria ação aberta e só leva de
// aberta a cancelada: reivindicar e concluir são de outros comandos. Só ação
// aberta é editada; reivindicada, concluída ou cancelada não muda por aqui.
func acaoSalvar(e *Estado, c Comando) (any, error) {
	var a Acao
	if err := decodificar(c.Dados, &a); err != nil {
		return nil, err
	}
	if a.ID == "" {
		return nil, invalido("ação sem ID")
	}
	atual, existe := e.Acoes[a.ID]
	if a.Revisao != atual.Revisao {
		return nil, fmt.Errorf("%w: ação %s está na revisão %d, esperada %d", ErrRevisao, a.ID, atual.Revisao, a.Revisao)
	}
	if !existe {
		atual.Estado = AcaoAberta
	}
	if a.Estado == "" {
		a.Estado = atual.Estado
	}
	switch {
	case !existe && a.Estado != AcaoAberta:
		return nil, invalido("ação %s: salvar só cria ação aberta, não %q", a.ID, a.Estado)
	case atual.Estado != AcaoAberta:
		return nil, invalido("ação %s está %s e não é editada por salvar", a.ID, atual.Estado)
	case a.Estado != AcaoAberta && a.Estado != AcaoCancelada:
		return nil, invalido("ação %s: salvar não leva de %q a %q", a.ID, atual.Estado, a.Estado)
	}
	if existe {
		if err := conferirEdicaoDeAcao(atual, a); err != nil {
			return nil, err
		}
	}
	if a.Caso != "" && (!existe || a.Caso != atual.Caso) {
		if caso, ok := e.Casos[a.Caso]; ok && caso.Estado != CasoAberto {
			return nil, invalido("ação %s: o caso %s está %s e não recebe trabalho novo", a.ID, caso.ID, caso.Estado)
		}
	}
	if a.Objetivo != "" && (!existe || a.Objetivo != atual.Objetivo) {
		if o, ok := e.Objetivos[a.Objetivo]; ok && !algumCasoAberto(*e, o.Casos) {
			return nil, invalido("ação %s: a entrega %s só atende casos que não estão abertos e não recebe trabalho novo", a.ID, o.ID)
		}
	}
	if !existe && a.Condicao != nil && a.Condicao.Prova != nil {
		return nil, invalido("ação %s: a condição nasce sem prova; a prova vem por %s", a.ID, CmdCondicaoComprovar)
	}
	a.Revisao = atual.Revisao + 1
	e.Acoes[a.ID] = a
	return ResultadoSalvar{Tipo: "acao", ID: a.ID, Revisao: a.Revisao}, nil
}

// algumCasoAberto diz se a lista de casos de uma entrega tem algum aberto.
// Entrega sem caso não é filtrada por este critério.
func algumCasoAberto(e Estado, casos []string) bool {
	if len(casos) == 0 {
		return true
	}
	for _, id := range casos {
		if c, ok := e.Casos[id]; ok && c.Estado == CasoAberto {
			return true
		}
	}
	return false
}

// conferirEdicaoDeAcao impede que salvar desfaça uma trava: a condição não é
// removida nem comprovada por aqui (a prova entra por condicao.comprovar), uma
// dependência não é retirada, e o gate e o seu alvo não mudam.
func conferirEdicaoDeAcao(atual, nova Acao) error {
	if atual.Condicao != nil && !reflect.DeepEqual(atual.Condicao, nova.Condicao) {
		return invalido("ação %s: a condição não é removida, trocada nem comprovada por salvar; use %s", atual.ID, CmdCondicaoComprovar)
	}
	if atual.Condicao == nil && nova.Condicao != nil && nova.Condicao.Prova != nil {
		return invalido("ação %s: condição nova entra sem prova; a prova vem por %s", atual.ID, CmdCondicaoComprovar)
	}
	tem := map[string]bool{}
	for _, d := range nova.Dependencias {
		tem[d] = true
	}
	for _, d := range atual.Dependencias {
		if !tem[d] {
			return invalido("ação %s: a dependência %q não é retirada por salvar", atual.ID, d)
		}
	}
	for _, ferramenta := range atual.Ferramentas {
		if !contemTexto(nova.Ferramentas, ferramenta) {
			return invalido("ação %s: ferramenta requerida %q não é retirada por salvar", atual.ID, ferramenta)
		}
	}
	if atual.Gate && (!nova.Gate || nova.Objetivo != atual.Objetivo || nova.Ator != atual.Ator) {
		return invalido("ação %s é um gate humano: o gate e a entrega alvo não mudam por salvar", atual.ID)
	}
	return nil
}

// validarEstado confere o snapshot inteiro: campos, referências, ciclos e
// escopo. Roda depois de cada comando e a cada leitura do banco.
func validarEstado(e Estado) error {
	if e.Politica.CapacidadeGlobal < 1 || e.Politica.CapacidadeGlobal > 64 || e.Politica.Revisao < 0 {
		return invalido("política global inválida")
	}
	if e.Revisao < 0 {
		return invalido("revisão global negativa")
	}
	for id, b := range e.Bots {
		switch {
		case id == "" || b.ID != id:
			return invalido("bot %q guardado sob a chave %q", b.ID, id)
		case b.Papel == "":
			return invalido("bot %s sem papel", id)
		case b.Autoria == "":
			return invalido("bot %s sem identidade de autoria", id)
		case b.Capacidade < 0 || (b.Habilitado && b.Capacidade < 1):
			return invalido("bot %s: capacidade %d não serve (habilitado exige pelo menos 1)", id, b.Capacidade)
		case b.PerfilDeclarado.Versao < 1:
			return invalido("bot %s: perfil declarado sem versão", id)
		case b.PerfilAplicado != nil && b.PerfilAplicado.Versao < 1:
			return invalido("bot %s: prova de perfil sem versão", id)
		case b.Revisao < 1:
			return invalido("bot %s sem revisão própria", id)
		}
	}
	for id, a := range e.Acoes {
		if err := validarAcao(e, id, a); err != nil {
			return err
		}
	}
	for id, t := range e.Tentativas {
		_, temAcao := e.Acoes[t.Acao]
		_, temBot := e.Bots[t.Bot]
		switch {
		case id == "" || t.ID != id:
			return invalido("tentativa %q guardada sob a chave %q", t.ID, id)
		case !temAcao:
			return invalido("tentativa %s aponta para ação desconhecida %q", id, t.Acao)
		case !temBot:
			return invalido("tentativa %s aponta para bot desconhecido %q", id, t.Bot)
		case t.Estado != TentativaAtiva && t.Estado != TentativaEncerrada && t.Estado != TentativaAbandonada &&
			t.Estado != TentativaReconciliar:
			return invalido("tentativa %s com estado %q desconhecido", id, t.Estado)
		}
	}
	for id, ef := range e.Efeitos {
		_, temTentativa := e.Tentativas[ef.Tentativa]
		switch {
		case id == "" || ef.ID != id:
			return invalido("efeito %q guardado sob a chave %q", ef.ID, id)
		case !temTentativa:
			return invalido("efeito %s aponta para tentativa desconhecida %q", id, ef.Tentativa)
		case ef.Estado != EfeitoPreparado && ef.Estado != EfeitoConfirmado && ef.Estado != EfeitoIncerto && ef.Estado != EfeitoFalhou:
			return invalido("efeito %s com estado %q desconhecido", id, ef.Estado)
		case (ef.Estado == EfeitoConfirmado || ef.Estado == EfeitoFalhou) && !provaValida(ef.Prova):
			return invalido("efeito %s está %s sem prova", id, ef.Estado)
		case ef.Encerramento != nil && (ef.pendente() || !provaValida(ef.Encerramento)):
			return invalido("efeito %s com encerramento inválido", id)
		}
	}
	if err := validarDominio(e); err != nil {
		return err
	}
	for id, ent := range e.Entregas {
		if _, ok := e.Acoes[id]; !ok || ent.Acao != id {
			return invalido("entrega %q guardada sob a chave %q sem ação correspondente", ent.Acao, id)
		}
		if ent.Autor.Identidade == "" || ent.Head == "" {
			return invalido("entrega %s sem autoria real ou HEAD", id)
		}
	}
	return nil
}

// validarAcao confere uma ação contra o resto do estado.
func validarAcao(e Estado, id string, a Acao) error {
	switch {
	case id == "" || a.ID != id:
		return invalido("ação %q guardada sob a chave %q", a.ID, id)
	case a.Resumo == "":
		return invalido("ação %s sem resumo", id)
	case a.Revisao < 1:
		return invalido("ação %s sem revisão própria", id)
	}
	switch a.Ator {
	case AtorNosso, AtorHM, AtorOrgao, AtorCliente, AtorHumano:
	default:
		return invalido("ação %s com ator %q desconhecido", id, a.Ator)
	}
	switch a.Estado {
	case AcaoAberta, AcaoReivindicada, AcaoReconciliar, AcaoConcluida, AcaoCancelada:
	default:
		return invalido("ação %s com estado %q desconhecido", id, a.Estado)
	}
	if r := a.Revisa; r != nil {
		_, ok := e.Acoes[r.Entrega]
		switch {
		case r.Entrega == "" || r.Head == "":
			return invalido("ação %s: revisão exige a entrega e o HEAD alvo", id)
		case r.Entrega == id:
			return invalido("ação %s não pode ser revisão de si mesma", id)
		case !ok:
			return invalido("ação %s revisa entrega desconhecida %q", id, r.Entrega)
		}
	}
	if a.Caso != "" {
		if _, ok := e.Casos[a.Caso]; !ok {
			return invalido("ação %s aponta para caso desconhecido %q", id, a.Caso)
		}
	}
	if a.Objetivo != "" {
		if _, ok := e.Objetivos[a.Objetivo]; !ok {
			return invalido("ação %s aponta para entrega desconhecida %q", id, a.Objetivo)
		}
	}
	if a.Gate && (a.Ator != AtorHumano || a.Objetivo == "") {
		return invalido("ação %s: gate é de ator humano e ligado a uma entrega", id)
	}
	if a.Bot != "" {
		b, ok := e.Bots[a.Bot]
		switch {
		case !ok:
			return invalido("ação %s aponta para bot desconhecido %q", id, a.Bot)
		case a.Ator != AtorNosso:
			return invalido("ação %s: bot executor só existe quando o ator é %q, não %q", id, AtorNosso, a.Ator)
		case b.Missao != "" && b.Missao != a.Missao && (a.Estado == AcaoAberta || a.Estado == AcaoReivindicada || a.Estado == AcaoReconciliar):
			return invalido("ação %s da missão %q está fora do escopo do bot %s (missão %q)", id, a.Missao, a.Bot, b.Missao)
		}
	}
	if a.Condicao != nil {
		p := a.Condicao.Prova
		switch {
		case a.Condicao.Descricao == "":
			return invalido("ação %s: condição sem descrição", id)
		case p != nil && (p.Referencia == "" || p.Autor == "" || p.Em.IsZero()):
			return invalido("ação %s: prova da condição exige referência, autor e data", id)
		case p != nil && !rankDeProva(p.Rank):
			return invalido("ação %s: prova da condição exige rank de sistema, artefato ou ateste", id)
		}
	}
	if a.Pai != "" {
		if _, ok := e.Acoes[a.Pai]; !ok {
			return invalido("ação %s aponta para pai desconhecido %q", id, a.Pai)
		}
		if a.Pai == id || emCicloDePai(e.Acoes, id) {
			return invalido("ação %s: ciclo na cadeia de pais", id)
		}
	}
	vistas := map[string]bool{}
	for _, d := range a.Dependencias {
		if _, ok := e.Acoes[d]; !ok {
			return invalido("ação %s depende de ação desconhecida %q", id, d)
		}
		if vistas[d] {
			return invalido("ação %s repete a dependência %q", id, d)
		}
		vistas[d] = true
	}
	if emCicloDeDependencia(e.Acoes, id) {
		return invalido("ação %s: %s", id, MotivoCiclo)
	}
	return nil
}

// decodificar lê os dados de um comando para o tipo concreto, recusando campo
// desconhecido e sobra depois do valor.
func decodificar(dados json.RawMessage, destino any) error {
	d := json.NewDecoder(bytes.NewReader(dados))
	d.DisallowUnknownFields()
	if err := d.Decode(destino); err != nil {
		return invalido("dados do comando: %v", err)
	}
	if _, err := d.Token(); err != io.EOF {
		return invalido("dados do comando com sobra depois do JSON")
	}
	return nil
}

// invalido monta um erro que casa com ErrInvalido.
func invalido(formato string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalido, fmt.Sprintf(formato, args...))
}

// mapasDeDominio diz se o snapshot trouxe os mapas das fatias de casos e gates.
func (e Estado) mapasDeDominio() bool {
	return e.Fontes != nil && e.Tickets != nil && e.Casos != nil && e.Objetivos != nil && e.Observacoes != nil && e.Atestes != nil &&
		e.Propostas != nil && e.Avaliacoes != nil && e.Licoes != nil && e.Rotinas != nil && e.Alertas != nil
}

// validarDominio confere casos, entregas de negócio e o que depende deles.
func validarDominio(e Estado) error {
	if err := validarCasos(e); err != nil {
		return err
	}
	if err := validarEntregas(e); err != nil {
		return err
	}
	if err := validarQualidade(e); err != nil {
		return err
	}
	return validarSupervisao(e)
}
