package ui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	"fantasmas/internal/dados"
	"fantasmas/internal/ecossistema"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

var t0Eco = time.Date(2030, 1, 2, 12, 0, 0, 0, time.UTC)

func modeloEco(t *testing.T, e dados.Estado, w, h int) Model {
	t.Helper()
	m := Novo(nil, Acoes{}, time.Minute).ComEstado(e)
	n, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return n.(Model)
}

func teclaEco(t *testing.T, m Model, k tea.KeyMsg) Model {
	t.Helper()
	n, _ := m.Update(k)
	return n.(Model)
}

func textoEco(m Model, w, h int) string { return ansi.Strip(m.Render(w, h)) }

// trecho devolve o texto entre o cabeçalho da seção e o próximo cabeçalho em caixa alta.
func trecho(texto, titulo string) string {
	i := strings.Index(texto, strings.ToUpper(titulo))
	if i < 0 {
		return ""
	}
	resto := texto[i+len(titulo):]
	fim := len(resto)
	for _, outro := range []string{"PRECISAM DE VOCÊ", "EM ANDAMENTO", "EM ESPERA", "FILA ELEGÍVEL", "TRIAGEM", "RESULTADOS"} {
		if outro == strings.ToUpper(titulo) {
			continue
		}
		if j := strings.Index(resto, outro); j >= 0 && j < fim {
			fim = j
		}
	}
	return resto[:fim]
}

