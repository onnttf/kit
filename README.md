# kit

A collection of independent Go packages. Import the packages you need
under `github.com/onnttf/kit`. See [go.mod](go.mod) for the Go requirement.

## Packages

| Package | Purpose | Verification |
| --- | --- | --- |
| [dingtalk](dingtalk/) | Build and send DingTalk robot messages. | [Delivery and payloads](dingtalk/README.md#verification) |
| [download](download/) | Download HTTP resources to memory or disk. | [Limits and file writes](download/README.md#verification) |
| [excel](excel/) | Read spreadsheets and decode rows into Go structs. | [Workbook](excel/excel_test.go) and [decoding](excel/decode_test.go) |
| [telegram](telegram/) | Send rich messages through the Telegram Bot API. | [Rich messages](telegram/README.md#verification) |
| [fsm](fsm/) | Model state transitions driven by events. | [Transitions and concurrency](fsm/fsm_test.go) |
| [slicex](slicex/) | Compare, group and partition slices. | [Ordering and duplicates](slicex/slicex_test.go) |
| [tree](tree/) | Build, validate and traverse trees. | [Updates and traversal](tree/README.md#verification) |

## Contributing

See the [contribution guide](CONTRIBUTING.md).

## License

[MIT](LICENSE)
