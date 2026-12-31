# How a request moves through Utgard

The engine builds a catalog once. It loads built-in and trusted custom scenarios, validates their references, resolves the fictional organization and binds entry paths. Startup errors reach the caller before it serves traffic.

```mermaid
flowchart TD
    A[Request] --> B{Token checks or decisions enabled?}
    B -->|Yes| C[Check credentials and client decision]
    C -->|Respond| D[Return response]
    C -->|Continue| E{Reserved path?}
    B -->|No| E
    E -->|No| F[Application]
    E -->|Yes| G[Client and engine admission]
    G --> H[Check method and entry or link]
    H --> I[Generate fields and links]
    I --> J[Render and check size]
    J --> K[Track activity and emit event]
    K --> D
```

This diagram shows successful generation. Rejections skip generation and can still produce events. A recognized honeytoken can produce an event before route matching. An entry request, including a rejected method other than OPTIONS, runs the hit callback before its observer. [HTTP behavior](reference/http-behavior.md) describes the resulting responses.

## What a link carries

A new entry journey gets an ID and fixes its expiry, observation time and navigation preference. Each outgoing link increments depth and includes the destination, scenario revision and parent information. The engine encrypts and authenticates this state with AES-GCM and binds it to the continuation prefix.

The default 22-character reference points to encrypted state in a bounded store. Replicas need shared storage to resolve one another’s links. With `WithStatelessLinks(true)` the URL carries that state directly. A changed destination revision, disabled scenario or incompatible key can invalidate it. Links can be copied. Keep them out of logs.

## Where state lives

Records are generated from seeds, indexes and the business calendar. Rendering happens after fields and links are assembled. The client sees the selected representation.

[History and rolling measurements](investigations/history-and-retention.md), token origins, decisions and alert cooldowns use separate storage interfaces. Their default stores live in memory. [Redis](integrations/redis.md) is optional.

Generation releases its reservations before tracking and observers finish. Callbacks still affect latency. [Capacity limits](operations/resource-limits.md) explain what each budget covers.
