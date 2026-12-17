package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/secrets"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/spf13/cobra"
	"github.com/zclconf/go-cty/cty"
)

var (
	sourceLabel = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)
	regionName  = regexp.MustCompile(`^[a-z]{2}(-[a-z0-9]+)+-[0-9]+$`)
)

func newConnectCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "connect",
		Short: "Add a cloud source to an existing map",
	}
	cmd.AddCommand(newConnectAWSCmd())
	return cmd
}

func newConnectAWSCmd() *cobra.Command {
	var profile, name string
	var regions []string
	var useEnv bool
	cmd := &cobra.Command{
		Use:   "aws [dir]",
		Short: "Add an AWS source using an existing profile or the AWS credential chain",
		Long:  "Write the AWS source to a new file in your map folder. This command only reads local settings.",
		Example: "  infrawalk connect aws --profile company-readonly\n" +
			"  infrawalk connect aws my-map --env-credentials --region ap-northeast-2",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if useEnv && cmd.Flags().Changed("profile") {
				return fmt.Errorf("choose either --profile or --env-credentials")
			}
			dir, err := dirArg(args)
			if err != nil {
				return err
			}
			path, err := addAWSSource(ctxOf(cmd), dir, name, profile, regions, useEnv)
			if err != nil {
				return err
			}
			next := "infrawalk sync --source " + name
			if useEnv {
				next += " --env-credentials"
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Created %s\nFrom the map folder, run %s.\n", path, next)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "aws", "source name, used by sync --source")
	cmd.Flags().StringVar(&profile, "profile", "", "AWS profile name (defaults to AWS_PROFILE or default)")
	cmd.Flags().StringSliceVar(&regions, "region", nil, "region(s) to collect (uses the AWS environment or profile region if omitted)")
	cmd.Flags().BoolVar(&useEnv, "env-credentials", false, "use the AWS credential chain (for example GitHub Actions OIDC)")
	return cmd
}

func addAWSSource(ctx context.Context, dir, name, profile string, regions []string, useEnv bool) (string, error) {
	if !sourceLabel.MatchString(name) {
		return "", fmt.Errorf("use lowercase letters, digits, hyphens or underscores for --name, starting with a letter or digit")
	}
	cfg, diags := lang.Load(dir)
	if diags.HasErrors() {
		return "", fmt.Errorf("cannot load the map in %s; run infrawalk init for a new map or infrawalk validate to inspect an existing map", dir)
	}
	for _, source := range cfg.Sources {
		if source.Name == name {
			return "", fmt.Errorf("source %q already exists; use --name to add another source", name)
		}
	}
	if !useEnv && profile == "" {
		profile = awsSetting("AWS_PROFILE", "AWS_DEFAULT_PROFILE")
		if profile == "" {
			profile = "default"
		}
	}
	if len(secrets.Find(profile)) != 0 {
		return "", fmt.Errorf("provide an AWS profile name, not a credential")
	}
	if len(regions) == 0 {
		region := awsSetting("AWS_REGION", "AWS_DEFAULT_REGION")
		if region == "" && profile != "" && !useEnv {
			settings, err := awsconfig.LoadSharedConfigProfile(ctx, profile, func(opts *awsconfig.LoadSharedConfigOptions) {
				opts.CredentialsFiles = []string{}
				if path := os.Getenv("AWS_CONFIG_FILE"); path != "" {
					opts.ConfigFiles = []string{path}
				}
			})
			if err == nil {
				region = settings.Region
			}
		}
		if region == "" {
			return "", fmt.Errorf("no AWS region configured; pass --region (for example --region ap-northeast-2)")
		}
		regions = []string{region}
	}
	values := make([]cty.Value, 0, len(regions))
	seen := make(map[string]bool)
	for _, region := range regions {
		region = strings.TrimSpace(region)
		if !regionName.MatchString(region) {
			return "", fmt.Errorf("invalid AWS region; use a name like ap-northeast-2")
		}
		if !seen[region] {
			values = append(values, cty.StringVal(region))
			seen[region] = true
		}
	}

	file := hclwrite.NewEmptyFile()
	block := file.Body().AppendNewBlock(lang.BlockSource, []string{lang.SourceTypeAWS, name})
	if !useEnv {
		block.Body().SetAttributeValue(lang.AttrProfile, cty.StringVal(profile))
	}
	block.Body().SetAttributeValue(lang.AttrRegions, cty.ListVal(values))
	path := filepath.Join(dir, name+".source"+lang.FileSuffix)
	return path, writeNewMapFile(path, file.Bytes())
}

func awsSetting(keys ...string) string {
	for _, key := range keys {
		if value := os.Getenv(key); value != "" {
			return value
		}
	}
	return ""
}
