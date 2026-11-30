package ecossistema

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"sync"
	"testing"

	_ "modernc.org/sqlite"
)

var ctxTeste = context.Background()

// abrirTemp abre uma loja nova numa pasta temporária ainda inexistente.
func abrirTemp(t *testing.T) (*Loja, string) {
	t.Helper()
	caminho := filepath.Join(t.TempDir(), "eco", "ecossistema.db")
	l, err := Abrir(caminho)
	if err != nil {
		t.Fatalf("Abrir: %v", err)
	}
	t.Cleanup(func() { l.Fechar() })
	return l, caminho
}

func comando(id, autor string, revisao int64, tipo string, dados any) Comando {
	bruto, err := json.Marshal(dados)
	if err != nil {
		panic(err)
	}
	return Comando{ID: id, Autor: autor, Revisao: revisao, Tipo: tipo, Dados: bruto}
}

func estadoDe(t *testing.T, l *Loja) Estado {
	t.Helper()
	e, err := l.Estado(ctxTeste)
	if err != nil {
		t.Fatalf("Estado: %v", err)
	}
	return e
}

// salvar executa um comando de salvar na revisão atual e exige sucesso.
func salvar(t *testing.T, l *Loja, tipo, id string, dados any) Recibo {
	t.Helper()
	e := estadoDe(t, l)
	r, err := l.Executar(ctxTeste, comando(fmt.Sprintf("cmd-%s-%s-%d", tipo, id, e.Revisao), "gengar", e.Revisao, tipo, dados))
	if err != nil {
		t.Fatalf("%s %s: %v", tipo, id, err)
	}
	return r
}

func salvarBot(t *testing.T, l *Loja, b Bot) Recibo {
	t.Helper()
	return salvar(t, l, CmdBotSalvar, b.ID, b)
}

func salvarAcao(t *testing.T, l *Loja, a Acao) Recibo {
	t.Helper()
	return salvar(t, l, CmdAcaoSalvar, a.ID, a)
}

func exigirErro(t *testing.T, err, quer error) {
	t.Helper()
	if !errors.Is(err, quer) {
		t.Errorf("erro = %v, quer %v", err, quer)
	}
}

