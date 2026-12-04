# Feature Specification: AWX/AAP/Ascender Job & Workflow Log Downloader

**Feature Branch**: `001-awx-log-download`

**Created**: 2026-12-04

**Status**: Draft

**Input**: User description: "Create a tool that helps engineers download the job and workflow logs from AWX/AAP and Ascender. Keep the structure intact and based on "<server>/<organisation>/<project>/[<workflow number>|<job number>]/<job number>/<targets>" where targets are the information needed to the user and later agents to derive information helping them to create report and debug standing issues. Assume in connection that the line is not always secure and that certificates are not always valid. There are multiple potential servers and you can be asked to get all jobs in a specific timeframe. If a job is still running, mark it with a token file. If the token file is no longer relevant remove it. If the token file does not exist is means that when asked to download the task you can re-use the existing files."

## Clarifications

### Session 2026-12-04

- Q: What goes in the `<project>` folder for a workflow? → A: The fixed placeholder `_workflows` (recommended default; the user moved to planning without answering, so this can still be changed).
- Q: What is the default timeframe for a bulk download? → A: The last 7 days, ending now (user input to `/speckit-plan`).
- Q: How do users see what has been downloaded? → A: A listing of downloaded workflows and runs from the local folder tree, with no server contact (user input to `/speckit-plan`).

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Download a single job or workflow by number (Priority: P1)

An engineer investigating a failure knows the job or workflow number on a given automation server. They ask the tool to fetch it. The tool places everything needed to understand that run in a predictable local folder: `<server>/<organisation>/<project>/<top-level number>/<job number>/<targets>`. For a workflow, the top-level number is the workflow number and every job that ran inside the workflow gets its own sub-folder. For a standalone job, the top-level number and the job number are the same, so all runs share one uniform layout.

**Why this priority**: This is the smallest unit of value: one failing run, fully captured locally, ready to read or hand to an analysis agent. All other stories build on it.

**Independent Test**: Point the tool at one server and one known finished job number, then check that the expected folder exists with every target artifact present and readable offline.

**Acceptance Scenarios**:

1. **Given** a finished standalone job 1234 in organisation "Ops", project "infra", on server "awx-prod", **When** the engineer requests job 1234 from "awx-prod", **Then** the folder `awx-prod/Ops/infra/1234/1234/` contains every target artifact listed in FR-010.
2. **Given** a finished workflow 5000 that ran jobs 5001, 5002 and 5003, **When** the engineer requests workflow 5000, **Then** the workflow folder `5000/` holds the workflow-level artifacts, and the sub-folders `5000/5001/`, `5000/5002/` and `5000/5003/` each hold the full job artifacts.
3. **Given** a job number that does not exist on the server, **When** the engineer requests it, **Then** the tool reports clearly that the job was not found and creates no folders.

---

### User Story 2 - Download all jobs in a timeframe across servers (Priority: P1)

An engineer preparing an incident report or a weekly review asks the tool for every job and workflow that ran between two points in time. They can choose one server, several servers, or all configured servers. They can narrow the result by organisation or project. The tool fetches each matching run into the same structure as Story 1.

**Why this priority**: The user called out multiple servers and timeframe retrieval as core needs. Reports and recurring-issue analysis depend on bulk, period-based collection.

**Independent Test**: Configure two servers, request a 24-hour window, then compare the downloaded runs with the runs each server lists for that window.

**Acceptance Scenarios**:

1. **Given** two configured servers with 10 and 15 runs in the requested window, **When** the engineer requests that window for all servers, **Then** all 25 runs are present locally under their server's folder.
2. **Given** a timeframe request, **When** one server cannot be reached, **Then** the tool still downloads from the other servers and ends with a summary that names the unreachable server and the reason.
3. **Given** a timeframe request filtered on organisation "Ops", **When** the request completes, **Then** only runs belonging to "Ops" are downloaded.

---

### User Story 3 - Incremental re-download with running-job markers (Priority: P2)

An engineer, or a scheduled process, repeats the same request later. Runs that were already complete locally are not downloaded again. Runs that were still in progress last time are marked with a token file, so the tool knows to refresh them. When such a run has finished, the tool fetches the final artifacts and removes the token file.

**Why this priority**: This makes repeated and scheduled collection cheap and safe. Without it, every request would download everything again over slow or unreliable lines.

