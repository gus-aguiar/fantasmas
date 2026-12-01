# Ecossistema: casos, entregas, gates, qualidade dos bots e supervisão

Domínio do pacote `internal/ecossistema` sobre o núcleo de [execução](EXECUCAO.md). Tudo é comando na `Loja` e leitura por `Projetar`. Nada roda sozinho: não há agendador, escrita remota nem comando de merge. Exemplos e a `Demo` são inteiramente sintéticos.

## Limite de confiança

Os gates humanos (`gate.decidir`, `caso.agrupar`, `caso.encerrar`, `perfil.aprovar` e o ateste de ação humana) são **ateste local auditável**, não autenticação. A regra é: o `autor` do comando precisa ser a própria pessoa informada em `humano`, e essa pessoa não pode ser o ID nem a identidade de um bot conhecido. Isso impede um agente de relatar "fulano aprovou" por engano; não impede quem tem acesso ao arquivo ou à CLI de se declarar outra pessoa.

## Comandos

Os que levam `agora` usam o relógio explícito; relógio anterior ao maior já visto é recusado. Os que editam uma entidade levam a revisão própria esperada dela.

| Comando | O que faz | Recusa |
|---|---|---|
| `ticket.importar` | grava a observação revisada de um ticket (chave `fonte/portal/numero`); ticket novo cria o caso individual. Observação mais antiga ou da mesma data é aceita e **não muda** o ticket (o recibo diz `aplicada: false`) | via que não seja `manual_reviewed` ou `connector`; sem autor ou data; campo vazio (o que a fonte não informa entra como `desconhecido`); vínculo de tipo vago, sem alvo ou com ação inexistente. Vínculos só existem se fornecidos, e entram todos ou nenhum |
| `caso.agrupar` | junta casos abertos num destino; tickets, ações e entregas trocam de caso na mesma transação. O caso de origem fica `agrupado`, consultável | sem proposta atestada (referência, autor, data), sem motivo, sem pessoa, revisão antiga de qualquer caso |
| `caso.encerrar` | encerra o caso por decisão de uma pessoa | ação ainda viva no caso ou nas entregas dele; não é pessoa. Merge, etapa ou rótulo nunca encerram |
| `entrega.salvar` | cria ou edita a entrega de negócio (meta, critérios, HEAD alvo, ação de implementação, casos N:N) | critério existente removido ou alterado; ateste, parecer, gate ou marco enviados por aqui; caso não aberto; troca da ação de implementação depois de haver parecer |
| `evidencia.registrar` | guarda uma observação sobre um critério (sucesso ou falha, rank, HEAD, ambiente, empresa, referência, autor, data). Relato e falha também ficam guardados | critério desconhecido, ID repetido, sem referência/autor/data, data futura. A observação guarda o HEAD que a entrega tinha ao registrá-la: prova de ambiente ou empresa sem HEAD vale só para esse HEAD, e falha sem HEAD conta contra ele |
| `criterio.atestar` | promove o critério com uma observação registrada | relato (rank 4); falha; observação de outro critério, de outro HEAD, de outro ambiente ou empresa; falha mais recente no mesmo fato e escopo |
| `entrega.marco` | registra `code_merged` observado. É marco: não atende critério nem encerra nada | relato; sem HEAD ou prova |
| `revisao.registrar` | liga à entrega o parecer de uma ação de revisão concluída. Só a identidade real de quem revisou registra o próprio parecer; autoria e HEAD vêm das tentativas | autor do comando diferente da identidade do revisor; revisão não concluída; autoria igual à de quem implementou; HEAD diferente do entregue; parecer repetido; revisão que não mira a ação de implementação declarada pela entrega (ou entrega sem ela) |
| `gate.decidir` | decisão de uma pessoa sobre a entrega num HEAD; aprovar conclui a ação do gate na mesma transação, recusar deixa o gate aberto | gate retido por dependência ou condição; HEAD que não é o atual; aprovar sem parecer aprovado no HEAD atual; não é pessoa |
| `acao.atestar` | conclui com evidência uma ação externa (HM, órgão, cliente) ou humana que não é gate, sem bot nem tentativa | relato; evidência de outra ação; ação nossa (conclui por tentativa); gate; ação retida. Ação humana exige a própria pessoa |
| `condicao.comprovar` | grava a prova da condição de uma ação aberta | relato; sem referência, autor ou data |
| `perfil.propor` | propõe nova configuração protegida de um bot (papel, identidade, escopo, habilitação, capacidade, perfil). Não muda o bot | sem causa, rollback ou cenário; proposta que não muda nada |
| `avaliacao.registrar` | **executa** os cenários da proposta sobre a política do motor, antes e depois, com ferramenta falsa, e guarda entradas, resultados e o hash | campo de resultado enviado (não existe no comando) |
| `perfil.aprovar` | decisão de uma pessoa; aprovada, vira o perfil **declarado** (versão nova se o perfil mudou). O aplicado só muda quando o adapter conferir | sem avaliação decidível sobre a configuração atual; avaliação parcial/não avaliada sem `reconhece_limite: true`; configuração mudou desde a proposta; troca de identidade com tentativa viva; não é pessoa |
| `licao.registrar` | uma lição por evento, com referência de prova | sem prova; evento repetido é aceito e não duplica |
| `rotina.salvar` | declara uma rotina, sempre desabilitada | `habilitada: true`. Não existe comando que execute rotina |
| `supervisao.verificar` | atualiza os alertas com os sinais de agora | — |
| `resumo.publicar` | guarda a síntese ancorada na revisão do próprio comando | texto vazio ou acima de 2000 caracteres |

Mudanças nos comandos da fatia anterior:

