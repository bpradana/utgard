# Choose company defaults

| Profile | Employees | Example teams | Local hours |
|---|---:|---|---|
| enterprise | 480 | Operations, Payroll | 08–17 |
| platform | 144 | Runtime, Delivery | 08–17 |
| commerce | 288 | Storefront, Returns | 08–17 |
| logistics | 720 | Fleet, Customs | 06–20 |
| financial-services | 360 | Treasury, Risk | 09–17 |

Commerce and platform presets select their corresponding profile. Other presets default to enterprise. An explicit `--profile` wins over the file's profile. Provided company details override profile defaults.

Save this as `company.yaml` outside your scenario directory.

```yaml
profile: logistics
name: Meridian Freight
employees: 120
departments: [Dispatch, Finance]
teams: [Fleet, Customs, Accounts]
locations: [North Terminal, West Depot]
currency: IDR
timezone: Asia/Jakarta
emailDomain: example.invalid
established: "2022-01-03"
workdays: [1, 2, 3, 4, 5]
startHour: 8
endHour: 17
holidays: ["2026-01-01"]
```

Inspect `utgard organization --organization company.yaml --seed demo --json`. Expect 120 employees and IDR. In Go, use `utgard.WithOrganizationFS(os.DirFS("."), "company.yaml")` or `WithOrganization` with a Go value. `engine.Organization()` returns a copy.

Use a single trusted YAML or JSON document up to 64 KiB. Choose 1 to 1,000,000 employees, up to 128 entries per list of names, a three-letter uppercase currency and a timezone your host can load. Keep addresses fictional and use only your own domain if replacing the default.
