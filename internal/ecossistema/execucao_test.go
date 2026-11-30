package ecossistema

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var seqTeste atomic.Int64

// tentar executa um comando na revisão global atual e devolve o erro.
func tentar(t *testing.T, l *Loja, tipo string, dados any) (Recibo, error) {
	t.Helper()
	e := estadoDe(t, l)
	return l.Executar(ctxTeste, comando(fmt.Sprintf("t2-%d", seqTeste.Add(1)), "gengar", e.Revisao, tipo, dados))
}

// exigir executa um comando e exige sucesso.
func exigir(t *testing.T, l *Loja, tipo string, dados any) Recibo {
	t.Helper()
	r, err := tentar(t, l, tipo, dados)
	if err != nil {
		t.Fatalf("%s: %v", tipo, err)
	}
	return r
}

// recusar executa um comando e exige o erro dado, sem mudança de estado.
func recusar(t *testing.T, l *Loja, nome, tipo string, dados any, quer error) {
	t.Helper()
	antes := estadoDe(t, l).Revisao
	_, err := tentar(t, l, tipo, dados)
	if !errors.Is(err, quer) {
		t.Errorf("%s: erro = %v, quer %v", nome, err, quer)
	}
	if depois := estadoDe(t, l).Revisao; depois != antes {
		t.Errorf("%s: recusa mudou a revisão de %d para %d", nome, antes, depois)
	}
}

// observado é a observação sintética de que o runtime tem o perfil declarado.
func observado(b Bot) ObservacaoPerfil {
	return ObservacaoPerfil{Versao: b.PerfilDeclarado.Versao, Hash: HashPerfil(b.PerfilDeclarado),
		Fonte: "verificador-sintetico", ConferidoEm: agoraTeste}
}

// botPronto salva o bot e registra o perfil aplicado conforme o declarado.
func botPronto(t *testing.T, l *Loja, b Bot) Bot {
	t.Helper()
	salvarBot(t, l, b)
	exigir(t, l, CmdPerfilAplicar, DadosPerfilAplicar{Bot: b.ID, Revisao: 1, Observado: observado(b)})
	return estadoDe(t, l).Bots[b.ID]
}

func autorDe(b Bot) Autoria { return Autoria{Identidade: b.Autoria, Sessao: "sessao-" + b.ID} }

func claimDe(tentativa, acao string, b Bot, agora time.Time) DadosClaim {
	return DadosClaim{Tentativa: tentativa, Acao: acao, Bot: b.ID, Autor: autorDe(b), Agora: agora,
		DuracaoSeg: 300, CapacidadeGlobal: 4}
}

func evidenciaDe(acao, head string, em time.Time) Evidencia {
	return Evidencia{Rank: RankArtefato, Escopo: acao, Head: head, Referencia: "commit-sintetico-" + head,
		Autor: "verificador-sintetico", Em: em}
}

func acaoNossa(id, bot string) Acao {
	return Acao{ID: id, Resumo: "resumo " + id, Ator: AtorNosso, Bot: bot}
}

func TestClaimConcorrente(t *testing.T) {
	l1, caminho := abrirTemp(t)
	l2, err := Abrir(caminho)
	if err != nil {
		t.Fatalf("segunda conexão: %v", err)
	}
	t.Cleanup(func() { l2.Fechar() })
	dev := botPronto(t, l1, botTeste("dev", ""))
	salvarAcao(t, l1, acaoNossa("a", "dev"))

	const porConexao = 4
	largada := make(chan struct{})
	erros := make(chan error, 2*porConexao)
	var wg sync.WaitGroup
	for i, l := range []*Loja{l1, l2} {
		for j := 0; j < porConexao; j++ {
			wg.Add(1)
			go func(l *Loja, nome string) {
				defer wg.Done()
				<-largada
				for volta := 0; ; volta++ {
					e, err := l.Estado(ctxTeste)
					if err == nil {
						d := claimDe("t-"+nome, "a", dev, agoraTeste)
						d.Autor.Sessao = "sessao-" + nome
						_, err = l.Executar(ctxTeste, comando(fmt.Sprintf("claim-%s-%d", nome, volta), "gengar", e.Revisao, CmdTentativaClaim, d))
					}
					if errors.Is(err, ErrRevisao) || errors.Is(err, ErrOcupado) {
						continue
					}
					erros <- err
					return
				}
			}(l, fmt.Sprintf("c%d-%d", i, j))
		}
	}
	close(largada)
	wg.Wait()
	close(erros)

	vencedores := 0
	for err := range erros {
		switch {
		case err == nil:
			vencedores++
		case !errors.Is(err, ErrAdmissao):
			t.Errorf("perdedor saiu com %v, quer ErrAdmissao", err)
		}
	}
	if vencedores != 1 {
		t.Fatalf("vencedores = %d, quer 1", vencedores)
	}
	e := estadoDe(t, l2)
	if len(e.Tentativas) != 1 || e.Acoes["a"].Estado != AcaoReivindicada || e.Fence != 1 {
		t.Fatalf("estado após disputa: tentativas %d, ação %s, fence %d", len(e.Tentativas), e.Acoes["a"].Estado, e.Fence)
	}
	for _, tt := range e.Tentativas {
		if tt.Estado != TentativaAtiva || tt.Fence != 1 || !tt.LeaseAte.Equal(agoraTeste.Add(5*time.Minute)) {
			t.Errorf("tentativa vencedora = %+v", tt)
		}
	}
}

