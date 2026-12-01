package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fantasmas/internal/ecossistema"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func chamar(t *testing.T, banco, entrada string, args ...string) (int, string, string) {
	t.Helper()
	var out, er bytes.Buffer
	rc := rodar(append([]string{"--banco", banco}, args...), strings.NewReader(entrada), &out, &er, dependencias{agora: func() time.Time { return time.Date(2030, 1, 2, 12, 0, 0, 0, time.UTC) }})
	return rc, out.String(), er.String()
}
func TestCLIInitComandoReplay(t *testing.T) {
	banco := filepath.Join(t.TempDir(), "privado", "estado.db")
	if rc, _, e := chamar(t, banco, "", "--autor", "pessoa", "--confirmar", "init"); rc != 0 {
		t.Fatal(e)
	}
	cmd := `{"id":"criar","autor":"pessoa","revisao":0,"tipo":"acao.salvar","dados":{"id":"a","resumo":"Ação fictícia","ator":"humano"}}`
	args := []string{"--autor", "pessoa", "--confirmar", "comando"}
	rc, primeiro, e := chamar(t, banco, cmd, args...)
	if rc != 0 {
		t.Fatal(e)
	}
	rc, replay, e := chamar(t, banco, cmd, args...)
	if rc != 0 || primeiro != replay {
		t.Fatalf("replay: %d %s %s", rc, replay, e)
	}
	velho := strings.Replace(cmd, `"id":"criar"`, `"id":"outro"`, 1)
	if rc, _, _ := chamar(t, banco, velho, args...); rc == 0 {
		t.Fatal("CAS ignorado")
	}
	rc, raw, e := chamar(t, banco, "", "projecao")
	if rc != 0 {
		t.Fatal(e)
	}
	var p ecossistema.Projecao
	if json.Unmarshal([]byte(raw), &p) != nil || p.Revisao != 1 {
		t.Fatal(raw)
	}
	if rc, _, _ := chamar(t, banco, cmd, "--autor", "outro", "--confirmar", "comando"); rc == 0 {
		t.Fatal("autor divergente aceito")
	}
	if rc, _, _ := chamar(t, banco, cmd, "--autor", "pessoa", "comando"); rc == 0 {
		t.Fatal("mutação sem confirmar")
	}
	if rc, _, _ := chamar(t, banco, cmd+cmd, args...); rc == 0 {
		t.Fatal("JSON extra aceito")
	}
}
func TestCLILeituraNaoCria(t *testing.T) {
	raiz := filepath.Join(t.TempDir(), "ausente")
	banco := filepath.Join(raiz, "estado.db")
	rc, raw, e := chamar(t, banco, "", "projecao")
	if rc != 0 || !strings.Contains(raw, `"ausente"`) {
		t.Fatalf("%d %s %s", rc, raw, e)
	}
	if _, err := os.Stat(raiz); !os.IsNotExist(err) {
		t.Fatal("leitura criou pasta")
	}
	if rc, _, _ := chamar(t, banco, "", "next"); rc == 0 {
		t.Fatal("next sem banco deve falhar")
	}
	if rc, _, _ := chamar(t, banco, "", "--endereco", "0.0.0.0:7482", "servir"); rc == 0 {
		t.Fatal("binding aberto")
	}
}
func TestCLIHostClockEAteste(t *testing.T) {
	banco := filepath.Join(t.TempDir(), "p", "b.db")
	chamar(t, banco, "", "--autor", "pessoa", "--confirmar", "init")
	cmd := `{"id":"p","autor":"pessoa","revisao":0,"tipo":"politica.definir","dados":{"capacidade_global":2,"revisao":0,"humano":"pessoa","agora":"1900-01-01T00:00:00Z"}}`
	args := []string{"--autor", "pessoa", "--confirmar", "--ateste-humano", "pessoa", "comando"}
	if rc, _, e := chamar(t, banco, cmd, args...); rc != 0 {
		t.Fatal(e)
	}
	e, err := ecossistema.Ler(context.Background(), banco)
	if err != nil {
		t.Fatal(err)
	}
	if e.Relogio.Year() != 2030 || e.Politica.CapacidadeGlobal != 2 {
		t.Fatalf("clock/política %+v", e.Politica)
	}
	// O mesmo envelope persiste como recibo; nova hora não transforma replay em conflito.
	var out, er bytes.Buffer
	rc := rodar(append([]string{"--banco", banco}, args...), strings.NewReader(cmd), &out, &er, dependencias{agora: func() time.Time { return time.Date(2030, 1, 2, 12, 1, 0, 0, time.UTC) }})
	if rc != 0 {
		t.Fatal(er.String())
	}
	// Revisão certa (1): a recusa só pode vir da guarda do ateste humano.
	p2 := strings.Replace(strings.Replace(cmd, `"id":"p"`, `"id":"p2"`, 1), `"revisao":0,"tipo"`, `"revisao":1,"tipo"`, 1)
	p2 = strings.Replace(p2, `"capacidade_global":2,"revisao":0`, `"capacidade_global":3,"revisao":1`, 1)
	rc, _, er2 := chamar(t, banco, p2, "--autor", "pessoa", "--confirmar", "comando")
	if rc == 0 || !strings.Contains(er2, "ateste-humano") {
		t.Fatalf("humano sem ateste: rc %d, stderr %q", rc, er2)
	}
	if e, err := ecossistema.Ler(context.Background(), banco); err != nil || e.Politica.CapacidadeGlobal != 2 {
		t.Fatalf("recusa mudou a política: %+v %v", e.Politica, err)
	}
	// O mesmo comando, com o ateste, entra: a recusa anterior era da guarda.
	if rc, _, e := chamar(t, banco, p2, args...); rc != 0 {
		t.Fatal(e)
	}
}

