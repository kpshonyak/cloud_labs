CREATE TABLE IF NOT EXISTS measurements (
    sensor_id      TEXT             NOT NULL,
    sensor_type    TEXT             NOT NULL
                   CHECK (sensor_type IN ('temperature', 'humidity', 'illuminance')),
    value          DOUBLE PRECISION NOT NULL,  
    unit           TEXT             NOT NULL,
    norm_value     DOUBLE PRECISION NOT NULL,  
    norm_unit      TEXT             NOT NULL,
    delta          DOUBLE PRECISION,          
    is_anomaly     BOOLEAN          NOT NULL DEFAULT false,
    anomaly_reason TEXT,
    lat            DOUBLE PRECISION NOT NULL,
    lon            DOUBLE PRECISION NOT NULL,
    measured_at    TIMESTAMPTZ      NOT NULL,
    processed_at   TIMESTAMPTZ      NOT NULL DEFAULT now(),
    message_id     TEXT             NOT NULL,  

    PRIMARY KEY (sensor_id, measured_at)
);
