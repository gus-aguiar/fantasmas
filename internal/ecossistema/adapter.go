package ecossistema

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// Runner executa um comando externo por argv, sem shell. É injetável: os
// testes usam um falso. O dados.ExecRunner do app satisfaz esta interface.
type Runner interface {
	Run(ctx context.Context, argv ...string) (stdout string, err error)
}

// Capacidades é o que o adapter observou de si agora. Sem Observadas, sem
// Versao ou sem Habilitado, nada é despachado. Motivo explica o que falta.
type Capacidades struct {
	Adapter    string `json:"adapter"`
	Versao     string `json:"versao,omitempty"`
	Observadas bool   `json:"observadas"`
	Habilitado bool   `json:"habilitado"`
	Consulta   bool   `json:"consulta"`
	Motivo     string `json:"motivo,omitempty"`
}

// PedidoExecucao é o que o adapter recebe para iniciar uma tentativa. Não há
// linha de comando livre: o adapter monta a chamada a partir destes campos.
type PedidoExecucao struct {
	Chave     string `json:"chave"`
	Tentativa string `json:"tentativa"`
	Acao      string `json:"acao"`
	Bot       string `json:"bot"`
	Missao    string `json:"missao,omitempty"`
	Resumo    string `json:"resumo"`
	Fence     int64  `json:"fence"`
}

// ResultadoExecucao é o que o adapter sabe do efeito: confirmado ou falhou só
// com Prova; no resto, incerto.
type ResultadoExecucao struct {
	Estado string       `json:"estado"`
	Prova  *ProvaEfeito `json:"prova,omitempty"`
	// Encerramento só é preenchido quando o runtime prova que a chave acabou
	// de vez (cancelada ou finalizada) e não pode mais iniciar.
	Encerramento *ProvaEfeito `json:"encerramento,omitempty"`
	Detalhe      string       `json:"detalhe,omitempty"`
}

// Adapter é a fronteira com um runtime de execução. Capacidades e
// PerfilAplicado devolvem o que foi observado agora, não o que foi declarado.
// De Iniciar, só ErrRecusado prova que nada foi iniciado; qualquer outro erro
// é ambíguo. Consultar procura pela chave de correlação e não inicia nada.
type Adapter interface {
	Capacidades(ctx context.Context) (Capacidades, error)
	PerfilAplicado(ctx context.Context, b Bot) (ObservacaoPerfil, error)
	Iniciar(ctx context.Context, p PedidoExecucao) (ResultadoExecucao, error)
	Consultar(ctx context.Context, chave string) (ResultadoExecucao, error)
}

// VerificadorPerfil observa, fora do Herdr, o perfil instalado para um bot.
type VerificadorPerfil interface {
	PerfilObservado(ctx context.Context, b Bot) (ObservacaoPerfil, error)
}

// harnessesAceitos são os executáveis que o adapter do Herdr sabe iniciar.
var harnessesAceitos = map[string]bool{"claude": true}

// AdapterHerdr inicia tentativas em abas do Herdr. O valor zero é desligado e
// não chama nada. O Herdr não expõe o perfil do runtime: sem Verificador, o
// perfil não é observável e o despacho fica bloqueado. Criar a aba e enviar o
// comando são duas chamadas sem ID idempotente; confirmado aqui quer dizer que
// o Herdr aceitou o envio ao pane, não que o agente rodou.
type AdapterHerdr struct {
	Runner     Runner
	Habilitado bool
	Workspace  string
	Dir        string
	Harness    string
	// ComandoVersao é o argv que mostra a versão do Herdr, por exemplo
	// herdr --version. Sem ele, a versão não é observada.
	ComandoVersao []string
	Verificador   VerificadorPerfil
	// Agora é o relógio das provas; vazio usa time.Now.
	Agora func() time.Time
}

