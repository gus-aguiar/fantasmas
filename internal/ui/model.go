package ui

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"fantasmas/internal/dados"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type Coleta func(ctx context.Context) dados.Estado

type Acoes struct {
	AbrirURL    func(string) error
	FocarAba    func(string) error
	Responder   func(chave, resposta string) (dados.Entrega, error)
	LerArquivo  func(string) ([]byte, error)
	Arquivar    func(chave string) error
	Retomar     func(c dados.Caido) error
	MarcarVisto func(pasta string) (string, error)
	// botões da gaveta máquina
	Daydreaming    func() (string, error)
	ReconectarMCPs func() error
	ProgressoMCP   func() dados.ProgressoMCP
	// configurações → atualizar app fantasmas: git pull + build + troca do binário
	Atualizar func() (dados.Resultado, error)
	// gaveta comandos: abre a aba do /dia ou do comando extra no Herdr
	Disparar func(id string) (dados.Disparo, error)
	// paleta: Faxina agora (segundo plano) e a leitura de memória do Esvaziar swap
	Faxina  func() (*dados.Faxina, error)
	Memoria func() (dados.Memoria, error)
	// gaveta pipes
	Pipes  OpsPipes
	Editar func(arquivo string) *exec.Cmd
	// gaveta configurações: tema e variáveis FANTASMAS_*
	Ajustes OpsAjustes
	// pasta das figuras do usuário (além das embutidas)
	DirFiguras string
}

type coletouMsg struct{ dados.Estado }
type tickColetaMsg struct{ gen int }
type daydreamingMsg struct {
	texto string
	err   error
}
type tickMCPMsg struct{}
type disparouMsg struct {
	dados.Disparo
	id  string
	err error
}
type faxinouMsg struct {
	f   *dados.Faxina
	err error
}
type atualizouMsg struct {
	dados.Resultado
	err error
}
type progressoMCPMsg struct{ dados.ProgressoMCP }
type tickQuadroMsg struct{}
type toastFimMsg struct{ gen int }
type respondeuMsg struct {
	dados.Entrega
	error
	chave string
}

const (
	passoQuadro = 180 * time.Millisecond
	passoMCP    = 2 * time.Second
	duraToast   = 4 * time.Second
)

type Model struct {
	coleta    Coleta
	acoes     Acoes
	intervalo time.Duration

	estado       dados.Estado
	coletando    bool
	genColeta    int
	quadro       int
	gaveta       int
	sel          int
	status       string
	largura      int
	altura       int
	aberto       *dados.Aberto
	rascunho     *textinput.Model
	opcao        int
	rolagem      int
	diagrama     bool
	enviando     string
	ajuda        bool
	toast        string
	toastCor     lipgloss.Color
	genToast     int
	filtro       *textinput.Model
	busca        string
	armado       int
	focoTexto    bool
	img          *Grafico
	imgPos       areaImg
	imgQuadro    int
	modoImg      string
	antigas      bool
	rascunhos    bool
	armadoArq    string
	armadoRet    string
	vistos       map[string]bool
	pedindoDD    bool
	vigiaMCP     bool
	armadoAtu    bool
	armadoGengar bool
	atualizando  bool
	reiniciar    string

	// fila de decisões: y 2× aprova a recomendação do topo; s manda o topo para o fim
	armadoFila string
	pulados    map[string]bool

	pipe       int
	pipeSel    int
	armadoPipe string
	form       *formPipe

	ajuste *editaAjuste

	// missao é o slug da missão em foco ("" = todas).
	missao string

	maqAberta  bool
	disparos   map[string]dados.Disparo
	armadoCmd  string
	disparando string
	relogio    func() time.Time

	// Faxina agora: rodando, e o resultado (resumo ou erro) com a hora em que terminou.
	faxinando  bool
	faxinaRes  string
	faxinaErro bool
	faxinaFim  time.Time

	// botoes é a paleta de comandos (ctrl+p ou b); selGaveta guarda a seleção da gaveta enquanto ele está aberto.
	botoes    bool
	selGaveta int
	buscaCmd  *textinput.Model
}

// Novo já nasce coletando: o Init dispara a primeira coleta.
func Novo(coleta Coleta, acoes Acoes, intervalo time.Duration) Model {
	return Model{coleta: coleta, acoes: acoes, intervalo: intervalo, coletando: true, gaveta: indiceGaveta("agora")}
}

// ComEstado devolve o modelo com um estado já coletado (usado pelo --uma-vez).
func (m Model) ComEstado(e dados.Estado) Model {
	m.estado, m.coletando = e, false
	return m
}

// ComGaveta abre o app na gaveta pedida (id desconhecido cai na primeira).
func (m Model) ComGaveta(id string) Model {
	return m.irGaveta(indiceGaveta(id))
}

// ComGrafico liga o Gengar como imagem kitty no lugar do sprite em células.
func (m Model) ComGrafico(g *Grafico) Model {
	m.img = g
	return m
}

// Grafico devolve a imagem kitty em uso (a figura pode trocar pela aba configurações), ou nil.
func (m Model) Grafico() *Grafico { return m.img }

// ComModoImagem registra o modo do Gengar para a ajuda.
func (m Model) ComModoImagem(s string) Model {
	m.modoImg = s
	return m
}

// ComStatus abre o app já com uma mensagem na linha de status.
func (m Model) ComStatus(s string) Model {
	m.status = s
	return m
}

func (m Model) comecar() tea.Cmd { return m.comecarCom(context.Background()) }

func (m Model) comecarCom(ctx context.Context) tea.Cmd {
	c := m.coleta
	return func() tea.Msg { return coletouMsg{c(ctx)} }
}

// passoDe usa o delay do quadro atual do sprite; sem sprite, o passo fixo do mascote nativo.
func passoDe(quadro int) time.Duration {
	if sp := spriteFn(96); sp != nil {
		return sp.Delay(quadro)
	}
	return passoQuadro
}

