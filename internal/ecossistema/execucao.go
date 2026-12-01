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
	// Relogio dá a hora das gravações feitas depois da chamada ao adapter;
	// vazio usa Agora. Em qualquer caso a gravação nunca fica atrás do relógio da loja.
	Relogio func() time.Time `json:"-"`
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
	// Relogio dá a hora da gravação depois da consulta; vazio usa Agora.
	Relogio func() time.Time `json:"-"`
}

// PedidoPerfil pede a conferência do perfil de um bot no runtime.
type PedidoPerfil struct {
	Comando string    `json:"comando"`
	Autor   string    `json:"autor"`
	Bot     string    `json:"bot"`
	Agora   time.Time `json:"agora"`
	// Relogio dá a hora depois da consulta ao adapter; vazio usa Agora.
	Relogio func() time.Time `json:"-"`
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

// perfilConforme diz se a prova guardada admite trabalho agora: veio de
// AplicarPerfil (consulta ao adapter), é do perfil declarado de agora, sem
// divergência, e está dentro da validade. Ateste manual nunca é conforme.
func perfilConforme(b Bot, agora time.Time) bool {
	p := b.PerfilAplicado
	return p != nil && p.Conferida && p.Divergencia == "" && p.Versao == b.PerfilDeclarado.Versao &&
		p.Hash == HashPerfil(b.PerfilDeclarado) && !agora.After(p.ValidaAte)
}

// validarObservacao confere a forma e a idade de uma observação de perfil.
func validarObservacao(o ObservacaoPerfil, agora time.Time) error {
	switch {
	case o.Versao < 1:
		return invalido("observação de perfil sem versão")
	case !hashValido.MatchString(o.Hash):
		return invalido("observação de perfil sem hash sha256 do conteúdo")
	case o.Fonte == "":
		return invalido("observação de perfil sem fonte")
	case o.ConferidoEm.IsZero():
		return invalido("observação de perfil sem data")
	case o.ConferidoEm.After(agora):
		return invalido("observação de perfil datada no futuro")
	case agora.Sub(o.ConferidoEm) > ValidadePerfil:
		return invalido("observação de perfil tem mais de %s", ValidadePerfil)
	}
	return nil
}

// seguraAcao diz se algum efeito da tentativa ainda impede devolver a ação à
// fila: pendente, ou início confirmado cuja execução externa não teve o
// encerramento conferido.
func seguraAcao(e Estado, tentativa string) bool {
	for _, ef := range e.Efeitos {
		if ef.Tentativa != tentativa {
			continue
		}
		if ef.pendente() || (ef.Estado == EfeitoConfirmado && ef.Encerramento == nil) {
			return true
		}
	}
	return false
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

// perfilAplicar é o comando público: registra um ateste manual da observação,
// auditável, que NÃO admite claim nem despacho. O selo de conferido não existe
// nos dados do comando.
func perfilAplicar(e *Estado, c Comando) (any, error) { return gravarPerfil(e, c, false) }

// perfilConferir é a gravação atestada, só alcançável por AplicarPerfil depois
// de consultar o adapter (conferirComando recusa o tipo vindo de fora).
func perfilConferir(e *Estado, c Comando) (any, error) { return gravarPerfil(e, c, c.conferido) }

// gravarPerfil grava o que foi observado do perfil no runtime. A observação
// fica guardada mesmo quando difere do declarado, com a divergência escrita.
// Só a conferida, conforme e dentro da validade admite claim.
func gravarPerfil(e *Estado, c Comando, conferida bool) (any, error) {
	var d DadosPerfilAplicar
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	if err := marcarRelogio(e, d.Agora); err != nil {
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
	if err := validarObservacao(o, d.Agora); err != nil {
		return nil, fmt.Errorf("bot %s: %w", b.ID, err)
	}
	if ant := b.PerfilAplicado; ant != nil && ant.Conferida {
		switch {
		case o.Versao < ant.Versao:
			return nil, invalido("bot %s: versão observada regrediu de %d para %d", b.ID, ant.Versao, o.Versao)
		case o.ConferidoEm.Before(ant.ConferidoEm):
			return nil, invalido("bot %s: observação mais antiga que a já conferida", b.ID)
		}
	}
	prova := &ProvaPerfil{Versao: o.Versao, Hash: o.Hash, Fonte: o.Fonte, ConferidoEm: o.ConferidoEm,
		Resumo: "conforme ao declarado", Conferida: conferida}
	if esperado := HashPerfil(b.PerfilDeclarado); o.Versao != b.PerfilDeclarado.Versao || o.Hash != esperado {
		prova.Resumo = "divergente do declarado"
		prova.Divergencia = fmt.Sprintf("runtime tem versão %d (%s); declarado é versão %d (%s)",
			o.Versao, o.Hash, b.PerfilDeclarado.Versao, esperado)
	}
	if conferida {
		prova.ValidaAte = o.ConferidoEm.Add(ValidadePerfil)
	} else {
		prova.Resumo = "ateste manual, não admite claim: " + prova.Resumo
	}
	b.PerfilAplicado = prova
	b.Revisao++
	e.Bots[b.ID] = b
	return ResultadoPerfil{Bot: b.ID, Conforme: prova.Divergencia == "", Conferida: conferida, ValidaAte: prova.ValidaAte,
		Divergencia: prova.Divergencia, Revisao: b.Revisao}, nil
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
	case d.CapacidadeGlobal != e.Politica.CapacidadeGlobal:
		return recusa("teto informado difere da política global persistida %d", e.Politica.CapacidadeGlobal)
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
	if ok, motivo := politicaAcao(b, a); !ok {
		return recusa("ação %s não permitida pela política: %s", a.ID, motivo)
	}
	if motivo := retencao(*e, a, d.Agora); motivo != "" {
		return recusa("ação %s retida: %s", a.ID, motivo)
	}
	if !perfilConforme(b, d.Agora) {
		return recusa("bot %s sem perfil conferido no adapter, na versão e no conteúdo declarados e dentro da validade", b.ID)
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

// tentativaExpirar registra o lease vencido. A ação só volta à fila quando
// nenhum efeito a segura; com efeito pendente ou início confirmado sem
// encerramento conferido, tentativa e ação esperam a reconciliação. Lease
// vencido não prova que a execução externa parou.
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
	if seguraAcao(*e, t.ID) {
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

// efeitoReconciliar resolve um efeito fora do lease da tentativa. Regras:
//   - efeito preparado com a tentativa ainda dentro do lease pode estar com a
//     chamada em voo: só quem chamou grava o resultado, ninguém reconcilia;
//   - falhou exige encerramento: prova de que a chave acabou de vez e não pode
//     mais iniciar. "Não achei" não basta, nem lease vencido;
//   - confirmado mantém a ação presa: só o encerramento conferido da execução
//     externa abandona a tentativa e devolve a ação a aberta.
//
// Nada é reiniciado aqui: novo início exige novo claim e novo despacho.
func efeitoReconciliar(e *Estado, c Comando) (any, error) {
	var d DadosEfeitoReconciliar
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	// O encerramento que libera a ação presa é decisão de uma pessoa: um bot
	// não libera a própria ação para um segundo início. O que o adapter provou
	// por consulta (gravação interna conferida) não passa por aqui.
	if d.Encerramento != nil && !c.conferido {
		if err := conferirHumano(*e, c, d.Humano); err != nil {
			return nil, err
		}
	}
	if err := marcarRelogio(e, d.Agora); err != nil {
		return nil, err
	}
	ef, ok := e.Efeitos[d.Efeito]
	if !ok {
		return nil, invalido("efeito %q desconhecido", d.Efeito)
	}
	t := e.Tentativas[ef.Tentativa]
	switch {
	case ef.Encerramento != nil:
		return nil, invalido("efeito %s já tem o encerramento conferido", ef.ID)
	case ef.Estado == EfeitoFalhou:
		return nil, invalido("efeito %s já está %s", ef.ID, ef.Estado)
	case d.Resultado != EfeitoConfirmado && d.Resultado != EfeitoFalhou:
		return nil, invalido("reconciliação resolve como confirmado ou falhou, não %q", d.Resultado)
	case d.Encerramento != nil && !provaValida(d.Encerramento):
		return nil, invalido("encerramento do efeito %s exige referência, fonte e data", ef.ID)
	case d.Encerramento != nil && d.Encerramento.Em.Before(ef.PreparadoEm):
		return nil, invalido("encerramento do efeito %s é anterior à intenção (%s): não prova o fim desta execução", ef.ID, ef.PreparadoEm.Format(time.RFC3339))
	case d.Encerramento != nil && d.Encerramento.Em.After(d.Agora):
		return nil, invalido("encerramento do efeito %s datado no futuro", ef.ID)
	case ef.Estado == EfeitoConfirmado && (d.Resultado != EfeitoConfirmado || d.Encerramento == nil):
		return nil, invalido("efeito %s já está confirmado; só falta o encerramento conferido da execução", ef.ID)
	case ef.Estado == EfeitoPreparado && t.Estado == TentativaAtiva && !d.Agora.After(t.LeaseAte):
		return nil, invalido("efeito %s está preparado dentro do lease: a chamada pode estar em voo e só quem chamou grava o resultado", ef.ID)
	case ef.pendente() && !provaValida(d.Prova):
		return nil, invalido("reconciliação do efeito %s exige prova com referência, fonte e data", ef.ID)
	case d.Resultado == EfeitoFalhou && d.Encerramento == nil:
		return nil, invalido("efeito %s: falhou exige o encerramento definitivo da chave; não achar a execução não prova que ela não vai iniciar", ef.ID)
	}
	if ef.pendente() {
		ef.Estado, ef.Prova = d.Resultado, d.Prova
	}
	ef.Encerramento, ef.Detalhe = d.Encerramento, d.Detalhe
	ef.Revisao++
	e.Efeitos[ef.ID] = ef
	if t.Estado == TentativaReconciliar && !seguraAcao(*e, t.ID) {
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

// gravacao é o comando que uma gravação pós-consulta decide emitir. Tipo vazio
// quer dizer que não há o que gravar.
type gravacao struct {
	tipo      string
	dados     any
	conferido bool
}

// horaDe devolve a hora do relógio injetado, nunca anterior à do pedido.
func horaDe(agora time.Time, relogio func() time.Time) time.Time {
	if relogio != nil {
		if r := relogio(); r.After(agora) {
			return r
		}
	}
	return agora
}

// gravarRelido grava o que foi visto DEPOIS de uma chamada ao adapter. Relê o
// estado a cada volta e monta o comando sobre ele, com a hora nunca anterior
// ao relógio da loja: outro comando pode ter avançado relógio e revisão durante
// a chamada, e o resultado de um efeito já executado não pode se perder por
// isso. Quem monta decide com o estado relido (lease vencido não é ignorado).
func gravarRelido(ctx context.Context, l *Loja, id, autor string, base time.Time,
	montar func(e Estado, agora time.Time) (gravacao, error)) error {
	for volta := 0; ; volta++ {
		e, err := l.Estado(ctx)
		if err != nil {
			return err
		}
		agora := base
		if e.Relogio.After(agora) {
			agora = e.Relogio
		}
		g, err := montar(e, agora)
		if err != nil || g.tipo == "" {
			return err
		}
		bruto, err := json.Marshal(g.dados)
		if err != nil {
			return fmt.Errorf("ecossistema: dados de %s: %w", g.tipo, err)
		}
		_, err = l.Executar(ctx, Comando{ID: fmt.Sprintf("%s#%d", id, volta), Autor: autor, Revisao: e.Revisao,
			Tipo: g.tipo, Dados: bruto, conferido: g.conferido})
		if !errors.Is(err, ErrRevisao) || volta+1 >= voltasDeRevisao {
			return err
		}
	}
}

// bloqueado embrulha o motivo de um despacho que não iniciou nada.
func bloqueado(formato string, args ...any) error {
	return fmt.Errorf("%w: %w", ErrBloqueado, fmt.Errorf(formato, args...))
}

// AplicarPerfil consulta o adapter sobre o perfil instalado para o bot e grava
// o que ele observou, conforme ou divergente. É o único caminho que gera prova
// utilizável na admissão; ela vale ValidadePerfil a partir da observação. Sem
// observação válida, nada é gravado.
func AplicarPerfil(ctx context.Context, l *Loja, ad Adapter, p PedidoPerfil) (Recibo, error) {
	if p.Comando == "" || p.Autor == "" || p.Agora.IsZero() || ad == nil {
		return Recibo{}, invalido("pedido de perfil exige comando, autor, relógio e adapter")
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
	err = gravarRelido(ctx, l, p.Comando, p.Autor, horaDe(p.Agora, p.Relogio), func(e Estado, agora time.Time) (gravacao, error) {
		return gravacao{tipo: cmdPerfilConferir, conferido: true,
			dados: DadosPerfilAplicar{Bot: b.ID, Revisao: e.Bots[b.ID].Revisao, Agora: agora, Observado: obs}}, nil
	})
	if err != nil {
		return Recibo{}, err
	}
	depois, err := l.Estado(ctx)
	if err != nil {
		return Recibo{}, err
	}
	nb := depois.Bots[b.ID]
	resultado, _ := json.Marshal(ResultadoPerfil{Bot: nb.ID, Conforme: nb.PerfilAplicado != nil && nb.PerfilAplicado.Divergencia == "",
		Conferida: nb.PerfilAplicado != nil && nb.PerfilAplicado.Conferida, Revisao: nb.Revisao})
	return Recibo{Revisao: depois.Revisao, Resultado: resultado}, nil
}

// Despachar inicia, por pedido explícito, a execução de uma tentativa já
// reivindicada. Nunca é chamado por leitura. A ordem é fixa: efeito pendente é
// só consultado pela chave (nunca reiniciado); senão confere fence, capacidades
// observadas e perfil no runtime, grava a intenção, chama o adapter uma vez e
// grava o resultado sobre o estado relido. Erro ambíguo deixa o efeito incerto.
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
		return reconciliarEfeito(ctx, l, ad, ef, p.Comando+":reconciliar", p.Autor, horaDe(p.Agora, p.Relogio)), nil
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
	if ok, motivo := politicaAcao(b, a); !ok {
		return ResultadoDespacho{}, bloqueado("ação %s não permitida pela política: %s", a.ID, motivo)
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
	if err != nil {
		return ResultadoDespacho{}, bloqueado("perfil do bot %s não foi observado no runtime: %w", b.ID, err)
	}
	// A observação foi feita depois do pedido: a idade dela e a validade da
	// prova guardada são medidas na hora lida depois da consulta, não na do
	// pedido. Sem relógio injetado, só existe a hora do pedido.
	aposConsulta := horaDe(p.Agora, p.Relogio)
	switch errObs := validarObservacao(obs, aposConsulta); {
	case errObs != nil:
		return ResultadoDespacho{}, bloqueado("observação do perfil do bot %s não serve: %w", b.ID, errObs)
	case !perfilConforme(b, aposConsulta):
		return ResultadoDespacho{}, bloqueado("bot %s sem perfil conferido, conforme ao declarado e dentro da validade", b.ID)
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
	visto := DadosEfeitoConfirmar{Efeito: p.Efeito, Fence: t.Fence, Autor: t.Autor, Resultado: EfeitoIncerto, Detalhe: res.Detalhe}
	// encerramento: prova de que esta chave não iniciou e não vai iniciar.
	var encerramento *ProvaEfeito
	switch {
	case errors.Is(errIniciar, ErrRecusado):
		visto.Resultado, visto.Detalhe = EfeitoFalhou, errIniciar.Error()
		visto.Prova = &ProvaEfeito{Referencia: "recusa do adapter antes de qualquer efeito", Fonte: caps.Adapter, Em: p.Agora}
		encerramento = visto.Prova
	case errIniciar != nil:
		visto.Detalhe = errIniciar.Error()
	case (res.Estado == EfeitoConfirmado || res.Estado == EfeitoFalhou) && provaValida(res.Prova):
		visto.Resultado, visto.Prova = res.Estado, res.Prova
		if provaValida(res.Encerramento) {
			encerramento = res.Encerramento
		}
	case visto.Detalhe == "":
		visto.Detalhe = "adapter não devolveu prova do resultado"
	}
	saida := ResultadoDespacho{Efeito: p.Efeito, Estado: EfeitoPreparado, Detalhe: visto.Detalhe, Iniciou: true}
	final, detalhe := EfeitoPreparado, visto.Detalhe
	// pretendido é o resultado que o comando de gravação levaria; só vira o
	// estado dito ao chamador depois que a gravação de fato aconteceu.
	pretendido := ""
	err = gravarRelido(ctx, l, p.Comando+":confirmar", p.Autor, horaDe(p.Agora, p.Relogio), func(e Estado, agora time.Time) (gravacao, error) {
		final, detalhe, pretendido = EfeitoPreparado, visto.Detalhe, ""
		if ef := e.Efeitos[p.Efeito]; ef.Estado != EfeitoPreparado {
			final = ef.Estado
			return gravacao{}, fmt.Errorf("o efeito já foi resolvido por outro caminho como %s", ef.Estado)
		}
		if conferirFence(e.Tentativas[t.ID], t.Fence, t.Autor, agora) == nil {
			d := visto
			d.Agora = agora
			pretendido = visto.Resultado
			return gravacao{tipo: CmdEfeitoConfirmar, dados: d}, nil
		}
		// O lease venceu (ou a tentativa mudou) durante a chamada: o resultado
		// não entra como se fosse de dentro do lease. Com prova, vai pela
		// reconciliação, que não renova nada.
		rec := DadosEfeitoReconciliar{Efeito: p.Efeito, Agora: agora, Resultado: visto.Resultado, Prova: visto.Prova,
			Encerramento: encerramento, Detalhe: visto.Detalhe}
		if visto.Resultado == EfeitoConfirmado || (visto.Resultado == EfeitoFalhou && encerramento != nil) {
			pretendido = visto.Resultado
			return gravacao{tipo: CmdEfeitoReconciliar, dados: rec, conferido: true}, nil
		}
		detalhe = "o lease venceu durante o início e o resultado ficou sem prova; o efeito segue pendente. " + visto.Detalhe
		return gravacao{}, nil
	})
	if err == nil && pretendido != "" {
		final = pretendido
	}
	saida.Estado, saida.Detalhe = final, detalhe
	if err != nil {
		return saida, fmt.Errorf("ecossistema: efeito %s iniciado, resultado não gravado; confira o efeito antes de qualquer novo despacho: %w", p.Efeito, err)
	}
	return saida, nil
}

// Reconciliar consulta o adapter pela chave de um efeito pendente, ou de um
// início confirmado ainda sem encerramento, e grava só o que vier com prova.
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
	if !ef.pendente() && !(ef.Estado == EfeitoConfirmado && ef.Encerramento == nil) {
		return ResultadoDespacho{Efeito: ef.ID, Estado: ef.Estado, Detalhe: ef.Detalhe}, nil
	}
	return reconciliarEfeito(ctx, l, ad, ef, p.Comando, p.Autor, horaDe(p.Agora, p.Relogio)), nil
}

// reconciliarEfeito consulta o adapter pela chave e nunca inicia nada. Erro,
// resposta sem prova ou "não achei" sem encerramento definitivo mantêm o efeito
// como está, com o motivo no detalhe. As regras são as de efeitoReconciliar.
func reconciliarEfeito(ctx context.Context, l *Loja, ad Adapter, ef Efeito, comando, autor string, base time.Time) ResultadoDespacho {
	saida := ResultadoDespacho{Efeito: ef.ID, Estado: ef.Estado, Detalhe: ef.Detalhe}
	res, err := ad.Consultar(ctx, ef.ID)
	if err != nil {
		saida.Detalhe = "consulta falhou: " + err.Error()
		return saida
	}
	d := DadosEfeitoReconciliar{Efeito: ef.ID, Detalhe: res.Detalhe}
	if provaValida(res.Encerramento) {
		d.Encerramento = res.Encerramento
	}
	switch {
	case ef.Estado == EfeitoConfirmado && d.Encerramento != nil:
		d.Resultado, d.Prova = EfeitoConfirmado, ef.Prova
	case ef.Estado == EfeitoConfirmado:
		saida.Detalhe = "início confirmado; a consulta não provou o encerramento da execução e a ação segue presa"
		return saida
	case res.Estado == EfeitoConfirmado && provaValida(res.Prova):
		d.Resultado, d.Prova = EfeitoConfirmado, res.Prova
	case res.Estado == EfeitoFalhou && provaValida(res.Prova) && d.Encerramento != nil:
		d.Resultado, d.Prova = EfeitoFalhou, res.Prova
	case res.Estado == EfeitoFalhou:
		saida.Detalhe = "a consulta não achou a execução, mas não provou o encerramento definitivo da chave; o efeito segue pendente"
		return saida
	default:
		if res.Detalhe != "" {
			saida.Detalhe = res.Detalhe
		}
		return saida
	}
	err = gravarRelido(ctx, l, comando, autor, base, func(_ Estado, agora time.Time) (gravacao, error) {
		d.Agora = agora
		return gravacao{tipo: CmdEfeitoReconciliar, dados: d, conferido: true}, nil
	})
	if err != nil {
		saida.Detalhe = "reconciliação não gravada: " + err.Error()
		return saida
	}
	saida.Estado, saida.Detalhe = d.Resultado, res.Detalhe
	return saida
}
