# Releasing Harbiz MCP

## Preview locally

Use a clean checkout with full history and tags. Install mise, Git, Make, Bash, jq, tar, shasum and sha256sum. The preview uses the Go version in `.go-version` and the git-cliff and GoReleaser versions in the Makefile. It needs network access to download tools and modules and check the Go vulnerability database. The tests use synthetic data.

Run `git fetch origin --tags` if you have a remote. Run `make release-preview` from the repository root. This checks the version rules, runs the Go checks and scans all six targets. GoReleaser replaces `dist/release/` in snapshot mode. It creates no tag or GitHub release. When there are no release changes, the preview skips the build. Ignore any output from older runs in that case.

Review the proposed tag and commit ID. Check `notes.md`, the Homebrew formula and the six archives for macOS, Linux and Windows on AMD64 and ARM64. Each archive contains one binary and the project and dependency licences. The binaries are unsigned. From `dist/release/`, run `shasum -a 256 -c SHA256SUMS`. Keep the rest of the build directory private.

For development builds, `make release` still writes to `.build/release/`. It does not publish.

## Choose a version

Squash each pull request using its Conventional Commit title and description. To check commit titles locally, run `git config --local core.hooksPath .githooks` if you have no other hooks configured.

The first release is `v0.1.0`. Use a `feat:` title if you squash the initial implementation. Later releases use the largest change since the last version tag. Merge commits are excluded.

| Change | Before 1.0 | From 1.0 |
| --- | --- | --- |
| `feat:` | Minor | Minor |
| `fix:`, `perf:`, `chore(deps):` | Patch | Patch |
| Breaking change | Minor | Major |
| Other accepted titles | Skip | Skip |

Mark breaking changes with `!` before the colon in the title. Include migration instructions in the description. Treat the MCP tools, command line, configuration and saved data formats as public interfaces. Decide when to adopt 1.0 separately.

## Configure GitHub after merging

1. Set `main` as the default branch and enable squash merges. Require up-to-date pull requests with passing `test`, `windows-permissions` and `title` checks.
2. Enable the dependency graph, Dependabot alerts and security updates. Dependabot checks Go modules and GitHub Actions on Mondays at 06:00 Madrid time. It groups minor and patch version updates by ecosystem.
3. To opt in, enable repository auto-merge and set the Actions variable `DEPENDABOT_AUTOMERGE=true` only after enforcing the checks. Every dependency in an eligible Dependabot pull request must be a patch or minor update, including minors in 0.x. Review major updates, unknown classifications and Go or toolchain directive changes manually.
4. Leave `RELEASE_SCHEDULE` unset for the first release. The release workflow uses the built-in GitHub token. The preview has read access. Only the publish job can create a release.

## Publish from main

1. In **Actions → Release → Run workflow**, select `main` and `preview`. Inspect the summary and download the preview artifact within seven days.
2. Run the workflow again on `main` in `publish` mode. Enter the full reviewed commit ID and tag including the leading `v`. The workflow rebuilds and checks that revision. The publish job verifies the files from the same run, checks that main has not moved and refuses an existing tag. Use this path for urgent releases too.
3. Verify the GitHub release. To update the Homebrew tap, review the attached formula, copy it into `Formula/harbiz-mcp.rb` in the tap and test it before publishing the tap change.
4. To opt in to later weekly releases, set the Actions variable `RELEASE_SCHEDULE=true`. The Thursday scan runs independently at 06:00 Madrid time. At 08:00 the release workflow runs its own checks and publishes eligible changes. Scheduled publication requires a previous version tag and a published release.

## Pause or recover

Remove either opt-in variable to pause that automation. Cancel active runs and pending auto-merges separately. Disable the affected workflow if needed. Remove required checks before reverting workflows that supply them.

After an interrupted publication, check for a draft, tag or partial upload. Verify the target commit and checksums before completing a draft. Keep published tags fixed and ship corrections in a new patch.
