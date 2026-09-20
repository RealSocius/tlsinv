for u in https://example.com https://www.debian.org https://github.com; do
  curl -s -o /dev/null --max-time 10 "$u" || true
done
for h in example.com www.debian.org; do
  openssl s_client -connect "$h":443 -servername "$h" </dev/null >/dev/null 2>&1 || true
done
