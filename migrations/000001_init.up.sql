CREATE TABLE IF NOT EXISTS subscriptions (
    id           BIGSERIAL   PRIMARY KEY,
    service_name TEXT        NOT NULL,
    price        INTEGER     NOT NULL,
    user_id      UUID        NOT NULL,
    start_date   DATE        NOT NULL,
    end_date     DATE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT chk_service_name_not_empty CHECK (length(btrim(service_name)) > 0),
    CONSTRAINT chk_price_non_negative     CHECK (price >= 0),
    CONSTRAINT chk_period                 CHECK (end_date IS NULL OR end_date >= start_date),
    -- Subscriptions have month granularity: dates are always the first of the month.
    CONSTRAINT chk_start_first_of_month   CHECK (start_date = date_trunc('month', start_date)::date),
    CONSTRAINT chk_end_first_of_month     CHECK (end_date IS NULL OR end_date = date_trunc('month', end_date)::date)
);

CREATE INDEX IF NOT EXISTS idx_subscriptions_user_id      ON subscriptions (user_id);
CREATE INDEX IF NOT EXISTS idx_subscriptions_service_name ON subscriptions (service_name);
CREATE INDEX IF NOT EXISTS idx_subscriptions_period       ON subscriptions (start_date, end_date);
