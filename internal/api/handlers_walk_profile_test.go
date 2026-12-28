package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/library"
	"github.com/MustardSeedNetworks/niac-go/internal/scenario"
	"github.com/MustardSeedNetworks/niac-go/internal/walkprofile"
)

const capturedProfileFixture = `.1.3.6.1.2.1.1.1.0 = STRING: "Cisco IOS XE Software"
.1.3.6.1.2.1.1.2.0 = OID: .1.3.6.1.4.1.9.1.2238
.1.3.6.1.2.1.1.4.0 = STRING: "admin@private.example"
.1.3.6.1.2.1.1.5.0 = STRING: "private-access-01"
.1.3.6.1.2.1.1.6.0 = STRING: "Private data center"
.1.3.6.1.2.1.2.2.1.2.1 = STRING: "GigabitEthernet1/0/1"
.1.3.6.1.2.1.2.2.1.3.1 = INTEGER: 6
`

func walkProfileTestServer(t *testing.T) *Server {
	t.Helper()
	contentLibrary, err := library.Open(t.TempDir())
	if err != nil {
		t.Fatalf("library.Open() error = %v", err)
	}
	return &Server{library: contentLibrary, logger: slog.Default()}
}

func TestWalkImportSanitizesAndReturnsReview(t *testing.T) {
	server := walkProfileTestServer(t)
	body, err := json.Marshal(
		walkImportRequest{Name: "office-switch.walk", Content: capturedProfileFixture},
	)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	recorder := httptest.NewRecorder()
	admitted(server.handleWalkImport)(
		recorder,
		httptest.NewRequest(http.MethodPost, "/api/v1/walk/import", bytes.NewReader(body)),
	)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", recorder.Code, recorder.Body.String())
	}
	var review walkprofile.Review
	if err = json.NewDecoder(recorder.Body).Decode(&review); err != nil {
		t.Fatalf("decode review: %v", err)
	}
	if review.WalkName != "captured/office-switch.walk" || review.Profile.DeviceType != "switch" ||
		review.Profile.InterfaceCount != 1 {
		t.Fatalf("review = %+v", review)
	}
	saved, err := server.library.ReadFile(library.KindWalks, review.WalkName)
	if err != nil {
		t.Fatalf("read saved walk: %v", err)
	}
	secrets := []string{"private-access-01", "admin@private.example", "Private data center"}
	for _, secret := range secrets {
		if strings.Contains(string(saved), secret) {
			t.Errorf("saved walk contains private identity %q", secret)
		}
	}
}

func TestWalkImportNormalizesSymbolicOIDsBeforeInferenceAndStorage(t *testing.T) {
	server := walkProfileTestServer(t)
	content := `SNMPv2-MIB::sysDescr.0 = STRING: "Cisco IOS XE Switch"
SNMPv2-MIB::sysObjectID.0 = OID: .1.3.6.1.4.1.9.1.2238
SNMPv2-MIB::sysName.0 = STRING: "private-access-01"
IF-MIB::ifDescr.1 = STRING: "GigabitEthernet1/0/1"
IF-MIB::ifType.1 = INTEGER: 6
.1.3.6.1.4.1.9.9.999.1.0 = STRING: "preserved"
`
	body, err := json.Marshal(walkImportRequest{Name: "symbolic.walk", Content: content})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	recorder := httptest.NewRecorder()
	admitted(server.handleWalkImport)(
		recorder,
		httptest.NewRequest(http.MethodPost, "/api/v1/walk/import", bytes.NewReader(body)),
	)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", recorder.Code, recorder.Body.String())
	}
	var review walkprofile.Review
	if err = json.NewDecoder(recorder.Body).Decode(&review); err != nil {
		t.Fatalf("decode review: %v", err)
	}
	if review.Profile.DeviceType != "switch" || review.Profile.Vendor != "cisco" ||
		review.Profile.InterfaceCount != 1 {
		t.Fatalf("review = %+v", review)
	}
	saved, err := server.library.ReadFile(library.KindWalks, review.WalkName)
	if err != nil {
		t.Fatalf("read saved walk: %v", err)
	}
	text := string(saved)
	for _, expected := range []string{
		".1.3.6.1.2.1.1.1.0", ".1.3.6.1.2.1.2.2.1.2.1", ".1.3.6.1.4.1.9.9.999.1.0",
	} {
		if !strings.Contains(text, expected) {
			t.Errorf("saved walk missing %q", expected)
		}
	}
}

// TestWalkImportRefusesNamesItCannotResolve is the other half of the rule
// above. An unknown vendor object was previously "preserved" verbatim, which
// looked like generosity and was not: gosnmp cannot marshal a non-numeric OID,
// so one such row makes every SNMP response from a device backed by this walk
// fail to encode, and the device answers nothing at all. Refusing the import
// and naming `snmpwalk -On` is the only honest outcome.
func TestWalkImportRefusesNamesItCannotResolve(t *testing.T) {
	server := walkProfileTestServer(t)
	content := `SNMPv2-MIB::sysDescr.0 = STRING: "Cisco IOS XE Switch"
IF-MIB::ifDescr.1 = STRING: "GigabitEthernet1/0/1"
VENDOR-MIB::privateObject.0 = STRING: "unservable"
`
	body, err := json.Marshal(walkImportRequest{Name: "unresolvable.walk", Content: content})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	recorder := httptest.NewRecorder()
	admitted(server.handleWalkImport)(
		recorder,
		httptest.NewRequest(http.MethodPost, "/api/v1/walk/import", bytes.NewReader(body)),
	)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", recorder.Code, recorder.Body.String())
	}
	// The operator has to be able to act on this without seeing the issue list,
	// which is withheld because it quotes the uploaded lines.
	refusal := decodeAPIError(t, recorder)
	if refusal.Code != apierr.InvalidInput || refusal.Field != "content" ||
		!strings.Contains(refusal.Hint, "`snmpwalk -On`") {
		t.Errorf("refusal does not name the remedy: %+v", refusal)
	}
	if !strings.Contains(refusal.Message, "(1, the first on line 3)") {
		t.Errorf("refusal does not say how much is wrong and where: %q", refusal.Message)
	}
	if strings.Contains(recorder.Body.String(), "VENDOR-MIB") || len(refusal.Details) != 0 {
		t.Errorf("refusal quotes the uploaded text: %s", recorder.Body.String())
	}
}

