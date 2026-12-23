# Plano e estado de implementação

Atualizado em 23 de dezembro de 2026. O alvo é **Delphi 10.4, Windows 10/11 x64**
(Intel ou AMD). Linux valida o núcleo portável. O README é a entrada de uso;
este documento organiza as entregas e os critérios que ainda faltam.

## Entregue

| Área | Comportamento atual | Evidência |
|---|---|---|
| Núcleo de sampling | Janelas, correlação PID/TID, perda explícita, histórico limitado e snapshots imutáveis | Testes Go/race e ETW real sobre carga própria no Windows |
| Símbolos | TD32/TDS FB09/FB0A, procedimentos, unidades Pascal por contribuição de código/diretórios globais, diretórios encadeados, nomes Delphi suportados e conversão por BaseOfCode | Casos derivados da JCL da revisão fixada, testes de corrupção/fuzz e TDS sintético ligado ao EXE de laboratório com duas seções de código |
| Aliases de símbolos | Intervalos exatamente iguais compartilham nome primário/ID; nomes e unidades alternativos preservados na busca | Ordem de FindProc da JCL, testes de TD32/ASLR/catálogo/CLI, limites de metadados e janela Windows |
| Arquivo e linha TD32 | `symresolve --source` resolve o endereço observado via `sstSrcModule` em símbolos embutidos ou sidecar | Layout da JCL fixada; fixtures verificam limites, conflitos, ASLR e duas linhas no mesmo procedimento |
| Preferências do viewer | Caminho do EXE, filtros de resultados/símbolos, nomes das unidades inteiras, unidade de tempo, visibilidade, largura e ordem das colunas e desconto QPC por chamada na apresentação persistidos por usuário | Roundtrip/limites/corrupção e janela Windows reaberta; arquivo desconhecido preservado ao usar padrões |
| Diagnóstico do viewer | Histórico limitado de estados, erros de conexão e operações da janela, com cópia para a área de transferência | Teste portável de retenção e smoke do painel Win32 |
| Coletor/viewer | Processos independentes, Named Pipe local, seleção/start/stop, filtros, tabela virtual, histórico, salvar/replay e comparação de sampling | Executáveis Windows, integração ETW e smoke da janela |
| Contabilidade de chamadas | Calls, tempos inclusivos/exclusivos, médias, recursão, instâncias de thread, unwind, Clear e perdas | Semântica conferida em CoreProfiler; testes determinísticos e callbacks C/QPC |
| Captura sem SDK no EXE | Lançamento próprio, barreira no ponto de entrada, DLL nativa, verificação do código original, finalizadores e cancelamento | EXE C sem imports do profiler, três threads e finalizador, fluxo até o viewer |
| Frames, chamadas e unwind nativo | Cópia do corpo, prólogo/unwind v1 preservados, fragmentos que herdam o frame, inclusive com padding inalcançável, calls/recursão, branches internos e cleanup de exceção | SEH real com handler externo e contagens/tempos por thread, incluindo falha no fragmento secundário antes e depois da instrumentação |
| Controle instrumentado ao vivo | Catálogo pesquisável/paginado, identidades do EXE/catálogo, até 256 procedimentos ou unidades exatas, argumentos e prazo; serviço possui captura e histórico | Lifecycle/concorrência, observador desconectado, GUI, executáveis e instalação conjunta de 256 métodos em 16 threads (4.096 linhas/chamadas) e baseline de memória/handles no mesmo alvo |
| Pré-validação de seleção | Imagem/tabela PE preparadas uma vez por lote; mesmo planejador da instalação, relatório por ID no catálogo/CLI e rejeição antes de abrir o processo | Testes de instruções/handlers não suportados, imagem alterada, histórico preservado e seleção pela janela |
| Clear nativo | Barreira entre todos os produtores, drenagem anterior ao marcador, reinício dos frames abertos, ACK após publicação | PR #22: duas limpezas com seis frames abertos em três threads; recursão/SEH posteriores e RPC real |
| Métodos escalares sem frame | Aritmética inteira/condições/conversões SSE e home slots Win64 limitados | Programa Windows exige seis argumentos, retorno inteiro/double e contagens em três threads |
| Operações de memória | MOVS/STOS em frames verificados; LOCK em operações de memória permitidas, XADD, CMPXCHG e CMPXCHG16B com frame verificado | Testes de bytes/contagens, zero/remainder, sucesso/falha de CAS, contador compartilhado de 64/128 bits, access violation em REP e operandos CAS nulos/desalinhados |
| Identidade nativa de frames | ID/RSP de entrada em pilha limitada por thread; fechamento por frame físico durante unwind repetido | ABI nativa preserva argumentos e slot original; AV em RBP com bias e demais testes de recursão/Clear/collision |
| Cleanup original | Encaminhamento UHANDLER-only com PCs e metadados de origem; protocolo exige DLL compatível | Alvo C/assembly cobre retorno, saída antecipada, limpeza excepcional e exceção na própria limpeza; não comprova o compilador Delphi |
| Controle/status SSE | MXCSR salvo/restaurado ao redor dos helpers; LDMXCSR/STMXCSR com validação normal de memória | Helper nativo clobbera status; setter/getter em três threads preservam todos os modos de arredondamento e 44 chamadas por método/thread |
| Tail calls selecionadas | Em métodos sem handler, salto direto ou via R11 para endereço comprovado, incluindo epílogos conferidos. Com unwind vazio, a escolha entre dois alvos também pode usar Jcc ou CMOV. Retorno original preservado | Alvo Windows exige seis argumentos, recursão mútua, contagens por destino, fechamento normal/excepcional e conservação de QPC |
| Métodos até 8 KiB | Strides limitados de 32 KiB no APHOOK8; versões antigas recusam planos maiores | Programa Windows de quase 8 KiB com retornos/calls/unwind e instalação conjunta de 64 strides |
| Métodos pequenos | E9 rel32 de cinco bytes quando próximo. Funções folha de 1 a 4 bytes usam um único breakpoint no lançamento próprio | Alvos Windows conferem seleção, função vizinha, breakpoint da aplicação e chamadas por thread |
| Threads nativas de longa duração | Fim real por EXIT_THREAD, proteção contra TID reutilizado e pool de 64 rings reutilizáveis | 300 instâncias Windows com contagens/tempos/SEH preservados, sem crescimento do pool |
| Despertar da drenagem | Sinal coalescido por publicação no cooperativo; rescan antes de aguardar, mantendo polling no lançamento próprio | Cada chamada da fixture chega ao núcleo com a captura aberta, sem depender do drain final; startup/retirada repetidos no Windows |
| Comparação instrumentada | Seleção completa no contrato v2, compatibilidade de binário/método/relógio, totais por procedimento e médias ponderadas entre snapshots | Testes de épocas/threads/overflow, GUI e executáveis diretos versus serviço |
| Unidades de tempo | ns, us, ms, s e ticks na apresentação, preservando dados e ordenação | Testes de valores exatos/grandes, CLI e seletor Win32; ticks QPC não são ciclos de CPU |
| Perdas nativas quantificadas | Envelope v3 preserva contador observado e origem; CLI/GUI informam mínimo perdido | Testes de perda após chamadas completas/abertas, precisão u64, monotonicidade, arquivo/modelo e saturação Windows |
| Carga e limites de recursos | Baseline/instrumentado com 320 vidas de thread/32.001 chamadas; 32 capturas por bloco, dez repetições com recursos do coletor medidos e observador limitado | CI Windows exige zero DebugObjects após retirada; grava Native-stress; saturação deliberada deve falhar com perda explícita e métricas incompletas |
| Leituras de contadores nativos | Loads lock-free com ordenação seq_cst; atualizações/barreiras Interlocked mantidas | Comparação Windows com variante RMW, ordem alternada e contagens/checksums completos |
| Custo em carga controlada | Três pares baseline/instrumentado, ordem alternada, uma/três threads; relógio interno ao loop e artefato bruto | Checksums iguais, chamadas/finalizador exatos e captura completa; sem limite artificial de desempenho do runner |
| Preferências e diagnóstico da referência | Chaves do config e nomes de unidades selecionadas preservados independentemente, layout e diagnóstico | [Mapa conferido](phase0/preferences-parity.md), migração, alternância e reabertura Win32 automatizadas |

