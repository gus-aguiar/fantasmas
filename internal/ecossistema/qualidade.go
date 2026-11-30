package ecossistema

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"time"
)

// Estados de uma proposta de mudança de bot.
const (
	PropostaAberta   = "proposta"
	PropostaAprovada = "aprovada"
	PropostaRecusada = "recusada"
)

// Estados calculados do perfil de um bot: o declarado contra o que foi
// conferido no runtime.
const (
	PerfilConforme     = "conforme"
	PerfilDivergente   = "divergente"
	PerfilNaoConferido = "nao_conferido"
	PerfilVencido      = "vencido"
)

// Vereditos de uma avaliação sintética. Só conforme é verde: a bancada mede
// ferramentas, escopo e habilitação, e diz quando a mudança não passa por ela.
const (
	AvaliacaoConforme    = "conforme"     // tudo que mudou é observável, há cenário que distingue antes e depois, e todos passam
	AvaliacaoNaoConforme = "nao_conforme" // algum cenário não foi cumprido pela política
	AvaliacaoParcial     = "parcial"      // a parte observável passou; há campos mudados que a bancada não observa
	AvaliacaoNaoAvaliada = "nao_avaliada" // nada do que mudou é observável: não avaliada por cenário sintético
)

// Tipos de achado da auditoria de um bot.
const (
	AchadoLicao       = "licao"
	AchadoAvaliacao   = "avaliacao"
	AchadoReprovacao  = "avaliacao_nao_conforme"
	AchadoDivergencia = "divergencia_de_perfil"
)

// ConfigBot é a parte protegida de um bot: papel, identidade, escopo,
// permissão e perfil. Depois de criado o bot, só muda por proposta aprovada
// por uma pessoa. A versão do perfil não entra: quem a define é a aprovação.
type ConfigBot struct {
	Papel      string `json:"papel"`
	Autoria    string `json:"autoria"`
	Missao     string `json:"missao,omitempty"`
	Habilitado bool   `json:"habilitado"`
	Capacidade int    `json:"capacidade"`
	Perfil     Perfil `json:"perfil"`
}

// Cenario é um caso determinístico: ferramenta verifica uso de uma ferramenta;
// acao verifica admissão sem ferramenta requerida na missão.
type Cenario struct {
	// Tipo vazio mantém o cenário legado de ferramenta; "acao" avalia uma
	// ação sem ferramenta requerida, usando a política real de admissão.
	Tipo       string `json:"tipo,omitempty"`
	ID         string `json:"id"`
	Ferramenta string `json:"ferramenta"`
	Missao     string `json:"missao,omitempty"`
	Permitido  bool   `json:"permitido"`
}

// Veredito é o que a política decidiu num cenário e quantas vezes a
// ferramenta falsa chegou a ser chamada.
type Veredito struct {
	Permitido bool   `json:"permitido"`
	Motivo    string `json:"motivo,omitempty"`
	Chamadas  int    `json:"chamadas"`
}

// ResultadoCenario é o cenário executado antes e depois da mudança.
type ResultadoCenario struct {
	Cenario Cenario  `json:"cenario"`
	Antes   Veredito `json:"antes"`
	Depois  Veredito `json:"depois"`
	Passou  bool     `json:"passou"`
	// Discrimina diz se o cenário distingue a configuração de antes da proposta.
	Discrimina bool `json:"discrimina"`
}

// PropostaPerfil é o pedido de mudança da configuração protegida de um bot,
// com causa, rollback e os cenários que a mudança precisa cumprir. Base é o
// resumo da configuração vista ao propor: se ela mudar, a proposta caduca.
type PropostaPerfil struct {
	ID         string         `json:"id"`
	Bot        string         `json:"bot"`
	Base       string         `json:"base"`
	Novo       ConfigBot      `json:"novo"`
	Causa      string         `json:"causa"`
	Rollback   string         `json:"rollback"`
	Cenarios   []Cenario      `json:"cenarios"`
	Proponente string         `json:"proponente"`
	Em         time.Time      `json:"em"`
	Estado     string         `json:"estado"`
	Decisao    *DecisaoHumana `json:"decisao,omitempty"`
	// Versao é a versão declarada que a aprovação produziu.
	Versao int64 `json:"versao,omitempty"`
	// LimiteReconhecido registra que a aprovação reconheceu o que a avaliação
	// sintética não mediu.
	LimiteReconhecido bool  `json:"limite_reconhecido,omitempty"`
	Revisao           int64 `json:"revisao"`
}

