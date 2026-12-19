# `lariv.phase_stream`

`lariv.phase_stream` (v0.0.1, fingerprint `3e8b4c9a-1f2d-4a6e-9b3c-7d5f1e2a8c04`) streams Lariv phase lifecycle events (`core.PhaseEvent`) as newline-delimited JSON over a temporary Unix domain socket.

## Lifecycle & Dependencies

```mermaid
flowchart LR
    P["ProvideStreamPhase.Begin<br/>(listen socket.sock + print path)"] --> H["core.PhaseHook broadcasts<br/>JSON core.PhaseEvent lines"]
    H --> E["ProvideStreamPhase.End<br/>or SIGINT / SIGTERM cleanup"]
```

No plugin dependencies.

## Bus Keys

| Key Path | Type | Stage | Description |
| :--- | :--- | :--- | :--- |
| `("core", "total_phases")` | `int` | Provide (read) | Used to seed the initial `begin/running` event for `ProvideStreamPhase`. |
| `("phase_stream", "hub")` | `*streamHub` | Provide (write), Hook/End (read) | Internal broadcast hub managing the listener and client connections. |

## Surface Area

- **Stdout contract**: `ProvideStreamPhase.Begin` prints the absolute path to `<tmpDir>/socket.sock` on a single line.
- **Socket protocol**: newline-delimited JSON encoding of `core.PhaseEvent` structs.
- **Signal handling**: registers `os.Interrupt` and `syscall.SIGTERM` cleanup via `hub.watchSignals()`.

## Examples

Verified in [example_test.go](./lib/example_test.go):

```go
p := phasestreamlib.GetPlugin()
fmt.Println(p.Name, "provide:", len(p.Provide), "hooks:", len(p.PhaseHooks))
// Output:
// lariv.phase_stream provide: 1 hooks: 1
```

Reading the stream from a supervisor process:

```bash
sock=$(./lariv) # first line printed to stdout
socat - UNIX-CONNECT:"$sock"
```

## Key Design Decisions

- **Manual initial event**: `core.Run` emits `phase_stream.provide` `begin/running` before the hub exists on the bus, so `ProvideStreamPhase.Begin` seeds `lastPayload` manually when `("core", "total_phases")` is present.
- **Late-subscriber snapshot**: New clients immediately receive the most recent `lastPayload` upon connecting so monitors do not miss the active blocking phase.
- **Bounded non-blocking fan-out**: Every write uses a `100ms` deadline (`writeTimeout`); slow or broken clients are closed and removed instead of stalling `core.Run`.
- **Idempotent teardown**: `streamHub.close()` guards against double-closing between `ProvideStreamPhase.End` and `SIGINT`/`SIGTERM`, stops signal notifications, closes all sockets, and removes the temp directory.
