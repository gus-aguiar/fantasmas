package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"fantasmas/internal/config"
	"fantasmas/internal/dados"
	"fantasmas/internal/ui"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

func TestUmaVezDemoCor(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t0 := time.Date(2026, 10, 28, 9, 0, 0, 0, time.UTC)
	out := ui.Novo(nil, ui.Acoes{}, time.Minute).ComEstado(ui.EstadoDemo(t0)).Render(140, 42)
	if !strings.Contains(out, "\x1b[38;2;") || !strings.Contains(out, "c-vt-1") {
		t.Fatalf("quadro sem cor de 24 bits ou sem fantasminha da demo:\n%s", out)
	}
}

func TestComandoAbrir(t *testing.T) {
	casos := []struct {
		goos, editor, alvo string
		quer               []string
	}{
		{"linux", "", "https://x", []string{"xdg-open", "https://x"}},
		{"linux", "", "/home/a/.delegate/r.md", []string{"xdg-open", "/home/a/.delegate/r.md"}},
		{"darwin", "", "/a", []string{"open", "/a"}},
		{"windows", "", "/a", []string{"cmd", "/c", "start", "", "/a"}},
		{"linux", "code -n", "/a", []string{"code", "-n", "/a"}},
		{"linux", "code", "https://x", []string{"xdg-open", "https://x"}},
	}
	for _, c := range casos {
		if got := comandoAbrir(c.goos, c.editor, c.alvo); !reflect.DeepEqual(got, c.quer) {
			t.Fatalf("%+v: %v", c, got)
		}
	}
}

func TestEscolherModo(t *testing.T) {
	casos := []struct {
		env       map[string]string
		modo      string
		consultar bool
	}{
		{map[string]string{"TERM_PROGRAM": "WezTerm"}, "kitty", false},
		{map[string]string{"TERM_PROGRAM": "kitty"}, "kitty", false},
		{map[string]string{"HERDR_PANE_ID": "p4"}, "", true},
		{map[string]string{"WEZTERM_EXECUTABLE": "/usr/bin/wezterm"}, "", true},
		{map[string]string{"KITTY_WINDOW_ID": "1"}, "", true},
		{map[string]string{"FANTASMAS_IMAGEM": "celulas", "HERDR_PANE_ID": "p4"}, "celulas", false},
		{map[string]string{"FANTASMAS_IMAGEM": "0", "TERM_PROGRAM": "WezTerm"}, "celulas", false},
		{map[string]string{"FANTASMAS_IMAGEM": "kitty"}, "kitty", false},
		{map[string]string{"FANTASMAS_IMAGEM": "1"}, "kitty", false},
		{map[string]string{"TERM_PROGRAM": "Orca", "ORCA_IMAGE_PROTOCOL": "kitty"}, "kitty", false},
		{map[string]string{"FANTASMAS_IMAGEM": "celulas", "ORCA_IMAGE_PROTOCOL": "kitty"}, "celulas", false},
		{map[string]string{"TERM_PROGRAM": "vscode"}, "", true},
		{map[string]string{"HERDR_PANE_ID": "p4", "TERM_PROGRAM": "WezTerm"}, "kitty", false},
		{map[string]string{}, "", true},
	}
	for _, c := range casos {
		modo, motivo, consultar := escolherModo(func(k string) string { return c.env[k] })
		if modo != c.modo || consultar != c.consultar || motivo == "" {
			t.Fatalf("%v: %q %q %v", c.env, modo, motivo, consultar)
		}
	}
}

