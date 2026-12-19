package aws

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/observed"
	"go.yaml.in/yaml/v3"
)

// Workflows are explicit local inputs. Never run a step or read runner secrets.
type workflow struct {
	Env  map[string]string
	Jobs map[string]struct {
		Env   map[string]string
		Steps []struct {
			Uses, Run string
			Env, With map[string]string
		}
	}
}

var envExpr = regexp.MustCompile(`\$\{\{\s*env\.([A-Za-z_][A-Za-z_0-9]*)\s*\}\}|\$\{([A-Za-z_][A-Za-z_0-9]*)\}|\$([A-Za-z_][A-Za-z_0-9]*)`)
var ecsCommand = regexp.MustCompile(`(?m)^\s*aws\s+ecs\s+update-service\s+([^\n;&|]+)`)

func workflowValue(value string, layers ...map[string]string) string {
	return envExpr.ReplaceAllStringFunc(value, func(expr string) string {
		name := strings.Join(envExpr.FindStringSubmatch(expr)[1:], "")
		for _, env := range layers {
			if v, ok := env[name]; ok {
				return v
			}
		}
		return expr
	})
}

func argument(command, flag string) string {
	fields := strings.Fields(command)
	for i, f := range fields {
		if f == flag && i+1 < len(fields) {
			return strings.Trim(fields[i+1], "'\"")
		}
		if value, ok := strings.CutPrefix(f, flag+"="); ok {
			return strings.Trim(value, "'\"")
		}
	}
	return ""
}

func (c *collector) workflows(dirs []string) error {
	for _, dir := range dirs {
		dir, err := filepath.Abs(dir)
		if err != nil {
			return err
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			file := entry.Name()
			if !entry.Type().IsRegular() || !(strings.HasSuffix(file, ".yaml") || strings.HasSuffix(file, ".yml")) {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(dir, file))
			if err != nil {
				return err
			}
			var w workflow
			if yaml.Unmarshal(raw, &w) != nil {
				return fmt.Errorf("cannot parse workflow %s", file)
			}
			repo := filepath.Base(filepath.Dir(filepath.Dir(filepath.Clean(dir))))
			for _, jobName := range sortedKeys(w.Jobs) {
				job := w.Jobs[jobName]
				for _, step := range job.Steps {
					resolve := func(s string) string { return workflowValue(s, step.Env, job.Env, w.Env) }
					link := func(cluster, service, region string) {
						if region == "" {
							region = resolve("$AWS_REGION")
							if region == "$AWS_REGION" {
								region = ""
							}
						}
						c.workflowLink(repo+"/"+file, jobName, resolve(cluster), resolve(service), resolve(region))
					}
					if strings.HasPrefix(step.Uses, "aws-actions/amazon-ecs-deploy-task-definition@") {
						link(step.With["cluster"], step.With["service"], "")
					}
					for _, match := range ecsCommand.FindAllStringSubmatch(strings.ReplaceAll(step.Run, "\\\n", " "), -1) {
						link(argument(match[1], "--cluster"), argument(match[1], "--service"), argument(match[1], "--region"))
					}
				}
			}
		}
	}
	return nil
}

func (c *collector) workflowLink(file, job, cluster, service, region string) {
	if cluster == "" || service == "" {
		return
	}
	var target string
	for arn, kind := range c.kindOf {
		if kind != lang.KindService || (region != "" && region != c.regionOf[arn]) {
			continue
		}
		prefix, tail, ok := strings.Cut(arn, ":service/")
		group, name, hasGroup := strings.Cut(tail, "/")
		if !ok || !hasGroup || (group != cluster && prefix+":cluster/"+group != cluster) || (service != arn && name != service) {
			continue
		}
		if target != "" {
			return
		}
		target = arn
	}
	if target == "" {
		return
	}
	id := "workflow:" + c.account + ":" + file
	if c.kindOf[id] == "" {
		attrs := observed.Str(nil, lang.AttrTitle, file)
		attrs = observed.Str(attrs, lang.AttrProv, "github-actions")
		c.add(global, observed.Block{Kind: lang.KindExternal, Label: id, Attrs: attrs})
	}
	c.connection(global, id, target, "deploy", "workflow", "GitHub Actions job "+job)
}
