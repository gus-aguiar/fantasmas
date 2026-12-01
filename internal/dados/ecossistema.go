package dados

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"time"

	"fantasmas/internal/ecossistema"
)

// Ecossistema é a projeção do trabalho no modo ecossistema. Quando Estado.Eco é
// nil, o app está no modo antigo e nada aqui vale.
type Ecossistema struct {
	Projecao ecossistema.Projecao
}

// LerEcossistema lê o banco só para leitura e projeta. Banco ausente ou ilegível
// vira projeção com a fonte marcada como ausente, nunca estado verde. Não cria
// arquivo, não abre para escrita e não dispara execução; a causa não leva caminho.
func LerEcossistema(ctx context.Context, caminho string, agora time.Time) Ecossistema {
	e, err := ecossistema.Ler(ctx, caminho)
	switch {
	case err == nil:
		return Ecossistema{Projecao: ecossistema.Projetar(e, agora)}
	case errors.Is(err, ecossistema.ErrAusente):
		return Ecossistema{Projecao: ecossistema.SemFonte(agora, "banco do ecossistema ausente")}
	case errors.Is(err, ecossistema.ErrSchema):
		return Ecossistema{Projecao: ecossistema.SemFonte(agora, "banco com versão desconhecida")}
	}
	return Ecossistema{Projecao: ecossistema.SemFonte(agora, "banco do ecossistema ilegível")}
}

// ColetarAmbiente coleta só o que não é trabalho: PRs e CI, serviços locais,
// worktrees e máquina. Não toca em delegate, ddb, tick, mural nem transcripts: no
// modo ecossistema, o trabalho vem da projeção e a fila antiga não é lida nem
// executada. caminho vazio deixa Eco nil.
func (c *Coletor) ColetarAmbiente(ctx context.Context, caminho string) Estado {
	c.descobrir(ctx)
	scripts := filepath.Join(c.Raiz, "shared", "mods", "control-panel", "scripts")
	cl := filepath.Join(scripts, "coleta.sh")
	var local, worktrees, maquina, prs string
	var wg sync.WaitGroup
	roda := func(dst *string, limite time.Duration, argv ...string) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if out, ok := c.rodar(ctx, limite, argv...); ok {
				*dst = out
			}
		}()
	}
	roda(&local, timeoutColetor, "bash", filepath.Join(scripts, "local.sh"))
	roda(&worktrees, timeoutColetor, "bash", cl, "worktrees")
	roda(&maquina, timeoutColetor, comandoMaquina(c.Raiz)...)
	if c.recursos.GH && c.autor != "" {
		roda(&prs, timeoutPRs, "gh", "api", "graphql", "-f", "query="+QueryDe(c.autor))
	}
	wg.Wait()
	var travados []Travado
	if prs != "" {
		travados = PRsDe([]byte(prs))
	}
	agora := time.Now()
	e := Estado{
		Worktrees: TSV(worktrees),
		Maquina:   TSV(maquina),
		Servicos:  TSV(local),
		Travados:  travados,
		Recursos:  c.recursos,
		At:        agora,
		Raiz:      c.Raiz,
		Faxina:    FaxinaDe(c.Raiz),
	}
	if caminho != "" {
		eco := LerEcossistema(ctx, caminho, agora)
		e.Eco = &eco
	}
	return e
}
