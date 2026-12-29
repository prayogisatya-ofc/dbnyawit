# Requirement checklist

Every requirement of the PRD with its state in 1.0.0. All tests ran on Linux. 84 are tested, 3 are partial and 4 are not built, 3 of those because the PRD places them after 1.0.

| ID | State | Evidence and limits |
| --- | --- | --- |
| CON-01 | Tested | Browser tests |
| CON-02 | Tested | Browser tests |
| CON-03 | Tested | Browser tests, `TestErrorMapping` |
| CON-04 | Tested | Browser tests with two servers |
| CON-05 | Tested | Restart test with GNOME Keyring; `TestStore` |
| CON-06 | Tested | `TestTLS` |
| CON-07 | Tested | Browser tests, `TestReadOnlyAndUnlock` |
| CON-08 | Tested | `TestConnectionLoss` |
| CON-09 | Tested | `TestSSHTunnel`, SSH browser test |
| CON-10 | **Partial** | Named instance with a stand-in for the browser service. Only SQL Server authentication |
| CON-11 | Tested | Browser tests |
| CON-12 | Tested | Timeouts, pool size, server name and TLS options. No free-form driver options |
| EXP-01 | Tested | Browser tests |
| EXP-02 | Tested | Browser tests with 1,000 tables |
| EXP-03 | Tested | Conformance tests on nine servers |
| EXP-04 | Tested | Browser tests |
| EXP-05 | Tested | Browser tests |
| EXP-06 | **Partial** | Procedures, functions, triggers, constraints and comments. No sequences |
| EXP-07 | Tested | `TestFindTemplatesAndQueryExport`, browser tests |
| EXP-08 | Tested | Browser tests |
| EXP-09 | Tested | Browser tests |
| SQL-01 | Tested | Browser tests |
| SQL-02 | Tested | Browser tests |
| SQL-03 | Tested | `TestLocate`, browser tests |
| SQL-04 | Tested | `TestCancelAndTimeout` |
| SQL-05 | Tested | `TestScriptsAndContext` |
| SQL-06 | Tested | Browser tests, store tests |
| SQL-07 | Tested | `TestReadOnlyAndUnlock` |
| SQL-08 | Tested | `TestSplitGolden`, `TestSplitRejectsAmbiguity` |
| SQL-09 | Tested | `TestScriptsAndContext`, browser tests |
| SQL-10 | Tested | Conformance tests, browser tests |
| SQL-11 | Tested | Browser tests, `sql.test.ts` |
| SQL-12 | Tested | `sql.test.ts`, browser tests |
| SQL-13 | Tested | Browser tests |
| SQL-14 | Tested | `TestTransactions`, browser tests |
| SQL-15 | **Partial** | Estimated plans: `TestSessionsAndPlans`. No actual plans |
| SQL-16 | Tested | `shortcuts.test.ts`, browser tests |
| FIL-01 | Tested | Browser tests with replaced file dialogs |
| FIL-02 | Tested | Browser tests |
| FIL-03 | Tested | Browser tests, `TestExternalChangeIsNotOverwritten` |
| FIL-04 | Tested | `TestRoundTrip`, `TestEncodingIsNeverGuessed` |
| FIL-05 | Tested | `TestRoundTrip`, `TestWriteAtomicFailureKeepsOriginal` |
| FIL-06 | Tested | `TestLargeSQLFile`, `TestScriptFiles` |
| FIL-07 | Tested | `TestScriptFiles`, browser tests |
| FIL-08 | Tested | Browser tests; preview in the "Run SQL file" window |
| FIL-09 | Tested | Open the entry, then save as |
| DAT-01 | Tested | Browser tests |
| DAT-02 | Tested | Browser tests, `webkit.cjs` |
| DAT-03 | Tested | `TestBrowse` |
| DAT-04 | Tested | `TestBrowse` |
| DAT-05 | Tested | Browser tests |
| DAT-06 | Tested | `TestResultCapsAndRelease` |
| DAT-07 | Tested | Browser tests, `edits.test.ts` |
| DAT-08 | Tested | `TestRowEdits`, browser tests. A save can be taken back: `TestUndoSave`, `sawit.cjs` ([0010](decisions/0010-taking-back-a-save.md)) |
| DAT-09 | Tested | `TestRowEdits`, `TestRowEditsWithChosenKey`, `TestChosenKeyMatchesEveryType`, `rowkey.test.cjs` ([0008](decisions/0008-chosen-row-key.md)) |
| DAT-10 | Tested | Browser tests. Values from files up to 4 MiB |
| DAT-11 | Tested | Browser tests |
| DAT-12 | Tested | Browser tests |
| DAT-13 | Tested | `TestRowEdits`, browser tests |
| DDL-01 | Tested | Conformance tests, browser tests |
| DDL-02 | Tested | Browser tests |
| DDL-03 | Tested | `TestDesigner`, browser tests |
| DDL-04 | Tested | `TestDesigner` |
| DDL-05 | Tested | Browser tests |
| DDL-06 | Tested | Browser tests, `TestDestructive` |
| DDL-07 | Tested | Browser tests |
| DDL-08 | Tested | `TestDesigner` |
| DDL-09 | Tested | Definitions open in the SQL editor |
| IO-01 | Tested | `TestExportCSV`, browser tests |
| IO-02 | Tested | `TestTransferRoundTrips`. CSV is UTF-8, with or without a byte order mark |
| IO-03 | Tested | `TestTransferRoundTrips` |
| IO-04 | Tested | `TestTransferRoundTrips`, `TestImportFailures` |
| IO-05 | Tested | `TestTransferRoundTrips`, `TestReadsForeignWorkbook`. Sheet can be chosen, range cannot |
| IO-06 | Tested | `TestScriptFiles` |
| IO-07 | Tested | `TestImportFailures` |
| IO-08 | Tested | `TestExportMillionRows` |
| IO-09 | **Not built** | P2, after 1.0 |
| ADM-01 | Tested | Browser tests |
| ADM-02 | Tested | Browser tests |
| ADM-03 | Tested | `TestSessionsAndPlans`; refreshed by hand |
| ADM-04 | Tested | `TestSessionsAndPlans` |
| ADM-05 | **Not built** | P2, after 1.0 |
| ADM-06 | **Not built** | P2, after 1.0 |
| WSP-01 | Tested | Browser tests |
| WSP-02 | Tested | Browser tests |
| WSP-03 | Tested | Store tests, restart test, window size in `smoke.sh` |
| WSP-04 | Tested | Browser tests |
| WSP-05 | Tested | Restart test |
| WSP-06 | Tested | Browser tests |
| WSP-07 | Tested | Browser tests. The guide is part of the application |
| WSP-08 | **Not built** | The interface is Indonesian only, by request of the owner; there is no language switch |