func tickQuadro(quadro int) tea.Cmd {
	return tea.Tick(passoDe(quadro), func(time.Time) tea.Msg { return tickQuadroMsg{} })
}

func (m Model) Init() tea.Cmd { return tea.Batch(m.comecar(), tickQuadro(m.quadro)) }

func (m Model) coletar() (Model, tea.Cmd) {
	if m.coletando {
		return m, nil
	}
	m.coletando = true
	ctx := context.Background()
	if Gavetas[m.gaveta].ID == "missoes" {
		// r na gaveta missões pede o tick fresco, ignorando o cache.
		ctx = dados.ComTickForcado(ctx)
	}
	return m, m.comecarCom(ctx)
}

// GavetaValida diz se id é uma gaveta conhecida (nome novo ou apelido antigo).
func GavetaValida(id string) bool {
	if _, ok := apelidosGaveta[id]; ok {
		return true
	}
	for _, g := range Gavetas {
		if g.ID == id {
			return true
		}
	}
	return false
}

// IDsGavetas lista os ids válidos, na ordem das gavetas.
func IDsGavetas() []string {
	ids := make([]string, len(Gavetas))
	for i, g := range Gavetas {
		ids[i] = g.ID
	}
	return ids
}

func indiceGaveta(id string) int {
	if novo, ok := apelidosGaveta[id]; ok {
		id = novo
	}
	for i, g := range Gavetas {
		if g.ID == id {
			return i
		}
	}
	return 0
}

func (m Model) larguraEfetiva() int {
	if m.largura > 0 {
		return m.largura
	}
	return 96
}

func (m Model) alturaEfetiva() int {
	if m.altura > 0 {
		return m.altura
	}
	return 40
}

func (m Model) temBarra() bool {
	return m.aberto == nil && m.pipe == 0 && m.form == nil && !m.ajuda && (m.ajuste != nil || m.filtro != nil || m.busca != "")
}

// alturaLista é a altura do corpo da gaveta, a mesma usada no desenho, para enter e clique baterem.
func (m Model) alturaLista() int {
	h := m.alturaCorpo()
	if m.temBarra() {
		h--
	}
	return max(1, h)
}

func (m Model) alvos() []alvo {
	if m.botoes {
		return m.alvosPaleta()
	}
	return m.montarCorpo(m.larguraEfetiva(), m.alturaLista()).alvos
}

// atual devolve a aba do Herdr e a URL do item em foco (detalhe aberto ou seleção).
func (m Model) atual() (aba, url string) {
	if m.aberto != nil {
		return abaDaChave(m.estado, m.aberto.Chave), m.urlDetalhe()
	}
	if m.pipe != 0 {
		if es := m.runAberto().Etapas; m.pipeSel >= 0 && m.pipeSel < len(es) {
			if ls := dados.LinksDoReport(es[m.pipeSel].Report); len(ls) > 0 {
				url = ls[0]
			}
			return es[m.pipeSel].Tab, url
		}
		return "", ""
	}
	if a, ok := m.selecionado(); ok {
		return a.aba, a.url
	}
	return "", ""
}

func (m Model) irAba() Model {
	aba, _ := m.atual()
	if aba == "" || m.acoes.FocarAba == nil {
		return m
	}
	return m.erro("não fui à aba: ", m.acoes.FocarAba(aba))
}

func abaDaChave(e dados.Estado, chave string) string {
	for _, t := range e.Tasks {
		if t.Extra != "" && t.Chave != "" && (chave == t.Chave || strings.HasPrefix(chave, t.Chave+"/")) {
			return t.Extra
		}
	}
	return ""
}

func (m Model) teclaFiltro(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.filtro, m.busca, m.sel = nil, "", 0
		return m, nil
	case "enter":
		m.filtro = nil
		return m, nil
	case "up":
		return m.mover(-1), nil
	case "down":
		return m.mover(1), nil
	}
	ti, cmd := m.filtro.Update(msg)
	m.filtro = &ti
	m.busca, m.sel = ti.Value(), 0
	return m.mover(0), cmd
}

func (m Model) abrirFiltro() (Model, tea.Cmd) {
	ti := textinput.New()
	ti.Prompt = ""
	ti.Placeholder = "crew, repo, PR ou título"
	ti.SetValue(m.busca)
	ti.TextStyle = st(T.Surface, T.Texto)
	ti.PlaceholderStyle = st(T.Surface, T.Dim)
	ti.Cursor.Style = lipgloss.NewStyle().Foreground(T.Acao)
	ti.Cursor.TextStyle = st(T.Surface, T.Texto)
	ti.Focus()
	m.filtro = &ti
	return m, textinput.Blink
}

func (m Model) mover(d int) Model {
	n := len(m.alvos())
	m.sel += d
	if m.sel >= n {
		m.sel = n - 1
	}
	if m.sel < 0 {
		m.sel = 0
	}
	return m
}

func (m Model) irGaveta(i int) Model {
	n := len(Gavetas)
	m.gaveta, m.sel = ((i%n)+n)%n, 0
	return m
}

func (m Model) selecionado() (alvo, bool) {
	as := m.alvos()
	if m.sel < 0 || m.sel >= len(as) {
		return alvo{}, false
	}
	return as[m.sel], true
}

func (m Model) erro(prefixo string, err error) Model {
	if err != nil {
		m.status = prefixo + err.Error()
	}
	return m
}

// PainelURL é o painel do delegate servido pelo painel.py.
const PainelURL = "http://127.0.0.1:7480/"

func (m Model) abrirURL(u string) Model {
	if u == "" || m.acoes.AbrirURL == nil {
		return m
	}
	return m.erro("não abri: ", m.acoes.AbrirURL(u))
}

