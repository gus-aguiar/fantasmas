# fantasmas

Painel de terminal para acompanhar, numa janela só, o trabalho dos agentes de um workspace de orquestração (a pasta com `.delegate/`, `shared/` e `scripts/`, indicada por `--raiz` ou `FANTASMAS_RAIZ`). Ele mostra:

- as **missões**;
- as **sidequests** de cada missão;
- os **fantasminhas** (agentes que executam as tasks);
- as **perguntas** que esperam você;
- os **PRs** com o CI;
- os serviços locais e a máquina.

O comando se chama `gengar`.

O que mudou em cada versão está em [PATCH_NOTES.md](PATCH_NOTES.md).

## Instalar

Pré-requisitos:
- Linux ou macOS (no Windows, use o WSL);
- o workspace clonado;
- `gh` logado;
- `herdr` no PATH.

```bash
git clone git@github.com:gus-aguiar/fantasmas.git <workspace>/shared/tui/fantasmas
cd <workspace>/shared/tui/fantasmas && ./setup.sh
```

O `setup.sh` faz quatro coisas, e pode ser rodado de novo sem problema:
1. instala o Go, se faltar;
2. compila o binário;
3. cria o comando `gengar` em `~/.local/bin`;
4. descobre onde está o seu workspace.

## Usar

```bash
gengar                          # abre o painel
FANTASMAS_FONTE=ddb gengar      # liga missões e sidequests (recomendado)
```

Toda vez que abre pelo `scripts/fantasmas.sh` do workspace, o `gengar` se atualiza antes: avança a `main` do workspace, ressincroniza as skills e traz a versão nova deste repo. Ele nunca sobrescreve trabalho local; para desligar, use `GENGAR_ATUALIZAR=off`.

Terminal sem suporte a imagem (ex.: Windows Terminal): o gengar aparece desenhado com caracteres; para forçar, `FANTASMAS_IMAGEM=celulas`.

### Variáveis de organização

Todas opcionais; podem ir no shell ou em `~/.config/fantasmas/ajustes.json` (`{"env": {...}}`).

| Variável | Padrão | O que faz |
|---|---|---|
| `FANTASMAS_GH_ORG` | vazio (qualquer repo) | limita a gaveta PRs aos PRs seus nessa organização do GitHub (`org:<valor>`) |
| `FANTASMAS_REPO_PREFIXO` | vazio (nome inteiro) | prefixo tirado do nome do repo na gaveta PRs (ex.: `Acme` mostra `AcmeWebApp` como `WebApp`) |
| `FANTASMAS_CMD_EXTRA` | vazio (sem comando) | comando extra da paleta, entre Fechar o dia e Faxina: `Rótulo\|workspace do Herdr\|/prompt\|prefixo da aba\|descrição` (rótulo e prompt obrigatórios) |

As teclas que mais importam estão abaixo. A lista completa abre com `?`.

| Tecla | Faz |
|---|---|
| `1`–`5` ou `← →` | troca de aba (barra no rodapé): `1` agora (abre aqui), `2` missões, `3` PRs, `4` máquina, `5` configurações |
| `↑ ↓` e `enter` | escolhe e abre/responde; numa missão, abre as sidequests e as decisões |
| `ctrl+p` ou `b` | abre a paleta de comandos (Abrir o dia, Planejar o dia, Fechar o dia, o comando extra se configurado, Faxina agora, Esvaziar swap): `1`–`6` ou `enter`, duas vezes, dispara; `esc` fecha |
| `?` | ajuda curta com a navegação; os atalhos de cada item aparecem à direita da linha selecionada |
| `m` | abre uma missão nova (enter 2× confirma) |
| `n` / `N` | lança uma sidequest (`N` abre também um gengar dedicado) |
| `v` | veta uma decisão que o sistema tomou sozinho (enter 2× confirma) |
| `g` | vai para a aba do agente no Herdr (na paleta, para a aba do comando disparado) |
| `r` / `q` | atualiza agora / sai |

## Comandos (gaveta 5)

