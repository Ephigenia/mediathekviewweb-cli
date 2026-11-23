# Contributing

Bug reports, documentation improvements, and pull requests are welcome.
Please follow the [code of conduct](CODE_OF_CONDUCT.md).

For a bug report, open a GitHub issue with the command you ran, what you
expected, what happened, and your Go version. Remove any private data
before posting. Report vulnerabilities separately using the
[security policy](SECURITY.md).

For a pull request:

1. Use Go 1.21 or newer and keep the change focused.
2. Run `make fmt` and `make check` before submitting. See the README's
   [development instructions](README.md#development) for the required tools.
3. Update the README if the change affects usage, and add a focused test
   if it changes behavior. Use local test fixtures, not the live API.
4. Explain what changed and how you tested it.