As métricas instrumentadas são cumulativas por época de Clear. Navegar no
histórico nunca soma snapshots cumulativos. Sampling continua contando amostras,
sem converter esse valor em chamadas ou duração por chamada.

## Acompanhamento do progresso

A tabela acima reúne 30 blocos entregues no subconjunto documentado; os quatro
blocos abaixo ainda têm critérios abertos. A contagem simples dá 30/34, cerca
de 88%, com peso igual por bloco. Esse índice não mede esforço restante,
cobertura de execução, compatibilidade de compilador nem porcentagem de
paridade com o original. Novos casos de código podem ampliar um bloco sem
encerrar seu critério de aceitação. A conclusão exige fechar os gates materiais,
incluindo a execução Delphi 10.4 e suas medições de custo/operação prolongada.

## Próximos blocos para paridade

1. **Handlers de linguagem Delphi.** O plano aceita unwind v1 sem handler ou
   com cleanup UHANDLER-only, preservando os metadados originais e a tradução de
   endereços. A infraestrutura de captura/retomada já traduz scopes CRT reconhecidos (EHANDLER e EH/UH), mantendo a identidade física dos frames. O handler Delphi da revisão v0.3 tem fingerprint conferido e scopes catch-all/finally e capturas tipadas traduzidos; outras variantes continuam rejeitadas. É necessário
   preservar a busca do handler, seu cleanup e a retomada de execução, incluindo
   exceções aninhadas/recursivas, sem falsificar métricas nem quebrar o programa. O #113 já exige quatro frames reentrantes do construtor Delphi fixado durante a busca da exceção, com 800 chamadas/400 unwinds e ticks conferidos por eventos brutos; a reentrada é conduzida por C e não certifica recursão Pascal.
