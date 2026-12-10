package common

import (
	"net/url"
	"strings"
)

// NormalizeRepoInfo canonicalizes a repository slug and repository URL using
// the same rules for both thread uploads and memory sync/filtering.
func NormalizeRepoInfo(repo string, repoURL string) (string, string) {
	repo = strings.TrimSpace(repo)
	repoURL = strings.TrimSpace(repoURL)
	if parsedRepo, parsedRepoURL := RepoInfoFromRepositoryURL(repoURL); parsedRepo != "" || parsedRepoURL != "" {
		if parsedRepo != "" {
			repo = parsedRepo
		}
		repoURL = parsedRepoURL
	} else {
		repoURL = CleanRepoURL(repoURL)
	}
	if repo != "" {
		if parsedRepo, parsedRepoURL := RepoInfoFromRepositoryURL(repo); parsedRepo != "" {
			repo = parsedRepo
			if repoURL == "" {
				repoURL = parsedRepoURL
			}
		} else if valid := ValidRepoPath(repo); valid != "" {
			repo = valid
		}
	}
	return repo, repoURL
}

// NormalizeRepoFilter normalizes a user-supplied repo filter or constraint
// (such as "https://github.com/owner/repo.git", "git@github.com:owner/repo.git",
// or "owner/repo") into a canonical lowercase comparison key.
func NormalizeRepoFilter(value string) string {
	repo, _ := NormalizeRepoInfo(value, "")
	if repo != "" {
		return strings.ToLower(repo)
	}
	trimmed := strings.TrimSpace(value)
	trimmed = strings.TrimSuffix(trimmed, ".git")
	return strings.ToLower(strings.Trim(trimmed, "/"))
}

func RepoMatches(filter, repo, repoURL string) bool {
	if strings.TrimSpace(filter) == "" {
		return true
	}
	if NormalizeRepoFilter(filter) != strings.ToLower(repo) {
		return false
	}
	_, required := RepoInfoFromRepositoryURL(filter)
	return required == "" || repoAddress(required) == repoAddress(repoURL)
}

func AppendRepoFilter(clauses []string, args []any, filter string) ([]string, []any) {
	if strings.TrimSpace(filter) == "" {
		return clauses, args
	}
	clauses = append(clauses, "LOWER(repo) = ?")
	args = append(args, NormalizeRepoFilter(filter))
	if _, required := RepoInfoFromRepositoryURL(filter); required != "" {
		address := repoAddress(required)
		clauses = append(clauses, "LOWER(repo_url) IN (?, ?)")
		args = append(args, "http://"+address, "https://"+address)
	}
	return clauses, args
}

func repoAddress(raw string) string {
	return strings.TrimPrefix(strings.TrimPrefix(strings.ToLower(raw), "https://"), "http://")
}

func RepoInfoFromRepositoryURL(raw string) (string, string) {
	value := cleanGitRemoteURL(raw)
	if value == "" {
		return "", ""
	}
	if !strings.Contains(value, "://") {
		return repoInfoFromSCPRepositoryURL(value)
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return "", ""
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" && parsed.Scheme != "ssh" && parsed.Scheme != "git" {
		return "", ""
	}
	host := parsed.Hostname()
	repo := ValidRepoPath(parsed.Path)
	if host == "" || repo == "" {
		return "", ""
	}
	if parsed.Scheme == "http" || parsed.Scheme == "https" {
		return repo, CleanRepoURL(parsed.Scheme + "://" + hostWithPort(parsed) + "/" + repo)
	}
	return repo, "https://" + hostWithPort(parsed) + "/" + repo
}

func repoInfoFromSCPRepositoryURL(value string) (string, string) {
	index := strings.Index(value, ":")
	if index <= 0 || strings.Contains(value[:index], "/") {
		return "", ""
	}
	host := value[:index]
	if at := strings.LastIndex(host, "@"); at >= 0 {
		host = host[at+1:]
	}
	repo := ValidRepoPath(value[index+1:])
	if host == "" || repo == "" {
		return "", ""
	}
	return repo, "https://" + host + "/" + repo
}

func cleanGitRemoteURL(raw string) string {
	value := strings.Trim(strings.TrimSpace(raw), "/")
	return strings.TrimSuffix(value, ".git")
}

func hostWithPort(parsed *url.URL) string {
	if parsed.Port() == "" {
		return parsed.Hostname()
	}
	return parsed.Hostname() + ":" + parsed.Port()
}

func CleanRepoURL(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
		return ""
	}
	repo := ValidRepoPath(parsed.Path)
	if repo == "" {
		return ""
	}
	return parsed.Scheme + "://" + hostWithPort(parsed) + "/" + repo
}

func ValidRepoPath(raw string) string {
	p := strings.Trim(strings.TrimSpace(raw), "/")
	p = strings.TrimSuffix(p, ".git")
	parts := strings.Split(p, "/")
	if len(parts) < 2 {
		return ""
	}
	for _, part := range parts {
		if !validRepoPathSegment(part) {
			return ""
		}
	}
	return strings.Join(parts, "/")
}

func validRepoPathSegment(value string) bool {
	if value == "" || value == "." || value == ".." {
		return false
	}
	for _, char := range value {
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '_' || char == '.' || char == '-' {
			continue
		}
		return false
	}
	return true
}
