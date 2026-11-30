package ecossistema

import (
	"reflect"
	"testing"
	"time"
)

var agoraTeste = time.Date(2030, 1, 2, 12, 0, 0, 0, time.UTC)

// estadoCom monta um Estado sintético direto na memória, sem loja.
func estadoCom(bots []Bot, acoes []Acao) Estado {
	e := estadoVazio()
	for _, b := range bots {
		e.Bots[b.ID] = b
	}
	for _, a := range acoes {
		if a.Estado == "" {
			a.Estado = AcaoAberta
		}
		if a.Ator == "" {
			a.Ator = AtorNosso
		}
		if a.Resumo == "" {
			a.Resumo = "resumo " + a.ID
		}
		e.Acoes[a.ID] = a
	}
	return e
}

func botTeste(id, missao string) Bot {
	return Bot{ID: id, Papel: "desenvolvimento", Autoria: "identidade-" + id, Missao: missao,
		Habilitado: true, Capacidade: 1, PerfilDeclarado: Perfil{Versao: 1}}
}

func prazoEm(d time.Duration) *time.Time {
	t := agoraTeste.Add(d)
	return &t
}

// escolhida devolve o ID da ação escolhida, ou "" quando nenhuma.
func escolhida(t *testing.T, e Estado, bot, missao string) (string, Escolha) {
	t.Helper()
	esc, err := Proxima(e, bot, missao, agoraTeste)
	if err != nil {
		t.Fatalf("Proxima(%q,%q): %v", bot, missao, err)
	}
	if esc.Motivo == "" {
		t.Errorf("Proxima(%q,%q) sem motivo", bot, missao)
	}
	if esc.Acao == nil {
		return "", esc
	}
	return esc.Acao.ID, esc
}

func motivoDe(esc Escolha, id string) string {
	for _, r := range esc.Retidas {
		if r.ID == id {
			return r.Motivo
		}
	}
	return ""
}

