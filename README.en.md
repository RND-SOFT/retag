# Retag

<p align="center">
  <a href="README.en.md">English</a> |
  <a href="README.md">Русский</a> 
</p>

> A CLI utility (Go) for managing tags in Git (GitLab) and Docker (Registry V2 / Harbor) repositories.

**Retag** automates the release process: re-tagging and promoting Docker images **without downloading them**, creating GitLab tags, and composite releases of a service set from a `release.yml` manifest.

## Goals and objectives

- re-tag Docker images via the Registry HTTP API (no `docker pull` / `docker push`);
- promote built images between Harbor projects;
- manage GitLab tags from the CLI and CI pipelines.

## Features

| Command            | Purpose                                                                                 |
| ------------------ | -------------------------------------------------------------------------------------- |
| `retag docker tag` | re-tag an image without downloading it; optionally promote it to another Harbor project |
| `retag repo tag`   | create a tag in a GitLab project (`--force` overwrites an existing tag)                 |
| `retag release`    | release a set of services from the `release.yml` manifest                               |

Key properties:

- operates on images via the Docker Registry HTTP API V2 (manifest GET/PUT — traffic in kilobytes, layers are never transferred);
- promotes images between projects via the Harbor API v2.0 (copy artifact);
- resolves a branch revision via the GitLab API (equivalent to `git ls-remote <ref>^{}`);
- `default-branch` as ordered branch candidates (space-separated string or YAML list): the release uses the first branch that exists, priority by position;
- `--branch` / `RETAG_RELEASE_BRANCH` — override the branch of an individual service without editing the manifest (`<service>=<ref>`, explicit-branch semantics, other services follow the manifest);
- idempotency: re-running a release is safe; existing tags pointing to the same revision are not recreated;
- release manifest is YAML with Go templates (`env`, `default`);
- all configuration comes from environment variables (`RETAG_*`, `GITLAB_*`, `DOCKER_AUTH_CONFIG`), which is convenient for CI;
- colored structured logging with indentation; `--verbose` for debug output;
- `--dryrun` for a dry run: mutating requests (`PUT`/`POST`/`DELETE`) are printed but not executed (`GET` still runs — the plan is based on real data);
- pure Go with no cgo and no external tools (git, curl) — a single static binary.

Detailed functional specification: [docs/FUNCTIONAL.md](docs/FUNCTIONAL.md).

## Installation

With `go install` (requires Go 1.27+):

```bash
go install github.com/RnD-Soft/retag/cmd/retag@latest
```

Or download a prebuilt binary from a GitHub release
([RnD-Soft/retag/releases](https://github.com/RnD-Soft/retag/releases)):

```bash
curl -fsSL https://github.com/RnD-Soft/retag/releases/latest/download/retag-linux-amd64 -o retag
chmod +x retag
sudo mv retag /usr/local/bin/
```

## Quick start

```bash
# --- authentication ---
# if GITLAB_API_ENDPOINT is not set, CI_API_V4_URL (GitLab CI) is used
export GITLAB_API_ENDPOINT=https://br.rnds.pro/api/v4
export GITLAB_API_PRIVATE_TOKEN=<token>
export DOCKER_AUTH_CONFIG='{"auths":{"harbor.rnds.pro":{"auth":"<base64 user:password>"}}}'

# --- re-tag an image without downloading it ---
retag docker tag --image=harbor.rnds.pro/aggredator/service:1f86c981-qa --tag=v1.2.3

# --- promote an image to another Harbor project ---
retag docker tag --image=harbor.rnds.pro/aggredator/service:v1.2.3 --tag=v1.2.3 --project=aggrelease

# --- create a tag in a GitLab project ---
retag repo tag aggredator/service v1.2.3 --ref=master --message="Release v1.2.3"

# --- release a set of services from ./release.yml ---
retag release --name=v2026.11 --project=aggrelease

# --- override the branch of an individual service without editing release.yml ---
retag release --name=v2026.11 --branch=filatorgo=9573fff4
# several services (env form, comma-separated pairs):
RETAG_RELEASE_BRANCH="filatorgo=9573fff4,auth=12fe35ae" retag release --name=v2026.11

# --- preview a release plan without making changes ---
retag release --name=v2026.11 --project=aggrelease --dryrun
```

## Mirrors

[![Github](https://lysander.rnds.pro/api/v1/badgen/github/@RND-SOFT/green?icon=git&label=Github)](https://github.com/RND-SOFT/retag)
[![Gitflic](https://lysander.rnds.pro/api/v1/badgen/github/@RNDSOFT/blue?icon=git&label=Gitflic)](https://gitflic.ru/project/rndsoft/retag)
[![Gitverse](https://lysander.rnds.pro/api/v1/badgen/github/@RNDSOFT/purple?icon=git&label=Gitverse)](https://gitverse.ru/rndsoft/retag)
