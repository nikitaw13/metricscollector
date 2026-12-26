# internal/proto

Protobuf-контракт обмена агент ↔ сервер.

`metrics.proto` определяет сообщение `Metric` (enum `MType`: GAUGE/COUNTER, поля `id`, `delta`, `value`), `UpdateMetricsRequest` со `repeated Metric` и сервис `Metrics` с unary-методом `UpdateMetrics`.

Сгенерированные `metrics.pb.go` и `metrics_grpc.pb.go` получены командой:

```bash
protoc -I. \
  --go_out=. --go_opt=paths=source_relative \
  --go-grpc_out=. --go-grpc_opt=paths=source_relative \
  metrics.proto
```

Файлы с генератом не редактируются ручками — правки только через `.proto` и перегенерацию.