func TestAdmissao(t *testing.T) {
	t.Run("bot, identidade e escopo", func(t *testing.T) {
		l, _ := abrirTemp(t)
		dev := botPronto(t, l, botTeste("dev", ""))
		outro := botPronto(t, l, botTeste("outro", ""))
		parado := botTeste("parado", "")
		parado.Habilitado = false
		parado = botPronto(t, l, parado)
		salvarAcao(t, l, acaoNossa("a", "dev"))
		salvarAcao(t, l, acaoNossa("p", "parado"))
		salvarAcao(t, l, Acao{ID: "h", Resumo: "h", Ator: AtorHumano})
		salvarAcao(t, l, Acao{ID: "dep", Resumo: "dep", Ator: AtorNosso, Bot: "dev", Dependencias: []string{"h"}})

		recusar(t, l, "bot desabilitado", CmdTentativaClaim, claimDe("t1", "p", parado, agoraTeste), ErrAdmissao)
		recusar(t, l, "ação de outro bot", CmdTentativaClaim, claimDe("t1", "a", outro, agoraTeste), ErrAdmissao)
		recusar(t, l, "ação humana", CmdTentativaClaim, claimDe("t1", "h", dev, agoraTeste), ErrAdmissao)
		recusar(t, l, "dependência pendente", CmdTentativaClaim, claimDe("t1", "dep", dev, agoraTeste), ErrAdmissao)

		falso := claimDe("t1", "a", dev, agoraTeste)
		falso.Autor.Identidade = outro.Autoria
		recusar(t, l, "identidade que não é a do bot", CmdTentativaClaim, falso, ErrAdmissao)
		semSessao := claimDe("t1", "a", dev, agoraTeste)
		semSessao.Autor.Sessao = ""
		recusar(t, l, "sem sessão", CmdTentativaClaim, semSessao, ErrInvalido)
		desconhecido := claimDe("t1", "a", dev, agoraTeste)
		desconhecido.Bot = "fantasma"
		recusar(t, l, "bot desconhecido", CmdTentativaClaim, desconhecido, ErrInvalido)

		for nome, seg := range map[string]int{"duração zero": 0, "duração negativa": -1, "duração acima do limite": int(LeaseMaximo/time.Second) + 1} {
			d := claimDe("t1", "a", dev, agoraTeste)
			d.DuracaoSeg = seg
			recusar(t, l, nome, CmdTentativaClaim, d, ErrInvalido)
		}
		semRelogio := claimDe("t1", "a", dev, time.Time{})
		recusar(t, l, "sem relógio", CmdTentativaClaim, semRelogio, ErrInvalido)
		semGlobal := claimDe("t1", "a", dev, agoraTeste)
		semGlobal.CapacidadeGlobal = 0
		recusar(t, l, "sem capacidade global", CmdTentativaClaim, semGlobal, ErrInvalido)

		exigir(t, l, CmdTentativaClaim, claimDe("t1", "a", dev, agoraTeste))
		recusar(t, l, "ação já reivindicada", CmdTentativaClaim, claimDe("t2", "a", dev, agoraTeste), ErrAdmissao)
	})

	t.Run("perfil", func(t *testing.T) {
		l, _ := abrirTemp(t)
		cru := botTeste("dev", "")
		cru.PerfilDeclarado = Perfil{Versao: 1, Modelo: "modelo-sintetico", Instrucoes: "faça x"}
		salvarBot(t, l, cru)
		salvarAcao(t, l, acaoNossa("a", "dev"))
		recusar(t, l, "sem perfil aplicado", CmdTentativaClaim, claimDe("t1", "a", cru, agoraTeste), ErrAdmissao)

		// M6: mesma versão com conteúdo diferente não entra.
		mesmaVersao := cru
		mesmaVersao.Revisao = 1
		mesmaVersao.PerfilDeclarado.Instrucoes = "faça y"
		recusar(t, l, "conteúdo mudou sem subir a versão", CmdBotSalvar, mesmaVersao, ErrInvalido)

		// Observação divergente fica registrada como divergência e não admite.
		diverge := observado(cru)
		diverge.Hash = HashPerfil(Perfil{Versao: 1, Modelo: "modelo-sintetico", Instrucoes: "outra coisa"})
		exigir(t, l, CmdPerfilAplicar, DadosPerfilAplicar{Bot: "dev", Revisao: 1, Observado: diverge})
		b := estadoDe(t, l).Bots["dev"]
		if b.PerfilAplicado == nil || b.PerfilAplicado.Divergencia == "" || b.PerfilAplicado.Hash != diverge.Hash {
			t.Fatalf("divergência não foi preservada: %+v", b.PerfilAplicado)
		}
		recusar(t, l, "perfil divergente", CmdTentativaClaim, claimDe("t1", "a", cru, agoraTeste), ErrAdmissao)

		semFonte := observado(cru)
		semFonte.Fonte = ""
		recusar(t, l, "observação sem fonte", CmdPerfilAplicar, DadosPerfilAplicar{Bot: "dev", Revisao: 2, Observado: semFonte}, ErrInvalido)
		semHash := observado(cru)
		semHash.Hash = "v1"
		recusar(t, l, "observação sem hash", CmdPerfilAplicar, DadosPerfilAplicar{Bot: "dev", Revisao: 2, Observado: semHash}, ErrInvalido)
		recusar(t, l, "revisão do bot errada", CmdPerfilAplicar, DadosPerfilAplicar{Bot: "dev", Revisao: 1, Observado: observado(cru)}, ErrRevisao)

		exigir(t, l, CmdPerfilAplicar, DadosPerfilAplicar{Bot: "dev", Revisao: 2, Observado: observado(cru)})
		b = estadoDe(t, l).Bots["dev"]
		if b.PerfilAplicado.Divergencia != "" || b.PerfilAplicado.Hash != HashPerfil(cru.PerfilDeclarado) {
			t.Fatalf("perfil conforme não registrado: %+v", b.PerfilAplicado)
		}

		// Redeclarar numa versão nova invalida a prova antiga até nova conferência.
		v2 := cru
		v2.Revisao = b.Revisao
		v2.PerfilDeclarado = Perfil{Versao: 2, Modelo: "modelo-sintetico", Instrucoes: "faça y"}
		salvarBot(t, l, v2)
		recusar(t, l, "prova de versão antiga", CmdTentativaClaim, claimDe("t1", "a", cru, agoraTeste), ErrAdmissao)
		rev := estadoDe(t, l).Bots["dev"].Revisao
		exigir(t, l, CmdPerfilAplicar, DadosPerfilAplicar{Bot: "dev", Revisao: rev, Observado: observado(v2)})
		recusar(t, l, "versão observada regrediu", CmdPerfilAplicar,
			DadosPerfilAplicar{Bot: "dev", Revisao: rev + 1, Observado: observado(cru)}, ErrInvalido)
		exigir(t, l, CmdTentativaClaim, claimDe("t1", "a", cru, agoraTeste))
	})

	t.Run("capacidade", func(t *testing.T) {
		l, _ := abrirTemp(t)
		dev := botPronto(t, l, botTeste("dev", ""))
		outro := botPronto(t, l, botTeste("outro", ""))
		salvarAcao(t, l, acaoNossa("a", "dev"))
		salvarAcao(t, l, acaoNossa("b", "dev"))
		salvarAcao(t, l, acaoNossa("c", "outro"))
		exigir(t, l, CmdTentativaClaim, claimDe("t1", "a", dev, agoraTeste))
		recusar(t, l, "capacidade do bot", CmdTentativaClaim, claimDe("t2", "b", dev, agoraTeste), ErrAdmissao)
		global := claimDe("t3", "c", outro, agoraTeste)
		global.CapacidadeGlobal = 1
		recusar(t, l, "capacidade global", CmdTentativaClaim, global, ErrAdmissao)
		exigir(t, l, CmdTentativaClaim, claimDe("t3", "c", outro, agoraTeste))
	})

	t.Run("revisão independente", func(t *testing.T) {
		l, _ := abrirTemp(t)
		dev := botPronto(t, l, botTeste("dev", ""))
		revisor := botPronto(t, l, botTeste("revisor", ""))
		clone := botTeste("clone", "")
		clone.Autoria = dev.Autoria // outro bot, mesma autoria real
		clone = botPronto(t, l, clone)
		salvarAcao(t, l, acaoNossa("entrega", "dev"))
		alvo := &AlvoRevisao{Entrega: "entrega", Head: "abc123"}
		revisao := func(id, bot, head string) Acao {
			a := acaoNossa(id, bot)
			a.Revisa = &AlvoRevisao{Entrega: alvo.Entrega, Head: head}
			return a
		}
		salvarAcao(t, l, revisao("rev-cedo", "revisor", "abc123"))
		recusar(t, l, "entrega ainda sem autoria registrada", CmdTentativaClaim, claimDe("r0", "rev-cedo", revisor, agoraTeste), ErrAdmissao)

		r := exigir(t, l, CmdTentativaClaim, claimDe("t1", "entrega", dev, agoraTeste))
		_ = r
		exigir(t, l, CmdTentativaConcluir, DadosConcluir{Tentativa: "t1", Fence: 1, Autor: autorDe(dev), Agora: agoraTeste,
			Evidencia: evidenciaDe("entrega", "abc123", agoraTeste)})
		ent, ok := estadoDe(t, l).Entregas["entrega"]
		if !ok || ent.Autor.Identidade != dev.Autoria || ent.Head != "abc123" || ent.Tentativa != "t1" {
			t.Fatalf("entrega registrada = %+v (%v)", ent, ok)
		}

		salvarAcao(t, l, revisao("rev-clone", "clone", "abc123"))
		salvarAcao(t, l, revisao("rev-dev", "dev", "abc123"))
		salvarAcao(t, l, revisao("rev-velha", "revisor", "head-antigo"))
		salvarAcao(t, l, revisao("rev-ok", "revisor", "abc123"))
		outraSessao := claimDe("r1", "rev-dev", dev, agoraTeste)
		outraSessao.Autor.Sessao = "sessao-nova"
		recusar(t, l, "autor da entrega em outra sessão", CmdTentativaClaim, outraSessao, ErrAdmissao)
		recusar(t, l, "outro bot com a autoria da entrega", CmdTentativaClaim, claimDe("r1", "rev-clone", clone, agoraTeste), ErrAdmissao)
		recusar(t, l, "HEAD alvo difere da entrega", CmdTentativaClaim, claimDe("r1", "rev-velha", revisor, agoraTeste), ErrAdmissao)
		exigir(t, l, CmdTentativaClaim, claimDe("r1", "rev-ok", revisor, agoraTeste))
		f := estadoDe(t, l).Tentativas["r1"].Fence
		recusar(t, l, "evidência de outro HEAD", CmdTentativaConcluir, DadosConcluir{Tentativa: "r1", Fence: f, Autor: autorDe(revisor),
			Agora: agoraTeste, Evidencia: evidenciaDe("rev-ok", "outro-head", agoraTeste)}, ErrInvalido)
		exigir(t, l, CmdTentativaConcluir, DadosConcluir{Tentativa: "r1", Fence: f, Autor: autorDe(revisor),
			Agora: agoraTeste, Evidencia: evidenciaDe("rev-ok", "abc123", agoraTeste)})

		recusar(t, l, "revisão de si mesma", CmdAcaoSalvar, Acao{ID: "auto", Resumo: "auto", Ator: AtorNosso, Bot: "revisor",
			Revisa: &AlvoRevisao{Entrega: "auto", Head: "x"}}, ErrInvalido)
		recusar(t, l, "revisão sem HEAD", CmdAcaoSalvar, Acao{ID: "semhead", Resumo: "s", Ator: AtorNosso, Bot: "revisor",
			Revisa: &AlvoRevisao{Entrega: "entrega"}}, ErrInvalido)
	})
}