// Capacidades observa a versão do Herdr. Desligado, não chama o runner.
func (a *AdapterHerdr) Capacidades(ctx context.Context) (Capacidades, error) {
	c := Capacidades{Adapter: "herdr"}
	switch {
	case !a.Habilitado:
		c.Motivo = "adapter do Herdr desligado"
		return c, nil
	case a.Runner == nil:
		c.Motivo = "adapter do Herdr sem runner"
		return c, nil
	}
	c.Habilitado, c.Consulta = true, true
	if len(a.ComandoVersao) < 2 || a.ComandoVersao[0] != "herdr" {
		c.Motivo = "sem comando de versão do Herdr configurado"
		return c, nil
	}
	saida, err := a.Runner.Run(ctx, a.ComandoVersao...)
	versao := strings.TrimSpace(saida)
	switch {
	case err != nil:
		c.Motivo = "versão do Herdr não observada: " + err.Error()
	case versao == "":
		c.Motivo = "o Herdr não informou a versão"
	default:
		c.Versao, c.Observadas = versao, true
	}
	return c, nil
}

// PerfilAplicado delega ao verificador externo. Sem ele, devolve ErrSemProva.
func (a *AdapterHerdr) PerfilAplicado(ctx context.Context, b Bot) (ObservacaoPerfil, error) {
	if a.Verificador == nil {
		return ObservacaoPerfil{}, fmt.Errorf("%w: o Herdr não expõe o perfil do runtime e não há verificador configurado", ErrSemProva)
	}
	return a.Verificador.PerfilObservado(ctx, b)
}

// recusaHerdr confere a configuração antes de qualquer chamada.
func (a *AdapterHerdr) recusaHerdr() error {
	switch {
	case !a.Habilitado:
		return fmt.Errorf("%w: adapter do Herdr desligado", ErrRecusado)
	case a.Runner == nil:
		return fmt.Errorf("%w: adapter do Herdr sem runner", ErrRecusado)
	case a.Workspace == "" || strings.HasPrefix(a.Workspace, "-") || temControle(a.Workspace):
		return fmt.Errorf("%w: workspace do Herdr ausente ou inválido", ErrRecusado)
	}
	return nil
}

// Iniciar cria uma aba sem foco, rotulada com a chave de correlação, e envia o
// harness com um texto fixo montado dos campos do pedido, entre aspas simples
// POSIX. Falha depois da primeira chamada é ambígua e não é repetida.
func (a *AdapterHerdr) Iniciar(ctx context.Context, p PedidoExecucao) (ResultadoExecucao, error) {
	if err := a.recusaHerdr(); err != nil {
		return ResultadoExecucao{}, err
	}
	switch {
	case !filepath.IsAbs(a.Dir) || temControle(a.Dir):
		return ResultadoExecucao{}, fmt.Errorf("%w: diretório de trabalho precisa ser caminho absoluto", ErrRecusado)
	case !harnessesAceitos[a.Harness]:
		return ResultadoExecucao{}, fmt.Errorf("%w: harness %q fora da lista aceita", ErrRecusado, a.Harness)
	case !chaveSegura.MatchString(p.Chave):
		return ResultadoExecucao{}, fmt.Errorf("%w: chave de correlação %q não serve", ErrRecusado, p.Chave)
	case temControle(p.Resumo) || temControle(p.Acao) || temControle(p.Tentativa):
		return ResultadoExecucao{}, fmt.Errorf("%w: texto do pedido com quebra de linha ou caractere de controle", ErrRecusado)
	}
	rotulo := rotuloHerdr(p.Chave)
	incerto := func(formato string, args ...any) (ResultadoExecucao, error) {
		err := fmt.Errorf(formato, args...)
		return ResultadoExecucao{Estado: EfeitoIncerto, Detalhe: err.Error()}, err
	}

	saida, err := a.Runner.Run(ctx, "herdr", "tab", "create", "--workspace", a.Workspace, "--cwd", a.Dir,
		"--label", rotulo, "--env", "ECOSSISTEMA_CHAVE="+p.Chave, "--no-focus")
	if err != nil {
		return incerto("herdr tab create falhou sem dizer se a aba %s existe: %v", rotulo, err)
	}
	var v struct {
		Result struct {
			RootPane struct {
				ID string `json:"pane_id"`
			} `json:"root_pane"`
			Tab struct {
				ID string `json:"tab_id"`
			} `json:"tab"`
		} `json:"result"`
	}
	if json.Unmarshal([]byte(saida), &v) != nil || v.Result.RootPane.ID == "" {
		return incerto("herdr tab create não devolveu o pane da aba %s; o comando não foi enviado", rotulo)
	}
	pane, aba := v.Result.RootPane.ID, v.Result.Tab.ID
	texto := fmt.Sprintf("Ecossistema: chave %s, ação %s, tentativa %s, fence %d. %s", p.Chave, p.Acao, p.Tentativa, p.Fence, p.Resumo)
	if _, err := a.Runner.Run(ctx, "herdr", "pane", "run", pane, a.Harness+" "+aspasPosix(texto)); err != nil {
		return incerto("aba %s (pane %s) criada, mas o envio do comando falhou sem dizer se chegou: %v", aba, pane, err)
	}
	agora := time.Now
	if a.Agora != nil {
		agora = a.Agora
	}
	return ResultadoExecucao{Estado: EfeitoConfirmado,
		Prova:   &ProvaEfeito{Referencia: fmt.Sprintf("herdr aba %s pane %s rótulo %s", aba, pane, rotulo), Fonte: "herdr pane run", Em: agora()},
		Detalhe: "o Herdr aceitou o envio do comando ao pane"}, nil
}

