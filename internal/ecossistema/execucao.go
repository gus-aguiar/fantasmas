package ecossistema

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"time"
)

// voltasDeRevisao é quantas vezes o despacho regrava o resultado de um efeito
// quando outro comando muda a revisão global no meio.
const voltasDeRevisao = 5

// chaveSegura é o formato das chaves de correlação: vão para rótulo de aba e
// variável de ambiente, então não levam espaço nem metacaractere.
var chaveSegura = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// hashValido é o formato do hash de perfil.
var hashValido = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// PedidoDespacho pede o início explícito de uma tentativa já reivindicada.
// Habilitar e Confirmar são as duas etapas: sem as duas, nada é chamado.
type PedidoDespacho struct {
	Comando   string    `json:"comando"`
	Autor     string    `json:"autor"`
	Tentativa string    `json:"tentativa"`
	Fence     int64     `json:"fence"`
	Sessao    Autoria   `json:"sessao"`
	Efeito    string    `json:"efeito"`
	Agora     time.Time `json:"agora"`
	Habilitar bool      `json:"habilitar"`
	Confirmar bool      `json:"confirmar"`
}

// ResultadoDespacho diz o que ficou gravado do efeito e se o adapter foi
// chamado para iniciar nesta chamada.
type ResultadoDespacho struct {
	Efeito  string `json:"efeito"`
	Estado  string `json:"estado"`
	Detalhe string `json:"detalhe,omitempty"`
	Iniciou bool   `json:"iniciou"`
}

// PedidoReconciliacao pede a consulta de um efeito pendente pela chave.
type PedidoReconciliacao struct {
	Comando string    `json:"comando"`
	Autor   string    `json:"autor"`
	Efeito  string    `json:"efeito"`
	Agora   time.Time `json:"agora"`
}

// PedidoPerfil pede a conferência do perfil de um bot no runtime.
type PedidoPerfil struct {
	Comando string `json:"comando"`
	Autor   string `json:"autor"`
	Bot     string `json:"bot"`
}

// HashPerfil resume o conteúdo inteiro de um perfil. A ordem das ferramentas
// não muda o hash; qualquer outro campo muda.
func HashPerfil(p Perfil) string {
	ferramentas := append([]string{}, p.Ferramentas...)
	sort.Strings(ferramentas)
	bruto, _ := json.Marshal(struct {
		Versao      int64    `json:"versao"`
		Modelo      string   `json:"modelo"`
		Instrucoes  string   `json:"instrucoes"`
		Ferramentas []string `json:"ferramentas"`
	}{p.Versao, p.Modelo, p.Instrucoes, ferramentas})
	soma := sha256.Sum256(bruto)
	return "sha256:" + hex.EncodeToString(soma[:])
}

// perfilConforme diz se a prova guardada é do perfil declarado de agora.
func perfilConforme(b Bot) bool {
	p := b.PerfilAplicado
	return p != nil && p.Divergencia == "" && p.Versao == b.PerfilDeclarado.Versao &&
		p.Hash == HashPerfil(b.PerfilDeclarado)
}

// pendente diz se o efeito ainda segura a tentativa e a ação.
func (ef Efeito) pendente() bool {
	return ef.Estado == EfeitoPreparado || ef.Estado == EfeitoIncerto
}

// efeitoPendenteDe devolve o efeito pendente da tentativa, se houver. Só pode
// haver um: preparar recusa o segundo.
func efeitoPendenteDe(e Estado, tentativa string) (Efeito, bool) {
	for _, ef := range e.Efeitos {
		if ef.Tentativa == tentativa && ef.pendente() {
			return ef, true
		}
	}
	return Efeito{}, false
}

// jaIniciada diz se a tentativa tem um início confirmado.
func jaIniciada(e Estado, tentativa string) bool {
	for _, ef := range e.Efeitos {
		if ef.Tentativa == tentativa && ef.Tipo == TipoEfeitoInicio && ef.Estado == EfeitoConfirmado {
			return true
		}
	}
	return false
}

// viva diz se a tentativa segura a ação e conta na capacidade. Em
// reconciliação ainda pode haver algo rodando lá fora.
func (t Tentativa) viva() bool {
	return t.Estado == TentativaAtiva || t.Estado == TentativaReconciliar
}

