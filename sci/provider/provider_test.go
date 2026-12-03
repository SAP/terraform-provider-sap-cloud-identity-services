package provider

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"

	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	tfresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/assert"
	"gopkg.in/dnaeon/go-vcr.v3/cassette"
	"gopkg.in/dnaeon/go-vcr.v3/recorder"
)

type User struct {
	ClientID     string
	ClientSecret string
}

var redactedTestUser = User{
	ClientID:     "test-client-id",
	ClientSecret: "test-client-secret",
}

type RoundTripperFunc func(req *http.Request) (*http.Response, error)

func (f RoundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func providerConfig(_ string, testUser User) string {
	return fmt.Sprintf(`
	provider "sci" {
	  tenant_url    = "https://iasprovidertestblr.accounts400.ondemand.com/"
	  client_id     = "%s"
	  client_secret = "%s"
	}
	`, testUser.ClientID, testUser.ClientSecret)
}

func getTestProviders(httpClient *http.Client) map[string]func() (tfprotov6.ProviderServer, error) {
	sciProvider := NewWithClient(httpClient)
	return map[string]func() (tfprotov6.ProviderServer, error){
		"sci": providerserver.NewProtocol6WithError(sciProvider),
	}
}

// getTestProvidersHTTP is used only for tests whose mock server runs on http://.
// It bypasses the HTTPS enforcement that would otherwise reject non-https tenant_url values.
func getTestProvidersHTTP(httpClient *http.Client) map[string]func() (tfprotov6.ProviderServer, error) {
	sciProvider := newWithClientAllowHTTP(httpClient)
	return map[string]func() (tfprotov6.ProviderServer, error){
		"sci": providerserver.NewProtocol6WithError(sciProvider),
	}
}

func setupVCR(t *testing.T, cassetteName string) (*recorder.Recorder, User) {
	t.Helper()
	mode := recorder.ModeRecordOnce
	if testRecord, _ := strconv.ParseBool(os.Getenv("TEST_RECORD")); testRecord {
		mode = recorder.ModeRecordOnly
	}
	rec, err := recorder.NewWithOptions(&recorder.Options{
		CassetteName:       cassetteName,
		Mode:               mode,
		SkipRequestLatency: true,
		RealTransport:      http.DefaultTransport,
	})
	if err != nil {
		t.Fatal(err)
	}

	testUser := redactedTestUser
	if rec.IsRecording() {
		t.Logf("Recording new interactions in '%s'", cassetteName)
		testUser.ClientID = os.Getenv("SCI_CLIENT_ID")
		testUser.ClientSecret = os.Getenv("SCI_CLIENT_SECRET")
		if testUser.ClientID == "" || testUser.ClientSecret == "" {
			t.Fatal("SCI_CLIENT_ID and SCI_CLIENT_SECRET must be set for recording")
		}
	} else {
		t.Logf("Replaying cassette '%s'", cassetteName)
	}

	rec.SetMatcher(requestMatcher(t))
	rec.AddHook(redactCredentials(), recorder.BeforeSaveHook)

	return rec, testUser
}

func requestMatcher(t *testing.T) cassette.MatcherFunc {
	return func(r *http.Request, i cassette.Request) bool {
		if r.Method != i.Method || r.URL.String() != i.URL {
			return false
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal("Unable to read request body")
		}

		r.Body = io.NopCloser(bytes.NewBuffer(body))

		// skip body comparison for OAuth2 token requests — credentials differ between record and replay
		if isOAuthTokenRequest(r) {
			return true
		}

		// for PATCH requests to the SCIM Users endpoint, the comparison of the requests must be carried out by first sorting the operations
		// this is to avoid false negatives due to the non-deterministic ordering of the patch operations in the request body, as the provider currently does not enforce a specific ordering of patch operations in its implementation
		if isScimPatchRequest(r) {
			return comparePatchOperations(t, body, []byte(i.Body))
		}

		return string(body) == i.Body
	}
}

func isOAuthTokenRequest(r *http.Request) bool {
	return r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/oauth2/token")
}

func isScimPatchRequest(r *http.Request) bool {
	return r.Method == http.MethodPatch && strings.Contains(r.URL.Path, "/scim/Users/")
}

func comparePatchOperations(t *testing.T, reqBody, cassetteBody []byte) bool {
	type patchRequest struct {
		Schemas    []string         `json:"schemas"`
		Operations []map[string]any `json:"Operations"`
	}

	var reqPatch, cassettePatch patchRequest
	if err := json.Unmarshal(reqBody, &reqPatch); err != nil {
		return string(reqBody) == string(cassetteBody)
	}
	if err := json.Unmarshal(cassetteBody, &cassettePatch); err != nil {
		return string(reqBody) == string(cassetteBody)
	}

	if len(reqPatch.Operations) != len(cassettePatch.Operations) {
		return false
	}

	sortPatchOps(reqPatch.Operations)
	sortPatchOps(cassettePatch.Operations)

	reqJSON, _ := json.Marshal(reqPatch.Operations)
	cassJSON, _ := json.Marshal(cassettePatch.Operations)

	return string(reqJSON) == string(cassJSON)
}

func sortPatchOps(ops []map[string]any) {
	sort.Slice(ops, func(i, j int) bool {
		oi, oj := ops[i], ops[j]
		opI := getString(oi, "op")
		opJ := getString(oj, "op")
		if opI != opJ {
			return opI < opJ
		}
		pathI := getString(oi, "path")
		pathJ := getString(oj, "path")
		return pathI < pathJ
	})
}

func getString(m map[string]any, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

func redactCredentials() recorder.HookFunc {
	return func(i *cassette.Interaction) error {
		redact := func(headers map[string][]string) {
			for key := range headers {
				if strings.Contains(strings.ToLower(key), "authorization") {
					headers[key] = []string{"REDACTED"}
				}
			}
		}
		redact(i.Request.Headers)
		redact(i.Response.Headers)

		// redact OAuth2 token request body (contains client_id and client_secret)
		if strings.Contains(i.Request.URL, "/oauth2/token") {
			i.Request.Body = "client_id=REDACTED&client_secret=REDACTED&grant_type=client_credentials"
			i.Request.Form = map[string][]string{
				"client_id":     {"REDACTED"},
				"client_secret": {"REDACTED"},
				"grant_type":    {"client_credentials"},
			}
		}

		// redact access tokens from OAuth2 token responses
		if strings.Contains(i.Response.Body, "access_token") {
			reToken := regexp.MustCompile(`"access_token"\s*:\s*"(?:[^"\\]|\\.)*"`)
			i.Response.Body = reToken.ReplaceAllString(i.Response.Body, `"access_token":"REDACTED"`)
		}

		if strings.Contains(i.Response.Body, "base64Certificate") {
			reBindingSecret := regexp.MustCompile(`"base64Certificate"\s*:\s*"(?:[^"\\]|\\.)*"`)
			i.Response.Body = reBindingSecret.ReplaceAllString(i.Response.Body, `"base64Certificate" : "-----BEGIN CERTIFICATE-----\nredacted\n-----END CERTIFICATE-----"`)
		}

		if strings.Contains(i.Request.Body, "base64Certificate") {
			reBindingSecret := regexp.MustCompile(`"base64Certificate"\s*:\s*"(?:[^"\\]|\\.)*"`)
			i.Request.Body = reBindingSecret.ReplaceAllString(i.Request.Body, `"base64Certificate":"-----BEGIN CERTIFICATE-----\nredacted\n-----END CERTIFICATE-----"`)
		}

		// redact application secret response fields that may contain live credentials
		if strings.Contains(i.Response.Body, `"secret"`) {
			reSecret := regexp.MustCompile(`"secret"\s*:\s*"(?:[^"\\]|\\.)*"`)
			i.Response.Body = reSecret.ReplaceAllString(i.Response.Body, `"secret" : "REDACTED"`)
		}
		if strings.Contains(i.Response.Body, `"clientId"`) {
			reClientId := regexp.MustCompile(`"clientId"\s*:\s*"(?:[^"\\]|\\.)*"`)
			i.Response.Body = reClientId.ReplaceAllString(i.Response.Body, `"clientId" : "REDACTED"`)
		}
		if strings.Contains(i.Response.Body, `"hint"`) {
			reHint := regexp.MustCompile(`"hint"\s*:\s*"(?:[^"\\]|\\.)*"`)
			i.Response.Body = reHint.ReplaceAllString(i.Response.Body, `"hint" : "REDACTED"`)
		}

		// redact real user PII from SCIM user-list responses
		if strings.Contains(i.Response.Body, `"familyName"`) && strings.Contains(i.Response.Body, `"Resources"`) {
			i.Response.Body = redactScimUserListBody(i.Response.Body)
		}

		return nil
	}
}

// redactScimUserListBody replaces PII fields (familyName, givenName, displayName, email
// addresses) for non-test users in a SCIM ListResponse body with deterministic fake values
// derived from each user's UUID. Known test-account UUIDs are left untouched.
// This is called from redactCredentials() so re-recordings never commit real user PII.
func redactScimUserListBody(body string) string {
	// UUIDs of permanently-kept test accounts — their PII fields are not replaced.
	testUUIDs := map[string]bool{
		"0b35d8cf-722c-4151-951e-176b623c0b78": true, // Terraform Custom Schemas
		"1e5dd627-5220-4691-b5f4-8e061ea57d71": true, // Terraform User Assignment
		"80f858a3-28ce-437e-ba31-d3358a5bdbfa": true, // Terraform Test
		"b0264a43-3360-4042-9cbe-9ba846ec3240": true, // test_user_imported
		"f1a012b2-f556-40cf-96c5-6a0bf31a5d6f": true, // jdoe custom-schemas test user
	}

	var root map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &root); err != nil {
		return body
	}
	rawResources, ok := root["Resources"]
	if !ok {
		return body
	}
	var resources []map[string]json.RawMessage
	if err := json.Unmarshal(rawResources, &resources); err != nil {
		return body
	}

	const sapExt = "urn:ietf:params:scim:schemas:extension:sap:2.0:User"
	for i, u := range resources {
		var uid string
		if err := json.Unmarshal(u["id"], &uid); err != nil || testUUIDs[uid] {
			continue
		}
		suffix := strings.ReplaceAll(uid, "-", "")
		if len(suffix) > 8 {
			suffix = suffix[:8]
		}
		fakeEmail := "user-" + suffix + "@example.com"

		// name.familyName / givenName / formatted
		if raw, exists := u["name"]; exists {
			var name map[string]json.RawMessage
			if err := json.Unmarshal(raw, &name); err == nil {
				if _, has := name["familyName"]; has {
					name["familyName"], _ = json.Marshal("user-" + suffix)
				}
				if _, has := name["givenName"]; has {
					name["givenName"], _ = json.Marshal("test")
				}
				if _, has := name["formatted"]; has {
					name["formatted"], _ = json.Marshal("test user-" + suffix)
				}
				u["name"], _ = json.Marshal(name)
			}
		}

		// displayName — skip if absent or already the string "None"
		if raw, exists := u["displayName"]; exists {
			var dn string
			if err := json.Unmarshal(raw, &dn); err == nil && dn != "" && dn != "None" {
				u["displayName"], _ = json.Marshal("user-" + suffix)
			}
		}

		// userName — blank out non-empty non-test names
		if raw, exists := u["userName"]; exists {
			var un string
			if err := json.Unmarshal(raw, &un); err == nil && un != "" {
				u["userName"], _ = json.Marshal("")
			}
		}

		// top-level emails
		if raw, exists := u["emails"]; exists {
			var emails []map[string]json.RawMessage
			if err := json.Unmarshal(raw, &emails); err == nil {
				for j := range emails {
					emails[j]["value"], _ = json.Marshal(fakeEmail)
				}
				u["emails"], _ = json.Marshal(emails)
			}
		}

		// SAP extension emails + userId
		if raw, exists := u[sapExt]; exists {
			var ext map[string]json.RawMessage
			if err := json.Unmarshal(raw, &ext); err == nil {
				if rawEmails, hasEmails := ext["emails"]; hasEmails {
					var emails []map[string]json.RawMessage
					if err := json.Unmarshal(rawEmails, &emails); err == nil {
						for j := range emails {
							emails[j]["value"], _ = json.Marshal(fakeEmail)
						}
						ext["emails"], _ = json.Marshal(emails)
					}
				}
				if _, hasUID := ext["userId"]; hasUID {
					ext["userId"], _ = json.Marshal("P" + strings.ToUpper(suffix[:6]))
				}
				u[sapExt], _ = json.Marshal(ext)
			}
		}

		resources[i] = u
	}

	encoded, err := json.Marshal(resources)
	if err != nil {
		return body
	}
	root["Resources"] = encoded
	result, err := json.Marshal(root)
	if err != nil {
		return body
	}
	return string(result)
}

func stopQuietly(rec *recorder.Recorder) {
	if err := rec.Stop(); err != nil {
		panic(err)
	}
}

func TestSciProvider_AllResources(t *testing.T) {
	expectedResources := []string{
		"sci_application",
		"sci_application_secret",
		"sci_user",
		"sci_group",
		"sci_group_base",
		"sci_group_assignment",
		"sci_schema",
		"sci_corporate_idp",
	}
	ctx := context.Background()
	var registeredResources []string
	for _, resourceFunc := range New().Resources(ctx) {
		var resp tfresource.MetadataResponse
		resourceFunc().Metadata(ctx, tfresource.MetadataRequest{ProviderTypeName: "sci"}, &resp)
		registeredResources = append(registeredResources, resp.TypeName)
	}
	assert.ElementsMatch(t, expectedResources, registeredResources)
}

func TestSciProvider_AllDataSources(t *testing.T) {
	expectedDataSources := []string{
		"sci_application",
		"sci_applications",
		"sci_application_secret",
		"sci_application_secrets",
		"sci_user",
		"sci_users",
		"sci_group",
		"sci_groups",
		"sci_group_base",
		"sci_group_bases",
		"sci_group_assignment",
		"sci_group_assignments",
		"sci_schema",
		"sci_schemas",
		"sci_corporate_idp",
		"sci_corporate_idps",
	}
	ctx := context.Background()
	var registeredDataSources []string
	for _, dsFunc := range New().DataSources(ctx) {
		var resp datasource.MetadataResponse
		dsFunc().Metadata(ctx, datasource.MetadataRequest{ProviderTypeName: "sci"}, &resp)
		registeredDataSources = append(registeredDataSources, resp.TypeName)
	}
	assert.ElementsMatch(t, expectedDataSources, registeredDataSources)
}

func TestProviderConfig_MissingTenantURL(t *testing.T) {
	config := `
		provider "sci" {
			client_id     = "test"
			client_secret = "test"
		}

		data "sci_users" "test" {}
	`
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: getTestProviders(nil),
		Steps: []resource.TestStep{{
			Config:      config,
			ExpectError: regexp.MustCompile(`The argument "tenant_url" is required, but no definition was found.`),
		}},
	})
}

