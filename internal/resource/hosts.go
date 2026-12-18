package resource

import (
	"io/fs"
	"net/url"
	"strconv"
	"strings"
)

// CanonicalURL accepts only the public HTTPS Git endpoints. Namespace and
// project names are literal, so URL decoding cannot alter their boundaries.
func CanonicalURL(raw string) (string, error) {
	s, ok := strings.CutPrefix(strings.TrimSuffix(raw, ".git"), "https://")
	host, path, pair := strings.Cut(s, "/")
	parts := strings.Split(path, "/")
	if !ok || !pair || len(parts) < 2 || len(parts) > 16 {
		return "", ErrVersion
	}
	switch host {
	case "github.com", "opendev.org":
		if len(parts) != 2 {
			return "", ErrVersion
		}
	case "gitlab.com", "android.googlesource.com":
	default:
		return "", ErrVersion
	}
	for _, p := range parts {
		if !idPattern.MatchString(p) || strings.HasSuffix(p, ".git") {
			return "", ErrVersion
		}
	}
	return "https://" + s, nil
}

func fetchURL(raw string) string {
	if strings.HasPrefix(raw, "https://android.googlesource.com/") || strings.HasPrefix(raw, "https://opendev.org/") {
		return raw
	}
	return raw + ".git"
}

// SourceURL returns a browser permalink to a fixed commit. Line zero links
// the whole file. Invalid inputs never produce a clickable URL.
func SourceURL(raw, commit, path string, line int) string {
	base, err := CanonicalURL(raw)
	if err != nil || !shaPattern.MatchString(commit) || !fs.ValidPath(path) || path == "." || strings.ContainsAny(path, "\\\x00") || line < 0 {
		return ""
	}
	route, anchor := "/blob/", "#L"
	switch strings.Split(base, "/")[2] {
	case "gitlab.com":
		route = "/-/blob/"
	case "opendev.org":
		route = "/src/commit/"
	case "android.googlesource.com":
		route, anchor = "/+/", "#"
	}
	suffix := ""
	if line > 0 {
		suffix = anchor + strconv.Itoa(line)
	}
	return base + route + commit + "/" + (&url.URL{Path: path}).EscapedPath() + suffix
}
