### Добавьте в агент и сервер поддержку асимметричного шифрования. 

- Для агента: с помощью флага `-crypto-key` или переменной окружения `CRYPTO_KEY` передайте путь до файла с **публичным** ключом.
- Для сервера: с помощью флага `-crypto-key` или переменной окружения `CRYPTO_KEY` передайте путь до файла с **приватным** ключом.

Шифруйте **сообщения** от агента к серверу с помощью ключей.

---

```bash
mkdir -p certs
openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out certs/private.pem
openssl rsa -in certs/private.pem -pubout -out certs/public.pem
```
```bash
CRYPTO_KEY=$(pwd)/certs/private.pem
CRYPTO_KEY=$(pwd)/certs/public.pem
```