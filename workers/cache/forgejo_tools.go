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

package cache

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"golang.org/x/mod/semver"

	commonParams "github.com/cloudbase/garm-provider-common/params"
	commonUtil "github.com/cloudbase/garm-provider-common/util"
	"github.com/cloudbase/garm/params"
	"github.com/cloudbase/garm/util/appdefaults"
)

// forgejoToolsUpdateDeadline in minutes
const forgejoToolsUpdateDeadline = 180

// forgejoRunnerPrefixes are the known prefixes for forgejo runner asset
// names. We strip the prefix first, then split the remainder.
var forgejoRunnerPrefixes = []string{
	"forgejo-runner-",
}

type ForgejoToolsAssets struct {
	ID            uint      `json:"id"`
	Name          string    `json:"name"`
	Size          uint      `json:"size"`
	DownloadCount uint      `json:"download_count"`
	CreatedAt     time.Time `json:"created_at"`
	UUID          string    `json:"uuid"`
	DownloadURL   string    `json:"browser_download_url"`
}

// stripForgejoRunnerPrefix removes the known runner prefix from an asset name
// and returns the remainder (e.g. "13.2.2-linux-amd64"). It returns an error
// if the name doesn't match any known prefix.
func stripForgejoRunnerPrefix(name string) (string, error) {
	for _, prefix := range forgejoRunnerPrefixes {
		if remainder, ok := strings.CutPrefix(name, prefix); ok {
			return remainder, nil
		}
	}
	return "", fmt.Errorf("asset name %q does not match any known runner prefix", name)
}

func (g ForgejoToolsAssets) GetOS() (*string, error) {
	if g.Name == "" {
		return nil, fmt.Errorf("forgejo tools name is empty")
	}

	remainder, err := stripForgejoRunnerPrefix(g.Name)
	if err != nil {
		return nil, fmt.Errorf("could not parse asset name: %w", err)
	}

	// remainder is "{version}-{os}-{arch}[.exe]"
	parts := strings.SplitN(remainder, "-", 3)
	if len(parts) != 3 {
		return nil, fmt.Errorf("could not parse asset name")
	}

	os := parts[1]
	return &os, nil
}

func (g ForgejoToolsAssets) GetArch() (*string, error) {
	if g.Name == "" {
		return nil, fmt.Errorf("forgejo tools name is empty")
	}

	remainder, err := stripForgejoRunnerPrefix(g.Name)
	if err != nil {
		return nil, fmt.Errorf("could not parse asset name: %w", err)
	}

	// remainder is "{version}-{os}-{arch}[.exe]"
	parts := strings.SplitN(remainder, "-", 3)
	if len(parts) != 3 {
		return nil, fmt.Errorf("could not parse asset name")
	}

	archParts := strings.SplitN(parts[2], ".", 2)
	if len(archParts) == 0 {
		return nil, fmt.Errorf("unexpected asset name format")
	}

	arch, err := commonUtil.ResolveToGithubArch(archParts[0])
	if err != nil {
		return nil, fmt.Errorf("could not find arch for %s: %w", archParts[0], err)
	}
	return &arch, nil
}

type ForgejoEntityTool struct {
	// TagName is the semver version of the release.
	TagName    string               `json:"tag_name"`
	Name       string               `json:"name"`
	TarballURL string               `json:"tarball_url"`
	Assets     []ForgejoToolsAssets `json:"assets"`
}

type ForgejoEntityTools []ForgejoEntityTool

func (g ForgejoEntityTools) MinimumVersion() (ForgejoEntityTool, bool) {
	if len(g) == 0 {
		return ForgejoEntityTool{}, false
	}
	for _, tool := range g {
		if semver.Compare(tool.TagName, appdefaults.ForgejoRunnerMinimumVersion) >= 0 {
			return tool, true
		}
	}
	return ForgejoEntityTool{}, false
}

func getForgejoReleasesFromURL(ctx context.Context, metadataURL string, creds params.ForgeCredentials) (ForgejoEntityTool, error) {
	if metadataURL == "" {
		metadataURL = appdefaults.ForgejoRunnerReleasesURL
	}
	// Authenticated only when the URL is served by the forge itself. See
	// getRunnerToolsFromMetadataURL.
	client, err := creds.HTTPClientForURL(ctx, metadataURL)
	if err != nil {
		return ForgejoEntityTool{}, fmt.Errorf("failed to get http client: %w", err)
	}
	data, err := fetchURL(ctx, client, metadataURL)
	if err != nil {
		return ForgejoEntityTool{}, err
	}

	var tools ForgejoEntityTools
	err = json.Unmarshal(data, &tools)
	if err != nil {
		return ForgejoEntityTool{}, fmt.Errorf("failed to unmarshal response from URL %s: %w", metadataURL, err)
	}

	if len(tools) == 0 {
		return ForgejoEntityTool{}, fmt.Errorf("no tools found from URL %s", metadataURL)
	}

	latest, ok := tools.MinimumVersion()
	if !ok {
		return ForgejoEntityTool{}, fmt.Errorf("no forgejo runner release newer than %s found in %s", appdefaults.ForgejoRunnerMinimumVersion, metadataURL)
	}
	return latest, nil
}

func getForgejoTools(ctx context.Context, metadataURL string, useInternal bool, creds params.ForgeCredentials) ([]commonParams.RunnerApplicationDownload, error) {
	if useInternal {
		return nil, fmt.Errorf("internal tools metadata is not supported for forgejo")
	}
	if metadataURL == "" {
		metadataURL = appdefaults.ForgejoRunnerReleasesURL
	}

	latest, err := getForgejoReleasesFromURL(ctx, metadataURL, creds)
	if err != nil {
		slog.ErrorContext(ctx, "failed to get tools from metadata URL", "error", err)
		return nil, fmt.Errorf("failed to get tools: %w", err)
	}

	ret := []commonParams.RunnerApplicationDownload{}

	for _, asset := range latest.Assets {
		arch, err := asset.GetArch()
		if err != nil {
			slog.InfoContext(ctx, "ignoring unrecognized tools arch", "tool", asset.Name)
			continue
		}
		os, err := asset.GetOS()
		if err != nil {
			slog.InfoContext(ctx, "ignoring unrecognized tools os", "tool", asset.Name)
			continue
		}
		if strings.HasSuffix(asset.DownloadURL, ".xz") || strings.HasSuffix(asset.DownloadURL, ".sha256") {
			// Filter out compressed files and sha256 sums.
			continue
		}
		slog.DebugContext(ctx, "found valid tools", "download_url", asset.DownloadURL, "os", os, "arch", arch, "file_name", asset.Name)
		ret = append(ret, commonParams.RunnerApplicationDownload{
			OS:           os,
			Architecture: arch,
			DownloadURL:  &asset.DownloadURL,
			Filename:     &asset.Name,
		})
	}

	return ret, nil
}
