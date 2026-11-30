# Práticas estudadas e limites da adaptação

Estudo de 30/11/2026. Fontes de trabalho e referências detalhadas ficam no registro privado do estudo, fora deste repositório público. Este documento registra as conclusões e as práticas propostas, sem publicar nomes, caminhos, identificadores ou conteúdo privado de terceiros.

## O que trazer e como

| Prática observada | Natureza da referência | Adaptação proposta |
|---|---|---|
| Coordenação pessoal | Instrução de papel | Gengar concentra decisões; trabalho tem dono/pronto e prova na fonte |
| Executor de uma fila de trabalho | Instrução de papel | Puxar trabalho elegível pelo registro persistente; não usar sessão como identidade |
| Organização por projeto e contexto | Configuração declarada | Missões duráveis e subfrentes sem proliferação de bot/sala |
| Revisão de entregas | Política | Separação de autor/revisor, parecer sobre versão, resultado e modo de conferência; não substituir regras oficiais do projeto integrado |
| Criação e auditoria de bots | Política | Rever trabalho real, separar identidade de procedimento, propor mudança com cenário comportamental |
| Auditoria periódica de perfis | Rotina descrita, sem execução reproduzida | Conferir divergência declarado/aplicado e causas de erro; nenhuma rotina ativada nesta proposta |
| Cobertura de papéis por contexto | Rotina descrita | Conferir contexto sem responsável/revisor e papéis duplicados; não alterar membros automaticamente |
| Supervisão de bloqueios | Instrução de papel | Detectar falta de próximo passo, limitar cobranças, escalar e permanecer silencioso sem novidade |
| Aplicação de instruções | Procedimento | Só chamar regra de ativa depois de aplicada; corrigir mecanismo, não só promessa; não importar comandos pessoais de merge ou instalação |
| Entrega em etapas com aprovação | Grafo declarado | Entradas/saídas/gates explícitos; a engine precisa ser implementada e provada aqui |
| Rotinas espelhadas entre ferramentas | Configuração/procedimento | Distinguir declarativo de aplicado; o repositório por si só não liga rotinas |
| Adaptadores de plataformas | Parte implementada, parte instrução não reproduzida | Expor capacidades e revisão aplicada; não prometer sincronia automática |
| Política de integração de código | Há mecanismo na referência, não adotado | Aproveitar verificação da revisão/HEAD como princípio; não trazer auto-merge ou autorização alheia |

## Sobre o tt

A organização da fila inspira o desenho: item durável, ordem determinística, dependências, espera com responsável e próximo passo, versão e histórico. O motor original foi examinado estaticamente; seu binário não foi executado nesta avaliação. As notas privadas preservam o ref estudado e as evidências. Este PR não oferece benchmark, compatibilidade ou garantia de paridade com essa implementação.

A direção escolhida é uma adaptação em Go para o nosso contrato, não instalação do perfil original nem tradução linha a linha. Regras a adotar serão especificadas e testadas com entradas sintéticas antes de integrar execução real.

## Limites

- Operação real dos runtimes externos e agendamentos não foi reproduzida.
- Convenção de prompt não garante concorrência, entrega de mensagem ou segurança de efeitos externos.
- Divergência entre configuração salva e aplicada é risco a tratar, não comportamento a reproduzir.
- Antes de reutilização literal, verificar licença/permissão específica. Ausência de licença não autoriza cópia.
- Nenhum dado de trabalho, cliente, ticket real ou configuração pessoal integra os exemplos deste PR.
