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

## Main confirmada

Integrado até **#116**, merge
`a5e0a59614138b733bab7d4ac7ee13e2fc054d8d`.
Árvore idêntica ao head aprovado
`64ef184846ff3a299078b96c58bbe11905c7e2d5`:
`bb7ca7b016c4049a53ab838481150c85f33a8cac`.
CI Go pós-merge **45879347366** e autoria **45879347344** aprovadas.

Todos os oito checks passaram antes dos merges; os pós-merges abaixo passaram:

| PR | Entrega | CI Go pós-merge |
|---|---|---|
| #112 | CRT com saves locais e shadow CFI composta; oráculo RtlVirtualUnwind | 45874518041 |
| #113 | Reentrada durante busca de exceção no construtor Delphi original e tempos recursivos | 45876106655 |
| #114 | Retomada e reconciliação dos relatórios | 45876946974 |
| #115 | APHOOKK: padding inacessível CRT com e sem saves locais | 45877932675 |
| #116 | Cleanup UHANDLER-only com padding, CFI herdada e saves locais | 45879347366 |

Também integrados #91–#111: saves GPR/XMM locais/primários/FAR, frame registers,
branches/calls conferidos, tail calls selecionadas, tiny hooks, TD32/TDS/linhas,
Clear, perdas, ETW, GUI, comparação, desconto QPC e preferências independentes.
Não recomeçar esses blocos. #105 corrigiu ERROR_BAD_LENGTH em snapshots Toolhelp
com retry limitado somente desse erro; o teste E2E de reinício foi preservado.

## Progresso e critérios restantes

**30/34 blocos do plano, aproximadamente 88%**, com peso igual por bloco. Não é
percentual de paridade, esforço restante nem certificação. Os novos casos ampliam
blocos existentes; não aumentar o percentual sem encerrar seus critérios.

Quatro gates permanecem abertos:

1. Variantes Delphi e exceções tipadas aninhadas/recursivas efetivamente emitidas
   pelo compilador alvo; não liberar fingerprints desconhecidos.
2. Outros layouts necessários de código/unwind/tails/símbolos além dos conferidos.
   Scopes Delphi com saves locais/gaps continuam recusados; cadeias contíguas herdadas são tratadas no bloco após #120. Outros formatos
   de unwind, destinos de tail dinâmicos e tabelas não comprovadas não são aceitos.
3. EXE/TDS próprios realmente compilados no Delphi 10.4 e conferidos sob ASLR.
4. Custo e operação prolongada em cargas Delphi representativas.

O próximo passo decisivo é a execução licenciada do #61. Não substituir essa
prova por mais fixtures C nem anunciar conclusão porque os checks públicos passam.
Continuar casos concretos independentes quando houver evidência, agrupando-os em
blocos completos; evitar novos PRs para cada variação trivial de uma fixture.
Attach arbitrário e instrumentação de DLLs/BPLs estão fora do launcher EXE acordado.

## Delphi 10.4 — PR #61

Rascunho, branch `test/delphi104-owned`, worktree
`/workspace/work/AntiPessimizerV2-delphi104`.
Head atual **c13762bd7a96c831e0c155e88a3d514c5c5b474b**, incorporando main #116.
Verificações locais passaram. Todos os oito checks públicos desse SHA passaram:
push **45879393993**, PR **45879401303**, incluindo autoria.

Execução licenciada **45879394007**, job **140114589667**, segue aguardando runner,
sem atribuição na última consulta: `self-hosted, windows, x64, delphi-10-4`.
https://github.com/gabrielteiga/AntiPessimizerV2/actions/runs/45879394007
O inventário de runners retornou 403; não inferir disponibilidade por isso.
Concurrency por branch cancela automaticamente os SHAs antigos quando há push.
Não remover labels, pular o job ou fazer merge do rascunho enquanto faltar prova.

A aceitação compila ProfilerLab com dcc64, confere versão, TD32/linhas e ASLR,
catches tipados aninhados/reraise, finalizadores e recursão. Compara uma hora por
modo baseline/instrumentado, checksums, calls, perdas, recursos e cadência.
Quando houver execução, diagnosticar suas falhas e implementar as lacunas reais
em conjunto. Não pedir teste manual intermediário ao usuário.

