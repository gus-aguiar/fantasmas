package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fantasmas/internal/ecossistema"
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
	if rc, _, _ := chamar(t, banco, strings.Replace(cmd, `"id":"p"`, `"id":"p2"`, 1), "--autor", "pessoa", "--confirmar", "comando"); rc == 0 {
		t.Fatal("humano sem ateste")
	}
}
