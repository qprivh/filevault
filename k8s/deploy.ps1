# deploy.ps1 — Build Docker images + deploy to K8s
# Run from project root: ./k8s/deploy.ps1

Write-Host "=== Building Docker images ===" -ForegroundColor Cyan

$services = @(
  "auth-service", "file-service", "version-service", "audit-service",
  "team-service", "permission-service", "conflict-service", "gateway", "nginx"
)

foreach ($svc in $services) {
  $tag = "filevault-$svc"
  Write-Host "  Building $tag..." -ForegroundColor Yellow
  docker build -f "$svc/Dockerfile" -t "$tag`:latest" .
}

Write-Host "=== Loading images into K8s (Docker Desktop) ===" -ForegroundColor Cyan
# Docker Desktop K8s can use images from local Docker daemon directly

Write-Host "=== Applying K8s manifests ===" -ForegroundColor Cyan
kubectl apply -f k8s/00-namespace.yaml
kubectl apply -f k8s/01-secrets.yaml
kubectl apply -f k8s/03-schema-configmap.yaml
kubectl apply -f k8s/02-postgres.yaml

Write-Host "Waiting for postgres to be ready..." -ForegroundColor Yellow
kubectl wait --for=condition=ready pod -l app=filevault-db -n filevault --timeout=120s

kubectl apply -f k8s/04-service-template.yaml
kubectl apply -f k8s/05-ingress.yaml

Write-Host "=== Status ===" -ForegroundColor Cyan
kubectl get pods -n filevault
kubectl get svc -n filevault
