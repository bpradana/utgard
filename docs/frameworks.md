# Frameworks

Utgard is ordinary `net/http` middleware. The adapters put the same engine into other frameworks.

| Framework | Supported | Adapter | When a decoy answers |
|---|---|---|---|
| `net/http` | Go 1.25 or later | none, use `engine.Middleware(app)` | your handler does not run |
| Chi | v5 | [chi](../adapters/chi/README.md) | your handler does not run |
| Gin | v1 | [gin](../adapters/gin/README.md) | the chain is aborted. Handlers registered later do not run. |
| Echo | v5 | [echo](../adapters/echo/README.md) | `next` is not called |
| Fiber | v2 | [fiberv2](../adapters/fiberv2/README.md) | `c.Next()` is not called |
| Fiber | v3 | [fiberv3](../adapters/fiberv3/README.md) | `c.Next()` is not called |

The adapters need Go 1.26 or later. All of them run the same test suite.

## Middleware order

A request passes your middleware from the outside to the inside. Put Utgard **outside your sign-in, and inside everything that should see all traffic**:

```mermaid
flowchart LR
    R([Request]) --> A[Recovery<br>Request ID<br>Access log<br>Tracing<br>Common headers] --> U[Utgard] --> S[Sign-in<br>Permissions] --> H[Your handlers]
```

| Middleware | Where | Why |
|---|---|---|
| Recovery | outside | It protects the whole server |
| Request ID, access log, tracing | outside | You want decoy visits in your normal logs when you investigate |
| Headers that every answer has, such as CORS or security headers | outside | Otherwise decoys lack them, and a careful visitor sees the difference |
| **Utgard** | here | |
| Sign-in and permissions | inside | If they run first, they answer 401 for a decoy, and fake keys on real routes stay unnoticed |
| Body parsing, caching, business rules | inside | Decoys do not need them |

Do you want decoys that only signed-in users can find? Then put Utgard *inside* your sign-in on purpose. It notices less, but each visit tells you more.

With `net/http`, the outermost call is the outermost layer:

```go
handler := accessLog(engine.Middleware(signIn(app)))
```

With Chi, Gin, Echo and Fiber, the first `Use` is the outermost one. Call `Use` with the adapter **before you register routes**.

## Good to know

- **Real requests are not copied or changed** with `net/http`, Chi, Gin and Echo. Your handler gets the original request and response writer, so streaming and WebSocket upgrades work as before. Fiber needs a copy of the method, path and headers for Utgard. Your handler still uses the original.
- **Bodies are not read.** Only an optional trap reads the body, and only on its own paths.
- **Unknown paths stay with your framework,** including its own 404 page. Utgard adds the 404 of your [host profile](matching-your-api.md) only below a decoy.
- **Behind a proxy,** the adapters do not read forwarded headers, even if your framework does. Set [`Identify`](blocking.md#get-identify-right).
- **Cost:** [Performance](performance.md) compares them.