// marcarRelogio recusa instante ausente ou anterior ao maior já visto e guarda
// o novo. Lease vencido não revive com relógio atrasado.
func marcarRelogio(e *Estado, agora time.Time) error {
	if agora.IsZero() {
		return invalido("comando sem relógio (agora)")
	}
	if agora.Before(e.Relogio) {
		return invalido("relógio regrediu: %s é anterior a %s", agora.Format(time.RFC3339), e.Relogio.Format(time.RFC3339))
	}
	e.Relogio = agora
	return nil
}

// duracaoLease confere a duração pedida: positiva e até LeaseMaximo.
func duracaoLease(seg int) (time.Duration, error) {
	d := time.Duration(seg) * time.Second
	if seg < 1 || d > LeaseMaximo {
		return 0, invalido("duração do lease de %d s não serve: precisa ser de 1 s a %d s", seg, int(LeaseMaximo/time.Second))
	}
	return d, nil
}

// conferirFence diz se quem fala ainda é dono vivo da tentativa: estado ativo,
// fence igual, mesma autoria e sessão, lease não vencido.
func conferirFence(t Tentativa, fence int64, autor Autoria, agora time.Time) error {
	switch {
	case t.Estado != TentativaAtiva:
		return fmt.Errorf("%w: tentativa %s está %s", ErrFence, t.ID, t.Estado)
	case t.Fence != fence:
		return fmt.Errorf("%w: tentativa %s tem fence %d, veio %d", ErrFence, t.ID, t.Fence, fence)
	case t.Autor != autor:
		return fmt.Errorf("%w: tentativa %s é de outra autoria ou sessão", ErrFence, t.ID)
	case agora.After(t.LeaseAte):
		return fmt.Errorf("%w: lease da tentativa %s venceu em %s", ErrFence, t.ID, t.LeaseAte.Format(time.RFC3339))
	}
	return nil
}

// provaValida exige referência, fonte e data.
func provaValida(p *ProvaEfeito) bool {
	return p != nil && p.Referencia != "" && p.Fonte != "" && !p.Em.IsZero()
}

// perfilAplicar grava o que foi observado do perfil no runtime. A observação
// fica guardada mesmo quando difere do declarado, com a divergência escrita;
// só a conforme admite claim. O comando registra uma observação informada por
// quem comanda: quem consulta o runtime de fato é AplicarPerfil, e Despachar
// confere de novo no adapter antes de qualquer efeito.
func perfilAplicar(e *Estado, c Comando) (any, error) {
	var d DadosPerfilAplicar
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	b, ok := e.Bots[d.Bot]
	if !ok {
		return nil, invalido("bot %q desconhecido", d.Bot)
	}
	if d.Revisao != b.Revisao {
		return nil, fmt.Errorf("%w: bot %s está na revisão %d, esperada %d", ErrRevisao, b.ID, b.Revisao, d.Revisao)
	}
	o := d.Observado
	switch {
	case o.Versao < 1:
		return nil, invalido("bot %s: observação de perfil sem versão", b.ID)
	case !hashValido.MatchString(o.Hash):
		return nil, invalido("bot %s: observação de perfil sem hash sha256 do conteúdo", b.ID)
	case o.Fonte == "":
		return nil, invalido("bot %s: observação de perfil sem fonte", b.ID)
	case o.ConferidoEm.IsZero():
		return nil, invalido("bot %s: observação de perfil sem data", b.ID)
	}
	if ant := b.PerfilAplicado; ant != nil {
		switch {
		case o.Versao < ant.Versao:
			return nil, invalido("bot %s: versão observada regrediu de %d para %d", b.ID, ant.Versao, o.Versao)
		case o.ConferidoEm.Before(ant.ConferidoEm):
			return nil, invalido("bot %s: observação mais antiga que a já registrada", b.ID)
		}
	}
	prova := &ProvaPerfil{Versao: o.Versao, Hash: o.Hash, Fonte: o.Fonte, ConferidoEm: o.ConferidoEm,
		Resumo: "conforme ao declarado"}
	if esperado := HashPerfil(b.PerfilDeclarado); o.Versao != b.PerfilDeclarado.Versao || o.Hash != esperado {
		prova.Resumo = "divergente do declarado"
		prova.Divergencia = fmt.Sprintf("runtime tem versão %d (%s); declarado é versão %d (%s)",
			o.Versao, o.Hash, b.PerfilDeclarado.Versao, esperado)
	}
	b.PerfilAplicado = prova
	b.Revisao++
	e.Bots[b.ID] = b
	return ResultadoPerfil{Bot: b.ID, Conforme: prova.Divergencia == "", Divergencia: prova.Divergencia, Revisao: b.Revisao}, nil
}

