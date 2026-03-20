# Kubernetes Deployment Guide for Janus Bridge Gateway

## Prerequisites

- Kubernetes 1.24+
- Docker registry access (for pushing custom image)
- kubectl configured for your cluster
- Redis cluster (prerequisite)
- Jaeger tracing (prerequisite)

## Deployment Steps

### 1. Build and Push Docker Image

```bash
# Build the image
docker build -t your-registry/janus-gateway:v1.0.0 -f Dockerfile .

# Push to registry
docker push your-registry/janus-gateway:v1.0.0

# Update the image in 02-deployment.yaml
# Change: janus-bridge/janus-gateway:latest
# To: your-registry/janus-gateway:v1.0.0
```

### 2. Create Namespace and Resources

```bash
# Apply all manifests in order
kubectl apply -f k8s/00-namespace.yaml
kubectl apply -f k8s/01-configmap.yaml
kubectl apply -f k8s/02-deployment.yaml
kubectl apply -f k8s/03-service.yaml
kubectl apply -f k8s/04-hpa.yaml
kubectl apply -f k8s/05-rbac.yaml
kubectl apply -f k8s/06-networkpolicy.yaml

# Or apply all at once
kubectl apply -f k8s/
```

### 3. Verify Deployment

```bash
# Check namespace
kubectl get namespace janus-bridge

# Check deployment
kubectl get deployment -n janus-bridge
kubectl describe deployment janus-gateway -n janus-bridge

# Check pods
kubectl get pods -n janus-bridge
kubectl logs -n janus-bridge -l app=janus-gateway --tail=50

# Check service
kubectl get svc -n janus-bridge

# Check HPA status
kubectl get hpa -n janus-bridge
```

### 4. Test the Gateway

```bash
# Port forward to test locally
kubectl port-forward svc/janus-gateway 8080:80 -n janus-bridge

# Health check
curl http://localhost:8080/health

# Make a request (requires valid JWT)
curl -X POST http://localhost:8080/api/execute \
  -H "Authorization: Bearer <JWT_TOKEN>" \
  -H "Content-Type: application/json" \
  -d '{
    "system_type": "mainframe",
    "operation": "query_account",
    "payload": {"account_id": "123"}
  }'

# Check metrics
kubectl port-forward svc/janus-gateway 9090:9090 -n janus-bridge
curl http://localhost:9090/metrics
```

## Environment Configuration

### Critical Configuration Values

**ConfigMap (01-configmap.yaml)**:
- `REDIS_ADDR`: Redis host:port (e.g., "redis.data:6379")
- `JWT_ISSUER`: Expected JWT issuer
- `MAINFRAME_HOST`: Legacy mainframe hostname
- `MAINFRAME_PORT`: Legacy mainframe port

**Secrets (01-configmap.yaml)**:
- `JWT_SECRET`: MUST be changed in production! Use strong random value
  ```bash
  openssl rand -base64 32
  ```

### Production Configuration

Before deploying to production:

```bash
# 1. Generate secret
kubectl create secret generic janus-gateway-secrets \
  --from-literal=JWT_SECRET=$(openssl rand -base64 32) \
  -n janus-bridge

# 2. Update ConfigMap with actual backend addresses
kubectl set env configmap/janus-gateway-config \
  MAINFRAME_HOST=mainframe.prod.internal \
  MAINFRAME_PORT=20000 \
  REDIS_ADDR=redis-cluster:6379 \
  -n janus-bridge

# 3. Update deployment image
kubectl set image deployment/janus-gateway \
  gateway=your-registry/janus-gateway:v1.0.0 \
  -n janus-bridge
```

## Scaling

### Manual Scaling

```bash
# Scale to 5 replicas
kubectl scale deployment janus-gateway --replicas=5 -n janus-bridge
```

### Auto-Scaling

The HPA (04-hpa.yaml) automatically scales based on:
- CPU utilization > 70%
- Memory utilization > 80%
- Min replicas: 3
- Max replicas: 10

Monitor scaling:
```bash
kubectl get hpa janus-gateway-hpa -n janus-bridge -w
```

## Monitoring

### Prometheus Integration

The gateway exposes metrics at `/metrics`. Configure Prometheus:

```yaml
scrape_configs:
  - job_name: 'janus-gateway'
    kubernetes_sd_configs:
      - role: pod
        namespaces:
          names:
            - janus-bridge
    relabel_configs:
      - source_labels: [__meta_kubernetes_pod_annotation_prometheus_io_scrape]
        action: keep
        regex: true
```

### Key Metrics to Watch

- `janus_gateway_requests_total`: Total requests processed
- `janus_gateway_request_latency_seconds`: Request latency
- `janus_gateway_cache_hits_total`: Cache effectiveness
- `janus_gateway_legacy_latency_seconds`: Backend performance
- `janus_gateway_circuit_breaker_ops_total`: Circuit breaker trips

## Troubleshooting

### Pods Not Starting

```bash
# Check events
kubectl describe pod <pod-name> -n janus-bridge

# Check logs
kubectl logs <pod-name> -n janus-bridge

# Common issues:
# - Redis unreachable: Update REDIS_ADDR
# - Image pull failure: Check image name and registry credentials
# - Resource limits: Increase in 02-deployment.yaml
```

### High Latency

```bash
# Check circuit breaker status
curl http://localhost:8080/health | jq .circuit

# Check cache hit ratio
kubectl logs -n janus-bridge -l app=janus-gateway | grep cache

# Increase throttling if backend overloaded
kubectl set env deployment/janus-gateway \
  THROTTLE_RPS=50 \
  -n janus-bridge
```

### Authentication Failures

```bash
# Verify JWT secret matches your token issuer
kubectl get secret janus-gateway-secrets -n janus-bridge -o jsonpath='{.data.JWT_SECRET}' | base64 -d

# Verify token expiration and issuer match JWT_ISSUER config
```

## Cleanup

```bash
# Delete all Janus Bridge resources
kubectl delete namespace janus-bridge

# Or delete individually
kubectl delete -f k8s/
```

## Security Considerations

✓ **Implemented**:
- SecurityContext with non-root user
- RBAC with minimal permissions
- NetworkPolicy for network isolation
- Secret management for JWT
- Resource limits to prevent resource exhaustion

✓ **Additional recommendations**:
- Use Pod Security Policy or Pod Security Standards
- Enable network encryption (mTLS with Istio/Linkerd)
- Implement ingress authentication (OAuth2 proxy)
- Use external secret management (Vault, AWS Secrets Manager)
- Regular security scanning with tools like Trivy
- Implement pod disruption budgets for high availability
