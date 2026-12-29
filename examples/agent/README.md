# Agent integration examples

These examples read an existing capture. Keep real captures and their
output private. Build the suite from the repository root and substitute
the path to a capture you are authorized to inspect.

PowerShell invokes the CLI and checks its exit code before parsing JSON.

```powershell
./examples/agent/cli.ps1 -Suite ./bin/bedrock-engineering-suite.exe -Capture ./captures/example
```

The MCP example starts a local stdio server, calls `packet_info` and
closes the session.

```powershell
go run ./examples/agent/mcp ./bin/bedrock-engineering-suite.exe ./captures/example
```

The Go SDK example obtains a typed analysis summary with a deadline.

```powershell
go run ./examples/agent/sdk ./bin/bedrock-engineering-suite.exe ./captures/example
```

The examples use the selected executable's local authority. Use a trusted
binary and a private capture directory. MCP diagnostics go to stderr.
The test in this directory builds the suite and runs all three examples
against a synthetic capture. PowerShell 7 is required for the CLI example.
