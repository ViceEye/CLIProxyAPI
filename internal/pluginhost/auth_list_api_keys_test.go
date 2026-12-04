package pluginhost

import (
	"context"
	"strings"
	"testing"

	"github.com/MoeForge/moego/json"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
)

func TestHostAuthListIncludesSanitizedConfigAPIKeysOnlyWhenRequested(t *testing.T) {
	host := New()
	host.SetAuthManager(coreauth.NewManager(nil, nil, nil))
	for _, auth := range []*coreauth.Auth{
		{ID: "file.json", FileName: "file.json", Provider: "codex", Status: coreauth.StatusActive,
			Attributes: map[string]string{"path": "/fixture/file.json"}},
		{ID: "config-api-key", Provider: "openai-compat:fixture", Label: "Fixture", Status: coreauth.StatusActive,
			Attributes: map[string]string{
				"source": "config:fixture[opaque-id]", "api_key": "synthetic-secret",
				"base_url": "https://synthetic-secret@fixture.invalid", "header:Authorization": "synthetic-secret",
			}, Metadata: map[string]any{"api_key": "synthetic-secret"}},
		{ID: "non-config-key", Provider: "codex", Attributes: map[string]string{"api_key": "synthetic-secret"}},
		{ID: "pathless-oauth", Provider: "codex", Metadata: map[string]any{"access_token": "synthetic-secret"}},
	} {
		if _, err := host.currentAuthManager().Register(context.Background(), auth); err != nil {
			t.Fatal(err)
		}
	}
	for _, request := range []string{"", `{}`, `{"include_api_keys":false}`, `{"include_api_keys":true}`} {
		t.Run(request, func(t *testing.T) {
			raw, err := host.callFromPlugin(context.Background(), pluginabi.MethodHostAuthList, []byte(request))
			if err != nil {
				t.Fatal(err)
			}
			response, err := decodeRPCEnvelope[rpcHostAuthListResponse](raw)
			if err != nil {
				t.Fatal(err)
			}
			include := strings.Contains(request, ":true")
			want := 1
			if include {
				want = 2
			}
			if len(response.Files) != want {
				t.Fatalf("got %d credentials, want %d", len(response.Files), want)
			}
			encoded, err := json.Marshal(response)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(encoded), "synthetic-secret") || strings.Contains(string(encoded), "fixture.invalid") {
				t.Fatal("configuration secrets exposed through credential list")
			}
			if include {
				entry := response.Files[0]
				if entry.ID != "config-api-key" || entry.Name != entry.ID || entry.Provider != "openai-compat:fixture" || entry.AccountType != "api_key" || entry.Account != "" || entry.AuthIndex == "" || entry.Source != "config" {
					t.Fatalf("unexpected API Key selector metadata: %+v", entry)
				}
			}
		})
	}
	if _, err := host.callHostAuthList(context.Background(), []byte(`{"include_api_keys":"yes"}`)); err == nil {
		t.Fatal("invalid API Key inclusion option accepted")
	}
	withPath := &coreauth.Auth{
		ID: "config-with-path", Provider: "gemini", Disabled: true, Status: coreauth.StatusDisabled,
		Attributes: map[string]string{"source": "config:gemini[opaque]", "api_key": "synthetic-secret", "path": "/fixture/key.json"},
	}
	entry := configAPIKeyListEntry(withPath)
	if entry == nil || entry.Account != "" || !entry.Disabled || entry.Status != "disabled" {
		t.Fatal("config API key selector did not preserve sanitized disabled state")
	}
}
