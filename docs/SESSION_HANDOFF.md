# Retomada do AntiPessimizerV2

Atualizado em 08/12/2026. Retomar o repositório existente e consultar o remoto;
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

## Main conferida e próximo bloco

Main integrada até **#131**, SHA `24410b6b29c84725a837796bb866a2588941bfcc`.
Árvore `729b5bf65ced802cf92c7139e28030d3165ea158`, igual ao head aprovado
`b0f03efe14b5b796f3be405f4d3c61ace88d00a0`. Cinco checks do head passaram
(Go 47925694551; owner 47925694588/47925431021). Pós-merge Go 47926847373 e
owner 47926847739 aprovados. Não reaplicar #126–#131.

| PR | Entrega | Pós-merge Go aprovado |
|---|---|---|
|126|Spans RIP/absolutos completos e 4096 comparações nativas|47916863411|
|127|Máscara obrigatória para índices de bits, carry/memória 16/32/64|47918614453|
|128|Scopes Delphi herdados com padding inalcançável, APHOOKK|47919902654|
|129|Todas as 16 CMOV, modelo independente de flags e seleção estática|47922569447|
|130|Endurance do construtor válido, sem Worker repetida/nil-fault|47924222419|
|131|Referências de memória entre entradas selecionadas e landings que burlam máscaras|47926847373|

Bloco seguinte: branch `feat/prove-static-bit-string-bounds`, worktree
`/workspace/work/AntiPessimizerV2-bit-string-bounds`. Está atualizado com main
#131; modificações preservadas após interrupção por credencial Git expirada.
Em 08/12 a autenticação voltou a funcionar e o fetch integrou o merge #131 sem
alterar o código local. Helper local `!gh auth git-credential` configurado. Não
repetir pedidos de autenticação se a conexão já estiver válida.

O bloco amplia bitsets para limites positivos por AND/MOVZX de byte/word,
incluindo alias de destino 32 bits que zera o índice 64 bits. CMP unsigned + JA
para depois do acesso pode limitar o word a byte; nenhum branch ou landing pode
burlar o produtor/comparação. Protege o intervalo inteiro até 8192 bytes. Índices
16 bits devem excluir o bit de sinal; MOVZX word para destino word não é aceito.

Na branch são **8655/8777** planos comuns, mais 113 folhas pequenas e 523 scopes.
Main #131 ainda tem 8651 comuns. Quatro RVAs têm provas estáticas novas:
38f70, 3db00, 14fe60 e 172010; 78b0 permanece recusada. Não aumentar a contagem
de rotinas Delphi executadas por essa análise estática. Não retirar checks.

Testes: 4096 programas/vetores originais/clones versus modelo e 56 variantes de
bitsets × 14 índices, com carry e todos os 8192 bytes comparados. Subprocesso C
Linux amd64 usa ms_abi para executar a convenção Win64 com seis argumentos e
helpers que clobberam GPR/XMM/MXCSR. RX para código, RW para dados, deadline e
isolamento por processo; exige cc. **Não valida SEH/unwind Windows ou Delphi.**
Novos testes Windows equivalentes compilados; a execução efetiva é obrigatória
na CI do novo SHA. Local: suíte Go completa, vet, race x64 com corpus fixado e
cross-vet/build Windows passaram. Publicar por PR, exigir todos os checks do
head exato, comparar árvore e conferir pós-merge.

## Endurance concluída, evidência e limites

Ambos os runs terminaram success com 3600 segundos por modo e 3601 amostras por
modo, 108000 calls medidas e 108010 entradas/retornos incluindo aquecimento.
Zero frames abertos/abandonados/incompletude e zero unwinds nesses dois casos.

- **47924226315**, main #130, SHA 6eeb06db288a3ef492179241fdf0cae94b53588e,
  constructor-normal: baseline privado -98304 bytes, instrumentado 0 bytes;
  todas as amostras instrumentadas em 510713856 bytes; handles 97→97 nos dois.
  CPU do processo 0,109375 s / 0,203125 s, respectivamente. Evidência restrita
  ao alvo/bridge residente, uma thread e ritmo de 30 calls/s, consumidor Go após
  o filho. Não é certificação do EXE 10.4 nem overhead geral da aplicação.
- **47916912928**, main #126, SHA 8a82ad70224e4f3bd55ea958dc874cbc333c24a0,
  typed-worker: baseline cresceu 1146003456 bytes e instrumentado 999415808;
  handles 124→124. A Worker recria quatro streams/writers sem Free ao retornar.
  Não anunciar memória limitada nesse cenário nem inferir speedup da diferença
  de CPU (ordem fixa e estado do heap diferentes). 108009 EReadError capturadas.
