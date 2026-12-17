# Черга недоставлених повідомлень (бонус 5)

## Налаштування

```
SQS lab3-iot-measurements ──(3 невдалі отримання)──► SQS lab3-iot-measurements-dlq ──► CloudWatch alarm ──► SNS ──► email
   visibility timeout 60 с                              зберігання 14 днів              DLQ > 0 повідомлень
   maxReceiveCount 3
```

| Параметр | Значення | Де |
|----------|----------|----|
| Основна черга | `lab3-iot-measurements`, зберігання 1 доба | `terraform/sqs.tf` |
| `redrive_policy.maxReceiveCount` | 3 | `terraform/sqs.tf` |
| `visibility_timeout_seconds` | 60 с — інтервал між спробами | `terraform/sqs.tf` |
| DLQ | `lab3-iot-measurements-dlq`, зберігання 14 днів (максимум SQS) | `terraform/sqs.tf` |
| `redrive_allow_policy` | у DLQ можуть потрапляти повідомлення лише з основної черги | `terraform/sqs.tf` |
| Тригер обробника | `function_response_types = ["ReportBatchItemFailures"]` — повторюються лише невдалі повідомлення пакета | `terraform/processor.tf` |
| Alarm | `lab3-iot-dlq-not-empty`: `ApproximateNumberOfMessagesVisible` у DLQ > 0 | `terraform/dlq_alarm.tf` |
| Сповіщення | SNS-тема `lab3-iot-dlq-alerts`, підписка email (адреса в `terraform.tfvars`, не в репозиторії) | `terraform/dlq_alarm.tf` |

Як повідомлення потрапляє в DLQ:

1. Обробник отримує повідомлення, не може його обробити і повертає його
   `messageId` у `batchItemFailures`. Сервіс Lambda не видаляє це повідомлення з черги.
2. Через 60 с (visibility timeout) повідомлення знову стає видимим, і
   `ApproximateReceiveCount` збільшується.
3. Коли повідомлення отримали 3 рази і всі невдало, SQS переміщує його в DLQ замість
   четвертої доставки. Решта повідомлень обробляється як завжди.

Без DLQ таке повідомлення повторювалось би кожні 60 секунд до кінця терміну
зберігання (доба — 1440 спроб), кожна спроба — платний виклик функції і рядок
помилки в журналі, а потім зникло б без сліду.

## Демонстрація (17.12.2026)

Під час роботи емулятора (5 хвилин, 3 датчики, ~80 повідомлень/с) через приймач
надіслано одне навмисно некоректне повідомлення — вологість в одиницях `g/m3`.
Схема коректна, тому приймач його прийняв (`202`), а обробник для вологості
підтримує лише `%`:

```bash
curl -s -X POST "$URL" -H "x-api-key: $KEY" \
  -d '{"sensor_id":"hum-broken-01","sensor_type":"humidity","value":9.4,"unit":"g/m3","location":{"lat":49.84,"lon":24.03},"measured_at":"2026-12-17T15:20:00.000Z"}'
{"message_id":"3564a63d-f312-41bb-84cd-0f4d0258dcdf"}
```

Журнал обробника (`aws logs tail /aws/lambda/lab3-iot-processor --follow`,
показано кожен 20-й рядок `batch` і всі `FAILED`):

```
15:46:13 batch size=10 inserted=10 duplicates=0 anomalies=3 failed=0
15:46:16 batch size=10 inserted=10 duplicates=0 anomalies=1 failed=0
15:46:16 FAILED message_id=3564a63d-f312-41bb-84cd-0f4d0258dcdf receive_count=1: cannot process: unit "g/m3" is not supported for humidity
15:46:20 batch size=10 inserted=10 duplicates=0 anomalies=3 failed=0
15:46:22 batch size=10 inserted=10 duplicates=0 anomalies=3 failed=0
...
15:47:14 batch size=10 inserted=10 duplicates=0 anomalies=0 failed=0
15:47:16 FAILED message_id=3564a63d-f312-41bb-84cd-0f4d0258dcdf receive_count=2: cannot process: unit "g/m3" is not supported for humidity
15:47:16 batch size=10 inserted=10 duplicates=0 anomalies=0 failed=0
15:47:19 batch size=10 inserted=10 duplicates=0 anomalies=0 failed=0
...
15:50:16 batch size=10 inserted=10 duplicates=0 anomalies=0 failed=0
```

Спроби йдуть з інтервалом рівно 60 с, а між ними обидва екземпляри обробника
продовжують записувати пакети по 10 повідомлень (`failed=0`). Емулятор за ці
5 хвилин надіслав 23 855 повідомлень — некоректне повідомлення обробку не
зупинило й не сповільнило.

Стан DLQ після третьої спроби:

