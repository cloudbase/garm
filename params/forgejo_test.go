// Copyright 2026 Cloudbase Solutions SRL
//
//    Licensed under the Apache License, Version 2.0 (the "License"); you may
//    not use this file except in compliance with the License. You may obtain
//    a copy of the License at
//
//         http://www.apache.org/licenses/LICENSE-2.0
//
//    Unless required by applicable law or agreed to in writing, software
//    distributed under the License is distributed on an "AS IS" BASIS, WITHOUT
//    WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the
//    License for the specific language governing permissions and limitations
//    under the License.

package params

import (
	"encoding/json"
	"testing"
	"time"
)

// forgejoOwnerLogin is the repository owner login used in the captured
// payload below. The JSON fixture cannot reference the constant.
const forgejoOwnerLogin = "user1"

// forgejoNewJobAttemptPayload is a real workflow job payload captured from a
// live Forgejo 17 instance (new_job_attempt).
const forgejoNewJobAttemptPayload = `{
  "action": "new_job_attempt",
  "job": {
    "id": 217653,
    "run_id": 114197,
    "attempt": 1,
    "handle": "de5892ec-e428-480e-951e-f3cfd14f3bde",
    "repo_id": 4661,
    "owner_id": 30,
    "name": "install-check",
    "html_url": "https://forgejo.example.com/user1/test-ci-garm/actions/runs/1/jobs/0/attempt/1",
    "needs": null,
    "runs_on": ["garm-test-label"],
    "task_id": 0,
    "status": "waiting"
  },
  "run": {
    "id": 114197,
    "title": "Add .forgejo/workflows/ci.yaml",
    "repository": {
      "id": 4661,
      "owner": { "id": 30, "login": "user1", "full_name": "User user" },
      "name": "test-ci-garm",
      "full_name": "user1/test-ci-garm",
      "html_url": "https://forgejo.example.com/user1/test-ci-garm",
      "description": "",
      "private": false,
      "fork": false,
      "created": "2026-11-22T19:40:00+03:00",
      "updated": "2026-11-22T19:47:20+03:00"
    },
    "workflow_id": "ci.yaml",
    "index_in_repo": 1,
    "trigger_user": { "id": 30, "login": "user1", "full_name": "User user" },
    "ScheduleID": 0,
    "prettyref": "main",
    "is_ref_deleted": false,
    "commit_sha": "b14dab15f8032e2441d9858e777db6bf8af49cdb",
    "is_fork_pull_request": false,
    "need_approval": false,
    "approved_by": 0,
    "event": "push",
    "event_payload": "{\"ref\":\"refs/heads/main\",\"before\":\"0000000000000000000000000000000000000000\"}",
    "trigger_event": "push",
    "status": "waiting",
    "started": null,
    "stopped": null,
    "created": "2026-11-22T19:47:20+03:00",
    "updated": "2026-11-22T19:47:20+03:00",
    "html_url": "https://forgejo.example.com/user1/test-ci-garm/actions/runs/1"
  }
}`

