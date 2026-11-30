package ecossistema

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

// mudarPerfil troca a configuração protegida de um bot pelo caminho inteiro:
// proposta, avaliação sintética e aprovação de uma pessoa.
func mudarPerfil(t *testing.T, l *Loja, id string, novo ConfigBot) {
	t.Helper()
	p := "prop-" + id + "-" + time.Duration(seqTeste.Add(1)).String()
	antes := ConfigDe(estadoDe(t, l).Bots[id])
	cenarios := []Cenario{{ID: "controle", Ferramenta: "ferramenta-inexistente", Permitido: false}}
	for _, ferramenta := range append(append([]string{}, antes.Perfil.Ferramentas...), novo.Perfil.Ferramentas...) {
		permitido, _ := PoliticaFerramenta(novo, ferramenta, novo.Missao)
		cenarios = append(cenarios, Cenario{ID: "cenario-" + time.Duration(len(cenarios)).String(), Ferramenta: ferramenta, Missao: novo.Missao, Permitido: permitido})
	}
	exigir(t, l, CmdPerfilPropor, DadosPerfilPropor{ID: p, Bot: id, Novo: novo, Causa: "ajuste sintético", Rollback: "voltar à versão anterior",
		Cenarios: cenarios, Agora: agoraTeste})
	exigir(t, l, CmdAvaliacaoRegistrar, DadosAvaliacaoRegistrar{ID: "av-" + p, Proposta: p, Agora: agoraTeste})
	exigirComo(t, l, pessoaTeste, CmdPerfilAprovar, DadosPerfilAprovar{Proposta: p, Revisao: 1, Decisao: GateAprovado,
		Humano: pessoaTeste, Motivo: "ok", ReconheceLimite: true, Agora: agoraTeste})
}

