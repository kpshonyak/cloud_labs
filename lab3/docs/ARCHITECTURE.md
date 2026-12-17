# Архітектура конвеєра

## Схема

```mermaid
flowchart LR
    subgraph Client["Поза хмарою"]
        EMU["Емулятор<br/>3 датчики + камера"]
        USER["Клієнт історії<br/>(curl)"]
    end

    subgraph AWS["AWS eu-north-1"]
        APIGW["API Gateway<br/>HTTP API<br/>throttling 300 rps"]

        UL["λ upload-url"]
        IN["λ ingest"]
        HIS["λ history"]

        S3[("S3<br/>знімки камер")]
        Q[["SQS<br/>measurements"]]
        DLQ[["SQS<br/>measurements-dlq"]]
        ALARM["CloudWatch alarm<br/>→ SNS → email"]

        subgraph VPC["VPC 10.30.0.0/16, лише приватні підмережі"]
            PROC["λ processor<br/>≤ 2 паралельно"]
            HIS2["λ history"]
            RDS[("RDS PostgreSQL 16<br/>measurements<br/>camera_snapshots")]
            EP{{"VPC endpoint<br/>DynamoDB"}}
        end

        DDB[("DynamoDB<br/>lab3-iot-raw")]
    end

    EMU -- "POST /ingest" --> APIGW
    EMU -- "POST /cameras/{id}/upload-url" --> APIGW
    EMU -- "PUT підписаний URL" --> S3
    USER -- "GET /sensors/{id}/history<br/>GET /sensors" --> APIGW
    USER -- "GET підписаний URL" --> S3

    APIGW --> IN
    APIGW --> UL
    APIGW --> HIS
    HIS -.- HIS2

    UL -. "підпис PUT" .-> S3
    IN -- "HeadObject" --> S3
    IN -- "SendMessage" --> Q
    Q -- "пакети до 10" --> PROC
    Q -- "3 невдалі спроби" --> DLQ
    DLQ --> ALARM
    PROC -- "INSERT … ON CONFLICT DO NOTHING" --> RDS
    PROC -- "BatchWriteItem" --> EP --> DDB
    HIS2 -- "SELECT" --> RDS
    HIS2 -- "Query" --> EP
    HIS2 -. "підпис GET" .-> S3
```

`λ history` показано двічі лише для наочності: це одна функція, розміщена в VPC
(щоб мати доступ до RDS), яку викликає API Gateway.

## Шлях одного вимірювання

1. **Емулятор** надсилає вимірювання `POST /ingest` з ключем `x-api-key`.
2. **API Gateway** приймає HTTPS-запит, обмежує частоту і викликає функцію-приймач.
3. **λ ingest** перевіряє ключ і схему, для камери — що файл є в S3, і кладе
   повідомлення в **SQS**. Відповідь емулятору — `202` з `message_id`.
4. **SQS** зберігає повідомлення, доки його не обробили (до доби).
5. Сервіс Lambda опитує чергу і викликає **λ processor** з пакетом до 10
   повідомлень, не більше двох викликів одночасно.
6. **λ processor** пише сирі повідомлення в **DynamoDB**, потім обробляє кожне
   (перерахунок одиниць, діапазон, стрибок) і записує в **RDS**. Невдалі
   повідомлення повертаються в чергу; після трьох спроб — у **DLQ**, і
   **alarm** надсилає лист.
7. **Клієнт** запитує `GET /sensors/{id}/history` — **λ history** читає RDS
   (або DynamoDB з `source=dynamodb`), для камери додає підписані URL до S3.

Затримка від вимірювання до запису в базу — приблизно 100–350 мс для датчиків і 0,6–0,9 с для камери, разом із завантаженням знімка (`processed_at − measured_at`).

## Призначення компонентів

