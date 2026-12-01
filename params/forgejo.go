// Copyright 2025 Cloudbase Solutions SRL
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
	"time"
)

// Forgejo webhook actions (the "action" field of the workflow job payload).
// Forgejo does not emit GitHub style "workflow_job" events with the
// queued/in_progress/completed actions. Instead it emits one event per
// transition (workflow_job_waiting, workflow_job_running,
// workflow_job_success, etc.), all carrying a WorkflowJobPayload with one of
// the following actions.
const (
	// ForgejoActionNewJobAttempt is emitted when a job is created or a new
	// attempt is started. This is the scale-up trigger (the equivalent of
	// GitHub's "queued" action).
	ForgejoActionNewJobAttempt = "new_job_attempt"
	// ForgejoActionJobStatusChanged is emitted when an unfinished job changes
	// status (for example waiting -> running).
	ForgejoActionJobStatusChanged = "job_status_changed"
	// ForgejoActionJobCompleted is emitted when a job reaches a final status.
	// This is the scale-down trigger (the equivalent of GitHub's "completed"
	// action).
	ForgejoActionJobCompleted = "job_completed"
)

// Forgejo job statuses (the "status" field of the job and run objects).
const (
	ForgejoJobStatusWaiting   = "waiting"
	ForgejoJobStatusRunning   = "running"
	ForgejoJobStatusSuccess   = "success"
	ForgejoJobStatusFailure   = "failure"
	ForgejoJobStatusCancelled = "cancelled"
	ForgejoJobStatusSkipped   = "skipped"
	ForgejoJobStatusBlocked   = "blocked"
)

// Forgejo webhook events (the event names used when subscribing to hooks and
// in the X-Forgejo-Event header). Forgejo has no GitHub style "workflow_job"
// event; each job transition is delivered as its own event.
const (
	ForgejoWorkflowJobWaitingEvent   Event = "workflow_job_waiting"
	ForgejoWorkflowJobRunningEvent   Event = "workflow_job_running"
	ForgejoWorkflowJobSuccessEvent   Event = "workflow_job_success"
	ForgejoWorkflowJobFailureEvent   Event = "workflow_job_failure"
	ForgejoWorkflowJobCancelledEvent Event = "workflow_job_cancelled"
	ForgejoWorkflowJobSkippedEvent   Event = "workflow_job_skipped"
	ForgejoWorkflowJobBlockedEvent   Event = "workflow_job_blocked"
)

// ForgejoWorkflowJobEvents lists the events GARM subscribes to on Forgejo.
// "workflow_job_blocked" is deliberately left out: a blocked job is waiting
// for approval and must not spin up runners.
var ForgejoWorkflowJobEvents = []string{
	string(ForgejoWorkflowJobWaitingEvent),
	string(ForgejoWorkflowJobRunningEvent),
	string(ForgejoWorkflowJobSuccessEvent),
	string(ForgejoWorkflowJobFailureEvent),
	string(ForgejoWorkflowJobCancelledEvent),
	string(ForgejoWorkflowJobSkippedEvent),
}

// ForgejoUser is the subset of the Forgejo user payload we care about.
type ForgejoUser struct {
	ID       int64  `json:"id"`
	Login    string `json:"login"`
	FullName string `json:"full_name"`
}

// ForgejoRepository is the subset of the Forgejo repository payload we care
// about. Note that the owner of a repository may be either a user or an
// organization (Forgejo does not send a separate organization object in
// workflow job payloads).
type ForgejoRepository struct {
	ID          int64       `json:"id"`
	Name        string      `json:"name"`
	FullName    string      `json:"full_name"`
	HTMLURL     string      `json:"html_url"`
	Description string      `json:"description"`
	Private     bool        `json:"private"`
	Fork        bool        `json:"fork"`
	Owner       ForgejoUser `json:"owner"`
	Created     *time.Time  `json:"created"`
	Updated     *time.Time  `json:"updated"`
}

// ForgejoJobStep holds a single step of a job. Steps are only sent by the
// single-job endpoints; the webhook payload omits them.
type ForgejoJobStep struct {
	ID         int64      `json:"id"`
	RunID      int64      `json:"run_id"`
	RunJobID   int64      `json:"run_job_id"`
	Name       string     `json:"name"`
	Status     string     `json:"status"`
	Conclusion string     `json:"conclusion"`
	Started    *time.Time `json:"started"`
	Stopped    *time.Time `json:"stopped"`
}