func TestProviderConfig_MissingAuthCredentials(t *testing.T) {
	config := `
		provider "sci" {
			tenant_url = "https://example.com/"
		}

		data "sci_users" "test" {}
	`

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: getTestProviders(nil),
		Steps: []resource.TestStep{
			{
				Config:      config,
				ExpectError: regexp.MustCompile("Please provide either : \n- client_id and client_secret for OAuth2 Authentication \n- p12_certificate_content and p12_certificate_password for X.509\nAuthentication \n- username and password for Basic Authentication"),
			},
		},
	})
}

func TestProviderConfig_IncompleteAuthCredentials(t *testing.T) {

	config := `
		provider "sci" {
			tenant_url = "https://example.com/"
		}

		data "sci_users" "test" {}
	`

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: getTestProviders(nil),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					t.Setenv("SCI_CLIENT_ID", "client-id")
					t.Cleanup(func() {
						t.Setenv("SCI_CLIENT_ID", "")
					})
				},
				Config:      config,
				ExpectError: regexp.MustCompile("Please provide the required OAuth Credentials : Client ID and Client Secret"),
			},
			{
				PreConfig: func() {
					t.Setenv("SCI_CLIENT_ID", "")
					t.Setenv("SCI_CLIENT_SECRET", "client-secret")
				},
				Config:      config,
				ExpectError: regexp.MustCompile("Please provide the required OAuth Credentials : Client ID and Client Secret"),
			},
			{
				PreConfig: func() {
					t.Setenv("SCI_CLIENT_ID", "")
					t.Setenv("SCI_CLIENT_SECRET", "")
					t.Setenv("SCI_P12_CERTIFICATE_PASSWORD", "")
					t.Setenv("SCI_USERNAME", "username")
				},
				Config:      config,
				ExpectError: regexp.MustCompile("Please provide the required Basic Authentication Credentials : Username and\nPassword"),
			},
			{
				PreConfig: func() {
					t.Setenv("SCI_CLIENT_ID", "")
					t.Setenv("SCI_CLIENT_SECRET", "")
					t.Setenv("SCI_P12_CERTIFICATE_PASSWORD", "")
					t.Setenv("SCI_USERNAME", "")
					t.Setenv("SCI_PASSWORD", "password")
				},
				Config:      config,
				ExpectError: regexp.MustCompile("Please provide the required Basic Authentication Credentials : Username and\nPassword"),
			},
			{
				PreConfig: func() {
					t.Setenv("SCI_CLIENT_ID", "")
					t.Setenv("SCI_CLIENT_SECRET", "")
					t.Setenv("SCI_USERNAME", "")
					t.Setenv("SCI_PASSWORD", "")
					t.Setenv("SCI_P12_CERTIFICATE_PASSWORD", "password")
				},
				Config:      config,
				ExpectError: regexp.MustCompile("Please provide the required X.509 Authentication Credentials : P12\nCertificate and P12 Certificate Password"),
			},
			{
				PreConfig: func() {
					t.Setenv("SCI_CLIENT_ID", "")
					t.Setenv("SCI_CLIENT_SECRET", "")
					t.Setenv("SCI_USERNAME", "")
					t.Setenv("SCI_PASSWORD", "")
					t.Setenv("SCI_P12_CERTIFICATE_PASSWORD", "")
				},
				Config: `
					provider "sci" {
						tenant_url = "https://example.com/"
						p12_certificate_content = "certificate-content"
					}

					data "sci_users" "test" {}
				`,
				ExpectError: regexp.MustCompile("Please provide the required X.509 Authentication Credentials : P12\nCertificate and P12 Certificate Password"),
			},
		},
	})

}

