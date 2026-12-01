package runner

import (
	"context"
	"errors"
	"fmt"

	runnerErrors "github.com/cloudbase/garm-provider-common/errors"
	"github.com/cloudbase/garm/params"
)

func (r *Runner) ResolveForgeCredentialByName(ctx context.Context, credentialsName string) (params.ForgeCredentials, error) {
	githubCred, err := r.store.GetGithubCredentialsByName(ctx, credentialsName, false)
	if err != nil && !errors.Is(err, runnerErrors.ErrNotFound) {
		return params.ForgeCredentials{}, fmt.Errorf("error fetching github credentials: %w", err)
	}
	giteaCred, err := r.store.GetGiteaCredentialsByName(ctx, credentialsName, false)
	if err != nil && !errors.Is(err, runnerErrors.ErrNotFound) {
		return params.ForgeCredentials{}, fmt.Errorf("error fetching gitea credentials: %w", err)
	}
	forgejoCred, err := r.store.GetForgejoCredentialsByName(ctx, credentialsName, false)
	if err != nil && !errors.Is(err, runnerErrors.ErrNotFound) {
		return params.ForgeCredentials{}, fmt.Errorf("error fetching forgejo credentials: %w", err)
	}
	found := 0
	var ret params.ForgeCredentials
	for _, cred := range []params.ForgeCredentials{githubCred, giteaCred, forgejoCred} {
		if cred.ID != 0 {
			found++
			ret = cred
		}
	}
	if found > 1 {
		return params.ForgeCredentials{}, runnerErrors.NewBadRequestError("credentials %s are defined for multiple forges, please specify the forge type", credentialsName)
	}
	if found == 1 {
		return ret, nil
	}
	return params.ForgeCredentials{}, runnerErrors.NewBadRequestError("credentials %s not found", credentialsName)
}
