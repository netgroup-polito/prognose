package webhook_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/netgroup-polito/prognose/backend/internal/platform/auth"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web"
	"github.com/netgroup-polito/prognose/backend/internal/webhook"
)

const (
	labSite   = "site-lab"
	otherSite = "site-other"
)

func writeProvisionersFile(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "provisioners.yaml")
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func secrets(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

const twoProvisioners = `
provisioners:
  - id: 1
    name: metal3
    url: http://metal3.example/webhook
    secretVariable: METAL3_SECRET
    eventTypes: [EVENT_START, EVENT_END, EVENT_DELETED]
    resourceTypes: [Server]
  - id: 2
    name: switch
    url: http://switch.example/webhook
    secretVariable: SWITCH_SECRET
    resourceTypes: [Switch port]
    sites: [site-lab]
`

func loadTwo(t *testing.T) *webhook.StaticProvisioners {
	t.Helper()
	static, err := webhook.LoadStaticProvisioners(writeProvisionersFile(t, twoProvisioners),
		secrets(map[string]string{"METAL3_SECRET": "metal3-key", "SWITCH_SECRET": "switch-key"}))
	if err != nil {
		t.Fatal(err)
	}
	return static
}

func TestAProvisionersFileIsRead(t *testing.T) {
	static := loadTwo(t)

	all := static.All()
	if len(all) != 2 || all[0].Name != "metal3" || all[1].Name != "switch" {
		t.Fatalf("read %+v", all)
	}
	if all[0].Secret() != "metal3-key" {
		t.Error("the secret was not read from its environment variable")
	}
}

func TestAMistakeInTheProvisionersFileStopsTheService(t *testing.T) {
	for name, contents := range map[string]string{
		"a misspelt member": `
provisioners:
  - id: 1
    name: metal3
    url: http://metal3.example/
    secretVariable: METAL3_SECRET
    eventType: [EVENT_START]`,
		"a repeated id": `
provisioners:
  - {id: 1, name: a, url: "http://a.example/", secretVariable: METAL3_SECRET}
  - {id: 1, name: b, url: "http://b.example/", secretVariable: METAL3_SECRET}`,
		"no id": `
provisioners:
  - {name: a, url: "http://a.example/", secretVariable: METAL3_SECRET}`,
		"no secret variable": `
provisioners:
  - {id: 1, name: a, url: "http://a.example/"}`,
		"an unset secret variable": `
provisioners:
  - {id: 1, name: a, url: "http://a.example/", secretVariable: NOT_SET}`,
		"a relative url": `
provisioners:
  - {id: 1, name: a, url: "/webhook", secretVariable: METAL3_SECRET}`,
		"an unknown event type": `
provisioners:
  - {id: 1, name: a, url: "http://a.example/", secretVariable: METAL3_SECRET, eventTypes: [EVENT_STARTED]}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := webhook.LoadStaticProvisioners(writeProvisionersFile(t, contents),
				secrets(map[string]string{"METAL3_SECRET": "key"}))
			if err == nil {
				t.Error("accepted; want the service to refuse to start")
			}
		})
	}
}

func TestAnEmptyProvisionersFileMeansNobodyIsTold(t *testing.T) {
	static, err := webhook.LoadStaticProvisioners(writeProvisionersFile(t, "provisioners: []\n"),
		secrets(nil))
	if err != nil {
		t.Fatal(err)
	}
	if len(static.All()) != 0 {
		t.Errorf("read %d provisioners from an empty list", len(static.All()))
	}
}

func TestProvisionersAreChosenByEventResourceTypeAndSite(t *testing.T) {
	static := loadTwo(t)
	server, switchPort := "Server", "Switch port"
	lab, other := labSite, otherSite

	names := func(provisioners []webhook.StaticProvisioner) string {
		var chosen []string
		for _, provisioner := range provisioners {
			chosen = append(chosen, provisioner.Name)
		}
		return strings.Join(chosen, ",")
	}

	for _, testCase := range []struct {
		name         string
		eventType    string
		resourceType *string
		site         *string
		want         string
	}{
		{"a server starting", "EVENT_START", &server, &other, "metal3"},
		{"a server event metal3 did not ask for", "EVENT_CREATED", &server, &other, ""},
		{"a switch port in its site", "EVENT_START", &switchPort, &lab, "switch"},
		{"a switch port in another site", "EVENT_START", &switchPort, &other, ""},
		{"a resource with no type", "EVENT_START", nil, &lab, ""},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			got := names(static.Serving(testCase.eventType, testCase.resourceType, testCase.site))
			if got != testCase.want {
				t.Errorf("chose %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestACallbackIsCheckedAgainstTheProvisionersOwnSecret(t *testing.T) {
	static := loadTwo(t)
	payload := `{"webhookId":"1"}`

	if !static.SignatureHolds(context.Background(), "1", webhook.SignPayload(payload, "metal3-key"), payload) {
		t.Error("a correctly signed callback was refused")
	}
	if static.SignatureHolds(context.Background(), "1", webhook.SignPayload(payload, "switch-key"), payload) {
		t.Error("a callback signed with another provisioner's secret was accepted")
	}
	if static.SignatureHolds(context.Background(), "3", webhook.SignPayload(payload, "metal3-key"), payload) {
		t.Error("a callback naming no provisioner was accepted")
	}
}

// storedWebhooksStub fails the test if anything reads webhook_configs, which static mode must
// never do.
type storedWebhooksStub struct {
	t *testing.T
}

func (stub storedWebhooksStub) touched() {
	stub.t.Helper()
	stub.t.Error("static mode read webhook_configs")
}

func (stub storedWebhooksStub) ListAll(context.Context) ([]webhook.Configuration, error) {
	stub.touched()
	return nil, nil
}

func (stub storedWebhooksStub) ListBySites(context.Context, []string) ([]webhook.Configuration, error) {
	stub.touched()
	return nil, nil
}

func (stub storedWebhooksStub) FindByIdentifier(context.Context, int64) (webhook.Configuration, error) {
	stub.touched()
	return webhook.Configuration{}, webhook.ErrNotFound
}

func (stub storedWebhooksStub) LogsOfWebhook(context.Context, int64, *bool, int, int) ([]webhook.Log, int64, error) {
	stub.touched()
	return nil, 0, nil
}

func (stub storedWebhooksStub) AccessibleLogs(context.Context, []int64, bool, *bool, string, int, int) ([]webhook.Log, int64, error) {
	stub.touched()
	return nil, 0, nil
}

type refusingTransactor struct {
	t *testing.T
}

func (transactor refusingTransactor) Within(context.Context, func(webhook.Changing) error) error {
	transactor.t.Error("static mode opened a transaction")
	return errors.New("static mode must not write")
}

type directoryStub struct{}

func (directoryStub) SiteName(context.Context, string) string { return "" }

func (directoryStub) AdministeredSiteIDs(_ context.Context, userID string) []string {
	if userID == "lab-admin" {
		return []string{labSite}
	}
	return nil
}

func (directoryStub) AdministeredSiteNames(context.Context, string) []string { return nil }

func (directoryStub) IsUserSiteAdministrator(_ context.Context, userID string, siteID string) bool {
	return userID == "lab-admin" && siteID == labSite
}

func (directoryStub) HasGlobalAdministratorRole(_ context.Context, userID string) bool {
	return userID == "admin"
}

func staticHandler(t *testing.T, static *webhook.StaticProvisioners) http.Handler {
	t.Helper()
	quiet := slog.New(slog.NewJSONHandler(io.Discard, nil))

	feature := webhook.NewFeature(storedWebhooksStub{t: t}, refusingTransactor{t: t}, directoryStub{}, quiet)
	feature.UseStaticProvisioners(static)

	return web.NewHandler(web.HandlerOptions{Logger: quiet, Features: []web.Feature{feature}})
}

func call(t *testing.T, handler http.Handler, method string, path string, userID string,
	body string, header http.Header) *httptest.ResponseRecorder {

	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	for name, values := range header {
		request.Header[name] = values
	}
	if userID != "" {
		request = request.WithContext(auth.NewContextWithIdentity(request.Context(), auth.Identity{Subject: userID}))
	}

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func TestStaticProvisionersAreListedReadOnly(t *testing.T) {
	handler := staticHandler(t, loadTwo(t))

	recorder := call(t, handler, http.MethodGet, "/api/webhooks", "admin", "", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("got %d: %s", recorder.Code, recorder.Body.String())
	}

	var listed []webhook.Response
	if err := json.Unmarshal(recorder.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 2 {
		t.Fatalf("listed %d, want 2", len(listed))
	}
	if !listed[0].ReadOnly || strings.Join(listed[0].EventTypes, ",") != "EVENT_START,EVENT_END,EVENT_DELETED" {
		t.Errorf("the first is %+v", listed[0])
	}
	if strings.Join(listed[1].EventTypes, ",") != "ALL" {
		t.Errorf("a provisioner with no event types should read as ALL, got %v", listed[1].EventTypes)
	}
	if strings.Contains(recorder.Body.String(), "key") {
		t.Error("a secret appeared in the list")
	}
}

func TestASiteAdministratorSeesTheProvisionersServingTheirSite(t *testing.T) {
	handler := staticHandler(t, loadTwo(t))

	recorder := call(t, handler, http.MethodGet, "/api/webhooks", "lab-admin", "", nil)
	var listed []webhook.Response
	_ = json.Unmarshal(recorder.Body.Bytes(), &listed)
	if len(listed) != 2 {
		t.Errorf("a lab administrator saw %d, want both: one serves every site, one the lab", len(listed))
	}

	recorder = call(t, handler, http.MethodGet, "/api/webhooks", "someone", "", nil)
	if recorder.Body.String() != "[]" {
		t.Errorf("somebody administering nothing saw %s", recorder.Body.String())
	}
}

func TestTheSourceSaysTheProvisionersComeFromAFile(t *testing.T) {
	handler := staticHandler(t, loadTwo(t))

	recorder := call(t, handler, http.MethodGet, "/api/webhooks/source", "admin", "", nil)
	if recorder.Body.String() != `{"source":"file"}` {
		t.Errorf("got %s", recorder.Body.String())
	}
}

func TestChangingAStaticProvisionerIsRefused(t *testing.T) {
	handler := staticHandler(t, loadTwo(t))
	body := `{"name":"x","url":"http://x.example/","siteId":"site-lab"}`

	for _, attempt := range []struct{ method, path string }{
		{http.MethodPost, "/api/webhooks"},
		{http.MethodPut, "/api/webhooks/1"},
		{http.MethodDelete, "/api/webhooks/1"},
	} {
		t.Run(attempt.method, func(t *testing.T) {
			recorder := call(t, handler, attempt.method, attempt.path, "admin", body,
				http.Header{"Content-Type": {"application/json"}})
			if recorder.Code != http.StatusConflict || !strings.Contains(recorder.Body.String(), "PROVISIONERS_FILE") {
				t.Errorf("got %d: %s", recorder.Code, recorder.Body.String())
			}
		})
	}
}

func TestTestingAStaticProvisionerSendsASignedDelivery(t *testing.T) {
	var received *http.Request
	var receivedBody string
	provisioner := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		received, receivedBody = request, string(body)
		writer.WriteHeader(http.StatusOK)
	}))
	defer provisioner.Close()

	contents := "provisioners:\n  - {id: 7, name: test, url: \"" + provisioner.URL +
		"\", secretVariable: TEST_SECRET}\n"
	static, err := webhook.LoadStaticProvisioners(writeProvisionersFile(t, contents),
		secrets(map[string]string{"TEST_SECRET": "test-key"}))
	if err != nil {
		t.Fatal(err)
	}

	recorder := call(t, staticHandler(t, static), http.MethodPost, "/api/webhooks/7/test", "admin", "", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("got %d: %s", recorder.Code, recorder.Body.String())
	}
	if received == nil {
		t.Fatal("nothing reached the provisioner")
	}
	if !webhook.SignatureMatches(receivedBody, "test-key", received.Header.Get("X-Webhook-Signature")) {
		t.Error("the delivery was not signed with the provisioner's secret")
	}
	if !strings.Contains(receivedBody, `"webhookId":"7"`) {
		t.Errorf("the delivery does not name the provisioner: %s", receivedBody)
	}
}

func TestTheLogsOfStaticProvisionersAreEmpty(t *testing.T) {
	handler := staticHandler(t, loadTwo(t))

	for _, path := range []string{"/api/webhooks/logs", "/api/webhooks/1/logs"} {
		recorder := call(t, handler, http.MethodGet, path, "admin", "", nil)
		if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"totalElements":0`) {
			t.Errorf("%s: got %d: %s", path, recorder.Code, recorder.Body.String())
		}
	}
}

func TestAReportedDeliveryIsCheckedAndNotStored(t *testing.T) {
	handler := staticHandler(t, loadTwo(t))
	report := `{"webhookId":"1","eventType":"EVENT_START","payload":"{}","success":true,"statusCode":200}`

	recorder := call(t, handler, http.MethodPost, "/api/webhooks/log", "", report,
		http.Header{"X-Webhook-Signature": {webhook.SignPayload(report, "metal3-key")}})
	if recorder.Code != http.StatusAccepted {
		t.Errorf("a correctly signed report got %d: %s", recorder.Code, recorder.Body.String())
	}

	recorder = call(t, handler, http.MethodPost, "/api/webhooks/log", "", report,
		http.Header{"X-Webhook-Signature": {webhook.SignPayload(report, "wrong")}})
	if recorder.Code != http.StatusUnauthorized {
		t.Errorf("a wrongly signed report got %d", recorder.Code)
	}
}
