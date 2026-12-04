package hooks

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
)

// eligibilityBody writes the request eligibility fields and the legacy
// webhook of an App Store settings PATCH the way the API accepts them.
//
// While request eligibility (FF_REQUEST_ELIGIBILITY_CONDITIONS) is off for
// the organization, the API rejects any eligibility field, even null, so the
// hook sends none and clears the webhook as before. While it is on, the
// webhook is a view of the condition and the API rejects a request that
// sends both, even with one of them null. The condition is computed, so the
// plan can hold the condition the API derived from a configured webhook; a
// body that holds the condition then sends it alone, which writes the same
// thing. The hook clears whatever the body leaves out: the condition, unless
// the body sets the webhook, and the client message.
//
// A body that holds an eligibility field comes from a config that uses
// eligibility, so the hook sends it, and an organization without it gets the
// API's error. Otherwise the hook reads whether eligibility is on from the
// app's settings, whose reads carry the eligibility fields only then. The
// flag belongs to the organization, so it is read once per client.
//
// The app's condition and client message are objects in the API, which the
// provider's attributes unwrap, so the hook wraps them again, null included:
// the API clears them with {"condition": null} and rejects a bare null. An
// entitlement override is already an object, where null inherits the app's
// and {} means {"condition": null}.
type eligibilityBody struct {
	mu      sync.Mutex
	enabled *bool
}

type eligibilityFields struct {
	condition, message string
	// wrapped holds the object key each field's value goes under.
	wrapped map[string]string
}

var eligibilityFieldsByOperation = map[string]eligibilityFields{
	"v1PatchAppStoreSettings": {
		condition: "eligibility_condition",
		message:   "eligibility_client_message",
		wrapped:   map[string]string{"eligibility_condition": "condition", "eligibility_client_message": "client_message"},
	},
	"updateEntitlementAppStoreSettings": {
		condition: "eligibility_condition_override",
		message:   "eligibility_client_message_override",
	},
}

const legacyWebhookField = "request_validation_webhook_uuid"

func (h *eligibilityBody) BeforeRequest(hookCtx BeforeRequestContext, req *http.Request) (*http.Request, error) {
	eligibility, ok := eligibilityFieldsByOperation[hookCtx.OperationID]
	if !ok {
		return req, nil
	}

	fields := map[string]json.RawMessage{}
	if req.Body != nil {
		raw, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, fmt.Errorf("reading %s body: %w", hookCtx.OperationID, err)
		}
		if len(bytes.TrimSpace(raw)) > 0 {
			if err := json.Unmarshal(raw, &fields); err != nil {
				return nil, fmt.Errorf("decoding %s body: %w", hookCtx.OperationID, err)
			}
		}
	}
	_, hasCondition := fields[eligibility.condition]
	_, hasMessage := fields[eligibility.message]
	_, hasWebhook := fields[legacyWebhookField]

	enabled := hasCondition || hasMessage
	if !enabled {
		var err error
		if enabled, err = h.eligibilityEnabled(hookCtx, req); err != nil {
			return nil, fmt.Errorf("%s: reading whether request eligibility is enabled for your organization: %w", hookCtx.OperationID, err)
		}
	}

	if enabled {
		switch {
		case hasCondition:
			delete(fields, legacyWebhookField)
		case !hasWebhook:
			fields[eligibility.condition] = json.RawMessage("null")
		}
		if !hasMessage {
			fields[eligibility.message] = json.RawMessage("null")
		}
		for field, key := range eligibility.wrapped {
			value, ok := fields[field]
			if !ok {
				continue
			}
			wrapped, err := json.Marshal(map[string]json.RawMessage{key: value})
			if err != nil {
				return nil, fmt.Errorf("encoding %s %s: %w", hookCtx.OperationID, field, err)
			}
			fields[field] = wrapped
		}
	} else if !hasWebhook {
		fields[legacyWebhookField] = json.RawMessage("null")
	}

	body, err := json.Marshal(fields)
	if err != nil {
		return nil, fmt.Errorf("encoding %s body: %w", hookCtx.OperationID, err)
	}
	req.Body = io.NopCloser(bytes.NewReader(body))
	req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }
	req.ContentLength = int64(len(body))
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

// eligibilityEnabled reads the app's settings, finding an entitlement's app
// first, since an entitlement's own settings may not exist yet.
func (h *eligibilityBody) eligibilityEnabled(hookCtx BeforeRequestContext, req *http.Request) (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.enabled != nil {
		return *h.enabled, nil
	}

	base, rest, ok := strings.Cut(req.URL.Path, "/v1/")
	if !ok {
		return false, fmt.Errorf("unexpected path %s", req.URL.Path)
	}
	settingsPath := req.URL.Path
	if entitlementID, isEntitlement := strings.CutPrefix(rest, "entitlements/"); isEntitlement {
		entitlementID = strings.TrimSuffix(strings.TrimSuffix(entitlementID, "/"), "/appstore-settings")
		var entitlement struct {
			AppID string `json:"app_id"`
		}
		found, err := settingsLookup(hookCtx.HookContext, req, base+"/v1/entitlements/"+entitlementID, &entitlement)
		if err != nil {
			return false, fmt.Errorf("reading entitlement %s: %w", entitlementID, err)
		}
		if !found {
			return false, fmt.Errorf("entitlement %s not found", entitlementID)
		}
		settingsPath = base + "/v1/apps/" + entitlement.AppID + "/appstore-settings"
	}

	var settings map[string]json.RawMessage
	found, err := settingsLookup(hookCtx.HookContext, req, settingsPath, &settings)
	if err != nil {
		return false, fmt.Errorf("reading %s: %w", settingsPath, err)
	}
	if !found {
		return false, fmt.Errorf("%s not found", settingsPath)
	}
	_, enabled := settings["eligibility_condition"]
	h.enabled = &enabled
	return enabled, nil
}
