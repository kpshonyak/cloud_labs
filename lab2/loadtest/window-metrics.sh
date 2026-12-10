#!/usr/bin/env bash
# Usage: ./window-metrics.sh "2026-12-10 19:30:00"   (UTC start time of a k6 run)
# Prints CloudWatch averages for the steady phase: start+2m .. start+7m.
set -euo pipefail
R=eu-north-1
S=$(date -u -d "$1 UTC + 2 minutes" +%FT%TZ)
E=$(date -u -d "$1 UTC + 7 minutes" +%FT%TZ)
LB=$(aws elbv2 describe-load-balancers --region $R --names track-catalog-alb \
  --query 'LoadBalancers[0].LoadBalancerArn' --output text | sed 's|.*:loadbalancer/||')

# avg NAMESPACE METRIC STAT DIMENSION...  -> average of the 1-minute values in the window
avg() {
  local ns=$1 metric=$2 stat=$3; shift 3
  local args=(--statistics "$stat") q="Datapoints[].$stat"
  if [[ $stat == p* ]]; then args=(--extended-statistics "$stat"); q="Datapoints[].ExtendedStatistics.$stat"; fi
  aws cloudwatch get-metric-statistics --region $R --namespace "$ns" --metric-name "$metric" \
    --dimensions "$@" --start-time "$S" --end-time "$E" --period 60 "${args[@]}" \
    --query "$q" --output json | jq 'if length == 0 then null else add / length end'
}

echo "steady phase:          $S .. $E"
echo "requests per second:   $(avg AWS/ApplicationELB RequestCount Sum Name=LoadBalancer,Value=$LB | jq '. / 60 | round')"
echo "server latency p95 ms: $(avg AWS/ApplicationELB TargetResponseTime p95 Name=LoadBalancer,Value=$LB | jq '. * 1000 * 10 | round / 10')"
echo "task CPU %:            $(avg AWS/ECS CPUUtilization Average Name=ClusterName,Value=track-catalog Name=ServiceName,Value=track-catalog | jq 'round')"
echo "database CPU %:        $(avg AWS/RDS CPUUtilization Average Name=DBInstanceIdentifier,Value=track-catalog-db | jq '. * 10 | round / 10')"
echo "cache hit rate %:      $(avg AWS/ElastiCache CacheHitRate Average Name=CacheClusterId,Value=track-catalog-redis Name=CacheNodeId,Value=0001 | jq 'if . == null then "n/a" else (. * 10 | round / 10) end')"
