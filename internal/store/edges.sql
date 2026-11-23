-- One row per connection: client, JA4 and destination.
-- A destination is its server name where the client sent one: services behind
-- a CDN answer from many changing addresses, and grouping by address would
-- split one connection into many.
SELECT ip,
       min(dst) AS dst,
       count(DISTINCT dst) AS addresses,
       coalesce(sni, '') AS sni,
       ja4,
       count(*) AS handshakes,
       strftime(min(handshake_time), '%Y-%m-%dT%H:%M:%SZ') AS first,
       strftime(max(handshake_time), '%Y-%m-%dT%H:%M:%SZ') AS last,
       list(DISTINCT label) FILTER (WHERE label IS NOT NULL) AS processes,
       strftime(min(min(handshake_time)) OVER (), '%Y-%m-%dT%H:%M:%SZ') AS earliest
FROM handshakes
WHERE ja4 IS NOT NULL
GROUP BY ip, ja4, coalesce(sni, ''), CASE WHEN coalesce(sni, '') = '' THEN dst END;
