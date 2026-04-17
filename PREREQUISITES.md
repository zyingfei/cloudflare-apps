# Infrastructure & Prerequisites Setup

This document tracks the initial machine setup, CLI installations, and authentication steps completed during Sprint 0 to prepare the local environment for developing the Upgrade Scope system.

## 1. Local Toolchain (macOS)

The following tools were installed globally via Homebrew to ensure the local development environment perfectly mirrors the deployment architecture constraints.

```bash
# Update and install dev toolchain
brew update
brew install \
  go \
  node \
  colima \
  docker \
  docker-completion \
  cloudflared \
  gh
```

* **Go**: For the backend API and worker polling jobs.
* **Node**: Required by Vite/React SPA and Cloudflare Wrangler.
* **Colima + Docker**: A lightweight alternative to Docker Desktop for building multi-architecture container images without overhead.
* **cloudflared**: Cloudflare's tunnel agent, needed for securely tunneling local development environments.
* **gh**: GitHub's command-line interface.

### Global NPM Packages
```bash
npm install -g wrangler
```
* **Wrangler**: Cloudflare's developer CLI, used for interacting with Pages, Workers, and edge networks.

---

## 2. Authentication & Account Setup

### GitHub Authentication
The environment requires GitHub CLI authentication to manage the remote repository and push changes effortlessly without needing to manage SSH keys manually in `git`.

1. Run the interactive login flow:
   ```bash
   gh auth login -w
   ```
2. Selected `HTTPS` as the protocol, allowed Git credential management, and authenticated via the browser workflow.
3. *Status:* Verified against the target GitHub account.

### Cloudflare Authentication
The environment requires Cloudflare CLI authentication for `wrangler` to push the frontend build and manage serverless Edge configurations.

1. Run the interactive login flow:
   ```bash
   wrangler login
   ```
2. Granted browser permission and authorized the OAuth application.
3. *Status:* Verified and connected to the target Cloudflare account.

---

## 3. Remote Repository Creation

Instead of creating a local folder and running `git init` (which would conflict with an existing global git root on this machine), a public GitHub repository was created directly via the CLI:

Historical initial command:

```bash
gh repo create context-index --public -y
```

Recommended public rename target now that the product name is settled:

```bash
gh repo rename upgrade-scope
```

**Current local app path:** `apps/upgrade-scope`
**Current GitHub slug:** `context-index`
**Target public slug:** `upgrade-scope`

You can clone the current repository directly if migrating workspaces, or rename the GitHub repository first and then repoint local remotes to the new origin URL.
