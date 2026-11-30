package ecossistema

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Variáveis que transformam o binário de teste num processo filho.
const (
	envFilho   = "ECOSSISTEMA_TESTE_FILHO"
	envBanco   = "ECOSSISTEMA_TESTE_BANCO"
	envLargada = "ECOSSISTEMA_TESTE_LARGADA"
	envNome    = "ECOSSISTEMA_TESTE_NOME"
)

const porProcesso = 10

// TestMain deixa o próprio binário de teste servir de segundo processo real:
// com envFilho definido, ele roda o papel pedido e sai sem rodar teste nenhum.
func TestMain(m *testing.M) {
	if modo := os.Getenv(envFilho); modo != "" {
		if err := filho(modo); err != nil {
			fmt.Println("ERRO", err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func filho(modo string) error {
	switch modo {
	case "disputa":
		return filhoDisputa(os.Getenv(envBanco), os.Getenv(envLargada), os.Getenv(envNome))
	case "trava":
		return filhoTrava(os.Getenv(envBanco))
	}
	return fmt.Errorf("modo %q desconhecido", modo)
}

// filhoDisputa espera a largada, disputa a revisão 0 e depois grava
// porProcesso ações com retry de CAS.
func filhoDisputa(banco, largada, nome string) error {
	l, err := Abrir(banco)
	if err != nil {
		return err
	}
	defer l.Fechar()
	limite := time.Now().Add(20 * time.Second)
	for {
		if _, err := os.Stat(largada); err == nil {
			break
		}
		if time.Now().After(limite) {
			return errors.New("largada não veio")
		}
		time.Sleep(time.Millisecond)
	}
	ctx := context.Background()
	_, err = l.Executar(ctx, comando("primeiro-"+nome, nome, 0, CmdAcaoSalvar,
		Acao{ID: nome + "-primeira", Resumo: nome, Ator: AtorHumano}))
	switch {
	case err == nil:
		fmt.Println("PRIMEIRO venceu")
	case errors.Is(err, ErrRevisao):
		fmt.Println("PRIMEIRO revisao")
	default:
		return err
	}
	for k := 0; k < porProcesso; k++ {
		id := fmt.Sprintf("%s-k%d", nome, k)
		ok := false
		for tentativa := 0; tentativa < 1000 && !ok; tentativa++ {
			e, err := l.Estado(ctx)
			if err != nil {
				return err
			}
			_, err = l.Executar(ctx, comando("cmd-"+id, nome, e.Revisao, CmdAcaoSalvar,
				Acao{ID: id, Resumo: id, Ator: AtorHumano}))
			if err == nil {
				ok = true
			} else if !errors.Is(err, ErrRevisao) {
				return err
			}
		}
		if !ok {
			return fmt.Errorf("%s não entrou", id)
		}
	}
	fmt.Println("FIM")
	return nil
}

// filhoTrava segura a trava de escrita do banco até a entrada padrão fechar.
func filhoTrava(banco string) error {
	db, err := sql.Open("sqlite", banco)
	if err != nil {
		return err
	}
	defer db.Close()
	ctx := context.Background()
	con, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer con.Close()
	if _, err := con.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	fmt.Println("TRAVADO")
	io.Copy(io.Discard, os.Stdin)
	_, err = con.ExecContext(ctx, "ROLLBACK")
	return err
}

func cmdFilho(modo, banco string, extra ...string) *exec.Cmd {
	c := exec.Command(os.Args[0])
	c.Env = append(os.Environ(), envFilho+"="+modo, envBanco+"="+banco)
	c.Env = append(c.Env, extra...)
	return c
}

func TestTransacaoDoisProcessos(t *testing.T) {
	l, caminho := abrirTemp(t)
	largada := filepath.Join(t.TempDir(), "largada")
	nomes := []string{"p1", "p2"}
	saidas := make([]*bytes.Buffer, len(nomes))
	cmds := make([]*exec.Cmd, len(nomes))
	for i, nome := range nomes {
		saidas[i] = &bytes.Buffer{}
		cmds[i] = cmdFilho("disputa", caminho, envLargada+"="+largada, envNome+"="+nome)
		cmds[i].Stdout = saidas[i]
		cmds[i].Stderr = saidas[i]
		if err := cmds[i].Start(); err != nil {
			t.Fatalf("iniciar %s: %v", nome, err)
		}
	}
	if cmds[0].Process.Pid == cmds[1].Process.Pid || cmds[0].Process.Pid == os.Getpid() {
		t.Fatalf("não são processos distintos")
	}
	if err := os.WriteFile(largada, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	venceram, perderam := 0, 0
	for i, c := range cmds {
		err := c.Wait()
		saida := saidas[i].String()
		if err != nil || !strings.Contains(saida, "FIM") {
			t.Fatalf("processo %s: %v\n%s", nomes[i], err, saida)
		}
		venceram += strings.Count(saida, "PRIMEIRO venceu")
		perderam += strings.Count(saida, "PRIMEIRO revisao")
	}
	if venceram != 1 || perderam != 1 {
		t.Errorf("na revisão 0 venceram %d e perderam %d, quer 1 e 1", venceram, perderam)
	}

	total := 1 + len(nomes)*porProcesso
	e := estadoDe(t, l)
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
}

func TestTransacaoTravaPresa(t *testing.T) {
	_, caminho := abrirTemp(t)
	l, err := abrir(caminho, 50)
	if err != nil {
		t.Fatalf("abrir com espera curta: %v", err)
	}
	defer l.Fechar()

	c := cmdFilho("trava", caminho)
	entrada, err := c.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	saida, err := c.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Start(); err != nil {
		t.Fatalf("iniciar processo da trava: %v", err)
	}
	solto := false
	soltar := func() {
		if !solto {
			solto = true
			entrada.Close()
			c.Wait()
		}
	}
	defer soltar()
	linha, err := bufio.NewReader(saida).ReadString('\n')
	if err != nil || strings.TrimSpace(linha) != "TRAVADO" {
		t.Fatalf("processo da trava disse %q (%v)", linha, err)
	}

	cmd := comando("preso", "gengar", 0, CmdAcaoSalvar, Acao{ID: "a", Resumo: "a", Ator: AtorHumano})
	inicio := time.Now()
	_, err = l.Executar(ctxTeste, cmd)
	exigirErro(t, err, ErrOcupado)
	if d := time.Since(inicio); d > 5*time.Second {
		t.Errorf("espera pela trava não foi limitada: %v", d)
	}
	_, err = abrir(caminho, 50)
	exigirErro(t, err, ErrOcupado)
	if e := estadoDe(t, l); e.Revisao != 0 || len(e.Acoes) != 0 {
		t.Errorf("comando barrado pela trava mudou o estado: %+v", e)
	}

	soltar()
	r, err := l.Executar(ctxTeste, cmd)
	if err != nil || r.Revisao != 1 {
		t.Errorf("depois de solta a trava: recibo %+v, erro %v", r, err)
	}
	if n := contar(t, caminho, "eventos"); n != 1 {
		t.Errorf("eventos = %d, quer 1", n)
	}
}

func TestComandoSalvarRecusaAcaoReivindicada(t *testing.T) {
	l, caminho := abrirTemp(t)
	salvarBot(t, l, botTeste("dev", ""))
	salvarBot(t, l, botTeste("outro", ""))
	salvarAcao(t, l, Acao{ID: "a", Resumo: "a", Ator: AtorNosso, Bot: "dev"})
	// Ainda não há comando de claim: a reivindicação é posta direto no snapshot.
	db := bruto(t, caminho)
	if _, err := db.Exec(`UPDATE snapshot SET estado = replace(estado, '"estado":"aberta"', '"estado":"reivindicada"')`); err != nil {
		t.Fatal(err)
	}
	salvarAcao(t, l, Acao{ID: "b", Resumo: "b", Ator: AtorHumano})
	antes := estadoDe(t, l)
	if antes.Acoes["a"].Estado != AcaoReivindicada || antes.Acoes["b"].Estado != AcaoAberta {
		t.Fatalf("preparo não deixou só a ação a reivindicada: %+v", antes.Acoes)
	}

	casos := map[string]Acao{
		"trocar bot":              {ID: "a", Resumo: "a", Ator: AtorNosso, Bot: "outro", Revisao: 1},
		"trocar bot com estado":   {ID: "a", Resumo: "a", Ator: AtorNosso, Bot: "outro", Estado: AcaoReivindicada, Revisao: 1},
		"trocar missão":           {ID: "a", Resumo: "a", Ator: AtorNosso, Bot: "dev", Missao: "m9", Revisao: 1},
		"acrescentar dependência": {ID: "a", Resumo: "a", Ator: AtorNosso, Bot: "dev", Dependencias: []string{"b"}, Revisao: 1},
		"acrescentar condição": {ID: "a", Resumo: "a", Ator: AtorNosso, Bot: "dev", Revisao: 1,
			Condicao: &Condicao{Descricao: "d"}},
		"só o resumo": {ID: "a", Resumo: "outro resumo", Ator: AtorNosso, Bot: "dev", Revisao: 1},
		"cancelar":    {ID: "a", Resumo: "a", Ator: AtorNosso, Bot: "dev", Estado: AcaoCancelada, Revisao: 1},
	}
	i := 0
	for nome, a := range casos {
		i++
		_, err := l.Executar(ctxTeste, comando(fmt.Sprintf("reiv-%d", i), "gengar", antes.Revisao, CmdAcaoSalvar, a))
		if !errors.Is(err, ErrInvalido) {
			t.Errorf("%s: erro = %v, quer ErrInvalido", nome, err)
		}
	}
	if depois := estadoDe(t, l); !reflect.DeepEqual(antes, depois) {
		t.Errorf("salvar mudou ação reivindicada:\nantes  %+v\ndepois %+v", antes, depois)
	}
}
