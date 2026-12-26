package meshcentral

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestFetchBranding(t *testing.T) {
	var logo bytes.Buffer
	png.Encode(&logo, image.NewNRGBA(image.Rect(0, 0, 45, 7)))
	files := map[string]string{}
	status := http.StatusNotFound // for what's not in files
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if b, ok := files[r.URL.Path]; ok {
			w.Write([]byte(b))
			return
		}
		w.WriteHeader(status)
	}))
	defer server.Close()
	host := strings.TrimPrefix(server.URL, "https://")
	fetch := func(path string) Branding {
		t.Helper()
		br, err := FetchBranding(context.Background(), host+path, true)
		if err != nil {
			t.Fatal(err)
		}
		return br
	}

	files["/tenant/manifest.json"] = `{"name":" Example\n IT "}`
	files["/tenant/logo.png"] = logo.String()
	files["/tenant/pwalogo.png"] = "<html>not here</html>"
	files["/tenant/styles/custom.css"] = "#masthead { background: #123 }"
	if br := fetch("/tenant"); br.Title != "Example IT" || !bytes.Equal(br.Logo, logo.Bytes()) || br.Icon != nil || !slices.Equal(br.Headers, []string{"#112233"}) {
		t.Errorf("branded: title %q, logo %d bytes, icon %d bytes, headers %v", br.Title, len(br.Logo), len(br.Icon), br.Headers)
	}
	files["/manifest.json"] = `{"name":"MeshCentral"}`
	if br := fetch(""); br.Title != "" || br.Logo != nil || br.Icon != nil || br.Headers != nil {
		t.Errorf("not branded: %+v", br)
	}
	files["/logo.png"] = strings.Repeat("x", brandingMaxBytes+1)
	if br := fetch(""); br.Logo != nil {
		t.Error("took an oversized logo")
	}

	// Failures are told from no branding, what's kept stays.
	status = http.StatusBadGateway
	if _, err := FetchBranding(context.Background(), host+"/down", true); err == nil {
		t.Error("no error from a failing server")
	}
	if _, err := FetchBranding(context.Background(), host, false); err == nil {
		t.Error("took an untrusted certificate")
	}
}

// The ways the themes around set the web UI's header.
func TestHeaderColors(t *testing.T) {
	for _, c := range []struct {
		name, css string
		want      []string
	}{
		{"none", ".masthead-title { background: #fff } #masthead::before { background: red }", nil},
		{"direct", "@import url(x.css); /* #masthead { background: #fff } */ #masthead{background-color:#ABC!important}", []string{"#aabbcc"}},
		{"rgb of a variable", ":root { --bg-rgb: 9, 9, 11 } #masthead, .masthead { background-color: rgba(var(--bg-rgb), 0.85) !important }", []string{"#09090b"}},
		{"by mode", `[data-bs-theme="dark"] { --bg: #111111 } :root, [data-bs-theme=light] { --bg: var(--surface); --surface: #fafafa }
			.x, #masthead { background: var(--bg); background-image: none }`, []string{"#fafafa", "#111111"}},
		{"gradient over Bootstrap's", "@media (min-width: 769px) { #masthead { background-image: url(../logo.png), linear-gradient(90deg, var(--bs-primary) 66%, #000) } }", []string{"#0d6efd"}},
		{"phones only", "@media (max-width: 768px) { #masthead { background: #fff } } .a { color: red }", nil},
		{"see-through", "#masthead { background: #223344 } #masthead { background: rgb(0 0 0 / 10%) }", []string{"#223344"}},
		{"fallback", "#masthead { background: var(--none, #010203) }", []string{"#010203"}},
		{"circles", ":root { --a: var(--b) var(--b); --b: var(--a) var(--a) } #masthead { background: var(--a) }", nil},
		{"broken", "}} #masthead { background: #fff", nil},
	} {
		if got := headerColors(c.css); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
