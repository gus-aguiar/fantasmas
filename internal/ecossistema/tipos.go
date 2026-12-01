// Package ecossistema é o núcleo transacional do trabalho dos bots: estado
// durável, fila determinística e protocolo de comandos. Não conhece a TUI nem o
// painel; os dois são clientes da mesma leitura.
package ecossistema

import (
	"encoding/json"
	"errors"
	"time"
)

// Erros de protocolo. Quem chama distingue com errors.Is.
var (
	// ErrAusente: não há banco no caminho. É ausência de fonte, não estado vazio.
	ErrAusente = errors.New("ecossistema: banco ausente")
	// ErrRevisao: a revisão esperada (global ou da entidade) não é a atual.
	ErrRevisao = errors.New("ecossistema: revisão esperada difere da atual")
	// ErrConflito: o ID do comando já foi usado com outro autor, tipo ou dados.
	ErrConflito = errors.New("ecossistema: comando repetido com conteúdo diferente")
	// ErrInvalido: comando, dados ou estado não passam na validação.
	ErrInvalido = errors.New("ecossistema: inválido")
	// ErrSchema: o arquivo não tem o schema que este binário conhece.
	ErrSchema = errors.New("ecossistema: schema do banco desconhecido")
	// ErrPermissao: diretório ou arquivo do banco acessível a outros usuários.
	ErrPermissao = errors.New("ecossistema: permissão aberta demais")
	// ErrOcupado: outro processo segurou a escrita além do limite de espera.
	ErrOcupado = errors.New("ecossistema: banco ocupado")
	// ErrAdmissao: o claim não passou na admissão (bot, escopo, perfil,
	// capacidade ou independência da revisão).
	ErrAdmissao = errors.New("ecossistema: admissão recusada")
	// ErrFence: a tentativa não está mais viva para quem fala: fence antigo,
	// autoria diferente, lease vencido ou tentativa já encerrada.
	ErrFence = errors.New("ecossistema: fence ou lease não vale mais")
	// ErrBloqueado: o despacho não foi feito e nada foi iniciado.
	ErrBloqueado = errors.New("ecossistema: execução bloqueada")
	// ErrSemProva: o adapter não tem como observar o que foi pedido.
	ErrSemProva = errors.New("ecossistema: sem prova observada no runtime")
	// ErrRecusado: o adapter recusou antes de qualquer efeito externo. Só este
	// erro de Iniciar prova que nada foi iniciado; qualquer outro é ambíguo.
	ErrRecusado = errors.New("ecossistema: adapter recusou antes de qualquer efeito")
)

// Atores de uma ação: quem age. O comunicador é outro campo.
const (
	AtorNosso   = "nosso"
	AtorHM      = "hm"
	AtorOrgao   = "orgao"
	AtorCliente = "cliente"
	AtorHumano  = "humano"
)

// Estados de uma ação. Não existe um "pronta" separado: a elegibilidade é
// calculada por Proxima, para não haver dois campos que se contradizem.
const (
	AcaoAberta       = "aberta"
	AcaoReivindicada = "reivindicada"
	// AcaoReconciliar: o lease venceu com efeito externo pendente. Não é
	// elegível nem reivindicável até a reconciliação do efeito.
	AcaoReconciliar = "reconciliacao"
	AcaoConcluida   = "concluida"
	AcaoCancelada   = "cancelada"
)

// Estados de uma tentativa.
const (
	TentativaAtiva = "ativa"
	// TentativaReconciliar: lease vencido com efeito pendente; o fence já não
	// vale e a tentativa espera a reconciliação.
	TentativaReconciliar = "reconciliacao"
	TentativaEncerrada   = "encerrada"
	TentativaAbandonada  = "abandonada"
)