func TestForgejoWorkflowJobParse(t *testing.T) {
	var payload ForgejoWorkflowJob
	if err := json.Unmarshal([]byte(forgejoNewJobAttemptPayload), &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if payload.Action != ForgejoActionNewJobAttempt {
		t.Errorf("action: expected %q, got %q", ForgejoActionNewJobAttempt, payload.Action)
	}
	if payload.Job.ID != 217653 {
		t.Errorf("job.id: expected 217653, got %d", payload.Job.ID)
	}
	if payload.Job.Handle != "de5892ec-e428-480e-951e-f3cfd14f3bde" {
		t.Errorf("job.handle: unexpected value %q", payload.Job.Handle)
	}
	if len(payload.Job.RunsOn) != 1 || payload.Job.RunsOn[0] != "garm-test-label" {
		t.Errorf("job.runs_on: unexpected value %v", payload.Job.RunsOn)
	}
	if payload.Run.Repository.Owner.Login != forgejoOwnerLogin {
		t.Errorf("run.repository.owner.login: unexpected value %q", payload.Run.Repository.Owner.Login)
	}
	if payload.Run.Repository.Name != "test-ci-garm" {
		t.Errorf("run.repository.name: unexpected value %q", payload.Run.Repository.Name)
	}
	// The capitalized key only parses with the matching json tag.
	if payload.Run.ScheduleID != 0 {
		t.Errorf("run.ScheduleID: expected 0, got %d", payload.Run.ScheduleID)
	}
	// event_payload is a JSON encoded string and must not blow up the parse.
	if payload.Run.EventPayload == "" {
		t.Error("run.event_payload: expected the raw string to be kept")
	}
	// Nullable timestamps stay nil.
	if payload.Run.Started != nil || payload.Run.Stopped != nil {
		t.Errorf("run.started/stopped: expected nil, got %v/%v", payload.Run.Started, payload.Run.Stopped)
	}
}

func TestForgejoWorkflowJobScheduleIDKey(t *testing.T) {
	// The ScheduleID field has no json tag in Forgejo and serializes with a
	// capital S.
	var payload ForgejoWorkflowJob
	if err := json.Unmarshal([]byte(`{"action":"new_job_attempt","run":{"ScheduleID":42}}`), &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if payload.Run.ScheduleID != 42 {
		t.Errorf("run.ScheduleID: expected 42, got %d", payload.Run.ScheduleID)
	}
}

func TestForgejoWorkflowJobNormalize(t *testing.T) {
	var payload ForgejoWorkflowJob
	if err := json.Unmarshal([]byte(forgejoNewJobAttemptPayload), &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	job := payload.Normalize()

	if job.Action != "queued" {
		t.Errorf("action: expected %q, got %q", "queued", job.Action)
	}
	if job.Handle != "de5892ec-e428-480e-951e-f3cfd14f3bde" {
		t.Errorf("handle: unexpected value %q", job.Handle)
	}
	if job.WorkflowJob.ID != 217653 {
		t.Errorf("workflow job id: expected 217653, got %d", job.WorkflowJob.ID)
	}
	if job.WorkflowJob.RunID != 114197 {
		t.Errorf("run id: expected 114197, got %d", job.WorkflowJob.RunID)
	}
	if job.WorkflowJob.RunAttempt != 1 {
		t.Errorf("run attempt: expected 1, got %d", job.WorkflowJob.RunAttempt)
	}
	if job.WorkflowJob.Name != "install-check" {
		t.Errorf("name: unexpected value %q", job.WorkflowJob.Name)
	}
	if len(job.WorkflowJob.Labels) != 1 || job.WorkflowJob.Labels[0] != "garm-test-label" {
		t.Errorf("labels: unexpected value %v", job.WorkflowJob.Labels)
	}
	if job.WorkflowJob.Status != "queued" {
		t.Errorf("status: expected %q, got %q", "queued", job.WorkflowJob.Status)
	}
	if job.WorkflowJob.Conclusion != "" {
		t.Errorf("conclusion: expected empty, got %q", job.WorkflowJob.Conclusion)
	}
	if !job.WorkflowJob.StartedAt.IsZero() || !job.WorkflowJob.CompletedAt.IsZero() {
		t.Errorf("timestamps: expected zero, got %v/%v", job.WorkflowJob.StartedAt, job.WorkflowJob.CompletedAt)
	}

	// Forgejo has no organization object; the repository owner (which may
	// be an organization) fills in for it.
	if job.Repository.Owner.Login != forgejoOwnerLogin {
		t.Errorf("repository owner: unexpected value %q", job.Repository.Owner.Login)
	}
	if job.Repository.Name != "test-ci-garm" {
		t.Errorf("repository name: unexpected value %q", job.Repository.Name)
	}
	if job.Organization.Login != forgejoOwnerLogin {
		t.Errorf("organization login: unexpected value %q", job.Organization.Login)
	}
	if got := job.GetOrgName(ForgejoEndpointType); got != forgejoOwnerLogin {
		t.Errorf("GetOrgName: unexpected value %q", got)
	}
}

func TestForgejoWorkflowJobNormalizeMapping(t *testing.T) {
	for _, tt := range []struct {
		name       string
		action     string
		status     string
		wantAction string
		wantStatus string
		wantConcl  string
	}{
		{"new attempt waits", ForgejoActionNewJobAttempt, ForgejoJobStatusWaiting, "queued", "queued", ""},
		{"new attempt on blocked job", ForgejoActionNewJobAttempt, ForgejoJobStatusBlocked, "queued", "queued", ""},
		{"status change starts", ForgejoActionJobStatusChanged, ForgejoJobStatusRunning, "in_progress", "in_progress", ""},
		{"status change to blocked", ForgejoActionJobStatusChanged, ForgejoJobStatusBlocked, "queued", "queued", ""},
		{"completed success", ForgejoActionJobCompleted, ForgejoJobStatusSuccess, "completed", "completed", "success"},
		{"completed failure", ForgejoActionJobCompleted, ForgejoJobStatusFailure, "completed", "completed", "failure"},
		{"completed cancelled", ForgejoActionJobCompleted, ForgejoJobStatusCancelled, "completed", "completed", "cancelled"},
		{"completed skipped", ForgejoActionJobCompleted, ForgejoJobStatusSkipped, "completed", "completed", "skipped"},
		// Unknown actions fall back to the job status so newer Forgejo
		// releases keep working.
		{"unknown action, running job", "something_new", ForgejoJobStatusRunning, "in_progress", "in_progress", ""},
		{"unknown action, waiting job", "something_new", ForgejoJobStatusWaiting, "queued", "queued", ""},
		{"unknown action, success job", "something_new", ForgejoJobStatusSuccess, "completed", "completed", "success"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			payload := ForgejoWorkflowJob{
				Action: tt.action,
				Job:    ForgejoWorkflowJobJob{Status: tt.status},
			}
			job := payload.Normalize()
			if job.Action != tt.wantAction {
				t.Errorf("action: expected %q, got %q", tt.wantAction, job.Action)
			}
			if job.WorkflowJob.Status != tt.wantStatus {
				t.Errorf("status: expected %q, got %q", tt.wantStatus, job.WorkflowJob.Status)
			}
			if job.WorkflowJob.Conclusion != tt.wantConcl {
				t.Errorf("conclusion: expected %q, got %q", tt.wantConcl, job.WorkflowJob.Conclusion)
			}
		})
	}
}

func TestForgejoWorkflowJobNormalizeTimestamps(t *testing.T) {
	started := time.Date(2026, 11, 22, 19, 48, 0, 0, time.FixedZone("MSK", 3*3600))
	stopped := time.Date(2026, 11, 22, 19, 50, 0, 0, time.FixedZone("MSK", 3*3600))

	payload := ForgejoWorkflowJob{
		Action: ForgejoActionJobCompleted,
		Job:    ForgejoWorkflowJobJob{Status: ForgejoJobStatusSuccess},
		Run:    ForgejoWorkflowJobRun{Started: &started, Stopped: &stopped},
	}
	job := payload.Normalize()
	if !job.WorkflowJob.StartedAt.Equal(started) {
		t.Errorf("started: expected %v, got %v", started, job.WorkflowJob.StartedAt)
	}
	if !job.WorkflowJob.CompletedAt.Equal(stopped) {
		t.Errorf("completed: expected %v, got %v", stopped, job.WorkflowJob.CompletedAt)
	}
}
