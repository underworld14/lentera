package main

// New file: the closest tests, in main_test.go, check the allowlist with an
// httptest target. The mock needs its own seed file and a CA, so its tests
// have their own setup.

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testSeed = `{
 "issues": [
  {"id": "a", "title": "Write docs", "estimate": 3},
  {"id": "b", "title": "Add tests", "estimate": 1},
  {"id": "c", "title": "Fix bug", "estimate": 3}
 ],
 "users": [{"id": "u1", "role": "Dev", "user": {"name": "Zed"}}, {"id": "u2", "role": "Ops", "user": {"name": "Ann"}}]
}`

// mockClient starts the proxy with the mock for api.test and gives a client
// that goes through the proxy and trusts the CA of the mock.
func mockClient(t *testing.T) *http.Client {
	t.Helper()
	dir := t.TempDir()
	if err := genTLS(dir, "api.test"); err != nil {
		t.Fatal(err)
	}
	seed := filepath.Join(dir, "seed.json")
	if err := os.WriteFile(seed, []byte(testSeed), 0o644); err != nil {
		t.Fatal(err)
	}
	p := newProxy("example.com", "443")
	m, err := newLearnHTTP("api.test", seed, dir)
	if err != nil {
		t.Fatal(err)
	}
	p.mock = m
	srv := httptest.NewServer(p)
	t.Cleanup(srv.Close)

	ca, err := os.ReadFile(filepath.Join(dir, "ca.crt"))
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(ca)
	pu, _ := url.Parse(srv.URL)
	return &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(pu), TLSClientConfig: &tls.Config{RootCAs: pool}}}
}

func call(t *testing.T, c *http.Client, method, path, key, body string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, "https://api.test"+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if key != "" {
		req.Header.Set("X-API-Key", key)
	}
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(data)
}

func TestMockAnswersLikeTheLearnHTTPAPI(t *testing.T) {
	c := mockClient(t)
	const api = "/v1/courses_rest_api/learn-http"
	for _, tc := range []struct {
		method, path, body string
		status             int
		want               string
	}{
		{"GET", api + "/issues?limit=1", "", 200, `[{"estimate":3,"id":"a","title":"Write docs"}]`},
		{"GET", api + "/issues?sort=estimate", "", 200, `[{"estimate":1,"id":"b","title":"Add tests"},{"estimate":3,"id":"a","title":"Write docs"},{"estimate":3,"id":"c","title":"Fix bug"}]`},
		{"GET", api + "/issues?sort=estimate&limit=1", "", 200, `[{"estimate":1,"id":"b","title":"Add tests"}]`},
		{"GET", api + "/users?sort=user", "", 200, `[{"id":"u2","role":"Ops","user":{"name":"Ann"}},{"id":"u1","role":"Dev","user":{"name":"Zed"}}]`},
		{"GET", api + "/issues?limit=x", "", 400, `{"error":"limit isn't a number"}`},
		{"GET", api + "/issues?sort=name", "", 400, `{"error":"can't sort by the provided key"}`},
		{"GET", api + "/issues/b", "", 200, `{"estimate":1,"id":"b","title":"Add tests"}`},
		{"GET", api + "/issues/zzz", "", 404, `{"error":"resource not found"}`},
		{"GET", api + "/locations", "", 404, `{"error":"resource not found"}`},
		{"GET", api + "/issues/", "", 404, "404 page not found\n"},
		{"GET", "/v1/wrong-path", "", 404, "404 page not found\n"},
		{"PUT", api + "/issues", `{}`, 405, "Method Not Allowed\n"},
		{"POST", api + "/issues", `not json`, 400, `{"error":"couldn't decode parameters"}`},
	} {
		status, body := call(t, c, tc.method, tc.path, "", tc.body)
		if status != tc.status || body != tc.want {
			t.Errorf("%s %s: got %d %s, want %d %s", tc.method, tc.path, status, body, tc.status, tc.want)
		}
	}
}

func TestMockKeepsTheChangesOfEachAPIKey(t *testing.T) {
	c := mockClient(t)
	const issues = "/v1/courses_rest_api/learn-http/issues"

	// A new item gets the id for the list length: 3 here.
	// A nested object keeps the key order of the request, as in the API.
	if status, body := call(t, c, "POST", issues, "k1", `{"title":"New","meta":{"z":1, "a":2}}`); status != 200 || body != `{"id":"`+idFor(3)+`","meta":{"z":1,"a":2},"title":"New"}` {
		t.Fatalf("POST: got %d %s", status, body)
	}
	if status, body := call(t, c, "PUT", issues+"/a", "k1", `{"id":"other","title":"Changed"}`); status != 200 || body != `{"id":"a","title":"Changed"}` {
		t.Fatalf("PUT: got %d %s", status, body)
	}
	if status, body := call(t, c, "DELETE", issues+"/b", "k1", ""); status != 200 || body != `{}` {
		t.Fatalf("DELETE: got %d %s", status, body)
	}

	var got []map[string]any
	_, body := call(t, c, "GET", issues, "k1", "")
	_ = json.Unmarshal([]byte(body), &got)
	if len(got) != 3 || got[0]["title"] != "Changed" || got[1]["id"] != "c" || got[2]["title"] != "New" {
		t.Errorf("k1 list: %s", body)
	}
	// Another key still sees the seed data.
	if _, body := call(t, c, "GET", issues+"/b", "k2", ""); !strings.Contains(body, "Add tests") {
		t.Errorf("k2 lost item b: %s", body)
	}
}

// The seed data of the lessons has the ids for 0 to 9, and the expected
// output of a lesson that creates a user has the id for 10.
func TestIDForMatchesTheIDsOfTheLessons(t *testing.T) {
	for n, want := range map[int]string{
		0:  "0194fdc2-fa2f-4cc0-81d3-ff12045b73c8",
		1:  "52fdfc07-2182-454f-963f-5f0f9a621d72",
		10: "83472eda-6eb4-4590-aaee-b7f09e757ba9",
	} {
		if got := idFor(n); got != want {
			t.Errorf("idFor(%d) = %s, want %s", n, got, want)
		}
	}
}