## Evidência e limites recentes

- DLL original fixada: 26 rotinas/2.600 comparações, mais construtor e worker com
  RTL inicializado. Corpus estático: 8.656/8.777 planos comuns, 523 com scopes
  Delphi, e separadamente 113 folhas pequenas explicitamente selecionadas.
  Não somar esses números como percentual de paridade.
- #113 reentra pelo filtro C no construtor Delphi fixado durante a busca de
  exceção: quatro frames físicos, 100 pares, 800 entradas, 400 retornos e
  400 unwinds. Eventos brutos comprovam profundidade e soma dos intervalos
  externos, sem multiplicar tempo pela recursão. Não certifica recursão Pascal.
- O adaptador de referência drena entre grupos de 32 pares usando o writer real.
  O SHA inicial saturou o ring síncrono; a correção manteve AP_CAPACITY=1.024 e
  todos os 100 pares. Não aumentar buffers nem repetir o SHA antigo para ocultar
  perdas. Artefatos `reference-delphi-nested.json` e `...-metrics.ndjson`.
- CRT com saves locais usa shadow CFI composta, somente v1: prologue/CodeOffsets
  até 255, slots combinados até 255. Scopes/landings ficam após stores e antes
  das restaurações. RtlVirtualUnwind confere saves primários/locais e retorno.
- APHOOKK aceita gaps inacessíveis de até 16 NOP/INT3 de um byte com cleanup/CRT.
  Verifica fluxo, bytes carregados e a entrada runtime real do secundário.
  Código fonte mantém fillers; clone conserva offsets com NOPs. DLL antiga é
  recusada antes do payload. Métodos auxiliares precedem os alvos para conferir
  o segundo stride. Modos 31/32 cobrem catch/finally com e sem saves locais;
  33/34 exigem cleanup original, módulo/runtime/PC/HandlerData e contabilidade.
- C já tem comparação de custo, recursos, saturação e endurance de uma hora por
  modo (run 45257756767). Isso não encerra a medição Delphi do #61.

## Ambiente e retomada prática

Git comum: `/workspace/work/AntiPessimizerV2/.git`. Todas as worktrees devem ser
preservadas. `AntiPessimizerV2` é main e pode precisar de fetch/fast-forward.
Mais recentes: `AntiPessimizerV2-scoped-local-saves`, `...-nested-reference`,
`...-handoff-113`, `...-scoped-padding`, `...-cleanup-padding`, `...-final-handoff`
e a Delphi acima. Conferir remoto/alterações antes de editar.

```sh
export PATH=/workspace/work/toolchains/go/bin:$PATH
export GOCACHE=/workspace/work/cache GOPATH=/workspace/work/gopath
```

Go 1.27.4; `/usr/bin/go` é um stub. MinGW:
`/workspace/work/toolchains/mingw/root/usr/bin/x86_64-w64-mingw32-gcc-posix`.
Avisos .pdata/.xdata preexistentes não são erros C. Cross-build não substitui
Windows. Nos blocos complexos usar testes/vet/race apropriados e cross-vet/build;
para ajustes triviais, agrupar sem repetir suítes locais a cada edição.

Original `/workspace/work/reference/AntiPessimizerDLL.dll`, SHA256
`1c1bf9288a3bfd05303f2b9a86d29693c0a449e716f575a25a59059f1c0d02b5`.
Fonte `/workspace/work/reference-source`, revisão
`ab67a710f152a25deef7593b8b18e59fa7827979`. Não versionar binários/scratch.
O scratch reference-scan pode apontar para worktree antiga; não usá-lo como
relatório da main sem conferir seu go.mod e endereços de alocação.

GitHub: conector/CLI autenticados como proprietário. Publicar o resultado dos
checks numa chamada concluída e solicitar merge em outra com expected_head_sha;
a revisão automática já usou estado antigo numa chamada agregadora. Conferir
pós-merge. O CLI não baixou um artefato por redirect 403; o conector conseguiu.
Manter atualizações concisas ao usuário durante trabalho prolongado.