// Tipos de comando.
const (
	CmdBotSalvar         = "bot.salvar"
	CmdAcaoSalvar        = "acao.salvar"
	CmdPerfilAplicar     = "perfil.aplicar"
	CmdTentativaClaim    = "tentativa.claim"
	CmdTentativaRenovar  = "tentativa.renovar"
	CmdTentativaConcluir = "tentativa.concluir"
	CmdTentativaExpirar  = "tentativa.expirar"
	CmdEfeitoPreparar    = "efeito.preparar"
	CmdEfeitoConfirmar   = "efeito.confirmar"
	CmdEfeitoReconciliar = "efeito.reconciliar"
	// Casos, entregas e gates.
	CmdTicketImportar     = "ticket.importar"
	CmdCasoAgrupar        = "caso.agrupar"
	CmdCasoEncerrar       = "caso.encerrar"
	CmdEntregaSalvar      = "entrega.salvar"
	CmdEvidenciaRegistrar = "evidencia.registrar"
	CmdCriterioAtestar    = "criterio.atestar"
	CmdEntregaMarco       = "entrega.marco"
	CmdRevisaoRegistrar   = "revisao.registrar"
	CmdGateDecidir        = "gate.decidir"
	CmdAcaoAtestar        = "acao.atestar"
	CmdCondicaoComprovar  = "condicao.comprovar"
	// Qualidade dos bots e supervisão.
	CmdPerfilPropor        = "perfil.propor"
	CmdPerfilAprovar       = "perfil.aprovar"
	CmdAvaliacaoRegistrar  = "avaliacao.registrar"
	CmdLicaoRegistrar      = "licao.registrar"
	CmdRotinaSalvar        = "rotina.salvar"
	CmdSupervisaoVerificar = "supervisao.verificar"
	CmdResumoPublicar      = "resumo.publicar"
)

// cmdPerfilConferir é o tipo interno da gravação atestada de perfil. Aparece
// nos eventos, mas só AplicarPerfil o emite: de fora, é recusado.
const cmdPerfilConferir = "perfil.conferir"

// Estados de um efeito externo. Preparado e incerto são pendentes: seguram a
// tentativa e a ação até a reconciliação.
const (
	EfeitoPreparado  = "preparado"
	EfeitoConfirmado = "confirmado"
	EfeitoIncerto    = "incerto"
	EfeitoFalhou     = "falhou"
)

// TipoEfeitoInicio é o efeito de iniciar a execução de uma tentativa no runtime.
const TipoEfeitoInicio = "inicio"

// ValidadePerfil é por quanto tempo uma conferência de perfil vale: para
// admitir claim depois de gravada e como idade máxima de uma observação.
const ValidadePerfil = 5 * time.Minute

// Limites do lease de uma tentativa.
const (
	LeasePadrao = 5 * time.Minute
	LeaseMaximo = 30 * time.Minute
)

// Rank da evidência de conclusão, do mais forte ao mais fraco. Relato do
// próprio agente (RankRelato) nunca conclui nada.
const (
	RankSistema  = 1 // observado num sistema: check, CI, consulta
	RankArtefato = 2 // artefato conferível: commit, PR, arquivo
	RankAteste   = 3 // ateste de uma pessoa identificada
	RankRelato   = 4 // relato do agente que fez o trabalho
)

// Estado é o snapshot durável. Revisao é a revisão global: sobe um a cada
// comando aceito. Cada entidade mutável guarda também a própria revisão.
type Estado struct {
	Politica   Politica             `json:"politica"`
	Revisao    int64                `json:"revisao"`
	Bots       map[string]Bot       `json:"bots"`
	Acoes      map[string]Acao      `json:"acoes"`
	Tentativas map[string]Tentativa `json:"tentativas"`
	// Campos da fatia de execução, presentes desde o schema 2.
	Efeitos  map[string]Efeito         `json:"efeitos"`
	Entregas map[string]AutoriaEntrega `json:"entregas"`
	// Campos da fatia de casos e gates, presentes desde o schema 3. Objetivos são
	// as entregas de negócio; Entregas (acima) é o registro técnico por ação.
	Fontes      map[string]Fonte      `json:"fontes"`
	Tickets     map[string]Ticket     `json:"tickets"`
	Casos       map[string]Caso       `json:"casos"`
	Objetivos   map[string]Entrega    `json:"objetivos"`
	Observacoes map[string]Observacao `json:"observacoes"`
	// Atestes guarda, por ação, a evidência que concluiu uma ação externa ou
	// humana sem tentativa de bot.
	Atestes map[string]Evidencia `json:"atestes"`
	// Qualidade dos bots e supervisão.
	Propostas  map[string]PropostaPerfil `json:"propostas"`
	Avaliacoes map[string]Avaliacao      `json:"avaliacoes"`
	Licoes     map[string]Licao          `json:"licoes"`
	Rotinas    map[string]Rotina         `json:"rotinas"`
	Alertas    map[string]Alerta         `json:"alertas"`
	// Resumo é a última síntese publicada, ancorada numa revisão.
	Resumo *Resumo `json:"resumo,omitempty"`
	// Fence é o contador global: cada claim recebe o próximo.
	Fence int64 `json:"fence"`
	// Relogio é o maior instante já informado por um comando com relógio; um
	// comando com instante anterior é recusado, para lease vencido não reviver.
	Relogio time.Time `json:"relogio"`
}

