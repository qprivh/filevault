#!/bin/bash
# generate-schema-configmap.sh
# Generates k8s/03-schema-configmap.yaml from docs/schema.sql
# Usage: ./k8s/generate-schema-configmap.sh

cat > k8s/03-schema-configmap.yaml << 'CMEOF'
apiVersion: v1
kind: ConfigMap
metadata:
  name: db-schema
  namespace: filevault
data:
  01-schema.sql: |
CMEOF

# Add schema.sql content with proper indentation
while IFS= read -r line; do
  # Escape $ signs that bash would interpret
  echo "    ${line}" >> k8s/03-schema-configmap.yaml
done < docs/schema.sql

echo "Generated k8s/03-schema-configmap.yaml from docs/schema.sql"