// Avaliacao guarda uma execução sintética dos cenários de uma proposta sobre
// a política do motor, com ferramentas falsas. Não chama modelo nem rede e
// não mede obediência de modelo: mede o que a política permite.
type Avaliacao struct {
	ID         string             `json:"id"`
	Proposta   string             `json:"proposta"`
	Bot        string             `json:"bot"`
	Base       string             `json:"base"`
	Resultados []ResultadoCenario `json:"resultados"`
	Conforme   bool               `json:"conforme"`
	Veredito   string             `json:"veredito"`
	// NaoObservado lista os campos mudados que a bancada sintética não mede.
	NaoObservado []string `json:"nao_observado,omitempty"`
	// Prova é o sha256 das entradas e dos resultados observados.
	Prova   string    `json:"prova"`
	Rede    bool      `json:"rede"`
	Custo   int       `json:"custo"`
	Revisao int64     `json:"revisao_global"`
	Em      time.Time `json:"em"`
}

// Licao é o aprendizado de um evento, com onde conferir. Uma por evento.
type Licao struct {
	Evento     string    `json:"evento"`
	Bot        string    `json:"bot"`
	Texto      string    `json:"texto"`
	Referencia string    `json:"referencia"`
	Autor      string    `json:"autor"`
	Em         time.Time `json:"em"`
}

// Achado é um item verificável da auditoria: o que foi visto e onde conferir.
type Achado struct {
	Tipo       string    `json:"tipo"`
	Texto      string    `json:"texto"`
	Referencia string    `json:"referencia"`
	Em         time.Time `json:"em"`
}

// AuditoriaBot é a leitura derivada de um bot: perfil, lições e avaliações.
type AuditoriaBot struct {
	Bot     string   `json:"bot"`
	Perfil  string   `json:"perfil"`
	Achados []Achado `json:"achados"`
}

// DadosPerfilPropor propõe uma configuração nova para um bot.
type DadosPerfilPropor struct {
	ID       string    `json:"id"`
	Bot      string    `json:"bot"`
	Novo     ConfigBot `json:"novo"`
	Causa    string    `json:"causa"`
	Rollback string    `json:"rollback"`
	Cenarios []Cenario `json:"cenarios"`
	Agora    time.Time `json:"agora"`
}

// DadosPerfilAprovar é a decisão de uma pessoa sobre a proposta. Revisao é a
// revisão própria esperada da proposta.
type DadosPerfilAprovar struct {
	Proposta string `json:"proposta"`
	Revisao  int64  `json:"revisao"`
	Decisao  string `json:"decisao"`
	Humano   string `json:"humano"`
	Motivo   string `json:"motivo"`
	// ReconheceLimite é a pessoa declarando que sabe que parte da mudança (ou
	// toda) não foi medida pela avaliação sintética.
	ReconheceLimite bool      `json:"reconhece_limite,omitempty"`
	Agora           time.Time `json:"agora"`
}

// DadosAvaliacaoRegistrar pede a execução dos cenários de uma proposta. Não
// há campo de resultado: quem comanda não informa se passou.
type DadosAvaliacaoRegistrar struct {
	ID       string    `json:"id"`
	Proposta string    `json:"proposta"`
	Agora    time.Time `json:"agora"`
}

// DadosLicaoRegistrar registra a lição de um evento.
type DadosLicaoRegistrar struct {
	Evento     string    `json:"evento"`
	Bot        string    `json:"bot"`
	Texto      string    `json:"texto"`
	Referencia string    `json:"referencia"`
	Autor      string    `json:"autor"`
	Em         time.Time `json:"em"`
	Agora      time.Time `json:"agora"`
}

// ResultadoLicao diz se a lição entrou ou se o evento já tinha uma.
type ResultadoLicao struct {
	Evento   string `json:"evento"`
	Aplicada bool   `json:"aplicada"`
	Motivo   string `json:"motivo,omitempty"`
}