```bash
$ aws sqs get-queue-attributes --queue-url $DLQ --attribute-names ApproximateNumberOfMessages
{ "Attributes": { "ApproximateNumberOfMessages": "1" } }

$ aws sqs receive-message --queue-url $DLQ --attribute-names All \
    --query 'Messages[0].{id:MessageId,body:Body,receives:Attributes.ApproximateReceiveCount}'
{
    "id": "3564a63d-f312-41bb-84cd-0f4d0258dcdf",
    "body": "{\"sensor_id\":\"hum-broken-01\",\"sensor_type\":\"humidity\",\"value\":9.4,\"unit\":\"g/m3\",\"location\":{\"lat\":49.84,\"lon\":24.03},\"measured_at\":\"2026-12-17T15:20:00Z\"}",
    "receives": "4"
}
```

У DLQ рівно одне повідомлення, і це саме надіслане (`message_id` збігається).
`receives: 4` — лічильник отримань переноситься в DLQ: три невдалі отримання з
основної черги плюс одне — цей `receive-message`.

Alarm і сповіщення:

```bash
$ aws cloudwatch describe-alarms --alarm-names lab3-iot-dlq-not-empty \
    --query 'MetricAlarms[0].{state:StateValue,reason:StateReason}'
{
    "state": "ALARM",
    "reason": "Threshold Crossed: 1 datapoint [1.0 (17/12/26 15:49:00)] was greater than the threshold (0.0)."
}
```

О 15:51:45 на пошту прийшов лист від AWS Notifications
«ALARM: "lab3-iot-dlq-not-empty" in EU (Stockholm)» з описом alarm і посиланням
на консоль. Від появи повідомлення в DLQ (точка метрики 15:49) до листа — близько
3 хвилин: метрики SQS агрегуються щохвилини, alarm оцінюється після закриття хвилини.

## Реальний випадок: помилка в обробнику

Того ж дня, під час першого розгортання обробника, таблиця `measurements` не
створилась, і кожне повідомлення падало з
`select previous: ERROR: relation "measurements" does not exist`. Усі 2320
повідомлень, що на той момент були в черзі, після трьох спроб опинились у DLQ —
жодне не загубилось.

Після виправлення обробника (створення таблиці з перевіркою, що вона існує)
повідомлення повернуто в основну чергу однією командою:

```bash
aws sqs start-message-move-task --source-arn <ARN DLQ>
```

DLQ спорожніла, обробник записав усі повідомлення, і підсумкові кількості в
базі точно збіглись з кількістю надісланих емулятором (див. `docs/DATA.md`).

## Хто і як розбирає DLQ

**Хто.** Відповідальний за конвеєр (розробник або черговий інженер), адреса
якого підписана на SNS-тему `lab3-iot-dlq-alerts`. Повідомлення в DLQ —
сигнал, що потрібне рішення людини: автоматичні повтори вже вичерпано.

**Коли.** Одразу після листа від alarm і в будь-якому разі протягом 14 днів —
після цього SQS видаляє повідомлення з DLQ назавжди.

**Як:**

1. **Подивитися повідомлення.** Тіло, кількість спроб, час надсилання:
   ```bash
   aws sqs receive-message --queue-url $DLQ --max-number-of-messages 10 --attribute-names All
   ```
   `receive-message` не видаляє повідомлення — воно лише стає невидимим на 30 с.
   Те саме можна зробити в консолі SQS: «Send and receive messages» → «Poll for messages».

2. **Знайти причину в журналі обробника** за `message_id`:
   ```bash
   aws logs filter-log-events --log-group-name /aws/lambda/lab3-iot-processor \
     --filter-pattern '"<message_id>"' --query 'events[].message' --output text
   ```

3. **Вирішити, що робити**, залежно від причини:

   | Причина | Приклад | Дія |
   |---------|---------|-----|
   | Помилка в коді або інфраструктурі | немає таблиці, база недоступна, баг в обробці | виправити й розгорнути обробник, потім повернути повідомлення в основну чергу: `aws sqs start-message-move-task --source-arn <ARN DLQ>` |
   | Новий легітимний формат | датчик почав надсилати вологість у `g/m3`, і це правильно | додати правило перерахунку в `processing.go`, розгорнути, повернути повідомлення в чергу |
   | Некоректні дані від пристрою | зламана прошивка, тестове сміття | повідомити власника пристрою; самі повідомлення видалити: `aws sqs delete-message` (по одному) або `aws sqs purge-queue` (усі) |

   Повертати в основну чергу повідомлення, причину помилки яких не усунуто,
   немає сенсу: вони знову зроблять 3 спроби й повернуться в DLQ.

4. **Переконатися**, що DLQ порожня, а alarm повернувся в стан `OK` (на пошту
   приходить лист «OK: lab3-iot-dlq-not-empty»).

У демонстрації повідомлення `hum-broken-01` з `g/m3` — це навмисно некоректні
дані (третій рядок таблиці), тому його видалено: `aws sqs purge-queue --queue-url $DLQ`.
