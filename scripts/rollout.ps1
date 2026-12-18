param([switch]$TestApproval)
$ErrorActionPreference="Stop"
Set-Location "$PSScriptRoot/.."
$env:KUBECONFIG=(Resolve-Path .runtime/kubeconfig).Path
if ((kubectl config current-context) -ne 'k3d-otterops-lab' -or (kubectl config view --minify -o 'jsonpath={.clusters[0].cluster.server}') -ne 'https://127.0.0.1:16443'){throw 'Local k3d lab required'}
$helm=if(Test-Path .runtime/helm/windows-amd64/helm.exe){'.runtime/helm/windows-amd64/helm.exe'}else{'helm'}
$env:OTTER_TOKEN=Get-Content .runtime/token.local
if (!(Test-Path .runtime/kube-fixture.json)){throw 'Run kube_check.py seed first'}
kubectl create token otter-executor -n otterops-lab --duration=1h | Set-Content .runtime/recovery-token -Encoding ascii
if ($LASTEXITCODE -ne 0){throw 'Token failed'}
& $helm upgrade owlet deploy/helm -n otterops-lab --set brokenWorker=true --wait --timeout 90s
if ($LASTEXITCODE -ne 0){throw 'Lab release failed'}
kubectl -n otterops-lab rollout status deployment/worker --timeout=90s
if ($LASTEXITCODE -ne 0){throw 'Rollout failed'}
$ports=@()
try {
    foreach ($target in @(@('api','18080:8080'),@('rabbitmq','18572:15672'))){
        $ports+=Start-Process -FilePath kubectl -ArgumentList @('-n','otterops-lab','port-forward',('svc/'+$target[0]),$target[1],'--address','127.0.0.1') -WindowStyle Hidden -PassThru
    }
    Start-Sleep -Seconds 6
    foreach($p in $ports){if ($p.HasExited){throw 'Cannot bind a lab port'}}
    if($TestApproval){python scripts/kube_check.py verify --test-approval}else{python scripts/kube_check.py verify}
    if($LASTEXITCODE -ne 0){throw 'Recovery test failed'}
}finally{
    foreach($p in $ports){if(!$p.HasExited){Stop-Process -InputObject $p}}
    & $helm upgrade owlet deploy/helm -n otterops-lab --set brokenWorker=false --wait --timeout 90s
}
