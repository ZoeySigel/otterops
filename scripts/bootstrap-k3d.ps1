$ErrorActionPreference='Stop'
Set-Location "$PSScriptRoot/.."
$k3d=if(Test-Path .runtime/k3d.exe){'.runtime/k3d.exe'}else{'k3d'}
$helm=if(Test-Path .runtime/helm/windows-amd64/helm.exe){'.runtime/helm/windows-amd64/helm.exe'}else{'helm'}
& $k3d cluster create otterops-lab --image rancher/k3s:v1.31.5-k3s1 --api-port 127.0.0.1:16443 --no-lb --kubeconfig-update-default=false --kubeconfig-switch-context=false --k3s-arg "--disable=traefik,servicelb,metrics-server@server:0" --wait --timeout 150s
if($LASTEXITCODE -ne 0){throw 'Dedicated cluster creation failed'}
& $k3d kubeconfig get otterops-lab | Set-Content .runtime/kubeconfig -Encoding ascii
$env:KUBECONFIG=(Resolve-Path .runtime/kubeconfig).Path
if((kubectl config current-context) -ne 'k3d-otterops-lab'){throw 'Wrong cluster'}
docker image save --platform linux/amd64 -o .runtime/cluster.tar otterops-owlet:lab mysql:8.4 rabbitmq:4.1-management-alpine redis:7-alpine
if($LASTEXITCODE -ne 0){throw 'Missing images. Run Compose lab first.'}
docker cp .runtime/cluster.tar k3d-otterops-lab-server-0:/tmp/cluster.tar
if($LASTEXITCODE -ne 0){throw 'Image transfer failed'}
docker exec k3d-otterops-lab-server-0 ctr -n k8s.io images import --platform linux/amd64 /tmp/cluster.tar
if($LASTEXITCODE -ne 0){throw 'Image import failed'}
& $helm upgrade --install owlet deploy/helm -n otterops-lab --create-namespace --wait --wait-for-jobs --timeout 300s
if($LASTEXITCODE -ne 0){throw 'Helm failed'}
python scripts/kube_check.py seed
