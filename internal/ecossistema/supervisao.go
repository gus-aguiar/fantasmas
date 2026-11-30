package ecossistema

import (
	"fmt"
	"sort"
	"time"
	"unicode/utf8"
)

// CooldownAlerta é o intervalo mínimo entre dois avisos do mesmo alerta.
const CooldownAlerta = 30 * time.Minute

// AvisosAteEscalar é em qual aviso o alerta escala para a pessoa. Depois de
// escalado, o alerta cala até ser resolvido.
const AvisosAteEscalar = 3

// TamanhoMaximoResumo limita o texto do resumo publicado.
const TamanhoMaximoResumo = 2000

// Tipos de sinal que a supervisão calcula do estado.
const (
	SinalEsperaVencida    = "espera_vencida"    // ação externa aberta com prazo vencido
	SinalSemDono          = "sem_dono"          // ação nossa aberta sem bot atribuído
	SinalReconciliacao    = "reconciliacao"     // ação presa esperando reconciliação de efeito
	SinalLeaseVencido     = "lease_vencido"     // tentativa ativa com lease vencido e não expirada
	SinalPerfilDivergente = "perfil_divergente" // bot habilitado com perfil aplicado diferente do declarado
)

// Sinal é um problema observado agora no estado. Alvo é o ID da entidade.
type Sinal struct {
	Chave string `json:"chave"`
	Tipo  string `json:"tipo"`
	Alvo  string `json:"alvo"`
	Texto string `json:"texto"`
}

// Alerta é a memória de um sinal: desde quando, quantos avisos e se escalou.
type Alerta struct {
	Chave       string     `json:"chave"`
	Tipo        string     `json:"tipo"`
	Alvo        string     `json:"alvo"`
	Texto       string     `json:"texto"`
	Desde       time.Time  `json:"desde"`
	UltimoAviso time.Time  `json:"ultimo_aviso"`
	Avisos      int        `json:"avisos"`
	Escalado    bool       `json:"escalado"`
	Resolvido   bool       `json:"resolvido"`
	ResolvidoEm *time.Time `json:"resolvido_em,omitempty"`
}

// Rotina é uma verificação recorrente declarada. No MVP fica sempre
// desabilitada: não há agendador, e nenhum comando a executa.
type Rotina struct {
	ID         string `json:"id"`
	Titulo     string `json:"titulo"`
	Descricao  string `json:"descricao"`
	Cadencia   string `json:"cadencia"`
	Habilitada bool   `json:"habilitada"`
	Revisao    int64  `json:"revisao"`
}

// Resumo é a síntese publicada por alguém, ancorada na revisão global em que
// foi escrita. Não é estado autoritativo: revisão posterior o deixa velho.
type Resumo struct {
	Texto   string    `json:"texto"`
	Autor   string    `json:"autor"`
	Revisao int64     `json:"revisao"`
	Em      time.Time `json:"em"`
}

// DadosSupervisaoVerificar pede uma verificação com o relógio de quem comanda.
type DadosSupervisaoVerificar struct {
	Agora time.Time `json:"agora"`
}

// ResultadoSupervisao lista as chaves do que a verificação avisou, escalou e
// resolveu, e quantos alertas calaram por cooldown ou por já estarem escalados.
type ResultadoSupervisao struct {
	Emitidos    []string `json:"emitidos"`
	Escalados   []string `json:"escalados"`
	Resolvidos  []string `json:"resolvidos"`
	Silenciados int      `json:"silenciados"`
}

// DadosResumoPublicar publica a síntese na revisão atual.
type DadosResumoPublicar struct {
	Texto string    `json:"texto"`
	Agora time.Time `json:"agora"`
}

// ChaveAlerta é a identidade de um alerta: tipo do sinal e alvo.
func ChaveAlerta(tipo, alvo string) string { return tipo + ":" + alvo }

// externo diz se o ator é de fora: HM, órgão ou cliente.
func externo(ator string) bool { return ator == AtorHM || ator == AtorOrgao || ator == AtorCliente }

// Sinais calcula, sem gravar nada, o que pede atenção da supervisão. Espera
// externa sem prazo ou com prazo no futuro é legítima e não vira sinal.
func Sinais(e Estado, agora time.Time) []Sinal {
	sinais := []Sinal{}
	novo := func(tipo, alvo, formato string, args ...any) {
		sinais = append(sinais, Sinal{Chave: ChaveAlerta(tipo, alvo), Tipo: tipo, Alvo: alvo, Texto: fmt.Sprintf(formato, args...)})
	}
	for _, a := range e.Acoes {
		switch {
		case a.Estado == AcaoReconciliar:
			novo(SinalReconciliacao, a.ID, "ação %s presa: um efeito externo espera reconciliação", a.ID)
		case a.Estado != AcaoAberta:
		case externo(a.Ator) && a.Prazo != nil && a.Prazo.Before(agora):
			novo(SinalEsperaVencida, a.ID, "espera por %s vencida desde %s", a.Ator, a.Prazo.Format(time.RFC3339))
		case a.Ator == AtorNosso && a.Bot == "":
			novo(SinalSemDono, a.ID, "ação %s é nossa e não tem bot atribuído", a.ID)
		}
	}
	for _, t := range e.Tentativas {
		if t.Estado == TentativaAtiva && agora.After(t.LeaseAte) {
			novo(SinalLeaseVencido, t.ID, "tentativa %s da ação %s com lease vencido e não expirada", t.ID, t.Acao)
		}
	}
	for _, b := range e.Bots {
		if estado, causa := EstadoPerfil(b, agora); b.Habilitado && estado == PerfilDivergente {
			novo(SinalPerfilDivergente, b.ID, "perfil do bot %s diverge: %s", b.ID, causa)
		}
	}
	sort.Slice(sinais, func(i, j int) bool { return sinais[i].Chave < sinais[j].Chave })
	return sinais
}

