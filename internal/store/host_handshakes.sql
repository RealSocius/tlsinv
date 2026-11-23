-- The newest handshakes from one host to one destination, of one JA4 when ja4 is
-- not empty.
SELECT strftime(handshake_time, '%Y-%m-%dT%H:%M:%SZ') AS time, run
FROM handshakes
WHERE ip = getvariable('ip')
  AND dst = getvariable('dst')
  AND (getvariable('ja4') = '' OR ja4 = getvariable('ja4'))
ORDER BY handshake_time DESC
LIMIT 500;
