# deals-generator

Генератор тестовых портфелей сделок. Создаёт CSV (48 колонок, разделитель `;`) и загружает его в RAW-бакет S3.

**Один конфиг — один портфель.** Чтобы получить несколько портфелей, передайте несколько конфигов через запятую.

Пример конфига: [config/portfolio.example.yml](config/portfolio.example.yml) — 1 500 000 сделок,
60% ANN / 20% RGM / 20% SIMPLE, у 60% сделок срок 30–40 лет. Все параметры описаны в комментариях к нему.
Чтобы сделать свой портфель, скопируйте этот файл и поменяйте `name` и нужные параметры.

## Запуск в Docker Compose

Контейнер подключается к docker-сети, где запущен MinIO (`networks` в [docker-compose.yml](docker-compose.yml)).
Подключение к S3 — [config/s3.local.yml](config/s3.local.yml). Папка `./config` монтируется в контейнер как `/config`.

```bash
docker compose build
```

Портфель из `portfolio.example.yml`:

```bash
docker compose run --rm generator
```

Несколько портфелей:

```bash
docker compose run --rm generator -config /config/a.yml,/config/b.yml,/config/c.yml
```

## Локальный запуск

В S3:

```bash
S3_ENDPOINT=http://localhost:9000 go run ./cmd/generator -s3-config config/s3.local.yml -config config/portfolio.example.yml
```

На диск, без S3 (файлы появятся в `./out`):

```bash
go run ./cmd/generator -config config/portfolio.example.yml -out local
```

## Результат

Файл загружается по ключу:

```text
s3://<raw_bucket>/source=<source>/ingest_date=<YYYY-MM-DD>/snapshot_id=<snapshot_id>/<file_name>
```

В логе по каждому портфелю выводятся ключ, `seed`, число сделок по типам и срокам, число битых строк и размер файла.
Чтобы воспроизвести тот же портфель, укажите этот `seed` в конфиге.

## Границы сроков

Границы корзин рассчитываются через Go AddDate с нормализацией. Для 31.01.2025 плюс один месяц граница равна 03.03.2025. Для даты платежа Cashflow ограничивает день последним днём целевого месяца, поэтому платёж приходится на 28.02.2025. Фиксируйте seed, report_date и deal_id_start при сравнении прогонов.
