# Retomada do AntiPessimizerV2

Atualizado em 01/12/2026. Retomar o repositório existente e consultar o remoto;
não reaplicar PRs integrados. Leia AGENTS.md, README.md e docs/plan.md.

## Objetivo e instruções permanentes

- https://github.com/gabrielteiga/AntiPessimizerV2. Adaptar o fluxo principal do
  Hoshoyo/AntiPessimizer: chamadas reais, tempos inclusivos/exclusivos, médias,
  threads, exceções e seleção de procedimentos/unidades.
- Alvo: Delphi 10.4, Windows x64, Intel ou AMD. Linux valida o núcleo portável.
- Continuar autonomamente até concluir as funcionalidades mapeadas. Não pedir
  validação manual intermediária. Preservar alterações locais e entregas integradas.
- Em 27/11 o usuário pediu mais implementação por bloco antes de executar testes.
  Agrupar mudanças relacionadas e regressões; não rodar suítes após cada ajuste
  trivial. Executar verificações locais nos blocos complexos ou pontos relevantes.
  ABI/unwind/exceções/concorrência continuam exigindo comparação significativa.
- Trabalhar por branch/PR. Nunca enviar implementação diretamente à main.
  Merge somente com **todos os checks aprovados no SHA exato**, incluindo autoria,
  Linux/race, Windows nativo/ETW/GUI, executáveis e pacote. Usar expected_head_sha,
  comparar a árvore com o head aprovado e conferir a CI pós-merge. A instrução de
  agrupar testes não dispensa esses gates. A suíte Go completa passa a rodar
  uma vez por candidato de PR e em cada SHA pós-merge da main. Checkout e pacote
  usam o head explícito; o head deve conter a base atual. Concurrency cancela
  apenas candidatos antigos do mesmo PR; cada SHA da main mantém seu run.
  Autoria segue em todo push e PR. No Windows, a família Producer já executa
  no teste global com fixtures habilitadas; o script recebe
  `-ProducerSuiteAlreadyPassed` e mantém CLI/repetições dirigidas. Isoladamente,
  o script roda a família completa por padrão. Corrigir falhas sem enfraquecer testes.
- Autoria exclusiva de Gabriel Teiga (`gabrielteiga`) em todos os projetos.
  Nenhum assistente/modelo/ferramenta/provedor em autor, committer, assinatura ou
  trailers automáticos. Executar `scripts/configure-owner-attribution.sh` e manter
  hooks ativos; `user.useConfigOnly=true`. Antes do primeiro commit da sessão,
  conferir `git var GIT_AUTHOR_IDENT` e `git var GIT_COMMITTER_IDENT`.
  Conferir `.githooks/owner-policy identity` antes de commits e
  `.githooks/owner-policy commit HEAD` antes do push, incluindo trailers.
- Distinguir análise estática, execução de fixtures e certificação de compilador.
  Sampling não mede calls. Não apresentar contagens estáticas como paridade.

## Main confirmada e entregas desta sessão

Integrado até **#120**, merge `b8f114bfe77891811d26c2426aa4df4e6b32120b`,
árvore `6e4624201e5396cb5754e03caa7b201d44a23411`, idêntica ao head aprovado
`754a7532b0d0309588ab3a2fbe6e81138244e009`. Os cinco checks do head passaram.
Pós-merge Go **46640821013** e autoria **46640821016**: reconsultar o resultado.

| PR | Entrega integrada | CI Go pós-merge |
|---|---|---|
| #117 | CI sem push de branch duplicado; checkout/base exatos, ProducerSuiteAlreadyPassed após suíte global | 46045630902 aprovada |
| #118 | DIR64 em literais MOV voláteis; tails estáticas LEA/MOV/CMOV e epílogos; sete formas nativas adicionais | 46637728326 aprovada |
| #119 | Coleta dos 18 outputs Delphi próprios com hashes/ausências; download da referência com requisições novas por tentativa e pins obrigatórios | 46639557927 aprovada |
| #120 | MOV moffs64 do acumulador, literais em registradores preservados, getter com oito saves/restores e oráculo Windows de unwind por fase | 46640821013, conferir |

