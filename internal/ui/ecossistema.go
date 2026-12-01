package ui

import (
	"fmt"
	"strings"
	"time"

	"fantasmas/internal/dados"
	"fantasmas/internal/ecossistema"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Modo ecossistema: a TUI só lê a projeção (ecossistema.Projecao) que o domínio
// calcula. Seção, quem age, próximo passo e causa vêm prontos; aqui nada é
// reclassificado, e abrir ou navegar não grava, não dispara e não consulta nada.

// secaoEco descreve como uma seção da projeção aparece na gaveta agora.
type secaoEco struct {
	titulo, glifo string
	cor           func() lipgloss.Color
	itens         func(ecossistema.Projecao) []ecossistema.Item
}

var secoesAgoraEco = []secaoEco{
	{"Precisam de você", "▲", func() lipgloss.Color { return T.Espera }, func(p ecossistema.Projecao) []ecossistema.Item { return p.Atencao }},
	{"Em andamento", "●", func() lipgloss.Color { return T.Info }, func(p ecossistema.Projecao) []ecossistema.Item { return p.Andamento }},
	{"Em espera", "◌", func() lipgloss.Color { return T.Dim }, func(p ecossistema.Projecao) []ecossistema.Item { return p.Espera }},
	{"Fila elegível", "○", func() lipgloss.Color { return T.Sub }, func(p ecossistema.Projecao) []ecossistema.Item { return p.Fila }},
	{"Triagem", "◇", func() lipgloss.Color { return T.Andamento }, func(p ecossistema.Projecao) []ecossistema.Item { return p.Triagem }},
	{"Resultados", "✓", func() lipgloss.Color { return T.Ok }, func(p ecossistema.Projecao) []ecossistema.Item { return p.Resultados }},
}

var secoesMissoesEco = []secaoEco{
	{"Casos", "◆", func() lipgloss.Color { return T.Acao }, func(p ecossistema.Projecao) []ecossistema.Item { return p.Casos }},
	{"Entregas", "▣", func() lipgloss.Color { return T.Acao }, func(p ecossistema.Projecao) []ecossistema.Item { return p.Entregas }},
	{"Tickets", "·", func() lipgloss.Color { return T.Sub }, func(p ecossistema.Projecao) []ecossistema.Item { return p.Tickets }},
	{"Bots", "ᗣ", func() lipgloss.Color { return T.Acao }, func(p ecossistema.Projecao) []ecossistema.Item { return p.Bots }},
	{"Sinais da supervisão", "!", func() lipgloss.Color { return T.Andamento }, func(p ecossistema.Projecao) []ecossistema.Item { return p.Sinais }},
	{"Rotinas (desligadas)", "◷", func() lipgloss.Color { return T.Dim }, func(p ecossistema.Projecao) []ecossistema.Item { return p.Rotinas }},
}

// ecoAtivo diz se o estado é do modo ecossistema.
func ecoAtivo(e dados.Estado) bool { return e.Eco != nil }

// resumoTopoEco é o resumo do topo no modo ecossistema, tirado da projeção.
func resumoTopoEco(p ecossistema.Projecao) string {
	var ps []string
	if n := len(p.Atencao); n > 0 {
		ps = append(ps, fmt.Sprintf("%d precisa de você", n))
	}
	if n := len(p.Triagem); n > 0 {
		ps = append(ps, fmt.Sprintf("%d em triagem", n))
	}
	if n := len(p.Andamento); n > 0 {
		ps = append(ps, fmt.Sprintf("%d em andamento", n))
	}
	if n := len(p.Espera); n > 0 {
		ps = append(ps, fmt.Sprintf("%d em espera", n))
	}
	fontesOk, aviso := len(p.Fontes) > 0, "fonte antiga"
	for _, f := range p.Fontes {
		if f.Estado != ecossistema.FonteAtual {
			fontesOk = false
		}
		if f.Estado == ecossistema.FonteAusente {
			aviso = "fonte ausente"
		}
	}
	if len(ps) == 0 {
		if !fontesOk {
			return "sem dado recente: confira as fontes"
		}
		return "nada pedindo você"
	}
	if !fontesOk {
		ps = append(ps, aviso)
	}
	return strings.Join(ps, " · ")
}

// gavetaEcoAgora desenha a gaveta agora com a projeção: resumo, fontes e as
// seções de trabalho, uma linha de título e uma de próximo passo por item.
func gavetaEcoAgora(c *corpo, e dados.Estado) {
	p := e.Eco.Projecao
	cabecalhoEco(c, p)
	vazio := true
	for _, s := range secoesAgoraEco {
		if len(s.itens(p)) > 0 {
			vazio = false
		}
	}
	for _, s := range secoesAgoraEco {
		linhasSecaoEco(c, s, p)
	}
	if vazio {
		c.vazio("nenhuma ação na projeção: fonte ausente ou antiga não é “sob controle”")
	}
}

// gavetaEcoMissoes desenha a gaveta missões com a projeção: casos, entregas,
// tickets, bots, sinais e rotinas.
func gavetaEcoMissoes(c *corpo, e dados.Estado) {
	p := e.Eco.Projecao
	cabecalhoEco(c, p)
	for _, s := range secoesMissoesEco {
		linhasSecaoEco(c, s, p)
	}
}

// cabecalhoEco mostra a revisão, o resumo ancorado e o estado de cada fonte.
func cabecalhoEco(c *corpo, p ecossistema.Projecao) {
	c.desc = ""
	c.secao("Como estamos", fmt.Sprintf("revisão %d · %s · enter abre o detalhe", p.Revisao, p.GeradoEm.Local().Format("15:04")))
	w := max(10, c.largura-4)
	if p.Resumo != nil {
		r := p.Resumo
		nota := fmt.Sprintf("%s · revisão %d", r.Autor, r.Revisao)
		cor := T.Texto
		if r.Desatualizado {
			nota += fmt.Sprintf(" · anterior às últimas %d mudanças", r.RevisoesDepois)
			cor = T.Sub
		}
		for _, l := range quebra(r.Texto, w) {
			l := l
			c.texto(func(bg lipgloss.Color) string { return st(bg, cor).Render(" " + l) })
		}
		c.texto(func(bg lipgloss.Color) string { return st(bg, T.Dim).Render(" " + Corte(nota, w)) })
	} else {
		c.texto(func(bg lipgloss.Color) string { return st(bg, T.Dim).Render(" sem resumo publicado") })
	}
	for _, f := range p.Fontes {
		f := f
		cor, glifo := T.Ok, "●"
		if f.Estado != ecossistema.FonteAtual {
			cor, glifo = T.Espera, "⚠"
		}
		txt := fmt.Sprintf("fonte %s · %s", f.ID, f.Estado)
		if f.ObservadaEm != nil {
			txt += " · última observação " + f.ObservadaEm.Local().Format("02/01 15:04")
		} else if f.Causa != "" {
			txt += " · " + f.Causa
		}
		c.texto(func(bg lipgloss.Color) string {
			return st(bg, cor).Render(" "+glifo+" ") + st(bg, T.Sub).Render(Corte(txt, max(1, c.largura-5)))
		})
	}
	if len(p.Fontes) == 0 {
		c.texto(func(bg lipgloss.Color) string {
			return st(bg, T.Espera).Render(" ⚠ sem dado recente: nenhuma fonte informada")
		})
	}
	c.branco()
}

func linhasSecaoEco(c *corpo, s secaoEco, p ecossistema.Projecao) {
	var vis []ecossistema.Item
	for _, it := range s.itens(p) {
		if c.passa(it.Titulo, it.QuemAge, it.ProximoPasso, it.Missao, it.Empresa, it.Papel, it.Estado) {
			vis = append(vis, it)
		}
	}
	if len(vis) == 0 {
		return
	}
	c.secaoN(s.titulo, len(vis), "")
	for _, it := range vis {
		it := it
		cor := s.cor()
		meta := it.QuemAge
		if it.Estado != "" && it.Tipo != ecossistema.TipoAcao {
			meta = it.Estado + " · " + it.QuemAge
		}
		l1 := func(bg lipgloss.Color) string { return colunas(bg, c.largura-2, s.glifo, cor, it.Titulo, meta) }
		l2 := func(bg lipgloss.Color) string {
			return st(bg, T.Dim).Render("   → " + Corte(it.ProximoPasso, max(1, c.largura-9)))
		}
		c.item(alvo{eco: it.Chave}, l1, l2)
	}
	c.branco()
}

// ecoDetalheLinhas desenha o detalhe de um item, rolável, a partir da projeção.
func (m Model) ecoDetalheLinhas(w, h int) []string {
	it, ok := m.itemEco()
	var corpo []string
	add := func(fg lipgloss.Color, s string) {
		for _, l := range quebra(s, max(10, w-2*margem)) {
			corpo = append(corpo, encaixa(espacos(margem, T.Base)+st(T.Base, fg).Render(l), w, T.Base))
		}
	}
	campo := func(rotulo, valor string) {
		if valor == "" {
			return
		}
		add(T.Dim, strings.ToUpper(rotulo))
		add(T.Texto, valor)
	}
	corpo = append(corpo, encaixa(espacos(margem, T.Base)+st(T.Base, T.Acao).Bold(true).Render("‹ esc volta"), w, T.Base))
	if !ok {
		add(T.Espera, "Este item não está mais na projeção. Atualize com r.")
	} else {
		add(T.Texto, it.Titulo)
		var sub []string
		for _, v := range []string{it.Tipo, it.Estado, it.Secao} {
			if v != "" {
				sub = append(sub, v)
			}
		}
		add(T.Sub, strings.Join(sub, " · "))
		corpo = append(corpo, espacos(w, T.Base))
		campo("Quem age", it.QuemAge)
		campo("Próximo passo", it.ProximoPasso)
		campo("Causa", it.Causa)
		campo("Missão", it.Missao)
		campo("Empresa", it.Empresa)
		campo("Papel", it.Papel)
		for i, l := range it.Links {
			if i == 0 {
				corpo = append(corpo, espacos(w, T.Base))
				add(T.Dim, "LIGAÇÕES")
			}
			add(T.Info, l.Tipo+": "+l.Ref)
		}
		if len(it.Detalhes) > 0 {
			corpo = append(corpo, espacos(w, T.Base))
			add(T.Dim, "DETALHES")
		}
		for _, d := range it.Detalhes {
			linha := d.Rotulo + ": " + d.Valor
			if d.Estado != "" {
				linha += " [" + d.Estado + "]"
			}
			if d.Causa != "" {
				linha += " — " + d.Causa
			}
			if d.Referencia != "" {
				linha += " · " + d.Referencia
			}
			if d.Em != nil {
				linha += " · " + d.Em.Local().Format("02/01 15:04")
			}
			add(T.Texto, linha)
		}
		if it.Em != nil && !it.Em.IsZero() {
			add(T.Dim, "data do fato: "+it.Em.Local().Format("02/01/2006 15:04"))
		}
	}
	rol := min(max(0, m.ecoRol), max(0, len(corpo)-h))
	vis := corpo[rol:min(len(corpo), rol+h)]
	for len(vis) < h {
		vis = append(vis, espacos(w, T.Base))
	}
	if rol+h < len(corpo) && h > 1 {
		vis[h-1] = encaixa(espacos(margem, T.Base)+st(T.Base, T.Acao).Render("↓ ")+st(T.Base, T.Dim).Render(fmt.Sprintf("mais %d linhas (↓ ou pgdn)", len(corpo)-rol-h)), w, T.Base)
	}
	return vis
}

// itemEco acha o item aberto na projeção atual.
func (m Model) itemEco() (ecossistema.Item, bool) {
	if m.estado.Eco == nil || m.ecoItem == "" {
		return ecossistema.Item{}, false
	}
	return m.estado.Eco.Projecao.Item(m.ecoItem)
}

func (m Model) fecharEco() Model {
	m.ecoItem, m.ecoRol = "", 0
	return m
}

// teclaEco trata as teclas com o detalhe do ecossistema aberto. Esc e enter
// voltam; setas rolam; as teclas de navegação global seguem valendo.
func (m Model) teclaEco(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	pagina := max(1, m.alturaCorpo()-2)
	switch k {
	case "esc", "enter", "backspace":
		return m.fecharEco(), nil
	case "ctrl+c", "q":
		return m, tea.Quit
	case "up", "k":
		m.ecoRol = max(0, m.ecoRol-1)
		return m, nil
	case "down", "j":
		m.ecoRol++
		return m, nil
	case "pgup":
		m.ecoRol = max(0, m.ecoRol-pagina)
		return m, nil
	case "pgdown", "pgdn":
		m.ecoRol += pagina
		return m, nil
	case "left", "right", "h", "l", "ctrl+p", "b", "r", "?":
		return m.fecharEco().tecla(k)
	}
	if len(k) == 1 && k[0] >= '1' && k[0] <= '9' {
		return m.fecharEco().tecla(k)
	}
	return m, nil
}

// EstadoDemoEcossistema é o estado de demonstração do modo ecossistema: a
// projeção da demo sintética do domínio mais o ambiente de demonstração (PRs,
// máquina, serviços e worktrees), sem nenhum trabalho da fila antiga.
func EstadoDemoEcossistema(agora time.Time) dados.Estado {
	base := EstadoDemo(agora)
	eco := dados.Ecossistema{Projecao: ecossistema.Projetar(ecossistema.Demo(agora), agora)}
	return dados.Estado{
		At: agora, Raiz: base.Raiz, Worktrees: base.Worktrees, Maquina: base.Maquina, Servicos: base.Servicos,
		Travados: base.Travados, Recursos: base.Recursos, Eco: &eco,
	}
}

// ComItemEco abre o detalhe de um item da projeção (usado pelo --uma-vez).
func (m Model) ComItemEco(chave string) Model {
	m.ecoItem, m.ecoRol = chave, 0
	return m
}
