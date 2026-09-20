python3 - <<'PY' 2>/dev/null || true
import urllib.request
for u in ("https://example.com", "https://pypi.org", "https://www.debian.org"):
    try: urllib.request.urlopen(u, timeout=10).read()
    except Exception: pass
try:
    import requests
    requests.get("https://example.com", timeout=10)
except Exception: pass
PY
