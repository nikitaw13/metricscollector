# internal/grpcserver

gRPC-слой сервера: реализация сервиса `Metrics` из `internal/proto`.

- `Server.UpdateMetrics` — принимает батч `UpdateMetricsRequest`, конвертирует `pb.Metric → model.Metric` (по типу метрики заполняется `Value` либо `Delta`), валидирует и сохраняет через интерфейс `Service` (service-слой проекта).
- `TrustedSubnetInterceptor` — проверяет метаданные `X-Real-IP` клиента против доверенной подсети; отсутствие/невалидность IP или выход за пределы подсети → `codes.PermissionDenied`. В `cmd/server` навешивается через замыкание, только если `trusted_subnet` задан.

Сам листенер и graceful stop живут в `cmd/server`, как у HTTP-части.