## Additions asked for by the owner

Not in the PRD.

| Addition | State | Evidence |
| --- | --- | --- |
| Taking a save back | Tested | `TestUndoSave` on nine servers, `sawit.cjs` |
| Start screen with connections and activity | Tested | `TestActivity`, `garden.test.ts`, `sawit.cjs` |
| Picture of a result for a chat | Tested | `picture.test.ts`, `sawit.cjs`. The clipboard was tried by hand in WebKitGTK; not on Windows |
| Explained server errors | Tested | `TestExplainedErrors` on nine servers, `sawit.cjs` |
| Query builder and completion after `JOIN` | Tested | `TestComposedQueries`, `TestComposeAcrossDatabases` and `TestNamesNeedNoQuotes` on nine servers, `TestGuess`, `spec.test.ts`, `sawit.cjs` |

## Acceptance cases

| Case | Result | Note |
| --- | --- | --- |
| AC-01 | Pass |  |
| AC-02 | Pass | On Linux |
| AC-03 | Pass |  |
| AC-04 | Pass |  |
| AC-05 | Pass |  |
| AC-06 | Pass |  |
| AC-07 | Pass |  |
| AC-08 | Pass |  |
| AC-09 | Pass |  |
| AC-10 | Pass |  |
| AC-11 | Pass |  |
| AC-12 | Pass |  |
| AC-13 | Pass |  |
| AC-14 | Pass |  |
| AC-15 | Pass |  |
| AC-16 | Pass |  |
| AC-17 | Pass |  |
| AC-18 | Pass |  |
| AC-19 | Pass |  |
| AC-20 | **Open** | Linux passes. Windows builds but has not run on Windows |
| AC-21 | Pass |  |
| AC-22 | Pass |  |
| AC-23 | **Open** | Measured and documented. Memory and 1 MiB typing miss the target; no DBeaver comparison |

## Release checklist (PRD 14.1)

The owner decided on 2026-12-29 to release 1.0.0 with the run on real Windows, the memory target and the DBeaver comparison still open.

- [x] P0 and P1 scope reviewed. Exceptions: CON-10, EXP-06 and SQL-15 in part, and WSP-08. **The product owner has not approved them yet.**
- [x] Compatibility matrix published
- [ ] Packages tested on clean supported systems: Ubuntu 22.04 and 24.04 yes, Windows no
- [x] Checksums, version, licence inventory and dependencies
- [x] User guide, security defaults, privacy settings and known limitations
- [x] No known critical defect that loses data; no sensitive fixtures
- [ ] Benchmark report: targets and results yes, DBeaver only as a method
