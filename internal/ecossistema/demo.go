package ecossistema

import (
	"encoding/json"
	"fmt"
	"time"
)

// pessoaDemo é a pessoa fictícia que decide no cenário de demonstração.
const pessoaDemo = "pessoa-demo"

// montagemDemo aplica comandos reais sobre um estado em memória. Não há banco:
// a demo é um snapshot tipado, não um escritor.
type montagemDemo struct {
	e Estado
	n int
}

// cmd aplica um comando pelos mesmos manipuladores da Loja. Falha aqui é erro
// de programação do cenário, coberto por teste.
func (m *montagemDemo) cmd(autor, tipo string, dados any) {
	bruto, err := json.Marshal(dados)
	if err == nil {
		m.n++
		_, err = aplicar(&m.e, Comando{ID: fmt.Sprintf("demo-%d", m.n), Autor: autor, Revisao: m.e.Revisao, Tipo: tipo,
			Dados: bruto, conferido: tipo == cmdPerfilConferir})
	}
	if err != nil {
		panic(fmt.Sprintf("ecossistema: demo, comando %s: %v", tipo, err))
	}
}

// Demo devolve um cenário inteiramente sintético, montado pelos comandos reais
// e relativo à hora dada: um caso com dois tickets de uma fonte antiga, uma
// entrega com a revisão em andamento, um gate humano à espera dela, uma espera
// externa, uma ação sem bot e um bot com o perfil aprovado e ainda não
// aplicado. Os oito papéis vêm do catálogo; há só três bots e nenhum processo.
func Demo(agora time.Time) Estado {
	m := &montagemDemo{e: estadoVazio()}
	antigo, cedo, recente := agora.Add(-48*time.Hour), agora.Add(-2*time.Hour), agora.Add(-2*time.Minute)
	m.cmd(pessoaDemo, CmdPoliticaDefinir, DadosPoliticaDefinir{CapacidadeGlobal: 2, Humano: pessoaDemo, Agora: antigo})

	for _, numero := range []string{"1001", "1002"} {
		m.cmd("conector-demo", CmdTicketImportar, DadosTicketImportar{Fonte: "portal-demo", Portal: "atendimento", Numero: numero,
			Titulo: "Pedido fictício " + numero, Situacao: "aberto", Empresa: "empresa-exemplo", Etapa: SemInformacao, Missao: "missao-demo",
			Via: ViaConector, Autor: "conector-demo", ObservadoEm: antigo, Agora: antigo})
	}
	c1, c2 := "caso:"+ChaveTicket("portal-demo", "atendimento", "1001"), "caso:"+ChaveTicket("portal-demo", "atendimento", "1002")

	bots := []Bot{
		{ID: "bot-atendimento", Papel: "atendimento", Autoria: "identidade-atendimento"},
		{ID: "bot-dev", Papel: "desenvolvimento", Autoria: "identidade-dev"},
		{ID: "bot-revisao", Papel: "revisao", Autoria: "identidade-revisao"},
	}
	for i := range bots {
		bots[i].Habilitado, bots[i].Capacidade = true, 1
		bots[i].PerfilDeclarado = Perfil{Versao: 1, Modelo: "modelo-demo", Instrucoes: "papel de " + bots[i].Papel, Ferramentas: []string{"ler"}}
		m.cmd("gengar-demo", CmdBotSalvar, bots[i])
	}

	m.cmd(pessoaDemo, CmdCasoAgrupar, DadosCasoAgrupar{Destino: c1, Origens: []string{c2}, Revisoes: map[string]int64{c1: 1, c2: 1},
		Proposta: Prova{Referencia: "analise-demo-1", Autor: "bot-atendimento", Em: cedo}, Humano: pessoaDemo,
		Motivo: "os dois pedidos têm a mesma causa", Agora: cedo})
	m.cmd("gengar-demo", CmdEntregaSalvar, Entrega{ID: "entrega-demo", Titulo: "Correção fictícia do pedido", Meta: "o pedido volta a ser aceito",
		Missao: "missao-demo", Casos: []string{c1}, Head: "head-demo-1", Implementacao: "implementar", Criterios: []Criterio{
			{ID: "verificacao", Descricao: "a verificação automática passa", Fato: "verificacao-verde", Escopo: EscopoHead},
			{ID: "disponivel", Descricao: "a correção está disponível para a empresa", Fato: "disponivel", Escopo: EscopoEmpresa, Empresa: "empresa-exemplo"},
		}})
	prazo := agora.Add(24 * time.Hour)
	for _, a := range []Acao{
		{ID: "implementar", Resumo: "Implementar a correção", Ator: AtorNosso, Bot: "bot-dev", Objetivo: "entrega-demo", Prioridade: 5},
		{ID: "revisar", Resumo: "Revisar a correção no HEAD entregue", Ator: AtorNosso, Bot: "bot-revisao", Objetivo: "entrega-demo",
			Revisa: &AlvoRevisao{Entrega: "implementar", Head: "head-demo-1"}, Dependencias: []string{"implementar"}, Prioridade: 5},
		{ID: "aprovar-entrada", Resumo: "Aprovar a entrada da correção", Ator: AtorHumano, Gate: true, Objetivo: "entrega-demo",
			Dependencias: []string{"revisar"}, Prioridade: 5},
		{ID: "resposta-orgao", Resumo: "Órgão responde à consulta", Ator: AtorOrgao, Comunicador: "cx", Caso: c1, Prazo: &prazo},
		{ID: "confirmar-prioridade", Resumo: "Confirmar a prioridade do caso", Ator: AtorHumano, Caso: c1, Prioridade: 3},
		{ID: "orientar-empresa", Resumo: "Preparar a orientação para a empresa", Ator: AtorNosso, Caso: c1},
		{ID: "registrar-teste", Resumo: "Registrar o teste da correção", Ator: AtorNosso, Bot: "bot-dev", Objetivo: "entrega-demo"},
	} {
		a.Missao = "missao-demo"
		m.cmd("gengar-demo", CmdAcaoSalvar, a)
	}
	m.cmd("gengar-demo", CmdRotinaSalvar, Rotina{ID: "ronda-esperas", Titulo: "Ronda de esperas", Descricao: "verificar esperas externas vencidas",
		Cadencia: "a cada 30 min (declarada, sem agendador)"})
	m.cmd("gengar-demo", CmdResumoPublicar, DadosResumoPublicar{Texto: "Dois pedidos agrupados; correção ainda não começou.", Agora: cedo})

	for _, b := range bots {
		m.cmd("verificador-demo", cmdPerfilConferir, DadosPerfilAplicar{Bot: b.ID, Revisao: m.e.Bots[b.ID].Revisao, Agora: recente,
			Observado: ObservacaoPerfil{Versao: 1, Hash: HashPerfil(b.PerfilDeclarado), Fonte: "verificador-demo", ConferidoEm: recente}})
	}
	dev, revisor := Autoria{Identidade: "identidade-dev", Sessao: "sessao-demo-dev"}, Autoria{Identidade: "identidade-revisao", Sessao: "sessao-demo-revisao"}
	m.cmd("bot-dev", CmdTentativaClaim, DadosClaim{Tentativa: "tentativa-dev", Acao: "implementar", Bot: "bot-dev", Autor: dev, Agora: recente,
		DuracaoSeg: int(LeasePadrao / time.Second), CapacidadeGlobal: 2})
	m.cmd("bot-dev", CmdTentativaConcluir, DadosConcluir{Tentativa: "tentativa-dev", Fence: m.e.Tentativas["tentativa-dev"].Fence, Autor: dev, Agora: recente,
		Evidencia: Evidencia{Rank: RankArtefato, Escopo: "implementar", Head: "head-demo-1", Referencia: "commit-demo-1", Autor: "verificador-demo", Em: recente}})
	m.cmd("bot-revisao", CmdTentativaClaim, DadosClaim{Tentativa: "tentativa-revisao", Acao: "revisar", Bot: "bot-revisao", Autor: revisor, Agora: recente,
		DuracaoSeg: int(LeasePadrao / time.Second), CapacidadeGlobal: 2})
	m.cmd("verificador-demo", CmdEvidenciaRegistrar, DadosEvidenciaRegistrar{ID: "verificacao-1", Entrega: "entrega-demo", Criterio: "verificacao",
		Resultado: ResultadoSucesso, Rank: RankSistema, Head: "head-demo-1", Referencia: "check-demo-1", Autor: "verificador-demo", Em: recente, Agora: recente})
	m.cmd("gengar-demo", CmdCriterioAtestar, DadosCriterioAtestar{Entrega: "entrega-demo", Criterio: "verificacao", Evidencia: "verificacao-1",
		Revisao: m.e.Objetivos["entrega-demo"].Revisao, Agora: recente})

	// Perfil aprovado por uma pessoa e ainda não conferido no runtime: divergente.
	novo := ConfigDe(m.e.Bots["bot-atendimento"])
	novo.Perfil.Ferramentas = []string{"ler", "rascunhar"}
	m.cmd("bot-qualidade-demo", CmdPerfilPropor, DadosPerfilPropor{ID: "proposta-demo", Bot: "bot-atendimento", Novo: novo,
		Causa: "a orientação precisava de rascunho", Rollback: "voltar à lista só com ler", Agora: recente,
		Cenarios: []Cenario{{ID: "rascunha", Ferramenta: "rascunhar", Missao: "missao-demo", Permitido: true},
			{ID: "nao-envia", Ferramenta: "enviar", Missao: "missao-demo", Permitido: false}}})
	m.cmd("bot-qualidade-demo", CmdAvaliacaoRegistrar, DadosAvaliacaoRegistrar{ID: "avaliacao-demo", Proposta: "proposta-demo", Agora: recente})
	m.cmd(pessoaDemo, CmdPerfilAprovar, DadosPerfilAprovar{Proposta: "proposta-demo", Revisao: 1, Decisao: GateAprovado, Humano: pessoaDemo,
		Motivo: "cenários conferidos", Agora: recente})
	m.cmd("bot-qualidade-demo", CmdLicaoRegistrar, DadosLicaoRegistrar{Evento: "evento-demo-1", Bot: "bot-atendimento",
		Texto: "rascunhar a orientação antes de pedir a decisão", Referencia: "analise-demo-1", Autor: "bot-qualidade-demo", Em: recente, Agora: recente})
	m.cmd("bot-supervisao-demo", CmdSupervisaoVerificar, DadosSupervisaoVerificar{Agora: recente})
	return m.e
}
