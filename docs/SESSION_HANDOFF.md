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

Main integrada até **#134**, SHA `8ebe12d4483497a791475ed3a89669b8e5bcfd47`,
árvore `afab4fe8daaff8923807784f471a4a620b37626d`, igual ao head aprovado
`73d0e0be0df872fff2b8dff2f14b6f8d884d119f`. Cinco checks passaram: Go48083737248,
owner48083737148/48083642874. Pós-merge Go48084805489 e owner48084805480 aprovados.
#133 já tinha pós-merge Go48067700147 e owner48067699580 aprovados; #132 também
aprovado em Go48066483435/owner48066483259. Não reaplicar #126–#134.

#134 prova todos os predecessores de um acesso estático de bits, unindo o maior
limite. AND/MOVZX e SHR imediato com máscara real de contador, alias32→64,
BSF/BSR com zero excluído em cada caminho. Entradas/resumes desconhecidos,
calls, implicit/partial writes e ciclos sem definição comprovada são recusados.
Orçamento de256instruções, índice até1048575, span inteiro até128KiB. Não aloca
esse bitset; o limite serve à análise de sobreposição. Bytes executados intactos.

RVA78b0 aceita estaticamente ambos os BTR: o segundo une SHR EDX,13 (até524287)
e BSF EDX,EAX não zero (até31). Não executar o alocador sem prova de estado.
Contagem estática **8656/8777**,113 folhas pequenas,523 scopes; não ampliar a
contagem das26rotinas realmente executadas. Restam8 rotinas comuns fora desse
subconjunto além das113 folhas que usam seleção pequena explícita.

Corpus CPU/Windows:160 variantes ×18 índices=2880 vetores, carry e até128KiB
comparados por inteiro, mais4096gerados. Windows executou as160variantes,
incluindo8grandes, e o modelo gerado; nenhum teste enfraquecido. Oracle C Linux
isolado mapeia256KiB com código RX/dados RW, sem prova SEH/Delphi. Testes locais
Go/vet/race x64 com DLL fixada e cross-vet/build Windows passaram. README agora
explicita `cc`/ms_abi nos testes Linux amd64; apps continuam sem CGO.

Worktree integrado `AntiPessimizerV2-merged-bit-indices`, branch
`feat/prove-bit-index-joins`. Main local ainda pode precisar de fast-forward.
Preservar todos os worktrees. Credencial Git voltou em08/12; helper
`!gh auth git-credential`, não repetir pedido se autenticação válida.

Artefatos#132 em `/workspace/work/evidence/reference-delphi-48065499494`:
2600 pares de26rotinas; catch200/100/100, typed200/200/0 com104EReadError,
nested800/400/400 e zero frames abertos/abandonados/incompletude. Scopes herdados
e padding do#128 preservam todos os bytes executáveis e exigem APHOOKK.

## Bloco atual: execução do alocador original

Branch `test/reviewed-reference-allocator`, worktree
`/workspace/work/AntiPessimizerV2-allocator-reference`, baseado na main#134.
Nova opção isolada `allocator` no filho APReferenceException: inicializaRTL,
espera worker original sair, confere tabela78b0/7c80/7ea0 em1a8c78 sobASLR e
usa o par de alocação/liberação confirmado. Sem patch do fonte ou heapCRT.
100pares baseline+100instrumentados,2buffers por par,16tamanhos1..65536, todos
liberados pelo par daDLL; testa dados vivos após liberar o outro buffer.
Espera200calls/returns instrumentados,0unwind,400alloc/free totais e métricasGo.

Novo verificador de plano simples compara unwind original carregado, thunk,
ID/kind; rejeita ID/prólogo corrompidos sem alterar testes de scopes existentes.
Artefatos allocator JSON/NDJSON separados e coleta na CI. Teste portável confere
trio no arquivo fixado; MinGW strict/O1/O2, suíteGo/vet e cross-vet/build passaram.
PR#135, primeiro head534d07b: Windows executou o caso com400alloc/free,
1897178bytes solicitados,200entradas/retornos,0unwinds/capturas e métricas completas
(10MHz). Artefato16181000513/run48088307263 em
`/workspace/work/evidence/reference-delphi-48088307263`; JSON SHA
05975b9dbde2dbcffdebac394616480195c8da5d06bee8a30ba8b5a244d70062.
Ajuste final mantém os nomes JSON do protocolo allocator em minúsculas; requer
novos checks no head exato antes de merge. Não é compilador ou ensaio prolongado.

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

Branch `test/delphi104-owned`, worktree `AntiPessimizerV2-delphi104`, sincronizada
com main#134 num push consolidado. Consultar SHA atual e checks remotos; seis
arquivos de aceitação próprios diferem da main. Manter draft até TODOS os
checks do SHA exato, inclusive licenciado, passarem; conferir CI pós-merge.

Head conferido do PR#61: `373ba9904a35d05529e4d742010433d2c732baf3`, main#134.
Cinco checks públicos aprovados (Go48085046316, owner48085046130/48085030625).
Licenciado48085030754/job147543565826 queued, runner vazio e zero steps.
O candidato antigo48067891587 foi cancelado só após reconfirmar queued/semrunner/
semsteps, liberando a reserva da fila; nenhuma execução real foi interrompida.
Workflow agora `cancel-in-progress:false`, preserva teste real em andamento.
A fila do GitHub pode reter uma reserva de candidato antigo semrunner; antes de
liberá-la, reconfirmar estado/job/steps. Não cancelar execução efetiva. Head novo
exige seus próprios checks e aceitação. Não repetir sync sem entrega/falha real.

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
