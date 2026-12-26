# internal/agent

Пакет агента: сбор метрик рантайма и ОС (`collector`), буферизация (`storage`), конвертация и отправка батчей на сервер.

Отправка реализована двумя сендерами за общим интерфейсом `Sender`:

- `SenderHTTP` — POST `/updates` (gzip, опционально RSA-шифрование, HMAC-подпись);
- `SenderGRPC` — unary RPC `UpdateMetrics` из `internal/proto`.

Транспорт выбирается в `cmd/agent`: если задан gRPC-адрес (`GRPC_ADDRESS` / флагом `-g`), агент шлёт по gRPC, иначе — по HTTP. Оба сендера передают исходящий IP агента в `X-Real-IP` (UDP-dial-трюк, `helper.go`) для проверки доверенной подсети на сервере.

gRPC-соединение устанавливается без TLS (insecure credentials) — только для локального запуска; в продакшене нужен TLS.