| Компонент | Ресурс | Призначення | Документ |
|-----------|--------|-------------|----------|
| Емулятор | `emulator/` (процес або Docker) | 3 датчики (температура 100 мс, вологість 50 мс, освітленість 20 мс) і камера (15 с); єдиний компонент поза serverless | `emulator/README.md` |
| API Gateway | `aws_apigatewayv2_api` | публічна HTTPS-адреса, маршрути, обмеження частоти 300 запитів/с | `docs/INGEST.md` |
| λ ingest | `lab3-iot-ingest` | ключ API, валідація схеми, для камери — `HeadObject`; кладе повідомлення в чергу без обробки | `docs/INGEST.md` |
| SQS measurements | `lab3-iot-measurements` | буфер між прийманням і обробкою; at-least-once; visibility timeout 60 с | `docs/PROCESSING.md` |
| λ processor | `lab3-iot-processor` | функція-диспетчер за `sensor_type`; обробка, ідемпотентний запис у RDS і DynamoDB; `ReportBatchItemFailures` | `docs/PROCESSING.md` |
| SQS DLQ + alarm | `lab3-iot-measurements-dlq`, `lab3-iot-dlq-not-empty` | повідомлення, які не вдалося обробити за 3 спроби; лист відповідальному | `docs/DLQ.md` |
| RDS PostgreSQL | `lab3-iot-db`, таблиці `measurements`, `camera_snapshots` | оброблені вимірювання; запит історії за індексом `(sensor_id, measured_at)` | `docs/DATA.md` |
| DynamoDB | `lab3-iot-raw` | сирі повідомлення; ключ розділу `sensor_id`, сортування `measured_at`; TTL 30 днів | `docs/NOSQL.md` |
| λ history | `lab3-iot-history` | `GET /sensors/{id}/history` (RDS або DynamoDB), `GET /sensors`; підписані URL для камери | `docs/DATA.md` |
| λ upload-url | `lab3-iot-uploadurl` | `POST /cameras/{id}/upload-url` — підписаний PUT у S3 на 5 хв | `docs/BLOB.md` |
| S3 | `lab3-iot-images-<account>` | знімки камер; приватний, лише TLS, видалення через 7 днів | `docs/BLOB.md` |
| VPC | `lab3-iot-vpc` | приватна мережа для RDS і функцій, яким потрібна база; без інтернету й NAT | `docs/DATA.md` |
| VPC endpoint | gateway endpoint DynamoDB | доступ функцій із VPC до DynamoDB без NAT (безкоштовно) | `docs/NOSQL.md` |

## Мережа і доступ

| Функція | У VPC | Права IAM (крім журналів) | До чого звертається |
|---------|-------|---------------------------|---------------------|
| ingest | ні | `sqs:SendMessage`; `s3:GetObject`, `s3:ListBucket` (для `HeadObject`) | SQS, S3 |
| upload-url | ні | `s3:PutObject` на `cameras/*` | — (підпис створюється локально) |
| processor | так | читання/видалення з черги; `dynamodb:BatchWriteItem` | RDS, DynamoDB через endpoint |
| history | так | `dynamodb:Query`; `s3:GetObject` | RDS, DynamoDB через endpoint |

- Група безпеки бази приймає з'єднання на 5432 лише від групи безпеки функцій.
- Група безпеки функцій виходить лише на 5432 до бази і на 443 до DynamoDB (prefix list endpoint).
- Функції поза VPC не мають доступу до бази взагалі; функції у VPC не мають
  доступу до інтернету — їм він не потрібен.
- Секрети (ключ API, пароль бази) генерує Terraform і передає функціям змінними
  середовища; у репозиторії їх немає.

## Обмеження, враховані в дизайні

- **Ліміт акаунта — 10 одночасних виконань Lambda.** Обробник обмежено двома
  (`maximum_concurrency = 2`), решта лишається приймачу. На старті емулятора
  частина запитів отримує `503` (холодний старт + ліміт).
- **З'єднання до RDS.** Одне з'єднання на екземпляр функції, з'єднань
  загалом не більше 10 (`docs/DATA.md`).
- **Порядок повідомлень.** Стандартна черга порядку не гарантує; кожне
  вимірювання має власний `measured_at`, історія сортується за ним.
