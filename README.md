# In-memory rate limiter

A Go rate limiter with a demo HTTP gateway for `POST /v1/chat` and
`POST /v1/complete`. Each client and endpoint pair has its own quota, so the
same client can exhaust its chat quota and still make completion requests.

## Run the gateway

The module requires Go 1.27.4 or later and uses the Go standard library.

```sh
go run ./cmd/server
```

The server defaults to port `8080` and uses the sliding-window policy. To run
the token-bucket policy on a different port, use the following command.

```sh
STRATEGY=policy_b PORT=8081 go run ./cmd/server
```

## Rate-limiting policies

| Strategy | Gateway behavior per client and endpoint |
| --- | --- |
| `policy_a` | Sliding window. Up to 5 accepted requests in the last 10 seconds. A slot opens when the oldest counted request leaves the window. |
| `policy_b` | Token bucket. Starts with 5 tokens and refills continuously at 0.5 tokens per second, up to 5 tokens. Each accepted request spends 1 token. |

## HTTP API

Send a request with `X-Client-ID`. Requests without that header share the
`anonymous` quota for the endpoint.

```sh
curl -i -X POST -H 'X-Client-ID: alice' http://localhost:8080/v1/chat
```

Both POST endpoints return a sample JSON reply with `200 OK` when allowed and
`429 Too Many Requests` when the quota is exhausted. Both responses include
the following headers.

| Header | Value |
| --- | --- |
| `X-RateLimit-Policy` | The active strategy. |
| `X-RateLimit-Remaining` | Additional requests that can be accepted immediately after this decision. Rejected requests report `0`. |
| `X-RateLimit-Reset-Ms` | For the sliding window, milliseconds until the oldest counted request expires. For the token bucket, `0` on acceptance and milliseconds until the next full token on rejection. Fractional milliseconds are truncated. |

Use `GET /stats` to see the active strategy, total accepted and rejected
requests, and the number of tracked client and endpoint pairs.

```sh
curl http://localhost:8080/stats
```

## Go package

Create a limiter with `NewRateLimiter("policy_a")` or
`NewRateLimiter("policy_b")`. Call
`Check(clientID, endpoint, limit, windowMs, capacity, refillRate)` to get a
`Decision` with `Allowed`, `Remaining`, and `ResetAfterMs`. Policy A uses
`limit` and `windowMs`. Policy B uses `capacity` and `refillRate`, measured
in tokens per second. `Stats()` returns the same metrics as the HTTP stats
endpoint.

A mutex protects quota updates and stats inside one server process. Every
replica has its own state, and a server restart clears its quotas and
counters. [Concurrency and deployment reflection](REFLECTION.essay)

## Tests

Run the unit tests with Go's race detector.

```sh
go test -race ./...
```

With the gateway running, use the HTTP smoke client from a second terminal.
It checks five successful requests followed by a `429`, along with the
remaining quota and reset headers.

```sh
go run ./cmd/test_client
```

If you started the gateway on port `8081`, use
`BASE_URL=http://localhost:8081 go run ./cmd/test_client`.
