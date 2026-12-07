# Contributing Guidelines

## Code of Conduct

All contributors of this repository are expected to abide by the project's Code of Conduct, which can be found in the file named CODE_OF_CONDUCT.md.

## Developer Certificate of Origin

All commits to this repository must be signed off via:

`git commit -s -m "..."`

## Code Testing

Prior to submitting a pull request for this repository, contributors must test their code locally.

This (at a minimum) should include running the following commands:

```bash
# Code Formatting Checks
gofmt -s -w .

# Static Analysis
go vet ./...

# Concurrency and Race Detection
go test -v -race -count=1 ./...
```

Note:

> Any code that touches the filesystem must take into consideration that POSIX and Windows file permissions are represented by different permission codes. The code should be guarded with checks for operating system specific builds to ensure that permissions are applied correctly.

## Pull Requests

When creating a pull request, the following requirements must be met:
- Fork the repo and create a PR-specific branch.
- Each commit should be focused on a specific change or fix with a clear description of what it does.
- Provide a link to the relevant issue(s)
- Must pass the multi-OS Github Actions matrix.

## Bug Reports & Feature Suggestions

When submitting a bug report or feature suggestion, use the issue templates on github, or the ones provided at .github/ISSUE_TEMPLATE/

---

## Release Checklist

Maintainers must complete and verify the following steps before tagging and cutting any new release:

1. **Local Verification & Quality Gates**:
   - [ ] Clean working tree (`git status` reports nothing untracked or unstaged).
   - [ ] All unit and integration tests pass across all packages with race detection:
     ```bash
     go test -count=1 -race ./...
     ```
   - [ ] Static analysis passes with zero warnings:
     ```bash
     go vet ./...
     ```
   - [ ] Linter passes with zero issues:
     ```bash
     golangci-lint run
     ```
   - [ ] Formatting is clean and compliant:
     ```bash
     gofmt -l .
     ```

2. **Static Binary Build & Size Audit**:
   - [ ] Compile static stripped binary:
     ```bash
     make build
     ```
   - [ ] Confirm zero dynamic dependencies (`file bin/caduceus` reports statically linked).
   - [ ] Confirm binary footprint meets target guidelines (<= 6.0MB).

3. **Multi-OS CI Status**:
   - [ ] GitHub Actions CI workflow is 100% green on `main` across Ubuntu, macOS, and Windows runners.
   - [ ] CodeQL security analysis completes cleanly.

4. **Documentation & Version Alignment**:
   - [ ] Update `CHANGELOG.md` with the new SemVer version, release date, and Keep a Changelog categorized entries (`Added`, `Changed`, `Fixed`, `Removed`).
   - [ ] Update `SECURITY.md` supported versions table if introducing a new minor/major version stream.
   - [ ] Update version strings in `SKILL.md` (if tools or schemas changed).

5. **Tagging & Publishing**:
   - [ ] Create an annotated, signed Git release tag:
     ```bash
     git tag -s -a vX.Y.Z -m "chore(release): bump to vX.Y.Z"
     ```
   - [ ] Push tag to remote:
     ```bash
     git push origin vX.Y.Z
     ```
   - [ ] Draft and publish the GitHub Release referencing the changelog section and linking release assets.
