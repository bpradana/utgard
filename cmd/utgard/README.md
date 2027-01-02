# The `utgard` command

`utgard learn` writes a host profile, so that decoys answer in the style of your own API.

```sh
go install github.com/bpradana/utgard/cmd/utgard@v1.0.0-rc.1
```

Save some responses of your API with `curl -i`, and give them to the command:

```sh
curl -i https://api.example.com/customers > list.http
curl -i https://api.example.com/customers/nope > missing.http

utgard learn list.http missing.http > profile.json
```

The command works offline. It keeps the structure of the responses and replaces the values. Notes about anything that needs a manual check go to standard error, so they do not end up in the file.

Names in a response can be data as well, such as a user name. The command leaves out names with digits and tells you about unusual ones. With `--strict` it keeps only names that are common in errors and lists.

[Matching your API](../../docs/matching-your-api.md) explains the result and how to load it.

[Utgard](../../README.md) · [MIT license](LICENSE)
