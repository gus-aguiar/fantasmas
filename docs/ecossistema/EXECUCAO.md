# Ecossistema: tentativas, admissão e efeitos

Fronteira do pacote `internal/ecossistema` para executar trabalho. Nada aqui roda sozinho: não há engine, daemon nem cron. Toda mutação é um comando na `Loja`; todo efeito externo passa por `Despachar`, chamado por pedido explícito.

## Limite de confiança

O MVP é uma CLI local de um único usuário. `autor`, autoria (`identidade` e `sessao`), ateste de evidência e prova de encerramento são registros **auditáveis**, não identidade criptográfica: quem tem acesso ao arquivo ou escreve código Go dentro do pacote pode informar qualquer coisa. As regras abaixo impedem erro e atalho, não um usuário mal-intencionado.

## Comandos

Todos levam o relógio explícito (`agora`) nos dados; relógio anterior ao maior já visto é recusado.

| Comando | O que faz | Recusa |
|---|---|---|
| `perfil.aplicar` | registra um **ateste manual** da observação do perfil (versão, hash sha256, fonte, data). Fica no histórico e **não admite claim nem despacho** | observação sem hash, fonte ou data, futura ou com mais de 5 min |
| `tentativa.claim` | reivindica uma ação aberta: fence novo, lease de 1 s a 30 min (padrão do domínio: 5 min) | `ErrAdmissao`: bot desabilitado, identidade que não é a do bot, ação de outro bot, fora do escopo, retida, perfil não conferido ou vencido, capacidade do bot ou global, revisão sem independência |
| `tentativa.renovar` | estende o lease de quem ainda o segura | `ErrFence` |
| `tentativa.concluir` | encerra a tentativa, conclui a ação e registra a entrega (autoria real e HEAD) | `ErrFence`; evidência inválida; efeito pendente |
| `tentativa.expirar` | registra o lease vencido | lease ainda válido |
| `efeito.preparar` | grava a intenção antes do efeito externo | segundo efeito pendente; início já confirmado |
| `efeito.confirmar` | grava o que quem chamou viu, dentro do lease | `ErrFence`; confirmado ou falhou sem prova |
| `efeito.reconciliar` | resolve um efeito fora do lease, com prova; registra o encerramento da execução externa | ver "Reconciliação" |

`perfil.conferir` aparece no histórico de eventos, mas não é um comando público: só `AplicarPerfil` o grava, depois de consultar o adapter. Enviado de fora, é recusado. Não existe comando de merge.

## Regras

- **Perfil.** Depois de criado o bot, perfil, identidade, escopo e permissão só mudam por proposta aprovada por uma pessoa (`perfil.propor` e `perfil.aprovar`, em [DOMINIO.md](DOMINIO.md)); `bot.salvar` só cria ou desabilita. O bot só é admitido com prova **conferida por `AplicarPerfil`** (consulta ao adapter), da mesma versão e do mesmo hash do declarado de agora, sem divergência e dentro da validade: 5 minutos a partir da observação. O selo de conferido não é campo de nenhum comando. Uma observação divergente fica guardada com a diferença escrita.
- **Revisão independente.** Uma ação com `revisa` (entrega e HEAD) só é reivindicada por autoria real diferente da de quem entregou, comparando a identidade e não o nome do bot nem a sessão, e só quando o HEAD alvo é o da entrega registrada.
- **Lease e fence.** Lease vencido invalida o fence: renovar, concluir e confirmar efeito passam a dar `ErrFence`. Ao expirar, a ação só volta à fila se nenhum efeito a segura. Com efeito pendente, ou com início confirmado sem encerramento conferido, tentativa e ação ficam em `reconciliacao`, fora da fila e sem novo claim. Tentativa em reconciliação continua contando na capacidade.
- **Evidência de conclusão.** Exige rank (1 sistema, 2 artefato, 3 ateste), escopo igual à ação, HEAD, referência, autor, data não futura e validade. Relato do agente (rank 4) nunca conclui.
- **Efeito incerto não repete.** Com efeito pendente, `Despachar` só consulta o adapter pela chave; nunca inicia de novo.

## Reconciliação

`efeito.reconciliar` (e `Reconciliar`, que consulta o adapter antes) segue três regras:

