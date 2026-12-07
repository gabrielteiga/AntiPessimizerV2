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

## Main e retomada atual

Main integrada até **#124**, `03ddab99debf0dee6d9df9b80b3fbef8a6eaf753`,
árvore `24adcdffc55b599c2c65b8b08147a72d862823d2`, igual ao head aprovado
`e636ba7a541a124eb3b3172d118dffc040408671`. Checks do head e pós-merge Go
46655576175 / owner 46655576451 aprovados. #123 pós-merge também aprovado.
Não reaplicar entregas. Objetivo contínuo ativo; validação manual só ao final.

| PR | Entrega | Pós-merge Go aprovado |
|---|---|---|
| #117 | CI sem push de branch duplicado, checkout/base exatos, ProducerSuiteAlreadyPassed | 46045630902 |
| #118 | DIR64 em literais, tails estáticas voláteis LEA/MOV/CMOV e epílogos | 46637728326 |
| #119 | Coleta de outputs Delphi e downloads com requisições novas/pins obrigatórios | 46639557927 |
| #120 | MOV moffs64 e literais preservados; getter/oráculo de 40 estados de unwind | 46640821013 |
| #121 | Scopes Delphi em cadeias herdadas contíguas, incluindo matcher tipado | 46648281452 |
| #122 | Custo pareado no construtor Delphi real, aquecimento, ordem alternada e QPC bruto | 46650337842 |

#121 merge `e3c243122dedb4c1ddba0dcfa54344df13cc13b1`, árvore
`137cfdc4d3c55c4e2aac9e582ce870e3ef774ecd`, igual ao head
`6ec95f66e348d46af08fa61dcbf3d9b4cb4012d2`. Catch/reraise, Exception/EReadError
na worker e quatro frames reentrantes passaram no Windows em três fragmentos
herdados. A derivação muda apenas metadados e usa padding zero de .pdata.
Seções executáveis ficam byte-idênticas; os relatórios têm hash derivado e
`compiler_emitted_metadata=false`. Não sobrescrever evidência da DLL original.

## Bloco de endurance da referência após #122

Worktree `AntiPessimizerV2-delphi-reference-endurance`, branch
`test/real-delphi-reference-endurance`. Implementa smoke de seis segundos por
modo e workflow manual `Original Delphi endurance`, padrão 3600 segundos por
modo, máximo 7200. Não requer compilador, usa a DLL Delphi fixada. Exigir os
checks exatos/CI pós-merge antes de integrar e lançar o longo na main aprovada.
Consultar o run real; não apresentar um job em execução como evidência concluída.

Thread fixada em uma CPU. Cada segundo faz 15 pares normal/falha, drena o ring
e aguarda o deadline; 30 calls/s é ritmo da carga, não capacidade máxima.
Aquece a cópia com cinco pares; total instrumentado `10 + 30 * segundos`, metade
retornos e metade unwinds. Zero perdas/frames abertos/abandonados. Observações
por segundo: QPC, calls, ticks do trabalho, private/working set, handles e CPU
user/kernel 100 ns. Handles não podem crescer ao final. Adaptador/rings/host e
arrays de observação já residem no baseline; consumidor Go roda depois.
Relatórios `reference-delphi-endurance.json` / `...-metrics.ndjson` separados.
O workflow guarda também as comparações de retorno/exceção/custo já existentes.

## Progresso e gates materiais

30/34 blocos, cerca de 88% com peso igual. Não é percentual de paridade, esforço
ou cobertura. Novos casos ampliam blocos sem fechar seus critérios. Restam:
handlers/layouts necessários além dos conferidos, outras formas de código e
metadados, EXE/TDS próprios efetivamente compilados em Delphi 10.4 e medições
nesse compilador/carga. Não substituir o #61 por C/FPC, metadados derivados ou
rotinas de outra versão. Attach arbitrário e DLL/BPL ficam fora do launcher EXE.

