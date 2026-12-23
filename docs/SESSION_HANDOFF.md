# Retomada do AntiPessimizerV2

Atualizado em 23/12/2026. Retomar o repositório existente e consultar o remoto;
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

## Main conferida e entregas recentes

Main integrada até **#139**, SHA `27f7c35986489a145c9cd1fe8898bf8b16489f64`,
árvore `421cdb43849b25b29782243a23773140c63c6097`, igual ao head aprovado
`c426fb1acb0113073cfb6c4ef21366874495cef7`. Cinco checks do #139 aprovados,
Go51440855693 e owner51440859729/51440733327. Todos os checks pós-merge
consultados passaram; obter os links atuais no remoto. Não reaplicar #126–#139.

#136: nomes `_ZN` tentam bytes primeiro e unidades UTF-16 se falhar, segundo
Length/Copy da JCL CPU64 conferida; preserva raw TD32, RVA/size e limite256.
#137: grafia mangled original vira alias pesquisável do procedimento legível.
Sobrecargas em RVAs distintos continuam distintas; aliases do mesmo intervalo
não duplicam ID, patch ou métricas. Testes cobrem Unicode/ASLR/catálogo/CLI.
Nenhum desses blocos certifica um compilador sem executá-lo.

#138, já integrada: tail calls condicionais com frame. O planejador prova duas cargas estáticas e CMOV imediatamente antes de
ADD/LEA RSP + POPs verificados, sem handler. Ambos os destinos precisam estar
selecionados, e ramos não podem entrar no meio da sequência. Reusa o contrato
nativo existente; não muda limites ou protocolo. Testes portáveis cobrem
16 condições × 4 pares × 2 frames, DIR64/ASLR e rejeições. Testes Windows
cobrem RtlVirtualUnwind em cada fase e duas escolhas com três threads,
seis argumentos, contagens, médias, tempos inclusivos/exclusivos e exceção real.
O primeiro candidato foi recusado no Windows: JMP reg depois dos POPs não é
epílogo reconhecido por unwind v1. A correção conserva CMOV/registrador e usa
Jcc antes de dois epílogos idênticos terminados em E9. O teste mantém a cobrança
de SP/PC/GPR em ambos os epílogos e no dispatch. O oráculo CPU Linux acrescenta
1.152 comparações original/cópia, todas as condições e seis argumentos.
Os testes Windows passaram no head aprovado; não confundir esses alvos
próprios C/assembly com emissão Delphi. Suíte Go/race, vet e cross-vet/build
Windows passaram localmente, além dos checks exatos e pós-merge.

#134: prova de todos os predecessores de acessos estáticos de bits. Junção usa
maior limite; AND/MOVZX, SHR imediato com máscara real/alias32→64, BSF/BSR com
zero excluído em cada caminho. Resumes/entradas desconhecidos, calls, alterações
implícitas/parciais e ciclos sem definição comprovada são recusados. Orçamento
256instruções, índice até1048575, span inteiro até128KiB; nenhuma alocação desse
bitset na análise. Bytes executados intactos. Last-byte e janelas selecionadas
continuam protegidos. CPU/Windows160variantes×18índices=2880vetores, mais4096gerados.

RVA78b0 agora tem ambos os BTR comprovados: o segundo une SHR EDX,13 (até524287)
e BSF EDX,EAX não zero (até31). Corpus **8656/8777** planos comuns,113 folhas pequenas,
523 scopes. Restam8 rotinas comuns fora desse subconjunto, além das113 folhas
que requerem seleção pequena explícita. Não apresentar contagem estática como
paridade/execução. Go/vet/race x64 e cross-vet/build Windows passaram na entrega.

#135: ensaio executado do alocador78b0 após inicializarRTL e esperar worker sair.
Confere trio de ponteiros78b0/7c80/7ea0 na tabela1a8c78 sobASLR, usa par de
alocação/liberação daDLL e não o heapCRT. Sem patch do fonte.100pares baseline+
100relocados,2buffers vivos por par,16tamanhos1..65536; confere alinhamento/RW,
não sobreposição/todos os bytes e o buffer vivo após liberar seu par.
**400alloc/free**,1897178bytes solicitados,**200calls/returns instrumentados**,
0unwinds/capturas/frames abertos/abandonados/incompletude,10MHz. Não prova todos
os caminhos do alocador, múltiplas threads, endurance ou versão de compilador.

Verificador de plano simples separado confere unwind carregado, thunk e ID/kind;
ID/prólogo corrompidos recusados. Scopes anteriores mantêm validação própria.
JSON/NDJSON allocator separados com nomes em minúsculas. Artefato16180971958,
run48089480241, em `/workspace/work/evidence/reference-delphi-48089480241`.
SHA JSON `f81d3bb0e22410bf78c1d1e62b1a3c5725003e19ed3c8d82c113453a07d4acc9`.
Primeiro head534d07b também executou o caso; seu JSON tinha campos capitalizados
(artefato16181000513/run48088307263), não usar como formato final.

