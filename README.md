# tug

A terminal UI for managing Docker containers.

## Prerequisites

- [Go](https://go.dev/) 1.25 or later
- A running Docker daemon (local socket or remote via `DOCKER_HOST`)

## Building

```sh
make build
```

This produces a static binary at `bin/tug`.

## Installing

```sh
make install
```

This installs `tug` to your `$GOPATH/bin` directory.

## Usage

```sh
tug                          # connect to local Docker socket
tug -docker-host tcp://...   # connect to a remote Docker daemon
tug -version                 # print version and exit
```

## Development

```sh
make run      # build and run
make test     # run tests with race detector and coverage
make lint     # run golangci-lint
make check    # run fmt + vet + lint + test
make clean    # remove build artifacts
```