2. **Cobertura de código e metadados.** Ampliar somente com casos conferidos:
   unwind encadeado com ações além de saves locais `SAVE_NONVOL`, `SAVE_NONVOL_FAR`, `SAVE_XMM128` e `SAVE_XMM128_FAR` (MOVAPS/MOVUPS/MOVAPD/MOVUPD/MOVDQA/MOVDQU, com alocação primária ALLOC_SMALL/ALLOC_LARGE, saves primários GPR/XMM e pushes/frame register conferidos; CALL direto com área Win64 livre e branches limitados ao corpo depois dos saves), handlers além do cleanup UHANDLER-only, dos scopes Delphi conferidos em cadeias sem saves locais, inclusive padding inalcançável limitado e dos scopes CRT conferidos (inclusive com saves locais e CFI shadow limitada a unwind v1) em fragmentos que herdam o frame, ou lacunas além de padding inalcançável (inclusive antes de saves locais sem handler; cleanup UHANDLER-only, CRT e Delphi conferido com gaps de NOP/INT3 até 16 bytes exigem APHOOKK),
   outras versões de unwind, epílogos e instruções ainda recusados. Saltos diretos
   e saltos por registradores voláteis para destinos estáticos já aceitam epílogos ADD/LEA e POPs
   conferidos, inclusive reloads de saves primários GPR/XMM NEAR/FAR em slots
   independentes dentro da alocação. Literais MOV r64,imm64 (exceto RSP) e cargas/stores do acumulador com moffs64 marcados com DIR64 seguem a base carregada, incluindo registradores preservados em frames verificados; campos de relocação não comprovados são recusados. Duas cargas estáticas por LEA/MOV e CMOV permitem escolher entre entradas
   selecionadas, inclusive antes de epílogos ADD/LEA e POPs conferidos. Uma tabela interna de ponteiros `DIR64` admite índices
   conferidos. Índices de bitsets estáticos admitem AND/MOVZX byte/word ou BSF/BSR com zero excluído por guard e preservação local conferida; caminhos que convergem exigem limites independentes em todos os predecessores, com SHR imediato e orçamento de análise limitado. Caminhos desconhecidos continuam recusados. Outros formatos de tabelas, destinos dinâmicos e layouts TD32
   adicionais continuam pendentes.
   O corpo Move de 614 bytes do original tem reconhecimento próprio: suas
   cargas/stores YMM de 32 bytes, SFENCE e VZEROUPPER conservam os bytes e a
   seleção obrigatória do destino escalar. Não habilita AVX geral nem vectorcall.
