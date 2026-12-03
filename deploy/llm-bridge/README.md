# LLM bridge (ПК ↔ VPS)

VPS в РФ не ходит в OpenAI. Мост гонит трафик через твой ПК (где VPN).  
Публичный IP/VPN может меняться — SSH reverse tunnel сам переподключается.

```
[Docker studio] → 172.17.0.1:8787 → [ssh -R] → [PC bridge.mjs] → api.openai.com
```

## Запуск (на своём ПК, пока нужен чат на проде)

```powershell
cd ConsultantV2\deploy\llm-bridge
powershell -ExecutionPolicy Bypass -File .\start-bridge.ps1
```

Окно не закрывай. Ключ берётся из `ConsultantV2\.env` (`LLM_API_KEY`).

## Проверка

```bash
# на сервере
curl -s http://172.17.0.1:8787/healthz
curl -s http://127.0.0.1:8080/healthz
```

Потом сообщение в чате на http://46.149.68.193:3000
