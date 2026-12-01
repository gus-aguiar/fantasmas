# Ecossistema dos fantasmas

**Estado:** MVP implementado em 30/11 e 01/12/2026 nesta frente independente da prévia experimental (núcleo, execução protegida, casos e gates, CLI, painel local e gengar em modo opt-in), em revisão. Go e o conjunto de práticas dos bots foram escolhidos, preservando gengar, haunter e fantasminha. O [plano executivo](MVP.md) delimita as fatias, testes e capacidades locais; autorização de implementação não autoriza instalação, migração, merge ou ativação de rotinas.

## Intenção

### Objetivo

Substituir a fila centrada em sessões por uma operação de entregas e casos: prioridades, próximo passo, responsáveis, execução, revisão, supervisão e aprendizado. TUI e painel respondem “como estamos com tudo agora?” e permitem aprofundar sem obrigar a pessoa a procurar executores em terminais.

### Quem usa

A pessoa conversa com o gengar e, quando necessário, com um haunter. Os bots são papéis duráveis; os fantasminhas são sessões temporárias que executam ações. Operação, suporte, desenvolvimento e revisão compartilham identidades de trabalho, não a mesma conversa.

### Restrições

- Modelo inspirado no tt, adaptado em Go; não instalar seu perfil pessoal nem portar Rust linha a linha.
- Sem dados de cliente, credenciais, caminhos pessoais ou rotinas específicas de uma organização no produto público.
- Não importar instruções, scripts ou política de autonomia de outro projeto como autoridade. Sem copiar código/textos sem verificar licença/permissão.
- Humano é o gateway do merge; revisão, testes e homologação preparam a decisão, não a substituem.
- Abrir TUI/painel não dispara modelo, execução, reconciliação mutável ou comunicação externa.
- Arte e personalidade atuais não são removidas por esta proposta. Arte de terceiros no produto padrão continua assunto separado.
- Nenhuma rotina, watcher com efeito, assinatura paga, integração ou migração é ativada neste PR.

### Critérios de pronto da proposta

1. Definir fila, papéis, supervisão, revisão dos bots, rotinas, workflows, adapters e duas superfícies como partes da mesma arquitetura.
2. Distinguir capacidades implementadas na referência de convenções/instruções e de funcionalidades ainda a construir aqui.
3. Estabelecer etapas verificáveis, gates humanos e retorno seguro, sem eternizar duas filas concorrentes.
4. Identificar explicitamente a ampliação de escopo: o fantasmas atual é leitor/TUI; um runtime opcional precisa de limite e visão aprovados antes de implementar.

## Decisão de arquitetura proposta

Um **núcleo operacional Go**, separado da apresentação, com CLI/API de comandos e projeção de leitura. TUI, painel e adaptadores são clientes. O núcleo pode morar neste repositório em pacote/comando separado, mas a TUI não ganha um scheduler oculto nem estado próprio de trabalho.

Persistência recomendada: SQLite local, por workspace, com transações e eventos. Não misturar dados de vários usuários ou workspaces. O local exato, o driver e o protocolo de serviço são decisões da primeira fatia técnica. Não iniciar um daemon só porque uma tela foi aberta.

```text
Fontes: demanda manual · ticket · card · eventos de revisão/execução
                              ↓
                 Casos / entregas / ações / decisões
                              ↓
          Fila determinística + comandos versionados + histórico
                 ↙                    ↘
     Runtime opcional                 Projeção de leitura
     bots / tentativas                TUI + painel + resumo do gengar
     adapters / admissão               mesma revisão e datas das fontes
```

## 1. Identidade do trabalho e fila

- **Caso:** atendimento ou problema persistente; pode ligar vários tickets confirmados sem mesclar registros remotos.
- **Entrega:** objetivo e critérios verificáveis; pode atender vários casos. Merge não encerra atendimento nem prova liberação ao cliente.
- **Ação:** próximo passo com ator, executor interno se houver, dependências, condição e prioridade.
- **Bot:** papel, escopo, ferramentas e limites versionados; sua fila é uma visão do store, não outro tracker.
- **Tentativa:** sessão/modelo/terminal que está executando uma ação; pode morrer sem apagar o trabalho.
- **Decisão/evidência:** autoria, data, revisão e escopo. Resumo narrativo é apresentação ancorada nas versões, nunca um segundo status.

