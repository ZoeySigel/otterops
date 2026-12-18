$ErrorActionPreference='Stop'
Set-Location "$PSScriptRoot/.."
if (!(Test-Path .runtime/db.local)){Set-Content .runtime/db.local -Value ([guid]::NewGuid().ToString('N')) -Encoding ascii}
$env:OTTER_DB_PASSWORD=Get-Content .runtime/db.local
docker compose -f deploy/compose.yml up -d
