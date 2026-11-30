package ecossistema

import (
	"fmt"
	"sort"
	"time"
)

// Motivos pelos quais uma ação aberta fica retida.
const (
	MotivoDependenciaDesconhecida = "dependência desconhecida"
	MotivoDependenciaCancelada    = "dependência cancelada"
	MotivoDependenciaPendente     = "dependência não concluída"
	MotivoCiclo                   = "ciclo de dependências"
	MotivoCondicao                = "condição não comprovada"
)

// Proxima escolhe e explica a próxima ação elegível, sem alterar nada. Com bot,
// olha as ações nossas atribuídas a ele dentro do escopo; com bot vazio, olha a
// atenção humana (ator humano). missao vazia não filtra. Só ações abertas
// concorrem. A ordem é prioridade decrescente, prazo conhecido primeiro e
// crescente, rank crescente e ID.
func Proxima(e Estado, bot, missao string, agora time.Time) (Escolha, error) {
	var escopo string
	if bot != "" {
		b, ok := e.Bots[bot]
		if !ok {
			return Escolha{}, fmt.Errorf("%w: bot %q desconhecido", ErrInvalido, bot)
		}
		if !b.Habilitado {
			return Escolha{Motivo: "bot desabilitado"}, nil
		}
		escopo = b.Missao
	}

	var livres []Acao
	var retidas []Retida
	for _, a := range e.Acoes {
		if a.Estado != AcaoAberta {
			continue
		}
		if bot == "" && a.Ator != AtorHumano {
			continue
		}
		if bot != "" && (a.Ator != AtorNosso || a.Bot != bot) {
			continue
		}
		if (escopo != "" && a.Missao != escopo) || (missao != "" && a.Missao != missao) {
			continue
		}
		if bot != "" {
			if ok, motivo := politicaAcao(e.Bots[bot], a); !ok {
				retidas = append(retidas, Retida{ID: a.ID, Motivo: motivo})
				continue
			}
		}
		if motivo := retencao(e, a, agora); motivo != "" {
			retidas = append(retidas, Retida{ID: a.ID, Motivo: motivo})
			continue
		}
		livres = append(livres, a)
	}
	sort.Slice(retidas, func(i, j int) bool { return retidas[i].ID < retidas[j].ID })
	if len(livres) == 0 {
		return Escolha{Motivo: "nenhuma ação elegível", Retidas: retidas}, nil
	}
	sort.Slice(livres, func(i, j int) bool { return antes(livres[i], livres[j]) })
	primeira := livres[0]
	return Escolha{
		Acao:    &primeira,
		Motivo:  fmt.Sprintf("primeira de %d elegíveis por prioridade, prazo, rank e ID", len(livres)),
		Retidas: retidas,
	}, nil
}

// antes diz se a vem antes de b na fila.
func antes(a, b Acao) bool {
	if a.Prioridade != b.Prioridade {
		return a.Prioridade > b.Prioridade
	}
	if (a.Prazo == nil) != (b.Prazo == nil) {
		return a.Prazo != nil
	}
	if a.Prazo != nil && !a.Prazo.Equal(*b.Prazo) {
		return a.Prazo.Before(*b.Prazo)
	}
	if a.Rank != b.Rank {
		return a.Rank < b.Rank
	}
	return a.ID < b.ID
}

// retencao devolve o motivo que segura a ação, ou "" quando ela está livre.
func retencao(e Estado, a Acao, agora time.Time) string {
	if emCicloDeDependencia(e.Acoes, a.ID) {
		return MotivoCiclo
	}
	pior := ""
	for _, d := range a.Dependencias {
		dep, ok := e.Acoes[d]
		switch {
		case !ok:
			return MotivoDependenciaDesconhecida
		case dep.Estado == AcaoCancelada:
			pior = MotivoDependenciaCancelada
		case dep.Estado != AcaoConcluida && pior == "":
			pior = MotivoDependenciaPendente
		}
	}
	if pior != "" {
		return pior
	}
	if a.Condicao != nil && !comprovada(a.Condicao, agora) {
		return MotivoCondicao
	}
	return ""
}

// comprovada exige prova com referência e data que não esteja no futuro.
func comprovada(c *Condicao, agora time.Time) bool {
	p := c.Prova
	return p != nil && p.Referencia != "" && !p.Em.IsZero() && !p.Em.After(agora)
}

// emCicloDeDependencia diz se, seguindo as dependências de id, se volta a id.
func emCicloDeDependencia(acoes map[string]Acao, id string) bool {
	visto := map[string]bool{}
	pilha := append([]string(nil), acoes[id].Dependencias...)
	for len(pilha) > 0 {
		atual := pilha[len(pilha)-1]
		pilha = pilha[:len(pilha)-1]
		if atual == id {
			return true
		}
		if visto[atual] {
			continue
		}
		visto[atual] = true
		pilha = append(pilha, acoes[atual].Dependencias...)
	}
	return false
}

// emCicloDePai diz se, subindo pelos pais de id, se volta a id.
func emCicloDePai(acoes map[string]Acao, id string) bool {
	visto := map[string]bool{}
	for atual := acoes[id].Pai; atual != ""; atual = acoes[atual].Pai {
		if atual == id {
			return true
		}
		if visto[atual] {
			return false
		}
		visto[atual] = true
	}
	return false
}
