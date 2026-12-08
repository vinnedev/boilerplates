# Certificate trust

Use the runtime's trust store when it already trusts the peer's certificate chain. Create `certs/` only when the HTTP service needs an additional public certificate or CA bundle. This can apply to an outbound HTTPS request, a database or broker connection, or client certificate verification on an inbound mutual TLS connection.

For each trust bundle, document which connection uses it, how the deployment supplies it, where the process reads it, and how rotation takes effect. For PostgreSQL, the driver reads the bundle path from `sslrootcert` in `DATABASE_URL`, together with `sslmode=verify-full`. Verify the TLS handshake in the packaged service. Keep private keys, passwords, and tokens in the deployment's secret configuration.

[Shared clients](../lib/README.md) · [Configuration](../config/README.md) · [Architecture map](../README.md)
