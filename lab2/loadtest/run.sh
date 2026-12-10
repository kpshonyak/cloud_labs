#!/usr/bin/env bash
# Usage: ./run.sh            (full test, 30 users)
#        VUS=40 ./run.sh     (different number of users)
set -euo pipefail
cd "$(dirname "$0")"

TF_DIR=../../lab1/terraform
export BASE_URL=${BASE_URL:-$(terraform -chdir="$TF_DIR" output -raw app_url)}
export ADMIN_PASSWORD=${ADMIN_PASSWORD:-$(aws secretsmanager get-secret-value \
  --region eu-north-1 --secret-id track-catalog/auth \
  --query SecretString --output text | jq -r .admin_password)}
export VUS=${VUS:-300}

mkdir -p results
k6 run --summary-export "results/summary-$(date +%Y%m%d-%H%M).json" script.js