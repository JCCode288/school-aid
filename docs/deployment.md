# Deploying to the GCP VM

A push to `main` runs `.github/workflows/deploy.yml`: tests first, then an SSH call to the VM that runs `deploy/deploy.sh <sha>`. The script checks out that commit, builds the images, starts the `school` profile and waits for `/api/health`. It fails the job when the server does not answer in 60 seconds.

The VM keeps `.env` and `secrets/master.key`. They are never in the repository and the workflow never touches them.

## One-time setup on the VM

1. Install Docker with the compose plugin and git. Open ports 80 and 443 in the VPC firewall; keep 22 limited to what you need.
2. Clone the repository to a fixed folder, for example `/opt/school-aid`, and check out `main`. A private repository needs a read-only deploy key or a token for `git fetch`.
3. Create `.env` and `secrets/master.key` there with `sh scripts/prod-env.sh <domain> [google maps key]`. It sets `AID_ENV=school`, `AID_DOMAIN`, `AID_PUBLIC_ORIGIN=https://<domain>`, random passwords and a new master key, and it refuses to overwrite either file. Copy `secrets/master.key` somewhere safe outside the server right away: without it the database cannot be read. Never copy the `.env` or master key from a development machine. If the database volume was first created with other passwords, the new ones will not work: with no data worth keeping, run `docker compose --profile school down -v` first.
4. Run `docker compose --profile school up -d` once by hand and open the site over https.
5. Make a deploy user in the `docker` group (`sudo usermod -aG docker <user>`; check with `docker ps` as that user; nothing in the deploy uses sudo), and an SSH key pair used only for this: `ssh-keygen -t ed25519 -f deploy_key -N ""`. Put `deploy_key.pub` in that user's `~/.ssh/authorized_keys`.

## One-time setup in GitHub

Settings, Environments: create `school-aid-deployment` (add required reviewers if you want a manual gate).

| Kind | Name | Value |
| --- | --- | --- |
| Secret | `GCP_SSH_KEY` | the private key `deploy_key` |
| Secret | `GCP_KNOWN_HOSTS` | output of `ssh-keyscan -t ed25519 <vm ip>`, checked against the host key on the VM |
| Secret | `GCP_VM_HOST` | the VM's external IP or DNS name |
| Secret | `GCP_VM_USER` | the deploy user |
| Variable | `GCP_APP_DIR` | `~/school-aid` (a path from the deploy user's home, or absolute) |

## How the image gets to the VM

The VM does not build. The `image` job builds server/Dockerfile on the GitHub runner (layer cache in the Actions cache) and pushes it to ghcr.io as `ghcr.io/<owner>/<repo>-server:<sha>`. The deploy job passes that name as `AID_SERVER_IMAGE`, logs the VM into ghcr.io with the run's own token for the length of the deploy (then logs out), and `deploy.sh` pulls and starts it. Without `AID_SERVER_IMAGE` the script falls back to building on the VM, which took 36 minutes on this VM.

## Notes

- Tests in CI: the job starts the real database and file storage with compose, migrates and seeds the mock data (`scripts/dev.sh reset`), then runs `check` (gofmt, vet, build, `spec --check`) and `test` (all Go tests including the database ones, and the app tests). The database is never mocked: its refusals and the school-to-school isolation are what the tests prove. Playwright e2e is not run in CI; run `.\scripts\dev.ps1 e2e` locally before merging to `main`.
- Rollback: re-run the workflow of an earlier commit, or on the VM run `sh deploy/deploy.sh <old sha>`. Database scripts are never edited once applied, so roll back only to a commit whose scripts the database already has.
- Deploys never run at the same time (`concurrency: deploy`).
