# Ecossistema: tentativas, admissão e efeitos

Fronteira do pacote `internal/ecossistema` para executar trabalho. Nada aqui roda sozinho: não há engine, daemon nem cron. Toda mutação é um comando na `Loja`; todo efeito externo passa por `Despachar`, chamado por pedido explícito.

## Limite de confiança

O MVP é uma CLI local de um único usuário. `autor`, autoria (`identidade` e `sessao`) e ateste de evidência são registros **auditáveis**, não identidade criptográfica: quem tem acesso ao arquivo pode informar qualquer autor. As regras abaixo impedem erro e atalho, não um usuário mal-intencionado.

## Comandos

Todos levam o relógio explícito (`agora`) nos dados; relógio anterior ao maior já visto é recusado.

| Comando | O que faz | Recusa |
|---|---|---|
| `perfil.aplicar` | grava a observação do perfil no runtime (versão, hash sha256, fonte, data), conforme ou divergente | observação sem hash, fonte ou data; versão observada regredindo |
| `tentativa.claim` | reivindica uma ação aberta: fence novo, lease de 1 s a 30 min (padrão do domínio: 5 min) | `ErrAdmissao`: bot desabilitado, identidade que não é a do bot, ação de outro bot, fora do escopo, retida, perfil não conforme, capacidade do bot ou global, revisão sem independência |
| `tentativa.renovar` | estende o lease de quem ainda o segura | `ErrFence` |
| `tentativa.concluir` | encerra a tentativa, conclui a ação e registra a entrega (autoria real e HEAD) | `ErrFence`; evidência inválida; efeito pendente |
| `tentativa.expirar` | registra o lease vencido | lease ainda válido |
| `efeito.preparar` | grava a intenção antes do efeito externo | segundo efeito pendente; início já confirmado |
| `efeito.confirmar` | grava o que quem chamou viu, dentro do lease | `ErrFence`; confirmado ou falhou sem prova |
| `efeito.reconciliar` | resolve um efeito pendente com prova, mesmo depois do lease | sem prova; efeito já resolvido |

Não existe comando de merge.

## Regras

- **Perfil.** O conteúdo do perfil declarado só muda subindo a versão. O bot só é admitido quando a prova guardada tem a mesma versão e o mesmo hash do declarado de agora e não registra divergência. Uma observação divergente fica guardada com a diferença escrita.
- **Revisão independente.** Uma ação com `revisa` (entrega e HEAD) só é reivindicada por autoria real diferente da de quem entregou, comparando a identidade e não o nome do bot nem a sessão, e só quando o HEAD alvo é o da entrega registrada.
- **Lease e fence.** Lease vencido invalida o fence: renovar, concluir e confirmar efeito passam a dar `ErrFence`. Ao expirar, sem efeito pendente a ação volta à fila; com efeito pendente, tentativa e ação ficam em `reconciliacao`, fora da fila e sem novo claim.
- **Evidência de conclusão.** Exige rank (1 sistema, 2 artefato, 3 ateste), escopo igual à ação, HEAD, referência, autor, data não futura e validade. Relato do agente (rank 4) nunca conclui.
- **Efeito incerto não repete.** Com efeito pendente, `Despachar` só consulta o adapter pela chave; nunca inicia de novo. Só a reconciliação com prova libera a ação, e um novo início exige novo claim e novo despacho.

## Despacho e adapter

`Despachar(ctx, loja, adapter, pedido)` exige `habilitar` e `confirmar` no pedido; sem os dois, o adapter nem é consultado. Antes de gravar a intenção, confere fence, capacidades e versão **observadas** agora e o perfil **observado** no runtime. Qualquer falta devolve `ErrBloqueado` sem efeito. `AplicarPerfil` consulta o adapter e grava o que ele observou; `Reconciliar` consulta pela chave e só grava resultado com prova.

`AdapterHerdr` nasce desligado. Ligado, cria a aba com `--no-focus`, rótulo `eco-<chave>` e `ECOSSISTEMA_CHAVE=<chave>`, e envia um harness da lista aceita (`claude`) com texto fixo entre aspas simples POSIX. Não aceita linha de shell livre.

Limites do Herdr, por desenho:

- Não expõe o perfil do runtime. Sem um `VerificadorPerfil` externo configurado, o despacho fica bloqueado.
- Criar a aba e enviar o comando são duas chamadas sem ID idempotente. "Confirmado" significa que o Herdr aceitou o envio ao pane, não que o agente rodou.
- A consulta por rótulo nunca confirma nem descarta: aba vista não prova entrega e aba ausente não prova que nada rodou. Efeito incerto no Herdr só se resolve por `efeito.reconciliar` com a prova de quem conferiu.

## Schema

O arquivo está na versão 2 (snapshot com efeitos, entregas, fence e relógio). Não há migração automática: arquivo de outra versão é recusado com `ErrSchema`, sem ser alterado, ao ler e ao abrir.

## Fica para a fatia de gates

- Aprovação humana de mudança de perfil, identidade e permissões do bot: hoje `bot.salvar` aceita a edição desde que a versão suba.
- Conferência do conteúdo da evidência: o rank é declarado por quem comanda.
- `perfil.aplicar` direto na `Loja` registra uma observação informada; a consulta real ao runtime é de `AplicarPerfil`, e `Despachar` confere de novo antes de qualquer efeito.