`/dia abrir`, `/plano-dia` e `/dia fechar` abrem uma aba nova no workspace do Herdr chamado **GENGAR**; o comando extra (`FANTASMAS_CMD_EXTRA`, abaixo), no workspace que ele indicar. A aba nasce na raiz do workspace com o `claude` já rodando o comando e se chama `dia-MMDD-HHMM`, `plano-MMDD-HHMM` ou `<prefixo>-MMDD-HHMM`. Cada disparo mostra há quanto tempo roda, e `g` leva até a aba. **Faxina agora** roda `scripts/delegate/faxina.py rodar --uma-vez` em segundo plano, sem aba, e mostra "N ações · ~X MB" por 2 min. **Esvaziar swap** abre uma aba no workspace onde a TUI está (`HERDR_WORKSPACE_ID`, senão GENGAR) com `sudo swapoff -a && sudo swapon -a && free -h`, onde você digita a senha; só dispara se a RAM disponível passar do swap usado + 2 GB (senão pede a Faxina antes) e fica cinza com o swap vazio (< 100 MB). Os ajustes (tema, figura e variáveis) e as ações Reconectar MCPs e Atualizar app (`enter 2×`) ficam na gaveta `5`.

## Missões e sidequests

- **Missão** é para o que é direto. Cada missão é uma workspace do Herdr com um gengar coordenador, os cards do Jira e um objetivo. Na gaveta `2`, cada missão é uma carta enxuta; `enter` abre as sidequests e as decisões dela.
- **Sidequest** é para o que tem vários passos encadeados, como implementar → homologar → pronto, ou um bugfix. Na carta, cada sidequest aparece como uma linha com um bloco por etapa:
  - verde: feita;
  - azul: rodando;
  - âmbar: espera você;
  - coral: falhou;
  - cinza: ainda não começou.
- **Onde a sidequest nasce:** com uma missão em foco, ela nasce dentro dessa missão. Sem foco, nasce **solta** e fica na seção "SIDEQUESTS SOLTAS" até acabar.
- **Pronto** quer dizer PR aprovado pelo bot e homologação no mesmo commit.
- **Autonomia:** tarefas simples passam pela "pista rápida" e aprovam o plano sozinhas. Tudo o que o sistema decide sozinho aparece em "Decisões que tomei por você", com a opção de vetar. **O merge é sempre seu:** a TUI nunca libera o merge.

### Disparar uma sidequest

1. Abra o `gengar` com `FANTASMAS_FONTE=ddb`.
2. Escolha onde ela nasce: aperte `enter` numa missão para focar nela, ou não foque nada para ela nascer solta.
3. Aperte `n`, escolha o fluxo (`implementar`, `implementar-homologar` ou `bugfix`), preencha o card e os repos e confirme.
4. A TUI só mostra o que *seria* lançado. Para lançar de verdade, rode na raiz do workspace:
   `DDB_TICK=on python3 scripts/delegate/ddb.py tick --executar`

## Ecossistema local (MVP opt-in)

O comando separado `ecossistema` opera o núcleo Go. Ele não importa a fila ddb, não liga cron e não instala bots. O painel HTTP é **somente leitura**; nenhuma abertura de tela dispara execução. Os fluxos antigos acima continuam separados.

```bash
GOTOOLCHAIN=local go build -o bin/ecossistema ./cmd/ecossistema
# Demo sintética, sem banco ou agente:
bin/ecossistema --demo projecao
bin/ecossistema --demo --endereco 127.0.0.1:7482 servir
# Banco novo numa pasta privada (0700; arquivo 0600):
bin/ecossistema --banco ./dados-privados/estado.db --autor pessoa-exemplo --confirmar init
```

Não coloque o banco no git. `init` é o único comando que cria o arquivo. Versões antigas são recusadas sem migração automática. O limite inicial é uma tentativa viva global; `politica.definir` altera esse teto por decisão humana versionada, nunca por um número arbitrário em cada claim.

Flags vêm **antes** do subcomando. Uma mutação exige `--autor` e `--confirmar`; o autor do JSON tem que ser igual ao da flag. Exemplo inteiramente sintético:

```bash
printf '%s\n' '{"id":"acao-exemplo-1","autor":"pessoa-exemplo","revisao":0,"tipo":"acao.salvar","dados":{"id":"acao-exemplo","resumo":"Conferir resultado fictício","ator":"humano"}}' | bin/ecossistema --banco ./dados-privados/estado.db --autor pessoa-exemplo --confirmar comando
bin/ecossistema --banco ./dados-privados/estado.db projecao
bin/ecossistema --banco ./dados-privados/estado.db next
```

