# metricscollector

Сервер сбора метрик и агент на Go.

- **Сервер** (`cmd/server`): приём метрик по HTTP и gRPC, хранение в памяти / файле / PostgreSQL, graceful shutdown.
- **Агент** (`cmd/agent`): сбор runtime- и системных метрик, отправка батчами по HTTP (gzip, опционально RSA + HMAC) или gRPC.
- **Транспорт**: адрес gRPC-сервера задаётся `GRPC_ADDRESS` или флагом `-g` у обеих сторон; пустое значение — HTTP.

gRPC работает без TLS (insecure credentials): это допустимо только для локального запуска в учебных целях. Для продакшена трафик нужно защищать TLS-сертификатами.

Запуск:

```bash
go build ./cmd/server && go build ./cmd/agent
./server -c configs/server.example.json
./agent -c configs/agent.example.json
```

Тесты: `go test ./... -count=1 -race`. Структура и описание пакетов — в `README` внутри `internal/*`.
