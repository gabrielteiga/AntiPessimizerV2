# Retomada do AntiPessimizerV2

Atualizado em 07/12/2026. Retomar o repositório existente e consultar o remoto;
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

## Main e trabalho pendente

Main: **#129**, `34969840aac7b751c84aa5a3eae86f4908f7d69b`, árvore
`4c75270117eea7fe25ba0e86392b3bdc57d9dbb9`, igual ao head aprovado
`d30995c5d04ff631deb396dade517a2b9a31226c`. Cinco checks aprovados: Go47921550856,
owner47921550939/47921528310. Pós-merge Go47922569447 em execução;
owner47922569350 aprovado. #128 pós-merge Go47919902654/owner47919902596 passou.
#126/#127 também conferidos. Corpus8651/8777 +113tiny/523scopes. Não reaplicar.

#129 completa as16 CMOV e compara CMP/flags com modelos independentes; corrige
o primeiro emitter que omitia CMOV e agora exige presença de todas16 no corpus.
Todos4096 vetores Windows passaram no novo head. Destinos não voláteis e
bypass de prova/seleção continuam recusados.

Branch `test/reference-normal-constructor-endurance`, worktree
`AntiPessimizerV2-reference-normal-endurance`, baseada na main#129. Nova revisão
identificou quatro objetos stream/writer recriados por Worker sem Free ao
retornar. Capturar EReadError no Delphi não isola essa outra duração de vida.
Preservar longo47916912928 como diagnóstico, não anunciar estabilidade nele.

Acrescenta cenário `constructor-normal`: duas chamadas válidas por par ao
construtor real com buffer do chamador/DL=0. Confere retorno/campos, zera buffer
entre chamadas, sem Worker repetida/nil-fault ou destructor adivinhado. Aguarda
thread original e fecha cliente de pipe antes do baseline. Mesma cadência30/s,
Nsegundos =>calls=returns=10+30*N, unwind/caught/typed=0; memória/handles/CPU
brutos separados. Default smoke `all` executa os3; `both` mantém2anteriores.
Workflow default constructor-normal, mantendo outros diagnósticos selecionáveis.
Local cross-vet/build Go, MinGW-Werror, parser PowerShell/YAML passaram. Exigir
CI real e analisar longo depois de aprovado; sem alegar certificação10.4.

## Scopes Delphi herdados com padding conferido

Branch `feat/reviewed-delphi-padding-chains`, worktree
`/workspace/work/AntiPessimizerV2-delphi-padding`, baseada na main #127.
Amplia scopes Delphi catch-all/finally/tipados para padding NOP/INT3 inalcançável
até16 bytes, com mesma validação de branches/scopes já usada para CRT. Saves
locais Delphi continuam recusados. Exige APHOOKK; não mudar o protocolo nativo.

As duas fixtures derivadas NÃO alteram bytes executáveis: construtor a930
split99 exclui o NOP offset98; worker191700 split538 exclui NOP537. Ambos vêm
imediatamente após JMP e antes do destino original do handler/scopes. São
metadados derivados, não emissão de compiler. Preservar scopes e fingerprint.
Testes portáveis conferem bytes e recusam fallthrough, branch ou scope no gap.
Windows compara catch/reraise, EReadError capturada por Exception e busca com
quatro frames reentrantes, contagens e ticks Go exatos. Resultados/proveniência
separados `reference-delphi-chain-padded-*` (já incluídos no wildcard de upload),
com SHA derivado, código intacto e byte excluído explícitos. CI nova obrigatória.

## Endurance e posse da exceção

Run **46656529504**, main #124, encerrou aprovado: uma hora por modo,
108010 calls / 54005 returns / 54005 unwinds, incluindo aquecimento, handles
98->98 e zero perdas/frames incompletos. Entretanto private bytes cresceram
**131223552** no baseline e **90615808** no instrumentado. NÃO anunciar memória
limitada. Resumo/hash em [análise](phase0/reference-delphi-endurance.md) e JSON
em phase0/data; artefatos locais em
`/workspace/work/evidence/reference-endurance-46656529504`.

O construtor com falha é capturado em C, sem release explícito pelo RTL Delphi.
Isso pode contaminar a duração de vida das exceções; não prova vazamento causado
pelo profiler. Não chamar destructors/DoneExcept em RVA adivinhado. #125 preserva
esse diagnóstico e adiciona worker real RVA191700, cuja EReadError é capturada
por Exception dentro do Delphi, com artefatos e identidade separados.

Novo longo **47916912928**, SHA main #126, solicitado com
`seconds_per_mode=3600`, `workload=typed-worker`: em execução real no Windows
(job 146969203525). A tentativa anterior 47900258308 não iniciou jobs. Não cancelar
por ser longo nem declarar resultado antes de ler artefatos. Worker instrumentada:
calls=returns=`10+30*N`, unwind/caught C zero; VEH observa `9+30*N` EReadError
nos dois modos/aquecimentos. Smoke comum executa ambos os workloads, 6 s/modo.
30 calls/s é ritmo imposto; amostras CPU/memória/handles são por segundo.
Adaptador/rings/host já residentes no baseline; consumidor Go roda depois.

#122 mede cinco rodadas pareadas de 20 pares normal/falha, aquecimento e ordem
alternada, QPC/afinidade brutos e dreno fora do intervalo: 210 calls, 105 returns,
105 unwinds. Isso mede o bridge restrito, não overhead completo do EXE 10.4.
#121 exige catch/reraise e matcher tipado em cadeias herdadas contíguas de três
fragmentos derivados, com bytes executáveis intactos. Não são emissão de compiler.
#113 cobre quatro frames reentrantes do construtor: 800 calls/400 unwinds;
reentrada conduzida por C, não recursão Pascal certificada.

