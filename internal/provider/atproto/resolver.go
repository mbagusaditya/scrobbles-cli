package atproto

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	DefaultFallbackPDS = "https://bsky.social"
	PLCDirectoryURL    = "https://plc.directory"
	DefaultUserAgent   = "scrobbles-cli/2.1.0 (https://github.com/mbagusaditya/scrobbles-cli)"
)

// IdentityResolver resolves an AT Protocol handle or DID into a canonical DID and PDS base URL,
// caching the result for subsequent paginated requests.
type IdentityResolver struct {
	identifier    string
	configuredPDS string
	httpClient    *http.Client

	mu          sync.Mutex
	resolvedDID string
	resolvedPDS string
}

// NewIdentityResolver constructs a thread-safe AT Protocol identity/PDS resolver.
func NewIdentityResolver(identifier, pdsURL string, httpClient *http.Client) *IdentityResolver {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 20 * time.Second}
	}
	return &IdentityResolver{
		identifier:    strings.TrimSpace(identifier),
		configuredPDS: strings.TrimRight(strings.TrimSpace(pdsURL), "/"),
		httpClient:    httpClient,
	}
}

// HTTPClient returns the underlying HTTP client used by the resolver.
func (r *IdentityResolver) HTTPClient() *http.Client {
	return r.httpClient
}

// Resolve resolves and caches the user's DID and Personal Data Server (PDS) endpoint.
func (r *IdentityResolver) Resolve(ctx context.Context) (string, string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.resolvedDID != "" && r.resolvedPDS != "" {
		return r.resolvedDID, r.resolvedPDS, nil
	}

	did := r.identifier
	if !strings.HasPrefix(did, "did:") {
		lookupBase := r.configuredPDS
		if lookupBase == "" {
			lookupBase = DefaultFallbackPDS
		}

		u, err := url.Parse(lookupBase + "/xrpc/com.atproto.identity.resolveHandle")
		if err != nil {
			return "", "", fmt.Errorf("parse resolveHandle url: %w", err)
		}
		q := u.Query()
		q.Set("handle", r.identifier)
		u.RawQuery = q.Encode()

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return "", "", fmt.Errorf("create resolveHandle request: %w", err)
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", DefaultUserAgent)

		resp, err := r.httpClient.Do(req)
		if err != nil {
			return "", "", fmt.Errorf("resolveHandle request failed: %w", err)
		}
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return "", "", fmt.Errorf("read resolveHandle response: %w", err)
		}
		if resp.StatusCode != http.StatusOK {
			return "", "", fmt.Errorf("failed to resolve ATProto handle %q (status %d): %s", r.identifier, resp.StatusCode, strings.TrimSpace(string(body)))
		}

		var out struct {
			DID string `json:"did"`
		}
		if err := json.Unmarshal(body, &out); err != nil || out.DID == "" {
			return "", "", fmt.Errorf("invalid resolveHandle response for %q", r.identifier)
		}
		did = out.DID
	}

	pds := r.configuredPDS
	if pds == "" {
		discovered, err := r.discoverPDSFromDID(ctx, did)
		if err != nil {
			pds = DefaultFallbackPDS
		} else {
			pds = discovered
		}
	}

	r.resolvedDID = did
	r.resolvedPDS = strings.TrimRight(pds, "/")
	return r.resolvedDID, r.resolvedPDS, nil
}

// ListRecords executes a public XRPC `com.atproto.repo.listRecords` request against the resolved PDS.
func (r *IdentityResolver) ListRecords(ctx context.Context, collection, cursor string, limit int) (statusCode int, body []byte, err error) {
	did, pdsURL, err := r.Resolve(ctx)
	if err != nil {
		return 0, nil, err
	}

	u, err := url.Parse(pdsURL + "/xrpc/com.atproto.repo.listRecords")
	if err != nil {
		return 0, nil, fmt.Errorf("parse PDS listRecords url: %w", err)
	}

	q := u.Query()
	q.Set("repo", did)
	q.Set("collection", collection)
	q.Set("limit", fmt.Sprintf("%d", limit))
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return 0, nil, fmt.Errorf("create listRecords request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", DefaultUserAgent)

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("listRecords request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err = io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, nil, fmt.Errorf("read listRecords response: %w", err)
	}

	return resp.StatusCode, body, nil
}

// ParseTimestamp attempts RFC3339Nano and RFC3339 parsing across candidate timestamp strings.
func ParseTimestamp(candidates ...string) int64 {
	for _, candidate := range candidates {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		if t, err := time.Parse(time.RFC3339Nano, candidate); err == nil {
			return t.Unix()
		}
		if t, err := time.Parse(time.RFC3339, candidate); err == nil {
			return t.Unix()
		}
	}
	return 0
}

func (r *IdentityResolver) discoverPDSFromDID(ctx context.Context, did string) (string, error) {
	if !strings.HasPrefix(did, "did:plc:") {
		return "", fmt.Errorf("unsupported DID method for PLC lookup: %s", did)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, PLCDirectoryURL+"/"+url.PathEscape(did), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", DefaultUserAgent)

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("plc directory status %d", resp.StatusCode)
	}

	var doc struct {
		Service []struct {
			ID              string `json:"id"`
			Type            string `json:"type"`
			ServiceEndpoint string `json:"serviceEndpoint"`
		} `json:"service"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return "", err
	}

	for _, svc := range doc.Service {
		if svc.ID == "#atproto_pds" || svc.Type == "AtprotoPersonalDataServer" {
			if svc.ServiceEndpoint != "" {
				return svc.ServiceEndpoint, nil
			}
		}
	}

	return "", fmt.Errorf("no #atproto_pds service endpoint found in DID document")
}
