# Programa Delphi para testar o profiler

Projeto console próprio, sem componentes de terceiros, banco ou serviços.
Alvo: **Delphi 10.4, Windows 10/11 x64**. O `.dproj` usa as opções de debug
observadas no projeto AntiPessimizer, com configurações separadas para símbolos.
Ainda não compilado neste ambiente Linux; os comandos Windows abaixo estão
preparados para validação, não foram apresentados como executados.

## Abrir e executar

1. Abra `ProfilerLab.dproj` no Delphi 10.4.
2. Selecione **Windows 64-bit** e a configuração **Symbols**.
3. Execute **Build**, depois rode `bin\Symbols\ProfilerLab.exe` fora do debugger.

O programa imprime seu PID, espera 10 segundos, passa 2 segundos ocioso,
executa a rotina A, depois B, depois ambas em threads separadas e termina.
A duração dos cálculos depende da máquina. A fase paralela libera duas threads
pelo mesmo evento; isso não garante execução simultânea em um único núcleo.

Para compilar as duas configurações e executar verificações automáticas, abra
**RAD Studio 10.4 Command Prompt**, entre nesta pasta e execute:

```bat
build.cmd
```

O script usa MSBuild/Delphi já instalados e PowerShell do Windows. Não instala
pacotes nem muda políticas de execução. Se o PowerShell for bloqueado pela
política da máquina, os executáveis podem ser testados manualmente como abaixo.

- `Symbols`: debug/local symbols, debug no EXE, remote debug e MAP detalhado.
- `NoSymbols`: essas opções desligadas, sem MAP, para testar fallback.
- Ambas: otimização ligada, stack frames, range/overflow checks e sem inlining
  nas rotinas de carga; mesmas operações para comparabilidade.

Não usar `Clean` em arquivos de evidência que queira preservar. Build escreve
somente `bin/`, `dcu/` e `logs/`; preserve cada conjunto EXE/MAP/TDS com seu hash.
Não misture símbolos de builds diferentes. Verifique quais arquivos o compilador
realmente produziu: flags de build não comprovam o formato de símbolos.
A configuração NoSymbols ainda registra os endereços conhecidos no log para
conferência humana; o resolver deve usar apenas o EXE e os símbolos disponíveis.

## Validação automatizada da captura Delphi

O workflow **Delphi 10.4 validation** usa um runner Windows x64 com RAD Studio
10.4 licenciado, ferramentas de linha de comando e MinGW. O runner usa o
rótulo `delphi-10-4`; o job depende de `dcc64.exe` e do ambiente do RAD Studio.
Ele executa o build da fixture e segue com `scripts/test-delphi104.ps1`.

O ensaio confere a versão do compilador informada pelas duas configurações, exige
fallback sem símbolos no NoSymbols com módulo/RVA dos endereços observados, compara
os RVAs do catálogo com os endereços observados sob ASLR e verifica arquivo e
linha a partir dos símbolos do build. Depois lança o mesmo EXE com dois métodos
selecionados. `--report` permite gravar o TSV do alvo lançado pelo coletor.
As contagens são comparadas com os TIDs e checksums dos quatro workers.
O relatório guarda versão do Windows e hashes do compilador, EXE e fonte de
símbolos. A aprovação desse ensaio exige sua execução nesse runner.

O modo `--exception-report` executa recursão normal e uma falha tipada na
folha de uma recursão com quatro frames. O caso excepcional passa por dois
blocos `except` aninhados, com reraise no primeiro. Ambos os caminhos
conferem quatro finalizadores. A captura exige oito chamadas recursivas,
quatro saídas por unwind e um retorno normal da rotina que trata a falha.
O workflow guarda os relatórios originais, instrumentados e as métricas.

O checkout e a coleta identificam o SHA exato. Antes do build, os outputs de
execuções anteriores são removidos. Mesmo quando o build ou a pré-validação
falha, o artefato inclui `build-evidence.json`, os EXE/TDS/MAP e logs conhecidos
que tiverem sido produzidos. O manifesto registra hashes e arquivos ausentes;
catálogos JSON e stderr são preservados antes de validar o resultado do comando.
A instalação/licença do Delphi não é copiada. Build parcial e coleta aprovada
não são aceitação do compilador. Os gates de símbolos, execução e endurance
continuam obrigatórios para concluir esta validação.


Pushes na branch `test/delphi104-owned` executam o ensaio licenciado no SHA
candidato e medem uma hora por modo. Em execução manual, o input
`endurance_seconds` define a duração dos pares baseline/instrumentado no mesmo
EXE. A carga chama `CPUHotspotA` 30 vezes por segundo, verifica um
checksum determinístico e registra QPC, memória privada, working set e handles.
O ensaio exige contagem exata, zero perdas e snapshots publicados durante o
trabalho. O JSON guarda as medições brutas por modo e o intervalo máximo entre
snapshots. Cada modo aceita de 6 a 7.200 segundos.