Worktrees integrados: `AntiPessimizerV2-merged-bit-indices` e
`AntiPessimizerV2-allocator-reference`. Não remover outros worktrees/alterações.
Credencial Git voltou em08/12; helper`!gh auth git-credential`, não pedir nova
conexão se válida. README explicita cc/ms_abi nos testes Linux; apps semCGO.

Artefatos#132 em `/workspace/work/evidence/reference-delphi-48065499494`:
2600pares de26rotinas sem inicialização; catch200/100/100, typed200/200/0 com104
EReadError e nested800/400/400 completos. O alocador#135 usaRTL inicializado e
fica separado dessas26rotinas. Scopes herdados/padding#128 mantêm bytes de código.

## #139 entregue: Move original

Branch `feat/reviewed-delphi-move`, baseada na main#138. O corpo 614bytes
RVA98c0 recebe decoder restrito após fingerprint completo, com dez formas
VEX exatas, largura32, SFENCE e VZEROUPPER preservados. Decoder geral permanece
fechado para AVX. Exige selecionar o helper9880 (62bytes) e as provas estáticas
habituais de dados/patches. Permissão não vale para vectorcall ou outros corpos.
Novo filho próprio sem RTL compara original/cópia/memmove em 31tamanhos×6
alinhamentos×7layouts×2/4modos. AVX depende de CPUID/XCR0. Exige 2604/5208
calls principais +450tails, tempos/médias completos por callback real. Buffer
com guardas verifica sobreposição e acessos nas bordas. Artefatos próprios
move JSON/NDJSON. Windows executou 5208comparações,450tails,AVX=true e métricas
completas no head aprovado (job158957501446). CI exata/pós-merge aprovadas.

## Bloco atual: tail calls com saves em memória

Branch `feat/saved-register-tail-frames`, baseada na main#139. tailFrameLayout
reusa saves primários conferidos: GPR/XMM NEAR/FAR em slots independentes,
alinhados, dentro da alocação. Reloads precedem o epílogo ADD/LEA/POPs e nenhum
branch pode entrar no meio. Mantém CFI original; frame pointer salvo em memória
antes da liberação continua recusado. Um/dois destinos estáticos ou E9 direto.
Testes RSP/RBP × NEAR/FAR ×3transferências, slots sobrepostos/bypass e Windows
VirtualUnwind em cada reload/liberação/POP, inclusive ambas as escolhas. Alvo
C confere RBX/RBP/XMM6 por sentinelas reais,6argumentos,3threads e exceção real.
Exigir todos os checks no SHA exato antes de integrar; limites/protocolo iguais.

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

Branch `test/delphi104-owned`, PR#61 draft. Head consultado:
`a4943fef84ce471bb064fba91c902844f28aa172`, contendo main#138. Sete arquivos
de aceitação diferem da main. Todos os seis checks públicos passaram:
Go51435191369, owner51435191323/51435176326, report-contract51435176328.
Licenciado51435176328/job158938134820 queued, runner vazio e zero steps.
Consultar remoto antes de agir. O candidato anterior afee9b3 terminou com job
licenciado cancelled sem ter executado; nunca tratar isso como aceitação.
Sincronizar somente depois de nova entrega significativa/falha. Preservar
execução licenciada efetiva; cancel-in-progress:false é intencional. Manter
rascunho até TODOS os checks, inclusive execução/endurance licenciadas,
passarem no SHA exato. A descrição do PR registra os resultados atuais.

Histórico consultado não tinha artefatos próprios licenciados disponíveis;
inventário de runners retornou403 e não prova inexistência. Não repetir sync
sem entrega nova/falha real. A descrição do PR guarda head, links e status.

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


## PR #61 reconferido após #136

Head `afee9b372442ae4f15e01e7a5e94fd684f87815d` contém main#136. Seis checks
públicos passaram: Go48108946275 (Linux/Windows/package), owner48108946226/
48108932051 e report-contract do run48108932049. O job licenciado147629956372
continua queued, sem runner/steps; manter draft e não fazer merge enquanto esse
gate não passar no head exato. Run antigo48091412465 foi cancelado somente após
confirmar queued/unassigned/zero steps; nenhum teste em execução interrompido.

A fixture Pascal agora exige `AçãoÁrvore(7)=122`, UTF-8 BOM, endereço ASLR no
baseline, nome legível exato, linha de origem e uma chamada instrumentada
completa. Scripts salvam Unicode catálogo/resolver/TSV/métricas. Novo contrato
público extrai somente Read-LabReport via AST e valida relatório próprio +6
corrupções; não executa compilador nem comprova Pascal. São7arquivos de aceitação
além da main, sem reaplicar implementações. Reconsultar remoto antes de agir.