// tentativaClaim reivindica uma ação aberta para um bot. Forma errada é
// ErrInvalido; admissão negada é ErrAdmissao.
func tentativaClaim(e *Estado, c Comando) (any, error) {
	var d DadosClaim
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	switch {
	case d.Tentativa == "" || d.Acao == "" || d.Bot == "":
		return nil, invalido("claim exige tentativa, ação e bot")
	case d.Autor.Identidade == "" || d.Autor.Sessao == "":
		return nil, invalido("claim exige a autoria real: identidade e sessão")
	case d.CapacidadeGlobal < 1:
		return nil, invalido("claim exige capacidade global explícita de pelo menos 1")
	}
	duracao, err := duracaoLease(d.DuracaoSeg)
	if err != nil {
		return nil, err
	}
	if err := marcarRelogio(e, d.Agora); err != nil {
		return nil, err
	}
	if _, repetida := e.Tentativas[d.Tentativa]; repetida {
		return nil, invalido("tentativa %s já existe", d.Tentativa)
	}
	b, ok := e.Bots[d.Bot]
	if !ok {
		return nil, invalido("bot %q desconhecido", d.Bot)
	}
	a, ok := e.Acoes[d.Acao]
	if !ok {
		return nil, invalido("ação %q desconhecida", d.Acao)
	}

	recusa := func(formato string, args ...any) (any, error) {
		return nil, fmt.Errorf("%w: %s", ErrAdmissao, fmt.Sprintf(formato, args...))
	}
	switch {
	case !b.Habilitado:
		return recusa("bot %s está desabilitado", b.ID)
	case d.Autor.Identidade != b.Autoria:
		return recusa("a identidade informada não é a do bot %s", b.ID)
	case a.Estado != AcaoAberta:
		return recusa("ação %s está %s", a.ID, a.Estado)
	case a.Ator != AtorNosso || a.Bot != b.ID:
		return recusa("ação %s não é do bot %s", a.ID, b.ID)
	case b.Missao != "" && b.Missao != a.Missao:
		return recusa("ação %s está fora do escopo do bot %s", a.ID, b.ID)
	}
	if motivo := retencao(*e, a, d.Agora); motivo != "" {
		return recusa("ação %s retida: %s", a.ID, motivo)
	}
	if !perfilConforme(b) {
		return recusa("bot %s sem perfil aplicado conferido na versão e no conteúdo declarados", b.ID)
	}
	doBot, total := 0, 0
	for _, t := range e.Tentativas {
		if !t.viva() {
			continue
		}
		total++
		if t.Bot == b.ID {
			doBot++
		}
	}
	switch {
	case doBot >= b.Capacidade:
		return recusa("bot %s já tem %d tentativas vivas (capacidade %d)", b.ID, doBot, b.Capacidade)
	case total >= d.CapacidadeGlobal:
		return recusa("%d tentativas vivas atingem a capacidade global %d", total, d.CapacidadeGlobal)
	}
	if a.Revisa != nil {
		ent, ok := e.Entregas[a.Revisa.Entrega]
		switch {
		case !ok:
			return recusa("entrega %s ainda não tem autoria registrada", a.Revisa.Entrega)
		case ent.Head != a.Revisa.Head:
			return recusa("revisão mira o HEAD %s e a entrega %s está no HEAD %s", a.Revisa.Head, ent.Acao, ent.Head)
		case !d.Autor.Independente(ent.Autor):
			return recusa("revisão de %s exige autoria diferente da de quem entregou", ent.Acao)
		}
	}

	e.Fence++
	t := Tentativa{ID: d.Tentativa, Acao: a.ID, Bot: b.ID, Autor: d.Autor, Estado: TentativaAtiva,
		Fence: e.Fence, LeaseAte: d.Agora.Add(duracao), Revisao: 1}
	e.Tentativas[t.ID] = t
	a.Estado = AcaoReivindicada
	a.Revisao++
	e.Acoes[a.ID] = a
	return resultadoDe(t), nil
}