// ForgejoWorkflowJobJob is the "job" object of a Forgejo workflow job payload
// (models.ActionRunJob in the Forgejo sources).
type ForgejoWorkflowJobJob struct {
	ID      int64 `json:"id"`
	RunID   int64 `json:"run_id"`
	Attempt int64 `json:"attempt"`
	// Handle uniquely identifies this job attempt and can be passed to
	// "forgejo-runner one-job --handle" (Forgejo >= 15) to bind a runner to
	// this exact attempt.
	Handle  string `json:"handle"`
	RepoID  int64  `json:"repo_id"`
	OwnerID int64  `json:"owner_id"`
	Name    string `json:"name"`
	HTMLURL string `json:"html_url"`
	// Needs is a raw JSON value on purpose: it is job metadata we do not act
	// on and its shape has changed between Forgejo versions.
	Needs  json.RawMessage  `json:"needs"`
	RunsOn []string         `json:"runs_on"`
	TaskID int64            `json:"task_id"`
	Status string           `json:"status"`
	Steps  []ForgejoJobStep `json:"steps,omitempty"`
}

// ForgejoWorkflowJobRun is the "run" object of a Forgejo workflow job payload
// (models.ActionRun in the Forgejo sources).
type ForgejoWorkflowJobRun struct {
	ID                int64             `json:"id"`
	Title             string            `json:"title"`
	Repository        ForgejoRepository `json:"repository"`
	WorkflowID        string            `json:"workflow_id"`
	IndexInRepo       int64             `json:"index_in_repo"`
	TriggerUser       ForgejoUser       `json:"trigger_user"`
	ScheduleID        int64             `json:"ScheduleID"`
	Prettyref         string            `json:"prettyref"`
	IsRefDeleted      bool              `json:"is_ref_deleted"`
	CommitSHA         string            `json:"commit_sha"`
	IsForkPullRequest bool              `json:"is_fork_pull_request"`
	NeedApproval      bool              `json:"need_approval"`
	ApprovedBy        int64             `json:"approved_by"`
	Event             string            `json:"event"`
	// EventPayload is a JSON encoded *string* It can be
	// huge, so we keep it around without parsing it.
	EventPayload string     `json:"event_payload"`
	TriggerEvent string     `json:"trigger_event"`
	Status       string     `json:"status"`
	Started      *time.Time `json:"started"`
	Stopped      *time.Time `json:"stopped"`
	Created      *time.Time `json:"created"`
	Updated      *time.Time `json:"updated"`
	HTMLURL      string     `json:"html_url"`
}

// ForgejoWorkflowJob is the payload Forgejo sends for workflow job events
// (workflow_job_waiting, workflow_job_running, workflow_job_success,
// workflow_job_failure, workflow_job_cancelled, workflow_job_skipped and
// workflow_job_blocked). It is deliberately not compatible with the GitHub
// WorkflowJob payload.
type ForgejoWorkflowJob struct {
	Action string                `json:"action"`
	Job    ForgejoWorkflowJobJob `json:"job"`
	Run    ForgejoWorkflowJobRun `json:"run"`
}

