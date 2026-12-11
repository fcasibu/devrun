# devrun

A simple CLI tool for running multiple named processes concurrently from a single terminal command

> [!WARNING]
> Project is currently under development

## Usage

```bash
devrun \
  -task 'web=npm run dev' \
  -task 'api=go run ./cmd/api' \
  -task 'css=npm run watch:css'
```

## License

This project is licensed under the MIT License. See [LICENSE](./LICENSE) for more details.
