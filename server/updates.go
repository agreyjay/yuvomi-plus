package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"time"
)

type moduleVersion struct {
	Installed *string `json:"installed"`
	Latest    string  `json:"latest"`
}

var releaseVersion = regexp.MustCompile(`^[0-9]{1,9}\.[0-9]{1,9}\.[0-9]{1,9}$`)

// Only read public manifests from the fixed module folders. Never forward
// request headers, session cookies or the household's installed versions.
func (a *app) latestVersion(ctx context.Context, id string) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://raw.githubusercontent.com/agreyjay/yuvomi-plus/main/modules/"+id+"/module.json", nil)
	if err != nil {
		return ""
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	const limit = 64 << 10
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	var manifest struct{ ID, Version string }
	if err != nil || len(raw) > limit || json.Unmarshal(raw, &manifest) != nil || manifest.ID != id || !releaseVersion.MatchString(manifest.Version) {
		return ""
	}
	return manifest.Version
}

func (a *app) updates(w http.ResponseWriter, r *http.Request) error {
	if r.Method != http.MethodGet {
		return status(405)
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
		return status(403)
	}
	who, err := a.authenticate(r, adminModule, false)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	ids := []string{adminModule}
	for _, f := range features {
		ids = append(ids, f.id)
	}
	versions := map[string]moduleVersion{}
	for _, id := range ids {
		row := moduleVersion{Latest: a.latestVersion(ctx, id)}
		if v, ok := who.installed[id]; ok {
			row.Installed = &v
		}
		versions[id] = row
	}
	return json.NewEncoder(w).Encode(versions)
}