`next(bot, scope, now)` só escolhe e explica a próxima ação elegível. Prioridade explícita → compromisso/prazo aplicável → rank estável → ID. Dependência desconhecida ou não concluída impede início; cancelamento não satisfaz dependência automaticamente. Reordenar é comando auditável, não efeito de acordar primeiro.

Execução exige claim condicional, tentativa e limite de capacidade. Lease/fence protege escritas antigas; efeito externo incerto exige reconciliação antes de repetir, não outro spawn automático. Chave idempotente com payload/autoria diferente é erro. Não prometer efeitos externos exatamente uma vez.

**Espera sempre diz quem age e o que falta.** Nosso executor, responsável externo (fornecedor/órgão/cliente) e comunicador (suporte, por exemplo) são campos distintos. Ação humana condicionada só entra em atenção acionável quando a condição estiver comprovada.

## 2. Papéis: não apenas trocar nomes

| Papel | Responsabilidade | Não faz |
|---|---|---|
| Gengar | Prioriza, define entregas e coordena, publica síntese e leva decisões à pessoa | Ser executor e único vigia de todas as frentes |
| Haunter | Responde pela missão, aceita entregas dos executores contra o pronto | Esconder bloqueios ou substituir aprovação humana |
| Bot de atendimento | Analisa caso, identifica próxima ação e prepara orientação | Contatar/encerrar atendimento sem autorização |
| Bot de desenvolvimento | Executa fatia aprovada, apresenta resultado e prova | Aprovar o próprio trabalho ou mergear |
| Bot de revisão/homologação | Confere fonte e critérios, vincula parecer à revisão testada | Declarar resultado só pelo relatório do autor |
| Bot de supervisão | Detecta bloqueio/espera sem dono, cobra próximo passo com limite e escalada | Virar gerente genérico, implementar ou fazer merge |
| Bot de qualidade dos bots | Revisa papéis/instruções e comportamento, propõe melhoria e verifica aplicação | Autoeditar escopo/modelo/permissões de outros bots |
| Bot de ambiente/adapters | Investiga falha de ferramenta e divergência de integração | Contornar permissões ou mexer em produção por iniciativa própria |

Os papéis podem começar como capacidades de poucos bots. Não criar um processo permanente para cada linha da tabela. Revisão independente considera autoria real, não só nome da sessão.

## 3. Revisão e evolução dos próprios bots

1. **Revisar trabalho real:** exemplos de sucesso, correção humana, retrabalho e falha. Texto bem escrito não prova comportamento.
2. **Separar causa:** identidade/escopo, procedimento, ferramenta, dados incompletos ou política. Não aumentar prompt para esconder bug de mecanismo.
3. **Propor alteração mínima:** causa, mudança, risco, modo de desfazer e cenário de comportamento que distinguiria antes/depois.
4. **Revisão cruzada:** quem muda seu perfil não aprova sozinho; identidade/modelo/permissões/escopo passam pelo humano. Ajustes já autorizados respeitam limites explícitos.
5. **Aplicação versionada:** configuração declarada ≠ configuração aplicada. Cada adapter expõe revisão instalada e diferenças; só dizer “valendo” depois de conferir no runtime.
6. **Avaliação comportamental:** bancada sintética e restrita, ferramentas falsas, limites de custo e execução previamente aprovados. Não rodar avaliação paga a cada atualização da tela.
7. **Lições ligadas ao trabalho:** tipo de erro estável, tentativa, causa e correção. Evitar somar duas vezes o mesmo evento (retry + registro manual).
8. **Retro por evidência:** recorrência justifica ação de melhoria; não autoalterar bot com base em uma opinião isolada. Auditorias silenciosas quando não há novidade.