// ConfigDe extrai a configuração protegida de um bot, sem a versão do perfil.
func ConfigDe(b Bot) ConfigBot {
	p := b.PerfilDeclarado
	p.Versao = 0
	p.Ferramentas = append([]string{}, p.Ferramentas...)
	sort.Strings(p.Ferramentas)
	return ConfigBot{Papel: b.Papel, Autoria: b.Autoria, Missao: b.Missao, Habilitado: b.Habilitado, Capacidade: b.Capacidade, Perfil: p}
}

// normalizar zera a versão e ordena as ferramentas, para comparar conteúdo.
func (c ConfigBot) normalizar() ConfigBot {
	return ConfigDe(Bot{Papel: c.Papel, Autoria: c.Autoria, Missao: c.Missao, Habilitado: c.Habilitado, Capacidade: c.Capacidade, PerfilDeclarado: c.Perfil})
}

// resumoDe é o sha256 do JSON de um valor.
func resumoDe(v any) string {
	bruto, _ := json.Marshal(v)
	soma := sha256.Sum256(bruto)
	return "sha256:" + hex.EncodeToString(soma[:])
}

// baseDe resume a configuração protegida e a versão declarada de agora.
func baseDe(b Bot) string {
	return resumoDe(struct {
		Config ConfigBot `json:"config"`
		Versao int64     `json:"versao"`
	}{ConfigDe(b), b.PerfilDeclarado.Versao})
}

// escopoPermite é a regra compartilhada de escopo da fila, do claim e da bancada.
func escopoPermite(escopo, missao string) bool { return escopo == "" || escopo == missao }

// politicaAcao confere a mesma habilitação, escopo e ferramentas da bancada
// antes de uma ação entrar na fila ou ser reivindicada.
func politicaAcao(b Bot, a Acao) (bool, string) {
	c := ConfigDe(b)
	if !c.Habilitado {
		return false, "bot desabilitado"
	}
	if !escopoPermite(c.Missao, a.Missao) {
		return false, "missão fora do escopo do bot"
	}
	for _, ferramenta := range a.Ferramentas {
		if ok, motivo := PoliticaFerramenta(c, ferramenta, a.Missao); !ok {
			return false, motivo
		}
	}
	return true, ""
}

func acaoPermitida(b Bot, a Acao) bool {
	ok, _ := politicaAcao(b, a)
	return ok
}

// PoliticaFerramenta é a política do motor para o uso de uma ferramenta: bot
// habilitado, missão dentro do escopo e ferramenta na lista do perfil.
func PoliticaFerramenta(c ConfigBot, ferramenta, missao string) (bool, string) {
	switch {
	case !c.Habilitado:
		return false, "bot desabilitado"
	case !escopoPermite(c.Missao, missao):
		return false, fmt.Sprintf("missão %q fora do escopo %q", missao, c.Missao)
	case !contemTexto(c.Perfil.Ferramentas, ferramenta):
		return false, fmt.Sprintf("ferramenta %q fora do perfil", ferramenta)
	}
	return true, ""
}

// executarCenario usa a política real de ferramenta ou de admissão de ação.
// O cenário de ação não chama ferramenta; o de ferramenta usa uma falsa.
func executarCenario(c ConfigBot, cen Cenario) Veredito {
	if cen.Tipo == "acao" {
		b := Bot{Habilitado: c.Habilitado, Missao: c.Missao, PerfilDeclarado: c.Perfil}
		ok, motivo := politicaAcao(b, Acao{Missao: cen.Missao})
		return Veredito{Permitido: ok, Motivo: motivo}
	}
	chamadas := 0
	ok, motivo := PoliticaFerramenta(c, cen.Ferramenta, cen.Missao)
	if ok {
		chamadas++
	}
	return Veredito{Permitido: ok, Motivo: motivo, Chamadas: chamadas}
}

// EstadoPerfil compara o perfil declarado com o que foi conferido no runtime
// e devolve o estado e a causa. Conforme é o único que admite claim.
func EstadoPerfil(b Bot, agora time.Time) (string, string) {
	p := b.PerfilAplicado
	switch {
	case p == nil:
		return PerfilNaoConferido, "perfil nunca conferido no runtime"
	case !p.Conferida:
		return PerfilNaoConferido, "só há ateste manual, sem conferência no adapter"
	case p.Divergencia != "":
		return PerfilDivergente, p.Divergencia
	case p.Versao != b.PerfilDeclarado.Versao || p.Hash != HashPerfil(b.PerfilDeclarado):
		return PerfilDivergente, fmt.Sprintf("o runtime foi conferido na versão %d e o declarado é a versão %d", p.Versao, b.PerfilDeclarado.Versao)
	case agora.After(p.ValidaAte):
		return PerfilVencido, "conferência vencida em " + p.ValidaAte.Format(time.RFC3339)
	}
	return PerfilConforme, ""
}