#119 merge `16c2ab0c72d21db333ac5ab07ffc290820ad2589`, árvore
`90ec8789a2f0caa856d48ec937b98ed813908594`, igual ao head
`56beaa5a480ef31019a96d6f26337752fa6bc760`. #118 merge
`39734ec346a423daea95a1cafc96921fba09e9e8`, árvore
`e6209224da7e8e812bb8704bc7de82b30a33628a`, igual ao head
`4bf1b6a94eb2025531673d5b3bfd968ea58280f4`. Pós-merges de autoria também passaram.
Não reaplicar #91–#120. Entregas anteriores estão no histórico do plano/PRs.

## Progresso e limites reais

30/34 blocos com peso igual, cerca de 88%; isso não mede esforço, cobertura de
execução ou porcentagem de paridade. Quatro gates materiais seguem abertos:
handlers/layouts adicionais, código/metadados ainda recusados, EXE/TDS realmente
compilado com Delphi 10.4 e custo/endurance nesse compilador. C/assembly, TDS
sintético e rotinas isoladas da DLL original não encerram esses gates.
Attach arbitrário e instrumentação de DLL/BPL continuam fora do launcher de EXE.

O corpus fixado continua em 8.656 planos comuns, 113 tiny explicitamente
selecionados e 523 métodos com scopes Delphi, dentre 8.777 runtime functions.
Uma revisão scratch atual apontou três helpers do próprio profiler que alteram
slots de retorno/RSP, restauração não local de contexto em RVA eaf0, tail para
outra entrada em eb60, Move com caminhos AVX em 98c0, handler central em d7a0 e
uma extensão de 24.722 bytes com dados em 1f200. São motivos para estudar casos
concretos, não para liberar PUSH/JMP ou aumentar limites sem prova de ABI/unwind.

Já há unwind v1, cleanup UHANDLER-only, CRT e scopes catch-all/finally/tipados
Delphi com fingerprints conferidos. APHOOKK aceita fragmentos encadeados com
saves locais GPR/XMM e gaps inalcançáveis NOP/INT3 de até 16 bytes. #113 cobre
quatro frames reentrantes do construtor Delphi na busca da exceção, com
800 chamadas/400 unwinds e ticks brutos; a reentrada é conduzida por C.
MOV DIR64 exige operandos completos com ponteiro para a imagem; moffs64 só
48 A1/A3. RSP/prefixos estreitos ou segmentados e fixups ambíguos são recusados.
Tails indiretas continuam estáticas, selecionadas e por registradores voláteis.

## PR #61 — aceitação licenciada, ainda draft

Branch `test/delphi104-owned`, worktree `AntiPessimizerV2-delphi104`. Consultar o
head remoto com `gh pr view 61 --json headRefOid,isDraft` antes de agir. Esta
branch incorpora a main #120. Não publicar implementação diretamente na main.
O head anterior e61ea30 tinha cinco checks públicos aprovados; o run licenciado
46045701608 terminou cancelado, sem runner e sem passos. Isso não é certificação.
Os checks do novo head devem ser reconsultados, inclusive o job licenciado.

Workflow usa `[self-hosted, windows, x64, delphi-10-4]`; exige RAD Studio/dcc64
34.0 licenciado, MSBuild, Go e MinGW. Não há conexão autorizada/credencial do
runner neste ambiente; a listagem de runners respondeu 403 em consulta anterior.
Sem execução real, manter draft e gate. Não remover labels, pular build,
substituir Delphi por C/FPC ou apresentar testes públicos como certificação.

O ensaio compila Symbols/NoSymbols, confere versão, ASLR/RVAs, arquivo/linha,
quatro workers e contagens exatas. NoSymbols precisa resolver os dois endereços
observados como módulo/RVA unknown/no_symbol sem fonte. A exceção própria cobre
quatro frames recursivos/finalizadores, catch tipado, dois excepts e reraise.
Push executa um par de **3.600 segundos por modo** no mesmo EXE; manual com
endurance_seconds=0 serve para diagnóstico curto, sem concluir endurance.

