# Patch notes

O que mudou no `gengar` (TUI fantasmas) e no fluxo de missões e sidequests do workspace. A versão mais nova fica no topo.
Cada entrada diz o que muda para quem usa; os detalhes técnicos ficam no histórico do git.

## 2026-12-01 · Ecossistema: ajustes da revisão final

**Muda**
- Ação nova não entra mais por uma entrega cujos casos estão todos encerrados ou agrupados.
- O encerramento que libera uma ação presa precisa ter data coerente: nem antes da intenção do efeito, nem no futuro.
- O despacho não diz "confirmado" quando a gravação do resultado falhou; o efeito segue preparado e a saída diz isso.
- Uma entrega passa a declarar qual ação a implementa (`implementacao`), e só o parecer da revisão dessa ação vale para a entrega inteira.
- Prova de ambiente ou empresa sem HEAD deixa de valer quando o HEAD da entrega muda, e falha sem HEAD derruba a prova do critério de HEAD.
- `.gitignore` passa a cobrir `*.db`, `*.db-wal`, `*.db-shm` e `dados-privados/`.

## 2026-12-01 · Ecossistema: o gengar lê a projeção

**Novo**
- **Modo ecossistema no gengar, opt-in**: `gengar --ecossistema <banco>` mostra, nas gavetas `1 agora` e `2 missões`, a mesma projeção do painel web: resumo com data, estado de cada fonte, o que precisa de você, andamento, espera, fila, triagem e resultados; em missões, casos, entregas, tickets, bots, sinais e rotinas. Cada item diz quem age e qual é o próximo passo; `enter` abre o detalhe (causa, ligações, critérios e provas) e `esc` volta. Banco ausente, antigo ou ilegível aparece como fonte ausente, nunca como “nada pedindo você”.
- **`gengar --demo-ecossistema`** mostra o modo com dados inteiramente sintéticos, sem coletar nada real; `--item <chave>` abre um detalhe no quadro único.

**Muda**
- No modo ecossistema, PRs, máquina, configurações e a paleta `ctrl+p` seguem iguais. A coleta lê só o ambiente (PRs, serviços, worktrees, máquina) e **não lê nem executa a fila antiga** (delegate, ddb, mural, transcripts). As teclas `n`, `N`, `e`, `m` e `v` ficam sem efeito nesse modo. Sem a flag, nada muda.
- A leitura do banco é só leitura: não cria arquivo, não abre para escrita e não dispara agente, modelo nem comunicação.

## 2026-11-30 · Ecossistema: CLI e painel local

**Novo**
- **Comando separado `ecossistema`** para inicializar uma loja privada, enviar comandos com autor/versão/confirmação, consultar a próxima ação e ler a projeção. A leitura não cria banco nem dispara agente; o replay preserva o recibo mesmo com o relógio do host atualizado.
- **Painel web local, somente leitura**, com revisão e data das fontes, filtros e detalhes de casos, entregas, ações e bots. HTTP não aceita comandos, não expõe o banco e só escuta em loopback. Demonstração inteiramente sintética disponível com `--demo`.
- **Capacidade global persistida**, inicialmente uma tentativa viva. Alteração exige decisão humana versionada; cada claim não escolhe seu próprio teto. Schema 4 sem migração automática. Despacho Herdr continua bloqueado sem verificador concreto de perfil, e o painel não ativa cron ou modelos.

## 2026-11-30 · Ecossistema: casos, gates e qualidade dos bots (núcleo)

**Novo**
- **Casos, entregas e gates no núcleo do ecossistema**, ainda sem tela: tickets entram só revisados (por pessoa ou conector) e viram casos; uma entrega tem critérios que só são atendidos com prova do mesmo HEAD, ambiente ou empresa, nunca por relato do agente; a aprovação é de uma pessoa, sobre o HEAD revisado por autoria diferente. Merge é só um marco: não conclui entrega nem encerra caso.
- **Leitura única** para as próximas telas: atenção humana, andamento, espera, fila, triagem e resultados já classificados, com fonte antiga ou ausente e resumo desatualizado à vista. Trabalho sem bot aparece na triagem em vez de sumir.
- **Supervisão e rotinas**: alertas sem repetição (novo aviso só após 30 min, escala no terceiro). Rotinas ficam declaradas e desligadas; nada é agendado.

**Muda**
- **Perfil de bot só muda com aprovação de uma pessoa**: depois de criado, mudar perfil, identidade, escopo ou capacidade exige proposta com causa, rollback e cenários, avaliação sintética executada pelo motor e aprovação humana. Salvar o bot direto só o desabilita. Trocar a identidade com trabalho em curso é recusado.
- **Condição e dependência de uma ação não saem mais por edição**; a prova da condição tem comando próprio e não aceita relato.
- **O arquivo do ecossistema passa ao schema 3**; arquivo do schema anterior é recusado, sem migração automática. Detalhes em `docs/ecossistema/DOMINIO.md`.