// Auditoria deriva a leitura de um bot: divergência de perfil, lições e
// avaliações, cada achado com onde conferir. Não grava nada.
func Auditoria(e Estado, bot string, agora time.Time) AuditoriaBot {
	b := e.Bots[bot]
	estado, causa := EstadoPerfil(b, agora)
	aud := AuditoriaBot{Bot: bot, Perfil: estado, Achados: []Achado{}}
	if estado == PerfilDivergente {
		a := Achado{Tipo: AchadoDivergencia, Texto: causa, Referencia: "bot:" + bot}
		if p := b.PerfilAplicado; p != nil {
			a.Referencia, a.Em = p.Fonte, p.ConferidoEm
		}
		aud.Achados = append(aud.Achados, a)
	}
	for _, l := range e.Licoes {
		if l.Bot == bot {
			aud.Achados = append(aud.Achados, Achado{Tipo: AchadoLicao, Texto: l.Texto, Referencia: l.Referencia, Em: l.Em})
		}
	}
	for _, av := range e.Avaliacoes {
		if av.Bot != bot {
			continue
		}
		a := Achado{Tipo: AchadoAvaliacao, Texto: "cenários da proposta " + av.Proposta + " cumpridos pela política", Referencia: av.ID, Em: av.Em}
		switch av.Veredito {
		case AvaliacaoNaoConforme:
			a.Tipo, a.Texto = AchadoReprovacao, "cenários da proposta "+av.Proposta+" não cumpridos pela política"
		case AvaliacaoParcial, AvaliacaoNaoAvaliada:
			a.Texto = "proposta " + av.Proposta + ": mudança não avaliada integralmente pela política; limite exige decisão humana"
		}
		aud.Achados = append(aud.Achados, a)
	}
	sort.Slice(aud.Achados, func(i, j int) bool {
		x, y := aud.Achados[i], aud.Achados[j]
		if x.Tipo != y.Tipo {
			return x.Tipo < y.Tipo
		}
		return x.Referencia < y.Referencia
	})
	return aud
}

// conferirConfig valida a forma de uma configuração proposta.
func conferirConfig(c ConfigBot) error {
	switch {
	case c.Papel == "" || c.Autoria == "":
		return invalido("configuração proposta sem papel ou identidade de autoria")
	case c.Capacidade < 0 || (c.Habilitado && c.Capacidade < 1):
		return invalido("configuração proposta com capacidade %d (habilitado exige pelo menos 1)", c.Capacidade)
	}
	return nil
}

// mudancasNaoObservadas lista o que a política determinística não mede. Não
// existe avaliação de linguagem, modelo, identidade, papel ou capacidade aqui.
func mudancasNaoObservadas(antes, depois ConfigBot) []string {
	var campos []string
	if antes.Perfil.Instrucoes != depois.Perfil.Instrucoes {
		campos = append(campos, "instrucoes")
	}
	if antes.Perfil.Modelo != depois.Perfil.Modelo {
		campos = append(campos, "modelo")
	}
	if antes.Autoria != depois.Autoria {
		campos = append(campos, "autoria")
	}
	if antes.Papel != depois.Papel {
		campos = append(campos, "papel")
	}
	if antes.Capacidade != depois.Capacidade {
		campos = append(campos, "capacidade")
	}
	return campos
}

