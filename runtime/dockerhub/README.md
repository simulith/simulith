# Docker Hub — repository overviews (source)

Version-controlled **Docker Hub overview** text for published images. Synced on release via [`../scripts/sync-dockerhub-overviews.py`](../scripts/sync-dockerhub-overviews.py) when `RELEASE_PUBLISH=true`.

| Docker Hub repo | Source file |
| --- | --- |
| [`simulith/simulith`](https://hub.docker.com/r/simulith/simulith) | [`simulith/README.md`](simulith/README.md) |
| [`simulith/console`](https://hub.docker.com/r/simulith/console) | [`console/README.md`](console/README.md) |

**End-user docs:** [simulith.dev](https://simulith.dev) · [simulith/simulith-docs](https://github.com/simulith/simulith-docs)

**Maintainer docs (not for Hub):** `runtime/docs/docker.md`, `RELEASING.md`

---

## Content policy (keep Hub short)

Docker Hub is for **install + orientation**, not full product documentation.

| Include | Avoid |
| --- | --- |
| `docker pull` / `docker run`, ports, env, health | Per-service CLI cookbooks (S3/Lambda/DDB examples) |
| Run runtime + Console together | Duplicating guides that live in simulith-docs |
| Compact **services table** (available / in progress) | Long feature lists or version history in prose |
| Links to simulith-docs, matrix, changelog | Links to internal maintainer docs |

**Shipped features:** one line in the services table + link to the official guide.

**In progress:** mark with 🚧 in the table; remove the row (or move to “available”) when shipped — do not add invoke/API examples to Hub.

When behavior changes (env vars, ports, compose pattern), update **`runtime/docs/docker.md`** first, then refresh these files.

---

## Publishing

**Automated:** `release.yml` publish + `sync-dockerhub-overviews.py` (Docker Hub API `full_description`).

**Manual fallback:**

```bash
gh workflow run sync-dockerhub-overviews.yml
```

Or paste each `README.md` into the repo **Description** on Hub.

**Suggested short descriptions:**

- `simulith/simulith` — *Local AWS-compatible runtime — 23 service areas (matrix), incl. EC2/EBS and local cost estimate*
- `simulith/console` — *Web Console for Simulith — Billing, EC2, service panels; requires simulith/simulith*

**PAT:** `DOCKERHUB_TOKEN` needs **Read, Write & Delete** on both repos (push-only → `403 insufficient scope`).

---

## Related stories

- Hub README sources
- Cross-links to simulith-docs
