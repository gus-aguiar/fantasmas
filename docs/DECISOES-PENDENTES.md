# Decisões pendentes (Gustavo)

Registrado na noite de 2026-12-01 pelo agente noturno.

## 1. Merge dos PRs que você marcou "SEM AUTO MERGE"
Todos estão com o CI verde e sem conflito. Eles esperam só o seu merge, porque você disse "eu sou o gateway disso".
- **#9 feat: fila de decisões + feito hoje + lições.** Rebaseado na main de hoje; o conflito no PATCH_NOTES foi resolvido e as duas entradas ficaram. `go test ./...` passa.
- **#11 docs: STRATEGY.md (vision aprovado em 26/11).** Só docs.
- **#12 docs: ecossistema Go de filas e bots.** Só docs, é uma proposta.

## 2. Issue #5: trocar o polling por eventos (fsnotify)
É uma mudança grande (G) de arquitetura na coleta. Precisa do seu OK no desenho antes de alguém implementar.

## 3. Deploy
O fantasmas é uma TUI local, sem VPS. Hoje o "deploy" é o `setup.sh` ou a atualização pelo `scripts/fantasmas.sh`. Se quiser binário publicado (GitHub Release via goreleaser), diga.
