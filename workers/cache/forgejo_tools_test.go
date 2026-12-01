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

package cache

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cloudbase/garm/params"
)

// forgejoRunnerAssetNames is the asset list the forgejo/runner releases
// publish today: linux builds only, each with a compressed variant and
// checksums. Keeping the real names here pins the asset name parsing against
// what Forgejo actually publishes.
var forgejoRunnerAssetNames = []string{
	"checksums.txt",
	"forgejo-runner-13.2.2-linux-amd64",
	"forgejo-runner-13.2.2-linux-amd64.xz",
	"forgejo-runner-13.2.2-linux-amd64.sha256",
	"forgejo-runner-13.2.2-linux-amd64.xz.sha256",
	"forgejo-runner-13.2.2-linux-arm64",
	"forgejo-runner-13.2.2-linux-arm64.xz",
	"forgejo-runner-13.2.2-linux-arm64.sha256",
	"forgejo-runner-13.2.2-linux-arm64.xz.sha256",
}

// forgejoReleaseJSON renders the asset names as one release object the
// Forgejo releases API returns (Gitea release JSON format).
func forgejoReleaseJSON(t *testing.T, tagName string, assetNames []string) string {
	t.Helper()
	assets := make([]ForgejoToolsAssets, 0, len(assetNames))
	for _, name := range assetNames {
		assets = append(assets, ForgejoToolsAssets{
			Name:        name,
			DownloadURL: "https://code.forgejo.org/forgejo/runner/releases/download/" + tagName + "/" + name,
		})
	}
	data, err := json.Marshal(ForgejoEntityTool{TagName: tagName, Name: tagName, Assets: assets})
	if err != nil {
		t.Fatalf("marshaling release list: %v", err)
	}
	return string(data)
}

func serveForgejoReleases(t *testing.T, body string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write([]byte(body)); err != nil {
			t.Errorf("writing response: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func TestGetForgejoToolsRealAssets(t *testing.T) {
	server := serveForgejoReleases(t, "["+forgejoReleaseJSON(t, "v13.2.2", forgejoRunnerAssetNames)+"]")

	tools, err := getForgejoTools(context.Background(), server.URL, false, params.ForgeCredentials{})
	if err != nil {
		t.Fatalf("getForgejoTools: %v", err)
	}

	resolved := map[string]string{}
	for _, tool := range tools {
		key := tool.Platform()
		if existing, ok := resolved[key]; ok {
			t.Errorf("%s resolved twice: %s and %s", key, existing, tool.GetFilename())
		}
		resolved[key] = tool.GetFilename()
	}

	// Forgejo only publishes linux runner assets. The compressed and
	// checksum assets must never win.
	for key, want := range map[string]string{
		"linux/x64":   "forgejo-runner-13.2.2-linux-amd64",
		"linux/arm64": "forgejo-runner-13.2.2-linux-arm64",
	} {
		got, ok := resolved[key]
		if !ok {
			t.Errorf("missing tools for %s", key)
			continue
		}
		if got != want {
			t.Errorf("%s: expected %s, got %s", key, want, got)
		}
	}
	if len(resolved) != 2 {
		t.Errorf("expected exactly 2 platforms, got %v", resolved)
	}
}

// Assets that do not match the forgejo runner naming scheme are skipped
// instead of polluting the tools list.
func TestForgejoUnknownAssetsSkipped(t *testing.T) {
	server := serveForgejoReleases(t, "["+forgejoReleaseJSON(t, "v13.2.2", []string{
		"checksums.txt",
		"some-other-file.zip",
		"forgejo-runner-13.2.2-linux-amd64",
	})+"]")

	tools, err := getForgejoTools(context.Background(), server.URL, false, params.ForgeCredentials{})
	if err != nil {
		t.Fatalf("getForgejoTools: %v", err)
	}
	for _, tool := range tools {
		if strings.Contains(tool.GetFilename(), "some-other-file") {
			t.Errorf("unexpected asset in tools: %s", tool.GetFilename())
		}
	}
}

// Internal tools metadata (the nightly build) exists for Gitea only. Forgejo
// has no equivalent and must fail loudly instead of silently installing a
// Gitea nightly.
func TestForgejoInternalToolsUnsupported(t *testing.T) {
	_, err := getForgejoTools(context.Background(), "", true, params.ForgeCredentials{})
	if err == nil {
		t.Fatal("expected an error for internal tools metadata")
	}
	if !strings.Contains(err.Error(), "internal tools metadata is not supported for forgejo") {
		t.Errorf("unexpected error: %v", err)
	}
}

// Releases below the minimum supported runner version are rejected; the
// first release at or above it is picked.
func TestForgejoReleasesMinimumVersion(t *testing.T) {
	body := "[" +
		forgejoReleaseJSON(t, "v12.6.0", forgejoRunnerAssetNames) + "," +
		forgejoReleaseJSON(t, "v13.2.2", forgejoRunnerAssetNames) +
		"]"
	server := serveForgejoReleases(t, body)

	latest, err := getForgejoReleasesFromURL(context.Background(), server.URL, params.ForgeCredentials{})
	if err != nil {
		t.Fatalf("getForgejoReleasesFromURL: %v", err)
	}
	if latest.TagName != "v13.2.2" {
		t.Errorf("expected v13.2.2, got %s", latest.TagName)
	}

	// Nothing at or above the minimum version is an error, not a silent
	// fallback to an ancient runner.
	onlyOld := "[" + forgejoReleaseJSON(t, "v12.6.0", forgejoRunnerAssetNames) + "]"
	serverOld := serveForgejoReleases(t, onlyOld)
	if _, err := getForgejoReleasesFromURL(context.Background(), serverOld.URL, params.ForgeCredentials{}); err == nil {
		t.Error("expected an error when no release meets the minimum version")
	}
}

// The asset name format is forgejo-runner-{version}-{os}-{arch}[.exe].
func TestForgejoAssetParsing(t *testing.T) {
	asset := ForgejoToolsAssets{Name: "forgejo-runner-13.2.2-linux-amd64"}
	os, err := asset.GetOS()
	if err != nil {
		t.Fatalf("GetOS: %v", err)
	}
	if *os != "linux" {
		t.Errorf("os: expected linux, got %s", *os)
	}
	arch, err := asset.GetArch()
	if err != nil {
		t.Fatalf("GetArch: %v", err)
	}
	if *arch != "x64" {
		t.Errorf("arch: expected x64, got %s", *arch)
	}

	if _, err := (ForgejoToolsAssets{Name: "gitea-runner-5.4.1-linux-amd64"}).GetOS(); err == nil {
		t.Error("expected an error for a foreign asset name prefix")
	}
}
