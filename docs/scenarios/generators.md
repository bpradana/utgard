# Choose a field generator

A generator turns a seed into a value. Run `utgard generators --json` for the current CLI list. Use `engine.Generators()` to include generators registered by your application.

| Need | Generator examples |
|---|---|
| Identifier or short code | `uuid`, `reference` |
| Basic sample values | `city`, `company`, `timestamp` |
| People | `faker.name`, `faker.job_title`, `faker.username`, `faker.email` |
| Places and products | `faker.city`, `faker.country`, `faker.product_name`, `faker.color` |
| Text and files | `business.text`, `faker.sentence`, `faker.book_title`, `faker.mime_type` |
| Organization | `organization.name`, `organization.currency`, `organization.timezone`, `business.unit`, `business.partner` |
| Staff | `employee.email`, `employee.manager`, `employee.role`, `employee.title`, `department.name`, `team.name`, `office.name`, `location.name` |
| Amounts | `invoice.quantity`, `invoice.unit_price`, `invoice.total` |

`employee.title` combines a staff member’s department and role. Use it with the `employee` entity. `business.text` generates short messages, issue titles, ticket summaries or article titles for the corresponding built-in entities and task titles for other entities.

## Choose the output type

This fragment belongs under `fields`. Strings are the default. Quote JSON literals in YAML so the generator receives text it can parse.

```yaml
code: {generator: reference, prefix: "BK-"}
format: {generator: enum, values: [print, audio]}
quantity: {generator: invoice.quantity, type: number}
enabled: {generator: enum, type: json, values: ['true', 'false']}
policy: {generator: enum, type: json, values: ['{"attempts":3}']}
```

String fields can have a prefix, including string enums. Typed fields cannot. Use `type: json` for arrays, null, booleans and objects. Use an [entity](../organization/shared-identities.md) to keep related values consistent.

For email, keep `example.invalid` or configure a domain you control. [Write a generator](custom-generators.md) when none of the built-ins fits.
