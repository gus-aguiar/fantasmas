# MVP do ecossistema — plano executivo

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development to implement this plan task-by-task.

**Goal:** Entregar um ciclo local utilizável de casos, entregas, fila, bots, tentativas, revisão e supervisão, consultável na TUI e no painel pela mesma projeção.

**Architecture:** Núcleo Go opcional em `internal/ecossistema`, independente da TUI. SQLite local por workspace, transação curta com snapshot consistente, eventos e recibos idempotentes; comandos explícitos são o único escritor. CLI separada `cmd/ecossistema` e servidor HTTP local de leitura; abrir telas nunca despacha trabalho.

**Tech Stack:** Go 1.22+, SQLite via `modernc.org/sqlite v1.29.10` (sem CGO), biblioteca padrão HTTP/templates, Bubble Tea e Lip Gloss existentes.

**Spec:** `docs/ecossistema/PROPOSTA.md`, seções 1–5. A autorização de implementação de 30/11/2026 substitui o gate antigo da proposta; os limites abaixo delimitam o MVP, não o roadmap inteiro.

## Global Constraints

- Tudo em português: identificadores, comentários e mensagens, seguindo o subrepo.
- Sem dados reais, credenciais, caminhos pessoais ou conteúdo de terceiros no repositório público. Exemplos inteiramente sintéticos.
- Sem merge, escrita remota, migração, cron, instalação ou chamada paga implícitos. Rotinas ficam declaradas e desabilitadas; nenhuma engine universal é prometida.
- Um escritor por entidade: o domínio novo não importa automaticamente nem escreve nas filas antigas. A seleção explícita do modo ecossistema substitui a leitura de trabalho antigo nas telas de trabalho; PRs, máquina, configurações e ferramentas permanecem disponíveis.
- Toda mutação exige command_id, autor e revisão global esperada; replay idêntico retorna recibo antes de CAS, payload/autoria diferente é conflito. Estado, evento e recibo são uma transação.
- Leitura/projeção não cria diretório, banco, arquivo, sessão ou chamada externa. Banco ausente é ausência de fonte, não estado verde.
- Dependência desconhecida, cancelada, cíclica ou condição não comprovada não libera trabalho. Ordem: prioridade decrescente, prazo conhecido primeiro/crescente, rank crescente, ID.
- Bot é papel durável; tentativa é efêmera. Revisor tem autoria real distinta do autor da entrega. Perfil declarado não equivale a perfil aplicado.
- Lease padrão de 5 minutos; claim CAS, capacidade global explícita, fence monotônico; lease expirado com efeito pendente exige reconciliação, nunca retry/spawn automático.
- Efeitos externos: intenção persistida antes, confirmação depois; erro ambíguo permanece pendente. Adapter desabilitado por padrão e execução só por comando explícito com confirmação. Nenhum comando de merge.
- Gates humanos e prova de escopo: relato de agente não satisfaz critério; merge é marco, não conclusão de entrega ou caso. Nosso/HM/Órgão/Cliente/Humano e comunicador CX são campos distintos.
- Testes apenas do escopo tocado, dados temporários e runners falsos. Testes/build/vet usam a fila global da máquina, um por vez, logs em arquivo e execução em background. Evidência inclui comando real e stdout bruto final; nunca inferir contagens de wrapper.
- Atualizar PATCH_NOTES.md nas mudanças percebidas por quem usa. Manter PR em rascunho; não alterar main, instalar binário estável nem operar outras frentes.

## Fronteira verificável

O MVP oferece ciclo manual completo e testável, não operação autônoma em produção: demanda sintética/revisada → caso/entrega/ações → seleção → claim → intenção/adapter → evidência → revisão independente → gate humano → marco. Oferece auditoria versionada de perfil e cenário comportamental determinístico com ferramentas falsas, lição deduplicada, supervisão manual com cooldown e escalada, rotinas declaradas sem scheduler. Tickets entram por JSON revisado, sem parser de relatório ou connector autenticado. O adapter Herdr tem fronteira real de comandos e reconciliação, mas não é acionado em testes/smoke nem migra sessões existentes. A retirada de produtores antigos e integrações autenticadas ficam para entrega posterior explicitamente autorizada.

## Review Focus

1. Dois processos disputando o mesmo banco: apenas um claim/command vence, sem perda de evento ou replay.
2. Crash entre intenção e spawn: nova tentativa não duplica execução e recuperação não inventa confirmação.
3. Observação de ticket fora de ordem e IDs iguais em portais distintos: espelhos e vínculos não regridem nem colidem.
4. Revisão antiga/perfil divergente/autor em outra sessão: não aprova nem despacha como se fosse independente/aplicado.
5. Tela estreita, fonte ausente ou antiga e strings HTML hostis: mostrar falta/data, preservar ferramentas e escapar conteúdo sem executar nada.