func TestOrdemElegibilidade(t *testing.T) {
	t.Run("prioridade, prazo, rank e ID", func(t *testing.T) {
		e := estadoCom([]Bot{botTeste("dev", "")}, []Acao{
			{ID: "c0", Bot: "dev", Prioridade: 5, Rank: 2},
			{ID: "b", Bot: "dev", Prioridade: 5, Rank: 1},
			{ID: "a", Bot: "dev", Prioridade: 5, Rank: 1},
			{ID: "d2", Bot: "dev", Prioridade: 5, Rank: 1, Prazo: prazoEm(2 * time.Hour)},
			{ID: "d1", Bot: "dev", Prioridade: 5, Rank: 5, Prazo: prazoEm(time.Hour)},
			{ID: "p9", Bot: "dev", Prioridade: 9, Rank: 9},
		})
		var ordem []string
		for i := 0; i < 10; i++ {
			id, _ := escolhida(t, e, "dev", "")
			if id == "" {
				break
			}
			ordem = append(ordem, id)
			a := e.Acoes[id]
			a.Estado = AcaoConcluida
			e.Acoes[id] = a
		}
		quer := []string{"p9", "d1", "d2", "a", "b", "c0"}
		if !reflect.DeepEqual(ordem, quer) {
			t.Fatalf("ordem = %v, quer %v", ordem, quer)
		}
	})

	t.Run("bot e escopo", func(t *testing.T) {
		e := estadoCom(
			[]Bot{botTeste("dev", ""), botTeste("m1bot", "m1"), botTeste("outro", ""),
				{ID: "parado", Papel: "revisao", Autoria: "x", Capacidade: 1, PerfilDeclarado: Perfil{Versao: 1}}},
			[]Acao{
				{ID: "de-outro", Bot: "outro", Prioridade: 99},
				{ID: "externa", Ator: AtorHM, Comunicador: "cx", Prioridade: 99},
				{ID: "sem-bot", Prioridade: 99},
				{ID: "dev-m2", Bot: "dev", Missao: "m2", Prioridade: 3},
				{ID: "dev-m1", Bot: "dev", Missao: "m1", Prioridade: 1},
				{ID: "fora-do-escopo", Bot: "m1bot", Missao: "m2", Prioridade: 50},
				{ID: "no-escopo", Bot: "m1bot", Missao: "m1", Prioridade: 1},
				{ID: "do-parado", Bot: "parado", Prioridade: 1},
				{ID: "ja-pega", Bot: "dev", Prioridade: 80, Estado: AcaoReivindicada},
				{ID: "feita", Bot: "dev", Prioridade: 80, Estado: AcaoConcluida},
				{ID: "cancelada", Bot: "dev", Prioridade: 80, Estado: AcaoCancelada},
			})
		if id, _ := escolhida(t, e, "dev", ""); id != "dev-m2" {
			t.Errorf("dev sem filtro = %q, quer dev-m2", id)
		}
		if id, _ := escolhida(t, e, "dev", "m1"); id != "dev-m1" {
			t.Errorf("dev na missão m1 = %q, quer dev-m1", id)
		}
		if id, _ := escolhida(t, e, "dev", "m9"); id != "" {
			t.Errorf("dev na missão m9 = %q, quer nenhuma", id)
		}
		if id, _ := escolhida(t, e, "m1bot", ""); id != "no-escopo" {
			t.Errorf("m1bot = %q, quer no-escopo (ação de outra missão fica fora do escopo)", id)
		}
		if id, _ := escolhida(t, e, "m1bot", "m2"); id != "" {
			t.Errorf("m1bot pedindo m2 = %q, quer nenhuma", id)
		}
		if id, _ := escolhida(t, e, "parado", ""); id != "" {
			t.Errorf("bot desabilitado recebeu %q", id)
		}
		if _, err := Proxima(e, "fantasma-inexistente", "", agoraTeste); err == nil {
			t.Errorf("bot desconhecido deveria ser erro")
		}
	})

	t.Run("humano condicional", func(t *testing.T) {
		e := estadoCom([]Bot{botTeste("dev", "")}, []Acao{
			{ID: "aprovar", Ator: AtorHumano, Prioridade: 9,
				Condicao: &Condicao{Descricao: "revisão independente concluída"}},
			{ID: "bot-condicional", Bot: "dev", Prioridade: 9,
				Condicao: &Condicao{Descricao: "ambiente no ar"}},
		})
		id, esc := escolhida(t, e, "", "")
		if id != "" {
			t.Fatalf("ação humana sem prova entrou na atenção: %q", id)
		}
		if m := motivoDe(esc, "aprovar"); m != MotivoCondicao {
			t.Errorf("motivo de aprovar = %q, quer %q", m, MotivoCondicao)
		}
		id, esc = escolhida(t, e, "dev", "")
		if id != "" || motivoDe(esc, "bot-condicional") != MotivoCondicao {
			t.Errorf("ação de bot sem prova: escolhida %q, retidas %v", id, esc.Retidas)
		}

		a := e.Acoes["aprovar"]
		a.Condicao = &Condicao{Descricao: a.Condicao.Descricao,
			Prova: &Prova{Referencia: "parecer-7", Autor: "revisor", Em: agoraTeste.Add(-time.Minute)}}
		e.Acoes["aprovar"] = a
		if id, _ := escolhida(t, e, "", ""); id != "aprovar" {
			t.Errorf("ação humana com prova = %q, quer aprovar", id)
		}
		if id, _ := escolhida(t, e, "dev", ""); id != "" {
			t.Errorf("bot recebeu ação humana ou sem prova: %q", id)
		}

		// Prova datada no futuro ainda não vale.
		a.Condicao.Prova.Em = agoraTeste.Add(time.Hour)
		e.Acoes["aprovar"] = a
		if id, _ := escolhida(t, e, "", ""); id != "" {
			t.Errorf("prova futura liberou %q", id)
		}
	})

	t.Run("dependência cancelada, desconhecida e pendente", func(t *testing.T) {
		e := estadoCom([]Bot{botTeste("dev", "")}, []Acao{
			{ID: "base-feita", Bot: "dev", Estado: AcaoConcluida},
			{ID: "base-cancelada", Bot: "dev", Estado: AcaoCancelada},
			{ID: "base-pega", Bot: "dev", Estado: AcaoReivindicada},
			{ID: "x-cancelada", Bot: "dev", Prioridade: 9, Dependencias: []string{"base-feita", "base-cancelada"}},
			{ID: "x-desconhecida", Bot: "dev", Prioridade: 9, Dependencias: []string{"nao-existe"}},
			{ID: "x-pendente", Bot: "dev", Prioridade: 9, Dependencias: []string{"base-pega"}},
			{ID: "x-livre", Bot: "dev", Prioridade: 1, Dependencias: []string{"base-feita"}},
		})
		id, esc := escolhida(t, e, "dev", "")
		if id != "x-livre" {
			t.Fatalf("escolhida = %q, quer x-livre", id)
		}
		quer := map[string]string{
			"x-cancelada":    MotivoDependenciaCancelada,
			"x-desconhecida": MotivoDependenciaDesconhecida,
			"x-pendente":     MotivoDependenciaPendente,
		}
		for acao, motivo := range quer {
			if m := motivoDe(esc, acao); m != motivo {
				t.Errorf("motivo de %s = %q, quer %q", acao, m, motivo)
			}
		}
		if len(esc.Retidas) != len(quer) {
			t.Errorf("retidas = %v, quer só as %d bloqueadas", esc.Retidas, len(quer))
		}
	})
}