func (m Model) enter() Model {
	a, ok := m.selecionado()
	switch {
	case !ok:
		return m
	case a.antigas:
		m.antigas = !m.antigas
		return m
	case a.alterna == "rascunhos":
		m.rascunhos = !m.rascunhos
		return m.mover(0)
	case a.alterna == "maquina":
		m.maqAberta = !m.maqAberta
		m.sel = 0
		return m
	case a.missao != "":
		// enter na carta abre (foca) a missão; de novo, recolhe
		if m.missao == a.missao {
			m.missao = ""
		} else {
			m.missao = a.missao
		}
		return m
	case a.pipe != 0:
		return m.abrirPipe(a.pipe)
	case a.pergunta != "":
		return m.abrirDetalhe(a.pergunta, "pergunta")
	case a.relatorio != "":
		return m.abrirDetalhe(a.relatorio, "relatorio")
	}
	return m.abrirURL(a.url)
}

// enterCmd é o enter com efeito assíncrono: os botões da gaveta máquina.
func (m Model) enterCmd() (tea.Model, tea.Cmd) {
	if a, ok := m.selecionado(); ok {
		if a.ajuste != "" {
			return m.acionarAjuste(a.ajuste)
		}
		if a.comando != "" {
			return m.acionarComando(a.comando)
		}
	}
	return m.enter(), nil
}

func (m Model) agora() time.Time {
	if m.relogio != nil {
		return m.relogio()
	}
	return time.Now()
}

// acionarComando segue o padrão armado: o primeiro enter arma, o segundo dispara.
func (m Model) acionarComando(id string) (tea.Model, tea.Cmd) {
	if id == dados.CmdSwap {
		switch mem, ok := m.memoria(); {
		case !ok || mem.SwapVazio():
			m.armadoCmd = ""
			return m, nil
		case !mem.CabeNaRAM():
			m.armadoCmd = ""
			m.status = msgPoucaRAM
			return m.mostrarToast(msgPoucaRAM, T.Erro)
		}
	}
	if id == dados.CmdFaxina && (m.faxinando || m.acoes.Faxina == nil) {
		return m, nil
	}
	if m.armadoCmd != id {
		m.armadoCmd = id
		m.status = "enter de novo confirma"
		return m, nil
	}
	m.armadoCmd = ""
	m.status = ""
	switch id {
	case cmdDaydreaming:
		return m.daydreaming()
	case cmdMCP:
		return m.reconectarMCPs()
	case cmdAtualizar:
		m.armadoAtu = true
		return m.atualizarApp()
	case dados.CmdFaxina:
		return m.faxinar()
	}
	if _, ok := dados.ComandoPorID(id); !ok || m.acoes.Disparar == nil || m.disparando != "" {
		return m, nil
	}
	m.disparando = id
	f := m.acoes.Disparar
	return m, func() tea.Msg { d, err := f(id); return disparouMsg{d, id, err} }
}

const msgPoucaRAM = "pouca RAM livre para receber o swap — rode a Faxina antes"

// memoria lê a memória agora; sem leitor ou com erro, ok=false.
func (m Model) memoria() (dados.Memoria, bool) {
	if m.acoes.Memoria == nil {
		return dados.Memoria{}, false
	}
	mem, err := m.acoes.Memoria()
	return mem, err == nil
}

// faxinar roda a faxina em segundo plano, sem aba.
func (m Model) faxinar() (tea.Model, tea.Cmd) {
	m.faxinando, m.faxinaRes, m.faxinaErro = true, "", false
	f := m.acoes.Faxina
	return m, func() tea.Msg { r, err := f(); return faxinouMsg{r, err} }
}

// Reiniciar devolve o binário novo a executar depois que o Run() termina ("" = nada).
func (m Model) Reiniciar() string { return m.reiniciar }

// atualizarApp pede confirmação: o primeiro U (ou enter) arma, o segundo roda.
func (m Model) atualizarApp() (tea.Model, tea.Cmd) {
	if m.atualizando || m.acoes.Atualizar == nil {
		return m, nil
	}
	if !m.armadoAtu {
		m.armadoAtu = true
		m.status = "U de novo confirma atualizar app fantasmas"
		return m, nil
	}
	m.armadoAtu, m.atualizando = false, true
	m.status = "atualizando…"
	f := m.acoes.Atualizar
	m2, toast := m.mostrarToast("atualizando…", T.Andamento)
	return m2, tea.Batch(toast, func() tea.Msg { r, err := f(); return atualizouMsg{r, err} })
}

// daydreaming roda fora do loop da UI: o spawn pode levar ~2 min.
func (m Model) daydreaming() (tea.Model, tea.Cmd) {
	if m.pedindoDD || m.acoes.Daydreaming == nil {
		return m, nil
	}
	m.pedindoDD = true
	m.status = "pedindo rodada do DayDreaming…"
	f := m.acoes.Daydreaming
	return m, func() tea.Msg { t, err := f(); return daydreamingMsg{t, err} }
}

func (m Model) reconectarMCPs() (tea.Model, tea.Cmd) {
	if m.acoes.ReconectarMCPs == nil {
		return m, nil
	}
	if err := m.acoes.ReconectarMCPs(); err != nil {
		return m.mostrarToast("não reconectei: "+err.Error(), T.Erro)
	}
	m.estado.MCP = dados.ProgressoMCP{Inicio: time.Now(), Rodando: true}
	m, cmd := m.vigiarMCP()
	m2, toast := m.mostrarToast("reconectando MCPs em todas as sessões…", T.Andamento)
	return m2, tea.Batch(cmd, toast)
}

// vigiarMCP liga a releitura do TSV a cada 2 s enquanto a rodada corre.
func (m Model) vigiarMCP() (Model, tea.Cmd) {
	if m.vigiaMCP || m.acoes.ProgressoMCP == nil {
		return m, nil
	}
	m.vigiaMCP = true
	return m, tea.Tick(passoMCP, func(time.Time) tea.Msg { return tickMCPMsg{} })
}

