# kit

A collection of independent Go packages. Import the packages you need
under `github.com/onnttf/kit`. See [go.mod](go.mod) for the Go requirement.

## Packages

### I/O and integrations

| Package | Purpose |
| --- | --- |
| [dingtalk](dingtalk/) | Build and send DingTalk robot messages. |
| [download](download/) | Download HTTP resources to memory or disk. |
| [excel](excel/) | Read spreadsheets and decode rows into Go structs. |
| [telegram](telegram/) | Send rich messages through the Telegram Bot API. |

### State management

| Package | Purpose |
| --- | --- |
| [fsm](fsm/) | Model state transitions driven by events. |

### Data structures

| Package | Purpose |
| --- | --- |
| [slicex](slicex/) | Compare, group and partition slices. |
| [tree](tree/) | Build, validate and traverse trees. |

## Contributing

See the [contribution guide](CONTRIBUTING.md).

## License

[MIT](LICENSE)