## PR #61: aceitação licenciada, ainda draft

Branch `test/delphi104-owned`, worktree `AntiPessimizerV2-delphi104`, head
**2708ac1625207cf723ca3812b890df5d8275cd2d**, sincronizado com main #128.
Descrição do PR atualizada. O head anterior 54c9d45 tinha cinco checks públicos
aprovados (Go 46655822124); run licenciado **46655805394** foi cancelado em
02/12 sem runner/steps. Nenhuma execução licenciada estava ativa antes do push.
Checks públicos deste head passaram (Go47902939097, owner47902939103/47902901933).
Run licenciado47902901894/job146920220228 aguarda runner sem passos. Sincronizar
novamente com main #126 e próximas entregas após suas CIs, num push consolidado.

Exige `[self-hosted, windows, x64, delphi-10-4]`, RAD Studio/dcc64 34.0,
MSBuild e MinGW. Ambiente Cloud sem conexão/segredo desse runner. Inventário
403 não prova que nenhum runner exista. Não mudar labels, usar FPC ou fixtures
como substituto, nem integrar draft sem aceitação licenciada do SHA exato.

Workflow verifica SHA, limpa bin/dcu/logs e compila Symbols/NoSymbols. Confere
TD32/linhas sob ASLR, unknown/no_symbol com RVA real sem símbolos (carrier vazio
permitido, símbolos inventados não), contagens por thread, quatro frames Pascal,
finalizadores, typed/nested/reraise e 3600 s por modo no push. Sempre coleta
18 outputs EXE/TDS/MAP/logs allowlisted com hashes/missing/limites; salva
catálogo/resolver/stderr antes das assertions. Não coleta licença/instalação.

## Progresso, limites e ambiente

30/34 blocos, cerca de 88% com peso igual; não é percentual de paridade, esforço
ou execução. Restam handlers/layouts necessários além dos conferidos, outras
formas de código/metadados, EXE/TDS efetivamente compilados em 10.4 e medições
nesse compilador/carga. Attach arbitrário e DLL/BPL ficam fora do launcher EXE.
Não declarar encerramento desses gates com ensaios da DLL de outra versão.

Unwind v1, cleanup UHANDLER-only, scopes CRT/Delphi conferidos e saves locais
GPR/XMM/FAR já existem. APHOOKK cobre gaps inacessíveis NOP/INT3 até 16 bytes
com CRT/cleanup. Delphi aceita padding inalcançável conferido até16 bytes nas cadeias sem
saves locais; ações locais Delphi continuam recusadas. MOV DIR64 só operandos completos e ponteiros para a imagem;
moffs64 só 48 A1/A3. Tails indiretas são estáticas, selecionadas e voláteis.
Ainda recusados: helpers originais que alteram RSP/retorno, restauração não local
eaf0, thunk eb60, Move AVX98c0, handler central d7a0 e extensão com dados24722
bytes em 1f200. Não ampliar limites/instruções sem prova ABI/unwind.

Go 1.27.4: `/workspace/work/toolchains/go/bin`, GOCACHE=/workspace/work/cache,
GOPATH=/workspace/work/gopath. MinGW em `/workspace/work/toolchains/mingw/root/usr/bin`;
PowerShell em `/workspace/work/toolchains/powershell/pwsh`. Não alterar HOME.
DLL fixada `/workspace/work/reference/AntiPessimizerDLL.dll`, SHA
`1c1bf9288a3bfd05303f2b9a86d29693c0a449e716f575a25a59059f1c0d02b5`.
Fonte `/workspace/work/reference-source`, revisão
`ab67a710f152a25deef7593b8b18e59fa7827979`. Preservar todos os worktrees.
`AntiPessimizerV2-rip-ranges` guarda a etapa anterior do fix; não reaplicar seu
commit 06cab97, já cherry-picked em #126. Binários e scratch não são versionados.

Conector/CLI GitHub autenticados como proprietário. Publicar checks numa chamada
concluída e fazer merge em outra com expected_head_sha. Download de artefato pelo
CLI pode redirecionar com 403; conector funcionou. Não usar download_file para
File Service IDs. Objetivo contínuo ativo; CI longa normal é espera esperada.


#128 artefatos conferidos em `/workspace/work/evidence/reference-delphi-47919000578`:
catch200/100ret/100unw; typed200/200/0 (104 EReadError); nested800/400/400,
quatro frames, métricas completas sem abertos/abandonados. Código intacto.
#61 head2708ac1 incorpora128; run anterior47902901894 estava queued sem
runner/steps ao sincronizar. Conferir checks públicos e novo run licenciado.
Longo47916912928 segue em execução, não duplicar/cancelar.


#129 primeiro head4003c7c falhou na comparação Windows: modelo incluía CMOV,
mas o emitter omitia case10. Original=clone, ambos diferentes do modelo, sem
indício de falha de relocação. Corrigida emissão e acrescentada verificação
portátil de que todas16 condições aparecem efetivamente no corpus. Conferir
checks do novo SHA; não reaproveitar os checks do head anterior.


#61 head2708ac1 tem cinco checks públicos aprovados (Go47920047449,
owner47920046259/47920034578); run licenciado47920034484/job146980237553 está
queued sem runner/steps. Run anterior47902901894 cancelado sem execução real.
Sincronizar #61 uma vez após main final e conferir de novo; não integrar draft.
