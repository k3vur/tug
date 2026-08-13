# tug

A completely vibe-coded terminal UI for managing Docker containers.

I like inspecting running pods and containers using [k9s](https://github.com/derailed/k9s), because it's easy to navigate around, looking at logs and shelling into containers. I couldn't find anything similar for plain docker containers; [lazydocker](https://github.com/jesseduffield/lazydocker) exists, but it's defailt view is to cluttered for my taste and it's a little cumbersome to navigate around. It shows too much surrounding info like volumes, images, etc. for what I wanted to achieve.

So without knowing anything about go, I vibe coded this TUI for plain docker containers.


## Screenshots

### Main View

![Main View](./screenshots/tug-main-view.png)

### Inspect View

![Inspect View](./screenshots/tug-inspect.png)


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