`revisao` é a revisão global esperada; entidades levam também a própria revisão nos dados quando aplicável. Repetir o mesmo envelope devolve o recibo original, mesmo depois de avançar a loja. Mudar conteúdo/autor/revisão usando o mesmo ID é conflito. Entrada limitada a 1 MiB e um único objeto JSON. Nos comandos com `agora`, a CLI usa o relógio do host na primeira aplicação; o recibo conserva o envelope original, portanto o replay não muda com a passagem do tempo. Datas históricas da evidência não são rejuvenescidas.

Decisões (`gate.decidir`, `perfil.aprovar`, `caso.agrupar`, `caso.encerrar`, `politica.definir`, `efeito.reconciliar` com `encerramento`) exigem ainda `--ateste-humano pessoa-exemplo`, igual a `autor` e a `dados.humano`. Isso é **ateste auditável, não login/autenticação**; não oferece isolamento contra outro processo com acesso local ao mesmo usuário/banco.

Para aumentar o teto depois do exemplo acima (revisão global 1 e política 0):

```bash
printf '%s\n' '{"id":"politica-exemplo-1","autor":"pessoa-exemplo","revisao":1,"tipo":"politica.definir","dados":{"capacidade_global":2,"revisao":0,"humano":"pessoa-exemplo"}}' | bin/ecossistema --banco ./dados-privados/estado.db --autor pessoa-exemplo --ateste-humano pessoa-exemplo --confirmar comando
```

### Leitura, painel e execução

- `projecao`: JSON único com revisão, datas, fontes e estados calculados. Banco ausente aparece como fonte ausente, sem criar arquivo.
- `--bot bot-exemplo next`, com `--missao` opcional: só escolhe e explica, não faz claim nem spawn. Sem bot, seleciona atenção humana.
- `servir`: `/` com filtros e detalhe, `/api/projecao` e `/api/item?id=tipo:id`. Somente GET/HEAD e loopback (`127.0.0.1`, `localhost`, `[::1]`); sem CORS, comandos HTTP ou dependências externas.
- `perfil-conferir`: lê um `PedidoPerfil` JSON de stdin e chama `AplicarPerfil`; `despachar` lê `PedidoDespacho` e exige `--habilitar-herdr --confirmar`; `reconciliar` consulta o adapter por chave e nunca inicia. Todos exigem autor explícito e banco existente. A CLI injeta o relógio do host antes e depois das consultas.
- **Limite atual:** o Herdr não expõe perfil aplicado e não há verificador concreto instalado por esta entrega. Sem ele, a conferência/despacho ficam bloqueados. A CLI não aceita JSON que finja selo aplicado e não ecoa o declarado como prova. Testes do ciclo usam adapter falso explícito; não são prova de agente real rodando.
- Uma execução incerta permanece em reconciliação; o comando de domínio `efeito.reconciliar` permite registrar prova manual de encerramento definitivo, e isso é decisão de pessoa: exige `--ateste-humano` igual ao autor e a `dados.humano` (um bot não libera a própria ação presa). Ausência de aba ou lease vencido não são prova suficiente. Veja os campos e limites em [EXECUCAO.md](docs/ecossistema/EXECUCAO.md).

### Ver no gengar (opt-in)

```bash
gengar --demo-ecossistema                     # dados sintéticos, nada é coletado
gengar --ecossistema ./dados-privados/estado.db   # lê a projeção do banco, só leitura
```

Nas gavetas `1 agora` e `2 missões`, o gengar mostra a mesma projeção do painel (`enter` abre o detalhe, `esc` volta). A coleta lê só PRs, serviços, worktrees e máquina: **não lê nem executa a fila antiga**, e banco ausente aparece como fonte ausente. O gengar continua sendo só leitor; para mudar algo, use o comando `ecossistema`.

Contratos de tickets, casos, entregas, gates, propostas e lições: [DOMINIO.md](docs/ecossistema/DOMINIO.md). Rotinas continuam desabilitadas; merge e produção não são ações deste comando.

## Contribuir

- Leia o [AGENTS.md](AGENTS.md): ele tem a arquitetura, as convenções e as armadilhas.
- Testes: `GOTOOLCHAIN=local go test ./...`.
- **Toda mudança que alguém percebe usando entra no [PATCH_NOTES.md](PATCH_NOTES.md), no mesmo commit.**
