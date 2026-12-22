# Public IaC corpus

Five pinned modules from [terraform-aws-modules](https://github.com/terraform-aws-modules), one each for SQS, DynamoDB, S3, SSM, and SNS. `runtime/scripts/run-iac-corpus.mjs` clones each module at the SHA in `catalog.json` and runs `terraform apply` then `terraform destroy` against Simulith.

The upstream module is not patched. The runner writes a throwaway root that sets provider endpoints to `SIMULITH_ENDPOINT` (default `http://127.0.0.1:4566`) and passes only the arguments in `module_hcl`. Those arguments turn off extras this corpus does not need (queue SSE, bucket public policy, topic policy).

The JSON report groups results by service. A failed apply still attempts destroy. The process exits non-zero when any module fails.

The workflow sets `SIMULITH_SQS_DELETE_GRACE_SECONDS=0`. The default 60s SQS delete tombstone keeps `GetQueueAttributes` successful, and the AWS provider gives up after 3 minutes. With the grace at 0, destroy sees the queue gone immediately.

Workflow: `.github/workflows/iac-corpus-nightly.yml` (08:00 UTC, pull requests that touch this directory, and `workflow_dispatch`).