## Testes manuais

```bat
bin\Symbols\ProfilerLab.exe --self-test
bin\Symbols\ProfilerLab.exe --iterations 1000 --wait-ms 0
bin\NoSymbols\ProfilerLab.exe --self-test
bin\Symbols\ProfilerLab.exe --iterations 0
```

Os três primeiros devem retornar código 0; o último deve retornar 1 e mensagem
sobre valor inválido. `--self-test` verifica oito resultados conhecidos e os
dois workers reais (dez verificações), retornando `selftest_pass` somente ao
concluir. Também há comparação dos checksums serial/paralelo em cada sessão
normal. `verify.ps1` confere conclusão, checksums, quatro workers, TIDs distintos
na fase paralela e rejeição de entrada inválida em ambos os builds.

Para uma carga maior e mais tempo para iniciar o profiler:

```bat
bin\Symbols\ProfilerLab.exe --iterations 200000000 --wait-ms 30000 > run.tsv
```

`--iterations` aceita 1 a 1.000.000.000 por rotina; `--wait-ms` aceita 0 a 120.000.
A carga é finita. Ctrl+C interrompe pelo Windows; ausência de `session_end`
identifica execução incompleta, que não deve entrar nas comparações.

## O que deve aparecer na coleta

| Fase | Comportamento conhecido |
|---|---|
| startup/idle | Espera via Sleep, pouca atividade de CPU |
| cpu_a | Uma thread executa `LabWorkload.CPUHotspotA` (xorshift32) |
| cpu_b | Uma thread executa `LabWorkload.CPUHotspotB` (aritmética modular) |
| parallel | Duas threads executam A/B; TIDs distintos |

As rotinas têm estados locais, não usam heap nem fazem I/O dentro dos loops.
Logs são emitidos só nas fronteiras. Cada iteração é trabalho da fixture;
**não representa uma chamada de procedimento medida pelo profiler**.
No exemplo de 1000 iterações: A = 269958183; B = 429183498.

TSV contém UTC, QPC, PID, TID, evento, fase, worker, iterações e checksum.
`session_begin` inclui frequência QPC, base carregada do EXE e endereços de A/B.
RVA de entrada = endereço registrado − base carregada. Isso permite confrontar
símbolos reais sob ASLR sem assumir o offset fixo de código `$1000` do original.
O log não inclui tamanho das funções; não derive intervalos válidos apenas por
proximidade entre endereços. O Windows pode reutilizar TIDs entre fases.

Diferenças QPC divididas pela frequência medem tempo decorrido entre marcas,
incluindo algum custo de logging/escalonamento. Não são tempo de CPU exato nem
latência ETW. Compare o mesmo EXE, argumentos e máquina com/sem coleta. Exclua
startup e idle da avaliação do custo computacional, mantendo aquecimento e
repetições conforme o roteiro da Fase 0.

## Escopo

Este projeto fornece um alvo real e verificável. Não contém JCL, DLL injetada,
hooks nem o profiler. A inspeção do AntiPessimizer está registrada em
`docs/phase0/antipessimizer-reference.md` no repositório principal.


Atualizações da branch preservam um ensaio licenciado que já esteja executando;
apenas candidatos ainda pendentes podem ser substituídos na fila. A evidência
de um SHA anterior não aprova o head novo: cada candidato precisa concluir seus
próprios checks, incluindo compilação e endurance licenciadas.


A fixture UTF-8 com BOM inclui o identificador Pascal `AçãoÁrvore`. Cada sessão
normal exige resultado122 para argumento7 e registra seu endereço no campo ASCII
`UnicodeHotspot`. O ensaio licenciado exige esse nome no catálogo, RVA observado
sob ASLR, linha original e uma chamada instrumentada na thread principal, além
do fallback NoSymbols no seu próprio endereço. Salva catálogos/resolver/stderr
antes das assertions e métricas Unicode separadas. Isso está preparado para o
runner licenciado; não é apresentado como compilação já executada no Linux.


O job público `report-contract` executa `scripts/test-delphi104-contract.ps1`
sem Delphi: verifica BOM/identificador Unicode e o leitor TSV com caso válido,
checksum/thread Unicode incorretos, resultado ausente, TIDs paralelos iguais,
compilador errado e checksum de worker alterado. O job licenciado depende desse
contrato; sua aprovação não substitui compilar/executar o EXE real.