func TestLeaseFence(t *testing.T) {
	l, _ := abrirTemp(t)
	dev := botPronto(t, l, botTeste("dev", ""))
	salvarAcao(t, l, acaoNossa("a", "dev"))
	autor := autorDe(dev)
	exigir(t, l, CmdTentativaClaim, claimDe("t1", "a", dev, agoraTeste))
	lease := agoraTeste.Add(5 * time.Minute)

	recusar(t, l, "renovar com fence errado", CmdTentativaRenovar,
		DadosRenovar{Tentativa: "t1", Fence: 7, Autor: autor, Agora: agoraTeste.Add(time.Minute), DuracaoSeg: 300}, ErrFence)
	recusar(t, l, "renovar com outra autoria", CmdTentativaRenovar,
		DadosRenovar{Tentativa: "t1", Fence: 1, Autor: Autoria{Identidade: "intruso", Sessao: "s"}, Agora: agoraTeste.Add(time.Minute), DuracaoSeg: 300}, ErrFence)
	recusar(t, l, "renovar com duração zero", CmdTentativaRenovar,
		DadosRenovar{Tentativa: "t1", Fence: 1, Autor: autor, Agora: agoraTeste.Add(time.Minute)}, ErrInvalido)
	exigir(t, l, CmdTentativaRenovar, DadosRenovar{Tentativa: "t1", Fence: 1, Autor: autor, Agora: agoraTeste.Add(2 * time.Minute), DuracaoSeg: 300})
	lease = agoraTeste.Add(7 * time.Minute)
	if tt := estadoDe(t, l).Tentativas["t1"]; !tt.LeaseAte.Equal(lease) || tt.Fence != 1 {
		t.Fatalf("renovação = %+v, quer lease %v", tt, lease)
	}
	recusar(t, l, "relógio regredido", CmdTentativaRenovar,
		DadosRenovar{Tentativa: "t1", Fence: 1, Autor: autor, Agora: agoraTeste, DuracaoSeg: 300}, ErrInvalido)
	recusar(t, l, "expirar com lease válido", CmdTentativaExpirar, DadosExpirar{Tentativa: "t1", Agora: lease}, ErrInvalido)

	vencido := lease.Add(time.Second)
	recusar(t, l, "renovar com lease vencido", CmdTentativaRenovar,
		DadosRenovar{Tentativa: "t1", Fence: 1, Autor: autor, Agora: vencido, DuracaoSeg: 300}, ErrFence)
	recusar(t, l, "concluir com lease vencido", CmdTentativaConcluir,
		DadosConcluir{Tentativa: "t1", Fence: 1, Autor: autor, Agora: vencido, Evidencia: evidenciaDe("a", "h1", vencido)}, ErrFence)

	// Sem efeito pendente, expirar devolve a ação à fila.
	exigir(t, l, CmdTentativaExpirar, DadosExpirar{Tentativa: "t1", Agora: vencido})
	e := estadoDe(t, l)
	if e.Tentativas["t1"].Estado != TentativaAbandonada || e.Acoes["a"].Estado != AcaoAberta {
		t.Fatalf("após expirar: tentativa %s, ação %s", e.Tentativas["t1"].Estado, e.Acoes["a"].Estado)
	}
	if esc, _ := Proxima(e, "dev", "", vencido); esc.Acao == nil || esc.Acao.ID != "a" {
		t.Errorf("ação não voltou à fila: %+v", esc)
	}
	recusar(t, l, "expirar duas vezes", CmdTentativaExpirar, DadosExpirar{Tentativa: "t1", Agora: vencido}, ErrInvalido)

	// Nova tentativa ganha fence maior; resultado da antiga é rejeitado.
	recusar(t, l, "ID de tentativa repetido", CmdTentativaClaim, claimDe("t1", "a", dev, vencido), ErrInvalido)
	exigir(t, l, CmdTentativaClaim, claimDe("t2", "a", dev, vencido))
	if f := estadoDe(t, l).Tentativas["t2"].Fence; f != 2 {
		t.Fatalf("fence novo = %d, quer 2", f)
	}
	recusar(t, l, "resultado da tentativa antiga", CmdTentativaConcluir,
		DadosConcluir{Tentativa: "t1", Fence: 1, Autor: autor, Agora: vencido, Evidencia: evidenciaDe("a", "h1", vencido)}, ErrFence)
	recusar(t, l, "fence antigo na tentativa nova", CmdTentativaConcluir,
		DadosConcluir{Tentativa: "t2", Fence: 1, Autor: autor, Agora: vencido, Evidencia: evidenciaDe("a", "h1", vencido)}, ErrFence)

	// Conclusão exige evidência válida, não relato.
	ruins := map[string]func(*Evidencia){
		"relato do agente":      func(ev *Evidencia) { ev.Rank = RankRelato },
		"rank desconhecido":     func(ev *Evidencia) { ev.Rank = 0 },
		"escopo de outra ação":  func(ev *Evidencia) { ev.Escopo = "outra" },
		"sem HEAD":              func(ev *Evidencia) { ev.Head = "" },
		"sem referência":        func(ev *Evidencia) { ev.Referencia = "" },
		"sem autor":             func(ev *Evidencia) { ev.Autor = "" },
		"sem data":              func(ev *Evidencia) { ev.Em = time.Time{} },
		"data no futuro":        func(ev *Evidencia) { ev.Em = vencido.Add(time.Hour) },
		"validade já encerrada": func(ev *Evidencia) { v := vencido.Add(-time.Second); ev.ValidaAte = &v },
	}
	for nome, estraga := range ruins {
		ev := evidenciaDe("a", "h1", vencido)
		estraga(&ev)
		recusar(t, l, nome, CmdTentativaConcluir, DadosConcluir{Tentativa: "t2", Fence: 2, Autor: autor, Agora: vencido, Evidencia: ev}, ErrInvalido)
	}
	exigir(t, l, CmdTentativaConcluir, DadosConcluir{Tentativa: "t2", Fence: 2, Autor: autor, Agora: vencido, Evidencia: evidenciaDe("a", "h1", vencido)})
	e = estadoDe(t, l)
	if e.Tentativas["t2"].Estado != TentativaEncerrada || e.Acoes["a"].Estado != AcaoConcluida || e.Entregas["a"].Head != "h1" {
		t.Fatalf("após concluir: %+v / %+v / %+v", e.Tentativas["t2"], e.Acoes["a"], e.Entregas["a"])
	}
	recusar(t, l, "concluir duas vezes", CmdTentativaConcluir,
		DadosConcluir{Tentativa: "t2", Fence: 2, Autor: autor, Agora: vencido, Evidencia: evidenciaDe("a", "h1", vencido)}, ErrFence)
}