## Estrutura e interfaces

- `internal/ecossistema/tipos.go`: Estado durável e valores de domínio; `fila.go`: elegibilidade pura; `loja.go`: SQLite e protocolo de comandos; `comandos.go`: roteamento e validação.
- `execucao.go`, `adapter.go`: tentativas, fences, intenções e adapter explícito.
- `casos.go`, `workflow.go`, `qualidade.go`, `supervisao.go`: tickets/casos/entregas e gates, revisão de perfis e acompanhamento.
- `projecao.go`, `demo.go`: documento único de leitura e cenário sintético.
- `cmd/ecossistema/main.go`, `internal/ecossistema/http.go`, `painel.html`: CLI e painel GET-only local.
- `internal/dados/ecossistema.go`, `internal/ui/ecossistema.go`, pontos mínimos em `main.go` e UI atual: cliente TUI opt-in.

API compartilhada: `Abrir(caminho string) (*Loja,error)` cria explicitamente; `Ler(ctx,caminho) (Estado,error)` abre somente leitura, sem criar; `(*Loja).Fechar() error`; `(*Loja).Executar(ctx, Comando) (Recibo,error)`; `(*Loja).Estado(ctx) (Estado,error)`; `Proxima(Estado,bot,missao string,agora time.Time) (Escolha,error)`; `Projetar(Estado,agora time.Time) Projecao`; `Demo(agora time.Time) Estado`. Usar nomes JSON estáveis em português. `Comando` contém `ID, Autor string; Revisao int64; Tipo string; Dados json.RawMessage`; `Recibo` contém `Revisao int64; Resultado json.RawMessage`. Novos comandos são adicionados ao dispatcher comum, nunca ao consumidor.

### Task 1: Núcleo persistente e fila determinística

**Files:** criar `internal/ecossistema/{tipos,fila,loja,comandos}.go` e testes; modificar go.mod/go.sum.

**Interfaces:** produzir a API compartilhada acima (exceto Projetar/Demo), mapas de ações/bots/tentativas e demais entidades que as próximas fatias estendem. `Estado.Revisao` é a revisão global; entidades mutáveis preservam revisão própria. `Acao` tem ID, missão, pai, resumo, ator, comunicador, bot, condição/prova, dependências, prioridade, prazo, rank e estado. Não duplicar boolean ready com estado contraditório. `Bot` tem papel, identidade de autoria, missão/escopo, habilitação, perfil declarado/aplicado e capacidade. Usar estruturas concretas, sem JSON genérico como domínio.

- [ ] Escrever testes RED `TestOrdemElegibilidade` (prioridade/prazo/rank/ID, bot/escopo, humano condicional, dependência cancelada/desconhecida), `TestCiclo`, `TestComandoIdempotenteCAS` (replay após avanço; autor/payload diferente recusado), `TestTransacaoConcorrente`, `TestLeituraAusenteNaoCria`, `TestPersistenciaReabertura`.
- [ ] Rodar os testes focalizados pela fila global, registrar falha real antes da implementação.
- [ ] Implementar SQLite com tabela de snapshot versionado JSON, eventos append-only e recibos; toda validação e escrita dentro de transação serializada entre processos (BEGIN IMMEDIATE ou CAS SQL com retry limitado). Permissões diretório 0700/arquivo 0600, rollback integral em erro, schema versionado e erro claro para versão desconhecida. Snapshot é a fonte única, não cache concorrente. Comandos iniciais `bot.salvar`, `acao.salvar`; validar referências, estados, ciclos, escopo e proibir criação de claimed/done por salvar. Perfil aplicado não é editável por salvar.
- [ ] Rodar `GOTOOLCHAIN=local go test -p 2 ./internal/ecossistema -run 'Test(Ordem|Ciclo|Comando|Transacao|Leitura|Persistencia)' -count=1 -v` pela fila global e conferir stdout bruto.
- [ ] Commit explícito dos arquivos da fatia e relatório com RED/GREEN e SHA.

### Task 2: Tentativas, admissão e efeitos reconciliáveis

**Files:** criar `internal/ecossistema/{execucao,adapter}.go` e testes; estender tipos/dispatcher.

