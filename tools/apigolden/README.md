# GoGPU API snapshots

`apigolden` records public Go declarations for four platforms. Run these commands from the repository root to regenerate and compare the [snapshots](testdata).

```sh
GOWORK=off go -C tools run ./apigolden -out apigolden/testdata/api_windows.txt
GOWORK=off go -C tools run ./apigolden -goos linux -out apigolden/testdata/api_linux.txt
GOWORK=off go -C tools run ./apigolden -goos darwin -goarch arm64 -out apigolden/testdata/api_darwin.txt
GOWORK=off go -C tools run ./apigolden -goos js -goarch wasm -out apigolden/testdata/api_wasm.txt
git diff --exit-code -- tools/apigolden/testdata
```

Expect an empty diff unless you changed the API. Review breaking changes before committing snapshots with the code. Add new public packages to `publicPackages` and adjust `contextFloors` only after checking the package and identifier counts.

Run `GOWORK=off go -C tools test ./apigolden` to test the formatter.
