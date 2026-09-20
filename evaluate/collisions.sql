-- E3: how ambiguous is a JA4 fingerprint, measured in both directions.
--
-- Direction one is the classic question and is comparable to the median of 24.5
-- process names per fingerprint reported by Anderson & McGrew (2020).
-- Direction two exists because a single binary was observed producing two
-- different JA4 values within the same minute, depending on whether ALPN h2 was
-- offered. A stack is a set of fingerprints, not one.
--
-- Expects a view or table `labelled` with columns: host, ja4, comm.

-- Direction 1: how many distinct processes share one fingerprint
CREATE OR REPLACE TEMP VIEW per_fingerprint AS
  SELECT ja4, count(DISTINCT comm) AS stacks, count(*) AS observations
  FROM labelled GROUP BY ja4;

-- Direction 2: how many distinct fingerprints does one process produce
CREATE OR REPLACE TEMP VIEW per_stack AS
  SELECT comm, count(DISTINCT ja4) AS fingerprints, count(DISTINCT host) AS hosts
  FROM labelled GROUP BY comm;

SELECT 'fingerprints'                         AS metric, count(*)                       AS value FROM per_fingerprint
UNION ALL SELECT 'stacks',                              count(*)                                FROM per_stack
UNION ALL SELECT 'median stacks per fingerprint',       median(stacks)                          FROM per_fingerprint
UNION ALL SELECT 'max stacks per fingerprint',          max(stacks)                             FROM per_fingerprint
UNION ALL SELECT 'unambiguous fingerprints',            count(*) FILTER (WHERE stacks = 1)      FROM per_fingerprint
UNION ALL SELECT 'median fingerprints per stack',       median(fingerprints)                    FROM per_stack
UNION ALL SELECT 'max fingerprints per stack',          max(fingerprints)                       FROM per_stack
UNION ALL SELECT 'stacks with a single fingerprint',    count(*) FILTER (WHERE fingerprints = 1) FROM per_stack;