func statusDe(r respondeuMsg) string {
	switch {
	case r.error != nil:
		return "não respondi: " + r.error.Error()
	case !r.Entregue:
		return "gravado; não entregue a " + r.Crew + ": " + r.Motivo
	}
	return "entregue a " + r.Crew + ": " + r.Resposta
}

func (m Model) mostrarToast(s string, cor lipgloss.Color) (Model, tea.Cmd) {
	m.genToast++
	m.toast, m.toastCor = s, cor
	g := m.genToast
	return m, tea.Tick(duraToast, func(time.Time) tea.Msg { return toastFimMsg{g} })
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	n, cmd := m.atualizar(msg)
	if nm, ok := n.(Model); ok && nm.img != nil {
		switch msg.(type) {
		case tea.KeyMsg, tea.MouseMsg:
			nm.img.marcarEntrada()
		}
		_, redim := msg.(tea.WindowSizeMsg)
		n = nm.sincImagem(redim)
	}
	return n, cmd
}

func (m Model) atualizar(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.largura, m.altura = msg.Width, msg.Height
	case coletouMsg:
		m.estado, m.coletando = msg.Estado, false
		m.estado.Vistos = juntaVistos(m.estado.Vistos, m.vistos)
		m = m.mover(0)
		if m.estado.MCP.Rodando {
			var cmd tea.Cmd
			m, cmd = m.vigiarMCP()
			if cmd != nil {
				m.genColeta++
				g := m.genColeta
				return m, tea.Batch(cmd, tea.Tick(m.intervalo, func(time.Time) tea.Msg { return tickColetaMsg{g} }))
			}
		}
		// cada coleta reinicia a cadeia: ticks de gerações antigas morrem ao chegar.
		m.genColeta++
		g := m.genColeta
		return m, tea.Tick(m.intervalo, func(time.Time) tea.Msg { return tickColetaMsg{g} })
	case tickColetaMsg:
		if msg.gen != m.genColeta || m.coletando {
			return m, nil
		}
		return m.coletar()
	case tickQuadroMsg:
		// o gengar só anima com alguém trabalhando (ou durante a coleta); ocioso, fica parado
		if m.coletando || trabalhando(m.estado) > 0 {
			m.quadro++
		}
		return m, tickQuadro(m.quadro)
	case daydreamingMsg:
		m.pedindoDD = false
		if msg.err != nil {
			m.status = "DayDreaming: " + msg.err.Error()
			return m.mostrarToast(m.status, T.Erro)
		}
		m.status = msg.texto
		m, toast := m.mostrarToast(msg.texto, T.Ok)
		m2, col := m.coletar()
		return m2, tea.Batch(toast, col)
	case disparouMsg:
		m.disparando = ""
		k, _ := dados.ComandoPorID(msg.id)
		if msg.err != nil {
			m.status = k.Rotulo + ": " + msg.err.Error()
			return m.mostrarToast(m.status, T.Erro)
		}
		ds := map[string]dados.Disparo{}
		for k, v := range m.disparos {
			ds[k] = v
		}
		ds[msg.id] = msg.Disparo
		m.disparos = ds
		return m.mostrarToast(k.Rotulo+" aberto na aba "+msg.Nome+" · g vai à aba", T.Ok)
	case faxinouMsg:
		m.faxinando, m.faxinaFim = false, m.agora()
		switch {
		case msg.err != nil:
			m.faxinaRes, m.faxinaErro = "erro: "+Corte(dados.UmaLinha(msg.err.Error()), 40), true
		case msg.f == nil:
			m.faxinaRes = "nada a faxinar"
		default:
			m.faxinaRes = msg.f.Curta()
		}
		return m, nil
	case tickMCPMsg:
		f := m.acoes.ProgressoMCP
		return m, func() tea.Msg { return progressoMCPMsg{f()} }
	case progressoMCPMsg:
		m.estado.MCP = msg.ProgressoMCP
		if msg.Rodando {
			return m, tea.Tick(passoMCP, func(time.Time) tea.Msg { return tickMCPMsg{} })
		}
		m.vigiaMCP = false
		return m.mostrarToast("MCPs: "+resumoMCP(msg.ProgressoMCP), T.Ok)
	case atualizouMsg:
		m.atualizando = false
		if msg.err != nil {
			m.status = "não atualizei: " + msg.err.Error()
			return m.mostrarToast(m.status, T.Erro)
		}
		m.status = msg.Mensagem
		if msg.Trocou {
			m.reiniciar = msg.Binario
			return m, tea.Quit
		}
		return m.mostrarToast(msg.Mensagem, T.Ok)
	case toastFimMsg:
		if msg.gen == m.genToast {
			m.toast = ""
		}
		return m, nil
	case editouMsg:
		return m.editou(msg)
	case respondeuMsg:
		m = m.respondeu(msg)
		cor := T.Ok
		switch {
		case msg.error != nil:
			cor = T.Erro
		case !msg.Entregue:
			cor = T.Espera
		}
		return m.mostrarToast(m.status, cor)
	case tea.MouseMsg:
		return m.mouse(msg)
	case tea.KeyMsg:
		if m.ajuda {
			switch msg.String() {
			case "ctrl+c", "q":
				return m, tea.Quit
			}
			m.ajuda = false
			return m, nil
		}
		if m.botoes {
			return m.teclaBotoes(msg)
		}
		if m.aberto != nil {
			return m.teclaDetalhe(msg)
		}
		if m.form != nil {
			return m.teclaForm(msg)
		}
		if m.pipe != 0 {
			return m.teclaPipe(msg.String())
		}
		if m.ajuste != nil {
			return m.teclaAjuste(msg)
		}
		if m.filtro != nil {
			return m.teclaFiltro(msg)
		}
		return m.tecla(msg.String())
	default:
		if m.form != nil && m.form.passo == 1 {
			f := *m.form
			ti, cmd := f.campos[f.foco].Update(msg)
			f.campos[f.foco] = ti
			m.form = &f
			return m, cmd
		}
		if m.ajuste != nil {
			e := *m.ajuste
			ti, cmd := e.campo.Update(msg)
			e.campo = ti
			m.ajuste = &e
			return m, cmd
		}
		if m.rascunho != nil {
			ti, cmd := m.rascunho.Update(msg)
			m.rascunho = &ti
			return m, cmd
		}
		if m.filtro != nil {
			ti, cmd := m.filtro.Update(msg)
			m.filtro = &ti
			return m, cmd
		}
	}
	return m, nil
}