- **Chamada em voo.** Efeito `preparado` com a tentativa ainda dentro do lease não é reconciliado por ninguém: a chamada de início pode não ter chegado ainda, e só quem chamou grava o resultado.
- **Data do encerramento.** A prova de encerramento não pode ser anterior à intenção do efeito nem posterior ao relógio do comando: data impossível não libera a ação.
- **`falhou` exige encerramento.** É preciso prova (`encerramento`: referência, fonte, data) de que a chave acabou de vez e não pode mais iniciar. "Não achei a execução" não é encerramento, e lease vencido também não.
- **`confirmado` mantém a ação presa.** Há algo rodando lá fora que perdeu o fence. A ação só volta a aberta quando o encerramento dessa execução é registrado (pelo adapter, se ele provar, ou por decisão de uma pessoa: `efeito.reconciliar` com `encerramento` exige o campo `humano`, igual ao autor do comando e que não seja identidade de bot, para o executor não liberar a própria ação). Só então cabem novo claim e novo despacho.

## Despacho e adapter

`Despachar(ctx, loja, adapter, pedido)` exige `habilitar` e `confirmar` no pedido; sem os dois, o adapter nem é consultado. Antes de gravar a intenção, confere fence, capacidades e versão **observadas** agora, a prova de perfil guardada (conferida e válida) e o perfil **observado** de novo no runtime, com fonte, data e idade de até 5 min. A idade é medida na hora lida depois da consulta (`Relogio` do pedido): o verificador pode carimbar a hora real em que observou. Sem `Relogio` injetado só existe a hora do pedido, e uma observação posterior a ela conta como futura. Qualquer falta devolve `ErrBloqueado` sem efeito.

Depois da chamada ao adapter, o resultado é gravado sobre o estado relido, com hora nunca anterior ao relógio da loja (`Relogio` do pedido, injetável; vazio usa `agora`). Outro comando gravado durante a chamada não faz o resultado se perder. Se o lease venceu durante a chamada, o resultado com prova entra por reconciliação, sem estender o lease; sem prova, o efeito segue pendente.

`AplicarPerfil` consulta o adapter e grava o que ele observou; é o único caminho que gera prova de perfil utilizável.

`AdapterHerdr` nasce desligado. Ligado, cria a aba com `--no-focus`, rótulo `eco-<chave>` e `ECOSSISTEMA_CHAVE=<chave>`, e envia um harness da lista aceita (`claude`) com texto fixo entre aspas simples POSIX. Não aceita linha de shell livre.

Limites do Herdr, por desenho:

- Não expõe o perfil do runtime. Sem um `VerificadorPerfil` externo configurado, não há prova de perfil: nem claim nem despacho.
- Criar a aba e enviar o comando são duas chamadas sem ID idempotente. "Confirmado" significa que o Herdr aceitou o envio ao pane, não que o agente rodou.
- A consulta por rótulo nunca confirma, descarta nem prova encerramento. No Herdr, efeito incerto e ação presa por início confirmado só se resolvem por `efeito.reconciliar` com a prova e a decisão de uma pessoa (`humano`).

## Schema

O arquivo está na versão 4 (a 2 trouxe efeitos, entregas técnicas, fence e relógio; a 3, tickets, casos, entregas de negócio, propostas de perfil, rotinas e alertas; a 4, a política global persistida). Não há migração automática: arquivo de outra versão é recusado com `ErrSchema`, sem ser alterado, ao ler e ao abrir.

## Limites que continuam

- Conferência do conteúdo da evidência e da prova de encerramento: rank e prova são declarados por quem comanda. Os gates e os critérios (ver [DOMINIO.md](DOMINIO.md)) recusam relato e escopo errado, mas não abrem a referência para conferir.
- A capacidade global é persistida (padrão 1). `politica.definir` exige pessoa e revisão da política; o teto informado em `tentativa.claim` deve ser igual ao da loja e não autoriza aumentá-lo.
- A CLI usa o relógio do host por `ExecutarAgora` na primeira aplicação, sem alterar o envelope idempotente guardado no recibo. As APIs puras continuam com relógio explícito para testes; isso não é relógio confiável contra edição direta do banco.
