# Trogon Platform

Open windows, handle input and present frames in Go without cgo. The package name is `gogpu`.

[Window lifecycle](GETTING_STARTED.md#open-a-window) · [Architecture](https://trogonengine.github.io/docs/platform/architecture/) · [Printing](https://trogonengine.github.io/docs/platform/printing/)

## Install

**Requirements:** Go 1.27 or newer

Run this command inside your Go module.

```sh
go get github.com/trogonengine/platform@main
```

Use `@main` because older tags use the upstream module path.

## Try it

From the repository root, run the [triangle example](examples/triangle). Set `GOGPU_GRAPHICS_API=software` to try it without a GPU.

```sh
go run ./examples/triangle
```

[All modules](https://trogonengine.github.io/docs/modules/) · [Changelog](https://trogonengine.github.io/docs/changelogs/platform/)

[MIT](LICENSE) · Fork of [gogpu/gogpu](https://github.com/gogpu/gogpu)
