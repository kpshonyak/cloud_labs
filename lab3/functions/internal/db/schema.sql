-- Одна таблиця для всіх типів датчиків (обґрунтування — docs/DATA.md).
CREATE TABLE IF NOT EXISTS measurements (
    sensor_id      TEXT             NOT NULL,
    sensor_type    TEXT             NOT NULL
                   CHECK (sensor_type IN ('temperature', 'humidity', 'illuminance')),
    value          DOUBLE PRECISION NOT NULL,  -- як прийшло від датчика
    unit           TEXT             NOT NULL,
    norm_value     DOUBLE PRECISION NOT NULL,  -- у базовій одиниці типу
    norm_unit      TEXT             NOT NULL,
    delta          DOUBLE PRECISION,           -- різниця з попереднім нормальним
    is_anomaly     BOOLEAN          NOT NULL DEFAULT false,
    anomaly_reason TEXT,
    lat            DOUBLE PRECISION NOT NULL,
    lon            DOUBLE PRECISION NOT NULL,
    measured_at    TIMESTAMPTZ      NOT NULL,
    processed_at   TIMESTAMPTZ      NOT NULL DEFAULT now(),
    message_id     TEXT             NOT NULL,  -- id повідомлення SQS, для трасування

    -- Ключ ідемпотентності: один датчик не може мати два вимірювання на одну мить.
    -- Повторна доставка того самого повідомлення дає конфлікт і не вставляється.
    -- Той самий B-tree індекс обслуговує запит історії за датчиком і часом.
    PRIMARY KEY (sensor_id, measured_at)
);

CREATE TABLE IF NOT EXISTS camera_snapshots (
    sensor_id    TEXT             NOT NULL,
    object_key   TEXT             NOT NULL UNIQUE,
    size_bytes   BIGINT           NOT NULL CHECK (size_bytes > 0),
    lat          DOUBLE PRECISION NOT NULL,
    lon          DOUBLE PRECISION NOT NULL,
    measured_at  TIMESTAMPTZ      NOT NULL,
    processed_at TIMESTAMPTZ      NOT NULL DEFAULT now(),
    message_id   TEXT             NOT NULL,
    PRIMARY KEY (sensor_id, measured_at)
);
