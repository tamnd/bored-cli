---
title: "Installation"
description: "Install bored from a release, with go install, or from source."
weight: 20
---

## Prebuilt binaries

Every [release](https://github.com/tamnd/bored-cli/releases) carries archives for Linux, macOS,
and Windows on amd64 and arm64, plus deb, rpm, and apk packages for Linux.
Download, unpack, put `bored` on your `PATH`, done. The `checksums.txt`
on each release is signed with keyless [cosign](https://docs.sigstore.dev/) if
you want to verify before running.

## With Go

```bash
go install github.com/tamnd/bored-cli/cmd/bored@latest
```

That puts `bored` in `$(go env GOPATH)/bin`, which is `~/go/bin` unless
you moved it. Make sure that directory is on your `PATH`.

## From source

```bash
git clone https://github.com/tamnd/bored-cli
cd bored-cli
make build        # produces ./bin/bored
./bin/bored version
```

## Container image

```bash
docker run --rm ghcr.io/tamnd/bored:latest --help
```

## Checking the install

```bash
bored version
```

prints the version and exits.