// adapterFalso é um adapter sintético: conta chamadas e devolve o roteiro.
type adapterFalso struct {
	caps       Capacidades
	perfil     func(Bot) (ObservacaoPerfil, error)
	iniciar    func(PedidoExecucao) (ResultadoExecucao, error)
	consultar  func(string) (ResultadoExecucao, error)
	iniciados  []PedidoExecucao
	consultas  []string
	aoIniciar  func(PedidoExecucao)
	capsErro   error
	capsVistas int
}

func (a *adapterFalso) Capacidades(context.Context) (Capacidades, error) {
	a.capsVistas++
	return a.caps, a.capsErro
}

func (a *adapterFalso) PerfilAplicado(_ context.Context, b Bot) (ObservacaoPerfil, error) {
	if a.perfil != nil {
		return a.perfil(b)
	}
	return observado(b), nil
}

func (a *adapterFalso) Iniciar(_ context.Context, p PedidoExecucao) (ResultadoExecucao, error) {
	a.iniciados = append(a.iniciados, p)
	if a.aoIniciar != nil {
		a.aoIniciar(p)
	}
	return a.iniciar(p)
}

func (a *adapterFalso) Consultar(_ context.Context, chave string) (ResultadoExecucao, error) {
	a.consultas = append(a.consultas, chave)
	if a.consultar == nil {
		return ResultadoExecucao{Estado: EfeitoIncerto, Detalhe: "sem prova"}, nil
	}
	return a.consultar(chave)
}

