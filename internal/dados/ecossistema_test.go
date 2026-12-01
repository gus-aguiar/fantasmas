package dados

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"fantasmas/internal/ecossistema"
)

func TestColetarAmbienteNaoToca(t *testing.T) {
	t.Setenv("FANTASMAS_FONTE", "ddb")
	raiz := raizFake(t)
	mural := filepath.Join(raiz, ".delegate", "_mural.jsonl")
	if err := os.WriteFile(mural, []byte(`{"at":"2026-10-28T09:00:00Z","autor":"x","texto":"aviso antigo"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := novoFake()
	e := (&Coletor{Raiz: raiz, R: f}).ColetarAmbiente(context.Background(), "")

	if len(e.Tasks)+len(e.Esperando)+len(e.Opcoes)+len(e.Mural)+len(e.Linhas)+len(e.Sidequests) != 0 || e.MissoesLigado || e.Vivos != nil {
		t.Errorf("ambiente trouxe trabalho da fila antiga: %+v", e)
	}
	for _, proibido := range []string{"python3", "herdr agent", "ddb", "delegate.py", " tasks", " esperando", " opcoes-todas"} {
		for _, c := range f.calls {
			if strings.Contains(c, proibido) {
				t.Errorf("a coleta de ambiente chamou a fila antiga (%q): %s", proibido, c)
			}
		}
	}
	if f.vezes("gh api graphql") != 1 || len(e.Travados) != 1 {
		t.Errorf("PRs: graphql=%d travados=%d, quer 1 e 1", f.vezes("gh api graphql"), len(e.Travados))
	}
	if len(e.Maquina) != 1 || len(e.Servicos) != 1 || len(e.Worktrees) != 1 {
		t.Errorf("ambiente incompleto: maquina=%d servicos=%d worktrees=%d", len(e.Maquina), len(e.Servicos), len(e.Worktrees))
	}
	if e.Eco != nil || e.At.IsZero() {
		t.Errorf("sem banco informado, Eco deve ser nil e At preenchido: eco=%v at=%v", e.Eco, e.At)
	}
}

func TestLerEcossistemaAusenteNaoCria(t *testing.T) {
	pasta := t.TempDir()
	caminho := filepath.Join(pasta, "novo", "eco.db")
	antes, _ := os.ReadDir(pasta)
	eco := LerEcossistema(context.Background(), caminho, time.Date(2030, 1, 2, 12, 0, 0, 0, time.UTC))
	depois, _ := os.ReadDir(pasta)
	if len(antes) != len(depois) {
		t.Fatalf("a leitura criou algo em %s: %v", pasta, depois)
	}
	if _, err := os.Stat(filepath.Dir(caminho)); err == nil {
		t.Fatal("a leitura criou a pasta do banco")
	}
	fs := eco.Projecao.Fontes
	if len(fs) != 1 || fs[0].Estado != ecossistema.FonteAusente {
		t.Fatalf("banco ausente deve marcar a fonte ausente, veio %+v", fs)
	}
	if strings.Contains(fs[0].Causa, pasta) {
		t.Errorf("a causa vazou o caminho: %q", fs[0].Causa)
	}
	if len(eco.Projecao.Atencao)+len(eco.Projecao.Andamento) != 0 {
		t.Errorf("fonte ausente não pode inventar trabalho: %+v", eco.Projecao)
	}
}

func TestLerEcossistemaIlegivelNaoAltera(t *testing.T) {
	caminho := filepath.Join(t.TempDir(), "lixo.db")
	if err := os.WriteFile(caminho, []byte("isto não é um banco sqlite"), 0o600); err != nil {
		t.Fatal(err)
	}
	antes, _ := os.ReadFile(caminho)
	eco := LerEcossistema(context.Background(), caminho, time.Now())
	depois, _ := os.ReadFile(caminho)
	if string(antes) != string(depois) {
		t.Fatal("a leitura alterou o arquivo")
	}
	fs := eco.Projecao.Fontes
	if len(fs) != 1 || fs[0].Estado != ecossistema.FonteAusente || strings.Contains(fs[0].Causa, caminho) {
		t.Fatalf("banco ilegível deve virar fonte ausente sem caminho: %+v", fs)
	}
}

func TestLerEcossistemaBancoValido(t *testing.T) {
	caminho := filepath.Join(t.TempDir(), "eco", "eco.db")
	l, err := ecossistema.Abrir(caminho)
	if err != nil {
		t.Fatal(err)
	}
	dadosPol := []byte(`{"capacidade_global":2,"humano":"pessoa","agora":"2030-01-02T11:00:00Z"}`)
	if _, err := l.Executar(context.Background(), ecossistema.Comando{ID: "c1", Autor: "pessoa", Tipo: ecossistema.CmdPoliticaDefinir, Dados: dadosPol}); err != nil {
		t.Fatalf("comando: %v", err)
	}
	l.Fechar()
	agora := time.Date(2030, 1, 2, 12, 0, 0, 0, time.UTC)
	eco := LerEcossistema(context.Background(), caminho, agora)
	if eco.Projecao.Revisao != 1 {
		t.Fatalf("revisão da projeção = %d, quer 1 (a do banco)", eco.Projecao.Revisao)
	}
	if again := LerEcossistema(context.Background(), caminho, agora); !reflect.DeepEqual(eco, again) {
		t.Error("duas leituras do mesmo banco na mesma hora devem dar a mesma projeção")
	}
}
