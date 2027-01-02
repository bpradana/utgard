# The `utgard` command

This command prepares a configuration file. It is a helper on your own machine and not a server: to serve decoys, add the [library](../../README.md#add-it-to-your-service) to your Go service.

`utgard learn` reads saved responses of your API and writes a **host profile**, so that decoys answer in the same style.

## Install

With Go 1.26 or later:

```sh
go install github.com/bpradana/utgard/cmd/utgard@v1.0.0-rc.3
utgard --version
```

Without Go, download a binary for Linux, macOS or Windows (amd64 and arm64) from the [releases page](https://github.com/bpradana/utgard/releases). Check it before you run it:

```sh
gh attestation verify SHA256SUMS --repo bpradana/utgard   # The checksum file comes from this project.
sha256sum --ignore-missing -c SHA256SUMS                  # Your download matches. On macOS: shasum -a 256
```

## Use

```sh
curl -i http://127.0.0.1:8080/customers > list.http
curl -i http://127.0.0.1:8080/customers/nope > missing.http

utgard learn list.http missing.http > profile.json
```

- **Input:** one response in each file, exactly as `curl -i` saves it, up to 1 MiB. Use a local or staging service with invented data.
- **Standard output:** the profile, as JSON.
- **Standard error:** notes about everything that needs your eyes. Read them.
- `--strict` leaves out every JSON name that is not common in errors and lists, because a name can be data, such as a user name.

The command works offline. [Matching your API](../../docs/matching-your-api.md) explains the result with a full example, and how to load it. `utgard.New` checks the profile and returns an error if something does not fit.

## When it complains

| Message | What to do |
|---|---|
| `sample must start with a status line` | Save the response with `curl -i`, not only the body |
| `sample exceeds 1 MiB` | Use a shorter list |
| `Header … has a value that is not saved` | If the value is the same on every response, add it to the profile by hand |
| `names in a … sample can be data and were left out` | If your API always sends these names, add them by hand |

[Utgard](../../README.md) · [MIT license](LICENSE)