**Corrige**
- **Parecer só por quem revisou**, sem um executor ou coordenador aprovar em nome do revisor; ateste humano não aceita identidade de bot. Casos encerrados ou agrupados não recebem ações novas, e o HEAD de uma entrega com gate aprovado não muda por edição.
- **Avaliação sintética mostra seus limites:** fila e claim usam a política de ferramentas requeridas; alterações de política precisam de cenário que distinga antes/depois. Instruções e modelo não ganham selo verde sem serem observados: a aprovação exige reconhecer explicitamente esse limite.
- **Bot sem ferramentas pode ser reabilitado pelo fluxo protegido:** o cenário explícito de ação sem requisito observa habilitação e escopo, sem autorizar ferramentas que o perfil não permite.

## 2026-11-30 · Ecossistema: tentativas e efeitos (núcleo)

**Novo**
- **Núcleo de execução do ecossistema**, ainda sem tela: um bot só pega uma ação com o perfil conferido no adapter nos últimos 5 minutos (ateste manual não vale), dentro da capacidade, e revisão só por autoria diferente de quem entregou, no mesmo HEAD. Trabalho com prazo vencido volta à fila; se houve um disparo externo, confirmado ou não, a ação fica presa até alguém conferir que a execução antiga acabou, e nunca é disparada de novo sozinha. Nada roda automaticamente: o disparo exige habilitar e confirmar, e o adapter do Herdr nasce desligado. Detalhes em `docs/ecossistema/EXECUCAO.md`.

## 2026-11-25 · Demonstração no painel interativo

**Corrige**
- **`gengar --demo` (e `--demo-verde`) agora abre o painel interativo com o estado de demonstração.** Antes, a flag só valia com `--uma-vez`; sem ela o painel fazia a coleta real e aparecia vazio fora de um workspace configurado.

**Muda**
- **Textos neutros:** o README, a ajuda das flags e as configurações falam em "workspace" (a raiz em `--raiz` / `FANTASMAS_RAIZ`) em vez do nome de um workspace específico. No detalhe do PR, o rótulo da revisão automática passa a ser "revisão". O funcionamento não muda: a raiz continua sendo reconhecida pelos mesmos scripts e o JSON de merge continua com a mesma chave.

## 2026-11-09 · Planejar o dia na paleta

**Novo**
- **Planejar o dia (`2` na paleta):** abre uma aba nova no workspace GENGAR rodando `/plano-dia`, que monta o plano do dia em blocos, no Notion e no painel. Funciona como Abrir o dia: `enter` 2× confirma, mostra "rodando há N min" e `g` leva até a aba.

**Muda**
- Os atalhos da paleta seguem a nova ordem: Abrir o dia `1`, Planejar o dia `2`, Fechar o dia `3`, comando extra `4`, Faxina agora `5`, Esvaziar swap `6`.

## 2026-11-06 · Faxina e swap na paleta

**Novo**
- **Faxina agora (`4` na paleta):** roda a faxina na hora, em segundo plano: fecha fantasminhas encerrados, serviços e daemons ociosos. Mostra "rodando…" e, ao terminar, "N ações · ~X MB" por 2 minutos.
- **Esvaziar swap (`5` na paleta):** abre uma aba no seu workspace do Herdr que devolve o swap para a RAM; você digita a senha do sudo lá. Só deixa rodar quando há RAM livre de sobra (senão pede a Faxina antes) e fica cinza quando o swap já está vazio.

## 2026-11-06 · Faxina de memória

**Muda**
- **Faxina na gaveta 4:** a máquina mostra "Faxina: HH:MM · N ações · ~X MB liberados", a última rodada da faxina automática do workspace (serviços esquecidos, daemons Gradle/Kotlin ociosos e fantasminhas done). A lista das ações fica no painel do delegate.

## 2026-11-06 · Paleta enxuta

**Muda**
- **Paleta só com o que você usa:** Abrir o dia, Fechar o dia e o relatório de saúde. Sem busca e sem grupos; `1`–`3` disparam (aperte duas vezes, como o `enter`). O DayDreaming saiu (o `/dia` já o atualiza).
- **Paleta limpa:** borda roxa arredondada, cada comando com o número e, embaixo, o que ele faz; um ponto colorido aparece quando ele está rodando.
- **Reconectar MCPs e Atualizar app foram para a gaveta 5,** na seção "AÇÕES", com `enter 2×`.
- **Atalhos onde você usa:** a linha selecionada mostra à direita, em cinza, o que dá para fazer nela ("enter responder · g ir à aba · o abrir", "g ir à aba", "R 2× retoma", "enter detalhes · g aba", "o abrir", "enter expande"). Sai o "R 2× retoma caído" do título de PARADOS e os botões "ir à aba →"/"abrir ↗" das listas (no detalhe continuam).
- **`?` enxuto:** só navegação, `ctrl+p`, `r` e `q`.