func TestProviderConfig_InsecureTenantURL(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: getTestProviders(nil),
		Steps: []resource.TestStep{
			{
				Config: `
					provider "sci" {
						tenant_url    = "http://example.com/"
						client_id     = "test"
						client_secret = "test"
					}

					data "sci_users" "test" {}
				`,
				ExpectError: regexp.MustCompile("Insecure tenant URL"),
			},
		},
	})
}

func TestAuthentication_withOAuth2(t *testing.T) {

	// Setup mock OAuth2 server
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		if r.URL.Path == "/oauth2/token" && r.Method == http.MethodPost {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"mocked-token","token_type":"Bearer"}`))
			return
		}

		if r.URL.Path == "/scim/Users/" && r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/scim+json")
			_, _ = w.Write([]byte(`{"Resources": [], "totalResults": 0}`))
			return
		}

		http.NotFound(w, r)
	}))
	defer mockServer.Close()

	// Use the mock server's URL as tenant_url
	tenantURL := mockServer.URL

	resource.Test(t, resource.TestCase{
		IsUnitTest:               true,
		ProtoV6ProviderFactories: getTestProvidersHTTP(mockServer.Client()),
		Steps: []resource.TestStep{

			// Test the credentials as env variables
			{
				PreConfig: func() {
					t.Setenv("SCI_CLIENT_ID", "env-client-id")
					t.Setenv("SCI_CLIENT_SECRET", "env-client-secret")
				},
				Config: fmt.Sprintf(`
					provider "sci" {
						tenant_url = "%s"
					}

					data "sci_users" "test" {}
				`, tenantURL),
				ExpectNonEmptyPlan: false,
			},

			// Test the credentials as schema parameters
			{
				PreConfig: func() {
					t.Setenv("SCI_CLIENT_ID", "")
					t.Setenv("SCI_CLIENT_SECRET", "")
				},
				Config: fmt.Sprintf(`
					provider "sci" {
						tenant_url = "%s"
						client_id  = "test-client-id"
						client_secret = "test-client-secret"
					}

					data "sci_users" "test" {}
				`, tenantURL),
				ExpectNonEmptyPlan: false,
			},
		},
	})

}

func TestAuthenticationFailure_withOAuth2(t *testing.T) {

	tenantURL := "https://example.accounts.ondemand.com/"
	clientID := "invalid-client-id"
	clientSecret := "invalid-client-secret"

	errorCases := []struct {
		StatusCode   int
		ResponseBody string
		Errors       []string
	}{
		// Invalid Client Credentials
		{
			StatusCode:   http.StatusUnauthorized,
			ResponseBody: "invalid_client",
			Errors:       []string{"failed to retrieve token", "invalid_client"},
		},
		// Unauthorized Access
		{
			StatusCode:   http.StatusUnauthorized,
			ResponseBody: "unauthorized",
			Errors:       []string{"failed to retrieve token", "unauthorized"},
		},
		// Improper JSON Response
		{
			StatusCode:   http.StatusOK,
			ResponseBody: "not a json",
			Errors:       []string{"invalid character"},
		},
		// Missing Access Token in Response
		{
			StatusCode:   http.StatusOK,
			ResponseBody: `{"token_type":"Bearer"}`,
			Errors:       []string{"server response missing access_token"},
		},
	}

	for _, test := range errorCases {

		httpClient := &http.Client{
			Transport: RoundTripperFunc(func(req *http.Request) (*http.Response, error) {

				return &http.Response{
					StatusCode: test.StatusCode,
					Body:       io.NopCloser(strings.NewReader(test.ResponseBody)),
				}, nil
			}),
		}

		token, err := fetchOAuthToken(context.Background(), httpClient, tenantURL, clientID, clientSecret)

		assert.Empty(t, token, "Expected token to be empty for invalid credentials")
		assert.Error(t, err, "Expected error for invalid credentials")
		for _, errMsg := range test.Errors {
			assert.Contains(t, err.Error(), errMsg, fmt.Sprintf("Error message should contain '%s'", errMsg))
		}
	}

}

func TestAuthentication_withX509Auth(t *testing.T) {

	// Setup mock SCIM server
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		if r.URL.Path == "/scim/Users/" && r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/scim+json")
			_, _ = w.Write([]byte(`{"Resources": [], "totalResults": 0}`))
			return
		}
		http.NotFound(w, r)

	}))
	defer mockServer.Close()

	// Generate a mock p12 file and password
	tempDir := t.TempDir()
	p12File := tempDir + "/mock-cert.p12"
	p12Password := "mockpassword"

	// Set the file paths
	configFile := tempDir + "/openssl.cnf"
	keyFile := tempDir + "/key.pem"
	certFile := tempDir + "/cert.pem"

	_ = os.WriteFile(
		configFile,
		[]byte(`
			[mock p12 certifictae]
		`), 0644)

	// Generate a self-signed certificate and convert it to p12 format
	_ = exec.Command("openssl", "req", "-x509", "-newkey", "rsa:2048", "-keyout", keyFile, "-out", certFile, "-days", "1", "-nodes", "-subj", "/CN=Mock Cert", "-config", configFile).Run()
	_ = exec.Command("openssl", "pkcs12", "-export", "-out", p12File, "-inkey", keyFile, "-in", certFile, "-password", "pass:"+p12Password).Run()

	p12Bytes, err := os.ReadFile(p12File)
	assert.NoError(t, err)
	p12Base64 := base64.StdEncoding.EncodeToString(p12Bytes)

	resource.Test(t, resource.TestCase{
		IsUnitTest:               true,
		ProtoV6ProviderFactories: getTestProvidersHTTP(mockServer.Client()),
		Steps: []resource.TestStep{

			// Test the certificate content as schema parameter and password as env variable
			{
				PreConfig: func() {
					t.Setenv("SCI_CLIENT_ID", "")
					t.Setenv("SCI_CLIENT_SECRET", "")
					t.Setenv("SCI_P12_CERTIFICATE_PASSWORD", p12Password)
				},
				Config: fmt.Sprintf(`
                    provider "sci" {
                        tenant_url               = "%s"
                        p12_certificate_content  = "%s"
                    }

                    data "sci_users" "test" {}
                `, mockServer.URL, p12Base64),
				ExpectNonEmptyPlan: false,
			},

			// Test the credentials as schema parameters
			{
				Config: fmt.Sprintf(`
                    provider "sci" {
                        tenant_url               = "%s"
                        p12_certificate_content  = "%s"
                        p12_certificate_password = "%s"
                    }

                    data "sci_users" "test" {}
                `, mockServer.URL, p12Base64, p12Password),
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func TestAuthenticationFailure_withX509Auth(t *testing.T) {

	invalidP12 := base64.StdEncoding.EncodeToString([]byte("not-a-valid-p12"))

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: getTestProviders(nil),
		Steps: []resource.TestStep{

			// Test invalid base64 content
			{
				Config: `
					provider "sci" {
						tenant_url               = "https://example.com"
						p12_certificate_content  = "%%%invalid-base64%%%"
						p12_certificate_password = "dummy"
					}

					data "sci_users" "test" {}
				`,
				ExpectError: regexp.MustCompile("Failed to decode base64 content"),
			},

			// Test invalid p12 content
			{
				Config: fmt.Sprintf(`
					provider "sci" {
						tenant_url               = "https://example.com"
						p12_certificate_content  = "%s"
						p12_certificate_password = "wrong-password"
					}

					data "sci_users" "test" {}
				`, invalidP12),
				ExpectError: regexp.MustCompile("Invalid .p12 certificate"),
			},
		},
	})
}

func TestAuthentication_withBasicAuth_deprecationWarning(t *testing.T) {

	// Setup mock server handling Basic Auth
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/scim/Users/" && r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/scim+json")
			_, _ = w.Write([]byte(`{"Resources": [], "totalResults": 0}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer mockServer.Close()

	resource.Test(t, resource.TestCase{
		IsUnitTest:               true,
		ProtoV6ProviderFactories: getTestProvidersHTTP(mockServer.Client()),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					t.Setenv("SCI_CLIENT_ID", "")
					t.Setenv("SCI_CLIENT_SECRET", "")
				},
				Config: fmt.Sprintf(`
					provider "sci" {
						tenant_url = "%s"
						username   = "test-user"
						password   = "test-password"
					}

					data "sci_users" "test" {}
				`, mockServer.URL),
				ExpectNonEmptyPlan: false,
			},
		},
	})
}
