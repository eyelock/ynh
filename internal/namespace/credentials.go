package namespace

import "strings"

// SplitCredentials returns a source URL without the credential in it, and the
// credential taken out, "" when it held none.
//
// In an https URL, or a host/org/repo shorthand, the whole userinfo is the
// credential: a token is often written alone, as the user name. In an SSH URL
// the user name is how the server is logged in to and is kept; only a password
// is taken out. The git@host:org/repo form and local paths are returned as is.
func SplitCredentials(url string) (clean, credential string) {
	if url == "" || strings.HasPrefix(url, "/") || strings.HasPrefix(url, ".") || strings.HasPrefix(url, "~") {
		return url, ""
	}

	if scheme, rest, ok := strings.Cut(url, "://"); ok {
		end := strings.IndexAny(rest, "/?#")
		if end < 0 {
			end = len(rest)
		}
		at := strings.LastIndex(rest[:end], "@")
		if at < 0 || strings.EqualFold(scheme, "file") {
			return url, ""
		}
		userinfo := rest[:at]
		if strings.EqualFold(scheme, "ssh") {
			user, password, ok := strings.Cut(userinfo, ":")
			if !ok {
				return url, ""
			}
			return scheme + "://" + user + rest[at:], password
		}
		return scheme + "://" + rest[at+1:], userinfo
	}

	// Shorthand. The host after "@" must look like one, which leaves
	// git@host:org/repo and name@registry alone.
	first, _, ok := strings.Cut(url, "/")
	at := strings.LastIndex(first, "@")
	if !ok || at < 0 || strings.HasPrefix(url, "git@") {
		return url, ""
	}
	host, port, _ := strings.Cut(first[at+1:], ":")
	if !strings.Contains(host, ".") || strings.Trim(port, "0123456789") != "" {
		return url, ""
	}
	return url[at+1:], first[:at]
}

// StripCredentials is SplitCredentials without the credential.
func StripCredentials(url string) string {
	clean, _ := SplitCredentials(url)
	return clean
}