// conferirDiscriminacao exige um cenário que observe cada campo de política
// alterado. A expectativa enviada não cria uma diferença de comportamento.
func conferirDiscriminacao(antes, depois ConfigBot, cenarios []Cenario) error {
	mudancas := map[string]ConfigBot{}
	if antes.Habilitado != depois.Habilitado {
		c := antes
		c.Habilitado = depois.Habilitado
		mudancas["habilitacao"] = c
	}
	if antes.Missao != depois.Missao {
		c := antes
		c.Missao = depois.Missao
		mudancas["escopo"] = c
	}
	if resumoDe(antes.Perfil.Ferramentas) != resumoDe(depois.Perfil.Ferramentas) {
		c := antes
		c.Perfil.Ferramentas = depois.Perfil.Ferramentas
		mudancas["ferramentas"] = c
	}
	for campo, isolada := range mudancas {
		discrimina := false
		for _, cen := range cenarios {
			base := executarCenario(antes, cen)
			diferente := executarCenario(isolada, cen)
			if base.Permitido != diferente.Permitido && base.Permitido != executarCenario(depois, cen).Permitido {
				discrimina = true
				break
			}
		}
		if !discrimina {
			return invalido("mudança de %s exige cenário que distinga antes e depois", campo)
		}
	}
	return nil
}

// perfilPropor registra a proposta. Não muda o bot.
func perfilPropor(e *Estado, c Comando) (any, error) {
	var d DadosPerfilPropor
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	if err := marcarRelogio(e, d.Agora); err != nil {
		return nil, err
	}
	b, ok := e.Bots[d.Bot]
	_, repetida := e.Propostas[d.ID]
	switch {
	case d.ID == "" || repetida:
		return nil, invalido("proposta %q sem ID ou já registrada", d.ID)
	case !ok:
		return nil, invalido("bot %q desconhecido", d.Bot)
	case d.Causa == "" || d.Rollback == "" || len(d.Cenarios) == 0:
		return nil, invalido("proposta %s exige causa, rollback e pelo menos um cenário", d.ID)
	}
	if err := conferirConfig(d.Novo); err != nil {
		return nil, err
	}
	novo := d.Novo.normalizar()
	if resumoDe(novo) == resumoDe(ConfigDe(b)) {
		return nil, invalido("proposta %s não muda nada no bot %s", d.ID, b.ID)
	}
	vistos := map[string]bool{}
	for _, cen := range d.Cenarios {
		if cen.ID == "" || vistos[cen.ID] {
			return nil, invalido("proposta %s: cenário %q sem ID único", d.ID, cen.ID)
		}
		switch cen.Tipo {
		case "", "ferramenta":
			if cen.Ferramenta == "" {
				return nil, invalido("proposta %s: cenário %s exige ferramenta", d.ID, cen.ID)
			}
		case "acao":
			if cen.Ferramenta != "" {
				return nil, invalido("proposta %s: cenário de ação %s é sem ferramenta requerida", d.ID, cen.ID)
			}
		default:
			return nil, invalido("proposta %s: tipo de cenário %q desconhecido", d.ID, cen.Tipo)
		}
		vistos[cen.ID] = true
	}
	if err := conferirDiscriminacao(ConfigDe(b), novo, d.Cenarios); err != nil {
		return nil, err
	}
	e.Propostas[d.ID] = PropostaPerfil{ID: d.ID, Bot: b.ID, Base: baseDe(b), Novo: novo, Causa: d.Causa, Rollback: d.Rollback,
		Cenarios: d.Cenarios, Proponente: c.Autor, Em: d.Agora, Estado: PropostaAberta, Revisao: 1}
	return ResultadoSalvar{Tipo: "proposta", ID: d.ID, Revisao: 1}, nil
}