## Bloco de endereços estáticos e ASLR após #117

Main #117: `2f6cf9a62b11fc7a78ec1b0507eab1ade5450b15`, árvore
`568b0b862a6ee64e1f453f68378e6b16cc60dc12`, igual ao head aprovado
`d4db72d23b9ee3bd38c9a2dd5de700c6575fb9e1`. CI Go pós-merge 46045630902 e
owner 46045630658 aprovadas. Não reaplicar a redução de CI duplicada.
PR #61 foi atualizado para `e61ea30dd14246b1c5e76cf8109a25ce61b7ac21`; cinco
checks públicos aprovados (Go 46045708243). A execução licenciada 46045701608
foi reconsultada em 01/12: cancelada, sem passos executados. Não é certificação.
Consultar o head remoto e sincronizar a aceitação após novas implementações.

Worktree `/workspace/work/AntiPessimizerV2-static-address-tails`, branch
`feat/relocated-static-tail-addresses`, implementa um único bloco: índice PE de
relocações e aplicação de DIR64 somente em literais MOV de 64 bits conferidos;
tail estática por registradores voláteis, cargas LEA/MOV e CMOV com ambos os
destinos selecionados, mais epílogos de um destino. Source corresponde ao que
o loader carregou; snapshot continua imutável. Mantém APHOOKA para conclusão
física da cadeia, sem criar novos callbacks ou trocar o slot original de retorno.
Sete formas nativas adicionais, getter absoluto e oráculo de unwind acompanham
os testes portáveis de metadados/ASLR/concorrência. Exigir comparação Windows e
checks do SHA exato antes do merge. O corpus estático original continuou em
8.656 planos comuns, 113 tiny e 523 scopes; isso não mede paridade de execução.

## Evidência de build Delphi após #118

#118 integrado como `39734ec346a423daea95a1cafc96921fba09e9e8`, árvore
`e6209224da7e8e812bb8704bc7de82b30a33628a`, idêntica ao head aprovado
`4bf1b6a94eb2025531673d5b3bfd968ea58280f4`. Os cinco checks do head passaram.
Pós-merge Go 46637728326 e autoria 46637728415 aprovados.
Não reaplicar os literais DIR64 e tails voláteis desse bloco.

`scripts/collect-delphi104-evidence.ps1` coleta uma lista explícita de 18 outputs
próprios (EXE/TDS/MAP, logs de compilação e verificação), com SHA do checkout,
hashes e ausências explícitas em `build-evidence.json`. Não executa o compilador
nem copia sua instalação/licença. Arquivos excessivos, links e destinos já
existentes são erros registrados. O teste público usa bytes sintéticos e cobre
build parcial/ausente, hashes, allowlist, limites e redirecionamento; não é
certificação Delphi. A aceitação #61 deve chamar o coletor com `always()`, limpar
outputs do runner antes do build e preservar catálogos/stderr mesmo na recusa.
Manter o draft e o gate licenciado; sincronizar esta main antes de publicar #61.

O primeiro head da coleta passou no teste próprio no Windows, mas falhou no
download da referência: Invoke-WebRequest com repetição automática reutilizou
uma requisição já enviada. `Receive-ReferenceArchive` cria uma chamada nova por
tentativa e apaga respostas parciais. Tamanho/SHA-256 continuam obrigatórios;
conteúdo divergente falha imediatamente. O teste de transporte injeta falhas
transientes/permanentes e conteúdo alterado; o ensaio real continua baixando a
release fixada e verificando também o hash da DLL antes de executar.


## MOV absoluto após #119

#119 integrado como `16c2ab0c72d21db333ac5ab07ffc290820ad2589`, árvore
`90ec8789a2f0caa856d48ec937b98ed813908594`, igual ao head aprovado
`56beaa5a480ef31019a96d6f26337752fa6bc760`. Cinco checks aprovados.
Pós-merge Go 46639557927 e autoria 46639557938: conferir antes de encerrar.
A correção de download passou também em um download real local com o hash fixado.