Checkout verifica SHA exato e limpa bin/dcu/logs/output anteriores. Manifesto
inicial registra checkout e hashes antes dos preflights. Catálogos, resoluções
JSON e stderr são persistidos antes de validar o resultado dos comandos.
`collect-delphi104-evidence.ps1`, com always(), coleta somente 18 outputs próprios
EXE/TDS/MAP/logs, com tamanho/hash/ausências, mesmo em build parcial. Não coleta
a instalação/licença do compilador. Links, tamanho excessivo e destinos antigos
causam erro explícito. Artefatos de falha permitem analisar layouts sem pedir
upload manual. Testes públicos desse coletor usam arquivos sintéticos.

O downloader da referência preserva tamanho/SHA-256 do ZIP e hash da DLL antes
de executar. A primeira CI de #119 expôs erro de repetição de Invoke-WebRequest;
o helper cria requisições novas, elimina parciais e falha imediatamente com
conteúdo divergente. Regressões de transporte/coleta passaram no Windows;
um download real local também confirmou o hash fixado.

## Próxima ação útil

1. Conferir remoto, alterações locais e pós-merge #120.
2. Conferir checks públicos e fila licenciada do head atual de #61. Se o runner
   executar, baixar seus artefatos e corrigir casos concretos, repetir no novo
   SHA e só integrar quando todos os checks desse SHA passarem. Conferir pós-merge.
3. Ampliar layouts/handlers somente com código e comparação de comportamento
   verificáveis. Não criar certificação nem concluir gates pela contagem estática.

## Ambiente e worktrees preservadas

Git comum `/workspace/work/AntiPessimizerV2/.git`. A worktree `AntiPessimizerV2`
é main e pode precisar de fetch/fast-forward. Mais recentes:
`AntiPessimizerV2-static-address-tails` (#118), `...-delphi-evidence` (#119),
`...-absolute-memory` (#120) e `...-delphi104` (#61). As anteriores, inclusive
scoped-local-saves/nested-reference/handoff-113/scoped-padding/cleanup-padding/
final-handoff, devem ser preservadas. Não apagar nem reaplicar entregas integradas.

```sh
export PATH=/workspace/work/toolchains/go/bin:$PATH
export GOCACHE=/workspace/work/cache GOPATH=/workspace/work/gopath
```

Go 1.27.4; `/usr/bin/go` é stub. MinGW em
`/workspace/work/toolchains/mingw/root/usr/bin/x86_64-w64-mingw32-gcc-posix`.
PowerShell 7.7 portátil em `/workspace/work/toolchains/powershell/pwsh`;
no Linux usar XDG_DATA_HOME=/workspace/work/data, XDG_CACHE_HOME=/workspace/work/cache
e XDG_CONFIG_HOME=/workspace/work/config, pois HOME é somente leitura.
Não alterar HOME. Parsing PowerShell/coleta/transporte locais passaram;
aceitação Delphi não foi executada localmente. Não repetir suítes por docs.

Original `/workspace/work/reference/AntiPessimizerDLL.dll`, SHA256
`1c1bf9288a3bfd05303f2b9a86d29693c0a449e716f575a25a59059f1c0d02b5`.
Fonte `/workspace/work/reference-source`, revisão
`ab67a710f152a25deef7593b8b18e59fa7827979`. Não versionar binários/scratch.
`reference-current-review` aponta para a worktree de #120; o scratch antigo
`reference-scan` pode apontar para código obsoleto e alocação sobreposta à DLL.
Relatórios scratch não substituem o teste oficial da main.

GitHub conector/CLI autenticados como proprietário. Publicar os checks numa
chamada concluída e solicitar merge em outra com expected_head_sha. Conferir
árvore e CI pós-merge. Para baixar artefatos, o CLI teve redirect 403 anterior,
mas o conector forneceu download funcional. Não usar download_file para IDs
File Service. Manter autoria/committer Gabriel Teiga e hooks ativos em cada branch.