**Interfaces:** consumir Loja/Estado/Comando. Produzir comandos `perfil.aplicar`, `tentativa.claim`, `tentativa.renovar`, `tentativa.concluir`, `tentativa.expirar`, `efeito.preparar`, `efeito.confirmar`, `efeito.reconciliar`. `Adapter` expõe capacidades, revisão aplicada, `Iniciar(context.Context,PedidoExecucao)(ResultadoExecucao,error)` e `Consultar(context.Context,chave string)(ResultadoExecucao,error)`; `Despachar(ctx,loja,adapter,PedidoDespacho)` é explícito, não chamado por leitura. Runner externo injetável; nunca executar shell de string livre.

- [ ] Escrever RED `TestClaimConcorrente` (conexões separadas, um vencedor), `TestAdmissao` (bot/escopo/perfil/capacidade/revisão independente), `TestLeaseFence`, `TestEfeitoIncertoNaoRepete`, `TestAdapterHerdr` (fake runner, argumentos e falha ambígua). Claims usam relógio explícito nos dados, duração positiva limitada e identidade real do bot; revisão não aceita autor da entrega, ainda que outro bot/sessão.
- [ ] Rodar testes focalizados RED via fila e implementar lifecycle: lease vencido invalida fence; sem efeito volta à fila, com pendência espera reconciliação; resultado antigo é rejeitado. Conclusão exige evidência válida, não texto done. Aplicação de perfil grava revisão conferida pelo adapter, não só promessa declarativa. Herdr cria aba sem foco, usa ID de correlação rastreável e consulta por esse ID antes de nova tentativa. Adapter com efeito real exige habilitação e confirmação explícitas; capacidades/versão não observadas bloqueiam execução.
- [ ] Rodar `GOTOOLCHAIN=local go test -p 2 ./internal/ecossistema -run 'Test(Claim|Admissao|Lease|Efeito|Adapter)' -count=1 -v` via fila, conferir raw log, atualizar patch notes.
- [ ] Commit e relatório da fatia.

### Task 3: Casos, workflows, qualidade dos bots e supervisão

**Files:** criar `internal/ecossistema/{casos,workflow,qualidade,supervisao,projecao,demo}.go` e testes; estender tipos/dispatcher e patch notes.

**Interfaces:** produzir `Projetar`/`Demo` e comandos `ticket.importar`, `caso.agrupar`, `entrega.salvar`, `evidencia.registrar`, `criterio.atestar`, `entrega.marco`, `revisao.registrar`, `gate.decidir`, `caso.encerrar`, `perfil.propor`, `perfil.aprovar`, `avaliacao.registrar`, `licao.registrar`, `rotina.salvar`, `supervisao.verificar`, `resumo.publicar`. Projeção tem revisão/data, fontes, resumo ancorado/desatualizado, itens com ID/tipo/título/estado/quem age/próximo passo/causa/links/missão/empresa, atenção humana, andamento, espera, fila, resultados, bots/perfis, rotinas e sinais. Clientes não reclassificam domínio.

- [ ] RED `TestImportacaoRevisada` exige autoria/data/via manual_reviewed ou connector, portal+ticket, campos desconhecidos explícitos, observação velha não sobrescreve, mesma observação não duplica, vínculos só explícitos/atômicos. `TestWorkflowComProva` cobre entrega com implementação/revisão/gate humano, independência real, revisão presa ao HEAD, rank 4/escopo errado/antigo não satisfazem critérios, merge não fecha caso; agrupamento exige ateste+decisão e mantém tickets consultáveis.
- [ ] RED `TestQualidadeBots` cobre proposta mínima com causa/rollback/cenário, aprovação humana para perfil, aplicado divergente até confirmação do adapter, avaliação sintética antes/depois sem rede, lição dedup por evento e auditoria com prova. `TestSupervisaoCooldown` cobre alerta dedup/cooldown/escalada e silêncio sem novidade, espera externa legítima; rotina não pode ser habilitada/executada implicitamente.
- [ ] RED `TestProjecaoConsistente` cobre resumo velho, data da evidência, ausência/antiguidade da fonte, humano não pronto fora da atenção, claim expirado fora do andamento, zero mutações na leitura. Demo inclui os oito papéis como catálogo (não processos), um caso com dois tickets, uma entrega, revisão, espera externa, gate humano e divergência de perfil.
- [ ] Rodar RED, implementar contratos mínimos concretos e testar pela fila: `GOTOOLCHAIN=local go test -p 2 ./internal/ecossistema -run 'Test(Importacao|Workflow|Qualidade|Supervisao|Projecao)' -count=1 -v`.
- [ ] Commit e relatório incluindo fronteiras não implementadas; nenhuma escrita remota ou scheduler.

### Task 4: CLI operacional e painel de leitura

**Files:** criar `cmd/ecossistema/main.go`, testes CLI, `internal/ecossistema/{http.go,http_test.go,painel.html}`; README/PATCH_NOTES.

