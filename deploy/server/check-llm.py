import pathlib
import urllib.request

env = {}
for line in pathlib.Path("/opt/754studio/.env").read_text().splitlines():
    if "=" in line and not line.strip().startswith("#"):
        k, v = line.split("=", 1)
        env[k.strip()] = v.strip()

key = env.get("LLM_API_KEY", "")
base = env.get("LLM_BASE_URL", "https://api.openai.com/v1").rstrip("/")
req = urllib.request.Request(base + "/models", headers={"Authorization": "Bearer " + key})
try:
    with urllib.request.urlopen(req, timeout=20) as r:
        print("ok", r.status)
except Exception as e:
    body = ""
    if hasattr(e, "read"):
        body = e.read().decode("utf-8", "replace")[:300]
    print("err", getattr(e, "code", type(e).__name__), body)
