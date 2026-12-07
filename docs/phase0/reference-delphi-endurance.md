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