// Autoria identifica quem de fato produziu algo: a identidade durável e a
// sessão efêmera. Revisão independente compara a identidade, não o nome do bot.
type Autoria struct {
	Identidade string `json:"identidade"`
	Sessao     string `json:"sessao,omitempty"`
}

// Independente diz se as duas autorias são de identidades conhecidas e
// distintas. Identidade vazia nunca é independente.
func (a Autoria) Independente(outra Autoria) bool {
	return a.Identidade != "" && outra.Identidade != "" && a.Identidade != outra.Identidade
}

// AutoriaEntrega liga uma entrega à tentativa, à autoria real que a produziu e
// ao HEAD entregue, com a evidência aceita na conclusão. Fica guardada por ação.
type AutoriaEntrega struct {
	Acao      string    `json:"acao"`
	Tentativa string    `json:"tentativa"`
	Bot       string    `json:"bot"`
	Autor     Autoria   `json:"autor"`
	Head      string    `json:"head"`
	Evidencia Evidencia `json:"evidencia"`
	Em        time.Time `json:"em"`
}

// AlvoRevisao marca uma ação como revisão de uma entrega num HEAD exato.
type AlvoRevisao struct {
	Entrega string `json:"entrega"`
	Head    string `json:"head"`
}

// Evidencia é o que sustenta uma conclusão: de que rank, sobre qual ação e
// HEAD, onde conferir, quem atestou e até quando vale. O autor é um registro
// auditável, não identidade criptográfica.
type Evidencia struct {
	Rank       int        `json:"rank"`
	Escopo     string     `json:"escopo"`
	Head       string     `json:"head"`
	Referencia string     `json:"referencia"`
	Autor      string     `json:"autor"`
	Em         time.Time  `json:"em"`
	ValidaAte  *time.Time `json:"valida_ate,omitempty"`
}

// ObservacaoPerfil é o que um adapter leu do runtime: versão e hash do perfil
// instalado, de onde leu e quando.
type ObservacaoPerfil struct {
	Versao      int64     `json:"versao"`
	Hash        string    `json:"hash"`
	Fonte       string    `json:"fonte"`
	ConferidoEm time.Time `json:"conferido_em"`
}

// ProvaEfeito diz onde conferir que um efeito aconteceu (ou não) e quem viu.
type ProvaEfeito struct {
	Referencia string    `json:"referencia"`
	Fonte      string    `json:"fonte"`
	Em         time.Time `json:"em"`
}

// Efeito é a intenção de um efeito externo de uma tentativa, gravada antes da
// chamada. O ID é a chave de correlação usada no runtime.
type Efeito struct {
	ID          string       `json:"id"`
	Tentativa   string       `json:"tentativa"`
	Acao        string       `json:"acao"`
	Fence       int64        `json:"fence"`
	Adapter     string       `json:"adapter"`
	Tipo        string       `json:"tipo"`
	Estado      string       `json:"estado"`
	PreparadoEm time.Time    `json:"preparado_em"`
	Prova       *ProvaEfeito `json:"prova,omitempty"`
	// Encerramento prova que a execução externa desta chave acabou de vez: não
	// roda mais e não pode mais começar. "Não achei" não é encerramento.
	Encerramento *ProvaEfeito `json:"encerramento,omitempty"`
	Detalhe      string       `json:"detalhe,omitempty"`
	Revisao      int64        `json:"revisao"`
}

