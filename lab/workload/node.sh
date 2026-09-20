node -e '
const https = require("https");
for (const h of ["example.com", "github.com", "www.debian.org"])
  https.get({host: h, path: "/"}, r => r.resume()).on("error", () => {});
' 2>/dev/null || true
sleep 3