Corpus original após validação de intervalos RIP: 8.651 planos comuns, 113 tiny selecionados e 523 métodos com
scopes Delphi, entre 8.777 runtime functions. Uma revisão scratch atual viu
três helpers do próprio profiler que alteram RSP/retorno, restauração não local
em eaf0, thunk em eb60, Move com AVX em 98c0, handler central em d7a0 e extensão
com dados de 24.722 bytes em 1f200. Não liberar instruções nem alterar limites
sem prova de ABI/unwind. Os números não são paridade de execução.

Já há unwind v1, cleanup UHANDLER-only, scopes CRT/Delphi conferidos e saves
locais GPR/XMM/FAR. APHOOKK cobre gaps inacessíveis NOP/INT3 até 16 bytes com
CRT/cleanup. Scopes Delphi aceitam cadeias contíguas sem ações locais;
gaps/saves locais Delphi continuam recusados. MOV DIR64 só operandos completos,
ponteiros para a imagem; moffs64 só 48 A1/A3. Sem RSP/prefixos estreitos ou
segmentados. Tails indiretas continuam estáticas, selecionadas e voláteis.

#113 já exige reentrada do construtor na busca de exceção: quatro frames,
800 entradas/400 retornos/400 unwinds e soma dos ticks externos. C drena a cada
32 pares para respeitar AP_CAPACITY=1024. Não aumentar buffers nem ocultar perda.
#122 compara cinco rodadas de 20 pares normal/falha por modo, ordem alternada,
aquecimento e dreno fora de QPC: 210 calls/105 returns/105 unwinds. Ticks brutos,
frequência e afinidade em `reference-delphi-cost.json`, métricas em arquivo
separado. Esse custo restrito não é o overhead completo da aplicação.

## PR #61 — aceitação licenciada, ainda draft

Branch `test/delphi104-owned`, worktree `AntiPessimizerV2-delphi104`.
Último head consultado e6668935025502ae196585578fd4126def940884, incorporando
main #120; cinco checks públicos aprovados, Go 46641282398. Run licenciado
46641274419 aguardava runner, sem passos. Reconsultar remoto e sincronizar com
a main final antes de publicar/considerar merge. Concurrency cancela heads
anteriores; evitar cancelar uma execução licenciada real sem antes conferir.

Labels: self-hosted, windows, x64, delphi-10-4. Exige RAD Studio/dcc64 34.0,
MSBuild e MinGW. O ambiente não tem segredo/conexão do runner; inventário de
runners respondeu 403 anterior (isso não prova ausência). Não remover labels,
pular job ou certificar uma versão sem execução. Quando houver resultado,
baixar artefatos e corrigir layouts reais, repetir o SHA e só integrar verde.

O ensaio compila Symbols/NoSymbols, confere versão, ASLR, RVAs/arquivo/linha e
quatro workers. NoSymbols mantém unknown/no_symbol no módulo/RVA real, sem
procedimento/linha inventados; carrier vazio é permitido. Exceções próprias:
quatro frames/finalizadores, catch tipado, dois excepts e reraise. Push executa
3600 segundos baseline e instrumentado. Manual endurance_seconds=0 é apenas
triagem curta. SHA do checkout verificado; bin/dcu/logs/output antigos limpos.

Manifesto inicial, catálogos/resoluções JSON e stderr persistem antes de validar.
Coletor com always() guarda só 18 outputs próprios EXE/TDS/MAP/logs, com hashes,
ausências e limites. Não coleta instalação/licença do Delphi. Teste do coletor
usa arquivos sintéticos, não compiler proof. Downloader preserva tamanho/hash
ZIP e hash DLL; requisição nova por retry, parciais apagadas, conteúdo divergente
falha. #119 corrigiu erro real do retry automático de Invoke-WebRequest.

## Ambiente, autoria e worktrees preservadas

