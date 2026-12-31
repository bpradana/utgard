# Keep a person recognizable across scenarios

Compare these two field definitions from the perspective of a scenario author.

```yaml
employee_id: {generator: uuid, entity: employee}
sender: {generator: faker.name, entity: employee}
```

Both refer to the same employee index. An HR resource with `entity: employee` can use `uuid` for its ID and `faker.name` for its display name. The matching generators produce the same values across scenarios. Field-level entity settings take precedence over the resource entity. Enum choices and timestamps also depend on the field name.

A group changes how indexes map. By default six employees share a team. Configure team sizes and participant counts in the [organization profile](../organization.md). Five messages share a conversation. Each project lists two repositories and builds are grouped four per repository. Read [relationships](../scenarios/relationships.md) before linking child records to parents.

Built-in entity names can activate extra behavior. For example, `employee` adds access groups, `invoice` adds items and `build` adds a commit time. Use distinct entity names for unrelated custom concepts.

By default the secret helps determine the company. Set the same `WithOrganizationSeed` across replicas to keep entity identities stable through key rotation. Unbound fields still depend on the route seed. Test both kinds before rotating.