// Normalize converts a Forgejo workflow job payload into the normalized
// WorkflowJob shape used by the runner and pool layers. The mapping is:
//
//	normalized field        | forgejo source
//	------------------------+------------------------------------------
//	Action "queued"         | action == "new_job_attempt"
//	Action "in_progress"    | action == "job_status_changed"
//	Action "completed"      | action == "job_completed"
//	WorkflowJob.ID          | job.id
//	WorkflowJob.RunID       | job.run_id
//	WorkflowJob.RunAttempt  | job.attempt
//	WorkflowJob.Name        | job.name
//	WorkflowJob.Labels      | job.runs_on
//	WorkflowJob.Status      | queued(waiting)/in_progress(running)/completed
//	WorkflowJob.Conclusion  | job.status for finished jobs
//	StartedAt/CompletedAt   | run.started / run.stopped (nullable)
//	Repository.Owner.Login  | run.repository.owner.login
//	Repository.Name         | run.repository.name
//	Repository.HTMLURL      | run.repository.html_url
//	Organization.Login      | run.repository.owner.login
//	Handle                  | job.handle
//
// Runner name/ID and runner group fields have no Forgejo equivalent and are
// left at their zero values. The endpoint is resolved by the caller from the
// host of WorkflowJob.HTMLURL (job.html_url).
func (f ForgejoWorkflowJob) Normalize() WorkflowJob {
	var job WorkflowJob

	job.Action = string(f.normalizedAction())
	job.Handle = f.Job.Handle

	job.WorkflowJob.ID = f.Job.ID
	job.WorkflowJob.RunID = f.Job.RunID
	job.WorkflowJob.RunAttempt = f.Job.Attempt
	job.WorkflowJob.Name = f.Job.Name
	job.WorkflowJob.HTMLURL = f.Job.HTMLURL
	job.WorkflowJob.Labels = f.Job.RunsOn
	job.WorkflowJob.Status = string(f.normalizedStatus())
	job.WorkflowJob.Conclusion = f.normalizedConclusion()

	if f.Run.Started != nil {
		job.WorkflowJob.StartedAt = *f.Run.Started
	}
	if f.Run.Stopped != nil {
		job.WorkflowJob.CompletedAt = *f.Run.Stopped
	}

	job.Repository.ID = f.Run.Repository.ID
	job.Repository.Name = f.Run.Repository.Name
	job.Repository.FullName = f.Run.Repository.FullName
	job.Repository.HTMLURL = f.Run.Repository.HTMLURL
	job.Repository.Private = f.Run.Repository.Private
	job.Repository.Fork = f.Run.Repository.Fork
	job.Repository.Owner.Login = f.Run.Repository.Owner.Login
	job.Repository.Owner.ID = f.Run.Repository.Owner.ID

	// Forgejo has no organization object in workflow job payloads. The
	// repository owner (user or organization) is the closest equivalent and
	// is what GetOrgName() reports for forgejo entities.
	job.Organization.Login = f.Run.Repository.Owner.Login
	job.Organization.Name = f.Run.Repository.Owner.Login
	job.Organization.ID = f.Job.OwnerID

	return job
}

// normalizedAction maps the Forgejo action onto the normalized action names
// used by the runner layer. The action vocabulary is shared with the job
// status names ("queued", "in_progress", "completed").
func (f ForgejoWorkflowJob) normalizedAction() JobStatus {
	switch f.Action {
	case ForgejoActionNewJobAttempt:
		return JobStatusQueued
	case ForgejoActionJobStatusChanged:
		if f.Job.Status == ForgejoJobStatusBlocked {
			// A blocked job is parked waiting for approval. It has not
			// started running yet.
			return JobStatusQueued
		}
		return JobStatusInProgress
	case ForgejoActionJobCompleted:
		return JobStatusCompleted
	default:
		// Unknown actions fall back to the job status so we remain forward
		// compatible with newer Forgejo releases.
		switch f.Job.Status {
		case ForgejoJobStatusWaiting, ForgejoJobStatusBlocked:
			return JobStatusQueued
		case ForgejoJobStatusRunning:
			return JobStatusInProgress
		default:
			return JobStatusCompleted
		}
	}
}

// normalizedStatus maps the Forgejo job status onto the normalized status
// names ("queued", "in_progress", "completed"). A blocked job (waiting for
// approval) reports as queued: it has not started running yet.
func (f ForgejoWorkflowJob) normalizedStatus() JobStatus {
	switch f.Job.Status {
	case ForgejoJobStatusWaiting, ForgejoJobStatusBlocked:
		return JobStatusQueued
	case ForgejoJobStatusRunning:
		return JobStatusInProgress
	case ForgejoJobStatusSuccess, ForgejoJobStatusFailure,
		ForgejoJobStatusCancelled, ForgejoJobStatusSkipped:
		return JobStatusCompleted
	default:
		switch f.Action {
		case ForgejoActionNewJobAttempt:
			return JobStatusQueued
		case ForgejoActionJobStatusChanged:
			return JobStatusInProgress
		default:
			return JobStatusCompleted
		}
	}
}

// normalizedConclusion maps the final Forgejo job status onto the normalized
// conclusion names. Unfinished jobs and statuses with no equivalent (like
// "blocked") report an empty conclusion.
func (f ForgejoWorkflowJob) normalizedConclusion() string {
	switch f.Job.Status {
	case ForgejoJobStatusSuccess:
		return "success"
	case ForgejoJobStatusFailure:
		return "failure"
	case ForgejoJobStatusCancelled:
		return "cancelled"
	case ForgejoJobStatusSkipped:
		return "skipped"
	default:
		return ""
	}
}