## 2026-11-06 · Visual

**Corrigido**
- A gaveta de missões (e qualquer outra) não fica mais em branco quando o que um fantasminha está fazendo traz quebra de linha (ex.: texto de IA de várias linhas no comentário do Jira).

**Muda**
- **Abas no rodapé, atalhos só no `?`:** a barra "1 Agora · 2 Missões · 3 PRs · 4 Máquina · 5 Config" volta para a última linha da tela, centralizada (com "? ajuda" em cinza à direita quando cabe); somem a linha de atalhos do topo e o rodapé de atalhos. `?` lista tudo, inclusive `ctrl+p`/`b`.
- **O topo voltou a respirar:** o gengar aparece em tamanho cheio à esquerda e, ao lado, "fantasmas ↻ atualizado HH:MM", o resumo ("1 precisa de você · 2 trabalhando", só o que é maior que zero) e o alerta da máquina quando há. Em janela com menos de 30 linhas o gengar some e o topo fica numa linha.
- **O gengar só se mexe quando algum fantasminha está trabalhando;** com tudo parado, ele fica quieto.
- **Paleta de comandos no lugar do painel lateral:** `ctrl+p` (ou `b`, como antes) abre uma caixa no centro da tela, com o resto esmaecido atrás. Digite para buscar; os comandos vêm agrupados (DIA: Abrir o dia, Fechar o dia · SAÚDE: Relatório de saúde · SISTEMA: DayDreaming, Reconectar MCPs, Atualizar app), com o estado à direita ("rodando há 4 min"). `enter 2×` executa, `g` vai à aba do disparo e `esc` fecha. Com a busca vazia, `b` também fecha.
- **Menos enfeite, mais leitura:** seções com cabeçalho cinza em caixa alta e contador ("ESPERANDO VOCÊ 1", "TRAVADOS 1", "TRABALHANDO 2", "PARADOS 1"); a cor aparece só para estado e foco.
- **Listas em colunas:** glifo de estado colorido (▲ pede você, ● trabalhando, ◌ parado, ✗ travado ou caído), o título na cor normal e os detalhes em cinza à direita, cortados com "…".
- **Acompanhando e antigos recolhidos numa linha só** ("▸ Acompanhando 3   ▸ Antigos 8"); `enter` (ou `a`) abre os dois.

## 2026-11-06 · Painel de botões

**Muda**
- **Os comandos saem da gaveta `5` para o painel lateral de botões**, que abre e fecha com `b` em qualquer gaveta (`esc` também fecha). Ele aparece à direita, por cima da lista, sem trocar de gaveta; em janela estreita ocupa a tela toda. Dentro: `/dia abrir`, `/dia fechar`, o relatório de saúde, DayDreaming, reconectar MCPs e atualizar app, com `↑ ↓`, `enter 2×` para disparar, "rodando há N min" e `g` para ir à aba. O rodapé mostra a dica `b botões`.
- **A gaveta `5` volta a ser configurações**, só com os ajustes (tema, figura e variáveis). `--gaveta configuracoes` abre nela, e `--gaveta comandos` segue valendo como apelido.

## 2026-11-06 · Cinco gavetas e comandos

**Muda**
- **As gavetas passam de 8 para 5**, nas teclas `1` a `5` (e `← →`): `1` agora, `2` missões, `3` PRs, `4` máquina, `5` comandos. O app abre sempre no agora, mesmo com `FANTASMAS_FONTE=ddb`. `?` mostra todas as teclas.
- **Agora** junta o que era "agora" e "fantasminhas": "precisa de você" é uma lista só, com o selo `decisão` ou `liberação`; abaixo ficam os travados e os fantasminhas trabalhando, parados e caídos recentes.
- **Missões** mostram cartas enxutas: nome, ▲ suas, o que o gengar faz agora e PR vermelho. `enter` abre a missão com cards, contagens, sidequests e decisões (veto incluso); `enter` de novo recolhe. Antes, `enter` levava à gaveta agora.
- **Máquina** junta máquina, ambiente e worktrees. Com tudo verde, fica numa linha que abre com `enter`; com alerta, já abre inteira.
- **PRs:** a linha dos rascunhos ocultos agora abre com `enter` (o `d` segue valendo).
- **Topo numa linha:** `▲ N suas · ● N trabalhando`, mais o alerta da máquina só quando existe. O gengar do topo tem no máximo 4 linhas e some em janela com menos de 30 linhas.
- `--gaveta` aceita os nomes novos (`agora missoes prs maquina comandos`); os antigos (`crew`, `ambiente`, `worktrees`, `configuracoes`) continuam valendo.