// tentativaRenovar estende o lease de quem ainda o segura. Nunca encurta.
func tentativaRenovar(e *Estado, c Comando) (any, error) {
	var d DadosRenovar
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	duracao, err := duracaoLease(d.DuracaoSeg)
	if err != nil {
		return nil, err
	}
	if err := marcarRelogio(e, d.Agora); err != nil {
		return nil, err
	}
	t, ok := e.Tentativas[d.Tentativa]
	if !ok {
		return nil, invalido("tentativa %q desconhecida", d.Tentativa)
	}
	if err := conferirFence(t, d.Fence, d.Autor, d.Agora); err != nil {
		return nil, err
	}
	if novo := d.Agora.Add(duracao); novo.After(t.LeaseAte) {
		t.LeaseAte = novo
	}
	t.Revisao++
	e.Tentativas[t.ID] = t
	return resultadoDe(t), nil
}

// tentativaConcluir encerra a tentativa e conclui a ação. Exige evidência
// conferível sobre esta ação e um HEAD; relato do agente não conclui. O rank é
// declarado por quem comanda: a conferência do conteúdo é da fatia de gates.
func tentativaConcluir(e *Estado, c Comando) (any, error) {
	var d DadosConcluir
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	if err := marcarRelogio(e, d.Agora); err != nil {
		return nil, err
	}
	t, ok := e.Tentativas[d.Tentativa]
	if !ok {
		return nil, invalido("tentativa %q desconhecida", d.Tentativa)
	}
	if err := conferirFence(t, d.Fence, d.Autor, d.Agora); err != nil {
		return nil, err
	}
	a := e.Acoes[t.Acao]
	ev := d.Evidencia
	switch {
	case ev.Rank == RankRelato:
		return nil, invalido("relato do agente não conclui a ação %s", a.ID)
	case ev.Rank < RankSistema || ev.Rank > RankRelato:
		return nil, invalido("evidência com rank %d desconhecido", ev.Rank)
	case ev.Escopo != a.ID:
		return nil, invalido("evidência é do escopo %q, não da ação %s", ev.Escopo, a.ID)
	case ev.Head == "" || ev.Referencia == "" || ev.Autor == "" || ev.Em.IsZero():
		return nil, invalido("evidência exige HEAD, referência, autor e data")
	case ev.Em.After(d.Agora):
		return nil, invalido("evidência datada no futuro")
	case ev.ValidaAte != nil && ev.ValidaAte.Before(d.Agora):
		return nil, invalido("evidência fora da validade")
	case a.Revisa != nil && ev.Head != a.Revisa.Head:
		return nil, invalido("revisão %s é do HEAD %s; a evidência é do HEAD %s", a.ID, a.Revisa.Head, ev.Head)
	}
	if ef, ok := efeitoPendenteDe(*e, t.ID); ok {
		return nil, invalido("tentativa %s tem o efeito %s pendente de reconciliação", t.ID, ef.ID)
	}
	t.Estado = TentativaEncerrada
	t.Revisao++
	e.Tentativas[t.ID] = t
	a.Estado = AcaoConcluida
	a.Revisao++
	e.Acoes[a.ID] = a
	e.Entregas[a.ID] = AutoriaEntrega{Acao: a.ID, Tentativa: t.ID, Bot: t.Bot, Autor: t.Autor,
		Head: ev.Head, Evidencia: ev, Em: d.Agora}
	return resultadoDe(t), nil
}

// tentativaExpirar registra o lease vencido. Sem efeito pendente a ação volta à
// fila; com efeito pendente, tentativa e ação esperam a reconciliação.
func tentativaExpirar(e *Estado, c Comando) (any, error) {
	var d DadosExpirar
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	if err := marcarRelogio(e, d.Agora); err != nil {
		return nil, err
	}
	t, ok := e.Tentativas[d.Tentativa]
	switch {
	case !ok:
		return nil, invalido("tentativa %q desconhecida", d.Tentativa)
	case t.Estado != TentativaAtiva:
		return nil, invalido("tentativa %s está %s e não expira", t.ID, t.Estado)
	case !d.Agora.After(t.LeaseAte):
		return nil, invalido("lease da tentativa %s vale até %s", t.ID, t.LeaseAte.Format(time.RFC3339))
	}
	if _, pendente := efeitoPendenteDe(*e, t.ID); pendente {
		t = encerrarSemEntrega(e, t, TentativaReconciliar, AcaoReconciliar)
	} else {
		t = encerrarSemEntrega(e, t, TentativaAbandonada, AcaoAberta)
	}
	return resultadoDe(t), nil
}

