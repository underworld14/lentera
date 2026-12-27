package main

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"log"
	"math/big"
	mathrand "math/rand"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// learnHTTPPrefix is the path of the API that the HTTP clients lessons call.
const learnHTTPPrefix = "/v1/courses_rest_api/learn-http/"

// maxKeys caps the stores in memory (about 30 KB each). The proxy has 64 MB,
// and each run of a lesson makes a new API key.
const maxKeys = 500

// learnHTTP is the mock of the API of the HTTP clients lessons (LEN-084). The
// proxy answers its host itself, so the lessons need no internet. It copies
// the behavior of the API that the lessons were written for: each API key
// (X-API-Key, or none) has its own copy of the seed data, a new item gets the
// id of the list length, and the errors have the same status and body.
type learnHTTP struct {
	host  string
	seed  map[string]json.RawMessage
	conns chan net.Conn

	mu     sync.Mutex
	stores map[string]map[string][]item
}

// item is one object of a list. The API sorts the top-level keys but keeps
// each value as it was sent, so a nested object keeps its key order.
type item map[string]json.RawMessage

// newLearnHTTP reads the seed data ({"users": [...], ...}) and the TLS key
// pair, and starts the HTTPS server that CONNECT tunnels to the host go to.
func newLearnHTTP(host, seedFile, tlsDir string) (*learnHTTP, error) {
	data, err := os.ReadFile(seedFile)
	if err != nil {
		return nil, err
	}
	m := &learnHTTP{host: normalHost(host), conns: make(chan net.Conn), stores: map[string]map[string][]item{}}
	if err := json.Unmarshal(data, &m.seed); err != nil {
		return nil, fmt.Errorf("%s: %w", seedFile, err)
	}
	pair, err := tls.LoadX509KeyPair(filepath.Join(tlsDir, "tls.crt"), filepath.Join(tlsDir, "tls.key"))
	if err != nil {
		return nil, err
	}
	srv := &http.Server{Handler: m, ReadHeaderTimeout: 10 * time.Second}
	ln := tls.NewListener(connListener(m.conns), &tls.Config{Certificates: []tls.Certificate{pair}})
	go func() { log.Fatal(srv.Serve(ln)) }()
	return m, nil
}

// serves tells if the proxy answers a request for hostport with the mock.
func (m *learnHTTP) serves(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	return err == nil && m != nil && normalHost(host) == m.host
}

// tunnel takes over a CONNECT connection and gives it to the HTTPS server.
func (m *learnHTTP) tunnel(w http.ResponseWriter) {
	conn, buf, err := http.NewResponseController(w).Hijack()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_ = conn.SetDeadline(time.Now().Add(tunnelTime))
	if _, err := conn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
		conn.Close()
		return
	}
	// The client can send the TLS hello right after CONNECT; buf has it.
	m.conns <- &bufConn{Conn: conn, r: buf.Reader}
}