**Novo**
- **Gaveta comandos (`5`):** `/dia abrir` e `/dia fechar` abrem uma aba nova no workspace GENGAR do Herdr, e o relatório de saúde no workspace dele, já rodando o `claude` com o comando, na raiz do workspace. Cada um pede `enter 2×`, mostra "rodando há N min" e `g` vai até a aba. DayDreaming, reconectar MCPs e atualizar app também estão lá, e os ajustes (tema, figura, variáveis) ficam no fim.

**Sai**
- As dicas do topo e o rodapé de dicas das missões (a ajuda `?` cobre).
- Contadores zerados, como o "fantasminhas (0)" que contradizia a lista.
- A sublista de sessões do "reconectar MCPs": fica só o resumo da última rodada.
- Caídos de mais de um dia saem do destaque e vão para "antigos", a um `enter`.
- A tecla `0` (missões agora é `2`; `esc` tira o foco da missão).

## 2026-11-04 · Missões e sidequests

**Novo**
- **Missões substituem os pipes.**
  - A gaveta `0` é a das missões. Cada missão aparece como uma carta, com objetivo, cards, coordenador e contagens.
  - Os pipes agora se chamam **sidequests** e aparecem dentro da carta da missão, com um bloco colorido por etapa.
  - A gaveta `pipes` deixou de existir.
- **Sidequests soltas.**
  - Lançada sem missão em foco, a sidequest fica na seção "SIDEQUESTS SOLTAS" até acabar.
  - Com uma missão em foco, `n` lança dentro dela a partir de qualquer gaveta.
- **`m` abre uma missão nova** direto da TUI (enter 2× confirma).
- **"Decisões que tomei por você":** cada missão lista o que o sistema decidiu sozinho, com `v` para vetar (enter 2× confirma).
- **Pista rápida:** tarefa simples aprova o próprio plano sem esperar ninguém. Liberar o merge continua sempre com você.
- **Etapa `pronto`:** uma sidequest só termina com o PR aprovado pelo bot e a homologação feita no mesmo commit.
- **Atualização automática:** pelo `scripts/fantasmas.sh`, o `gengar` atualiza o workspace, as skills e este repo antes de abrir. `GENGAR_ATUALIZAR=off` desliga.
- **README e patch notes** neste repositório.

**Mudou**
- Teclas das gavetas: `0` missões, `1` agora, `2` fantasminhas, `3` PRs, `4` ambiente, `5` máquina, `6` worktrees, `7` configurações.
- O painel web do delegate mostra as mesmas missões, as sidequests em blocos e as decisões.

**Corrigido**
- O gengar não pisca mais no Herdr, nem o cursor e o mouse junto com ele, e continua animado. No Windows ou em terminal sem suporte a imagem, ele aparece desenhado com caracteres em vez de uma linha piscando.

## 2026-11-03 · Configurações e máquina

- **Aba configurações:** tema, figura do topo e variáveis `FANTASMAS_*` com o valor que vale agora. O valor que você define nunca aparece na tela.
- **Figuras do topo:** gengar, lapras e entei. Para usar uma figura sua, ponha o arquivo em `~/.config/fantasmas/figuras/`.
- **Gaveta máquina:** memória, swap, disco e pressão, lidos de qualquer pasta.
- **Gaveta worktrees.** PRs e CI ficam numa aba só.
- **`setup.sh`** instala o Go, compila, cria o comando `gengar` e acha o seu workspace.
- **Botões DayDreaming e "reconectar MCPs"** foram para a aba configurações.
- **Orca:** o gengar animado agora aparece no terminal do Orca.

## 2026-10-30 · Ver sem entrar

- **Linha viva por fantasminha:** o que ele está fazendo agora, o contexto usado e há quanto tempo.
- **Raias do "agora":** precisa de você, trabalhando e parados.
- **CI enxuto:** uma linha por PR, com os verdes resumidos numa linha só.
- **Mural** no topo, com os avisos entre os gengars.
- **Modo `ddb`** (`FANTASMAS_FONTE=ddb`): responder, arquivar e retomar um fantasminha caído (`R 2×`).
- **Botão atualizar** (`U 2×`): puxa, recompila e reabre o app.

## 2026-10-26 · Primeira versão

- Import inicial da TUI em Go (Bubble Tea + Lip Gloss), com a paleta roxa e o modo de quadro único (`--uma-vez`) para testes visuais.