// Perfil é a configuração declarada de um bot, versionada.
type Perfil struct {
	Versao      int64    `json:"versao"`
	Modelo      string   `json:"modelo,omitempty"`
	Instrucoes  string   `json:"instrucoes,omitempty"`
	Ferramentas []string `json:"ferramentas,omitempty"`
}

// ProvaPerfil registra o que foi conferido no runtime: qual versão do perfil
// está instalada, onde e quando. Declarado não equivale a aplicado.
type ProvaPerfil struct {
	Versao int64 `json:"versao"`
	// Hash é o do perfil observado no runtime. Só vale como aplicado quando
	// versão e hash batem com o declarado de agora.
	Hash   string `json:"hash,omitempty"`
	Resumo string `json:"resumo"`
	Fonte  string `json:"fonte"`
	// Divergencia guarda a diferença vista na conferência; vazia quando o
	// observado era o declarado.
	Divergencia string    `json:"divergencia,omitempty"`
	ConferidoEm time.Time `json:"conferido_em"`
	// Conferida diz que a observação veio de AplicarPerfil, com consulta ao
	// adapter. Ateste manual (comando cru) fica com false e não admite claim.
	// Não existe nos dados do comando: quem comanda não escolhe este selo.
	Conferida bool `json:"conferida,omitempty"`
	// ValidaAte é até quando a prova conferida admite claim.
	ValidaAte time.Time `json:"valida_ate"`
}

// Bot é um papel durável. Missao é o escopo: vazia vale para todas as missões.
type Bot struct {
	ID              string       `json:"id"`
	Papel           string       `json:"papel"`
	Autoria         string       `json:"autoria"`
	Missao          string       `json:"missao,omitempty"`
	Habilitado      bool         `json:"habilitado"`
	PerfilDeclarado Perfil       `json:"perfil_declarado"`
	PerfilAplicado  *ProvaPerfil `json:"perfil_aplicado,omitempty"`
	Capacidade      int          `json:"capacidade"`
	Revisao         int64        `json:"revisao"`
}

// Prova é a evidência de que uma condição vale: onde está e quem atestou.
type Prova struct {
	// Rank é o da evidência quando a prova entrou por condicao.comprovar.
	Rank       int       `json:"rank,omitempty"`
	Referencia string    `json:"referencia"`
	Autor      string    `json:"autor"`
	Em         time.Time `json:"em"`
}

// Condicao descreve o que precisa ser verdade antes da ação. Sem Prova, a
// condição não está comprovada e a ação não é liberada.
type Condicao struct {
	Descricao string `json:"descricao"`
	Prova     *Prova `json:"prova,omitempty"`
}

// Acao é o próximo passo de alguém. Ator diz quem age; Comunicador, quem fala
// com o ator externo; Bot, o executor interno quando o ator é nosso.
type Acao struct {
	ID          string `json:"id"`
	Missao      string `json:"missao,omitempty"`
	Pai         string `json:"pai,omitempty"`
	Resumo      string `json:"resumo"`
	Ator        string `json:"ator"`
	Comunicador string `json:"comunicador,omitempty"`
	Bot         string `json:"bot,omitempty"`
	// Caso e Objetivo ligam a ação ao caso e à entrega de negócio. São campos
	// distintos de Pai, que é só a hierarquia entre ações.
	Caso     string `json:"caso,omitempty"`
	Objetivo string `json:"objetivo,omitempty"`
	// Gate marca a ação humana que só gate.decidir conclui.
	Gate bool `json:"gate,omitempty"`
	// Ferramentas são as que a ação requer do perfil do bot: o claim só é
	// admitido se a política permitir todas.
	Ferramentas []string `json:"ferramentas,omitempty"`
	// Revisa marca a ação como revisão de uma entrega; o claim exige autoria
	// independente da entrega e o mesmo HEAD.
	Revisa       *AlvoRevisao `json:"revisa,omitempty"`
	Condicao     *Condicao    `json:"condicao,omitempty"`
	Dependencias []string     `json:"dependencias,omitempty"`
	Prioridade   int          `json:"prioridade"`
	Prazo        *time.Time   `json:"prazo,omitempty"`
	Rank         int64        `json:"rank"`
	Estado       string       `json:"estado"`
	Revisao      int64        `json:"revisao"`
}