func (m Model) mouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	switch msg.Button {
	case tea.MouseButtonWheelUp, tea.MouseButtonWheelDown:
		d := 1
		if msg.Button == tea.MouseButtonWheelUp {
			d = -1
		}
		if m.aberto != nil {
			m.armado = 0
			return m.rolar(3 * d), nil
		}
		return m.mover(d), nil
	}
	if msg.Button != tea.MouseButtonLeft || msg.Action != tea.MouseActionPress {
		return m, nil
	}
	if m.ajuda {
		m.ajuda = false
		return m, nil
	}
	if m.ajuste != nil || m.botoes {
		return m, nil
	}
	q := m.montar(m.larguraEfetiva(), m.alturaEfetiva())
	armado, armadoArq := m.armado, m.armadoArq
	m.armado, m.armadoArq = 0, ""
	x, y := msg.X, msg.Y
	dentro := func(s faixaX) bool { return s.y == y && x >= s.x0 && x < s.x1 }
	switch {
	case dentro(q.atualizar):
		return m.coletar()
	case dentro(q.voltar):
		if m.pipe != 0 || m.form != nil {
			return m.fecharPipe(), nil
		}
		return m.fecharDetalhe(), nil
	case dentro(q.irAba):
		return m.irAba(), nil
	case dentro(q.arquivar):
		m.armadoArq = armadoArq
		return m.arquivar()
	case dentro(q.abrir):
		_, u := m.atual()
		return m.abrirURL(u), nil
	case y == q.abasY && len(q.abas) > 0:
		for i, a := range q.abas {
			if x >= a[0] && x < a[1] {
				return m.fecharDetalhe().irGaveta(i), nil
			}
		}
		return m, nil
	}
	r := y - q.topo
	if r < 0 || r >= len(q.dono) || q.dono[r] < 0 {
		return m, nil
	}
	if m.form != nil {
		return m, nil
	}
	if m.pipe != 0 {
		m.pipeSel = q.dono[r]
		return m, nil
	}
	if m.aberto != nil {
		if m.rascunho != nil {
			return m, nil
		}
		m.opcao, m.armado, m.focoTexto = q.dono[r], armado, false
		return m.teclaDetalhe(tea.KeyMsg{Type: tea.KeyEnter})
	}
	m.sel = q.dono[r]
	return m.enterCmd()
}

func (m Model) tecla(k string) (tea.Model, tea.Cmd) {
	armadoArq, armadoRet, armadoAtu := m.armadoArq, m.armadoRet, m.armadoAtu
	armadoGengar, armadoCmd, armadoFila := m.armadoGengar, m.armadoCmd, m.armadoFila
	m.armadoArq, m.armadoRet, m.armadoAtu, m.armadoGengar, m.armadoCmd, m.armadoFila = "", "", false, false, "", ""
	switch k {
	case "y":
		if Gavetas[m.gaveta].ID == "agora" {
			m.armadoFila = armadoFila
			return m.aprovarFila()
		}
	case "s":
		if Gavetas[m.gaveta].ID == "agora" {
			return m.pularFila()
		}
	case "U":
		m.armadoAtu = armadoAtu
		return m.atualizarApp()
	case "enter":
		if a, ok := m.selecionado(); ok && a.comando != "" {
			m.armadoCmd = armadoCmd
		}
		return m.enterCmd()
	case "R":
		m.armadoRet = armadoRet
		return m.retomar()
	case "x":
		m.armadoArq = armadoArq
		return m.arquivar()
	case "a":
		if Gavetas[m.gaveta].ID == "agora" {
			m.antigas = !m.antigas
			return m.mover(0), nil
		}
	case "n":
		if Gavetas[m.gaveta].ID == "missoes" || m.missao != "" {
			return m.abrirForm()
		}
	case "N":
		if Gavetas[m.gaveta].ID == "missoes" || m.missao != "" {
			return m.pedeGengar(armadoGengar)
		}
	case "e":
		if Gavetas[m.gaveta].ID == "missoes" {
			return m.editarPipeline()
		}
	case "m":
		if Gavetas[m.gaveta].ID == "missoes" {
			return m.abrirFormMissao()
		}
	case "v":
		if a, ok := m.selecionado(); ok && Gavetas[m.gaveta].ID == "missoes" {
			if a.vetoDe != "" {
				return m.abrirVeto(a)
			}
			if a.decisao {
				return m.mostrarToast("nada para vetar nesta decisão", T.Sub)
			}
		}
	case "d":
		if Gavetas[m.gaveta].ID == "prs" {
			m.rascunhos = !m.rascunhos
			return m.mover(0), nil
		}
	case "q", "ctrl+c":
		return m, tea.Quit
	case "?":
		m.ajuda = true
		return m, nil
	case "/":
		return m.abrirFiltro()
	case "esc":
		if m.busca == "" {
			m.missao = ""
		}
		m.busca, m.sel = "", 0
		return m, nil
	case "r":
		return m.coletar()
	case "left", "h":
		return m.irGaveta(m.gaveta - 1), nil
	case "right", "l":
		return m.irGaveta(m.gaveta + 1), nil
	case "up", "k":
		return m.mover(-1), nil
	case "down", "j":
		return m.mover(1), nil
	case "D":
		return m.daydreaming()
	case "M":
		return m.reconectarMCPs()
	case "o":
		if a, ok := m.selecionado(); ok {
			return m.abrirURL(a.url), nil
		}
	case "g":
		return m.irAba(), nil
	case "p":
		return m.abrirURL(PainelURL), nil
	case "b", "ctrl+p":
		return m.abrirBotoes(), nil
	}
	if len(k) == 1 && k[0] >= '1' && k[0] <= '9' && int(k[0]-'1') < len(Gavetas) {
		return m.irGaveta(int(k[0] - '1')), nil
	}
	return m, nil
}