## 4. Workflows, rotinas, supervisão e contexto

- **Workflow:** grafo explícito de etapas, entradas/saídas, dependências, gates, orçamento e regra de falha. Documento não é prova de que há engine executando.
- **Rotina:** gatilho + workflow/ação + escopo + política + habilitação. Registro único evita duas instâncias fazendo o mesmo trabalho em adapters diferentes.
- **Supervisão:** sinais baratos antes de IA, estados do trabalho em vez de mera ociosidade da sessão, deduplicação de alerta, prazo da dependência, cooldown e escalada ao haunter/gengar. Espera legítima não recebe cobranças repetidas.
- **Contexto por missão:** equivalente útil das salas é contexto durável ligado ao trabalho, não obrigação de mais uma sala ou bot por ticket. Frentes temporárias não inflam a navegação.
- **Adapters:** Herdr e harnesses, sistema de tarefas, HubSpot/Jira e notificações têm fronteiras próprias; cada um declara leitura/escrita, credencial necessária, revisão aplicada, disponibilidade e confirmação de entrega.
- Rotinas de horário, notificações e assinaturas ficam desligadas por padrão; habilitar é uma entrega explícita, não consequência da publicação do perfil.

## 5. TUI e painel

Mesma revisão e regras de classificação. A identidade visual dos fantasmas permanece; não redesenhar antes de consertar o domínio.

- Resumo curto do gengar, datado e ancorado nos itens; avisar quando anterior às mudanças.
- Atenção humana acionável primeiro; depois andamento, esperas e fila elegível. Nunca “sem pergunta = sob controle”.
- Uma linha/card por caso ou entrega; filtros por missão, empresa, papel e próximo responsável.
- Clique/Enter explica contexto, causa, próximo marco e links. Solicitar explicação nova ao gengar é ação explícita; relatório longo é opção, não obrigação a cada clique.
- Resultados por dia da prova, não hora da leitura; código na dev, release e disponibilidade por empresa são marcos distintos.
- Ferramentas acessíveis, com ações reais e confirmação para efeitos. Sessão, pane e transcript ficam em diagnóstico secundário.

O painel web é cliente do ecossistema/workspace; sua inclusão neste repo é decisão explícita de escopo. Não reescrever silenciosamente a visão do produto em outro PR.

## 6. Migração e entrega incremental

1. **Desenho/contratos:** arquitetura, papéis e critérios; expansão do produto/runtime autorizada em 30/11/2026, com implementação no [plano do MVP](MVP.md).
2. **Motor Go isolado:** seleção, dependências, espera, persistência, versão e idempotência em dados sintéticos. Sem agentes reais.
3. **Bots e tentativas:** catálogo de papéis, perfis versionados e adapter Herdr com admissão/claim/recuperação. Sem auto-merge.
4. **Casos/tickets e uma entrega:** ingestão read-only revisada, vínculos confirmados, prova de marcos e gates. Dados reais permanecem locais e fora deste repo público.
5. **Duas telas e supervisão:** projeção única, navegação/explicação, eventos por fonte, avisos de fonte antiga. Supervisão inicialmente manual ou no ciclo existente; novos agendamentos exigem habilitação separada.
6. **Revisão dos bots e avaliações:** uma mudança de perfil com cenário antes/depois, aplicação e rollback conferidos; nenhuma suite paga recorrente por padrão.
7. **Troca da operação antiga:** um escritor por entidade durante a transição; inventário, reconciliação, mudança de consumidores e retirada das fontes substituídas. Histórico e decisões preservados; sem duas filas mutáveis permanentes.

## Gate para implementação

A implementação até o MVP foi autorizada em 30/11/2026. O [plano executivo](MVP.md) fixa o limite runtime/TUI/painel e os contratos verificáveis da entrega local. Esta frente não liga rotinas, instala bots, muda revisão oficial de produto, cria tickets remotos, faz merge ou migra dados. A prévia local experimental de interface não é a implementação deste desenho.