// Tentativa é uma execução efêmera de uma ação por um bot. Pode morrer sem
// apagar o trabalho. Salvar não cria tentativa.
type Tentativa struct {
	ID       string    `json:"id"`
	Acao     string    `json:"acao"`
	Bot      string    `json:"bot"`
	Autor    Autoria   `json:"autor"`
	Estado   string    `json:"estado"`
	Fence    int64     `json:"fence"`
	LeaseAte time.Time `json:"lease_ate"`
	Revisao  int64     `json:"revisao"`
}

// Comando é o pedido de mutação. Revisao é a revisão global esperada.
type Comando struct {
	ID      string          `json:"id"`
	Autor   string          `json:"autor"`
	Revisao int64           `json:"revisao"`
	Tipo    string          `json:"tipo"`
	Dados   json.RawMessage `json:"dados"`
	// conferido marca a gravação atestada de perfil feita por AplicarPerfil
	// depois de consultar o adapter. Não é exportado nem serializado: comando
	// vindo de JSON ou de outro pacote nunca o carrega. É fronteira de uma CLI
	// local, não autenticação.
	conferido   bool
	executadoEm *time.Time
}

// Recibo é a resposta durável de um comando aceito. Revisao é a revisão global
// que o comando produziu.
type Recibo struct {
	Revisao   int64           `json:"revisao"`
	Resultado json.RawMessage `json:"resultado"`
}

// ResultadoSalvar é o Resultado dos comandos de salvar: a entidade tocada e a
// revisão própria que ela ficou.
type ResultadoSalvar struct {
	Tipo    string `json:"tipo"`
	ID      string `json:"id"`
	Revisao int64  `json:"revisao"`
}

// Retida explica por que uma ação aberta não foi liberada.
type Retida struct {
	ID     string `json:"id"`
	Motivo string `json:"motivo"`
}

// Escolha é a resposta de Proxima: a ação elegível (ou nenhuma) e a explicação.
type Escolha struct {
	Acao    *Acao    `json:"acao,omitempty"`
	Motivo  string   `json:"motivo"`
	Retidas []Retida `json:"retidas,omitempty"`
}

// estadoVazio devolve um Estado na revisão zero com os mapas prontos.
func estadoVazio() Estado {
	return Estado{
		Politica:   Politica{CapacidadeGlobal: 1},
		Bots:       map[string]Bot{},
		Acoes:      map[string]Acao{},
		Tentativas: map[string]Tentativa{},
		Efeitos:    map[string]Efeito{},
		Entregas:   map[string]AutoriaEntrega{},
		Fontes:     map[string]Fonte{}, Tickets: map[string]Ticket{}, Casos: map[string]Caso{},
		Objetivos: map[string]Entrega{}, Observacoes: map[string]Observacao{}, Atestes: map[string]Evidencia{},
		Propostas: map[string]PropostaPerfil{}, Avaliacoes: map[string]Avaliacao{}, Licoes: map[string]Licao{},
		Rotinas: map[string]Rotina{}, Alertas: map[string]Alerta{},
	}
}

// Dados dos comandos de execução. Agora é o relógio explícito de quem comanda.

// DadosPerfilAplicar registra a observação do perfil no runtime de um bot.
// Revisao é a revisão própria esperada do bot.
type DadosPerfilAplicar struct {
	Bot       string           `json:"bot"`
	Revisao   int64            `json:"revisao"`
	Agora     time.Time        `json:"agora"`
	Observado ObservacaoPerfil `json:"observado"`
}