func (m Model) montarCorpo(largura, altura int) *corpo {
	c := &corpo{largura: largura, filtro: normaliza(m.busca), antigasAbertas: m.antigas, rascunhos: m.rascunhos, pulados: m.pulados}
	e := m.estadoVisto()
	c.desc = Gavetas[m.gaveta].Descricao
	switch Gavetas[m.gaveta].ID {
	case "missoes":
		gavetaMissoes(c, m.estado, m.missao)
	case "agora":
		gavetaAgora(c, e, altura)
	case "prs":
		gavetaPRs(c, e)
	case "maquina":
		gavetaMaquinaToda(c, e, m.maqAberta)
	case "configuracoes":
		gavetaAjustes(c, m.acoes.Ajustes)
		gavetaAcoes(c, e, m.estadoCmds())
	}
	if c.desc != "" {
		// gaveta sem seção (ex.: missões desligada): a descrição vira o título do topo
		desc, nome := c.desc, Gavetas[m.gaveta].Nome
		c.desc = ""
		topo := linha{item: -1, desenha: func(bg lipgloss.Color) string {
			return st(bg, T.Secundario()).Bold(true).Render(strings.ToUpper(nome)) + st(bg, T.Dim).Render("  "+desc)
		}}
		branco := linha{item: -1, desenha: func(lipgloss.Color) string { return "" }}
		c.linhas = append([]linha{topo, branco}, c.linhas...)
	}
	if c.filtro != "" && c.vis == 0 {
		c.branco()
		c.vazio("nada bate com “" + strings.TrimSpace(m.busca) + "”")
	}
	return c
}

func esqueleto(largura, altura int) []string {
	n := 8
	if largura < 70 {
		n = 4
	}
	var out []string
	for i := 0; i < n && i < altura; i++ {
		w := largura - 4 - (i%3)*6
		if w < 1 {
			w = 1
		}
		out = append(out, encaixa(st(T.Base, T.Sel).Render("▌ "+strings.Repeat("░", w)), largura, T.Base))
	}
	return out
}

// corpoLinhas devolve as linhas visíveis da gaveta e, para cada uma, o item dono (ou -1).
func (m Model) corpoLinhas(largura, altura int) ([]string, []int) {
	// a gaveta configurações não depende da coleta: aparece já na abertura.
	if m.estado.At.IsZero() && Gavetas[m.gaveta].ID != "configuracoes" {
		ls := esqueleto(largura, altura)
		dono := make([]int, len(ls))
		for i := range dono {
			dono[i] = -1
		}
		return ls, dono
	}
	c := m.montarCorpo(largura, altura)
	ini, fim := -1, -1
	for i, l := range c.linhas {
		if l.item == m.sel {
			if ini < 0 {
				ini = i
			}
			fim = i
		}
	}
	desl := 0
	if fim >= altura {
		desl = fim - altura + 1
	}
	if ini >= 0 && ini < desl {
		desl = ini
	}
	var out []string
	var dono []int
	for i := desl; i < len(c.linhas) && len(out) < altura; i++ {
		l := c.linhas[i]
		bg := T.Base
		sel := l.item >= 0 && l.item == m.sel
		if sel {
			bg = T.Sel
		}
		s := espacos(1, bg) + l.desenha(bg)
		if sel && i == ini && l.item < len(c.alvos) {
			a := c.alvos[l.item]
			b := botoesItem(bg, a, m.armadoArq)
			if d := dicaItem(a); d != "" {
				// a dica de teclado substitui os botões ir à aba / abrir
				b = st(bg, T.Dim).Render(d)
			}
			if b != "" && largura-lipgloss.Width(b)-3 >= 16 {
				w := largura - lipgloss.Width(b) - 3
				if l.estreita != nil {
					s = espacos(1, bg) + l.estreita(bg, w-1)
				}
				s = encaixa(s, w, bg) + espacos(2, bg) + b
			}
		}
		out = append(out, encaixa(s, largura, bg))
		dono = append(dono, l.item)
	}
	return out, dono
}

func (m Model) ajudaLinhas(largura int) []string {
	k := func(t, d string) string { return Col("  "+t, 16) + d }
	ls := []string{
		"teclado",
		k("1-5  ← →", "abas: 1 agora · 2 missões · 3 PRs · 4 máquina · 5 configurações"),
		k("↑ ↓", "escolhe o item"),
		k("enter", "abre · responde"),
		k("esc", "volta"),
		k("ctrl+p", "comandos"),
		k("r", "atualiza agora"),
		k("q", "sai"),
		"",
		"nas linhas selecionadas aparecem os atalhos de cada item",
		"",
		"? fecha · qualquer tecla ou clique também",
	}
	if m.modoImg != "" {
		ls = append(ls, "", nomeCoordenador+": "+m.modoImg)
	}
	out := make([]string, len(ls))
	for i, l := range ls {
		cor := T.Sub
		switch {
		case l == "teclado":
			out[i] = encaixa(espacos(2, T.Base)+rotuloSecao(l), largura, T.Base)
			continue
		case strings.HasPrefix(l, "?") || strings.HasPrefix(l, "nas linhas"):
			cor = T.Dim
		}
		out[i] = encaixa(espacos(2, T.Base)+st(T.Base, cor).Render(l), largura, T.Base)
	}
	return out
}

type faixaX struct{ y, x0, x1 int }