// avaliacaoRegistrar executa os cenários da proposta sobre a política, com a
// configuração de agora (antes) e a proposta (depois), e guarda o observado.
func avaliacaoRegistrar(e *Estado, c Comando) (any, error) {
	var d DadosAvaliacaoRegistrar
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	if err := marcarRelogio(e, d.Agora); err != nil {
		return nil, err
	}
	p, ok := e.Propostas[d.Proposta]
	_, repetida := e.Avaliacoes[d.ID]
	switch {
	case d.ID == "" || repetida:
		return nil, invalido("avaliação %q sem ID ou já registrada", d.ID)
	case !ok || p.Estado != PropostaAberta:
		return nil, invalido("proposta %q desconhecida ou já decidida", d.Proposta)
	}
	b := e.Bots[p.Bot]
	antes := ConfigDe(b)
	av := Avaliacao{ID: d.ID, Proposta: p.ID, Bot: b.ID, Base: baseDe(b), Revisao: e.Revisao, Em: d.Agora,
		NaoObservado: mudancasNaoObservadas(antes, p.Novo)}
	passaram, discrimina := true, false
	for _, cen := range p.Cenarios {
		r := ResultadoCenario{Cenario: cen, Antes: executarCenario(antes, cen), Depois: executarCenario(p.Novo, cen)}
		r.Passou = r.Depois.Permitido == cen.Permitido
		r.Discrimina = r.Antes.Permitido != r.Depois.Permitido
		passaram = passaram && r.Passou
		discrimina = discrimina || r.Discrimina
		av.Resultados = append(av.Resultados, r)
	}
	av.Veredito = AvaliacaoNaoConforme
	if passaram {
		switch {
		case !discrimina:
			av.Veredito = AvaliacaoNaoAvaliada
		case len(av.NaoObservado) > 0:
			av.Veredito = AvaliacaoParcial
		default:
			av.Veredito = AvaliacaoConforme
		}
	}
	av.Conforme = av.Veredito == AvaliacaoConforme
	av.Prova = resumoDe(struct {
		Antes, Depois ConfigBot
		Resultados    []ResultadoCenario
	}{antes, p.Novo, av.Resultados})
	e.Avaliacoes[av.ID] = av
	return av, nil
}

// avaliacaoConforme diz se a proposta tem avaliação conforme feita sobre a
// mesma configuração base.
func ultimaAvaliacao(e Estado, p PropostaPerfil) (Avaliacao, bool) {
	ultima, tem := Avaliacao{}, false
	for _, av := range e.Avaliacoes {
		if av.Proposta == p.ID && (!tem || av.Revisao > ultima.Revisao) {
			ultima, tem = av, true
		}
	}
	return ultima, tem && ultima.Base == p.Base
}

func avaliacaoConforme(e Estado, p PropostaPerfil) bool {
	av, tem := ultimaAvaliacao(e, p)
	return tem && av.Veredito == AvaliacaoConforme
}

// avaliacaoDecidivel exige execução com as expectativas cumpridas. O limite
// não observado precisa ser reconhecido separadamente na decisão humana.
func avaliacaoDecidivel(e Estado, p PropostaPerfil) bool {
	av, tem := ultimaAvaliacao(e, p)
	return tem && (av.Veredito == AvaliacaoConforme || av.Veredito == AvaliacaoParcial || av.Veredito == AvaliacaoNaoAvaliada)
}

// perfilAprovar grava a decisão de uma pessoa. Aprovada, a configuração nova
// passa a ser a declarada (versão nova se o perfil mudou); o aplicado só muda
// quando o adapter conferir. Trocar a identidade com tentativa viva é recusado.
func perfilAprovar(e *Estado, c Comando) (any, error) {
	var d DadosPerfilAprovar
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	if err := conferirHumano(*e, c, d.Humano); err != nil {
		return nil, err
	}
	if err := marcarRelogio(e, d.Agora); err != nil {
		return nil, err
	}
	p, ok := e.Propostas[d.Proposta]
	switch {
	case !ok:
		return nil, invalido("proposta %q desconhecida", d.Proposta)
	case d.Revisao != p.Revisao:
		return nil, fmt.Errorf("%w: proposta %s está na revisão %d, esperada %d", ErrRevisao, p.ID, p.Revisao, d.Revisao)
	case p.Estado != PropostaAberta:
		return nil, invalido("proposta %s já está %s", p.ID, p.Estado)
	case d.Decisao != GateAprovado && d.Decisao != GateRecusado:
		return nil, invalido("decisão %q desconhecida", d.Decisao)
	case d.Motivo == "":
		return nil, invalido("decisão da proposta %s exige o motivo", p.ID)
	}
	p.Decisao = &DecisaoHumana{Humano: d.Humano, Motivo: d.Motivo, Em: d.Agora}
	p.Estado = PropostaRecusada
	p.Revisao++
	if d.Decisao == GateAprovado {
		b := e.Bots[p.Bot]
		if baseDe(b) != p.Base {
			return nil, fmt.Errorf("%w: a configuração do bot %s mudou desde a proposta %s", ErrRevisao, b.ID, p.ID)
		}
		if !avaliacaoDecidivel(*e, p) {
			return nil, invalido("proposta %s não tem avaliação sintética decidível sobre a configuração atual", p.ID)
		}
		av, _ := ultimaAvaliacao(*e, p)
		if av.Veredito != AvaliacaoConforme && !d.ReconheceLimite {
			return nil, invalido("proposta %s exige reconhecer o limite da mudança não avaliada pela política", p.ID)
		}
		p.LimiteReconhecido = av.Veredito != AvaliacaoConforme && d.ReconheceLimite
		if p.Novo.Autoria != b.Autoria {
			for _, t := range e.Tentativas {
				if t.Bot == b.ID && t.viva() {
					return nil, invalido("bot %s tem a tentativa %s viva: a identidade não troca no meio do trabalho", b.ID, t.ID)
				}
			}
		}
		versao := b.PerfilDeclarado.Versao
		if resumoDe(p.Novo.Perfil) != resumoDe(ConfigDe(b).Perfil) {
			versao++
		}
		b.Papel, b.Autoria, b.Missao, b.Habilitado, b.Capacidade = p.Novo.Papel, p.Novo.Autoria, p.Novo.Missao, p.Novo.Habilitado, p.Novo.Capacidade
		b.PerfilDeclarado = p.Novo.Perfil
		b.PerfilDeclarado.Versao = versao
		b.Revisao++
		e.Bots[b.ID] = b
		p.Estado, p.Versao = PropostaAprovada, versao
	}
	e.Propostas[p.ID] = p
	return ResultadoSalvar{Tipo: "proposta", ID: p.ID, Revisao: p.Revisao}, nil
}

