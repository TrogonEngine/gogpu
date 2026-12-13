# GoGPU

TrogonEngine uses this fork of [gogpu/gogpu](https://github.com/gogpu/gogpu) for desktop windows, input and frame presentation. [wgpu](https://github.com/TrogonEngine/wgpu) handles rendering and compute.

## Open a window

With Go 1.25 or later and a desktop display, run the [triangle example](examples/triangle/main.go) from the repository root.

```sh
go run ./examples/triangle
```

The example creates an 800×600 window and draws an RGB triangle. Set `GOGPU_GRAPHICS_API=software` to run without a GPU.

## Use the fork

Keep the import `github.com/gogpu/gogpu`. Copy the versioned replacements for gogpu, wgpu, goffi and the shader fork (`github.com/gogpu/naga`) from the [Trogon SDK](https://github.com/TrogonEngine/trogon/blob/main/go.mod) into your application's `go.mod`. Go ignores replacements in dependencies.

Create the window with `gogpu.NewApp`, register a draw callback with `OnDraw`, then call `Run`. See the [lifecycle](examples/lifecycle), [IME](examples/ime-check) and [multi-window](examples/multiwindow) examples.

[Architecture](docs/ARCHITECTURE.md) · [Printing](docs/PRINTING.md) · [All examples](examples)

[MIT license](LICENSE) · Andrey Kolkov and GoGPU contributors · [Upstream credits](https://github.com/gogpu/gogpu#acknowledgments) · [Sponsors](SPONSORS.md)
