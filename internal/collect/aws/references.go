package aws

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/observed"
)

// Resolve identifiers only; no secret or parameter value APIs are needed.
func (c *collector) secretRef(region, owner, variable, ref string) {
	if ref == "" {
		return
	}
	if !strings.HasPrefix(ref, "arn:") {
		// ECS accepts an SSM parameter name in the task's region.
		ref = fmt.Sprintf("arn:%s:ssm:%s:%s:parameter/%s", c.partition, region, c.account, strings.TrimPrefix(ref, "/"))
	}
	p := strings.Split(ref, ":")
	if len(p) < 6 || p[4] != c.account {
		return
	}
	switch {
	case p[2] == "secretsmanager" && p[5] == "secret" && len(p) >= 7:
		ref = strings.Join(p[:7], ":")
	case p[2] == "ssm" && strings.HasPrefix(p[5], "parameter/"):
		ref = strings.Join(p[:6], ":")
	default:
		return
	}
	if c.kindOf[ref] == "" {
		attrs := observed.Str(nil, lang.AttrTitle, SecretName(ref))
		attrs = observed.Str(attrs, lang.AttrAccount, c.account)
		attrs = observed.Str(attrs, "type", typeOfARN(ref))
		attrs = observed.Str(attrs, "region", p[3])
		c.add(global, observed.Block{Kind: lang.KindResource, Label: ref, Attrs: attrs})
	}
	c.pend(owner, ref, "secret", "secret_ref", "ECS secret reference "+variable)
}

var repositoryPath = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*(/[a-z0-9][a-z0-9._-]*)+$`)

// Use the image repository, not a mutable tag, as the deployment source.
func (c *collector) imageSource(service, image string) {
	repo, _, _ := strings.Cut(image, "@")
	if i := strings.LastIndex(repo, ":"); i > strings.LastIndex(repo, "/") {
		repo = repo[:i]
	}
	if !strings.Contains(repo, "/") {
		repo = "library/" + repo
	}
	host, _, _ := strings.Cut(repo, "/")
	if !strings.Contains(host, ".") {
		repo = "docker.io/" + repo
	}
	if !repositoryPath.MatchString(repo) {
		return
	}
	id := "registry:" + c.account + ":" + repo
	if c.kindOf[id] == "" {
		attrs := observed.Str(nil, lang.AttrTitle, repo)
		attrs = observed.Str(attrs, lang.AttrProv, "registry")
		c.add(global, observed.Block{Kind: lang.KindExternal, Label: id, Attrs: attrs})
	}
	c.connection(global, id, service, "deploy", "image", "ECS task definition image")
}
