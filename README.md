# vigia

*vigia is a small uptime checker written in Go, using only the standard library. A GitHub Actions workflow that triggers its own next run checks every target concurrently, retries before reporting one as down, and publishes a 30-day history as a single JSON file. Target URLs never appear in that file or in the logs.*

O vigia mede se uma lista de sites está no ar e guarda os últimos 30 dias em um `status.json` que uma página consegue ler. Não precisa de servidor nem de banco de dados: o GitHub Actions executa o programa, e uma branch do próprio repositório guarda o arquivo.

Um alvo está no ar quando responde 2xx dentro de 10 segundos. Se a lista trouxer o campo opcional `contem`, o começo do corpo (até 1 MiB) também precisa ter aquele texto, para uma página de erro que responde 200 não passar por boa.

## Como rodar

Com Go 1.25 ou mais novo:

```sh
go run . -alvos alvos.exemplo.json
```

```
site ok=true latencia_ms=45 motivo=""
api ok=true latencia_ms=46 motivo=""
```

O resultado fica em `status.json`, ou no arquivo passado em `-saida`. Sem `-alvos`, a lista vem da variável de ambiente `ALVOS`, no mesmo formato.

Os testes não usam a internet:

```sh
go test -race ./...
```

### No GitHub Actions

1. Copie `alvos.exemplo.json` para `alvos.json` e coloque os seus endereços. O `.gitignore` já deixa esse arquivo de fora.
2. Guarde a lista como segredo do repositório: `gh secret set ALVOS < alvos.json`. Sem ele, o workflow falha de propósito.
3. Crie o temporizador que separa uma medição da outra: `gh api -X PUT repos/{owner}/{repo}/environments/espera -F wait_timer=14`. Em repositório privado, ele depende do plano.
4. Comece: `gh workflow run vigia.yml`. Daí em diante cada execução chama a próxima. Para parar: `gh workflow disable vigia.yml`.

O arquivo sai na branch `dados`, e o navegador lê direto de `https://raw.githubusercontent.com/pedrolucas201/vigia/dados/status.json`.

## O arquivo

Os valores abaixo só mostram o formato:

```json
{
  "versao": 1,
  "medido_em": "2026-12-24T05:00:00Z",
  "servicos": [
    {
      "id": "site",
      "ok": true,
      "latencia_ms": 182,
      "desde": "2026-12-24T05:00:00Z",
      "dias": [{"dia": "2026-12-24", "medicoes": 96, "ok": 95}]
    }
  ]
}
```

- `desde`: quando o serviço entrou no estado atual. Só muda quando `ok` muda.
- `latencia_ms`: tempo até chegar o cabeçalho da resposta, na última tentativa. Com `ok` falso, é o tempo até a falha.
- `dias`: no máximo 30, em UTC, do mais antigo para o mais novo. Dia sem medição não aparece.

## Decisões

**Tentar três vezes antes de dizer que caiu.** Uma falha isolada pode ser só um soluço de rede. O vigia espera 2 s, depois 4 s, e só registra a queda se a terceira tentativa também falhar. O preço é que confirmar uma queda de verdade pode levar até 36 s.

**Um commit só na branch `dados`.** Um commit por medição encheria o repositório de versões que ninguém vai ler, porque o histórico de 30 dias já está dentro do JSON. O workflow recria a branch do zero a cada execução, com force push só nela. Se a busca do arquivo anterior falhar, ele para sem publicar, para não trocar um histórico bom por um vazio.

**Cada medição chama a próxima.** O GitHub [avisa](https://docs.github.com/pt/actions/reference/workflows-and-actions/events-that-trigger-workflows#schedule) que execuções agendadas podem atrasar, e até ser descartadas, quando há muita carga. No primeiro dia rodaram 2 de 59. Por isso o workflow termina em um job que espera 14 minutos e dispara o seguinte. A espera é o temporizador de um *environment*, que não ocupa máquina. O `schedule` continua lá só para religar a corrente se ela parar, e o `concurrency` não deixa existirem duas. Sem o temporizador, a corrente para, em vez de girar sem intervalo.

**Endereços em segredo.** O repositório, o arquivo e o log do Actions são públicos, e a lista pode ter um servidor que não deve ser divulgado. O GitHub esconde segredos no log, mas [a documentação](https://docs.github.com/pt/actions/reference/security/secure-use#use-secrets-for-sensitive-information) avisa que isso pode falhar com dados estruturados, como JSON. Por isso a proteção fica no programa: os erros do `net/http`, que trazem a URL, viram motivos fixos (`http 503`, `tempo esgotado`, `dns`, `conexão` ou `texto não encontrado`), e os testes conferem que o endereço não aparece em nenhum desses casos. O `id` é público.

**Alvo fora do ar não é erro.** É o dado que o programa foi buscar, então ele sai com 0. O código 1 fica para quando o próprio vigia não consegue trabalhar, como em uma lista inválida, e aí sim o workflow fica vermelho.

## Limites

- **O intervalo é aproximado.** São 14 minutos de espera mais o tempo da execução, e o GitHub não promete hora exata. Por isso a disponibilidade de um dia é `ok / medicoes`, sem contar com um número fixo de medições.
- **O workflow pode ser desligado.** A [documentação](https://docs.github.com/pt/actions/reference/workflows-and-actions/events-that-trigger-workflows#schedule) diz: "Em um repositório público, os fluxos de trabalho agendados são automaticamente desabilitados quando nenhuma atividade do repositório ocorreu em 60 dias." Ela não diz se o push do próprio workflow conta como atividade, então é melhor não contar com isso. Para religar: `gh workflow enable vigia.yml` e `gh workflow run vigia.yml`.
- **Queda curta pode passar em branco.** Entre uma medição e outra ninguém está olhando.
- **Um ponto de vista só.** A medição sai da rede do GitHub. Se o problema for nela, todos os alvos aparecem fora do ar.
- **O navegador pode ver um dado um pouco velho.** O `raw.githubusercontent.com` responde com cache de 5 minutos.
