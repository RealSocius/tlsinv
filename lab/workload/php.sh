php -r '
foreach (["https://example.com", "https://www.debian.org"] as $u) {
  @file_get_contents($u, false, stream_context_create(["http" => ["timeout" => 10]]));
}
$c = curl_init("https://github.com");
curl_setopt_array($c, [CURLOPT_RETURNTRANSFER => 1, CURLOPT_TIMEOUT => 10]);
@curl_exec($c);
' 2>/dev/null || true
