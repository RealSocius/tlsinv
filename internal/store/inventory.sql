-- One row per host and JA4 fingerprint, with its three most frequent server names.
SELECT ip,
       ja4,
       count(*) AS handshakes,
       strftime(min(handshake_time), '%Y-%m-%dT%H:%M:%SZ') AS first,
       strftime(max(handshake_time), '%Y-%m-%dT%H:%M:%SZ') AS last,
       list(DISTINCT label ORDER BY label) FILTER (WHERE label IS NOT NULL) AS labels,
       list(sni ORDER BY sni_handshakes DESC, sni) FILTER (WHERE first_of_sni)[1:3] AS talks_to
FROM (
  SELECT *,
         count(*) OVER (PARTITION BY ip, ja4, sni) AS sni_handshakes,
         row_number() OVER (PARTITION BY ip, ja4, sni) = 1 AS first_of_sni
  FROM handshakes
)
WHERE ja4 IS NOT NULL
GROUP BY ip, ja4;