// tela é o quadro desenhado mais o mapa de cliques.
type tela struct {
	linhas    []string
	topo      int
	dono      []int
	abas      [][2]int
	abasY     int
	atualizar faixaX
	voltar    faixaX
	irAba     faixaX
	abrir     faixaX
	arquivar  faixaX
	img       areaImg
}

func (m Model) linhasTopo(largura, altura int) ([]string, areaImg) {
	status := Corte(m.status, largura)
	if m.aberto != nil || m.ajuda || m.pipe != 0 || m.form != nil {
		return []string{TopoCompacto(m.estado, largura, m.quadro, m.coletando, status)}, areaImg{}
	}
	ls, area := topoArea(m.estado, largura, altura, m.quadro, m.coletando, status, m.img != nil)
	if m.missao != "" {
		ls = append(ls, seloMissao(m.estado, m.missao, largura))
	}
	return ls, area
}

// achar devolve a faixa da primeira linha que contém s.
func achar(ls []string, s string, largura int) faixaX {
	for y, l := range ls {
		p := ansi.Strip(l)
		if i := strings.Index(p, s); i >= 0 {
			x := lipgloss.Width(p[:i])
			return faixaX{y, x, x + lipgloss.Width(s)}
		}
	}
	return faixaX{y: -1}
}

func (m Model) montar(largura, altura int) tela {
	var q tela
	q.atualizar, q.voltar, q.irAba, q.abrir, q.arquivar = faixaX{y: -1}, faixaX{y: -1}, faixaX{y: -1}, faixaX{y: -1}, faixaX{y: -1}
	if largura <= 0 || altura <= 0 {
		return q
	}
	topo, area := m.linhasTopo(largura, altura)
	if len(topo) > altura-1 {
		topo = topo[:max(0, altura-1)]
	}
	rodape, xs := rodapeAbas(Gavetas[m.gaveta].ID, largura)
	q.abas, q.abasY = xs, altura-1
	q.topo = len(topo)
	if area.ok && area.y+area.r <= q.topo {
		q.img = area
	}
	q.atualizar = achar(topo, "↻", largura)
	if m.aberto != nil || m.ajuda || m.pipe != 0 || m.form != nil {
		q.voltar = achar(topo, Voltar, largura)
	}
	h := altura - 1 - len(topo)
	linhas := append([]string{}, topo...)
	if h > 0 {
		var corpo []string
		switch {
		case m.ajuda:
			corpo = m.ajudaLinhas(largura)
		case m.aberto != nil:
			corpo, q.dono = m.detalheLinhas(largura, h)
		case m.form != nil:
			corpo = m.formLinhas(largura, h)
		case m.pipe != 0:
			corpo, q.dono = m.pipeLinhas(largura, h)
		default:
			hl := h
			if m.temBarra() && h > 1 {
				hl = h - 1
			}
			corpo, q.dono = m.corpoLinhas(largura, hl)
			for len(corpo) < hl {
				corpo = append(corpo, espacos(largura, T.Base))
			}
		}
		if len(corpo) > h {
			corpo = corpo[:h]
		}
		for len(corpo) < h {
			corpo = append(corpo, espacos(largura, T.Base))
		}
		barra := m.temBarra() && h > 1
		if barra {
			if m.ajuste != nil {
				corpo[h-1] = m.linhaAjuste(largura)
			} else {
				corpo[h-1] = m.linhaFiltro(largura)
			}
		}
		if m.toast != "" {
			y := h - 1
			if barra {
				y = h - 2
			}
			corpo[y] = m.linhaToast(largura)
		}
		linhas = append(linhas, corpo...)
	}
	linhas = append(linhas, rodape)
	for i, l := range linhas {
		if lipgloss.Width(l) > largura {
			linhas[i] = encaixa(l, largura, T.Base)
		}
	}
	if m.botoes {
		q.dono, q.img = nil, areaImg{}
		linhas = m.sobreporPaleta(linhas, largura, len(linhas))
	}
	q.linhas = linhas
	if !m.ajuda {
		q.irAba = achar(linhas, BotaoAba, largura)
		q.abrir = achar(linhas, BotaoAbrir, largura)
		if q.arquivar = achar(linhas, BotaoConfirmaArq, largura); q.arquivar.y < 0 {
			q.arquivar = achar(linhas, BotaoArquivar, largura)
		}
	}
	return q
}

const (
	BotaoAba         = "ir à aba →"
	BotaoAbrir       = "abrir ↗"
	BotaoArquivar    = "arquivar ✕"
	BotaoConfirmaArq = "confirma arquivar?"
)

// botoes desenha os botões de ação do item; sem aba ou URL, o botão não aparece.
func botoes(bg lipgloss.Color, aba, url bool) string {
	var ps []string
	if aba {
		ps = append(ps, st(bg, T.Acao).Render(BotaoAba))
	}
	if url {
		ps = append(ps, st(bg, T.Info).Render(BotaoAbrir))
	}
	return strings.Join(ps, espacos(2, bg))
}

func (m Model) linhaFiltro(largura int) string {
	c := m.montarCorpo(largura, m.alturaLista())
	conta := fmt.Sprintf("%d de %d", c.vis, c.total)
	if m.filtro == nil {
		conta += " · esc limpa"
	}
	dir := st(T.Surface, T.Dim).Render(conta + " ")
	esq := st(T.Surface, T.Acao).Bold(true).Render(" / ")
	w := max(1, largura-lipgloss.Width(esq)-lipgloss.Width(dir)-1)
	var meio string
	if m.filtro != nil {
		ti := *m.filtro
		ti.Width = max(1, w-1)
		meio = ti.View()
	} else {
		meio = st(T.Surface, T.Texto).Render(Corte(m.busca, w))
	}
	meio = encaixa(meio, w, T.Surface)
	return encaixa(esq+meio+espacos(1, T.Surface)+dir, largura, T.Surface)
}