// Consultar lista as abas do workspace e procura o rótulo da chave. Nunca
// confirma nem descarta: aba vista não prova que o comando chegou, e aba
// ausente não prova que nada rodou. O detalhe diz o que foi visto, para a
// reconciliação com prova de quem conferiu.
func (a *AdapterHerdr) Consultar(ctx context.Context, chave string) (ResultadoExecucao, error) {
	if err := a.recusaHerdr(); err != nil {
		return ResultadoExecucao{}, err
	}
	if !chaveSegura.MatchString(chave) {
		return ResultadoExecucao{}, fmt.Errorf("%w: chave de correlação %q não serve", ErrInvalido, chave)
	}
	saida, err := a.Runner.Run(ctx, "herdr", "tab", "list", "--workspace", a.Workspace)
	if err != nil {
		return ResultadoExecucao{}, fmt.Errorf("herdr tab list: %w", err)
	}
	rotulo := rotuloHerdr(chave)
	var v struct {
		Result struct {
			Tabs []struct {
				ID    string `json:"tab_id"`
				Label string `json:"label"`
			} `json:"tabs"`
		} `json:"result"`
	}
	res := ResultadoExecucao{Estado: EfeitoIncerto}
	if json.Unmarshal([]byte(saida), &v) != nil || v.Result.Tabs == nil {
		res.Detalhe = "listagem de abas do Herdr em formato não reconhecido; nada se conclui sobre " + rotulo
		return res, nil
	}
	for _, t := range v.Result.Tabs {
		if t.Label == rotulo {
			res.Detalhe = fmt.Sprintf("aba %s com o rótulo %s existe; isso não prova que o comando foi entregue", t.ID, rotulo)
			return res, nil
		}
	}
	res.Detalhe = fmt.Sprintf("nenhuma aba com o rótulo %s na listagem; isso não prova que nada foi iniciado", rotulo)
	return res, nil
}

// rotuloHerdr é o rótulo rastreável da aba de uma chave de correlação.
func rotuloHerdr(chave string) string { return "eco-" + chave }

// aspasPosix devolve o texto como uma única palavra literal de shell POSIX.
func aspasPosix(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// temControle diz se há quebra de linha ou outro caractere de controle.
func temControle(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f })
}