**Independent Test**: Download a running job, check that the token file exists, wait for the job to finish, run the same request again, then check that the artifacts are updated and the token file is gone. Run once more and check that nothing is downloaded from the server.

**Acceptance Scenarios**:

1. **Given** a job that is still running, **When** it is downloaded, **Then** its job folder contains the in-progress token file next to the partial artifacts.
2. **Given** a local job folder with a token file, and the job has since finished on the server, **When** the same job is requested again, **Then** all artifacts are refreshed to their final state and the token file is removed.
3. **Given** a local job folder without a token file, **When** the same job is requested again, **Then** the tool reuses the existing files, transfers no job artifacts, and reports the job as "reused".
4. **Given** a workflow that is still running, **When** it is downloaded, **Then** the workflow folder carries a token file, and so does each child job folder whose job has not finished. Child jobs that have finished carry no token file.
5. **Given** an engineer who explicitly asks for a forced refresh, **When** a job without a token file is requested, **Then** the tool downloads it again anyway.

---

### User Story 4 - Connect to servers with untrusted or self-signed certificates (Priority: P2)

Many automation servers sit on internal networks with self-signed, expired or internally issued certificates, sometimes reached over unstable links. The engineer can connect to these servers by supplying their own trusted certificate authority. For a specific server, they can also choose to skip certificate verification. Downloads survive temporary network interruptions.

**Why this priority**: The user stated that the connection is not always secure and certificates are not always valid. Without this, the tool cannot be used in many of the target environments.

**Independent Test**: Configure a server with a self-signed certificate. Check that the connection is refused by default, succeeds with the matching certificate authority supplied, and succeeds with a visible warning when verification is disabled for that server.

**Acceptance Scenarios**:

1. **Given** a server with a self-signed certificate and no trust settings, **When** the engineer connects, **Then** the tool refuses and explains how to supply a certificate authority or disable verification for that server.
2. **Given** a server configured to skip certificate verification, **When** the engineer connects, **Then** the download proceeds and a warning names the server whose certificate was not verified.
3. **Given** a network interruption during a download, **When** the connection recovers within the retry limit, **Then** the download completes without the engineer doing anything.
4. **Given** a network interruption that outlasts the retry limit, **When** the tool gives up on a job, **Then** the job folder keeps its token file, so the next request retries it instead of reusing incomplete data.

---

### User Story 5 - Machine-readable output for reports and analysis agents (Priority: P3)

Engineers and automated analysis agents read the downloaded folders to write reports and to spot recurring problems. Each run folder holds a short, consistent, machine-readable summary: status, timing, template, hosts affected and failed tasks. This means a reader does not have to parse the full log to know what happened.

**Why this priority**: The user wants the targets to serve later agents that derive reports and debug recurring issues. A consistent summary makes that dependable. Stories 1–3 already deliver the raw data, so this story ranks lower.

**Independent Test**: Download a failed job and check that its summary file lists the failed hosts and failed tasks, and that these match what the server's interface shows.

**Acceptance Scenarios**:

1. **Given** a failed job, **When** it is downloaded, **Then** its summary names the final status, the start and end times, the template, and each host with its failed task names.
2. **Given** any downloaded folder tree, **When** an agent reads the summaries, **Then** every summary uses the same set of fields, whichever server type (AWX, AAP or Ascender) produced it.

---

### Edge Cases

- **Job without organisation or project** (for example ad hoc commands, inventory syncs, project updates, system jobs): the job is stored under a fixed, clearly named placeholder folder for the missing level, such as `_no_organisation` or `_no_project`, so the structure stays intact.
- **Names containing characters unsafe for folders** (slashes, colons, leading dots, very long names): these are converted to safe folder names. The original names are kept in the summary.
- **Organisation or project renamed between downloads**: the folder name is fixed at first download, so an existing run is not moved or duplicated. The summary records the current name.
- **Same job number on two servers**: there is no clash, because the server is the top folder level.
- **Nested workflows** (a workflow that starts another workflow): every job of the nested workflow is placed under the top-level workflow's folder. The nested workflow's own artifacts sit in its own sub-folder.
- **A job that belongs to a workflow is matched by a timeframe query on its own**: it is stored only under its workflow, never also as a standalone job.
- **Workflow node that never ran** (skipped by workflow logic): it gets no job folder. It is listed in the workflow summary with its "not run" state.
- **Very large logs** (hundreds of MB): the log is downloaded completely, without truncation, and without holding the whole log in memory.
- **Job deleted on the server after a partial local download**: the token file stays, and the tool reports that the job no longer exists remotely. Local files are not deleted.
- **Download interrupted by the user or a crash**: the folder of any job not completed in full keeps (or gains) a token file, so it is never mistaken for a complete download.
- **Two copies of the tool writing to the same output folder at the same time**: they must not corrupt each other's files. A job that is already being written by another copy is skipped and reported.
- **Server returns unexpected or partial data** (for example a version difference between AWX, AAP and Ascender): the tool saves what it could get, records the missing targets in the summary, and keeps the token file.
- **Credentials rejected or insufficient permissions**: the tool names the server and the access problem, then continues with other servers.

