# devrun

[![License](https://img.shields.io/github/license/fcasibu/devrun)](LICENSE)

A simple CLI tool for running multiple named processes concurrently from a single terminal command

> [!WARNING]
> Project is currently under development

## Usage

```bash
devrun \
  -t 'web=npm run dev' \
  -t 'api=go run ./cmd/api' \
  -t 'css=npm run watch:css'
```