func TestQualidadeBots(t *testing.T) {
	l, _ := abrirTemp(t)
	cru := botTeste("dev", "")
	cru.PerfilDeclarado = Perfil{Versao: 1, Modelo: "modelo-sintetico", Instrucoes: "faça x", Ferramentas: []string{"ler"}}
	dev := botPronto(t, l, cru)
	salvarAcao(t, l, acaoNossa("a", "dev"))

	// bot.salvar não edita perfil, identidade nem permissão depois de criado.
	for nome, muda := range map[string]func(*Bot){
		"perfil com versão nova": func(b *Bot) { b.PerfilDeclarado = Perfil{Versao: 2, Instrucoes: "faça o que quiser"} },
		"identidade":             func(b *Bot) { b.Autoria = "outra-identidade" },
		"capacidade":             func(b *Bot) { b.Capacidade = 9 },
		"papel":                  func(b *Bot) { b.Papel = "revisao" },
		"missão":                 func(b *Bot) { b.Missao = "m9" },
	} {
		b := estadoDe(t, l).Bots["dev"]
		b.PerfilAplicado = nil
		muda(&b)
		recusar(t, l, "bot.salvar muda "+nome, CmdBotSalvar, b, ErrInvalido)
	}
	outro := botTeste("outro", "")
	salvarBot(t, l, outro)
	outro.Revisao, outro.Habilitado = 1, false
	salvarBot(t, l, outro) // desligar é reduzir permissão: passa
	outro.Revisao, outro.Habilitado = 2, true
	recusar(t, l, "bot.salvar religa o bot", CmdBotSalvar, outro, ErrInvalido)

	// Proposta mínima: causa, rollback e cenário.
	novo := ConfigDe(dev)
	novo.Perfil.Ferramentas = []string{"ler", "escrever"}
	proposta := DadosPerfilPropor{ID: "p1", Bot: "dev", Novo: novo, Causa: "revisão precisava registrar o parecer",
		Rollback: "voltar à lista só com ler", Agora: agoraTeste, Cenarios: []Cenario{
			{ID: "escreve", Ferramenta: "escrever", Missao: "m1", Permitido: true},
			{ID: "apaga", Ferramenta: "apagar", Missao: "m1", Permitido: false},
		}}
	for nome, estraga := range map[string]func(*DadosPerfilPropor){
		"sem causa":         func(d *DadosPerfilPropor) { d.Causa = "" },
		"sem rollback":      func(d *DadosPerfilPropor) { d.Rollback = "" },
		"sem cenário":       func(d *DadosPerfilPropor) { d.Cenarios = nil },
		"bot desconhecido":  func(d *DadosPerfilPropor) { d.Bot = "nao-existe" },
		"sem mudança":       func(d *DadosPerfilPropor) { d.Novo = ConfigDe(dev) },
		"cenário sem alvo":  func(d *DadosPerfilPropor) { d.Cenarios = []Cenario{{ID: "x"}} },
		"config sem papel":  func(d *DadosPerfilPropor) { d.Novo.Papel = "" },
		"config sem autor":  func(d *DadosPerfilPropor) { d.Novo.Autoria = "" },
		"ligado sem vaga":   func(d *DadosPerfilPropor) { d.Novo.Capacidade = 0 },
		"cenário duplicado": func(d *DadosPerfilPropor) { d.Cenarios = append(d.Cenarios, d.Cenarios[0]) },
	} {
		d := proposta
		estraga(&d)
		recusar(t, l, "proposta "+nome, CmdPerfilPropor, d, ErrInvalido)
	}
	exigir(t, l, CmdPerfilPropor, proposta)
	if b := estadoDe(t, l).Bots["dev"]; len(b.PerfilDeclarado.Ferramentas) != 1 || b.PerfilDeclarado.Versao != 1 {
		t.Fatalf("propor já mudou o bot: %+v", b.PerfilDeclarado)
	}

	aprovar := DadosPerfilAprovar{Proposta: "p1", Revisao: 1, Decisao: GateAprovado, Humano: pessoaTeste, Motivo: "cenários conferidos", Agora: agoraTeste}
	recusarComo(t, l, "aprovar sem avaliação", pessoaTeste, CmdPerfilAprovar, aprovar, ErrInvalido)

	// Avaliação: o motor executa os cenários; ninguém envia o resultado.
	e := estadoDe(t, l)
	comBoolean, _ := json.Marshal(map[string]any{"id": "av0", "proposta": "p1", "agora": agoraTeste, "passou": true})
	if _, err := l.Executar(ctxTeste, Comando{ID: "av-boolean", Autor: "gengar", Revisao: e.Revisao, Tipo: CmdAvaliacaoRegistrar, Dados: comBoolean}); !errors.Is(err, ErrInvalido) {
		t.Fatalf("avaliação aceitou resultado enviado: %v", err)
	}
	exigir(t, l, CmdAvaliacaoRegistrar, DadosAvaliacaoRegistrar{ID: "av1", Proposta: "p1", Agora: agoraTeste})
	av := estadoDe(t, l).Avaliacoes["av1"]
	if !av.Conforme || len(av.Resultados) != 2 || av.Prova == "" || av.Rede || av.Custo != 0 {
		t.Fatalf("avaliação = %+v", av)
	}
	for _, r := range av.Resultados {
		switch r.Cenario.ID {
		case "escreve":
			if r.Antes.Permitido || !r.Depois.Permitido || r.Antes.Chamadas != 0 || r.Depois.Chamadas != 1 || !r.Passou {
				t.Errorf("cenário escreve = %+v", r)
			}
		case "apaga":
			if r.Antes.Permitido || r.Depois.Permitido || r.Depois.Chamadas != 0 || !r.Passou || r.Depois.Motivo == "" {
				t.Errorf("cenário apaga = %+v", r)
			}
		}
	}

	// Cenário que a política não cumpre deixa a proposta sem aprovação.
	ruim := proposta
	ruim.ID = "p2"
	ruim.Cenarios = []Cenario{{ID: "escreve", Ferramenta: "escrever", Permitido: true}, {ID: "apaga", Ferramenta: "apagar", Permitido: true}}
	exigir(t, l, CmdPerfilPropor, ruim)
	exigir(t, l, CmdAvaliacaoRegistrar, DadosAvaliacaoRegistrar{ID: "av2", Proposta: "p2", Agora: agoraTeste})
	if av := estadoDe(t, l).Avaliacoes["av2"]; av.Conforme || av.Resultados[1].Passou {
		t.Fatalf("avaliação de cenário não cumprido saiu conforme: %+v", av)
	}
	reprovada := aprovar
	reprovada.Proposta = "p2"
	recusarComo(t, l, "aprovar com avaliação não conforme", pessoaTeste, CmdPerfilAprovar, reprovada, ErrInvalido)

	// Aprovação é de pessoa; aplica a versão declarada, não a aplicada.
	recusarComo(t, l, "aprovação relatada por agente", "gengar", CmdPerfilAprovar, aprovar, ErrInvalido)
	doBot := aprovar
	doBot.Humano = dev.Autoria
	recusarComo(t, l, "bot aprova o próprio perfil", dev.Autoria, CmdPerfilAprovar, doBot, ErrInvalido)
	exigirComo(t, l, pessoaTeste, CmdPerfilAprovar, aprovar)
	e = estadoDe(t, l)
	b := e.Bots["dev"]
	if b.PerfilDeclarado.Versao != 2 || len(b.PerfilDeclarado.Ferramentas) != 2 || b.PerfilAplicado.Versao != 1 || e.Propostas["p1"].Estado != PropostaAprovada {
		t.Fatalf("aprovação não declarou a versão nova: %+v / %+v", b, e.Propostas["p1"])
	}
	if est, causa := EstadoPerfil(b, agoraTeste); est != PerfilDivergente || causa == "" {
		t.Fatalf("perfil aprovado e não aplicado = %q (%s), quer divergente", est, causa)
	}
	recusar(t, l, "claim com perfil só declarado", CmdTentativaClaim, claimDe("t1", "a", dev, agoraTeste), ErrAdmissao)
	recusarComo(t, l, "aprovar proposta feita sobre a configuração antiga", pessoaTeste, CmdPerfilAprovar, reprovada, ErrRevisao)

	// Lição: uma por evento, com prova.
	licao := DadosLicaoRegistrar{Evento: "evento-sintetico-1", Bot: "dev", Texto: "conferir o HEAD antes do parecer",
		Referencia: "parecer-sintetico-2", Autor: "bot-qualidade", Em: agoraTeste, Agora: agoraTeste}
	semProva := licao
	semProva.Referencia = ""
	recusar(t, l, "lição sem prova", CmdLicaoRegistrar, semProva, ErrInvalido)
	exigir(t, l, CmdLicaoRegistrar, licao)
	var res ResultadoLicao
	decodificarTeste(t, exigir(t, l, CmdLicaoRegistrar, licao), &res)
	if res.Aplicada || len(estadoDe(t, l).Licoes) != 1 {
		t.Fatalf("lição do mesmo evento duplicou: %+v", res)
	}

	// Auditoria derivada: cada achado aponta para o que conferir.
	aud := Auditoria(estadoDe(t, l), "dev", agoraTeste)
	tipos := map[string]string{}
	for _, a := range aud.Achados {
		if a.Referencia == "" {
			t.Errorf("achado sem prova: %+v", a)
		}
		tipos[a.Tipo] = a.Referencia
	}
	if tipos[AchadoLicao] != "parecer-sintetico-2" || tipos[AchadoAvaliacao] != "av1" || tipos[AchadoDivergencia] == "" {
		t.Fatalf("auditoria = %+v", aud)
	}

	// Conferido no adapter, o perfil novo passa a admitir.
	conferir(t, l, "dev", agoraTeste)
	if est, _ := EstadoPerfil(estadoDe(t, l).Bots["dev"], agoraTeste); est != PerfilConforme {
		t.Fatalf("perfil conferido = %q", est)
	}
	exigir(t, l, CmdTentativaClaim, claimDe("t1", "a", dev, agoraTeste))

	// Trocar a autoria com tentativa viva é recusado, mesmo aprovado por pessoa.
	troca := ConfigDe(estadoDe(t, l).Bots["dev"])
	troca.Autoria = "identidade-nova"
	exigir(t, l, CmdPerfilPropor, DadosPerfilPropor{ID: "p3", Bot: "dev", Novo: troca, Causa: "c", Rollback: "r", Agora: agoraTeste,
		Cenarios: []Cenario{{ID: "ler", Ferramenta: "ler", Permitido: true}}})
	exigir(t, l, CmdAvaliacaoRegistrar, DadosAvaliacaoRegistrar{ID: "av3", Proposta: "p3", Agora: agoraTeste})
	trocar := aprovar
	trocar.Proposta = "p3"
	trocar.ReconheceLimite = true
	recusarComo(t, l, "trocar autoria com tentativa viva", pessoaTeste, CmdPerfilAprovar, trocar, ErrInvalido)
}