func TestEscolherModoImagem(t *testing.T) {
	casos := []struct {
		env  map[string]string
		quer string
	}{
		{map[string]string{}, "animacao"},
		{map[string]string{"HERDR_PANE_ID": "wG:p4"}, "quadros"},
		{map[string]string{"HERDR_PANE_ID": "wG:p4", "FANTASMAS_IMAGEM_MODO": "T"}, "T"},
		{map[string]string{"HERDR_PANE_ID": "wG:p4", "TERM_PROGRAM": "Orca"}, "T"},
		{map[string]string{"HERDR_PANE_ID": "wG:p4", "FANTASMAS_IMAGEM_MODO": "animacao"}, "animacao"},
		{map[string]string{"HERDR_PANE_ID": "wG:p4", "FANTASMAS_IMAGEM_MODO": "quadros"}, "quadros"},
		{map[string]string{"FANTASMAS_IMAGEM_MODO": "T"}, "T"},
		{map[string]string{"TERM_PROGRAM": "Orca", "ORCA_IMAGE_PROTOCOL": "kitty"}, "T"},
		{map[string]string{"ORCA_IMAGE_PROTOCOL": "kitty"}, "T"},
		{map[string]string{"TERM_PROGRAM": "Orca", "FANTASMAS_IMAGEM_MODO": "quadros"}, "quadros"},
	}
	for _, c := range casos {
		if got := escolherModoImagem(func(k string) string { return c.env[k] }); got != c.quer {
			t.Fatalf("%v: %q, quer %q", c.env, got, c.quer)
		}
	}
}

func TestValidarGaveta(t *testing.T) {
	if validarGaveta("") != nil || validarGaveta("crew") != nil || validarGaveta("prs") != nil || validarGaveta("ci") == nil {
		t.Fatal("gaveta válida recusada")
	}
	err := validarGaveta("fantasminhas")
	if err == nil || !strings.Contains(err.Error(), "configuracoes") || !strings.Contains(err.Error(), "agora") {
		t.Fatalf("erro sem lista de válidas: %v", err)
	}
}

// instantaneo lista arquivos e diretórios com tamanho, modo e mtime.
func instantaneo(t *testing.T, raiz string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(raiz, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(raiz, p)
		out = append(out, fmt.Sprintf("%s|%d|%o|%d", rel, info.Size(), info.Mode(), info.ModTime().UnixNano()))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

func TestUmaVezNaoEscreve(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "fantasmas-teste")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	raiz := t.TempDir()
	cache := t.TempDir()
	d := filepath.Join(raiz, ".delegate", "slug-x")
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "meta"), []byte("slug=slug-x\nname=c-x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	q := `[{"id":"q1","title":"Pergunta","question":"Segue?","options":[{"label":"Sim"}]}]`
	if err := os.WriteFile(filepath.Join(d, "questions.json"), []byte(q), 0o644); err != nil {
		t.Fatal(err)
	}

	antesRaiz, antesCache := instantaneo(t, raiz), instantaneo(t, cache)
	cmd := exec.Command(bin, "--uma-vez", "--raiz", raiz)
	cmd.Env = append(os.Environ(), "FANTASMAS_CACHE_DIR="+cache)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("--uma-vez: %v\n%s", err, out)
	}
	if got := instantaneo(t, raiz); !reflect.DeepEqual(antesRaiz, got) {
		t.Errorf("raiz mudou:\nantes=%v\ndepois=%v", antesRaiz, got)
	}
	if got := instantaneo(t, cache); !reflect.DeepEqual(antesCache, got) {
		t.Errorf("cache mudou:\nantes=%v\ndepois=%v", antesCache, got)
	}
}

func TestGavetaInicial(t *testing.T) {
	env := func(v string) func(string) string {
		return func(k string) string {
			if k == "FANTASMAS_FONTE" {
				return v
			}
			return ""
		}
	}
	if g := gavetaInicial("", env("")); g != "" {
		t.Fatalf("sem a variável deve manter o padrão (agora), veio %q", g)
	}
	if g := gavetaInicial("", env("ddb")); g != "" {
		t.Fatalf("com FANTASMAS_FONTE=ddb também abre no agora, veio %q", g)
	}
	for _, g := range []string{"agora", "missoes", "prs", "maquina", "comandos", "crew", "ambiente", "worktrees", "configuracoes"} {
		if !ui.GavetaValida(g) {
			t.Fatalf("--gaveta %s deveria valer", g)
		}
	}
	if g := gavetaInicial("prs", env("ddb")); g != "prs" {
		t.Fatalf("a flag --gaveta manda, veio %q", g)
	}
	if g := gavetaInicial("", env("arquivos")); g != "" {
		t.Fatalf("outra fonte não muda a gaveta, veio %q", g)
	}
}