// encerrarSemEntrega muda a tentativa e a ação dela de estado juntas.
func encerrarSemEntrega(e *Estado, t Tentativa, estadoTentativa, estadoAcao string) Tentativa {
	t.Estado = estadoTentativa
	t.Revisao++
	e.Tentativas[t.ID] = t
	a := e.Acoes[t.Acao]
	a.Estado = estadoAcao
	a.Revisao++
	e.Acoes[a.ID] = a
	return t
}

// efeitoPreparar grava a intenção antes do efeito externo. Uma tentativa tem
// no máximo um efeito pendente e um único início confirmado.
func efeitoPreparar(e *Estado, c Comando) (any, error) {
	var d DadosEfeitoPreparar
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	switch {
	case !chaveSegura.MatchString(d.Efeito):
		return nil, invalido("chave de efeito %q não serve: use minúsculas, dígitos e hífen", d.Efeito)
	case d.Adapter == "":
		return nil, invalido("efeito %s sem adapter", d.Efeito)
	case d.Tipo != TipoEfeitoInicio:
		return nil, invalido("tipo de efeito %q desconhecido", d.Tipo)
	}
	if err := marcarRelogio(e, d.Agora); err != nil {
		return nil, err
	}
	if _, repetido := e.Efeitos[d.Efeito]; repetido {
		return nil, invalido("efeito %s já existe", d.Efeito)
	}
	t, ok := e.Tentativas[d.Tentativa]
	if !ok {
		return nil, invalido("tentativa %q desconhecida", d.Tentativa)
	}
	if err := conferirFence(t, d.Fence, d.Autor, d.Agora); err != nil {
		return nil, err
	}
	if ef, ok := efeitoPendenteDe(*e, t.ID); ok {
		return nil, invalido("tentativa %s já tem o efeito %s pendente", t.ID, ef.ID)
	}
	if jaIniciada(*e, t.ID) {
		return nil, invalido("tentativa %s já tem início confirmado", t.ID)
	}
	ef := Efeito{ID: d.Efeito, Tentativa: t.ID, Acao: t.Acao, Fence: t.Fence, Adapter: d.Adapter, Tipo: d.Tipo,
		Estado: EfeitoPreparado, PreparadoEm: d.Agora, Revisao: 1}
	e.Efeitos[ef.ID] = ef
	return resultadoEfeito(ef), nil
}

// efeitoConfirmar grava o resultado visto por quem fez a chamada, dentro do
// lease. Resultado de tentativa que já perdeu o fence é rejeitado.
func efeitoConfirmar(e *Estado, c Comando) (any, error) {
	var d DadosEfeitoConfirmar
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	if err := marcarRelogio(e, d.Agora); err != nil {
		return nil, err
	}
	ef, ok := e.Efeitos[d.Efeito]
	if !ok {
		return nil, invalido("efeito %q desconhecido", d.Efeito)
	}
	if err := conferirFence(e.Tentativas[ef.Tentativa], d.Fence, d.Autor, d.Agora); err != nil {
		return nil, err
	}
	switch {
	case ef.Estado != EfeitoPreparado:
		return nil, invalido("efeito %s está %s; depois de preparado só a reconciliação resolve", ef.ID, ef.Estado)
	case d.Resultado != EfeitoConfirmado && d.Resultado != EfeitoFalhou && d.Resultado != EfeitoIncerto:
		return nil, invalido("resultado de efeito %q desconhecido", d.Resultado)
	case d.Resultado != EfeitoIncerto && !provaValida(d.Prova):
		return nil, invalido("efeito %s: %s exige prova com referência, fonte e data", ef.ID, d.Resultado)
	}
	ef.Estado, ef.Detalhe, ef.Prova = d.Resultado, d.Detalhe, nil
	if d.Resultado != EfeitoIncerto {
		ef.Prova = d.Prova
	}
	ef.Revisao++
	e.Efeitos[ef.ID] = ef
	return resultadoEfeito(ef), nil
}