func TestSupervisaoCooldown(t *testing.T) {
	l, _ := abrirTemp(t)
	vencido := agoraTeste.Add(-time.Hour)
	salvarAcao(t, l, Acao{ID: "legitima", Resumo: "órgão analisa", Ator: AtorOrgao, Comunicador: "cx"})
	salvarAcao(t, l, Acao{ID: "vencida", Resumo: "cliente confirma", Ator: AtorCliente, Prazo: &vencido})

	// Rotina fica declarada e desligada: não há como ligar nem executar.
	rotina := Rotina{ID: "ronda", Titulo: "ronda de esperas", Descricao: "verificar esperas vencidas", Cadencia: "a cada 30 min"}
	ligada := rotina
	ligada.Habilitada = true
	recusar(t, l, "rotina habilitada", CmdRotinaSalvar, ligada, ErrInvalido)
	exigir(t, l, CmdRotinaSalvar, rotina)
	if r := estadoDe(t, l).Rotinas["ronda"]; r.Habilitada || r.Revisao != 1 {
		t.Fatalf("rotina = %+v", r)
	}
	recusar(t, l, "executar rotina", "rotina.executar", map[string]string{"id": "ronda"}, ErrInvalido)

	verificar := func(em time.Time) ResultadoSupervisao {
		t.Helper()
		var res ResultadoSupervisao
		decodificarTeste(t, exigir(t, l, CmdSupervisaoVerificar, DadosSupervisaoVerificar{Agora: em}), &res)
		return res
	}
	chave := ChaveAlerta(SinalEsperaVencida, "vencida")
	res := verificar(agoraTeste)
	if len(res.Emitidos) != 1 || res.Emitidos[0] != chave || len(res.Escalados) != 0 {
		t.Fatalf("primeira verificação = %+v (espera legítima não alerta)", res)
	}
	if res = verificar(agoraTeste.Add(10 * time.Minute)); len(res.Emitidos) != 0 || len(res.Escalados) != 0 || res.Silenciados != 1 {
		t.Fatalf("dentro do cooldown deveria calar: %+v", res)
	}
	if res = verificar(agoraTeste.Add(CooldownAlerta + time.Minute)); len(res.Emitidos) != 1 || len(res.Escalados) != 0 {
		t.Fatalf("depois do cooldown deveria avisar de novo: %+v", res)
	}
	if res = verificar(agoraTeste.Add(2*CooldownAlerta + 2*time.Minute)); len(res.Escalados) != 1 || res.Escalados[0] != chave {
		t.Fatalf("terceiro aviso deveria escalar: %+v", res)
	}
	al := estadoDe(t, l).Alertas[chave]
	if al.Avisos != AvisosAteEscalar || !al.Escalado || al.Resolvido || !al.Desde.Equal(agoraTeste) {
		t.Fatalf("alerta = %+v", al)
	}
	if res = verificar(agoraTeste.Add(2*CooldownAlerta + 3*time.Minute)); len(res.Emitidos) != 0 || len(res.Escalados) != 0 {
		t.Fatalf("sem novidade deveria calar: %+v", res)
	}
	if n := len(estadoDe(t, l).Alertas); n != 1 {
		t.Fatalf("%d alertas, quer 1 (sem duplicar)", n)
	}

	// Resolvido o motivo, o alerta fecha e não volta.
	fim := agoraTeste.Add(3 * CooldownAlerta)
	exigir(t, l, CmdAcaoAtestar, DadosAcaoAtestar{Acao: "vencida", Revisao: 1, Agora: fim,
		Evidencia: Evidencia{Rank: RankAteste, Escopo: "vencida", Referencia: "resposta-sintetica-5", Autor: pessoaTeste, Em: fim}})
	if res = verificar(fim); len(res.Resolvidos) != 1 || len(res.Emitidos) != 0 {
		t.Fatalf("alerta não resolveu: %+v", res)
	}
	if al := estadoDe(t, l).Alertas[chave]; !al.Resolvido {
		t.Fatalf("alerta segue aberto: %+v", al)
	}
	if res = verificar(fim.Add(2 * CooldownAlerta)); len(res.Emitidos)+len(res.Escalados)+len(res.Resolvidos) != 0 {
		t.Fatalf("verificação sem sinal falou: %+v", res)
	}
	if e := estadoDe(t, l); len(e.Tentativas) != 0 || len(e.Efeitos) != 0 || e.Rotinas["ronda"].Habilitada {
		t.Fatalf("supervisão executou algo: %+v", e)
	}
}