func TestResolverRaiz(t *testing.T) {
	dir := t.TempDir()
	arq := filepath.Join(dir, "arquivo")
	os.WriteFile(arq, []byte("x"), 0o644)
	wd := func() (string, error) { return "/atual", nil }
	home := func() (string, error) { return dir, nil }
	casos := []struct {
		flag, env, quer string
		aviso           bool
	}{
		{"/da/flag", dir, "/da/flag", false},
		{"", "", "/atual", false},
		{"", dir, dir, false},
		{"", "  " + dir + "  ", dir, false},
		{"", "~", dir, false},
		{"", "~/", dir, false},
		{"", "/nao/existe", "/atual", true},
		{"", arq, "/atual", true},
	}
	for _, c := range casos {
		env := func(k string) string {
			if k == "FANTASMAS_RAIZ" {
				return c.env
			}
			return ""
		}
		r, aviso := resolverRaiz(c.flag, env, wd, home, os.Stat)
		if r != c.quer || (aviso != "") != c.aviso {
			t.Errorf("flag %q env %q: %q aviso %q", c.flag, c.env, r, aviso)
		}
		if strings.Contains(aviso, c.env) && c.env != "" {
			t.Errorf("aviso mostrou o caminho: %q", aviso)
		}
	}
}

type lojaFalsa struct {
	origem  config.Origem
	valor   string
	salvo   string
	falhar  bool
	chamado bool
}

func (l *lojaFalsa) Origem(string) config.Origem { return l.origem }
func (l *lojaFalsa) Valor(string) string         { return l.valor }
func (l *lojaFalsa) Definir(_, v string) error {
	l.chamado = true
	if l.falhar {
		return errors.New("disco cheio")
	}
	l.salvo = v
	return nil
}

func TestConfigurarRaiz(t *testing.T) {
	home := t.TempDir()
	raiz := func(nome string) string {
		d := filepath.Join(home, nome)
		s := filepath.Join(d, "shared", "mods", "control-panel", "scripts")
		os.MkdirAll(s, 0o755)
		os.WriteFile(filepath.Join(s, "delegate.py"), []byte("#"), 0o644)
		return d
	}
	a, b := raiz("a"), raiz("b")
	duas := func() []string { return []string{a, b} }
	nenhuma := func() []string { return nil }
	uma := func() []string { return []string{a} }
	roda := func(l lojaRaiz, achar func() []string, entrada string, interativo bool) (int, string) {
		var out bytes.Buffer
		n := configurarRaiz(l, achar, home, strings.NewReader(entrada), &out, interativo)
		return n, out.String()
	}

	if n, _ := roda(nil, uma, "", false); n != 1 {
		t.Fatal("sem loja deveria devolver 1")
	}
	l := &lojaFalsa{origem: config.Ambiente}
	if _, out := roda(l, uma, "", false); l.chamado || !strings.Contains(out, "vem do shell") {
		t.Fatalf("shell deveria mandar: %q", out)
	}
	l = &lojaFalsa{origem: config.Arquivo, valor: "~/a"}
	if _, out := roda(l, duas, "", false); l.chamado || !strings.Contains(out, "não mexi") {
		t.Fatalf("raiz salva válida (com ~) deveria ficar: %q", out)
	}
	l = &lojaFalsa{origem: config.Arquivo, valor: "/nao/existe"}
	if _, out := roda(l, uma, "", false); l.salvo != a || !strings.Contains(out, "procurando outra") {
		t.Fatalf("raiz salva inválida deveria ser trocada: %q %q", l.salvo, out)
	}
	l = &lojaFalsa{}
	if _, out := roda(l, uma, "", false); l.salvo != a || strings.Contains(out, a) || strings.Contains(out, "~/a") {
		t.Fatalf("uma raiz: salva sem mostrar o caminho: %q", out)
	}
	l = &lojaFalsa{}
	if _, out := roda(l, nenhuma, "", false); l.chamado || !strings.Contains(out, "não achei") {
		t.Fatalf("nenhuma raiz: %q", out)
	}
	l = &lojaFalsa{}
	if _, out := roda(l, duas, "2\n", true); l.salvo != b || !strings.Contains(out, "~/b") {
		t.Fatalf("escolha 2 no terminal: %q %q", l.salvo, out)
	}
	l = &lojaFalsa{}
	if roda(l, duas, "\n", true); l.salvo != a {
		t.Fatal("enter vazio deveria ficar com a primeira")
	}
	l = &lojaFalsa{}
	if roda(l, duas, "9\n", true); l.salvo != a {
		t.Fatal("número fora da lista deveria ficar com a primeira")
	}
	l = &lojaFalsa{}
	if _, out := roda(l, duas, "", false); l.salvo != a || strings.Contains(out, "~/a") {
		t.Fatalf("sem terminal: a mais ativa, sem listar: %q", out)
	}
	l = &lojaFalsa{falhar: true}
	if n, out := roda(l, uma, "", false); n != 0 || !strings.Contains(out, "não salvei") {
		t.Fatalf("falha ao salvar não derruba o setup: %d %q", n, out)
	}
}

