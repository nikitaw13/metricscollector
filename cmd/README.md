# cmd

В данной директории содержится код, который скомпилируется в бинарное приложение.

Рекомендуется помещать только код, необходимый для запуска приложения, но не бизнес-логику.

Название директории должно соответствовать названию приложения.

Директория `cmd/app_name` содержит:
- точку входа в приложение (функция `main`)
- инициализацию зависимостей (можно вынести в отдельный пакет `internal/app`)
- настройку и запуск HTTP-сервера (можно вынести в отдельный пакет `internal/router`)
- обработку сигналов завершения работы приложения

---

Генерация ключей для асимметричного шифрования. 
```bash
# Execute from the repository root
mkdir -p certs
openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out certs/private.pem
openssl rsa -in certs/private.pem -pubout -out certs/public.pem
```
```bash
# Server
CRYPTO_KEY=$(pwd)/certs/private.pem

# Agent
CRYPTO_KEY=$(pwd)/certs/public.pem
```