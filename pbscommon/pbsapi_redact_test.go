package pbscommon

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The debug dump of a request must not show any credential. setAuth uses
// Header.Set, which stores the CSRF header as "Csrfpreventiontoken"; the
// redaction once compared against "CSRFPreventionToken" and let it through.
func TestRedactedHeadersHidesTicketCredentials(t *testing.T) {
	pbs := &PBSClient{Ticket: "PBS:u@pbs:SECRETTICKET", CSRFToken: "SECRETCSRF"}
	req, err := http.NewRequest("GET", "https://pbs.example/api2/json/version", nil)
	if err != nil {
		t.Fatal(err)
	}
	pbs.setAuth(req)
	req.Header.Set("Content-Type", "application/json")

	dump := fmt.Sprintf("%+v", redactedHeaders(req.Header))
	for _, secret := range []string{"SECRETTICKET", "SECRETCSRF"} {
		if strings.Contains(dump, secret) {
			t.Fatalf("debug headers show %q: %s", secret, dump)
		}
	}
	if !strings.Contains(dump, "application/json") {
		t.Fatalf("other headers must stay readable: %s", dump)
	}
}

func TestRedactedHeadersHidesAPISecret(t *testing.T) {
	pbs := &PBSClient{AuthID: "u@pbs!tok", Secret: "SECRETAPI"}
	req, err := http.NewRequest("GET", "https://pbs.example/api2/json/version", nil)
	if err != nil {
		t.Fatal(err)
	}
	pbs.setAuth(req)
	if dump := fmt.Sprintf("%+v", redactedHeaders(req.Header)); strings.Contains(dump, "SECRETAPI") {
		t.Fatalf("debug headers show the API secret: %s", dump)
	}
}

// Headers added by hand in any spelling are masked too.
func TestRedactedHeadersAnySpelling(t *testing.T) {
	h := http.Header{"CSRFPreventionToken": {"SECRETCSRF"}, "cookie": {"PBSAuthCookie=SECRETTICKET"}}
	dump := fmt.Sprintf("%+v", redactedHeaders(h))
	if strings.Contains(dump, "SECRETCSRF") || strings.Contains(dump, "SECRETTICKET") {
		t.Fatalf("debug headers show a credential: %s", dump)
	}
}

// The login response body carries the ticket and the CSRF token; both are
// masked and the rest stays readable.
func TestRedactBodyHidesLoginResponse(t *testing.T) {
	body := `{"data":{"ticket":"PBS:u@pbs:SECRETTICKET","CSRFPreventionToken":"SECRETCSRF","username":"u@pbs"}}`
	got := redactBody(body)
	if strings.Contains(got, "SECRETTICKET") || strings.Contains(got, "SECRETCSRF") {
		t.Fatalf("login body shows a credential: %s", got)
	}
	if !strings.Contains(got, "u@pbs") || !strings.Contains(got, `"username"`) {
		t.Fatalf("other fields must stay readable: %s", got)
	}
}

// A ticket login that fails after PBS answered must not put the credentials in
// the error text.
func TestObtainTicketErrorHidesCredentials(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"ticket":"","CSRFPreventionToken":"SECRETCSRF","note":"visible"}}`))
	}))
	defer srv.Close()
	pbs := &PBSClient{BaseURL: srv.URL, Username: "u@pbs", Password: "pw"}
	err := pbs.ObtainTicket()
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), "SECRETCSRF") || !strings.Contains(err.Error(), "visible") {
		t.Fatalf("error text wrong: %v", err)
	}
}

// The hand-written upgrade request is masked as well.
func TestRedactRequestHidesTicketCredentials(t *testing.T) {
	pbs := &PBSClient{Ticket: "PBS:u@pbs:SECRETTICKET", CSRFToken: "SECRETCSRF"}
	raw := "GET /api2/json/backup HTTP/1.1\r\n" + strings.Join(pbs.authHeaderLines(), "\r\n") + "\r\n\r\n"
	got := pbs.redactRequest(raw)
	if strings.Contains(got, "SECRETTICKET") || strings.Contains(got, "SECRETCSRF") {
		t.Fatalf("upgrade request dump shows a credential: %s", got)
	}
}