func TestCiclo(t *testing.T) {
	t.Run("fila não libera ação em ciclo", func(t *testing.T) {
		e := estadoCom([]Bot{botTeste("dev", "")}, []Acao{
			{ID: "a", Bot: "dev", Dependencias: []string{"b"}},
			{ID: "b", Bot: "dev", Dependencias: []string{"c"}},
			{ID: "c", Bot: "dev", Dependencias: []string{"a"}},
			{ID: "sozinha", Bot: "dev", Dependencias: []string{"sozinha"}},
			// Ciclo em que a outra ponta já consta como concluída.
			{ID: "volta", Bot: "dev", Dependencias: []string{"ida"}},
			{ID: "ida", Bot: "dev", Estado: AcaoConcluida, Dependencias: []string{"volta"}},
		})
		id, esc := escolhida(t, e, "dev", "")
		if id != "" {
			t.Fatalf("ação em ciclo liberada: %q", id)
		}
		for _, acao := range []string{"a", "b", "c", "sozinha", "volta"} {
			if m := motivoDe(esc, acao); m != MotivoCiclo {
				t.Errorf("motivo de %s = %q, quer %q", acao, m, MotivoCiclo)
			}
		}
	})

	t.Run("salvar recusa ciclo de dependência e de pai", func(t *testing.T) {
		l, _ := abrirTemp(t)
		salvarBot(t, l, botTeste("dev", ""))
		salvarAcao(t, l, Acao{ID: "a", Resumo: "a", Ator: AtorNosso, Bot: "dev"})
		salvarAcao(t, l, Acao{ID: "b", Resumo: "b", Ator: AtorNosso, Bot: "dev", Dependencias: []string{"a"}})
		salvarAcao(t, l, Acao{ID: "c", Resumo: "c", Ator: AtorNosso, Bot: "dev", Dependencias: []string{"b"}, Pai: "b"})
		antes := estadoDe(t, l)

		recusas := []Acao{
			{ID: "a", Resumo: "a", Ator: AtorNosso, Bot: "dev", Dependencias: []string{"c"}, Revisao: 1},
			{ID: "a", Resumo: "a", Ator: AtorNosso, Bot: "dev", Dependencias: []string{"a"}, Revisao: 1},
			{ID: "b", Resumo: "b", Ator: AtorNosso, Bot: "dev", Dependencias: []string{"a"}, Pai: "c", Revisao: 1},
			{ID: "nova", Resumo: "n", Ator: AtorNosso, Bot: "dev", Pai: "nova"},
			{ID: "nova", Resumo: "n", Ator: AtorNosso, Bot: "dev", Dependencias: []string{"nao-existe"}},
			{ID: "nova", Resumo: "n", Ator: AtorNosso, Bot: "dev", Pai: "nao-existe"},
		}
		for i, a := range recusas {
			_, err := l.Executar(ctxTeste, comando("ciclo-"+string(rune('a'+i)), "gengar", antes.Revisao, CmdAcaoSalvar, a))
			exigirErro(t, err, ErrInvalido)
		}
		if depois := estadoDe(t, l); !reflect.DeepEqual(antes, depois) {
			t.Errorf("recusas mudaram o estado:\nantes  %+v\ndepois %+v", antes, depois)
		}
	})
}
