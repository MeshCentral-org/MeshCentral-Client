package meshcentral

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg" // logos may be either
	_ "image/png"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Branding is what a server's administrator set for the web UI in its
// config.json, empty where it's MeshCentral's own.
type Branding struct {
	Title string // title
	Logo  []byte // titlePicture, a PNG or JPEG usually 450x66
	Icon  []byte // pwaLogo, the same but square
	// Headers are the colors, #rrggbb, its style sheets give the web UI's
	// header, which the logo is made for: light mode's, then dark's if another.
	Headers []string
}

// Limits on a branding image, it's decoded and kept in memory.
const (
	brandingMaxBytes  = 4 << 20
	brandingMaxPixels = 2048 * 2048
)

// stockImages are the SHA-256 of the images MeshCentral sends when none is
// set: public/images/logoback.png and public/android-chrome-512x512.png.
var stockImages = map[string]bool{
	"c57424d3d966173250255a250bc425606edf07c93eb73715b4d131713c17506c": true,
	"b1b1daabda519f039f2fcce2c4ca9a23f664c6b8b825beb631752a1c3118ce6a": true,
}

// FetchBranding reads the branding of a server, host and domain path as in a
// profile. The web UI's login page needs it, so it takes no login. An error
// means the server couldn't be asked, not that it has none.
func FetchBranding(ctx context.Context, server string, insecure bool) (Branding, error) {
	tr := &http.Transport{
		Proxy:           http.ProxyFromEnvironment,
		TLSClientConfig: &tls.Config{InsecureSkipVerify: insecure},
	}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: 30 * time.Second}
	// get returns nil for what the server doesn't have.
	get := func(file string) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+strings.TrimSuffix(server, "/")+"/"+file, nil)
		if err != nil {
			return nil, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 500 {
			return nil, fmt.Errorf("%s: %s", file, resp.Status)
		}
		if resp.StatusCode != http.StatusOK {
			return nil, nil
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, brandingMaxBytes+1))
		if len(b) > brandingMaxBytes {
			return nil, nil
		}
		return b, err
	}
	picture := func(file string) ([]byte, error) {
		b, err := get(file)
		sum := sha256.Sum256(b)
		if err != nil || stockImages[hex.EncodeToString(sum[:])] {
			return nil, err
		}
		// Not an image where a proxy answers with a page of its own.
		if c, _, err := image.DecodeConfig(bytes.NewReader(b)); err != nil || c.Width < 1 || c.Height < 1 || c.Width*c.Height > brandingMaxPixels {
			return nil, nil
		}
		return b, nil
	}

	var br Branding
	manifest, err := get("manifest.json")
	if err != nil {
		return Branding{}, err
	}
	// A fixed file before MeshCentral 1.1.31, always with the default name.
	var m struct{ Name string }
	if json.Unmarshal(manifest, &m) == nil && m.Name != "MeshCentral" {
		br.Title = strings.Join(strings.Fields(m.Name), " ")
	}
	if br.Logo, err = picture("logo.png"); err != nil {
		return Branding{}, err
	}
	if br.Icon, err = picture("pwalogo.png"); err != nil {
		return Branding{}, err
	}
	// Loaded in this order after MeshCentral's own, on a stock server the
	// first is empty and the second isn't there.
	var css []byte
	for _, file := range []string{"styles/custom.css", "styles/theme.css"} {
		b, err := get(file)
		if err != nil {
			return Branding{}, err
		}
		css = append(append(css, b...), '\n')
	}
	br.Headers = headerColors(string(css))
	return br, nil
}

var (
	cssComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	cssURL     = regexp.MustCompile(`url\([^)]*\)`)
	cssVar     = regexp.MustCompile(`var\(\s*(--[\w-]+)\s*(?:,([^()]*))?\)`)
	cssColor   = regexp.MustCompile(`#([0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{3})\b|rgba?\(\s*(\d+)[\s,]+(\d+)[\s,]+(\d+)\s*(?:[,/]\s*([\d.]+%?)\s*)?\)`)
	cssRoot    = regexp.MustCompile(`^(?::root|html|body)?(?:\[data-bs-theme=["']?(light|dark)["']?\])?$`)
	cssNarrow  = regexp.MustCompile(`^@media.*(?:max-width|print)`)
)

