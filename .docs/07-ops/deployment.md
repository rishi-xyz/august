# Deployment

> **TL;DR:** containers everywhere. A managed Postgres, object storage and a Kubernetes cluster with a separate, locked-down **sandbox node pool**. AWS or GCP is decided by the owner's free credits. Infrastructure as code with Terraform; releases through GitHub Actions.

**Status: cloud provider pending (owner checking free credits).**

## Environments
| Env | Purpose | Data |
|---|---|---|
| local | Development ([local-dev](local-dev.md)) | Throwaway |
| staging | Pre-release; runs the sample repos nightly | Synthetic |
| production | Customers | Real; backups and PITR |

## Building blocks: AWS vs GCP
| Need | AWS | GCP |
|---|---|---|
| Kubernetes | EKS | GKE (Autopilot for the control plane; a Standard node pool for sandboxes) |
| Sandbox nodes (gVisor) | EC2 node group with `runsc` installed | **GKE Sandbox** (built-in gVisor), the less effort |
| Microsandboxes later (Firecracker) | Bare-metal `*.metal` instances | Nested-virtualization-enabled VMs |
| Postgres | RDS / Aurora Postgres | Cloud SQL Postgres |
| Object storage | S3 | GCS (S3-compatible API via HMAC keys) |
| Secrets / KMS | Secrets Manager + KMS | Secret Manager + Cloud KMS |
| Container registry | ECR | Artifact Registry |

**Leaning (to confirm once credits are known): GCP.** GKE Sandbox gives gVisor isolation with the least setup. Code stays provider-neutral: S3 API, Postgres, plain Kubernetes.

## Topology
- **Control-plane pool:** `api` (HPA on CPU/RPS), `worker` (scaled on River queue depth), `web` (Next.js server).
- **Sandbox pool:** tainted so that only sandbox pods schedule there. gVisor runtime class. No cloud IAM identity. Egress only through the egress proxy. One run per pod group; nodes recycled regularly.
- **Edge:** a managed load balancer + CDN for `web` static assets; TLS everywhere.

## Release process
1. Merge to `main` → CI builds images (tagged with the SHA, signed with cosign) and deploys to staging automatically.
2. Staging nightly: the sample repos must pass.
3. Promote to production manually (a GitHub environment with approval), with DB migrations run as a pre-deploy job (`backend/cmd/migrate`, expand/contract only; [ADR-0008](../decisions/0008-migrations-goose.md)). New api and worker pods refuse to start until the schema has caught up.
4. Rollback: redeploy the previous image tag; migrations are always backward compatible.

## Cost controls
Sandbox pool autoscaling down to zero when idle · spot/preemptible nodes for sandboxes (runs are retryable) · per-org run and token caps ([pricing](../01-research/strategy/pricing.md)) · artifact lifecycle rules (Free 7 days, Team 90 days).
