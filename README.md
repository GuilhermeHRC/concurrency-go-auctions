# Sistema de Leilões — Fechamento Automático

Sistema de leilões em Go com criação de leilões, lances (bids) e **fechamento
automático de leilões via Goroutines**. Baseado no projeto
[labs-auction-goexpert](https://github.com/devfullcycle/labs-auction-goexpert)
do curso Go Expert (Full Cycle).

## Funcionalidade adicionada: fechamento automático

Quando um leilão é criado (`AuctionRepository.CreateAuction`), uma Goroutine é
disparada em segundo plano (`internal/infra/database/auction/create_auction.go`).
Essa rotina aguarda o tempo configurado em `AUCTION_INTERVAL` e, ao expirar,
atualiza o status do leilão para `Completed` (fechado) diretamente no banco,
sem qualquer intervenção manual e sem bloquear a requisição HTTP que criou o
leilão.

Pontos importantes da implementação:

- A duração do leilão é lida da variável de ambiente `AUCTION_INTERVAL`
  (formato aceito pelo [`time.ParseDuration`](https://pkg.go.dev/time#ParseDuration),
  ex: `20s`, `5m`). Essa é a mesma variável já usada pelo repositório de bids
  para invalidar lances em leilões expirados — reaproveitada aqui para manter
  a duração do leilão consistente em todo o sistema. Caso não esteja definida
  ou seja inválida, o padrão é `5m`.
- A Goroutine de fechamento roda com um `context.Background()` próprio (com
  timeout de 10s para a operação de update), e não com o contexto da
  requisição HTTP que criou o leilão — esse contexto é cancelado assim que a
  resposta é enviada ao cliente, muito antes do leilão expirar.
- `CreateAuction` retorna imediatamente após inserir o leilão; o fechamento
  acontece de forma assíncrona, não bloqueando a thread principal.

### Teste automatizado

`internal/infra/database/auction/create_auction_test.go` comprova o cenário
do desafio (criar leilão → aguardar a duração configurada → status alterado
para `Completed` automaticamente) usando o cliente mock do driver do MongoDB
(`mtest`), sem depender de um banco real:

- `TestCreateAuction_SchedulesClosureWithoutBlocking` garante que `CreateAuction`
  retorna antes do leilão expirar (prova que o fechamento não bloqueia).
- `TestAuctionClosureRoutine_ClosesAuctionOnceItExpires` prova que, decorrido
  o intervalo configurado, a rotina emite o update que marca o leilão como
  `Completed`.

Rodar apenas esses testes:

```bash
go test ./internal/infra/database/auction/... -v
```

Rodar toda a suíte:

```bash
go test ./...
```

> A implementação também foi validada manualmente subindo a aplicação via
> Docker Compose, criando um leilão via `POST /auction` e observando seu
> status mudar de `0` (Active) para `1` (Completed) sozinho após
> `AUCTION_INTERVAL`.

## Como rodar o projeto

### Pré-requisitos

- [Docker](https://www.docker.com/) e Docker Compose
- (Opcional, para rodar fora de containers) Go 1.20+ e uma instância do
  MongoDB

### Rodando com Docker Compose (recomendado)

```bash
docker compose up -d --build
```

Isso sobe dois serviços:

- `app`: a API, exposta em `http://localhost:8080`
- `mongodb`: banco de dados MongoDB, exposto em `localhost:27017`

Para parar e remover os containers:

```bash
docker compose down
```

### Rodando localmente (sem Docker)

1. Suba uma instância do MongoDB acessível localmente e ajuste
   `MONGODB_URL`/`MONGODB_DB` em `cmd/auction/.env` conforme necessário.
2. Rode a aplicação:

```bash
go run cmd/auction/main.go
```

## Variáveis de ambiente

As variáveis de ambiente ficam em [`cmd/auction/.env`](cmd/auction/.env) e são
carregadas tanto pela aplicação (`godotenv`) quanto pelo `docker-compose.yml`
(via `env_file`).

| Variável | Descrição | Exemplo | Padrão se ausente/inválida |
|---|---|---|---|
| `AUCTION_INTERVAL` | Duração de um leilão. Define tanto quando lances passam a ser rejeitados quanto quando o leilão é fechado automaticamente pela Goroutine de fechamento. | `20s`, `5m`, `1h` | `5m` |
| `BATCH_INSERT_INTERVAL` | Intervalo máximo de espera antes de gravar um lote de lances pendentes no banco. | `20s` | `3m` |
| `MAX_BATCH_SIZE` | Quantidade de lances acumulados que dispara a gravação em lote antes do intervalo expirar. | `4` | `5` |
| `MONGODB_URL` | String de conexão do MongoDB. | `mongodb://admin:admin@mongodb:27017/auctions?authSource=admin` | — |
| `MONGODB_DB` | Nome do banco de dados usado pela aplicação. | `auctions` | — |

Para testar o fechamento automático rapidamente, reduza `AUCTION_INTERVAL`
para um valor curto (ex: `20s`) antes de subir a aplicação, crie um leilão e
consulte seu status novamente após o intervalo configurado.

## Endpoints principais

| Método | Rota | Descrição |
|---|---|---|
| `POST` | `/auction` | Cria um leilão (status inicial `Active`) e agenda seu fechamento automático |
| `GET` | `/auction` | Lista leilões (filtros opcionais: `status`, `category`, `productName`) |
| `GET` | `/auction/:auctionId` | Busca um leilão por id |
| `GET` | `/auction/winner/:auctionId` | Retorna o lance vencedor de um leilão |
| `POST` | `/bid` | Registra um lance (rejeitado se o leilão já estiver fechado) |
| `GET` | `/bid/:auctionId` | Lista lances de um leilão |
| `GET` | `/user/:userId` | Busca um usuário por id |

## Estrutura do projeto

```
cmd/auction              # entrypoint da aplicação e configuração de rotas
configuration             # configuração de banco, logger e erros HTTP
internal/entity           # entidades de domínio (Auction, Bid, User)
internal/usecase          # regras de aplicação
internal/infra/database    # repositórios (MongoDB)
internal/infra/api         # controllers HTTP (Gin)
```