3. **Compatibilidade Delphi demonstrada.** As fixtures de integração atuais são
   C/GCC para o fluxo completo. Um ensaio separado compara vinte e seis rotinas conferidas
   da DLL Delphi original com seus corpos relocados; não inclui TDS. Um ensaio separado exige captura/retomada/reraise com o handler real da mesma DLL, inicializando seu RTL num filho próprio; ele cobre um construtor e a worker real com catch tipado Exception, sem certificar uma versão inteira do compilador.
   Exigir evidência reproduzível
   para prólogos, métodos, exceções e bibliotecas efetivamente suportados. A fixture
   Delphi própria está em testdata/delphi/ProfilerLab; não declarar uma versão
   inteira compatível por testes sintéticos ou leitura estática.
4. **Custo e operação prolongada.** Medir baseline e instrumentado, chamadas/s,
   perda, latência, memória e crescimento em seleções/threads representativas.
   O CI mede pares em loop C e 20 rodadas de reutilização com memória/handles e
   saturação deliberada. O workflow Native endurance permite pares no mesmo alvo
   C com até duas horas por modo, com memória, handles, perdas e cadência de
   publicação. O primeiro par de uma hora por modo no Windows registrou 108.001
   chamadas esperadas e medidas, zero perdas, 12.683 snapshots ao vivo e
   intervalo máximo de 364,22 ms entre publicações. O alvo instrumentado terminou
   com os mesmos 49 handles e 4 KiB a mais de memória privada que no início.
   A taxa de 30 chamadas por segundo foi definida pelo ritmo da carga.
   [Execução e relatório bruto](https://github.com/gabrielteiga/AntiPessimizerV2/actions/runs/45257756767).

   Um ensaio adicional na DLL Delphi fixada compara cinco rodadas pareadas do
   construtor com retorno normal/falha, aquecimento e ordem alternada. Confere
   contagens e guarda QPC/afinidade brutos, excluindo drenagem/consumidor Go.
   Esse custo restrito do bridge não substitui o overhead da aplicação própria.
   O workflow Original Delphi endurance prepara também pares de até duas horas
   por modo sobre a mesma rotina real, com CPU/memória/handles por segundo e
   contagem exata; a CI comum executa smoke de seis segundos por modo. A taxa
   de 30 calls/s é imposta pela carga. O resultado longo precisa ser consultado
   antes de anunciar estabilidade; não certifica o compilador alvo. O primeiro
   longo do construtor passou em contagens/handles, mas mostrou crescimento
   privado também no baseline. A [análise](phase0/reference-delphi-endurance.md)
   mantém esse limite explícito. A comparação seguinte usa EReadError capturada
   na própria worker Delphi. A fonte também revela streams/writers não liberados
   a cada reinvocação dessa worker, então ela permanece diagnóstica. Um terceiro
   cenário usa apenas chamadas válidas do construtor com buffer do chamador, sem
   essas recriações ou falha nula. A CI curta exige os três e guarda relatórios
   separados. O longo normal47924226315 terminou com zero crescimento privado
   em todas as amostras instrumentadas e handles97→97; a worker47916912928
   cresceu nos dois modos. A evidência é restrita ao bridge, não ao EXE10.4.

   O ensaio automatizado de Delphi 10.4 prepara a mesma comparação de custo e
   operação prolongada. A evidência em Delphi depende da execução no runner
   licenciado. O relatório mantém os resultados medidos de cada modo. Sampling
   e instrumentação mantêm metodologias próprias. Limites atuais de seleção e
   buffer só aumentam junto dessas medições.
   [PR #61](https://github.com/gabrielteiga/AntiPessimizerV2/pull/61).
O bloco de preferências/diagnósticos do fluxo principal foi reconciliado com o
config e a seleção de unidades da referência e está entregue. O mapa e os testes
estão em [Preferências da referência](phase0/preferences-parity.md). Attach a
processo arbitrário e DLLs/BPLs continuam fora do launcher de EXE acordado.

Não há paridade completa enquanto esses gates materiais estiverem abertos.

## Forma de trabalho

Por instrução do usuário, executar autonomamente: consultar a revisão fixada do
AntiPessimizer, transformar os comportamentos esperados em testes e agrupar
recursos relacionados em blocos funcionais completos. Não pedir compilação,
fixtures ou validação manual intermediária ao usuário. Só solicitar avaliação
manual depois de pronto o funcionamento principal acordado.

Toda implementação passa por branch e PR. Exigir testes Linux/core/race e Windows
nativo, ETW, GUI, executáveis e empacotamento aprovados no **commit exato** antes
do merge. Falhas de comportamento são corrigidas; testes desatualizados são
atualizados quando a especificação do recurso muda, preservando sua cobertura.
A pipeline tem timeout e diagnóstico para impedir esperas indefinidas.

Por instrução do usuário em 27/11, agrupar implementação e regressões por bloco
funcional; ajustes triviais não disparam novas suítes locais. Executar verificações
locais nos blocos complexos e nos pontos de integração relevantes. A CI obrigatória
do head exato e o pós-merge continuam sendo exigidos. A suíte Go completa roda
uma vez por candidato de PR e em cada merge da main, eliminando a duplicação
push/PR nas branches. Checkout e pacote usam o SHA candidato explicitamente;
o candidato precisa incorporar a base atual do PR. Autoria permanece verificada
em todo push e PR. A suíte Windows habilita as fixtures nativas no teste global;
o script de integração reaproveita esse pré-requisito e mantém os cenários CLI
e as repetições dirigidas de startup/retirada, sem repetir toda a família Producer.
Executado isoladamente, o script continua rodando essa família por padrão.

A política de qualidade inclui gofmt/vet, limites de memória e cardinalidade,
ownership das goroutines, cancelamento com espera de encerramento, dados imutáveis
e perdas explícitas. Mudanças de código no alvo só ocorrem no processo próprio e
na barreira de inicialização; nunca anunciar suporte por apenas decodificar bytes.

## Referências e decisões

Consultar [o mapa do original](phase0/antipessimizer-reference.md) e a revisão
fixada antes de resolver novamente semântica/formato. A [especificação inicial](ESPECIFICACAO_GO_PROFILER.md)
continua válida em seus valores de engenharia; a decisão posterior do usuário
sobre contagens/tempos torna instrumentação obrigatória, superando seu status
inicial de opcional. Não portar a JCL inteira nem confundir módulo TD32 com DLL.

[Instrumentação e limites](instrumentation.md), [produtor nativo](native-producer.md),
[protocolo ao vivo](live.md), [TD32](td32.md) e [auditoria de fidelidade](phase0/hoshoyo-fidelity-audit.md).