func (m *learnHTTP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	rest, ok := strings.CutPrefix(r.URL.Path, learnHTTPPrefix)
	if !ok {
		http.NotFound(w, r)
		return
	}
	resource, id, hasID := strings.Cut(rest, "/")
	if hasID && (id == "" || strings.Contains(id, "/")) {
		http.NotFound(w, r)
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	store := m.store(r.Header.Get("X-API-Key"))
	items, ok := store[resource]
	if !ok {
		writeError(w, http.StatusNotFound, "resource not found")
		return
	}

	switch {
	case !hasID && r.Method == http.MethodGet:
		list, status, msg := query(items, r)
		if status != http.StatusOK {
			writeError(w, status, msg)
			return
		}
		writeJSON(w, list)
	case !hasID && r.Method == http.MethodPost:
		it, ok := decodeItem(r)
		if !ok {
			writeError(w, http.StatusBadRequest, "couldn't decode parameters")
			return
		}
		it["id"] = jsonString(idFor(len(items)))
		store[resource] = append(items, it)
		writeJSON(w, it)
	case hasID && r.Method == http.MethodGet:
		if i := indexOf(items, id); i >= 0 {
			writeJSON(w, items[i])
			return
		}
		writeError(w, http.StatusNotFound, "resource not found")
	case hasID && r.Method == http.MethodPut:
		it, ok := decodeItem(r)
		if !ok {
			writeError(w, http.StatusBadRequest, "couldn't decode parameters")
			return
		}
		it["id"] = jsonString(id)
		// An unknown id is answered but not stored.
		if i := indexOf(items, id); i >= 0 {
			items[i] = it
		}
		writeJSON(w, it)
	case hasID && r.Method == http.MethodDelete:
		if i := indexOf(items, id); i >= 0 {
			store[resource] = append(items[:i:i], items[i+1:]...)
		}
		writeJSON(w, map[string]any{})
	default:
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
	}
}

// store gives the data of one API key and makes it from the seed on the
// first request. The caller holds m.mu.
func (m *learnHTTP) store(key string) map[string][]item {
	if s, ok := m.stores[key]; ok {
		return s
	}
	if len(m.stores) >= maxKeys {
		m.stores = map[string]map[string][]item{}
	}
	s := map[string][]item{}
	for name, raw := range m.seed {
		var items []item
		_ = json.Unmarshal(raw, &items)
		s[name] = items
	}
	m.stores[key] = s
	return s
}

// query applies sort and then limit, as the API does.
func query(items []item, r *http.Request) ([]item, int, string) {
	list := append([]item{}, items...)
	q := r.URL.Query()
	if key := q.Get("sort"); key != "" {
		type entry struct {
			it  item
			key any
		}
		entries := make([]entry, len(list))
		for i, it := range list {
			raw, ok := it[key]
			if !ok {
				return nil, http.StatusBadRequest, "can't sort by the provided key"
			}
			entries[i].it = it
			_ = json.Unmarshal(raw, &entries[i].key)
		}
		sort.SliceStable(entries, func(i, j int) bool { return less(entries[i].key, entries[j].key) })
		for i, e := range entries {
			list[i] = e.it
		}
	}
	if values, ok := q["limit"]; ok {
		n, err := strconv.Atoi(values[0])
		if err != nil {
			return nil, http.StatusBadRequest, "limit isn't a number"
		}
		if n < 0 {
			return nil, http.StatusInternalServerError, "limit can't be negative"
		}
		list = list[:min(n, len(list))]
	}
	return list, http.StatusOK, ""
}

// less orders numbers, strings and booleans (false first). An object, such
// as the user of a user, sorts by its name.
func less(a, b any) bool {
	switch x := a.(type) {
	case float64:
		if y, ok := b.(float64); ok {
			return x < y
		}
	case string:
		if y, ok := b.(string); ok {
			return x < y
		}
	case bool:
		if y, ok := b.(bool); ok {
			return !x && y
		}
	case map[string]any:
		if y, ok := b.(map[string]any); ok {
			return fmt.Sprint(x["name"]) < fmt.Sprint(y["name"])
		}
	}
	return fmt.Sprint(a) < fmt.Sprint(b)
}

// idFor gives the id of the n-th item of a list: the first random UUID of a
// math/rand source with seed n. The seed data has the ids for 0 to 9, so the
// ids of new items match the expected output of the lessons.
func idFor(n int) string {
	var b [16]byte
	_, _ = mathrand.New(mathrand.NewSource(int64(n))).Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func indexOf(items []item, id string) int {
	for i, it := range items {
		var got string
		if json.Unmarshal(it["id"], &got) == nil && got == id {
			return i
		}
	}
	return -1
}

func decodeItem(r *http.Request) (item, bool) {
	var it item
	if err := json.NewDecoder(r.Body).Decode(&it); err != nil || it == nil {
		return nil, false
	}
	return it, true
}

func jsonString(s string) json.RawMessage {
	data, _ := json.Marshal(s)
	return data
}

func writeJSON(w http.ResponseWriter, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(data)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	data, _ := json.Marshal(map[string]string{"error": msg})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

// connListener is a listener that accepts the connections of a channel.
type connListener chan net.Conn

func (l connListener) Accept() (net.Conn, error) { return <-l, nil }
func (l connListener) Close() error              { return nil }
func (l connListener) Addr() net.Addr            { return &net.TCPAddr{} }

// bufConn reads the bytes that the CONNECT reader has kept first.
type bufConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufConn) Read(p []byte) (int, error) { return c.r.Read(p) }

// genTLS makes a CA and a certificate for host, signed by the CA, in dir:
// ca.crt, tls.crt and tls.key. The CA key is not kept, so no other
// certificate can be made with this CA. The image build runs it once and
// adds ca.crt to the trusted CAs.
func genTLS(dir, host string) error {
	caKey, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		return err
	}
	now := time.Now().Add(-time.Hour)
	ca := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "Lentera sandbox CA"},
		NotBefore:             now,
		NotAfter:              now.AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLenZero:        true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		return err
	}
	caCert, err := x509.ParseCertificate(caDER)
	if err != nil {
		return err
	}
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		return err
	}
	leaf := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: host},
		DNSNames:     []string{host},
		NotBefore:    now,
		NotAfter:     now.AddDate(10, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, caCert, &key.PublicKey, caKey)
	if err != nil {
		return err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	files := []struct {
		name, kind string
		der        []byte
		mode       os.FileMode
	}{
		{"ca.crt", "CERTIFICATE", caDER, 0o644},
		{"tls.crt", "CERTIFICATE", leafDER, 0o644},
		{"tls.key", "PRIVATE KEY", keyDER, 0o600},
	}
	for _, f := range files {
		data := pem.EncodeToMemory(&pem.Block{Type: f.kind, Bytes: f.der})
		if err := os.WriteFile(filepath.Join(dir, f.name), data, f.mode); err != nil {
			return err
		}
	}
	return nil
}