// DadosClaim pede uma tentativa. Autor é a autoria real da sessão e precisa
// ser a do bot; CapacidadeGlobal é o teto de tentativas vivas, sempre explícito.
type DadosClaim struct {
	Tentativa        string    `json:"tentativa"`
	Acao             string    `json:"acao"`
	Bot              string    `json:"bot"`
	Autor            Autoria   `json:"autor"`
	Agora            time.Time `json:"agora"`
	DuracaoSeg       int       `json:"duracao_seg"`
	CapacidadeGlobal int       `json:"capacidade_global"`
}

// DadosRenovar estende o lease de uma tentativa viva.
type DadosRenovar struct {
	Tentativa  string    `json:"tentativa"`
	Fence      int64     `json:"fence"`
	Autor      Autoria   `json:"autor"`
	Agora      time.Time `json:"agora"`
	DuracaoSeg int       `json:"duracao_seg"`
}

// DadosConcluir encerra a tentativa e conclui a ação com evidência.
type DadosConcluir struct {
	Tentativa string    `json:"tentativa"`
	Fence     int64     `json:"fence"`
	Autor     Autoria   `json:"autor"`
	Agora     time.Time `json:"agora"`
	Evidencia Evidencia `json:"evidencia"`
}

// DadosExpirar registra que o lease de uma tentativa venceu.
type DadosExpirar struct {
	Tentativa string    `json:"tentativa"`
	Agora     time.Time `json:"agora"`
}

// DadosEfeitoPreparar grava a intenção antes do efeito externo.
type DadosEfeitoPreparar struct {
	Efeito    string    `json:"efeito"`
	Tentativa string    `json:"tentativa"`
	Fence     int64     `json:"fence"`
	Autor     Autoria   `json:"autor"`
	Agora     time.Time `json:"agora"`
	Adapter   string    `json:"adapter"`
	Tipo      string    `json:"tipo"`
}

// DadosEfeitoConfirmar grava o resultado visto por quem fez a chamada, ainda
// dentro do lease: confirmado ou falhou (com prova) ou incerto.
type DadosEfeitoConfirmar struct {
	Efeito    string       `json:"efeito"`
	Fence     int64        `json:"fence"`
	Autor     Autoria      `json:"autor"`
	Agora     time.Time    `json:"agora"`
	Resultado string       `json:"resultado"`
	Prova     *ProvaEfeito `json:"prova,omitempty"`
	Detalhe   string       `json:"detalhe,omitempty"`
}

// DadosEfeitoReconciliar resolve um efeito pendente com prova, mesmo depois do
// lease. Não usa fence: quem reconcilia não é a tentativa.
type DadosEfeitoReconciliar struct {
	Efeito       string       `json:"efeito"`
	Agora        time.Time    `json:"agora"`
	Resultado    string       `json:"resultado"`
	Prova        *ProvaEfeito `json:"prova,omitempty"`
	Encerramento *ProvaEfeito `json:"encerramento,omitempty"`
	Detalhe      string       `json:"detalhe,omitempty"`
	// Humano é a pessoa que atesta o encerramento informado à mão.
	Humano string `json:"humano,omitempty"`
}

// ResultadoTentativa é o Resultado dos comandos de tentativa.
type ResultadoTentativa struct {
	Tentativa string    `json:"tentativa"`
	Acao      string    `json:"acao"`
	Estado    string    `json:"estado"`
	Fence     int64     `json:"fence"`
	LeaseAte  time.Time `json:"lease_ate"`
}

// ResultadoEfeito é o Resultado dos comandos de efeito.
type ResultadoEfeito struct {
	Efeito    string `json:"efeito"`
	Estado    string `json:"estado"`
	Tentativa string `json:"tentativa"`
	Acao      string `json:"acao"`
}

// ResultadoPerfil é o Resultado de perfil.aplicar: se o observado era o declarado.
type ResultadoPerfil struct {
	Bot         string    `json:"bot"`
	Conforme    bool      `json:"conforme"`
	Conferida   bool      `json:"conferida"`
	ValidaAte   time.Time `json:"valida_ate"`
	Divergencia string    `json:"divergencia,omitempty"`
	Revisao     int64     `json:"revisao"`
}