**Interfaces:** consumir API compartilhada e produzir `Handler(func(context.Context)(Projecao,error)) http.Handler` com `/`, `/api/projecao`, `/api/item?id=...` GET-only. CLI `ecossistema --banco <arquivo> init|comando|projecao|next|despachar|servir`; comando lê JSON limitado de stdin, next aceita bot/missão e não escreve; despachar usa `Despachar` da Task2, lê pedido limitado de stdin, exige `--habilitar-herdr` e `--confirmar` além de revisão/perfil/capacidade válidos, e não faz retry de efeito incerto. Testes de despacho CLI usam adapter injetado/falso, nunca Herdr real. `--demo` serve fixture sem banco. Servir só loopback validado, sem CORS e sem mutação HTTP. HTTP nunca divulga caminho do banco ou detalhes internos de erro.

- [ ] RED testes de CLI init/comando/replay/erro CAS/projeção sem criação, e HTTP status GET/HEAD/POST recusado, item inexistente, HTML escapado, CSP, erro genérico, método e caminho indevidos, binding não-loopback rejeitado.
- [ ] Implementar CLI utilizável e painel responsivo com título/revisão/data/fonte antiga; atenção/andamento/espera/fila/entregas/casos/bots e ferramentas de navegação (sem botões falsos ou links mutáveis). Clique aprofunda item, filtros missão/ator/empresa/papel quando cabíveis, resumo curto e evidências/links. Sem dependências JS externas. Strings remotas são texto, não innerHTML. Não publicar snapshot privado.
- [ ] Rodar `GOTOOLCHAIN=local go test -p 2 ./cmd/ecossistema ./internal/ecossistema -run 'Test(CLI|HTTP|Painel)' -count=1 -v` pela fila, e build focalizado do comando.
- [ ] Atualizar README com comandos copiáveis, contratos JSON sintéticos e limites explícitos; commit e relatório.

### Task 5: TUI cliente e prova integrada do MVP

**Files:** criar `internal/dados/ecossistema.go`, `internal/ui/ecossistema.go` e testes; modificar main.go/main_test.go, dados.Estado, UI em pontos mínimos e README/AGENTS/PATCH_NOTES conforme comportamento.

**Interfaces:** flags `--ecossistema <banco>` e `--demo-ecossistema` opt-in; coleta lê `Ler` + `Projetar` sem Abrir nem disparar runtime. Com modo novo, gavetas agora/missões exibem projeção e Enter detalhe útil de caso/entrega/ação/bot, não fila antiga; demais gavetas e paleta existentes funcionam. Falta de fonte claramente visível. Não criar uma segunda seleção mutável ou inferir status de sessão.

- [ ] RED testes de render/teclas com fixture compartilhada: mesma revisão/classificação do endpoint; detalhes com próximo ator e passo; strings longas/80x24; atenção condicional escondida; PRs/máquina/config e ctrl+p preservados; banco ausente não cria; modo antigo inalterado. Teste integrado do ciclo por comandos com reopen e duas projeções idênticas, sem rede/modelos.
- [ ] Implementar cliente e demo; rodar testes focalizados pela fila em `./internal/ui`, `./internal/dados`, pacote raiz e núcleo, usando regex dos testes tocados, nunca suíte inteira. Build dos dois binários em bin/ sem instalar.
- [ ] Conferir quadros reais de demo nas dimensões 120x38 e 80x24, detalhe e paleta; servir painel demo via heavy-run --service em porta livre e conferir navegador real desktop/mobile quando disponível. Se browser indisponível, registrar limite, não fingir captura. Provar JSON/HTML HTTP e ciclo CLI em HOME/store temporários.
- [ ] Atualizar docs que ficaram falsas: proposta agora aponta implementação/limites, AGENTS diferencia TUI leitora de runtime opcional. Commit, revisão ampla do diff completo, corrigir achados válidos, atualizar PR12 em rascunho e checks sem merge. Rodada de revisão externa só com código pronto, se política do repo a disponibilizar; não inventar sucesso/check ausente.

## Verificação do plano

Cobertura: fila/store (1); bots/tentativas/adapters (2); tickets/workflow/revisão/supervisão/rotinas/lições/projeção (3); CLI/painel (4); TUI e integração (5). A retirada de filas existentes, integrações autenticadas, avaliação paga, scheduler e produção estão explicitamente fora, não disfarçadas de prontas. Dependências são sequenciais; cada fatia tem teste e revisão próprios. A autorização vigente pede execução contínua até MVP, portanto não haverá novo gate de começar nem reescolha de linguagem.