## Requirements *(mandatory)*

### Functional Requirements

**Server configuration and connectivity**

- **FR-001**: The tool MUST support several named servers, each with its own address, credentials and connection settings.
- **FR-002**: The tool MUST work with AWX, Red Hat Ansible Automation Platform (AAP) and Ascender servers. Supported versions are listed in Assumptions.
- **FR-003**: The tool MUST verify server certificates by default.
- **FR-004**: Users MUST be able to supply an extra trusted certificate authority for each server.
- **FR-005**: Users MUST be able to disable certificate verification for a named server. The tool MUST show a warning naming that server on every run in which verification is disabled.
- **FR-006**: The tool MUST retry failed or interrupted requests a limited, configurable number of times, waiting longer between each attempt, before treating a request as failed.
- **FR-007**: The tool MUST NOT write credentials or access tokens to the output folders, to its logs or to error messages.
- **FR-008**: The tool MUST let credentials come from a source other than the command line, such as a protected configuration file or the environment, so that secrets are not exposed in process listings or shell history.

**Selection**

- **FR-009**: Users MUST be able to request runs by:
  - a single job number on a server;
  - a single workflow number on a server;
  - a timeframe (start and end) on one, several or all configured servers.
- **FR-009a**: Timeframe requests MUST accept optional filters on organisation, project, template name and final status.
- **FR-009c**: When a timeframe request gives no start, the start MUST default to 7 days before the end. When it gives no end, the end MUST default to now.
- **FR-009b**: The time used to match a run to a timeframe MUST be the run's start time. Users MUST be able to choose the finish time instead.

**Output structure and targets**

- **FR-010**: For each job, the tool MUST store these target artifacts in the job folder:
  - (a) the complete plain-text output log;
  - (b) the full job details, including template, inventory, limit, launch type, launched-by user, timing and final status;
  - (c) the extra variables used, with values the server reports as secret left masked;
  - (d) the per-host result summary (ok, changed, failed, unreachable, skipped);
  - (e) the detailed event records (task and host level results);
  - (f) a machine-readable summary file with a fixed set of fields (FR-016).
- **FR-011**: For each workflow, the tool MUST store at the workflow level:
  - the workflow details and final status;
  - the workflow graph (nodes, which job each node started, and the success, failure and always links between nodes);
  - a machine-readable workflow summary that lists each child job with its status.
- **FR-012**: Output MUST follow the layout `<server>/<organisation>/<project>/<top-level number>/<job number>/<targets>`.
  - The top-level number is the workflow number for jobs run by a workflow.
  - For a standalone job, the top-level number is the job's own number.
- **FR-012a**: Workflow runs MUST be placed under the fixed project-level folder `_workflows`, for example `<server>/<org>/_workflows/5000/5001/`. Each child job's summary records that job's real project.
- **FR-013**: Folder names MUST be made safe for the file system and stable across runs, following the edge cases above.
- **FR-014**: Users MUST be able to choose the root output folder. If they do not, the current working folder is used.

**Running-run token and reuse**

- **FR-015**: The tool MUST place a token file in a job folder or workflow folder whenever:
  - the run had not reached a final state (successful, failed, error or canceled) at download time; or
  - not all of its targets were saved successfully.
- **FR-015a**: When a run with a token file is requested again, the tool MUST download it again. If the run is now final and every target was saved, the tool MUST remove the token file.
- **FR-015b**: When a run folder exists without a token file, the tool MUST reuse the existing files and transfer no job artifacts for that run, unless the user asks for a forced refresh.
- **FR-015c**: A partly written folder MUST never be left without a token file. This includes folders whose writing was interrupted.
- **FR-015d**: The token file MUST record when it was written and the run status seen at that time, so that people and agents can see why it is there.

