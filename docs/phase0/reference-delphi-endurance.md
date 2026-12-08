# Endurance da DLL Delphi fixada

O [run 46656529504](https://github.com/gabrielteiga/AntiPessimizerV2/actions/runs/46656529504)
executou no SHA `03ddab99debf0dee6d9df9b80b3fbef8a6eaf753`. O artefato
`Original-Delphi-endurance-46656529504`, ID 15504562406, contém os dados brutos.
O [resumo verificável](data/reference-delphi-endurance-46656529504.json) identifica
hash do relatório, imagem e contagens. Não é certificação Delphi 10.4.

Uma hora por modo sobre o construtor RVA a930 produziu:

| Medida | Baseline | Instrumentado |
|---|---:|---:|
| Chamadas no intervalo medido | 108.000 | 108.000 |
| Observações de recursos | 3.601 | 3.601 |
| Crescimento privado (bytes) | 131.223.552 | 90.615.808 |
| Handles inicial/final | 98 / 98 | 98 / 98 |
| CPU user + kernel (s) | 0,953125 | 3,000000 |

Incluindo aquecimento, a captura fechou 108.010 chamadas: 54.005 retornos e
54.005 unwinds, sem incompletude ou frames abertos/abandonados. O workflow
validava contagens e handles, registrando memória sem impor um budget.
**O resultado não comprova memória limitada.** O crescimento também no baseline
impede atribuí-lo isoladamente à instrumentação.

Esse cenário produz uma exceção Delphi capturada pelo handler C externo; seu
caminho de catch não contém uma liberação explícita pelo RTL Delphi. A próxima
comparação usa a worker original RVA 191700: recebe comandos válidos/truncados,
produz EReadError e captura Exception dentro do próprio código Delphi. Isso
exercita o encerramento normal do bloco except e distingue os caminhos de posse
da exceção. Não se chama um destrutor ou rotina RTL por RVA presumido para
mascarar o crescimento. O construtor permanece disponível como diagnóstico.

O workflow longo passa a selecionar `typed-worker` por padrão e preserva
`constructor` como opção. A CI comum executa ambos por seis segundos por modo.
A worker exige todos os retornos, zero unwind da rotina que captura internamente
e a contagem exata de EReadError observada pelo VEH, além dos mesmos dados de
CPU/memória/handles. Os relatórios de cada carga têm nomes e identidade separados.
Uma execução longa nova ainda precisa terminar e ser analisada antes de concluir
qualquer critério de estabilidade.


## Limite adicional da worker e cenário normal

A revisão da fonte fixada `ab67a710f152a25deef7593b8b18e59fa7827979`,
`delphi/AntiPessimizerDLL.dpr`, encontrou que Worker cria sendstream/sendwriter e
recvstream/recvwriter no início e retorna sem Free dessas instâncias. O ensaio
reinvoca Worker por chamada, substituindo esses globais. A captura interna de
EReadError resolve a posse da exceção, mas não a duração de vida desses objetos.
Por isso nem esse cenário pode demonstrar isoladamente memória limitada do
profiler. O run47916912928 é preservado como diagnóstico; seu resultado ainda
precisa ser observado, sem atribuir antecipadamente um crescimento específico.

O cenário adicional `constructor-normal` usa duas chamadas válidas por par ao
construtor original em RVAa930, com objeto de128 bytes pertencente ao chamador e
DL=0 (sem NewInstance). Confere retorno, byte inicializado e campo de monitor
nulo, zerando o buffer entre chamadas. Não executa o construtor com ponteiro nulo
nem reinicializa Worker. Aguarda a thread original terminar e fecha seu cliente
de pipe antes do aquecimento/baseline. Não chama destructors por RVA presumido.

Mantém a mesma cadência de30 calls/s, cinco pares de aquecimento instrumentado,
CPU/handles/memória por segundo e drenagem fora de QPC. Para Nsegundos há
`10+30*N` calls e returns, zero unwinds/capturas; baseline tem `4+15*N` pares e
instrumentado `5+15*N`. Exige completude e identidade `constructor-normal` e
produz `reference-delphi-endurance-normal.json` e métricas separados. As três
cargas seguem no smoke curto; `both` preserva os dois cenários anteriores e o
novo default `all` inclui os três. O workflow permite selecioná-los separadamente.
Nenhum resultado longo novo é declarado antes da execução e análise. Isso não
substitui o EXE próprio compilado e medido em Delphi10.4.


## Resultados longos analisados em 08/12/2026

Ambos os runs terminaram success e cada um executou 3.600 segundos por modo,
com 3.601 observações por modo,108.000 chamadas medidas e108.010 entradas/retornos
instrumentados incluindo aquecimento, zero unwinds e métricas completas.

| Cenário/run | Modo | Crescimento privado | Handles | CPU do processo |
|---|---|---:|---|---:|
| constructor-normal / 47924226315 | baseline | -98.304 bytes | 97→97 |0,109375 s |
| constructor-normal / 47924226315 | instrumentado |0 bytes | 97→97 |0,203125 s |
| typed-worker / 47916912928 | baseline |1.146.003.456 bytes | 124→124 |108,453125 s |
| typed-worker / 47916912928 | instrumentado |999.415.808 bytes | 124→124 |9,328125 s |

No construtor válido, todas as amostras instrumentadas mantiveram exatamente
510.713.856 bytes privados. O baseline variou de510713856 a510894080 bytes. Essa
execução demonstra estabilidade do alvo com o bridge residente nesse cenário
restrito, em uma thread e 30 calls/s; não comprova memória de toda aplicação,
consumidor Go ao vivo ou compilador Delphi 10.4. Os pares usam ordem fixa e os
relógios brutos excluem drenagem; não extrair uma taxa geral de overhead/speedup.

A worker confirmou crescimento grande nos dois modos. A fonte identifica a
recriação de streams/writers sem liberação, mas esse ensaio não atribui toda
variação observada a uma única causa. As 108.009 EReadError foram capturadas
internamente e não houve frames abertos/abandonados. Captura correta da exceção
não torna essa carga uma prova de memória limitada do profiler.

Resumos reproduzíveis com SHA da imagem, candidato, hash do relatório e amostras
extremas: [construtor válido](data/reference-delphi-endurance-47924226315.json) e
[worker](data/reference-delphi-endurance-47916912928.json). Artefatos originais:
[execução do construtor](https://github.com/gabrielteiga/AntiPessimizerV2/actions/runs/47924226315)
e [execução da worker](https://github.com/gabrielteiga/AntiPessimizerV2/actions/runs/47916912928).