// bruto abre o arquivo direto pelo driver, para conferir o que foi gravado.
func bruto(t *testing.T, caminho string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", caminho)
	if err != nil {
		t.Fatalf("abrir bruto: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func contar(t *testing.T, caminho, tabela string) int {
	t.Helper()
	db := bruto(t, caminho)
	defer db.Close()
	var n int
	if err := db.QueryRow("SELECT count(*) FROM " + tabela).Scan(&n); err != nil {
		t.Fatalf("contar %s: %v", tabela, err)
	}
	return n
}

func arquivosDe(t *testing.T, dir string) []string {
	t.Helper()
	entradas, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ler %s: %v", dir, err)
	}
	var nomes []string
	for _, e := range entradas {
		nomes = append(nomes, e.Name())
	}
	sort.Strings(nomes)
	return nomes
}

func TestComandoIdempotenteCAS(t *testing.T) {
	t.Run("revisão global esperada", func(t *testing.T) {
		l, caminho := abrirTemp(t)
		r := salvarBot(t, l, botTeste("dev", ""))
		if r.Revisao != 1 {
			t.Fatalf("revisão do primeiro recibo = %d, quer 1", r.Revisao)
		}
		var res ResultadoSalvar
		if err := json.Unmarshal(r.Resultado, &res); err != nil || res != (ResultadoSalvar{Tipo: "bot", ID: "dev", Revisao: 1}) {
			t.Errorf("resultado = %s (%v)", r.Resultado, err)
		}
		_, err := l.Executar(ctxTeste, comando("velho", "gengar", 0, CmdAcaoSalvar,
			Acao{ID: "a", Resumo: "a", Ator: AtorNosso, Bot: "dev"}))
		exigirErro(t, err, ErrRevisao)
		_, err = l.Executar(ctxTeste, comando("adiantado", "gengar", 7, CmdAcaoSalvar,
			Acao{ID: "a", Resumo: "a", Ator: AtorNosso, Bot: "dev"}))
		exigirErro(t, err, ErrRevisao)
		e := estadoDe(t, l)
		if e.Revisao != 1 || len(e.Acoes) != 0 {
			t.Errorf("comando recusado mudou o estado: %+v", e)
		}
		if n := contar(t, caminho, "eventos"); n != 1 {
			t.Errorf("eventos = %d, quer 1", n)
		}
		if n := contar(t, caminho, "recibos"); n != 1 {
			t.Errorf("recibos = %d, quer 1", n)
		}
	})

	t.Run("replay após avanço devolve o mesmo recibo", func(t *testing.T) {
		l, caminho := abrirTemp(t)
		salvarBot(t, l, botTeste("dev", ""))
		primeiro := comando("cmd-fixo", "gengar", 1, CmdAcaoSalvar, Acao{ID: "a", Resumo: "a", Ator: AtorNosso, Bot: "dev"})
		r1, err := l.Executar(ctxTeste, primeiro)
		if err != nil {
			t.Fatalf("primeira execução: %v", err)
		}
		salvarAcao(t, l, Acao{ID: "b", Resumo: "b", Ator: AtorNosso, Bot: "dev"})
		salvarAcao(t, l, Acao{ID: "c", Resumo: "c", Ator: AtorNosso, Bot: "dev"})

		r2, err := l.Executar(ctxTeste, primeiro)
		if err != nil {
			t.Fatalf("replay após avanço: %v", err)
		}
		if r1.Revisao != 2 || r2.Revisao != r1.Revisao || string(r1.Resultado) != string(r2.Resultado) {
			t.Errorf("recibos diferem: %d %s / %d %s", r1.Revisao, r1.Resultado, r2.Revisao, r2.Resultado)
		}
		if e := estadoDe(t, l); e.Revisao != 4 || e.Acoes["a"].Revisao != 1 {
			t.Errorf("replay alterou o estado: revisão %d, ação a %+v", e.Revisao, e.Acoes["a"])
		}
		if n := contar(t, caminho, "eventos"); n != 4 {
			t.Errorf("eventos = %d, quer 4", n)
		}

		outroAutor := primeiro
		outroAutor.Autor = "haunter"
		_, err = l.Executar(ctxTeste, outroAutor)
		exigirErro(t, err, ErrConflito)

		outroPayload := comando("cmd-fixo", "gengar", 1, CmdAcaoSalvar, Acao{ID: "a", Resumo: "trocado", Ator: AtorNosso, Bot: "dev"})
		_, err = l.Executar(ctxTeste, outroPayload)
		exigirErro(t, err, ErrConflito)

		outroTipo := primeiro
		outroTipo.Tipo = CmdBotSalvar
		_, err = l.Executar(ctxTeste, outroTipo)
		exigirErro(t, err, ErrConflito)

		// Mesmo ID com a revisão atual e outro payload continua sendo conflito.
		atual := comando("cmd-fixo", "gengar", 4, CmdAcaoSalvar, Acao{ID: "z", Resumo: "z", Ator: AtorNosso, Bot: "dev"})
		_, err = l.Executar(ctxTeste, atual)
		exigirErro(t, err, ErrConflito)

		if e := estadoDe(t, l); e.Revisao != 4 || len(e.Acoes) != 3 || e.Acoes["a"].Resumo != "a" {
			t.Errorf("conflito alterou o estado: %+v", e)
		}
		if n := contar(t, caminho, "recibos"); n != 4 {
			t.Errorf("recibos = %d, quer 4", n)
		}
	})

	t.Run("comando malformado", func(t *testing.T) {
		l, _ := abrirTemp(t)
		acao := Acao{ID: "a", Resumo: "a", Ator: AtorHumano}
		casos := map[string]Comando{
			"sem id":             comando("", "gengar", 0, CmdAcaoSalvar, acao),
			"sem autor":          comando("c1", "", 0, CmdAcaoSalvar, acao),
			"tipo desconhecido":  comando("c2", "gengar", 0, "acao.mergear", acao),
			"dados vazios":       {ID: "c3", Autor: "gengar", Tipo: CmdAcaoSalvar},
			"dados não são JSON": {ID: "c4", Autor: "gengar", Tipo: CmdAcaoSalvar, Dados: json.RawMessage(`{"id":`)},
			"campo desconhecido": {ID: "c5", Autor: "gengar", Tipo: CmdAcaoSalvar,
				Dados: json.RawMessage(`{"id":"a","resumo":"a","ator":"humano","pronta":true}`)},
			"revisão negativa": comando("c6", "gengar", -1, CmdAcaoSalvar, acao),
		}
		for nome, c := range casos {
			_, err := l.Executar(ctxTeste, c)
			if !errors.Is(err, ErrInvalido) {
				t.Errorf("%s: erro = %v, quer ErrInvalido", nome, err)
			}
		}
		if e := estadoDe(t, l); e.Revisao != 0 {
			t.Errorf("comando malformado avançou a revisão: %d", e.Revisao)
		}
	})

	t.Run("validação de ação", func(t *testing.T) {
		l, _ := abrirTemp(t)
		salvarBot(t, l, botTeste("dev", ""))
		salvarBot(t, l, botTeste("m1bot", "m1"))
		salvarAcao(t, l, Acao{ID: "a", Resumo: "a", Ator: AtorNosso, Bot: "dev"})
		rev := estadoDe(t, l).Revisao

		casos := map[string]Acao{
			"sem id":                      {Resumo: "x", Ator: AtorHumano},
			"sem resumo":                  {ID: "n", Ator: AtorHumano},
			"ator desconhecido":           {ID: "n", Resumo: "x", Ator: "marciano"},
			"estado desconhecido":         {ID: "n", Resumo: "x", Ator: AtorHumano, Estado: "pronta"},
			"nasce reivindicada":          {ID: "n", Resumo: "x", Ator: AtorNosso, Bot: "dev", Estado: AcaoReivindicada},
			"nasce concluída":             {ID: "n", Resumo: "x", Ator: AtorNosso, Bot: "dev", Estado: AcaoConcluida},
			"vira reivindicada":           {ID: "a", Resumo: "a", Ator: AtorNosso, Bot: "dev", Estado: AcaoReivindicada, Revisao: 1},
			"vira concluída":              {ID: "a", Resumo: "a", Ator: AtorNosso, Bot: "dev", Estado: AcaoConcluida, Revisao: 1},
			"bot desconhecido":            {ID: "n", Resumo: "x", Ator: AtorNosso, Bot: "nao-existe"},
			"bot em ação de ator externo": {ID: "n", Resumo: "x", Ator: AtorCliente, Bot: "dev"},
			"fora do escopo do bot":       {ID: "n", Resumo: "x", Ator: AtorNosso, Bot: "m1bot", Missao: "m2"},
			"dependência repetida":        {ID: "n", Resumo: "x", Ator: AtorHumano, Dependencias: []string{"a", "a"}},
			"condição sem descrição":      {ID: "n", Resumo: "x", Ator: AtorHumano, Condicao: &Condicao{}},
			"prova incompleta": {ID: "n", Resumo: "x", Ator: AtorHumano,
				Condicao: &Condicao{Descricao: "d", Prova: &Prova{Referencia: "r"}}},
			"revisão da entidade errada": {ID: "a", Resumo: "outro", Ator: AtorNosso, Bot: "dev", Revisao: 5},
			"criar com revisão própria":  {ID: "n", Resumo: "x", Ator: AtorHumano, Revisao: 1},
		}
		i := 0
		for nome, a := range casos {
			i++
			_, err := l.Executar(ctxTeste, comando(fmt.Sprintf("v-%d", i), "gengar", rev, CmdAcaoSalvar, a))
			quer := ErrInvalido
			if nome == "revisão da entidade errada" || nome == "criar com revisão própria" {
				quer = ErrRevisao
			}
			if !errors.Is(err, quer) {
				t.Errorf("%s: erro = %v, quer %v", nome, err, quer)
			}
		}
		if e := estadoDe(t, l); e.Revisao != rev || len(e.Acoes) != 1 {
			t.Fatalf("recusas mudaram o estado: revisão %d, %d ações", e.Revisao, len(e.Acoes))
		}

		// Edição válida sobe a revisão da entidade e a global; cancelar é permitido.
		salvarAcao(t, l, Acao{ID: "a", Resumo: "a editada", Ator: AtorNosso, Bot: "dev", Revisao: 1})
		salvarAcao(t, l, Acao{ID: "a", Resumo: "a editada", Ator: AtorNosso, Bot: "dev", Estado: AcaoCancelada, Revisao: 2})
		e := estadoDe(t, l)
		if a := e.Acoes["a"]; a.Revisao != 3 || a.Estado != AcaoCancelada || a.Resumo != "a editada" || e.Revisao != rev+2 {
			t.Errorf("ação após edições = %+v (global %d)", a, e.Revisao)
		}
		_, err := l.Executar(ctxTeste, comando("reabrir", "gengar", e.Revisao, CmdAcaoSalvar,
			Acao{ID: "a", Resumo: "a editada", Ator: AtorNosso, Bot: "dev", Estado: AcaoAberta, Revisao: 3}))
		exigirErro(t, err, ErrInvalido)
	})

	t.Run("validação de bot e perfil aplicado", func(t *testing.T) {
		l, _ := abrirTemp(t)
		prova := &ProvaPerfil{Versao: 1, Resumo: "sha-sintetico", Fonte: "runtime-falso", ConferidoEm: agoraTeste}
		comProva := botTeste("dev", "")
		comProva.PerfilAplicado = prova
		semPapel := botTeste("dev", "")
		semPapel.Papel = ""
		semAutoria := botTeste("dev", "")
		semAutoria.Autoria = ""
		semCapacidade := botTeste("dev", "")
		semCapacidade.Capacidade = 0
		semVersao := botTeste("dev", "")
		semVersao.PerfilDeclarado.Versao = 0
		casos := map[string]Bot{
			"perfil aplicado por salvar": comProva, "sem id": botTeste("", ""), "sem papel": semPapel,
			"sem identidade de autoria": semAutoria, "habilitado sem capacidade": semCapacidade,
			"perfil sem versão": semVersao,
		}
		i := 0
		for nome, b := range casos {
			i++
			_, err := l.Executar(ctxTeste, comando(fmt.Sprintf("b-%d", i), "gengar", 0, CmdBotSalvar, b))
			if !errors.Is(err, ErrInvalido) {
				t.Errorf("%s: erro = %v, quer ErrInvalido", nome, err)
			}
		}
		if e := estadoDe(t, l); e.Revisao != 0 || len(e.Bots) != 0 {
			t.Fatalf("recusas criaram bot: %+v", e)
		}

		salvarBot(t, l, botTeste("m1bot", "m1"))
		salvarAcao(t, l, Acao{ID: "a", Resumo: "a", Ator: AtorNosso, Bot: "m1bot", Missao: "m1"})
		e := estadoDe(t, l)

		// Trocar a missão deixaria a ação aberta fora do escopo do bot.
		mudado := botTeste("m1bot", "m2")
		mudado.Revisao = 1
		_, err := l.Executar(ctxTeste, comando("escopo", "gengar", e.Revisao, CmdBotSalvar, mudado))
		exigirErro(t, err, ErrInvalido)

		// A versão do perfil declarado não regride.
		// O perfil só muda por proposta aprovada; salvar direto é recusado.
		editado := botTeste("m1bot", "m1")
		editado.Revisao = 1
		editado.PerfilDeclarado = Perfil{Versao: 2, Modelo: "modelo-sintetico", Ferramentas: []string{"ler"}}
		e = estadoDe(t, l)
		_, err = l.Executar(ctxTeste, comando("edita-direto", "gengar", e.Revisao, CmdBotSalvar, editado))
		exigirErro(t, err, ErrInvalido)
		mudarPerfil(t, l, "m1bot", ConfigDe(editado))
		regredido := botTeste("m1bot", "m1")
		regredido.Revisao = 2
		e = estadoDe(t, l)
		_, err = l.Executar(ctxTeste, comando("regride", "gengar", e.Revisao, CmdBotSalvar, regredido))
		exigirErro(t, err, ErrInvalido)

		b := estadoDe(t, l).Bots["m1bot"]
		if b.Revisao != 2 || b.PerfilDeclarado.Versao != 2 || b.PerfilAplicado != nil {
			t.Errorf("bot após edição = %+v", b)
		}
	})
}

func TestTransacaoConcorrente(t *testing.T) {
	t.Run("uma só vence na mesma revisão", func(t *testing.T) {
		l1, caminho := abrirTemp(t)
		l2, err := Abrir(caminho)
		if err != nil {
			t.Fatalf("segunda conexão: %v", err)
		}
		defer l2.Fechar()
		lojas := []*Loja{l1, l2}

		const disputantes = 8
		erros := make([]error, disputantes)
		var wg sync.WaitGroup
		for i := 0; i < disputantes; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				id := fmt.Sprintf("a-%d", i)
				_, erros[i] = lojas[i%2].Executar(ctxTeste, comando("disputa-"+id, "gengar", 0, CmdAcaoSalvar,
					Acao{ID: id, Resumo: id, Ator: AtorHumano}))
			}(i)
		}
		wg.Wait()
		venceram := 0
		for i, err := range erros {
			switch {
			case err == nil:
				venceram++
			case !errors.Is(err, ErrRevisao):
				t.Errorf("disputante %d: erro = %v, quer ErrRevisao", i, err)
			}
		}
		if venceram != 1 {
			t.Fatalf("venceram %d comandos na revisão 0, quer 1", venceram)
		}
		for _, l := range lojas {
			if e := estadoDe(t, l); e.Revisao != 1 || len(e.Acoes) != 1 {
				t.Errorf("estado após disputa: revisão %d, %d ações", e.Revisao, len(e.Acoes))
			}
		}
		if n := contar(t, caminho, "eventos"); n != 1 {
			t.Errorf("eventos = %d, quer 1", n)
		}
		if n := contar(t, caminho, "recibos"); n != 1 {
			t.Errorf("recibos = %d, quer 1", n)
		}
	})

	t.Run("nenhum evento se perde com retry de CAS", func(t *testing.T) {
		l1, caminho := abrirTemp(t)
		l2, err := Abrir(caminho)
		if err != nil {
			t.Fatalf("segunda conexão: %v", err)
		}
		defer l2.Fechar()
		lojas := []*Loja{l1, l2}

		const escritores, porEscritor = 4, 5
		falhas := make(chan error, escritores*porEscritor)
		var wg sync.WaitGroup
		for w := 0; w < escritores; w++ {
			wg.Add(1)
			go func(w int) {
				defer wg.Done()
				l := lojas[w%2]
				for k := 0; k < porEscritor; k++ {
					id := fmt.Sprintf("w%d-k%d", w, k)
					ok := false
					for tentativa := 0; tentativa < 500 && !ok; tentativa++ {
						e, err := l.Estado(ctxTeste)
						if err != nil {
							falhas <- err
							return
						}
						_, err = l.Executar(ctxTeste, comando("cmd-"+id, "gengar", e.Revisao, CmdAcaoSalvar,
							Acao{ID: id, Resumo: id, Ator: AtorHumano}))
						if err == nil {
							ok = true
						} else if !errors.Is(err, ErrRevisao) {
							falhas <- err
							return
						}
					}
					if !ok {
						falhas <- fmt.Errorf("%s não entrou", id)
					}
				}
			}(w)
		}
		wg.Wait()
		close(falhas)
		for err := range falhas {
			t.Errorf("escritor: %v", err)
		}
		total := escritores * porEscritor
		e := estadoDe(t, l1)
		if e.Revisao != int64(total) || len(e.Acoes) != total {
			t.Fatalf("revisão %d com %d ações, quer %d", e.Revisao, len(e.Acoes), total)
		}
		db := bruto(t, caminho)
		linhas, err := db.Query("SELECT revisao FROM eventos ORDER BY seq")
		if err != nil {
			t.Fatalf("ler eventos: %v", err)
		}
		defer linhas.Close()
		quer := int64(0)
		for linhas.Next() {
			var rev int64
			if err := linhas.Scan(&rev); err != nil {
				t.Fatal(err)
			}
			quer++
			if rev != quer {
				t.Fatalf("evento fora de sequência: revisão %d na posição %d", rev, quer)
			}
		}
		if quer != int64(total) {
			t.Errorf("eventos = %d, quer %d", quer, total)
		}
		if n := contar(t, caminho, "recibos"); n != total {
			t.Errorf("recibos = %d, quer %d", n, total)
		}
	})

	t.Run("falha no meio desfaz estado, evento e recibo", func(t *testing.T) {
		l, caminho := abrirTemp(t)
		salvarAcao(t, l, Acao{ID: "a", Resumo: "a", Ator: AtorHumano})
		db := bruto(t, caminho)
		if _, err := db.Exec(`CREATE TRIGGER falha_injetada BEFORE INSERT ON recibos
			BEGIN SELECT RAISE(ABORT, 'falha injetada'); END`); err != nil {
			t.Fatalf("criar gatilho: %v", err)
		}
		c := comando("cai", "gengar", 1, CmdAcaoSalvar, Acao{ID: "b", Resumo: "b", Ator: AtorHumano})
		if _, err := l.Executar(ctxTeste, c); err == nil {
			t.Fatalf("Executar deveria falhar com o gatilho")
		}
		if e := estadoDe(t, l); e.Revisao != 1 || len(e.Acoes) != 1 {
			t.Errorf("falha deixou estado parcial: revisão %d, %d ações", e.Revisao, len(e.Acoes))
		}
		if n := contar(t, caminho, "eventos"); n != 1 {
			t.Errorf("falha deixou evento órfão: %d", n)
		}
		if _, err := db.Exec(`DROP TRIGGER falha_injetada`); err != nil {
			t.Fatalf("remover gatilho: %v", err)
		}
		r, err := l.Executar(ctxTeste, c)
		if err != nil || r.Revisao != 2 {
			t.Errorf("após remover a falha: recibo %+v, erro %v", r, err)
		}
		if n := contar(t, caminho, "eventos"); n != 2 {
			t.Errorf("eventos = %d, quer 2", n)
		}
	})
}