Worktree `AntiPessimizerV2-absolute-memory`, branch
`feat/verified-absolute-memory`: amplia DIR64 para MOV moffs64 do acumulador e
literais em registradores preservados, sem RSP. A validação existente de
registradores/frame continua ativa. Getter da fixture de tails agora salva,
clobbera e restaura os oito não voláteis e verifica load/store absoluto;
comparação baseline/instrumentado existente exige os resultados por thread.
Testes portáveis de fixup/negativos, race, cross-vet/build e compilação MinGW
acompanham um oráculo Windows de unwind por registrador/fase. Exigir o SHA exato
na CI; não contar isso como encerramento de um novo gate ou certificação Delphi.

#61 tem trabalho local commitado, ainda sem push, em
`AntiPessimizerV2-delphi104`: `7c90d2cf1752b035d378bbc33a7aaa81e17984bb`.
Inclui main #118, preservação de evidência em falhas, limpeza de outputs antigos,
manifesto inicial com SHA/hashes e conferência NoSymbols sob ASLR. Catálogos e
resoluções/stderr são gravados antes das validações. Sincronizar a main final
para obter o coletor e o downloader de #119 antes do push consolidado.
Autoria/committer Gabriel Teiga conferidos; hooks continuam ativos.


## Cadeias Delphi após #120

Main real `b8f114bfe77891811d26c2426aa4df4e6b32120b`, árvore
`6e4624201e5396cb5754e03caa7b201d44a23411`, igual ao head #120 aprovado
`754a7532b0d0309588ab3a2fbe6e81138244e009`. Pós-merge Go 46640821013 e
owner 46640821016 aprovados. #61 remoto está em e6668935025502ae196585578fd4126def940884,
com cinco checks públicos aprovados; licenciado 46641274419 segue sem runner.
A retomada consolidada está na branch #61; consultar seu head remoto antes de agir.

Worktree `AntiPessimizerV2-delphi-chain`, branch `feat/verified-delphi-scope-chains`:
libera somente scopes Delphi conferidos com CHAININFO v1 contíguo e nenhuma
ação local. Gaps/saves locais Delphi continuam bloqueados. Prova automatizada
usa uma cópia derivada da DLL fixada, alterando exclusivamente metadados de
.pdata/padding zero; seções executáveis são comparadas byte a byte. Não é
compilação nova nem certificação Delphi 10.4. Cadeias de três fragmentos usam
links ao primário/anterior. CI precisa comparar retorno/catch tipado/reraise e
busca aninhada no handler real, com contagens/ticks e source runtime entry
conferidos pelo validador nativo de produção. Relatórios derivados têm hash
próprio e proveniência, sem sobrescrever relatórios da release original.
Exigir todos os checks no SHA exato e CI pós-merge; manter autoria Gabriel Teiga.


## Custo real da referência após #121

#121 integrado em `e3c243122dedb4c1ddba0dcfa54344df13cc13b1`, árvore
`137cfdc4d3c55c4e2aac9e582ce870e3ef774ecd`, igual ao head aprovado
`6ec95f66e348d46af08fa61dcbf3d9b4cb4012d2`. Cinco checks aprovados.
Pós-merge Go 46648281452 e owner 46648281395: reconsultar. Não reaplicar cadeias
Delphi contíguas; os três cenários de handler real passaram no Windows.

Worktree `AntiPessimizerV2-delphi-reference-cost`, branch
`test/real-delphi-paired-cost`: comparação de custo no construtor original com
mesmos inputs e captura nativa real. Cinco rodadas alternadas de 20 pares
normal/falha; afinidade em uma CPU, original/cópia aquecidos, dreno fora de QPC.
O aquecimento instrumentado também é contabilizado: 210 calls/105 returns/105
unwinds. O artefato cost registra ticks/frequência/ordem/afinidade; métricas em
arquivo separado preservam os demais ensaios. Não é custo do consumidor Go nem
certificação de versão; os quatro gates materiais permanecem abertos.
Cross-vet e MinGW com warnings como erros passaram. Exigir CI no SHA exato e
pós-merge. Sincronizar o #61 com a main final em um único push consolidado.
