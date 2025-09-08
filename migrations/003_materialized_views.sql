CREATE OR REPLACE VIEW v_sentiment_map AS
SELECT * FROM (VALUES
  ('Positive', 1.0::numeric),
  ('Neutral',  0.4::numeric),
  ('Negative', 0.0::numeric)
) AS t(sentiment, score);

CREATE MATERIALIZED VIEW IF NOT EXISTS security_features AS
WITH sec_sent AS (
  SELECT s.symbol, s.sector, s.last_close AS price,
         COALESCE(m.score, 0) AS sec_score
  FROM staging_safari55 s
  LEFT JOIN (
    SELECT key, sm.score
    FROM staging_market_sentiment ms
    JOIN v_sentiment_map sm ON sm.sentiment = ms.sentiment
    WHERE ms.level='security'
  ) x ON x.key = s.symbol
),
sector_sent AS (
  SELECT key, sm.score
  FROM staging_market_sentiment ms
  JOIN v_sentiment_map sm ON sm.sentiment = ms.sentiment
  WHERE ms.level='sector'
),
joined AS (
  SELECT a.symbol, a.sector, a.price,
         a.sec_score,
         COALESCE(b.score, 0) AS sector_score
  FROM sec_sent a
  LEFT JOIN sector_sent b ON b.key = a.sector
)
SELECT
  symbol,
  sector,
  price,
  (0.65 * sec_score + 0.35 * sector_score) AS blended_sent,
  (CASE WHEN price > 0 THEN 1.0 / sqrt(price) ELSE 0 END) AS afford,
  ((0.65 * sec_score + 0.35 * sector_score) * (CASE WHEN price > 0 THEN 1.0 / sqrt(price) ELSE 0 END)) AS raw_score_base
FROM joined;
CREATE UNIQUE INDEX IF NOT EXISTS idx_security_features_symbol ON security_features(symbol);

CREATE MATERIALIZED VIEW IF NOT EXISTS customer_exclusions AS
WITH src AS (
  SELECT accountid, COALESCE(exclusion,'') AS ex FROM staging_customer_demographics
),
tokens AS (
  SELECT accountid, trim(unnest(string_to_array(ex, ';'))) AS tok FROM src
),
kv AS (
  SELECT accountid, split_part(tok, ':', 1) AS k, split_part(tok, ':', 2) AS v
  FROM tokens WHERE tok <> ''
)
SELECT accountid,
       MAX(CASE WHEN k='sector' THEN v END) AS excluded_sector,
       MAX(CASE WHEN k='symbol' THEN v END) AS excluded_symbol
FROM kv
GROUP BY accountid;
CREATE UNIQUE INDEX IF NOT EXISTS idx_customer_exclusions_acct ON customer_exclusions(accountid);

CREATE MATERIALIZED VIEW IF NOT EXISTS mv_universe AS
SELECT a.accountid, s.symbol, s.sector, s.price
FROM (SELECT accountid FROM staging_customer_demographics) a
CROSS JOIN security_features s
LEFT JOIN customer_exclusions e
  ON e.accountid = a.accountid
 AND (e.excluded_sector = s.sector OR e.excluded_symbol = s.symbol)
WHERE e.accountid IS NULL;
CREATE INDEX IF NOT EXISTS idx_mv_universe_acct ON mv_universe(accountid);

CREATE MATERIALIZED VIEW IF NOT EXISTS account_holdings_flags AS
SELECT u.accountid, u.symbol,
       COALESCE(h.qty, 0) AS held_qty,
       (COALESCE(h.qty, 0) > 0) AS held_flag
FROM mv_universe u
LEFT JOIN staging_customer_holdings h
  ON h.accountid = u.accountid AND h.symbol = u.symbol;
CREATE UNIQUE INDEX IF NOT EXISTS idx_hold_flags ON account_holdings_flags(accountid, symbol);

CREATE MATERIALIZED VIEW IF NOT EXISTS sell_candidates_mv AS
WITH neg_sec AS (
  SELECT key AS symbol FROM staging_market_sentiment WHERE level='security' AND sentiment='Negative'
),
neg_sector AS (
  SELECT key AS sector FROM staging_market_sentiment WHERE level='sector' AND sentiment='Negative'
)
SELECT h.accountid, h.symbol, h.qty, s.last_close AS price, (h.qty * s.last_close) AS notional
FROM staging_customer_holdings h
JOIN staging_safari55 s ON s.symbol = h.symbol
LEFT JOIN neg_sec ns ON ns.symbol = h.symbol
LEFT JOIN neg_sector nsc ON nsc.sector = s.sector
WHERE ns.symbol IS NOT NULL OR nsc.sector IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_sell_candidates_acct ON sell_candidates_mv(accountid);

CREATE MATERIALIZED VIEW IF NOT EXISTS account_cash_position AS
SELECT accountid, COALESCE(SUM(notional), 0) * 0.90 AS cash_available
FROM sell_candidates_mv
GROUP BY accountid;
CREATE UNIQUE INDEX IF NOT EXISTS idx_cash_position_acct ON account_cash_position(accountid);