Git comum `/workspace/work/AntiPessimizerV2/.git`. Worktree `AntiPessimizerV2` é
main e pode precisar de fetch/fast-forward. Mais recentes:
`...-delphi-chain` (#121), `...-delphi-reference-cost` (#122),
`...-delphi-reference-endurance` (este bloco), `...-delphi104` (#61),
`...-absolute-memory` (#120), `...-delphi-evidence` (#119) e
`...-static-address-tails` (#118). Todas as anteriores devem ser preservadas.

```sh
export PATH=/workspace/work/toolchains/go/bin:$PATH
export GOCACHE=/workspace/work/cache GOPATH=/workspace/work/gopath
```

Go 1.27.4; `/usr/bin/go` é stub. MinGW:
`/workspace/work/toolchains/mingw/root/usr/bin/x86_64-w64-mingw32-gcc-posix`.
PowerShell `/workspace/work/toolchains/powershell/pwsh`; no Linux definir
XDG_DATA_HOME=/workspace/work/data, XDG_CACHE_HOME=/workspace/work/cache e
XDG_CONFIG_HOME=/workspace/work/config. Não alterar HOME (somente leitura).
Agrupar trabalho e testes; checks exatos/Windows e pós-merge seguem obrigatórios.

DLL `/workspace/work/reference/AntiPessimizerDLL.dll`, SHA256
`1c1bf9288a3bfd05303f2b9a86d29693c0a449e716f575a25a59059f1c0d02b5`.
Fonte `/workspace/work/reference-source`, revisão
`ab67a710f152a25deef7593b8b18e59fa7827979`. Não versionar binários/scratch.
`reference-current-review` aponta para #120; `reference-scan` pode usar código
obsoleto/alocação sobreposta. Teste oficial da main é a evidência corrente.

Conector/CLI GitHub autenticados como proprietário. Publicar checks numa chamada
concluída e fazer merge em outra com expected_head_sha. Conferir árvore/pós-merge.
Download de artefato pelo CLI teve redirect 403; conector funcionou. Não usar
download_file para File Service IDs. Manter Gabriel Teiga como autor/committer,
user.useConfigOnly=true e hooks ativos; verificar SHA/trailers antes do push.

## Gate de decoder após #123

#123 integrado em `5fc6d23af8894e32dcfd45d63e76b05921e2ddc0`, árvore
`ca88704f8b7548d30b8fd2d498cdc168664b14ab`, igual ao head aprovado
`93822cb4c0b8fd03c279078b6bfc197ac95f1de3`. Os cinco checks passaram, incluindo
smoke real de endurance seis segundos por modo. Pós-merge Go 46652577834 e
owner 46652578373: conferir. O longo ainda precisa de dispatch/resultado real.

Worktree `AntiPessimizerV2-vector-decode-guard`, branch
`fix/reject-unverified-vector-decoding`: x86asm retornava VEX VMOVUPS como ADC
escalar, permitindo loads/stores nos quatro planejadores. Teste reproduziu
12 aceitações indevidas antes da correção. `decodeX64` centraliza todos os
walkers de produção e recusa VEX/EVEX/XOP antes de usar operandos/tamanhos
escalares; preserva SSE, POP legado e bytes vetoriais em imediatos. Não existe
suporte AVX. Erros do decoder continuam ErrUnsupported. Testes/race/referência,
vet e cross-build passaram; corpus aceito manteve as contagens anteriores.
Exigir CI do SHA exato e pós-merge. Depois lançar Original Delphi endurance na
main aprovada (3600 segundos por modo), guardar run/SHA e acompanhar sem declarar
conclusão antecipada. Sincronizar #61 com main final em um push consolidado.


## Endurance encerrada e nova comparação de posse da exceção

Run 46656529504, SHA da main #124, terminou aprovado: uma hora por modo,
108.010 calls/54.005 returns/54.005 unwinds incluindo aquecimento, sem frames
pendentes ou incompletude, handles 98->98. Porém private bytes cresceram
131.223.552 no baseline e 90.615.808 no instrumentado. NÃO anunciar estabilidade
de memória. Artefatos analisados em `/workspace/work/evidence/reference-endurance-46656529504`;
resumo com hash/dados em `docs/phase0/reference-delphi-endurance.md` e data JSON.
O catch desse construtor é externo C e não libera explicitamente pelo RTL.

Worktree `AntiPessimizerV2-delphi-typed-endurance`, branch
`test/delphi-owned-exception-endurance`: acrescenta o longo da worker real
191700, cuja EReadError é capturada por Exception dentro do próprio Delphi.
Mantém construtor como diagnóstico e testa ambos no smoke (6 s/modo).
Workflow default typed-worker; artefatos separados e campo workload conferido.
Worker: calls/returns `10+30*N`, unwind zero; VEH `9+30*N` exceções tipadas nos
pares de ambos modos e aquecimentos. Não inferir correção de memória antes de
ler o novo longo. Preservar o dado anterior, sem budgets para forçar aprovação.

#61 head 54c9d45bf0ccb9129bccbcebaf3b10b1891d7d55 tem cinco checks públicos
aprovados; run licenciado 46655805394 foi cancelado sem runner/steps após fila.
Reconsultar/sincronizar só após main final. Não integrar draft sem aceitação.
Fuzzings da sessão anterior não tiveram resultado final recuperado nesta
retomada; não anunciá-los como aprovados sem uma execução verificável.

## Comparação diferencial nativa gerada

#125 integrado em `08505e1825bca18c6ee5b2113ee1978725ff73e3`, árvore
`4b4dbf3cfd735ade1c7c170d896fc35d18582739`, igual ao head aprovado
`aeacf52f61b1ee710cc878388e888f60b5b9605a`. Cinco checks aprovados no head;
conferir CI pós-merge e lançar longo `typed-worker` nessa main aprovada.

Worktree `AntiPessimizerV2-native-differential`, branch
`test/generated-native-leaf-comparison`: 64 programas determinísticos inteiros
ou SSE2, cada um com 64 vetores, comparam resultado de corpo original e clone
com modelo independente em Go. Exercitam seis argumentos (dois na pilha),
imediatos com sinal, carry, branches condicionais, rotações, constantes RIP e
arredondamento binary64. Callback de stress clobbera GPR/XMM voláteis e altera
MXCSR deliberadamente; probes devem preservar os resultados. São casos gerados,
não código emitido por Delphi nem certificação 10.4. Teste portátil exige planos
para as 64 sementes; execução efetiva é Windows e precisa de CI no SHA exato.

O mesmo bloco corrige intervalos RIP: validar largura completa de loads/stores,
rejeitar interseção parcial com código de origem/clone e ultrapassagem do espaço
positivo de usuário. Build prefix também recusa dados no trampoline. LEA e NOP
mantêm política de endereço pontual; LEA da própria entrada continua permitido
no full-function. BT/BTS/BTR/BTC RIP com índice em registrador não têm acesso
limitado ao word: recusados até existir prova do índice. O corpus perdeu cinco
aceitações sem prova (RVAs 78b0, 38f70, 3db00, 14fe60, 172010), agora 8651/8777;
113 tiny e 523 scopes mantidos. Testes reproduziram 34 aceitações sobrepostas e
oito bit strings dinâmicas antes da correção. Não retirar gates para inflar cobertura.

Pós-merge #125: Go 47900364854 teve startup_failure sem jobs/checks; rerun
solicitado. Owner 47900207830 e longo typed-worker 47900258308 ainda em fila.
O longo usa SHA 08505e1, 3600 segundos/modo. Consultar resultados; não declarar
que a CI pós-merge ou o longo passaram enquanto estiverem pendentes.

O alcance completo também é conferido em memória absoluta sem base/índice,
incluindo MOV moffs64 após DIR64/ASLR; offsets thread-relative GS/FS mantêm
sua regra própria. Regressões cobrem adjacência, interseção, base carregada e
preservação do operando absoluto nulo que deve continuar causando sua falha
original. Corpus segue 8651/113/523. FuzzNativeFunctionPlan (528073 execs) e
FuzzPreparedImagePlan (128 execs) encerraram PASS em 45 s, antes dessa extensão.
#126 anterior head 7876801 teve startup_failure Go 47900755254 e owner
47900843117/47900749105 sem jobs. Página de Actions informa erro interno
inesperado, não erro de código/YAML; rerun de Go respondeu 403 cannot be retried.
Não integrar sem checks. Consultar novo head e estado remoto após o push.
