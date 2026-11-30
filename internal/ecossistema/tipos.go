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
	AcaoConcluida    = "concluida"
	AcaoCancelada    = "cancelada"
)

// Estados de uma tentativa.
const (
	TentativaAtiva      = "ativa"
	TentativaEncerrada  = "encerrada"
	TentativaAbandonada = "abandonada"
)

// Tipos de comando desta fatia.
const (
	CmdBotSalvar  = "bot.salvar"
	CmdAcaoSalvar = "acao.salvar"
)

// Estado é o snapshot durável. Revisao é a revisão global: sobe um a cada
// comando aceito. Cada entidade mutável guarda também a própria revisão.
type Estado struct {
	Revisao    int64                `json:"revisao"`
	Bots       map[string]Bot       `json:"bots"`
	Acoes      map[string]Acao      `json:"acoes"`
	Tentativas map[string]Tentativa `json:"tentativas"`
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

// AutoriaEntrega liga uma entrega à tentativa e à autoria real que a produziu.
type AutoriaEntrega struct {
	Acao      string    `json:"acao"`
	Tentativa string    `json:"tentativa"`
	Bot       string    `json:"bot"`
	Autor     Autoria   `json:"autor"`
	Em        time.Time `json:"em"`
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
	Versao      int64     `json:"versao"`
	Resumo      string    `json:"resumo"`
	Fonte       string    `json:"fonte"`
	ConferidoEm time.Time `json:"conferido_em"`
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
	ID           string     `json:"id"`
	Missao       string     `json:"missao,omitempty"`
	Pai          string     `json:"pai,omitempty"`
	Resumo       string     `json:"resumo"`
	Ator         string     `json:"ator"`
	Comunicador  string     `json:"comunicador,omitempty"`
	Bot          string     `json:"bot,omitempty"`
	Condicao     *Condicao  `json:"condicao,omitempty"`
	Dependencias []string   `json:"dependencias,omitempty"`
	Prioridade   int        `json:"prioridade"`
	Prazo        *time.Time `json:"prazo,omitempty"`
	Rank         int64      `json:"rank"`
	Estado       string     `json:"estado"`
	Revisao      int64      `json:"revisao"`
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
		Bots:       map[string]Bot{},
		Acoes:      map[string]Acao{},
		Tentativas: map[string]Tentativa{},
	}
}