// TestCLIGuardasDoAteste: cada ramo da guarda recusa pela própria guarda, com o
// banco íntegro e a revisão certa, e nada é gravado.
func TestCLIGuardasDoAteste(t *testing.T) {
	banco := filepath.Join(t.TempDir(), "p", "b.db")
	chamar(t, banco, "", "--autor", "pessoa", "--confirmar", "init")
	politica := `{"id":"%s","autor":"pessoa","revisao":0,"tipo":"politica.definir","dados":{"capacidade_global":2,"revisao":0,"humano":"%s"}}`
	cru := `{"id":"cru","autor":"pessoa","revisao":0,"tipo":"perfil.aplicar","dados":{"bot":"dev","revisao":0}}`
	reconciliar := `{"id":"rec","autor":"pessoa","revisao":0,"tipo":"efeito.reconciliar","dados":{"efeito":"e1","resultado":"falhou","prova":{"referencia":"r","fonte":"f","em":"2030-01-02T12:00:00Z"},"encerramento":{"referencia":"r","fonte":"f","em":"2030-01-02T12:00:00Z"},"humano":"pessoa"}}`
	casos := []struct {
		nome, entrada, quer string
		args                []string
	}{
		{"ateste diferente do autor", strings.Replace(politica, "%s", "g1", 1), "ateste humano deve ser igual",
			[]string{"--autor", "pessoa", "--ateste-humano", "outra", "--confirmar", "comando"}},
		{"dados.humano diferente do ateste", "", "decisão exige",
			[]string{"--autor", "pessoa", "--ateste-humano", "pessoa", "--confirmar", "comando"}},
		{"perfil.aplicar cru", cru, "perfil-conferir",
			[]string{"--autor", "pessoa", "--confirmar", "comando"}},
		{"encerramento de efeito sem ateste", reconciliar, "decisão exige",
			[]string{"--autor", "pessoa", "--confirmar", "comando"}},
	}
	casos[0].entrada = fmt.Sprintf(politica, "g1", "pessoa")
	casos[1].entrada = fmt.Sprintf(politica, "g2", "outra")
	for _, c := range casos {
		rc, _, er := chamar(t, banco, c.entrada, c.args...)
		if rc == 0 || !strings.Contains(er, c.quer) {
			t.Errorf("%s: rc %d, stderr %q, quer conter %q", c.nome, rc, er, c.quer)
		}
		if e, err := ecossistema.Ler(context.Background(), banco); err != nil || e.Revisao != 0 {
			t.Errorf("%s: recusa mudou o banco: revisão %d %v", c.nome, e.Revisao, err)
		}
	}
}
