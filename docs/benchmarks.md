# Measurements against the targets

Measured on 2026-12-28 in a cloud container: 4 virtual cores (Xeon, 2.8 GHz), 15 GiB memory, Ubuntu 24.04, virtual X display, **no GPU**, WebKitGTK rendering on the CPU. MySQL 8.4 and SQL Server 2022 ran on the same machine. The PRD asks for a laptop with Windows 11 or Ubuntu, so these numbers show the order of size, not the experience on that hardware.

| Metric | Target | Measured | Met |
| --- | --- | --- | --- |
| Start to usable window, warm, 24 starts | P95 ≤ 2 s | 553 to 769 ms | Yes |
| Idle memory of all processes (PSS) | ≤ 150 MiB | 244 and 245 MiB | **No** |
| Memory after a query (PSS) | none | 306 and 307 MiB | |
| Installer | ≤ 30 MiB | .deb 6.5 MiB, Windows 11.4 MiB | Yes |
| Typing in 100 KiB SQL | P95 ≤ 50 ms | P95 49 and 51 ms in two runs | Borderline |
| Typing in 1 MiB SQL | P95 ≤ 50 ms | P95 66 and 76 ms | **No** |
| Scrolling 10,000 rows, 20 columns | ≥ 50 FPS median | 53 and 59 FPS, longest frame 42 ms | Yes |
| Expanding 1,000 tables, cached | P95 ≤ 100 ms | P95 50 and 64 ms | Yes |
| Expanding 1,000 tables, not cached | none | 66 and 69 ms | |
| Client time until the first result shows | ≤ 250 ms | median 61 and 62 ms, P95 137 and 153 ms | Yes |
| Cancel acknowledged | ≤ 250 ms | 56 and 59 ms; stopped on the server after 60 and 63 ms | Yes |
| 100 MiB SQL file | bounded memory | MySQL 6.9 s, SQL Server 12.8 s, heap at most 7 MiB | Yes |
| Export of 1,000,000 rows to CSV | bounded memory | MySQL 5.0 s, SQL Server 7.7 s, heap grew 4 MiB | Yes |
| 100 open, run and close cycles | no leaks | no sessions, jobs, goroutines or results left | Yes |

"Two runs" means two complete runs of the script. Typing, scrolling and result times were measured in WebKitGTK with `tests/perf/webkit.cjs`. Starts and memory come from the release binary with `tests/desktop/smoke.sh`. PSS counts memory shared between processes proportionally, so it falls when other WebKit programs are open. Cold starts, with an empty disk cache, were not measured.

Idle memory by process: application 119 MiB, WebKit page 108 MiB, WebKit network 19 MiB. Inside the application process, the largest parts are Mesa's software renderer with LLVM (30 MiB, needed here because there is no GPU), the program itself (18 MiB), GTK and WebKit. Data held by the Go code is not among the large parts, so reducing it would not reach the target. On Windows the application uses WebView2 instead, and the value there must be measured.

## Comparison with DBeaver

Not measured. The DBeaver release files could not be downloaded in the development environment, so there is no claim that DBNyawit is faster or lighter.

Method for a fair comparison, at least 10 runs per case on one machine, median and P95:

1. Note the versions of the operating system, DBeaver, DBNyawit, the drivers and the server. Use the release builds.
2. Seed the data with `go run ./cmd/dbn-seed`. Use the same TLS settings, a page size of 200 and a result limit of 1,000 rows in both programs.
3. Measure cold start after a reboot, then warm start, both until the explorer accepts input.
4. Measure memory of all processes after 60 seconds of idling: PSS on Linux, private working set on Windows.
5. Measure the time to open `customers`, to show the first result of the same SELECT, to export 1,000,000 rows to CSV with the same options, and to cancel a long query.
6. Report cases where DBeaver is faster as well.
