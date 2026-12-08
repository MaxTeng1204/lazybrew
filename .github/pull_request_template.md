## What and why

<!-- What changes for users, and why. Link the issue if there is one. -->

## Checklist

- [ ] `go fmt ./...`, `go vet ./...` and `go test -race ./...` pass
- [ ] Behaviour changes have a focused regression test
- [ ] Screens that changed have their golden files updated (`go test ./pkg/gui -run TestGoldenScreens -update`) and the diff reviewed
- [ ] README, in-app help and footer agree with any new or changed shortcut
- [ ] Anything that changes Homebrew state still shows the full command and waits for confirmation
