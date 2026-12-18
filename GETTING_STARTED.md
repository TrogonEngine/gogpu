# Trogon Platform

Desktop windows, input and frame presentation for Trogon, in Go without cgo. [gpu](https://github.com/TrogonEngine/gpu) does the rendering and compute.

[Documentation](https://trogonengine.github.io/docs/platform/) · [All modules](https://trogonengine.github.io/docs/#modules) · Fork of [gogpu/gogpu](https://github.com/gogpu/gogpu)

## Install

**Requirements:** Go 1.27 or newer

```sh
go get github.com/trogonengine/platform@main
```

The package name is `gogpu`. Use `@main`: the older tags come from upstream and carry its module path.

## Open a window

```sh
go run ./examples/triangle
```

The [example](examples/triangle/main.go) opens an 800×600 window with an RGB triangle. Set `GOGPU_GRAPHICS_API=software` to run without a GPU.

In your program, create the window with `gogpu.NewApp`, register a draw callback with `OnDraw`, then call `Run`. See the [lifecycle](examples/lifecycle), [IME](examples/ime-check) and [multi-window](examples/multiwindow) examples, or [all of them](examples).

## Documentation

- [Architecture](docs/ARCHITECTURE.md)
- [Printing](docs/PRINTING.md)
- [Window transparency on Windows](docs/windows-transparency.md)

## License

[MIT](LICENSE) · Andrey Kolkov and GoGPU contributors · [Upstream credits](https://github.com/gogpu/gogpu#acknowledgments) · [Sponsors](SPONSORS.md)
