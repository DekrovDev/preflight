# preflight

Fast, zero-dependency local environment & "works on my machine" preflight checker.

## What it checks

- **Runtimes & CLI tools**: Auto-detects version constraints from `package.json` (`engines`, `packageManager`), `.nvmrc`, `go.mod`, `pyproject.toml`, `.python-version`, `Cargo.toml`, `rust-toolchain.toml`, `docker-compose*.yml`, or explicit `.preflight.toml`.
- **Free ports**: Verifies local ports (e.g. `PORT=3000` from `.env` or `free_ports` in `.preflight.toml`) are not already in use.
- **Local TCP services**: Checks reachability of local databases/caches (`localhost:5432`, `127.0.0.1:6379`) inferred from `.env` URLs or `tcp_services`.
- **Required files**: Flags missing `.env` (when `.env.example` exists) or custom `required_files`.

All checks run concurrently in milliseconds.

## Usage

```bash
preflight
preflight check --dir ./my-app --json
preflight init
```

## Links

- All links: [links.dekrov.com](https://links.dekrov.com)