// efeitoReconciliar resolve um efeito pendente com prova. Se a tentativa
// esperava a reconciliação, ela é abandonada e a ação volta a aberta: nada é
// reiniciado aqui, só um novo claim e um novo despacho explícitos.
func efeitoReconciliar(e *Estado, c Comando) (any, error) {
	var d DadosEfeitoReconciliar
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	if err := marcarRelogio(e, d.Agora); err != nil {
		return nil, err
	}
	ef, ok := e.Efeitos[d.Efeito]
	switch {
	case !ok:
		return nil, invalido("efeito %q desconhecido", d.Efeito)
	case !ef.pendente():
		return nil, invalido("efeito %s já está %s", ef.ID, ef.Estado)
	case d.Resultado != EfeitoConfirmado && d.Resultado != EfeitoFalhou:
		return nil, invalido("reconciliação resolve como confirmado ou falhou, não %q", d.Resultado)
	case !provaValida(d.Prova):
		return nil, invalido("reconciliação do efeito %s exige prova com referência, fonte e data", ef.ID)
	}
	ef.Estado, ef.Prova, ef.Detalhe = d.Resultado, d.Prova, d.Detalhe
	ef.Revisao++
	e.Efeitos[ef.ID] = ef
	if t := e.Tentativas[ef.Tentativa]; t.Estado == TentativaReconciliar {
		encerrarSemEntrega(e, t, TentativaAbandonada, AcaoAberta)
	}
	return resultadoEfeito(ef), nil
}

func resultadoDe(t Tentativa) ResultadoTentativa {
	return ResultadoTentativa{Tentativa: t.ID, Acao: t.Acao, Estado: t.Estado, Fence: t.Fence, LeaseAte: t.LeaseAte}
}

func resultadoEfeito(ef Efeito) ResultadoEfeito {
	return ResultadoEfeito{Efeito: ef.ID, Estado: ef.Estado, Tentativa: ef.Tentativa, Acao: ef.Acao}
}

// executarNaRevisao lê a revisão global e executa o comando nela, repetindo
// quando outro comando passou na frente. O ID é fixo: o replay é idempotente.
func executarNaRevisao(ctx context.Context, l *Loja, id, autor, tipo string, dados any) (Recibo, error) {
	bruto, err := json.Marshal(dados)
	if err != nil {
		return Recibo{}, fmt.Errorf("ecossistema: dados de %s: %w", tipo, err)
	}
	for volta := 0; ; volta++ {
		e, err := l.Estado(ctx)
		if err != nil {
			return Recibo{}, err
		}
		r, err := l.Executar(ctx, Comando{ID: fmt.Sprintf("%s#%d", id, volta), Autor: autor, Revisao: e.Revisao, Tipo: tipo, Dados: bruto})
		if !errors.Is(err, ErrRevisao) || volta+1 >= voltasDeRevisao {
			return r, err
		}
	}
}

// bloqueado embrulha o motivo de um despacho que não iniciou nada.
func bloqueado(formato string, args ...any) error {
	return fmt.Errorf("%w: %w", ErrBloqueado, fmt.Errorf(formato, args...))
}

// AplicarPerfil consulta o adapter sobre o perfil instalado para o bot e grava
// o que ele observou, conforme ou divergente. Sem observação, nada é gravado.
func AplicarPerfil(ctx context.Context, l *Loja, ad Adapter, p PedidoPerfil) (Recibo, error) {
	if p.Comando == "" || p.Autor == "" {
		return Recibo{}, invalido("pedido de perfil sem comando ou autor")
	}
	e, err := l.Estado(ctx)
	if err != nil {
		return Recibo{}, err
	}
	b, ok := e.Bots[p.Bot]
	if !ok {
		return Recibo{}, invalido("bot %q desconhecido", p.Bot)
	}
	obs, err := ad.PerfilAplicado(ctx, b)
	if err != nil {
		return Recibo{}, fmt.Errorf("perfil do bot %s não foi observado: %w", b.ID, err)
	}
	dados, err := json.Marshal(DadosPerfilAplicar{Bot: b.ID, Revisao: b.Revisao, Observado: obs})
	if err != nil {
		return Recibo{}, err
	}
	return l.Executar(ctx, Comando{ID: p.Comando, Autor: p.Autor, Revisao: e.Revisao, Tipo: CmdPerfilAplicar, Dados: dados})
}

