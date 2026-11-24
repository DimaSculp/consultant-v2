$ErrorActionPreference = "Stop"
$Base = if ($env:BASE_URL) { $env:BASE_URL } else { "http://localhost:8080" }
$Email = "smoke-$(Get-Date -UFormat %s)@example.test"
$Pass = "password123"

Write-Host "== healthz =="
$h = Invoke-RestMethod "$Base/healthz"
if ($h.status -ne "ok") { throw "healthz failed" }

Write-Host "== register =="
$reg = Invoke-RestMethod -Method Post "$Base/v1/auth/register" -ContentType "application/json" -Body (@{
  email = $Email; password = $Pass; name = "Smoke"
} | ConvertTo-Json)
$Token = $reg.token
if (-not $Token) { throw "no token" }

$headers = @{ Authorization = "Bearer $Token" }

Write-Host "== create site =="
$site = Invoke-RestMethod -Method Post "$Base/v1/sites" -Headers $headers -ContentType "application/json" -Body (@{
  name = "Demo"; title = "Smoke Bot"
} | ConvertTo-Json)

Write-Host "== ingest library =="
Invoke-RestMethod -Method Post "$Base/v1/sites/$($site.site_id)/library/text" -Headers $headers -ContentType "application/json" -Body (@{
  title = "FAQ"; content = "Мы работаем с 9 до 18. Стоимость консультации 5000 рублей."
} | ConvertTo-Json) | Out-Null

Write-Host "== wait for index =="
Start-Sleep -Seconds 3

Write-Host "== chat turn =="
$turn = Invoke-RestMethod -Method Post "$Base/v1/installs/$($site.install_key)/turns" -ContentType "application/json" -Body (@{
  message = "Сколько стоит консультация?"
} | ConvertTo-Json)
if (-not $turn.content) { throw "empty turn" }

Write-Host "== inquiry =="
Invoke-RestMethod -Method Post "$Base/v1/installs/$($site.install_key)/inquiries" -ContentType "application/json" -Body (@{
  name = "Smoke"; phone = "+79990001122"; email = "lead@example.test"
} | ConvertTo-Json) | Out-Null

Write-Host "== login =="
Invoke-RestMethod -Method Post "$Base/v1/auth/login" -ContentType "application/json" -Body (@{
  email = $Email; password = $Pass
} | ConvertTo-Json) | Out-Null

Write-Host "SMOKE OK"
