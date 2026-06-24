#!/bin/bash
# deploy.sh — Build Docker images + deploy to K8s
# Usage: ./k8s/deploy.sh
# For Minikube: eval $(minikube docker-env) first

set -e

echo "=== Building Docker images ==="

SERVICES=(
  "auth-service" "file-service" "version-service" "audit-service"
  "team-service" "permission-service" "conflict-service" "gateway" "nginx"
)

for svc in "${SERVICES[@]}"; do
  tag="filevault-${svc}"
  echo "  Building $tag..."
  docker build -f "$svc/Dockerfile" -t "$tag:latest" .
done

echo ""
echo "=== Applying K8s manifests ==="

kubectl apply -f k8s/00-namespace.yaml
kubectl apply -f k8s/01-secrets.yaml
kubectl apply -f k8s/03-schema-configmap.yaml
kubectl apply -f k8s/02-postgres.yaml

echo "  Waiting for postgres to be ready..."
kubectl wait --for=condition=ready pod -l app=filevault-db -n filevault --timeout=120s 2>/dev/null || \
  echo "  (will continue once postgres starts)"

kubectl apply -f k8s/04-service-template.yaml
kubectl apply -f k8s/05-ingress.yaml

echo ""
echo "=== Status ==="
kubectl get pods -n filevault
kubectl get svc -n filevault
echo ""
echo "=== Access ==="
echo "  Add to /etc/hosts: 127.0.0.1 filevault.local"
echo "  Then open: http://filevault.local"
echo ""
echo "  Or via port-forward: kubectl port-forward -n filevault svc/filevault-gateway 8080:8080"