// Despachar inicia, por pedido explícito, a execução de uma tentativa já
// reivindicada. Nunca é chamado por leitura. A ordem é fixa: efeito pendente é
// só consultado pela chave (nunca reiniciado); senão confere fence, capacidades
// observadas e perfil no runtime, grava a intenção, chama o adapter uma vez e
// grava o resultado. Erro ambíguo deixa o efeito incerto.
func Despachar(ctx context.Context, l *Loja, ad Adapter, p PedidoDespacho) (ResultadoDespacho, error) {
	switch {
	case !p.Habilitar || !p.Confirmar:
		return ResultadoDespacho{}, bloqueado("despacho exige habilitação e confirmação explícitas")
	case ad == nil:
		return ResultadoDespacho{}, bloqueado("sem adapter")
	case p.Comando == "" || p.Autor == "":
		return ResultadoDespacho{}, bloqueado("pedido sem comando ou autor")
	case !chaveSegura.MatchString(p.Efeito):
		return ResultadoDespacho{}, bloqueado("chave de efeito %q não serve", p.Efeito)
	case p.Agora.IsZero():
		return ResultadoDespacho{}, bloqueado("pedido sem relógio")
	}
	e, err := l.Estado(ctx)
	if err != nil {
		return ResultadoDespacho{}, bloqueado("estado ilegível: %w", err)
	}
	t, ok := e.Tentativas[p.Tentativa]
	if !ok {
		return ResultadoDespacho{}, bloqueado("tentativa %q desconhecida", p.Tentativa)
	}
	if ef, ok := efeitoPendenteDe(e, t.ID); ok {
		return reconciliarPendente(ctx, l, ad, ef, p.Comando+":reconciliar", p.Autor, p.Agora), nil
	}
	if ef, ok := e.Efeitos[p.Efeito]; ok {
		if ef.Tentativa != t.ID {
			return ResultadoDespacho{}, bloqueado("efeito %s é de outra tentativa", ef.ID)
		}
		return ResultadoDespacho{Efeito: ef.ID, Estado: ef.Estado, Detalhe: ef.Detalhe}, nil
	}
	if err := conferirFence(t, p.Fence, p.Sessao, p.Agora); err != nil {
		return ResultadoDespacho{}, bloqueado("%w", err)
	}
	if jaIniciada(e, t.ID) {
		return ResultadoDespacho{}, bloqueado("tentativa %s já tem início confirmado", t.ID)
	}
	b := e.Bots[t.Bot]
	a := e.Acoes[t.Acao]
	if !b.Habilitado {
		return ResultadoDespacho{}, bloqueado("bot %s está desabilitado", b.ID)
	}

	caps, err := ad.Capacidades(ctx)
	switch {
	case err != nil:
		return ResultadoDespacho{}, bloqueado("capacidades do adapter não observadas: %w", err)
	case caps.Adapter == "" || !caps.Observadas || caps.Versao == "":
		return ResultadoDespacho{}, bloqueado("capacidades ou versão do adapter não observadas: %s", caps.Motivo)
	case !caps.Habilitado:
		return ResultadoDespacho{}, bloqueado("adapter %s desabilitado: %s", caps.Adapter, caps.Motivo)
	case !caps.Consulta:
		return ResultadoDespacho{}, bloqueado("adapter %s não consulta por chave: efeito incerto ficaria sem reconciliação", caps.Adapter)
	}
	obs, err := ad.PerfilAplicado(ctx, b)
	switch {
	case err != nil:
		return ResultadoDespacho{}, bloqueado("perfil do bot %s não foi observado no runtime: %w", b.ID, err)
	case !perfilConforme(b):
		return ResultadoDespacho{}, bloqueado("bot %s sem perfil aplicado conforme ao declarado", b.ID)
	case obs.Versao != b.PerfilDeclarado.Versao || obs.Hash != HashPerfil(b.PerfilDeclarado):
		return ResultadoDespacho{}, bloqueado("perfil do bot %s no runtime (versão %d, %s) difere do declarado; confira o perfil de novo para registrar a divergência",
			b.ID, obs.Versao, obs.Hash)
	}

	preparar, err := json.Marshal(DadosEfeitoPreparar{Efeito: p.Efeito, Tentativa: t.ID, Fence: t.Fence, Autor: t.Autor,
		Agora: p.Agora, Adapter: caps.Adapter, Tipo: TipoEfeitoInicio})
	if err != nil {
		return ResultadoDespacho{}, bloqueado("%w", err)
	}
	if _, err := l.Executar(ctx, Comando{ID: p.Comando + ":preparar", Autor: p.Autor, Revisao: e.Revisao,
		Tipo: CmdEfeitoPreparar, Dados: preparar}); err != nil {
		return ResultadoDespacho{}, bloqueado("intenção não gravada: %w", err)
	}

	// Daqui em diante o adapter foi chamado: nenhum caminho devolve ErrBloqueado.
	res, errIniciar := ad.Iniciar(ctx, PedidoExecucao{Chave: p.Efeito, Tentativa: t.ID, Acao: a.ID, Bot: b.ID,
		Missao: a.Missao, Resumo: a.Resumo, Fence: t.Fence})
	visto := DadosEfeitoConfirmar{Efeito: p.Efeito, Fence: t.Fence, Autor: t.Autor, Agora: p.Agora, Resultado: EfeitoIncerto,
		Detalhe: res.Detalhe}
	switch {
	case errors.Is(errIniciar, ErrRecusado):
		visto.Resultado, visto.Detalhe = EfeitoFalhou, errIniciar.Error()
		visto.Prova = &ProvaEfeito{Referencia: "recusa do adapter antes de qualquer efeito", Fonte: caps.Adapter, Em: p.Agora}
	case errIniciar != nil:
		visto.Detalhe = errIniciar.Error()
	case (res.Estado == EfeitoConfirmado || res.Estado == EfeitoFalhou) && provaValida(res.Prova):
		visto.Resultado, visto.Prova = res.Estado, res.Prova
	case visto.Detalhe == "":
		visto.Detalhe = "adapter não devolveu prova do resultado"
	}
	saida := ResultadoDespacho{Efeito: p.Efeito, Estado: visto.Resultado, Detalhe: visto.Detalhe, Iniciou: true}
	if _, err := executarNaRevisao(ctx, l, p.Comando+":confirmar", p.Autor, CmdEfeitoConfirmar, visto); err != nil {
		saida.Estado = EfeitoPreparado
		return saida, fmt.Errorf("ecossistema: efeito %s iniciado, resultado não gravado (segue pendente): %w", p.Efeito, err)
	}
	return saida, nil
}

