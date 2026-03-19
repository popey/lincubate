# Contributing to lincubate

## Building

```bash
just build    # produces ./lb
just test     # runs all tests
```

Requires Go 1.26+ and a Linux system.

## Making changes

1. Fork the repo and create a branch
2. Make your changes
3. Run `just test` to make sure everything passes
4. Submit a pull request

## Releases

Releases are automated via GoReleaser. Tag a version and push:

```bash
git tag v0.x.x
git push --tags
```

GitHub Actions will build binaries and .deb packages automatically.

## Reporting issues

Use [GitHub Issues](https://github.com/popey/lincubate/issues). For security vulnerabilities, see [SECURITY.md](SECURITY.md).