func TestLeituraAusenteNaoCria(t *testing.T) {
	t.Run("banco ausente é ausência de fonte", func(t *testing.T) {
		base := t.TempDir()
		dir := filepath.Join(base, "nao-existe")
		_, err := Ler(ctxTeste, filepath.Join(dir, "ecossistema.db"))
		exigirErro(t, err, ErrAusente)
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Errorf("Ler criou o diretório (stat: %v)", err)
		}
		_, err = Ler(ctxTeste, filepath.Join(base, "ecossistema.db"))
		exigirErro(t, err, ErrAusente)
		if nomes := arquivosDe(t, base); len(nomes) != 0 {
			t.Errorf("Ler criou arquivos: %v", nomes)
		}
	})

	t.Run("ler banco existente não cria nem altera arquivo", func(t *testing.T) {
		l, caminho := abrirTemp(t)
		salvarBot(t, l, botTeste("dev", ""))
		salvarAcao(t, l, Acao{ID: "a", Resumo: "a", Ator: AtorNosso, Bot: "dev"})
		quer := estadoDe(t, l)
		if err := l.Fechar(); err != nil {
			t.Fatalf("Fechar: %v", err)
		}
		dir := filepath.Dir(caminho)
		nomesAntes := arquivosDe(t, dir)
		antes, err := os.ReadFile(caminho)
		if err != nil {
			t.Fatal(err)
		}
		tem, err := Ler(ctxTeste, caminho)
		if err != nil {
			t.Fatalf("Ler: %v", err)
		}
		if !reflect.DeepEqual(tem, quer) {
			t.Errorf("Ler = %+v\nquer %+v", tem, quer)
		}
		depois, _ := os.ReadFile(caminho)
		if string(antes) != string(depois) {
			t.Errorf("Ler alterou o arquivo do banco")
		}
		if nomes := arquivosDe(t, dir); !reflect.DeepEqual(nomes, nomesAntes) {
			t.Errorf("Ler mudou a pasta: %v → %v", nomesAntes, nomes)
		}
	})

	t.Run("arquivo que não é banco não vira estado vazio", func(t *testing.T) {
		base := t.TempDir()
		vazio := filepath.Join(base, "vazio.db")
		if err := os.WriteFile(vazio, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Ler(ctxTeste, vazio); err == nil {
			t.Errorf("arquivo vazio lido como estado válido")
		}
		lixo := filepath.Join(base, "lixo.db")
		if err := os.WriteFile(lixo, []byte("isto não é sqlite, só texto sintético"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Ler(ctxTeste, lixo); err == nil {
			t.Errorf("arquivo de texto lido como estado válido")
		}
		if nomes := arquivosDe(t, base); !reflect.DeepEqual(nomes, []string{"lixo.db", "vazio.db"}) {
			t.Errorf("Ler criou arquivos: %v", nomes)
		}
	})
}

func TestPersistenciaReabertura(t *testing.T) {
	t.Run("estado, recibos e eventos sobrevivem à reabertura", func(t *testing.T) {
		l, caminho := abrirTemp(t)
		salvarBot(t, l, botTeste("dev", "m1"))
		prazo := agoraTeste.Add(48 * 3600e9)
		acao := Acao{ID: "a", Missao: "m1", Resumo: "entregar fatia", Ator: AtorNosso, Bot: "dev",
			Comunicador: "cx", Prioridade: 3, Rank: 10, Prazo: &prazo,
			Condicao: &Condicao{Descricao: "plano aprovado"}}
		fixo := comando("cmd-reabrir", "gengar", 1, CmdAcaoSalvar, acao)
		r1, err := l.Executar(ctxTeste, fixo)
		if err != nil {
			t.Fatalf("Executar: %v", err)
		}
		// A prova da condição não entra por salvar: vem pelo comando próprio.
		exigir(t, l, CmdCondicaoComprovar, DadosCondicaoComprovar{Acao: "a", Revisao: 1, Rank: RankAteste,
			Referencia: "decisao-1", Autor: "pessoa", Em: agoraTeste, Agora: agoraTeste})
		salvarAcao(t, l, Acao{ID: "b", Missao: "m1", Resumo: "depois", Ator: AtorNosso, Bot: "dev",
			Pai: "a", Dependencias: []string{"a"}})
		quer := estadoDe(t, l)
		if err := l.Fechar(); err != nil {
			t.Fatalf("Fechar: %v", err)
		}

		l2, err := Abrir(caminho)
		if err != nil {
			t.Fatalf("reabrir: %v", err)
		}
		defer l2.Fechar()
		tem := estadoDe(t, l2)
		if !reflect.DeepEqual(tem, quer) {
			t.Fatalf("estado reaberto = %+v\nquer %+v", tem, quer)
		}
		if tem.Revisao != 4 || tem.Acoes["a"].Prazo == nil || !tem.Acoes["a"].Prazo.Equal(prazo) ||
			tem.Acoes["a"].Condicao.Prova.Referencia != "decisao-1" || tem.Acoes["b"].Pai != "a" {
			t.Errorf("campos perdidos na reabertura: %+v", tem)
		}
		r2, err := l2.Executar(ctxTeste, fixo)
		if err != nil || r2.Revisao != r1.Revisao || string(r2.Resultado) != string(r1.Resultado) {
			t.Errorf("replay após reabrir = %+v (%v), quer %+v", r2, err, r1)
		}
		if n := contar(t, caminho, "eventos"); n != 4 {
			t.Errorf("eventos = %d, quer 4", n)
		}
		id, _ := escolhida(t, tem, "dev", "m1")
		if id != "a" {
			t.Errorf("Proxima sobre o estado reaberto = %q, quer a", id)
		}
		lido, err := Ler(ctxTeste, caminho)
		if err != nil || !reflect.DeepEqual(lido, quer) {
			t.Errorf("Ler com a loja aberta = %+v (%v)", lido, err)
		}
	})

	t.Run("eventos são append-only", func(t *testing.T) {
		l, caminho := abrirTemp(t)
		salvarAcao(t, l, Acao{ID: "a", Resumo: "a", Ator: AtorHumano})
		db := bruto(t, caminho)
		if _, err := db.Exec(`UPDATE eventos SET autor = 'outro'`); err == nil {
			t.Errorf("UPDATE em eventos passou")
		}
		if _, err := db.Exec(`DELETE FROM eventos`); err == nil {
			t.Errorf("DELETE em eventos passou")
		}
		var autor, tipo, cmd string
		var rev int64
		if err := db.QueryRow(`SELECT revisao, comando, autor, tipo FROM eventos`).Scan(&rev, &cmd, &autor, &tipo); err != nil {
			t.Fatalf("ler evento: %v", err)
		}
		if rev != 1 || autor != "gengar" || tipo != CmdAcaoSalvar || cmd == "" {
			t.Errorf("evento = %d %q %q %q", rev, cmd, autor, tipo)
		}
	})

	t.Run("permissões 0700 e 0600", func(t *testing.T) {
		l, caminho := abrirTemp(t)
		salvarAcao(t, l, Acao{ID: "a", Resumo: "a", Ator: AtorHumano})
		l.Fechar()
		dir := filepath.Dir(caminho)
		if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0o700 {
			t.Errorf("diretório: %v %v, quer 0700", info.Mode().Perm(), err)
		}
		for _, nome := range arquivosDe(t, dir) {
			info, err := os.Stat(filepath.Join(dir, nome))
			if err != nil || info.Mode().Perm() != 0o600 {
				t.Errorf("%s: %v %v, quer 0600", nome, info.Mode().Perm(), err)
			}
		}

		if err := os.Chmod(caminho, 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := Abrir(caminho)
		exigirErro(t, err, ErrPermissao)
		_, err = Ler(ctxTeste, caminho)
		exigirErro(t, err, ErrPermissao)
		os.Chmod(caminho, 0o600)

		if err := os.Chmod(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		_, err = Abrir(caminho)
		exigirErro(t, err, ErrPermissao)
		if info, _ := os.Stat(dir); info.Mode().Perm() != 0o755 {
			t.Errorf("Abrir mudou a permissão de um diretório que já existia: %v", info.Mode().Perm())
		}
	})

	t.Run("schema desconhecido tem erro claro", func(t *testing.T) {
		l, caminho := abrirTemp(t)
		salvarAcao(t, l, Acao{ID: "a", Resumo: "a", Ator: AtorHumano})
		l.Fechar()
		db := bruto(t, caminho)
		if _, err := db.Exec(`PRAGMA user_version = 99`); err != nil {
			t.Fatal(err)
		}
		db.Close()
		_, err := Abrir(caminho)
		exigirErro(t, err, ErrSchema)
		if err == nil || !contem(err.Error(), "99") {
			t.Errorf("erro não cita a versão encontrada: %v", err)
		}
		_, err = Ler(ctxTeste, caminho)
		exigirErro(t, err, ErrSchema)

		// Banco de outro programa: não é adotado nem recebe nossas tabelas.
		alheio := filepath.Join(filepath.Dir(caminho), "alheio.db")
		if err := os.WriteFile(alheio, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		outro := bruto(t, alheio)
		if _, err := outro.Exec(`CREATE TABLE outra (x INTEGER)`); err != nil {
			t.Fatal(err)
		}
		outro.Close()
		_, err = Abrir(alheio)
		exigirErro(t, err, ErrSchema)
		_, err = Ler(ctxTeste, alheio)
		exigirErro(t, err, ErrSchema)
		conf := bruto(t, alheio)
		var n int
		if err := conf.QueryRow(`SELECT count(*) FROM sqlite_master`).Scan(&n); err != nil || n != 1 {
			t.Errorf("banco alheio ficou com %d objetos (%v), quer 1", n, err)
		}
	})

	t.Run("snapshot adulterado não é aceito", func(t *testing.T) {
		l, caminho := abrirTemp(t)
		salvarAcao(t, l, Acao{ID: "a", Resumo: "a", Ator: AtorHumano})
		l.Fechar()
		db := bruto(t, caminho)
		if _, err := db.Exec(`UPDATE snapshot SET estado = replace(estado, '"ator":"humano"', '"ator":"humano","dependencias":["sumiu"]')`); err != nil {
			t.Fatal(err)
		}
		db.Close()
		_, err := Ler(ctxTeste, caminho)
		exigirErro(t, err, ErrInvalido)
		l2, err := Abrir(caminho)
		if err == nil {
			_, err = l2.Estado(ctxTeste)
			l2.Fechar()
		}
		exigirErro(t, err, ErrInvalido)
	})
}

func contem(s, parte string) bool {
	for i := 0; i+len(parte) <= len(s); i++ {
		if s[i:i+len(parte)] == parte {
			return true
		}
	}
	return false
}
