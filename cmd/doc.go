package cmd

// Scenario map: every row of specs/001-awx-log-download/quickstart.md and
// the test that covers it.
//
//	US1-1  standalone job layout                   cmd/get_test.go      TestGetStandaloneJob
//	US1-2  workflow with children, do_not_run      cmd/get_test.go      TestGetWorkflow
//	US1-3  unknown id: exit 1, no folders          cmd/get_test.go      TestGetUnknownJob
//	US2-1  two servers, 25 runs                    cmd/update_test.go   TestUpdateTwoServers
//	US2-2  one/all servers down: exit 1/3          cmd/update_test.go   TestUpdateServerDown
//	US2-3  --org filter                            cmd/update_test.go   TestUpdateOrgFilter
//	US3-1  running job gets awxlog.pending         cmd/update_test.go   TestUpdateTokenLifecycle
//	US3-2  finished: refreshed, token removed      cmd/update_test.go   TestUpdateTokenLifecycle
//	US3-3  repeat: reused, no artifact requests    cmd/update_test.go   TestUpdateTokenLifecycle
//	US3-4  running workflow, mixed children        cmd/get_test.go      TestGetRunningWorkflow
//	US3-5  --force                                 cmd/get_test.go      TestGetForce
//	US4-1  self-signed refused with hint           internal/awx/transport_test.go TestTLSModes, cmd/ping_test.go TestPingUntrusted
//	US4-2  insecure_skip_verify warns              internal/awx/transport_test.go TestTLSModes, cmd/ping_test.go TestPing
//	US4-3  503s / dropped connections retried      internal/awx/retry_test.go TestRetry503ThenSuccess, TestEventsDropAndResume
//	US4-4  retries exhausted: token kept           cmd/update_test.go   TestUpdateRetriesExhausted
//	US5-1  failed job summary + schema             internal/summary/summary_test.go TestFailedJobSummary
//	US5-2  same fields for every server type       internal/summary/summary_test.go TestMinimalAndWorkflowSummariesValidate
//	FR-020 list (offline, filters, formats)        cmd/list_test.go     TestListCommand, internal/listing/listing_test.go
//	Edge   interrupted download                    cmd/get_test.go      TestGetInterrupted
//	Edge   two processes on one root (locked)      internal/fetch/runner_test.go TestConcurrentRunnersSameRun
//	Edge   no org/project, child job, nesting      cmd/get_test.go      TestGetEdgeCases
//	Edge   rename keeps folder                     internal/layout/layout_test.go TestFindExistingAfterRename
//	Edge   200 MB log, 100k events                 internal/fetch/job_test.go TestLargeLogConstantMemory
//	SC-008 no secret in output/files               cmd/secrets_test.go  TestSecretsNeverLeak