// Reconciliar consulta o adapter pela chave de um efeito pendente e grava o
// resultado só quando ele devolve prova. Sem prova, o efeito segue pendente.
func Reconciliar(ctx context.Context, l *Loja, ad Adapter, p PedidoReconciliacao) (ResultadoDespacho, error) {
	if p.Comando == "" || p.Autor == "" || p.Agora.IsZero() || ad == nil {
		return ResultadoDespacho{}, invalido("pedido de reconciliação exige comando, autor, relógio e adapter")
	}
	e, err := l.Estado(ctx)
	if err != nil {
		return ResultadoDespacho{}, err
	}
	ef, ok := e.Efeitos[p.Efeito]
	if !ok {
		return ResultadoDespacho{}, invalido("efeito %q desconhecido", p.Efeito)
	}
	if !ef.pendente() {
		return ResultadoDespacho{Efeito: ef.ID, Estado: ef.Estado, Detalhe: ef.Detalhe}, nil
	}
	return reconciliarPendente(ctx, l, ad, ef, p.Comando, p.Autor, p.Agora), nil
}

// reconciliarPendente consulta o adapter pela chave e nunca inicia nada. Erro
// ou resposta sem prova mantêm o efeito como está, com o motivo no detalhe.
func reconciliarPendente(ctx context.Context, l *Loja, ad Adapter, ef Efeito, comando, autor string, agora time.Time) ResultadoDespacho {
	saida := ResultadoDespacho{Efeito: ef.ID, Estado: ef.Estado, Detalhe: ef.Detalhe}
	res, err := ad.Consultar(ctx, ef.ID)
	switch {
	case err != nil:
		saida.Detalhe = "consulta falhou: " + err.Error()
		return saida
	case (res.Estado != EfeitoConfirmado && res.Estado != EfeitoFalhou) || !provaValida(res.Prova):
		if res.Detalhe != "" {
			saida.Detalhe = res.Detalhe
		}
		return saida
	}
	if _, err := executarNaRevisao(ctx, l, comando, autor, CmdEfeitoReconciliar,
		DadosEfeitoReconciliar{Efeito: ef.ID, Agora: agora, Resultado: res.Estado, Prova: res.Prova, Detalhe: res.Detalhe}); err != nil {
		saida.Detalhe = "reconciliação não gravada: " + err.Error()
		return saida
	}
	saida.Estado, saida.Detalhe = res.Estado, res.Detalhe
	return saida
}
