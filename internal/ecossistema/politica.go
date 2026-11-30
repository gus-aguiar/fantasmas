package ecossistema

import (
	"context"
	"encoding/json"
	"time"
)

const CmdPoliticaDefinir = "politica.definir"

// Politica guarda o teto da loja, não um teto escolhido por cada tentativa.
type Politica struct {
	CapacidadeGlobal int   `json:"capacidade_global"`
	Revisao          int64 `json:"revisao"`
}
type DadosPoliticaDefinir struct {
	CapacidadeGlobal int       `json:"capacidade_global"`
	Revisao          int64     `json:"revisao"`
	Humano           string    `json:"humano"`
	Agora            time.Time `json:"agora"`
}

func politicaDefinir(e *Estado, c Comando) (any, error) {
	var d DadosPoliticaDefinir
	if err := decodificar(c.Dados, &d); err != nil {
		return nil, err
	}
	if err := conferirHumano(*e, c, d.Humano); err != nil {
		return nil, err
	}
	if d.Revisao != e.Politica.Revisao {
		return nil, ErrRevisao
	}
	if d.CapacidadeGlobal < 1 || d.CapacidadeGlobal > 64 {
		return nil, invalido("capacidade global deve ficar entre 1 e 64")
	}
	if err := marcarRelogio(e, d.Agora); err != nil {
		return nil, err
	}
	e.Politica = Politica{CapacidadeGlobal: d.CapacidadeGlobal, Revisao: d.Revisao + 1}
	return e.Politica, nil
}

// ExecutarAgora usa o relógio do host em comandos novos e mantém o payload
// original no recibo: replay exato não troca de conteúdo por causa da hora.
func (l *Loja) ExecutarAgora(ctx context.Context, c Comando, agora time.Time) (Recibo, error) {
	c.executadoEm = &agora
	return l.Executar(ctx, c)
}
func comHoraDoHost(c Comando) (Comando, error) {
	if c.executadoEm == nil {
		return c, nil
	}
	switch c.Tipo {
	case CmdBotSalvar, CmdAcaoSalvar, CmdEntregaSalvar, CmdRotinaSalvar:
		return c, nil
	}
	var d map[string]json.RawMessage
	if err := json.Unmarshal(c.Dados, &d); err != nil {
		return c, err
	}
	if d == nil {
		return c, invalido("dados devem ser objeto")
	}
	d["agora"], _ = json.Marshal(c.executadoEm.UTC())
	b, err := json.Marshal(d)
	c.Dados = b
	return c, err
}