**Summaries and reporting**

- **FR-016**: Every job summary and workflow summary MUST use the same field set, whatever the server type. The fields are:
  - server name, server type, organisation, project, template, run identifiers;
  - status, start time, end time, duration;
  - failed and unreachable hosts;
  - names of failed tasks;
  - which targets are present and which are missing.
- **FR-017**: At the end of every request, the tool MUST report a summary: runs downloaded, reused, refreshed, still running (token present) and failed, each listed per server, plus the reasons for any failures.
- **FR-018**: The tool MUST exit with a status that shows whether every requested run was handled successfully, so that scheduled and scripted use can detect problems.
- **FR-020**: Users MUST be able to list the downloaded workflows and standalone jobs from the local folder tree, without contacting any server. The list shows server, organisation, project, number, status, start time, child job count, and whether a token file is present. It can be filtered and printed in a machine-readable form.
- **FR-019**: When one run or one server fails, the tool MUST NOT stop. It MUST continue with the remaining runs and servers.

### Key Entities

- **Server**: a configured AWX, AAP or Ascender instance. It has a short name (used as the top folder), an address, credentials, certificate trust settings and retry settings.
- **Organisation**: the owning organisation of a run on a server. It forms the second folder level.
- **Project**: the source project a job's playbook comes from. It forms the third folder level.
- **Workflow run**: one run of a workflow template. It has a number, a status, timing and a graph of nodes. Each node may start a job or a nested workflow.
- **Job run**: one run of a job template or other job type. It has a number, a status, timing, a host summary, events and an output log. It belongs to at most one workflow run.
- **Target artifact**: a single saved piece of information about a run, such as the log, details, extra variables, host summary, events or summary.
- **Run token file**: a marker in a run folder. Its presence means "this run is incomplete or still in progress locally; download it again". Its absence means "the local copy is final; reuse it".
- **Request**: one call of the tool. It has its selection (single run or timeframe), its servers and filters, and its resulting report.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: An engineer can go from a known job or workflow number to a complete local copy with a single request, in under 1 minute for a run whose log is under 10 MB on a normal connection.
- **SC-002**: A timeframe request covering 500 runs across 3 servers completes without manual steps. 100% of the reachable runs end up in the expected folder layout.
- **SC-003**: Repeating a request when no run is in progress transfers no job artifacts. It finishes in under 10% of the time the first request took.
- **SC-004**: After a run in progress has finished, 100% of the token files for that run are removed on the next matching request. No folder without a token file ever holds partial data.
- **SC-005**: Downloads from servers with self-signed or expired certificates succeed when the user has configured trust or skip-verification for that server. They are refused when the user has not.
- **SC-006**: Across a session with simulated short network drops (each under 30 seconds), at least 99% of runs download completely without the user doing anything.
- **SC-007**: An analysis agent can tell the status, failed hosts and failed tasks of any downloaded run by reading only its summary file. This must be correct for 100% of runs in a sample checked against the server interface.
- **SC-008**: No credential or token value appears in any output file or tool message. This is checked by searching all output after test runs.

## Assumptions

- Target users are operations and automation engineers. They have read access to the jobs they request and are comfortable running a command-line tool.
- The tool only reads data. It never launches, cancels, changes or deletes anything on the servers.
- AWX, AAP and Ascender expose compatible job and workflow information. The tool supports currently maintained releases: AWX 21 and later, AAP 2.4 and later (including the 2.5+ platform gateway), and current Ascender releases. Differences between them are handled within the tool and not shown to the user.
- Credentials can be personal access tokens or username/password. Token use is recommended.
- Secret values the server already masks (such as credential fields and survey passwords) stay masked. The tool does not try to reveal them.
- Times are handled and stored in UTC. Users may give timeframes in local time, and these are converted.
- The token file has a fixed, documented name and a format that is easy to read.
- Existing local files are never deleted, except when a run's own artifacts are refreshed and when token files are removed.
- Old downloads are not cleaned up automatically. Retention is the user's responsibility.
- The tool does not analyse the data or write reports itself. That is left to engineers and later agents working on the downloaded targets.