func capsProntas() Capacidades {
	return Capacidades{Adapter: "falso", Versao: "1.0-sintetica", Observadas: true, Habilitado: true, Consulta: true}
}

func pedidoDe(base, tentativa, efeito string, fence int64, b Bot, agora time.Time) PedidoDespacho {
	return PedidoDespacho{Comando: base, Autor: "gengar", Tentativa: tentativa, Fence: fence, Sessao: autorDe(b),
		Efeito: efeito, Agora: agora, Habilitar: true, Confirmar: true}
}

func TestEfeitoIncertoNaoRepete(t *testing.T) {
	l, caminho := abrirTemp(t)
	dev := botPronto(t, l, botTeste("dev", ""))
	salvarAcao(t, l, acaoNossa("a", "dev"))
	exigir(t, l, CmdTentativaClaim, claimDe("t1", "a", dev, agoraTeste))
	ad := &adapterFalso{caps: capsProntas()}
	ad.iniciar = func(PedidoExecucao) (ResultadoExecucao, error) {
		return ResultadoExecucao{}, errors.New("conexão caiu no meio")
	}
	// A intenção já está persistida quando o adapter é chamado.
	ad.aoIniciar = func(p PedidoExecucao) {
		e, err := Ler(ctxTeste, caminho)
		if err != nil || e.Efeitos[p.Chave].Estado != EfeitoPreparado {
			t.Errorf("efeito não estava preparado antes de iniciar: %+v (%v)", e.Efeitos[p.Chave], err)
		}
	}
	bloqueado := func(nome string, p PedidoDespacho) {
		t.Helper()
		antes := estadoDe(t, l).Revisao
		_, err := Despachar(ctxTeste, l, ad, p)
		if !errors.Is(err, ErrBloqueado) {
			t.Errorf("%s: erro = %v, quer ErrBloqueado", nome, err)
		}
		if len(ad.iniciados) != 0 || estadoDe(t, l).Revisao != antes {
			t.Fatalf("%s: bloqueio teve efeito (iniciados %d)", nome, len(ad.iniciados))
		}
	}

	semHabilitar := pedidoDe("d0", "t1", "efeito-1", 1, dev, agoraTeste)
	semHabilitar.Habilitar = false
	bloqueado("sem habilitar", semHabilitar)
	semConfirmar := pedidoDe("d0", "t1", "efeito-1", 1, dev, agoraTeste)
	semConfirmar.Confirmar = false
	bloqueado("sem confirmar", semConfirmar)
	if ad.capsVistas != 0 {
		t.Errorf("adapter consultado sem habilitação e confirmação: %d", ad.capsVistas)
	}
	for nome, muda := range map[string]func(*Capacidades){
		"capacidades não observadas": func(c *Capacidades) { c.Observadas = false },
		"versão não observada":       func(c *Capacidades) { c.Versao = "" },
		"adapter desabilitado":       func(c *Capacidades) { c.Habilitado = false },
		"adapter sem consulta":       func(c *Capacidades) { c.Consulta = false },
	} {
		ad.caps = capsProntas()
		muda(&ad.caps)
		bloqueado(nome, pedidoDe("d0", "t1", "efeito-1", 1, dev, agoraTeste))
	}
	ad.caps = capsProntas()
	ad.perfil = func(Bot) (ObservacaoPerfil, error) { return ObservacaoPerfil{}, ErrSemProva }
	bloqueado("perfil sem prova do runtime", pedidoDe("d0", "t1", "efeito-1", 1, dev, agoraTeste))
	ad.perfil = func(b Bot) (ObservacaoPerfil, error) {
		o := observado(b)
		o.Hash = HashPerfil(Perfil{Versao: 1, Instrucoes: "trocadas por fora"})
		return o, nil
	}
	bloqueado("perfil mudou no runtime", pedidoDe("d0", "t1", "efeito-1", 1, dev, agoraTeste))
	ad.perfil = nil
	bloqueado("fence errado", pedidoDe("d0", "t1", "efeito-1", 9, dev, agoraTeste))
	bloqueado("chave insegura", pedidoDe("d0", "t1", "efeito 1; rm", 1, dev, agoraTeste))

	// Falha ambígua: fica incerto e não repete.
	res, err := Despachar(ctxTeste, l, ad, pedidoDe("d1", "t1", "efeito-1", 1, dev, agoraTeste))
	if err != nil || res.Estado != EfeitoIncerto || !res.Iniciou {
		t.Fatalf("despacho ambíguo = %+v, %v", res, err)
	}
	if ef := estadoDe(t, l).Efeitos["efeito-1"]; ef.Estado != EfeitoIncerto || ef.Tentativa != "t1" || ef.Fence != 1 {
		t.Fatalf("efeito = %+v", ef)
	}
	for i, p := range []PedidoDespacho{
		pedidoDe("d2", "t1", "efeito-1", 1, dev, agoraTeste),
		pedidoDe("d3", "t1", "efeito-2", 1, dev, agoraTeste),
		pedidoDe("d1", "t1", "efeito-1", 1, dev, agoraTeste),
	} {
		res, err = Despachar(ctxTeste, l, ad, p)
		if err != nil || res.Estado != EfeitoIncerto || res.Iniciou || res.Efeito != "efeito-1" {
			t.Errorf("repetição %d = %+v, %v", i, res, err)
		}
	}
	if len(ad.iniciados) != 1 || len(ad.consultas) != 3 {
		t.Fatalf("iniciados = %d (quer 1), consultas = %v (quer 3 por chave)", len(ad.iniciados), ad.consultas)
	}
	if ad.consultas[0] != "efeito-1" || ad.iniciados[0].Chave != "efeito-1" || ad.iniciados[0].Fence != 1 {
		t.Errorf("correlação: consultas %v, iniciado %+v", ad.consultas, ad.iniciados[0])
	}
	recusar(t, l, "preparar outro efeito com um pendente", CmdEfeitoPreparar, DadosEfeitoPreparar{Efeito: "efeito-2", Tentativa: "t1",
		Fence: 1, Autor: autorDe(dev), Agora: agoraTeste, Adapter: "falso", Tipo: TipoEfeitoInicio}, ErrInvalido)
	recusar(t, l, "concluir com efeito pendente", CmdTentativaConcluir, DadosConcluir{Tentativa: "t1", Fence: 1, Autor: autorDe(dev),
		Agora: agoraTeste, Evidencia: evidenciaDe("a", "h1", agoraTeste)}, ErrInvalido)

	// Lease vence com efeito pendente: espera reconciliação, fora da fila.
	vencido := agoraTeste.Add(6 * time.Minute)
	exigir(t, l, CmdTentativaExpirar, DadosExpirar{Tentativa: "t1", Agora: vencido})
	e := estadoDe(t, l)
	if e.Tentativas["t1"].Estado != TentativaReconciliar || e.Acoes["a"].Estado != AcaoReconciliar {
		t.Fatalf("após expirar com pendência: %s / %s", e.Tentativas["t1"].Estado, e.Acoes["a"].Estado)
	}
	if esc, _ := Proxima(e, "dev", "", vencido); esc.Acao != nil {
		t.Errorf("ação em reconciliação foi oferecida: %+v", esc.Acao)
	}
	recusar(t, l, "claim durante reconciliação", CmdTentativaClaim, claimDe("t2", "a", dev, vencido), ErrAdmissao)
	recusar(t, l, "resultado antigo depois do lease", CmdEfeitoConfirmar, DadosEfeitoConfirmar{Efeito: "efeito-1", Fence: 1,
		Autor: autorDe(dev), Agora: vencido, Resultado: EfeitoConfirmado,
		Prova: &ProvaEfeito{Referencia: "r", Fonte: "f", Em: vencido}}, ErrFence)
	res, err = Despachar(ctxTeste, l, ad, pedidoDe("d4", "t1", "efeito-1", 1, dev, vencido))
	if err != nil || res.Estado != EfeitoIncerto || res.Iniciou || len(ad.iniciados) != 1 {
		t.Fatalf("despacho em reconciliação = %+v, %v (iniciados %d)", res, err, len(ad.iniciados))
	}
	recusar(t, l, "reconciliar sem prova", CmdEfeitoReconciliar, DadosEfeitoReconciliar{Efeito: "efeito-1", Agora: vencido,
		Resultado: EfeitoFalhou}, ErrInvalido)
	recusar(t, l, "reconciliar com resultado desconhecido", CmdEfeitoReconciliar, DadosEfeitoReconciliar{Efeito: "efeito-1", Agora: vencido,
		Resultado: "talvez", Prova: &ProvaEfeito{Referencia: "r", Fonte: "f", Em: vencido}}, ErrInvalido)

	// Reconciliação com prova libera a ação; só então há nova tentativa e novo início.
	ad.consultar = func(string) (ResultadoExecucao, error) {
		return ResultadoExecucao{Estado: EfeitoFalhou, Prova: &ProvaEfeito{Referencia: "listagem-sintetica", Fonte: "falso", Em: vencido}}, nil
	}
	rec, err := Reconciliar(ctxTeste, l, ad, PedidoReconciliacao{Comando: "rec1", Autor: "gengar", Efeito: "efeito-1", Agora: vencido})
	if err != nil || rec.Estado != EfeitoFalhou {
		t.Fatalf("reconciliar = %+v, %v", rec, err)
	}
	e = estadoDe(t, l)
	if e.Efeitos["efeito-1"].Estado != EfeitoFalhou || e.Tentativas["t1"].Estado != TentativaAbandonada || e.Acoes["a"].Estado != AcaoAberta {
		t.Fatalf("após reconciliar: %s / %s / %s", e.Efeitos["efeito-1"].Estado, e.Tentativas["t1"].Estado, e.Acoes["a"].Estado)
	}
	recusar(t, l, "reconciliar efeito já resolvido", CmdEfeitoReconciliar, DadosEfeitoReconciliar{Efeito: "efeito-1", Agora: vencido,
		Resultado: EfeitoConfirmado, Prova: &ProvaEfeito{Referencia: "r", Fonte: "f", Em: vencido}}, ErrInvalido)

	exigir(t, l, CmdTentativaClaim, claimDe("t2", "a", dev, vencido))
	f2 := estadoDe(t, l).Tentativas["t2"].Fence
	ad.aoIniciar = nil
	ad.iniciar = func(p PedidoExecucao) (ResultadoExecucao, error) {
		return ResultadoExecucao{Estado: EfeitoConfirmado, Prova: &ProvaEfeito{Referencia: "sessao-" + p.Chave, Fonte: "falso", Em: vencido}}, nil
	}
	res, err = Despachar(ctxTeste, l, ad, pedidoDe("d5", "t2", "efeito-3", f2, dev, vencido))
	if err != nil || res.Estado != EfeitoConfirmado || !res.Iniciou || len(ad.iniciados) != 2 {
		t.Fatalf("despacho confirmado = %+v, %v (iniciados %d)", res, err, len(ad.iniciados))
	}
	// Já iniciado e confirmado: novo pedido não inicia de novo.
	res, err = Despachar(ctxTeste, l, ad, pedidoDe("d6", "t2", "efeito-4", f2, dev, vencido))
	if !errors.Is(err, ErrBloqueado) || len(ad.iniciados) != 2 {
		t.Fatalf("segundo início na mesma tentativa = %+v, %v (iniciados %d)", res, err, len(ad.iniciados))
	}

	// Recusa definitiva do adapter vira falha provada e permite novo pedido explícito.
	l2, _ := abrirTemp(t)
	dev2 := botPronto(t, l2, botTeste("dev", ""))
	salvarAcao(t, l2, acaoNossa("a", "dev"))
	exigir(t, l2, CmdTentativaClaim, claimDe("t1", "a", dev2, agoraTeste))
	ad2 := &adapterFalso{caps: capsProntas()}
	ad2.iniciar = func(PedidoExecucao) (ResultadoExecucao, error) {
		return ResultadoExecucao{}, fmt.Errorf("%w: sem vaga", ErrRecusado)
	}
	res, err = Despachar(ctxTeste, l2, ad2, pedidoDe("x1", "t1", "efeito-1", 1, dev2, agoraTeste))
	if err != nil || res.Estado != EfeitoFalhou {
		t.Fatalf("recusa definitiva = %+v, %v", res, err)
	}
	ad2.iniciar = func(PedidoExecucao) (ResultadoExecucao, error) {
		return ResultadoExecucao{Estado: EfeitoConfirmado}, nil // confirmado sem prova não confirma
	}
	res, err = Despachar(ctxTeste, l2, ad2, pedidoDe("x2", "t1", "efeito-2", 1, dev2, agoraTeste))
	if err != nil || res.Estado != EfeitoIncerto || len(ad2.iniciados) != 2 {
		t.Fatalf("confirmado sem prova = %+v, %v", res, err)
	}
}

