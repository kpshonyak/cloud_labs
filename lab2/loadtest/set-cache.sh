# Usage: ./set-cache.sh on|off
# Copies the task definition the service runs now, changes CACHE_ENABLED and redeploys (same image).
set -euo pipefail
case "${1:-}" in on) V=true ;; off) V=false ;; *) echo "usage: $0 on|off"; exit 1 ;; esac
R=eu-north-1; C=track-catalog; S=track-catalog

TD=$(aws ecs describe-services --region $R --cluster $C --services $S \
  --query 'services[0].taskDefinition' --output text)
aws ecs describe-task-definition --region $R --task-definition "$TD" --query taskDefinition \
  | jq --arg v "$V" '
      .containerDefinitions[0].environment |=
        (map(select(.name != "CACHE_ENABLED")) + [{name: "CACHE_ENABLED", value: $v}])
      | del(.taskDefinitionArn, .revision, .status, .requiresAttributes,
            .compatibilities, .registeredAt, .registeredBy)' > /tmp/td-cache.json

NEW=$(aws ecs register-task-definition --region $R --cli-input-json file:///tmp/td-cache.json \
  --query 'taskDefinition.taskDefinitionArn' --output text)
aws ecs update-service --region $R --cluster $C --service $S --task-definition "$NEW" \
  --query 'service.taskDefinition' --output text
echo "waiting for the new task to become stable..."
aws ecs wait services-stable --region $R --cluster $C --services $S
echo "cache $1: $NEW"
