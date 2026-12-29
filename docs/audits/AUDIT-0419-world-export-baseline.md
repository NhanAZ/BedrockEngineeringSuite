# AUDIT-0419 — World export resource baseline

P2-C01 measures the paged capture-to-`.mcworld` path at production revision
`444d471`. The benchmark creates a synthetic native capture with one
`StartGame` and two sparse `UpdateBlock` observations per column. Columns
occupy one section at Y=64 in a grid up to 64 columns wide. The palette contains
air and stone. The fixture resolves the stone runtime ID from the sorted palette.
The timed operation scans the capture, reconstructs the world,
writes the archive to a counting sink and closes the scratch database.
Fixture generation is outside the Go benchmark timer.

On Windows amd64, AMD Ryzen 5 PRO 7530U, one run per shape produced the following.
Memory is the process peak working set, including fixture generation and the Go
runtime. Temporary disk is the largest sampled sum of files under the dedicated
temporary directory. It includes the capture and scratch databases, excludes
the test executable, and may miss short-lived peaks. Sampling is nominally every
500 ms plus directory traversal time. Process wall time includes fixture
generation and cleanup.

| Columns | Events | Export time | Process wall time | Peak working set | Sampled temporary bytes | Archive bytes |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 256 | 513 | 351 ms | 2,286 ms | 119,996,416 | 327,627 | 43,077 |
| 4,096 | 8,193 | 5,245 ms | 27,246 ms | 132,456,448 | 9,981,815 | 558,810 |

The larger run allocated approximately 3.19 GB cumulatively during export.
These sparse fixtures do not establish a safe limit for dense chunks, large
registries or long multi-source captures. The existing paging and record limits
remain in effect. No real captures or generated worlds are committed.

Reproduce with `tools/benchmark-world.ps1 -WorkDirectory <existing-directory>
-Columns 4096` or `-Columns 256`. The script builds the test executable,
measures the child process and removes its uniquely named scratch directory.
