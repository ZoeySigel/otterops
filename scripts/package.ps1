$ErrorActionPreference='Stop'
Set-Location "$PSScriptRoot/.."
if(!(Test-Path web/dist/index.html)){throw 'Build web first'}
python scripts/report.py --check
if($LASTEXITCODE -ne 0){throw 'Archived evaluation failed validation'}
$dest='.runtime/windows-demo-'+[guid]::NewGuid().ToString('N').Substring(0,8)
New-Item -ItemType Directory -Path "$dest/web","$dest/experiments" -Force | Out-Null
go build -trimpath -ldflags="-s -w" -o "$dest/OtterOps.exe" ./cmd/otterops
if($LASTEXITCODE -ne 0){throw 'Compilation failed'}
Copy-Item web/dist "$dest/web/" -Recurse -Force
Copy-Item experiments/fixtures,experiments/evidence,experiments/heldout,experiments/deepseek "$dest/experiments/" -Recurse -Force
Copy-Item runbooks,docs,README.md,README.en.md "$dest/" -Recurse -Force
Compress-Archive "$dest/*" .runtime/OtterOps-Windows.zip -Force
python scripts/check_release.py --zip .runtime/OtterOps-Windows.zip
if($LASTEXITCODE -ne 0){throw 'Release check failed. Do not distribute.'}
Get-Item .runtime/OtterOps-Windows.zip | Select-Object Length,FullName