- `bot.salvar` só cria um bot ou o desabilita. Qualquer outra edição passa por `perfil.propor` e `perfil.aprovar`.
- `acao.salvar` não remove nem troca a condição, não comprova a condição (a prova entra por `condicao.comprovar`), não retira dependência ou ferramenta requerida e não desmarca um gate nem troca a entrega dele. Ação nova ou mudança de vínculo exige caso aberto: casos agrupados e encerrados não recebem trabalho novo. A ação ganhou `caso`, `objetivo` (entrega de negócio), `gate` e `ferramentas` requeridas, distintos de `pai`.
- Ateste humano (`RankAteste`, 3) em condição, ação externa ou critério não pode ser assinado nem registrado por ID/identidade de bot conhecido. Artefatos e sistemas (ranks 2 e 1) continuam sendo referências auditáveis, não consultas remotas verificadas automaticamente. Ação humana não-gate exige que a própria pessoa registre e assine.

## Regras

- **Entrega técnica e entrega de negócio.** `Estado.Entregas` é o registro técnico por ação (autoria real e HEAD), da fatia de execução. A entrega de negócio fica em `Estado.Objetivos` (JSON `objetivos`).
- **Critério.** O estado é calculado por `EstadoCriterio`: `pendente`, `atendido` ou `insuficiente`. Fica insuficiente quando a entrega muda de HEAD ou quando aparece falha mais recente no mesmo fato e escopo; recência vence rank. O ateste antigo não é apagado.
- **Revisão.** `RevisaoValida` exige que o último parecer no HEAD atual seja aprovado. Antes de qualquer gate aprovado, mudar o HEAD deixa os pareceres antigos insuficientes, à vista. Depois de um gate aprovado, o HEAD da entrega é imutável: outro código exige nova entrega e novo gate, sem reutilizar a aprovação anterior.
- **Avaliação sintética.** Executa a política compartilhada de ferramentas, habilitação e escopo usada na fila, no claim e no despacho, com custo zero e sem rede. `ferramentas` da ação declara o que o motor deve exigir do perfil; a bancada não intercepta chamadas arbitrárias dentro do harness externo. Alterar ferramentas, escopo ou habilitação exige cenário que discrimine cada mudança. Cenário com `tipo: "acao"` e sem `ferramenta` avalia a admissão de ação sem requisito, inclusive a reabilitação de bot com lista vazia; usa a mesma política do claim e não chama ferramenta. Cenário com tipo omitido ou `"ferramenta"` exige a ferramenta e testa sua autorização. Tipo desconhecido ou cenário `acao` com ferramenta é recusado para não ocultar requisito. O resultado tem `veredito`: `conforme` somente quando os cenários passam e tudo que mudou é observado; `parcial` quando a parte observável passa mas há campos não medidos; `nao_avaliada` quando a mudança não passa pela política; `nao_conforme` quando uma expectativa falha. `resultados[].discrimina` e `nao_observado` explicitam o alcance. Instruções, modelo, identidade, papel e capacidade não recebem selo verde dessa bancada. Avaliação parcial/não avaliada exige reconhecimento humano explícito (`reconhece_limite`) para aprovação. Nenhum modelo é chamado: não mede obediência de modelo nem qualidade de resposta.
- **Supervisão.** Sinais: espera externa com prazo vencido, ação nossa sem bot, ação em reconciliação, lease vencido não expirado e perfil divergente. Espera externa sem prazo vencido é legítima e não alerta. Um alerta por sinal; novo aviso só depois de 30 minutos; no terceiro aviso escala para a pessoa e cala; quando o sinal some, o alerta resolve.

## Projeção

`Projetar(estado, agora)` é pura e devolve o documento único de leitura; `SemFonte(agora, causa)` é a projeção de banco ausente (fonte `ausente`, nunca verde); `Demo(agora)` devolve o estado sintético montado pelos comandos reais. Clientes mostram, não reclassificam.

Campos de `Projecao` (JSON): `revisao`, `gerado_em`, `fontes` (`atual`, `antiga` depois de 24 h, `ausente`), `resumo` (com `desatualizado` e `revisoes_depois`), `atencao`, `andamento`, `espera`, `fila`, `triagem`, `resultados`, `casos`, `tickets`, `entregas`, `bots`, `rotinas`, `sinais`, `papeis` (catálogo dos oito papéis com os bots que os cobrem) e `itens` (índice de tudo). Listas vazias são `[]`.

Todo item tem a mesma forma: `chave` (`tipo:id`), `id`, `tipo`, `titulo`, `estado`, `secao`, `quem_age`, `proximo_passo`, `causa`, `missao`, `empresa`, `papel`, `links`, `detalhes` (rótulo, valor, estado, causa, referência, data do fato) e `em`. `Projecao.Item(ref)` acha pela chave ou pelo ID; ID que existe em mais de um tipo exige a chave.

Cada ação cai em no máximo uma seção:

| Seção | Entra |
|---|---|
| `atencao` | ação humana liberada (gate ou não), proposta com avaliação decidível (limite parcial/não avaliado explícito), alerta escalado |
| `andamento` | ação reivindicada com tentativa ativa dentro do lease |
| `espera` | ação de ator externo; ação retida por dependência ou condição, inclusive humana ainda não pronta |
| `fila` | ação nossa com bot habilitado, liberada (a causa avisa quando o perfil do bot não está conforme) |
| `triagem` | ação nossa sem bot ou com bot desabilitado, ação em reconciliação, claim com lease vencido, proposta sem avaliação |
| `resultados` | ação concluída, ordenada pela data da prova |

Ação cancelada fica só no índice.

## Não implementado

- Conector real de tickets, escrita remota, mescla na fonte e qualquer agendador.
- Etapas finais remotas: o caso só encerra por decisão humana interna.
- Conferência do conteúdo das referências de prova.
- Reabertura de caso encerrado e desfazer agrupamento.