func TestEcoAgoraMostraAMesmaProjecaoDoEndpoint(t *testing.T) {
	e := EstadoDemoEcossistema(t0Eco)
	proj := e.Eco.Projecao

	srv := httptest.NewServer(ecossistema.Handler(func(context.Context) (ecossistema.Projecao, error) { return proj, nil }))
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/api/projecao")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var api ecossistema.Projecao
	if err := json.NewDecoder(resp.Body).Decode(&api); err != nil {
		t.Fatal(err)
	}
	if api.Revisao != proj.Revisao {
		t.Fatalf("revisão do endpoint %d difere da projeção da tela %d", api.Revisao, proj.Revisao)
	}

	txt := textoEco(modeloEco(t, e, 140, 90), 140, 90)
	if !strings.Contains(txt, "revisão 30") && !strings.Contains(txt, "revisão "+itoa(api.Revisao)) {
		t.Errorf("a tela não mostra a revisão %d do endpoint:\n%s", api.Revisao, txt)
	}
	secoes := map[string][]ecossistema.Item{
		"Precisam de você": api.Atencao, "Em andamento": api.Andamento, "Em espera": api.Espera,
		"Fila elegível": api.Fila, "Triagem": api.Triagem, "Resultados": api.Resultados,
	}
	total := 0
	for titulo, itens := range secoes {
		got := trecho(txt, titulo)
		for _, it := range itens {
			total++
			if !strings.Contains(got, it.Titulo) {
				t.Errorf("%q deveria estar em %q, como no endpoint; trecho:\n%s", it.Titulo, titulo, got)
			}
			if !strings.Contains(got, it.ProximoPasso) {
				t.Errorf("%q sem o próximo passo %q", it.Titulo, it.ProximoPasso)
			}
		}
	}
	if total == 0 {
		t.Fatal("a demo não tem itens: o teste não prova nada")
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

func TestEcoHumanoCondicionalFicaForaDaAtencao(t *testing.T) {
	e := EstadoDemoEcossistema(t0Eco)
	txt := textoEco(modeloEco(t, e, 140, 90), 140, 90)
	const gate = "Aprovar a entrada da correção"
	if strings.Contains(trecho(txt, "Precisam de você"), gate) {
		t.Fatal("o gate humano ainda não liberado apareceu em Precisam de você")
	}
	if !strings.Contains(trecho(txt, "Em espera"), gate) {
		t.Fatal("o gate humano deveria estar em Em espera, com o motivo")
	}
}

func TestEcoEnterAbreDetalheEEscVolta(t *testing.T) {
	m := modeloEco(t, EstadoDemoEcossistema(t0Eco), 120, 40)
	m = teclaEco(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	txt := textoEco(m, 120, 40)
	for _, quer := range []string{"QUEM AGE", "PRÓXIMO PASSO", "esc volta", "Confirmar a prioridade do caso"} {
		if !strings.Contains(txt, quer) {
			t.Errorf("detalhe sem %q:\n%s", quer, txt)
		}
	}
	if strings.Contains(txt, "PRECISAM DE VOCÊ") {
		t.Error("com o detalhe aberto, a lista não deveria aparecer")
	}
	m = teclaEco(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if !strings.Contains(textoEco(m, 120, 40), "PRECISAM DE VOCÊ") {
		t.Error("esc deveria voltar para a lista")
	}
}

func TestEcoDetalheSomeAoTrocarDeGaveta(t *testing.T) {
	m := modeloEco(t, EstadoDemoEcossistema(t0Eco), 120, 40)
	m = teclaEco(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m = teclaEco(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("3")})
	if m.ecoItem != "" || Gavetas[m.gaveta].ID != "prs" {
		t.Fatalf("a tecla 3 deveria fechar o detalhe e ir aos PRs: item=%q gaveta=%s", m.ecoItem, Gavetas[m.gaveta].ID)
	}
}

func TestEco80x24ECortaTextoLongo(t *testing.T) {
	e := EstadoDemoEcossistema(t0Eco)
	longo := strings.Repeat("palavra comprida ", 20)
	p := e.Eco.Projecao
	p.Atencao = append([]ecossistema.Item(nil), p.Atencao...)
	p.Atencao[0].Titulo = longo
	p.Atencao[0].ProximoPasso = longo
	p.Atencao[0].Causa = longo
	idx := append([]ecossistema.Item(nil), p.Itens...)
	for i := range idx {
		if idx[i].Chave == p.Atencao[0].Chave {
			idx[i] = p.Atencao[0]
		}
	}
	p.Itens = idx
	e.Eco = &dados.Ecossistema{Projecao: p}

	m := modeloEco(t, e, 80, 24)
	conferir := func(nome string, m Model) {
		s := m.Render(80, 24)
		linhas := strings.Split(s, "\n")
		if len(linhas) != 24 {
			t.Errorf("%s: %d linhas, quer 24", nome, len(linhas))
		}
		for i, l := range linhas {
			if w := lipgloss.Width(l); w > 80 {
				t.Errorf("%s: linha %d com %d células (> 80): %q", nome, i, w, ansi.Strip(l))
			}
		}
	}
	conferir("agora", m)
	conferir("missões", m.ComGaveta("missoes"))
	conferir("detalhe", teclaEco(t, m, tea.KeyMsg{Type: tea.KeyEnter}))
	d := textoEco(teclaEco(t, m, tea.KeyMsg{Type: tea.KeyEnter}), 80, 24)
	if !strings.Contains(d, "palavra comprida") {
		t.Error("o detalhe deveria quebrar o texto longo, não escondê-lo")
	}
}

func TestEcoFonteAusenteNaoParecerVerde(t *testing.T) {
	eco := dados.Ecossistema{Projecao: ecossistema.SemFonte(t0Eco, "banco do ecossistema ausente")}
	e := dados.Estado{At: t0Eco, Eco: &eco}
	txt := textoEco(modeloEco(t, e, 120, 40), 120, 40)
	for _, quer := range []string{"ausente", "sem dado recente"} {
		if !strings.Contains(txt, quer) {
			t.Errorf("fonte ausente sem %q na tela:\n%s", quer, txt)
		}
	}
	if strings.Contains(txt, "nada pedindo você") {
		t.Error("fonte ausente não pode aparecer como “nada pedindo você”")
	}
}

// corpoDaGaveta devolve as linhas da gaveta a partir do seu título, sem o topo.
func corpoDaGaveta(t *testing.T, txt, titulo string) []string {
	t.Helper()
	ls := strings.Split(txt, "\n")
	for i, l := range ls {
		if strings.HasPrefix(strings.TrimSpace(l), titulo) {
			return ls[i : len(ls)-1]
		}
	}
	t.Fatalf("gaveta %q não encontrada em:\n%s", titulo, txt)
	return nil
}

func TestEcoPreservaPRsMaquinaConfigEPaleta(t *testing.T) {
	antigo := modeloEco(t, EstadoDemo(t0Eco), 120, 40)
	novo := modeloEco(t, EstadoDemoEcossistema(t0Eco), 120, 40)
	for _, c := range []struct{ gaveta, titulo string }{{"prs", "PRs"}, {"maquina", "MÁQUINA"}} {
		a := corpoDaGaveta(t, textoEco(antigo.ComGaveta(c.gaveta), 120, 40), c.titulo)
		b := corpoDaGaveta(t, textoEco(novo.ComGaveta(c.gaveta), 120, 40), c.titulo)
		if strings.Join(a, "\n") != strings.Join(b, "\n") {
			t.Errorf("a gaveta %s mudou no modo ecossistema:\nantigo:\n%s\nnovo:\n%s", c.gaveta, strings.Join(a, "\n"), strings.Join(b, "\n"))
		}
	}
	if !strings.Contains(textoEco(novo.ComGaveta("prs"), 120, 40), "vitrine #3101") {
		t.Error("a gaveta PRs deveria seguir mostrando os PRs")
	}
	if !strings.Contains(textoEco(novo.ComGaveta("configuracoes"), 120, 60), "Atualizar app") {
		t.Error("a gaveta configurações deveria seguir com as ações")
	}
	n := teclaEco(t, novo, tea.KeyMsg{Type: tea.KeyCtrlP})
	if p := textoEco(n, 120, 40); !strings.Contains(p, "Abrir o dia") || !strings.Contains(p, "Esvaziar swap") {
		t.Errorf("ctrl+p deveria abrir a paleta de comandos:\n%s", p)
	}
}

// pipesQueConta é uma fila antiga com tudo ligado: qualquer chamada é um efeito
// que o modo ecossistema não pode causar.
type pipesQueConta struct{ chamadas []string }

func (p *pipesQueConta) reg(s string) { p.chamadas = append(p.chamadas, s) }
func (p *pipesQueConta) Listar() ([]dados.Pipeline, error) {
	p.reg("Listar")
	return []dados.Pipeline{{Name: "implementar"}}, nil
}
func (p *pipesQueConta) Novo(string, [][2]string, string, string) (string, error) {
	p.reg("Novo")
	return "", nil
}
func (p *pipesQueConta) Vetar(int, string, string) error { p.reg("Vetar"); return nil }
func (p *pipesQueConta) AbrirMissao(dados.NovaMissao) (string, error) {
	p.reg("AbrirMissao")
	return "", nil
}
func (p *pipesQueConta) Etapa(int, string, string) error { p.reg("Etapa"); return nil }
func (p *pipesQueConta) Gengar(int, string) (string, error) {
	p.reg("Gengar")
	return "", nil
}
func (p *pipesQueConta) Validar(string) (string, error) { p.reg("Validar"); return "", nil }

func TestEcoNaoLancaSidequestDaFilaAntiga(t *testing.T) {
	e := EstadoDemoEcossistema(t0Eco)
	e.PipesLigado = true // a fila antiga estaria pronta para agir se o modo novo deixasse
	pipes := &pipesQueConta{}
	base := Novo(nil, Acoes{Pipes: pipes, Editar: func(string) *exec.Cmd { pipes.reg("Editar"); return nil }}, time.Minute).ComEstado(e)
	n, _ := base.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m := n.(Model).ComGaveta("missoes")
	for _, k := range []string{"n", "N", "e", "m", "v"} {
		n := teclaEco(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)})
		if n.form != nil || n.pipe != 0 || n.missao != "" {
			t.Errorf("a tecla %q abriu fluxo da fila antiga no modo ecossistema", k)
		}
	}
	if len(pipes.chamadas) != 0 {
		t.Errorf("o modo ecossistema chamou a fila antiga: %v", pipes.chamadas)
	}
}

func TestModoAntigoSeguePadrao(t *testing.T) {
	m := modeloEco(t, EstadoDemo(t0Eco), 140, 50)
	txt := textoEco(m, 140, 50)
	if strings.Contains(txt, "COMO ESTAMOS") || strings.Contains(txt, "Fila elegível") {
		t.Errorf("o modo antigo não deveria mostrar a projeção:\n%s", txt)
	}
	if !strings.Contains(txt, "precisa de você") {
		t.Errorf("o resumo do topo antigo mudou:\n%s", txt)
	}
}