- Histórico **46656529504**, main #124: construtor normal/nil-fault com catch C,
  crescimento nos dois modos. O catch C não libera explicitamente pelo RTL;
  preservado como diagnóstico, sem chamar destructor/DoneExcept por RVA presumido.

Artefatos locais em `/workspace/work/evidence/reference-endurance-<run>`.
Resumo, hashes e limites em `docs/phase0/reference-delphi-endurance.md` e JSONs
`docs/phase0/data/reference-delphi-endurance-<run>.json`. Não relançar os longos
aprovados sem mudança/falha que justifique. Os três cenários curtos seguem na CI.

#128: artefatos em `/workspace/work/evidence/reference-delphi-47919000578`:
catch 200 entradas/100 retornos/100 unwinds; typed 200/200/0, 104 EReadError;
nested 800/400/400 e quatro frames. Derivadas mantêm bytes executáveis intactos,
excluem um NOP após JMP nos offsets 98/537 e preservam scopes/matcher. São
metadados derivados, não emissão de compilador. APHOOKK, sem saves locais Delphi.

## PR #61: aceitação licenciada, ainda draft

Branch `test/delphi104-owned`, worktree `AntiPessimizerV2-delphi104`, head
**2708ac1625207cf723ca3812b890df5d8275cd2d**, sincronizado até main #128.
Cinco checks públicos aprovados (Go 47920047449; owner 47920046259/47920034578).
Run licenciado **47920034484**, job146980237553, aguardava runner sem steps.
Reconsultar e sincronizar com main final em um push consolidado, sem interromper
execução licenciada real. Requer todos os checks do novo SHA, inclusive Delphi.

Exige [self-hosted, windows, x64, delphi-10-4], RAD Studio/dcc64 34.0, MSBuild e
MinGW. Ambiente Cloud sem segredo/conexão desse runner; inventário 403 não prova
inexistência. Não trocar labels, usar FPC ou fixtures como substituto, nem integrar
o draft sem execução licenciada do SHA exato. Não pedir validação manual parcial.

Workflow verifica SHA, limpa bin/dcu/logs e compila Symbols/NoSymbols. Confere
TD32/linhas sob ASLR, unknown/no_symbol com RVA real sem símbolos (carrier vazio
permitido, símbolos inventados não), calls por thread, quatro frames Pascal,
finalizadores, typed/nested/reraise e 3600 s por modo no push. Always collector
salva 18 outputs EXE/TDS/MAP/logs com hashes/missing/limites; salva catálogo,
resolver e stderr antes das assertions. Não coleta licença/instalação.

## Gates e ambiente

30/34 blocos documentados (peso igual, não esforço/paridade/cobertura). Restam
handlers/layouts necessários, código/metadados ainda sem prova, EXE/TDS próprios
compilados no Delphi 10.4 e medições nesse compilador/carga. Attach arbitrário e
DLL/BPL não fazem parte do launcher EXE acordado. Não anunciar projeto finalizado
antes dos gates materiais. Objetivo contínuo ativo; esperas de CI são esperadas.

Há unwind v1, cleanup UHANDLER-only, scopes CRT/Delphi conferidos e saves locais
GPR/XMM/FAR. Delphi com padding inalcançável até 16 bytes exige APHOOKK; ações
locais Delphi continuam recusadas. MOV DIR64 só campos completos e ponteiros da
imagem; moffs64 só 48 A1/A3. Tails indiretas estáticas/selecionadas/voláteis.
Ainda recusados: helpers originais que alteram RSP/retorno, restauração não local
eaf0, thunk eb60, Move AVX98c0, handler central d7a0, extent com dados 24722 bytes
em 1f200 e bit strings sem prova. Não ampliar limites sem evidência ABI/unwind.

Go 1.27.4 em `/workspace/work/toolchains/go/bin`; GOCACHE=/workspace/work/cache,
GOPATH=/workspace/work/gopath. MinGW em `/workspace/work/toolchains/mingw/root/usr/bin`;
PowerShell em `/workspace/work/toolchains/powershell/pwsh`. Não alterar HOME.
DLL `/workspace/work/reference/AntiPessimizerDLL.dll`, SHA
1c1bf9288a3bfd05303f2b9a86d29693c0a449e716f575a25a59059f1c0d02b5.
Fonte `/workspace/work/reference-source`, revisão ab67a710f152a25deef7593b8b18e59fa7827979.
Preservar todos os worktrees e alterações. Binários/scratch fora do Git. Download
por conector funciona; não usar download_file para File Service IDs.
