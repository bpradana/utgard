# Build a lending catalog

Use an empty directory for this exercise. Save the following as `library.yaml`. The scenario name is how you'll select it at startup.

```yaml
apiVersion: utgard/v1
kind: Scenario
metadata:
  name: library
  description: Fictional lending catalog
spec:
  entry: branches
  resources:
    branches:
      fields:
        id: {generator: uuid}
        location: {generator: city}
      relations:
        holdings: {resource: books, cardinality: many}
    books:
      fields:
        title: {generator: faker.book_title}
        genre: {generator: faker.book_genre}
        code: {generator: reference, prefix: BK-}
        format: {generator: enum, values: [print, audio, digital]}
      relations:
        branch: {resource: branches, cardinality: one}
```

Read from `entry`. The first record is a branch. Its `holdings` link leads to books. Each book has a generated title, a prefixed code, and a format chosen from three options.

```sh
utgard validate . --scenario library
utgard serve --dir . --scenario library
```

Open [the first branch](http://127.0.0.1:9080/api/admin). Follow **holdings**, then **next**. Look for a different book. Select **branch** to return to the first branch. Stop with Ctrl-C.

Try adding `language: {generator: faker.language}` beside `title`, using the same indentation. Restart and check a book for the new value. Validation errors usually identify the file and offending field.

To use the file in your service, put it under `catalog/` relative to your process directory. Import `os` and add these options to your engine. You can also pass an embedded filesystem rooted at your scenario directory.

```go
utgard.WithScenarioFS(os.DirFS("catalog")),
utgard.WithScenarios("library"),
```

Keep that directory dedicated to trusted scenario files. Loading walks subdirectories and attempts to read every JSON and YAML file.

Prefer JSON? `utgard init lending` prints a warehouse-based starter to standard output. Save it in a separate directory and adapt its resources.

[Learn how links choose a record](relationships.md)