// headerColors finds the background css gives #masthead, the web UI's
// header, in light and dark mode. Themes set it directly or by variables on
// the root. Not a CSS engine: the last rule wins, and what isn't a color it
// knows is skipped.
func headerColors(css string) []string {
	type rule struct{ selector, body string }
	var rules []rule
	var open []string // the blocks around, by selector or at-rule
	start, skip := 0, 0
	css = cssComment.ReplaceAllString(css, "")
	for i, c := range css {
		switch c {
		case ';':
			if len(open) == 0 { // @import and such
				start = i + 1
			}
		case '{':
			open = append(open, strings.TrimSpace(css[start:i]))
			if cssNarrow.MatchString(open[len(open)-1]) {
				skip++
			}
			start = i + 1
		case '}':
			if len(open) > 0 {
				sel := open[len(open)-1]
				open = open[:len(open)-1]
				if cssNarrow.MatchString(sel) {
					skip--
				} else if skip == 0 {
					rules = append(rules, rule{sel, css[start:i]})
				}
			}
			start = i + 1
		}
	}

	var colors []string
	for _, mode := range []string{"light", "dark"} {
		vars := map[string]string{"--bs-primary": "#0d6efd"} // Bootstrap's, themes build on it
		var backgrounds []string
		// The mode's own variables go over the root's, wherever they are.
		for _, own := range []bool{false, true} {
			for _, r := range rules {
				for sel := range strings.SplitSeq(r.selector, ",") {
					sel = strings.TrimSpace(sel)
					m := cssRoot.FindStringSubmatch(sel)
					root := sel != "" && m != nil && (m[1] != "") == own && (!own || m[1] == mode)
					if !root && (own || sel != "#masthead") {
						continue
					}
					for decl := range strings.SplitSeq(r.body, ";") {
						name, value, _ := strings.Cut(decl, ":")
						name, value = strings.TrimSpace(name), strings.TrimSpace(value)
						switch {
						case root && strings.HasPrefix(name, "--") && len(value) < 256:
							vars[name] = value
						case !root && (name == "background" || name == "background-color" || name == "background-image"):
							backgrounds = append(backgrounds, value)
						}
					}
				}
			}
		}
		color := ""
		for _, v := range backgrounds {
			// Bounded, variables may refer to each other in circles.
			for n := 0; n < 8 && len(v) < 1024 && strings.Contains(v, "var("); n++ {
				v = cssVar.ReplaceAllStringFunc(v, func(ref string) string {
					m := cssVar.FindStringSubmatch(ref)
					return cmp.Or(vars[m[1]], m[2])
				})
			}
			if c := parseColor(cssURL.ReplaceAllString(v, "")); c != "" {
				color = c
			}
		}
		if color != "" && !slices.Contains(colors, color) {
			colors = append(colors, color)
		}
	}
	return colors
}

// parseColor is the first color in v as #rrggbb, a gradient's where it
// starts, "" without one or when it's mostly transparent.
func parseColor(v string) string {
	m := cssColor.FindStringSubmatch(v)
	if m == nil {
		return ""
	}
	alpha := 1.0
	var out string
	if h := strings.ToLower(m[1]); h != "" {
		if len(h) == 3 {
			h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		}
		if len(h) == 8 {
			a, _ := strconv.ParseUint(h[6:], 16, 8)
			alpha = float64(a) / 0xff
		}
		out = "#" + h[:6]
	} else {
		out = "#"
		for _, s := range m[2:5] {
			n, _ := strconv.Atoi(s)
			out += fmt.Sprintf("%02x", min(max(n, 0), 0xff))
		}
		if m[5] != "" {
			alpha, _ = strconv.ParseFloat(strings.TrimSuffix(m[5], "%"), 64)
			if strings.HasSuffix(m[5], "%") {
				alpha /= 100
			}
		}
	}
	if alpha < 0.5 {
		return ""
	}
	return out
}
