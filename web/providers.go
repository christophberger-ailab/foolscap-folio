package web

// providers.go — the hosts folio signs in to (see signin.go): where each
// one's device flow and API are, which scopes its token needs, how git
// sends the token, and how the user's repositories are listed.

import (
	"cmp"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/christophberger-ailab/foolscap-folio/internal/gitrepo"
)

// provider is a host folio signs in to.
type provider struct {
	key, name string
	// clientID is the client ID of folio's OAuth app with the host, which
	// the variable named by clientEnv overrides. A client ID is not a
	// secret: the device flow is designed for programs that cannot keep
	// one. With neither, folio offers no sign-in, and git uses the user's
	// own credentials.
	clientID, clientEnv string
	// base is where the sign-in endpoints are, which the variable named
	// by baseEnv, if any, overrides; api is where the API is, "" for the
	// base's own /api/v4, as GitLab has it.
	base, baseEnv, api string
	// devicePath and tokenPath are the device flow's two endpoints below
	// base, and scope is what the token is asked for.
	devicePath, tokenPath, scope string
	// refreshScope says the host wants the scope again when a token is
	// renewed.
	refreshScope bool
	// origin is where git sends the token, "" for base's own origin.
	origin string
	setGit func(origin, token string)
	user   func(p *provider, token string) (string, error)
	list   func(p *provider, token string) ([]repo, error)
}

func (p *provider) id() string {
	return cmp.Or(strings.TrimSpace(os.Getenv(p.clientEnv)), p.clientID)
}

func (p *provider) baseURL() string {
	if p.baseEnv != "" {
		if b := strings.TrimSpace(os.Getenv(p.baseEnv)); b != "" {
			return strings.TrimRight(b, "/")
		}
	}
	return p.base
}

func (p *provider) gitOrigin() string {
	return cmp.Or(p.origin, gitrepo.Origin(p.baseURL()))
}

func (p *provider) apiURL() string {
	return cmp.Or(p.api, p.baseURL()+"/api/v4")
}

// providers are the hosts in the order the clone form offers them.
var providers = []*provider{github, gitlab, microsoft}

// maxRepos is how many repositories a list offers at most.
const maxRepos = 1000

// github signs in to GitHub, whose OAuth tokens do not run out.
var github = &provider{
	key: "github", name: "GitHub",
	clientEnv: "FOLIO_GITHUB_CLIENT_ID",
	base:      "https://github.com", api: "https://api.github.com",
	devicePath: "/login/device/code", tokenPath: "/login/oauth/access_token", scope: "repo",
	origin: gitrepo.GitHubOrigin,
	setGit: gitrepo.SetToken,
	user: func(p *provider, token string) (string, error) {
		var u struct {
			Login string `json:"login"`
		}
		err := p.get(token, p.api+"/user", &u)
		return u.Login, err
	},
	// The user's own repositories, those they collaborate on, and their
	// organizations', the most recently changed first.
	list: func(p *provider, token string) ([]repo, error) {
		return pages(func(page int) ([]repo, error) {
			var batch []struct {
				Name string `json:"full_name"`
				URL  string `json:"clone_url"`
			}
			err := p.get(token, fmt.Sprintf("%s/user/repos?sort=updated&per_page=100&page=%d", p.api, page), &batch)
			rs := make([]repo, len(batch))
			for i, b := range batch {
				rs[i] = repo(b)
			}
			return rs, err
		})
	},
}

// gitlab signs in to gitlab.com, or to the GitLab FOLIO_GITLAB_URL names.
// Its tokens run out after two hours, and git sends them as the password
// of the user oauth2.
var gitlab = &provider{
	key: "gitlab", name: "GitLab",
	clientEnv: "FOLIO_GITLAB_CLIENT_ID",
	base:      "https://gitlab.com", baseEnv: "FOLIO_GITLAB_URL",
	devicePath: "/oauth/authorize_device", tokenPath: "/oauth/token",
	scope:  "read_repository write_repository read_api",
	setGit: func(origin, t string) { gitrepo.SetUserToken(origin, "oauth2", t) },
	user: func(p *provider, token string) (string, error) {
		var u struct {
			Username string `json:"username"`
		}
		err := p.get(token, p.apiURL()+"/user", &u)
		return u.Username, err
	},
	// The projects the user is a member of, the most recently active
	// first.
	list: func(p *provider, token string) ([]repo, error) {
		return pages(func(page int) ([]repo, error) {
			var batch []struct {
				Name string `json:"path_with_namespace"`
				URL  string `json:"http_url_to_repo"`
			}
			err := p.get(token, fmt.Sprintf("%s/projects?membership=true&simple=true&order_by=last_activity_at&per_page=100&page=%d", p.apiURL(), page), &batch)
			rs := make([]repo, len(batch))
			for i, b := range batch {
				rs[i] = repo(b)
			}
			return rs, err
		})
	},
}

