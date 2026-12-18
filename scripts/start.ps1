param([switch]$Lab,[switch]$Kubernetes,[switch]$Database,[switch]$DeepSeek)
$ErrorActionPreference='Stop'
Set-Location "$PSScriptRoot/.."
New-Item -ItemType Directory .runtime -Force | Out-Null
if (!(Test-Path web/dist/index.html)) {
    Push-Location web
    try {
        npm ci --no-audit
        if ($LASTEXITCODE -ne 0){throw 'npm ci failed'}
        npm run build
        if ($LASTEXITCODE -ne 0){throw 'web build failed'}
    } finally { Pop-Location }
}
if($Database){
    $env:DATABASE_URL="postgres://postgres:$(Get-Content .runtime/db.local)@127.0.0.1:15432/otterops?sslmode=disable"
}
if ($Lab -or $Kubernetes) {
    $env:OTTER_TOKEN=[guid]::NewGuid().ToString('N')
    Set-Content .runtime/token.local -Value $env:OTTER_TOKEN -Encoding ascii
}
if ($Lab) {$env:OTTER_LAB='1'}
if ($Kubernetes) {
    $env:OTTER_K8S='1'
    go -C cmd/executor build -o ../../.runtime/executor.exe .
    if($LASTEXITCODE -ne 0){throw 'Executor build failed'}
}
if (!$DeepSeek) {
    go run ./cmd/otterops
    return
}
go build -o .runtime/live.exe ./cmd/otterops
if ($LASTEXITCODE -ne 0) { throw 'Compilation failed' }
$key = Read-Host 'DeepSeek API key (live investigations incur charges)' -AsSecureString
if (!$key.Length) { throw 'Missing key' }
$start = [Diagnostics.ProcessStartInfo]::new((Resolve-Path .runtime/live.exe).Path)
$start.UseShellExecute = $false
$start.WorkingDirectory = (Get-Location).Path
$start.Environment['LLM_BASE_URL'] = 'https://api.deepseek.com'
$start.Environment['LLM_MODEL'] = 'deepseek-flash'
$start.Environment.Remove('EMBEDDING_MODEL') | Out-Null
try {
    $start.Environment['LLM_API_KEY'] = [Net.NetworkCredential]::new('', $key).Password
    $process = [Diagnostics.Process]::Start($start)
} finally {
    $start.Environment.Remove('LLM_API_KEY') | Out-Null
    $key.Dispose()
}
try { $process.WaitForExit() } finally { $process.Dispose() }