// supervisaoVerificar atualiza os alertas com os sinais de agora: sinal novo
// avisa; repetido cala dentro do cooldown; no aviso AvisosAteEscalar escala e
// passa a calar; sinal que sumiu resolve o alerta. Não executa nem corrige nada.
func supervisaoVerificar(e *Estado, c Comando) (any, error) {
	var d DadosSupervisaoVerificar
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	if err := marcarRelogio(e, d.Agora); err != nil {
		return nil, err
	}
	res := ResultadoSupervisao{Emitidos: []string{}, Escalados: []string{}, Resolvidos: []string{}}
	vivos := map[string]bool{}
	for _, s := range Sinais(*e, d.Agora) {
		vivos[s.Chave] = true
		al, tem := e.Alertas[s.Chave]
		switch {
		case !tem || al.Resolvido:
			al = Alerta{Chave: s.Chave, Tipo: s.Tipo, Alvo: s.Alvo, Desde: d.Agora, UltimoAviso: d.Agora, Avisos: 1}
			res.Emitidos = append(res.Emitidos, s.Chave)
		case al.Escalado || d.Agora.Sub(al.UltimoAviso) < CooldownAlerta:
			res.Silenciados++
		default:
			al.Avisos++
			al.UltimoAviso = d.Agora
			if al.Avisos >= AvisosAteEscalar {
				al.Escalado = true
				res.Escalados = append(res.Escalados, s.Chave)
			} else {
				res.Emitidos = append(res.Emitidos, s.Chave)
			}
		}
		al.Texto = s.Texto
		e.Alertas[s.Chave] = al
	}
	for chave, al := range e.Alertas {
		if !vivos[chave] && !al.Resolvido {
			em := d.Agora
			al.Resolvido, al.ResolvidoEm = true, &em
			e.Alertas[chave] = al
			res.Resolvidos = append(res.Resolvidos, chave)
		}
	}
	sort.Strings(res.Resolvidos)
	return res, nil
}

// rotinaSalvar declara ou edita uma rotina, sempre desabilitada. Habilitar é
// recusado: não existe agendador nem comando que execute rotina.
func rotinaSalvar(e *Estado, c Comando) (any, error) {
	var r Rotina
	if err := decodificar(c.Dados, &r); err != nil {
		return nil, err
	}
	atual := e.Rotinas[r.ID]
	switch {
	case r.ID == "" || r.Titulo == "" || r.Descricao == "":
		return nil, invalido("rotina exige ID, título e descrição")
	case r.Revisao != atual.Revisao:
		return nil, fmt.Errorf("%w: rotina %s está na revisão %d, esperada %d", ErrRevisao, r.ID, atual.Revisao, r.Revisao)
	case r.Habilitada:
		return nil, invalido("rotina %s: rotinas ficam declaradas e desabilitadas; não há agendador nem execução", r.ID)
	}
	r.Revisao = atual.Revisao + 1
	e.Rotinas[r.ID] = r
	return ResultadoSalvar{Tipo: "rotina", ID: r.ID, Revisao: r.Revisao}, nil
}

// resumoPublicar guarda a síntese ancorada na revisão que este comando produz.
func resumoPublicar(e *Estado, c Comando) (any, error) {
	var d DadosResumoPublicar
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	if err := marcarRelogio(e, d.Agora); err != nil {
		return nil, err
	}
	if d.Texto == "" || utf8.RuneCountInString(d.Texto) > TamanhoMaximoResumo {
		return nil, invalido("resumo exige texto de até %d caracteres", TamanhoMaximoResumo)
	}
	e.Resumo = &Resumo{Texto: d.Texto, Autor: c.Autor, Revisao: e.Revisao + 1, Em: d.Agora}
	return ResultadoSalvar{Tipo: "resumo", ID: "resumo", Revisao: e.Resumo.Revisao}, nil
}

// validarSupervisao confere rotinas e alertas.
func validarSupervisao(e Estado) error {
	for id, r := range e.Rotinas {
		if id == "" || r.ID != id || r.Habilitada || r.Revisao < 1 {
			return invalido("rotina %q guardada sob a chave %q, habilitada ou sem revisão", r.ID, id)
		}
	}
	for chave, al := range e.Alertas {
		if chave == "" || al.Chave != chave || al.Avisos < 1 {
			return invalido("alerta %q guardado sob a chave %q ou sem aviso", al.Chave, chave)
		}
	}
	if e.Resumo != nil && (e.Resumo.Texto == "" || e.Resumo.Revisao > e.Revisao) {
		return invalido("resumo sem texto ou ancorado numa revisão futura")
	}
	return nil
}
