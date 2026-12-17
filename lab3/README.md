# Лабораторна робота 3. Опрацювання даних з IoT-сенсорів за допомогою serverless-технологій

Конвеєр обробки подій на AWS (регіон `eu-north-1`): емулятор датчиків надсилає
вимірювання через REST у чергу, serverless-функції обробляють їх і зберігають у
базах даних, окремий REST-запит повертає історію вимірювань. Постійно запущених
контейнерів немає: усі обчислення виконують функції AWS Lambda, які запускаються
подіями.

## Архітектура

```
емулятор ──POST /ingest──► API Gateway ──► λ ingest ──► SQS ──► λ processor ──► RDS PostgreSQL (оброблені)
   │                                          │          └─► DLQ ─► alarm ─► email   └─► DynamoDB (сирі)
   │                                          └─ HeadObject ─┐
   ├──POST /cameras/{id}/upload-url──► λ upload-url          │
   └──PUT (підписаний URL)─────────────────────────────────► S3 (знімки камер)
                                                             ▲
клієнт ──GET /sensors/{id}/history──► API Gateway ──► λ history ──► RDS / DynamoDB, підписаний GET ──┘
```

| Компонент | Сервіс AWS |
|-----------|------------|
| Приймач | API Gateway (HTTP API) + Lambda `ingest` |
| Черга | SQS (стандартна) + черга недоставлених повідомлень |
| Обробка | Lambda `processor`, тригер — SQS, пакети до 10, ≤ 2 паралельно |
| Реляційна база | RDS PostgreSQL 16 у приватній VPC |
| Нереляційна база | DynamoDB, `PAY_PER_REQUEST`, TTL 30 днів |
| Бінарні дані | S3 + підписані URL |
| Історія | Lambda `history` |
| Сповіщення | CloudWatch alarm + SNS (email) |
| Інфраструктура | Terraform |
| Мова функцій і емулятора | Go (Lambda runtime `provided.al2023`, arm64) |

Детальна схема і призначення кожного компонента — `docs/ARCHITECTURE.md`.

## Публічна адреса

```
https://ghxj3sd8tc.execute-api.eu-north-1.amazonaws.com
```

Адреса змінюється після `terraform destroy` і повторного розгортання. Поточну
адресу й ключ API дає Terraform:

```bash
cd terraform
terraform output -raw api_base_url
terraform output -raw api_key
```

| Метод і шлях | Призначення |
|--------------|-------------|
| `POST /ingest` | приймання вимірювання → `202 {message_id}` або `400`/`401` |
| `POST /cameras/{sensor_id}/upload-url` | підписаний URL для завантаження знімка в S3 |
| `GET /sensors/{sensor_id}/history?from=&to=&limit=&source=rds\|dynamodb` | історія вимірювань, від новіших до старіших |
| `GET /sensors` | список датчиків: кількість вимірювань, аномалій, перший і останній час |

Усі запити — із заголовком `x-api-key`.

## Структура проєкту

```
lab3/
├── README.md
├── emulator/                 емулятор датчиків і камери
│   ├── main.go, config.go    запуск, конфігурація, журнал лічильників
│   ├── sensor.go             числові датчики
│   ├── camera.go             камера: JPEG → підписаний URL → S3 → /ingest
│   ├── sensors.json          датчики, частоти, координати
│   ├── mockreceiver/         локальний приймач для перевірки без хмари
│   ├── Dockerfile, .env.example, README.md
├── functions/                код Lambda-функцій (один Go-модуль)
│   ├── Makefile              make test, make build → build/<функція>/bootstrap
│   ├── cmd/
│   │   ├── ingest/           приймач
│   │   ├── processor/        обробник черги
│   │   ├── history/          історія
│   │   └── uploadurl/        підписаний URL для камери
│   └── internal/
│       ├── measurement/      схема повідомлення і валідація
│       ├── processing/       обробка за типом датчика
│       ├── db/               PostgreSQL: схема, запис, історія, знімки
│       ├── raw/              DynamoDB: запис сирих даних, історія
│       └── blob/             S3: підписані URL, перевірка об'єкта
├── terraform/                уся інфраструктура
│   ├── api.tf, ingest.tf     API Gateway, приймач
│   ├── sqs.tf, dlq_alarm.tf  черга, DLQ, alarm, SNS
│   ├── network.tf, rds.tf    VPC, групи безпеки, PostgreSQL
│   ├── processor.tf          обробник і тригер від черги
│   ├── history.tf            функція історії і маршрути
│   ├── dynamodb.tf           таблиця сирих даних, VPC endpoint
│   ├── s3.tf                 бакет знімків, функція upload-url
│   └── variables.tf, versions.tf, outputs.tf
└── docs/
    ├── ARCHITECTURE.md       схема конвеєра і призначення компонентів
    ├── INGEST.md             завдання 2: приймання в чергу
    ├── PROCESSING.md         завдання 3: обробка функціями
    ├── DATA.md               завдання 4: збереження і читання історії
    ├── DLQ.md                бонус 5: черга недоставлених повідомлень
    ├── NOSQL.md              бонус 6: DynamoDB проти RDS
    └── BLOB.md               бонус 7: знімки в S3, підписані URL
```

## Запуск

Потрібні: Go ≥ 1.24, Terraform ≥ 1.6, AWS CLI з налаштованим профілем, `make`.

```bash
# 1. зібрати функції
cd functions
make test
make build

# 2. розгорнути інфраструктуру 
cd ../terraform
echo 'alert_email = "you@example.com"' > terraform.tfvars   # необов'язково, для листів від alarm
terraform init
terraform apply

# 3. запустити емулятор на 5 хвилин
cd ../emulator
INGEST_URL=$(cd ../terraform && terraform output -raw ingest_url) \
API_KEY=$(cd ../terraform && terraform output -raw api_key) \
DURATION=5m go run .

# 4. журнал обробника в реальному часі
aws logs tail /aws/lambda/lab3-iot-processor --follow

# 5. історія
API=$(cd ../terraform && terraform output -raw api_base_url)
KEY=$(cd ../terraform && terraform output -raw api_key)
curl -s "$API/sensors" -H "x-api-key: $KEY"
curl -s "$API/sensors/temp-lviv-01/history?limit=5" -H "x-api-key: $KEY"
```

Емулятор у Docker — див. `emulator/README.md`.

## Видалення ресурсів

```bash
cd terraform
terraform destroy
```

RDS тарифікується погодинно навіть без навантаження — після перевірки ресурси
видаляються. Бакет S3 видаляється разом зі знімками (`force_destroy`).
