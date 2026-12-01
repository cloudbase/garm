// Copyright 2025 Cloudbase Solutions SRL
//
//	Licensed under the Apache License, Version 2.0 (the "License"); you may
//	not use this file except in compliance with the License. You may obtain
//	a copy of the License at
//
//	     http://www.apache.org/licenses/LICENSE-2.0
//
//	Unless required by applicable law or agreed to in writing, software
//	distributed under the License is distributed on an "AS IS" BASIS, WITHOUT
//	WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the
//	License for the specific language governing permissions and limitations
//	under the License.
package controllers

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/gorilla/mux"

	gErrors "github.com/cloudbase/garm-provider-common/errors"
	"github.com/cloudbase/garm/params"
)

// swagger:route POST /forgejo/endpoints endpoints CreateForgejoEndpoint
//
// Create a Forgejo Endpoint.
//
//	Parameters:
//	  + name: Body
//	    description: Parameters used when creating a Forgejo endpoint.
//	    type: CreateForgejoEndpointParams
//	    in: body
//	    required: true
//
//	Responses:
//	  200: ForgeEndpoint
//	  default: APIErrorResponse
func (a *APIController) CreateForgejoEndpoint(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var params params.CreateForgejoEndpointParams
	if err := json.NewDecoder(r.Body).Decode(&params); err != nil {
		slog.With(slog.Any("error", err)).ErrorContext(ctx, "failed to decode request")
		handleError(ctx, w, gErrors.ErrBadRequest)
		return
	}

	endpoint, err := a.r.CreateForgejoEndpoint(ctx, params)
	if err != nil {
		slog.With(slog.Any("error", err)).ErrorContext(ctx, "failed to create Forgejo endpoint")
		handleError(ctx, w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(endpoint); err != nil {
		slog.With(slog.Any("error", err)).ErrorContext(ctx, "failed to encode response")
	}
}

// swagger:route GET /forgejo/endpoints endpoints ListForgejoEndpoints
//
// List all Forgejo Endpoints.
//
//	Responses:
//	  200: ForgeEndpoints
//	  default: APIErrorResponse
func (a *APIController) ListForgejoEndpoints(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	endpoints, err := a.r.ListForgejoEndpoints(ctx)
	if err != nil {
		slog.With(slog.Any("error", err)).ErrorContext(ctx, "failed to list Forgejo endpoints")
		handleError(ctx, w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(endpoints); err != nil {
		slog.With(slog.Any("error", err)).ErrorContext(ctx, "failed to encode response")
	}
}

// swagger:route GET /forgejo/endpoints/{name} endpoints GetForgejoEndpoint
//
// Get a Forgejo Endpoint.
//
//	Parameters:
//	  + name: name
//	    description: The name of the Forgejo endpoint.
//	    type: string
//	    in: path
//	    required: true
//
//	Responses:
//	  200: ForgeEndpoint
//	  default: APIErrorResponse
func (a *APIController) GetForgejoEndpoint(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	vars := mux.Vars(r)
	name, ok := vars["name"]
	if !ok {
		slog.ErrorContext(ctx, "missing name in request")
		handleError(ctx, w, gErrors.ErrBadRequest)
		return
	}
	endpoint, err := a.r.GetForgejoEndpoint(ctx, name)
	if err != nil {
		slog.With(slog.Any("error", err)).ErrorContext(ctx, "failed to get Forgejo endpoint")
		handleError(ctx, w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(endpoint); err != nil {
		slog.With(slog.Any("error", err)).ErrorContext(ctx, "failed to encode response")
	}
}

// swagger:route DELETE /forgejo/endpoints/{name} endpoints DeleteForgejoEndpoint
//
// Delete a Forgejo Endpoint.
//
//	Parameters:
//	  + name: name
//	    description: The name of the Forgejo endpoint.
//	    type: string
//	    in: path
//	    required: true
//
//	Responses:
//	  default: APIErrorResponse
func (a *APIController) DeleteForgejoEndpoint(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	vars := mux.Vars(r)
	name, ok := vars["name"]
	if !ok {
		slog.ErrorContext(ctx, "missing name in request")
		handleError(ctx, w, gErrors.ErrBadRequest)
		return
	}
	if err := a.r.DeleteForgejoEndpoint(ctx, name); err != nil {
		slog.With(slog.Any("error", err)).ErrorContext(ctx, "failed to delete Forgejo endpoint")
		handleError(ctx, w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// swagger:route PUT /forgejo/endpoints/{name} endpoints UpdateForgejoEndpoint
//
// Update a Forgejo Endpoint.
//
//	Parameters:
//	  + name: name
//	    description: The name of the Forgejo endpoint.
//	    type: string
//	    in: path
//	    required: true
//	  + name: Body
//	    description: Parameters used when updating a Forgejo endpoint.
//	    type: UpdateForgejoEndpointParams
//	    in: body
//	    required: true
//
//	Responses:
//	  200: ForgeEndpoint
//	  default: APIErrorResponse
func (a *APIController) UpdateForgejoEndpoint(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	vars := mux.Vars(r)
	name, ok := vars["name"]
	if !ok {
		slog.ErrorContext(ctx, "missing name in request")
		handleError(ctx, w, gErrors.ErrBadRequest)
		return
	}

	var params params.UpdateForgejoEndpointParams
	if err := json.NewDecoder(r.Body).Decode(&params); err != nil {
		slog.With(slog.Any("error", err)).ErrorContext(ctx, "failed to decode request")
		handleError(ctx, w, gErrors.ErrBadRequest)
		return
	}

	endpoint, err := a.r.UpdateForgejoEndpoint(ctx, name, params)
	if err != nil {
		slog.With(slog.Any("error", err)).ErrorContext(ctx, "failed to update Forgejo endpoint")
		handleError(ctx, w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(endpoint); err != nil {
		slog.With(slog.Any("error", err)).ErrorContext(ctx, "failed to encode response")
	}
}