var semAcento = strings.NewReplacer("á", "a", "à", "a", "â", "a", "ã", "a", "é", "e", "ê", "e", "í", "i", "ó", "o", "ô", "o", "õ", "o", "ú", "u", "ü", "u", "ç", "c")

func normaliza(s string) string { return semAcento.Replace(strings.ToLower(strings.TrimSpace(s))) }

func (m Model) linhaToast(largura int) string {
	g := "●"
	if m.toastCor == T.Erro {
		g = "✗"
	}
	s := st(T.Surface, m.toastCor).Bold(true).Render(" "+g+" ") + st(T.Surface, T.Texto).Render(Corte(m.toast, largura-6)+" ")
	return encaixa(espacos(1, T.Base)+s, largura, T.Base)
}

// Render desenha o quadro com exatamente `altura` linhas, a última sendo o rodapé.
func (m Model) Render(largura, altura int) string {
	return strings.Join(m.montar(largura, altura).linhas, "\n")
}

func (m Model) View() string { return m.Render(m.largura, m.altura) }

func botoesItem(bg lipgloss.Color, a alvo, armadoArq string) string {
	b := botoes(bg, a.aba != "", a.url != "")
	if a.arquivar == "" {
		return b
	}
	arq := st(bg, T.Erro).Render(BotaoArquivar)
	if armadoArq == a.arquivar {
		arq = st(bg, T.Erro).Bold(true).Render(BotaoConfirmaArq)
	}
	if b == "" {
		return arq
	}
	return b + espacos(2, bg) + arq
}

// arquivar pede confirmação: o primeiro x (ou clique) arma, o segundo grava.
func (m Model) retomar() (tea.Model, tea.Cmd) {
	a, ok := m.selecionado()
	if !ok || a.retomar == "" {
		m.armadoRet = ""
		return m, nil
	}
	var c dados.Caido
	for _, x := range m.estado.Caidos {
		if x.Nome == a.retomar {
			c = x
		}
	}
	if c.SessionID == "" || c.Pane == "" {
		m.armadoRet = ""
		return m.mostrarToast("sem session_id; retome à mão", T.Espera)
	}
	if m.armadoRet != c.Nome {
		m.armadoRet = c.Nome
		m.status = "R de novo confirma retomar " + c.Nome
		return m, nil
	}
	m.armadoRet = ""
	if m.acoes.Retomar == nil {
		return m.mostrarToast("não retomei: sem como retomar nesta máquina", T.Erro)
	}
	if err := m.acoes.Retomar(c); err != nil {
		return m.mostrarToast("não retomei: "+err.Error(), T.Erro)
	}
	var resto []dados.Caido
	for _, x := range m.estado.Caidos {
		if x.Nome != c.Nome {
			resto = append(resto, x)
		}
	}
	m.estado.Caidos = resto
	m.status = "retomando " + c.Nome
	m = m.mover(0)
	return m.mostrarToast("retomando "+c.Nome+" no pane "+c.Pane, T.Ok)
}

func (m Model) arquivar() (tea.Model, tea.Cmd) {
	a, ok := m.selecionado()
	if !ok || a.arquivar == "" {
		m.armadoArq = ""
		return m, nil
	}
	if m.armadoArq != a.arquivar {
		m.armadoArq = a.arquivar
		m.status = "x de novo (ou clique) confirma arquivar"
		return m, nil
	}
	m.armadoArq = ""
	if m.acoes.Arquivar != nil {
		if err := m.acoes.Arquivar(a.arquivar); err != nil {
			return m.mostrarToast("não arquivei: "+err.Error(), T.Erro)
		}
	}
	var resto []dados.Linha
	for _, p := range m.estado.Esperando {
		if p.Chave != a.arquivar {
			resto = append(resto, p)
		}
	}
	m.estado.Esperando = resto
	m.status = "arquivada"
	m = m.mover(0)
	return m.mostrarToast("arquivada, sem aviso a ninguém", T.Ok)
}

// topoFila é o alvo da decisão no topo da fila de esperando você (o que o y aprova e o s pula).
func (m Model) topoFila() (alvo, bool) {
	for _, a := range m.alvos() {
		if a.topo {
			return a, true
		}
	}
	return alvo{}, false
}

// aprovarFila responde a decisão do topo com a opção que o agente recomendou; pede o y duas vezes.
func (m Model) aprovarFila() (tea.Model, tea.Cmd) {
	a, ok := m.topoFila()
	if !ok || a.fila == "" {
		m.armadoFila = ""
		m.status = "nada para aprovar com y: abra a decisão com enter"
		return m, nil
	}
	rec := m.estado.Recs[a.fila]
	if m.armadoFila != a.fila {
		m.armadoFila = a.fila
		m.status = "y de novo aprova: " + rec.Texto
		return m, nil
	}
	m.armadoFila = ""
	if m.acoes.Responder == nil {
		m.status = "não respondi: sem como responder nesta máquina"
		return m, nil
	}
	if m.enviando == a.fila {
		return m, nil
	}
	f, chave, texto := m.acoes.Responder, a.fila, rec.Texto
	m.status, m.enviando = "enviando…", chave
	return m, func() tea.Msg {
		e, err := f(chave, texto)
		return respondeuMsg{Entrega: e, error: err, chave: chave}
	}
}

// pularFila manda a decisão do topo para o fim da fila, sem responder.
func (m Model) pularFila() (tea.Model, tea.Cmd) {
	a, ok := m.topoFila()
	chave := a.fila
	if chave == "" {
		chave = a.pergunta
	}
	if !ok || chave == "" {
		return m, nil
	}
	pulados := map[string]bool{}
	for k, v := range m.pulados {
		pulados[k] = v
	}
	// quem já foi pulado e voltou ao topo sai da lista, para a fila girar
	if pulados[chave] {
		for k := range pulados {
			delete(pulados, k)
		}
	}
	pulados[chave] = true
	m.pulados = pulados
	m.status = "pulada: volta no fim da fila"
	return m.mover(0), nil
}