func TestCapturedProfileRequiresReviewThenJoinsCatalog(t *testing.T) {
	server := walkProfileTestServer(t)
	sanitizedBody, err := json.Marshal(
		walkImportRequest{Name: "reviewed.walk", Content: capturedProfileFixture},
	)
	if err != nil {
		t.Fatalf("marshal import: %v", err)
	}
	admitted(server.handleWalkImport)(
		httptest.NewRecorder(),
		httptest.NewRequest(http.MethodPost, "/api/v1/walk/import", bytes.NewReader(sanitizedBody)),
	)

	create := createCapturedProfileRequest{
		Role: "office-access", DeviceType: "switch", Vendor: "cisco", Model: "Catalyst 9300-48P",
		Platform: "Cisco IOS XE", Software: "17.15", WalkName: "captured/reviewed.walk",
	}
	body, err := json.Marshal(create)
	if err != nil {
		t.Fatalf("marshal create: %v", err)
	}
	recorder := httptest.NewRecorder()
	server.handleCapturedProfileCreate(
		recorder,
		httptest.NewRequest(
			http.MethodPost,
			"/api/v1/scenario/profiles/captured",
			bytes.NewReader(body),
		),
	)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, body=%s", recorder.Code, recorder.Body.String())
	}
	profilesRecorder := httptest.NewRecorder()
	server.handleScenarioProfiles(
		profilesRecorder,
		httptest.NewRequest(http.MethodGet, "/api/v1/scenario/profiles", nil),
	)
	var catalog scenarioProfilesResponse
	if err = json.NewDecoder(profilesRecorder.Body).Decode(&catalog); err != nil {
		t.Fatalf("decode profiles: %v", err)
	}
	profiles := catalog.Profiles
	if profiles[len(profiles)-1].Role != "office-access" ||
		profiles[len(profiles)-1].WalkName != "captured/reviewed.walk" {
		t.Fatalf("captured profile missing from catalog: %+v", profiles)
	}
}

// What only the walk itself can get wrong is refused in English, and without the words
// that mark the kind of error.
func TestProfileSaveRefusalLeavesOutTheMark(t *testing.T) {
	err := scenario.SaveCustomProfile(t.TempDir(), scenario.DeviceProfile{
		Role: "office-access", DeviceType: "switch", Vendor: "cisco", Model: "Catalyst 9300-48P",
		Platform: "Cisco IOS XE", SysObjectID: strings.Repeat("1.", 500),
	})
	if !errors.Is(err, scenario.ErrInvalidProfile) {
		t.Fatalf("SaveCustomProfile() error = %v, want ErrInvalidProfile", err)
	}
	details := capturedProfileSaveFailure(err, "office-access").Details
	if len(details) != 1 || details[0].Reason != "sysObjectId is too long" {
		t.Errorf("details = %+v, want only what is wrong", details)
	}
}

func TestWalkImportRejectsInvalidAndResumesExistingReview(t *testing.T) {
	server := walkProfileTestServer(t)
	for index, request := range []walkImportRequest{
		{Name: "../escape.walk", Content: capturedProfileFixture},
		{Name: "empty.walk", Content: "not a walk"},
		{Name: "duplicate.walk", Content: capturedProfileFixture},
		{Name: "duplicate.walk", Content: capturedProfileFixture},
		{Name: "duplicate.walk", Content: strings.Replace(
			capturedProfileFixture, "Cisco IOS XE Software", "Different platform", 1,
		)},
	} {
		body, err := json.Marshal(request)
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}
		recorder := httptest.NewRecorder()
		admitted(server.handleWalkImport)(
			recorder,
			httptest.NewRequest(http.MethodPost, "/api/v1/walk/import", bytes.NewReader(body)),
		)
		statuses := []int{
			http.StatusBadRequest, http.StatusBadRequest, http.StatusOK, http.StatusOK,
			http.StatusConflict,
		}
		want := statuses[index]
		if recorder.Code != want {
			t.Errorf(
				"request %d status = %d, want %d; body=%s",
				index,
				recorder.Code,
				want,
				recorder.Body.String(),
			)
		}
	}
}

func TestWalkProfileRoutesCarryBoundedAuthoringPolicy(t *testing.T) {
	routes := fetchRouteManifest(t)
	importRoute := routes["/api/v1/walk/import"]
	if !importRoute.CSRF || !importRoute.RateLimited ||
		importRoute.MaxBodyBytes != MaxWalkImportBodySize {
		t.Fatalf("walk import policy = %+v", importRoute)
	}
	captureRoute := routes["/api/v1/walk/capture-profile"]
	if !captureRoute.CSRF ||
		!captureRoute.RateLimited ||
		captureRoute.Scope != "" {
		t.Fatalf("walk capture policy = %+v", captureRoute)
	}
}

func TestWalkImportEnvelopeAllowsWorstCaseJSONEscaping(t *testing.T) {
	if MaxWalkImportBodySize < MaxWalkImportSize*6 {
		t.Fatalf("body cap %d cannot hold worst-case escaped walk", MaxWalkImportBodySize)
	}
}