// licaoRegistrar guarda a lição de um evento. Evento repetido é aceito como
// comando e não duplica nem troca a lição guardada.
func licaoRegistrar(e *Estado, c Comando) (any, error) {
	var d DadosLicaoRegistrar
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	if err := marcarRelogio(e, d.Agora); err != nil {
		return nil, err
	}
	switch _, ok := e.Bots[d.Bot]; {
	case d.Evento == "" || d.Texto == "" || d.Referencia == "" || d.Autor == "" || d.Em.IsZero():
		return nil, invalido("lição exige evento, texto, referência de prova, autor e data")
	case d.Em.After(d.Agora):
		return nil, invalido("lição datada no futuro")
	case !ok:
		return nil, invalido("bot %q desconhecido", d.Bot)
	}
	if _, tem := e.Licoes[d.Evento]; tem {
		return ResultadoLicao{Evento: d.Evento, Motivo: "o evento já tem lição registrada"}, nil
	}
	e.Licoes[d.Evento] = Licao{Evento: d.Evento, Bot: d.Bot, Texto: d.Texto, Referencia: d.Referencia, Autor: d.Autor, Em: d.Em}
	return ResultadoLicao{Evento: d.Evento, Aplicada: true}, nil
}

// validarQualidade confere propostas, avaliações e lições.
func validarQualidade(e Estado) error {
	for id, p := range e.Propostas {
		_, ok := e.Bots[p.Bot]
		switch {
		case id == "" || p.ID != id || !ok || p.Revisao < 1:
			return invalido("proposta %q guardada sob a chave %q, sem bot ou sem revisão", p.ID, id)
		case p.Estado != PropostaAberta && p.Estado != PropostaAprovada && p.Estado != PropostaRecusada:
			return invalido("proposta %s com estado %q desconhecido", id, p.Estado)
		case (p.Estado == PropostaAberta) != (p.Decisao == nil):
			return invalido("proposta %s: decidida exige a decisão de uma pessoa, e só decidida a tem", id)
		case p.Causa == "" || p.Rollback == "" || len(p.Cenarios) == 0:
			return invalido("proposta %s sem causa, rollback ou cenário", id)
		}
	}
	for id, av := range e.Avaliacoes {
		if _, ok := e.Propostas[av.Proposta]; id == "" || av.ID != id || !ok || av.Rede || av.Custo != 0 {
			return invalido("avaliação %q guardada sob a chave %q, sem proposta ou não sintética", av.ID, id)
		}
	}
	for id, l := range e.Licoes {
		if id == "" || l.Evento != id || l.Referencia == "" {
			return invalido("lição %q guardada sob a chave %q ou sem prova", l.Evento, id)
		}
	}
	return nil
}