// TestLeaseSchemaAnterior: arquivo do schema anterior é recusado com erro claro
// ao ler e ao abrir, sem migração implícita e sem ser alterado.
func TestLeaseSchemaAnterior(t *testing.T) {
	l, caminho := abrirTemp(t)
	salvarBot(t, l, botTeste("dev", ""))
	l.Fechar()

	db := bruto(t, caminho)
	if _, err := db.Exec(`PRAGMA user_version = 1`); err != nil {
		t.Fatal(err)
	}
	foto := func() (int, string) {
		var v int
		var estado string
		if err := db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(`SELECT estado FROM snapshot WHERE id = 1`).Scan(&estado); err != nil {
			t.Fatal(err)
		}
		return v, estado
	}
	_, antes := foto()

	_, err := Ler(ctxTeste, caminho)
	exigirErro(t, err, ErrSchema)
	l2, err := Abrir(caminho)
	exigirErro(t, err, ErrSchema)
	if l2 != nil {
		l2.Fechar()
	}
	if err == nil || !contem(err.Error(), "não migra") {
		t.Errorf("erro não explica a ausência de migração: %v", err)
	}
	if v, depois := foto(); v != 1 || depois != antes {
		t.Errorf("recusa alterou o arquivo: versão %d, snapshot mudou = %v", v, depois != antes)
	}
}
