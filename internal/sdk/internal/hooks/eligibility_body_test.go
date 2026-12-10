package hooks

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/teamlumos/terraform-provider-lumos/internal/sdk/internal/config"
)

// Runs through New() so the test also fails if the hook isn't registered.
// clearUnsetFields runs too; the comparison drops the fields it clears.
//
// It uses a fake API because the real one can't switch request eligibility
// on and off between cases: the flag belongs to the organization. The fake
// answers the reads that tell whether it is on, and an app's settings carry
// eligibility_condition only then.
func TestEligibilityBody(t *testing.T) {
	const condition = `{"and":[{"in":[{"var":"identity.department"},["Eng"]]}]}`
	tests := []struct {
		name        string
		operationID string
		enabled     bool
		body        string
		want        string
		wantLookups int
		wantErr     string
	}{
		{
			name: "eligibility off clears the webhook and sends no eligibility field", operationID: "v1PatchAppStoreSettings",
			body: `{}`, want: `{"request_validation_webhook_uuid":null}`, wantLookups: 1,
		},
		{
			name: "eligibility off keeps a configured webhook", operationID: "v1PatchAppStoreSettings",
			body: `{"request_validation_webhook_uuid":"w1"}`, want: `{"request_validation_webhook_uuid":"w1"}`, wantLookups: 1,
		},
		{
			name: "eligibility on clears the condition and message, not the webhook", operationID: "v1PatchAppStoreSettings", enabled: true,
			body: `{}`, want: `{"eligibility_condition":{"condition":null},"eligibility_client_message":{"client_message":null}}`, wantLookups: 1,
		},
		{
			name: "eligibility on sends a configured webhook alone and clears the message", operationID: "v1PatchAppStoreSettings", enabled: true,
			body: `{"request_validation_webhook_uuid":"w1"}`, want: `{"request_validation_webhook_uuid":"w1","eligibility_client_message":{"client_message":null}}`, wantLookups: 1,
		},
		{
			// The plan holds the condition derived from the webhook, or the
			// webhook derived from the condition; both write the same thing.
			name: "a condition wins over the webhook, wrapped, without a lookup", operationID: "v1PatchAppStoreSettings",
			body: `{"eligibility_condition":` + condition + `,"request_validation_webhook_uuid":"w1"}`,
			want: `{"eligibility_condition":{"condition":` + condition + `},"eligibility_client_message":{"client_message":null}}`,
		},
		{
			name: "a client message alone is wrapped and clears the condition", operationID: "v1PatchAppStoreSettings",
			body: `{"eligibility_client_message":"Ask IT."}`,
			want: `{"eligibility_client_message":{"client_message":"Ask IT."},"eligibility_condition":{"condition":null}}`,
		},
		{
			name: "entitlement with eligibility off clears the webhook through its app", operationID: "updateEntitlementAppStoreSettings",
			body: `{}`, want: `{"request_validation_webhook_uuid":null}`, wantLookups: 2,
		},
		{
			name: "entitlement with eligibility on inherits both", operationID: "updateEntitlementAppStoreSettings", enabled: true,
			body: `{}`, want: `{"eligibility_condition_override":null,"eligibility_client_message_override":null}`, wantLookups: 2,
		},
		{
			name: "entitlement overrides are sent as they are", operationID: "updateEntitlementAppStoreSettings",
			body: `{"eligibility_condition_override":{},"request_validation_webhook_uuid":"w1"}`,
			want: `{"eligibility_condition_override":{},"eligibility_client_message_override":null}`,
		},
		{
			name: "a failed lookup fails the update", operationID: "v1PatchAppStoreSettings",
			body: `{}`, wantErr: "v1PatchAppStoreSettings: reading whether request eligibility is enabled for your organization: reading /v1/apps/missing/appstore-settings: status 500",
		},
		{name: "other operations are left alone", operationID: "updateEntitlement", body: `{"label":"Admin"}`, want: `{"label":"Admin","description_override":null,"custom_approval_message_override":null}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lookups := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				lookups++
				if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer test-token" {
					t.Errorf("lookup %s with Authorization %q, want a GET with the update's", r.Method, r.Header.Get("Authorization"))
				}
				switch r.URL.Path {
				case "/v1/entitlements/ent1":
					w.Write([]byte(`{"app_id":"app1"}`))
				case "/v1/apps/app1/appstore-settings":
					if tt.enabled {
						w.Write([]byte(`{"in_app_store":true,"eligibility_condition":{"condition":null}}`))
					} else {
						w.Write([]byte(`{"in_app_store":true}`))
					}
				default:
					w.WriteHeader(http.StatusInternalServerError)
				}
			}))
			defer server.Close()
			url := server.URL + "/v1/apps/app1/appstore-settings"
			if strings.HasPrefix(tt.operationID, "updateEntitlement") {
				url = server.URL + "/v1/entitlements/ent1/appstore-settings"
			}
			if tt.wantErr != "" {
				url = server.URL + "/v1/apps/missing/appstore-settings"
			}
			hooks := New()
			hookCtx := BeforeRequestContext{HookContext: HookContext{
				Context:          context.Background(),
				OperationID:      tt.operationID,
				SDKConfiguration: config.SDKConfiguration{Client: server.Client()},
			}}

			// The second update checks the lookup is made once per client.
			for range 2 {
				req, err := http.NewRequest(http.MethodPatch, url, strings.NewReader(tt.body))
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set("Authorization", "Bearer test-token")

				got, err := hooks.BeforeRequest(hookCtx, req)
				if tt.wantErr != "" {
					if err == nil || err.Error() != tt.wantErr {
						t.Fatalf("error = %v, want %q", err, tt.wantErr)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				body, err := io.ReadAll(got.Body)
				if err != nil {
					t.Fatal(err)
				}
				var gotFields, wantFields map[string]any
				if err := json.Unmarshal(body, &gotFields); err != nil {
					t.Fatalf("body %s: %v", body, err)
				}
				if tt.operationID != "updateEntitlement" {
					for _, cleared := range clearUnsetFieldsByOperation[tt.operationID] {
						delete(gotFields, cleared)
					}
				}
				if err := json.Unmarshal([]byte(tt.want), &wantFields); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(gotFields, wantFields) {
					t.Errorf("body = %s, want %s", body, tt.want)
				}
				if got.ContentLength != int64(len(body)) {
					t.Errorf("ContentLength = %d, want %d", got.ContentLength, len(body))
				}
				replay, err := got.GetBody()
				if err != nil {
					t.Fatal(err)
				}
				if replayed, _ := io.ReadAll(replay); string(replayed) != string(body) {
					t.Errorf("GetBody = %s, want %s", replayed, body)
				}
			}
			if lookups != tt.wantLookups {
				t.Errorf("lookups = %d, want %d", lookups, tt.wantLookups)
			}
		})
	}
}
