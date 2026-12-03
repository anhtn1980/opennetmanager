# sdk/

Reserved for the plugin SDK (SPEC-003): helper libraries and examples for
vendor adapters that talk to the core over the gRPC plugin contract in
`proto/`. Empty in M1; the first content arrives with the plugin work after M1.
The SDK may only depend on `proto/` and generated code, never on `internal/`.