func TestColetaDemo(t *testing.T) {
	chamou := false
	real := func(context.Context) dados.Estado { chamou = true; return dados.Estado{} }
	coletaDemo(false, false, real)(context.Background())
	if !chamou {
		t.Fatal("sem --demo deve usar a coleta real")
	}
	chamou = false
	for _, c := range []struct{ demo, verde bool }{{true, false}, {false, true}, {true, true}} {
		e := coletaDemo(c.demo, c.verde, real)(context.Background())
		if chamou {
			t.Fatalf("demo=%v verde=%v chamou a coleta real", c.demo, c.verde)
		}
		if reflect.DeepEqual(e, dados.Estado{}) {
			t.Fatalf("demo=%v verde=%v devolveu estado vazio", c.demo, c.verde)
		}
	}
}

// TestUmaVezEcossistemaDemo roda o binário de verdade: a demo do ecossistema não
// escreve nada na raiz nem no cache, mostra a projeção, e --ecossistema não
// combina com as demonstrações.
func TestUmaVezEcossistemaDemo(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "fantasmas-teste")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	raiz, cache, ajustes := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "ajustes.json")
	antesRaiz, antesCache := instantaneo(t, raiz), instantaneo(t, cache)
	env := append(os.Environ(), "FANTASMAS_CACHE_DIR="+cache, "FANTASMAS_AJUSTES="+ajustes)

	cmd := exec.Command(bin, "--uma-vez", "--demo-ecossistema", "--raiz", raiz, "--largura", "120", "--altura", "40")
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("--demo-ecossistema: %v\n%s", err, out)
	}
	for _, quer := range []string{"COMO ESTAMOS", "PRECISAM DE VOCÊ", "Confirmar a prioridade do caso", "Fila elegível"} {
		if !strings.Contains(strings.ToUpper(string(out)), strings.ToUpper(quer)) {
			t.Errorf("quadro sem %q:\n%s", quer, out)
		}
	}
	if got := instantaneo(t, raiz); !reflect.DeepEqual(antesRaiz, got) {
		t.Errorf("a demo escreveu na raiz: %v", got)
	}
	if got := instantaneo(t, cache); !reflect.DeepEqual(antesCache, got) {
		t.Errorf("a demo escreveu no cache: %v", got)
	}

	cmd = exec.Command(bin, "--uma-vez", "--demo-ecossistema", "--ecossistema", filepath.Join(raiz, "eco.db"), "--raiz", raiz)
	cmd.Env = env
	out, err = cmd.CombinedOutput()
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != 2 || !strings.Contains(string(out), "não combina") {
		t.Errorf("--ecossistema com demo deveria sair com 2: err=%v saída=%s", err, out)
	}
	if got := instantaneo(t, raiz); !reflect.DeepEqual(antesRaiz, got) {
		t.Errorf("a recusa criou algo na raiz: %v", got)
	}
}
