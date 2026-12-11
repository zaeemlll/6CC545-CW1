# Current container environment record

**Capture date:** 11 December 2026  
**Capture time:** 12:53:05 UTC  
**Purpose:** Supplementary record of the environment available during final CW2 verification.

## Host environment

- Operating system: macOS 26.1
- macOS build: 25B78
- Host architecture: `arm64`

## Go environment

- Go version: `go1.27.1 darwin/arm64`
- `GOOS`: `darwin`
- `GOARCH`: `arm64`
- `CGO_ENABLED`: `1`
- C compiler: `clang`

## Docker environment

- Docker Desktop: 4.101.0 (247714)
- Docker client: 29.10.1
- Docker Engine: 29.10.1
- Docker API: 1.57
- Docker Compose: v5.8.1
- Docker context: `desktop-linux`
- Engine operating system: Docker Desktop Linux
- Engine architecture: `aarch64` (`arm64`)
- containerd: v2.4.2
- runc: 1.5.3
- docker-init: 0.19.0

## Commands executed

The following commands were used to capture this environment:

- `date -u`
- `sw_vers`
- `uname -m`
- `go version`
- `go env GOOS GOARCH CGO_ENABLED CC`
- `defaults read /Applications/Docker.app/Contents/Info CFBundleShortVersionString`
- `docker version`
- `docker compose version`
- `docker info --format 'OperatingSystem={{.OperatingSystem}}; OSType={{.OSType}}; Architecture={{.Architecture}}; ServerVersion={{.ServerVersion}}'`

## Scope and limitations

This is a current, post-checkpoint environment capture. It records the tools available during supplementary final verification on 11 December 2026.

It does not establish which Docker Desktop, Docker Engine or Compose versions were used at the original Week 8, Week 9 or Week 10 checkpoints. Those historical versions were not recorded in the available final verification transcript, so they are not inferred here.

The host is macOS on `arm64`; Docker runs its Linux engine in the Docker Desktop environment. These are separate host and container-engine environments.