// azureDevOpsResource is Azure DevOps' application ID in Entra ID, which
// a token for Azure DevOps is asked for by.
const azureDevOpsResource = "499b84ac-1321-427f-aa17-267ca6975798"

// azureProfiles and azureDevOps are where Azure DevOps' API is; tests
// point them elsewhere.
var (
	azureProfiles = "https://app.vssps.visualstudio.com"
	azureDevOps   = "https://dev.azure.com"
)

// microsoft signs in to Microsoft Entra ID with a work or school account,
// for Azure DevOps. Its tokens run out after about an hour, and git sends
// them as a bearer token.
var microsoft = &provider{
	key: "microsoft", name: "Microsoft",
	clientEnv:  "FOLIO_MICROSOFT_CLIENT_ID",
	base:       "https://login.microsoftonline.com/organizations",
	devicePath: "/oauth2/v2.0/devicecode", tokenPath: "/oauth2/v2.0/token",
	scope: azureDevOpsResource + "/.default offline_access", refreshScope: true,
	origin: "https://dev.azure.com/",
	setGit: gitrepo.SetBearerToken,
	user: func(p *provider, token string) (string, error) {
		me, err := azureProfile(p, token)
		return cmp.Or(me.Email, me.Name), err
	},
	// The repositories of every organization the user is a member of.
	list: func(p *provider, token string) ([]repo, error) {
		me, err := azureProfile(p, token)
		if err != nil {
			return nil, err
		}
		var accounts struct {
			Value []struct {
				Name string `json:"accountName"`
			} `json:"value"`
		}
		if err := p.get(token, azureProfiles+"/_apis/accounts?api-version=7.1&memberId="+url.QueryEscape(me.ID), &accounts); err != nil {
			return nil, err
		}
		var repos []repo
		for _, a := range accounts.Value {
			var rs struct {
				Value []struct {
					Name    string `json:"name"`
					URL     string `json:"remoteUrl"`
					Project struct {
						Name string `json:"name"`
					} `json:"project"`
				} `json:"value"`
			}
			if err := p.get(token, azureDevOps+"/"+url.PathEscape(a.Name)+"/_apis/git/repositories?api-version=7.1", &rs); err != nil {
				return nil, err
			}
			for _, r := range rs.Value {
				// Azure DevOps names the organization as the URL's user,
				// which git would ask a password for.
				u, err := url.Parse(r.URL)
				if err != nil {
					continue
				}
				u.User = nil
				repos = append(repos, repo{a.Name + "/" + r.Project.Name + "/" + r.Name, u.String()})
			}
			if len(repos) >= maxRepos {
				return repos[:maxRepos], nil
			}
		}
		return repos, nil
	},
}

type azureMe struct {
	ID    string `json:"id"`
	Email string `json:"emailAddress"`
	Name  string `json:"displayName"`
}

func azureProfile(p *provider, token string) (azureMe, error) {
	var me azureMe
	err := p.get(token, azureProfiles+"/_apis/profile/profiles/me?api-version=7.1", &me)
	return me, err
}

// pages gathers the pages of 100 a list comes in, up to maxRepos.
func pages(page func(int) ([]repo, error)) ([]repo, error) {
	repos := []repo{}
	for n := 1; len(repos) < maxRepos; n++ {
		batch, err := page(n)
		if err != nil {
			return nil, err
		}
		repos = append(repos, batch...)
		if len(batch) < 100 {
			break
		}
	}
	return repos, nil
}
