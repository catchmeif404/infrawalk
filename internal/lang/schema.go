// Package lang defines the infrawalk block schema on top of HCL and decodes
// map files into typed, unresolved blocks. It does not invent syntax:
// parsing is hashicorp/hcl/v2, this package only says which blocks and
// attributes exist and what type each one has.
package lang

import (
	"regexp"
	"strings"
)

// FileSuffix is the extension used for new map files.
const FileSuffix = ".iw"

// LegacyFileSuffix remains supported for existing maps.
const LegacyFileSuffix = ".iw.hcl"

// SplitMapFilename removes a supported map extension.
func SplitMapFilename(name string) (string, bool) {
	if stem, ok := strings.CutSuffix(name, FileSuffix); ok {
		return stem, true
	}
	return strings.CutSuffix(name, LegacyFileSuffix)
}

func IsMapFile(name string) bool {
	_, ok := SplitMapFilename(name)
	return ok
}

// DefaultObservedDir is where `infrawalk sync` writes generated files,
// relative to the config directory, unless an infrawalk block says otherwise.
const DefaultObservedDir = "observed"

// Kind is the block type of a top-level item (resource, relation or annotation).
type Kind string

// Resource kinds: things that exist in (or next to) a cloud account.
const (
	KindAccount       Kind = "account"
	KindVPC           Kind = "vpc"
	KindSubnet        Kind = "subnet"
	KindNAT           Kind = "nat"
	KindSecurityGroup Kind = "security_group"
	KindLoadBalancer  Kind = "load_balancer"
	KindCluster       Kind = "cluster"
	KindService       Kind = "service"
	KindDatabase      Kind = "database"
	KindCache         Kind = "cache"
	KindBucket        Kind = "bucket"
	KindDNSRecord     Kind = "dns_record"
	KindRole          Kind = "role"
	KindExternal      Kind = "external"
	// Provider-neutral kinds used by plugins (Cloudflare, Supabase, ...).
	KindProject  Kind = "project"
	KindFunction Kind = "function"
	KindWebsite  Kind = "website"
	KindKV       Kind = "kv"
	KindQueue    Kind = "queue"
	// KindInstance is a virtual machine (an EC2 instance).
	KindInstance Kind = "instance"
	// KindResource is any other cloud resource: sync lists it (with its
	// type, like "dynamodb:table" or "cloudfront:distribution") but does not
	// know where it sits or what it talks to. People (or an AI through MCP)
	// place it with a parent attribute and connect it with connections.
	KindResource Kind = "resource"
)

// ProviderAWS is the provider of an account block without a provider attribute.
const ProviderAWS = "aws"

// Relation and annotation kinds.
const (
	KindConnection Kind = "connection"
	KindSystem     Kind = "system"
	KindNote       Kind = "note"
)

// Special top-level block types that are not items.
const (
	BlockTarget    = "target"
	BlockSource    = "source"
	BlockInfrawalk = "infrawalk"
	BlockMove      = "move"
	// BlockSyncStatus is written by sync, in observed files only, when a
	// source could not read everything: what it skipped and why.
	BlockSyncStatus = "sync_status"
)

// Attributes of a sync_status block.
const (
	AttrSkipped    = "skipped"
	AttrSourceType = "type"
)

var syncStatusAttrs = []AttrSpec{
	{Name: AttrSourceType, Type: TypeString, Required: true},
	{Name: AttrAccount, Type: TypeString},
	{Name: AttrSkipped, Type: TypeStringList},
}

// Category tells how an item takes part in the model.
type Category int

const (
	// CategoryResource items form the box-in-box map and can carry id.
	CategoryResource Category = iota
	// CategoryRelation items link two resources (connection).
	CategoryRelation
	// CategoryAnnotation items are written only by people (system, note).
	CategoryAnnotation
)

// AttrType is the value type of an attribute.
type AttrType int

const (
	TypeString AttrType = iota
	TypeBool
	TypeNumber
	TypeStringList
	TypeStringMap
	// TypeRef is one reference: kind.name in hand-written files, or an
	// ID string (resolved through id) in any file.
	TypeRef
	// TypeRefList is a list of TypeRef values.
	TypeRefList
)

// String is the type name used in diagnostics.
func (t AttrType) String() string {
	switch t {
	case TypeString:
		return "string"
	case TypeBool:
		return "bool"
	case TypeNumber:
		return "number"
	case TypeStringList:
		return "list of strings"
	case TypeStringMap:
		return "map of strings"
	case TypeRef:
		return "reference"
	case TypeRefList:
		return "list of references"
	}
	return "unknown"
}

// Attribute names shared by several kinds.
const (
	AttrID    = "id"
	AttrTitle = "title"
	// AttrDescription and AttrBasedOn describe a map in its infrawalk {} block.
	AttrDescription = "description"
	AttrBasedOn     = "based_on"
	AttrSystem      = "system"
	AttrTags        = "tags"
	AttrAccount     = "account"
	AttrVPC         = "vpc"
	AttrSubnet      = "subnet"
	AttrSubnets     = "subnets"
	AttrCluster     = "cluster"
	AttrSGs         = "security_groups"
	AttrFrom        = "from"
	AttrTo          = "to"
	AttrKind        = "kind"
	AttrVia         = "via"
	AttrNote        = "note"
	AttrOn          = "on"
	AttrText        = "text"
	AttrColor       = "color"
	AttrRemove      = "remove"
	AttrRes         = "resource"
	AttrObsDir      = "observed_dir"
	AttrProfile     = "profile"
	AttrRegions     = "regions"
	AttrRoleARN     = "role_arn"
	AttrProject     = "project"
	AttrProv        = "provider"
	AttrToken       = "token_env"
	AttrConfig      = "config"
)

// AttrSpec describes one attribute.
type AttrSpec struct {
	Name     string
	Type     AttrType
	Required bool
	// RefKinds limits what a reference may point at. Empty means any resource.
	RefKinds []Kind
	// Enum limits a string to these values. Empty means any string.
	Enum []string
}

// NestedSpec describes a repeated, unlabeled nested block such as inbound {}.
type NestedSpec struct {
	Type   string
	Attrs  []AttrSpec
	Nested []NestedSpec
}

// Parent is one attribute that can place a resource inside a box.
type Parent struct {
	Attr  string
	Kinds []Kind
}

// KindSpec describes a top-level item kind.
type KindSpec struct {
	Kind     Kind
	Category Category
	// Parents are the attributes that can place this resource inside a box,
	// most usual first. A resource sets at most one. Empty for top-level kinds.
	Parents []Parent
	// ParentRequired means the merged resource must end up with a parent.
	ParentRequired bool
	Attrs          []AttrSpec
	Nested         []NestedSpec
}

// ParentKinds lists every kind that can hold this resource.
func (s KindSpec) ParentKinds() []Kind {
	var out []Kind
	for _, p := range s.Parents {
		out = append(out, p.Kinds...)
	}
	return out
}

// ParentAttrs lists the attribute names that can place this resource.
func (s KindSpec) ParentAttrs() []string {
	out := make([]string, len(s.Parents))
	for i, p := range s.Parents {
		out[i] = p.Attr
	}
	return out
}

// ParentAttrFor returns the attribute that places this resource in a box of kind k.
func (s KindSpec) ParentAttrFor(k Kind) (string, bool) {
	for _, p := range s.Parents {
		for _, pk := range p.Kinds {
			if pk == k {
				return p.Attr, true
			}
		}
	}
	return "", false
}

// ConnectionKind values (connection.kind).
var ConnectionKinds = []string{"http", "sql", "cache", "s3", "storage", "kv", "queue", "dns", "deploy", "secret", "network_allow", "other"}

// ConnectionVia values (connection.via): how sync inferred the connection.
var ConnectionVias = []string{"security_group", "nat_ip", "alb_rule", "dns", "binding", "route", "env", "trigger", "integration", "origin", "image", "workflow", "secret_ref", "manual"}

// LoadBalancerSchemes values (load_balancer.scheme).
var LoadBalancerSchemes = []string{"internet-facing", "internal"}

// sourceTypePattern is the first label of a source block: "aws" (built in)
// or the name of a plugin executable infrawalk-plugin-<type>.
var sourceTypePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

var commonResourceAttrs = []AttrSpec{
	{Name: AttrID, Type: TypeString},
	{Name: AttrTitle, Type: TypeString},
	{Name: AttrSystem, Type: TypeRef, RefKinds: []Kind{KindSystem}},
	{Name: AttrTags, Type: TypeStringMap},
}

var inboundSpec = NestedSpec{
	Type: "inbound",
	Attrs: []AttrSpec{
		{Name: "protocol", Type: TypeString, Required: true},
		{Name: "ports", Type: TypeString, Required: true},
		{Name: AttrFrom, Type: TypeRef, RefKinds: []Kind{KindSecurityGroup}},
		{Name: "cidr", Type: TypeString},
		{Name: "description", Type: TypeString},
	},
}

var listenerSpec = NestedSpec{
	Type: "listener",
	Attrs: []AttrSpec{
		{Name: "port", Type: TypeNumber, Required: true},
		{Name: "protocol", Type: TypeString, Required: true},
	},
	Nested: []NestedSpec{{
		Type: "rule",
		Attrs: []AttrSpec{
			{Name: "host", Type: TypeString},
			{Name: "path", Type: TypeString},
			{Name: "priority", Type: TypeNumber},
			{Name: "forward", Type: TypeRef, RefKinds: []Kind{KindService}},
		},
	}},
}

func resource(kind Kind, parents []Parent, parentRequired bool, attrs []AttrSpec, nested ...NestedSpec) KindSpec {
	all := append(append([]AttrSpec{}, commonResourceAttrs...), attrs...)
	for _, p := range parents {
		all = append(all, AttrSpec{Name: p.Attr, Type: TypeRef, RefKinds: p.Kinds})
	}
	return KindSpec{
		Kind: kind, Category: CategoryResource,
		Parents: parents, ParentRequired: parentRequired,
		Attrs: all, Nested: nested,
	}
}

var sgList = AttrSpec{Name: AttrSGs, Type: TypeRefList, RefKinds: []Kind{KindSecurityGroup}}
var subnetList = AttrSpec{Name: AttrSubnets, Type: TypeRefList, RefKinds: []Kind{KindSubnet}}

// Parent choices used by several kinds.
var (
	inAccount = Parent{Attr: AttrAccount, Kinds: []Kind{KindAccount}}
	inProject = Parent{Attr: AttrProject, Kinds: []Kind{KindProject}}
	inVPC     = Parent{Attr: AttrVPC, Kinds: []Kind{KindVPC}}
	inSubnet  = Parent{Attr: AttrSubnet, Kinds: []Kind{KindSubnet}}
	inCluster = Parent{Attr: AttrCluster, Kinds: []Kind{KindCluster}}
)

// platformAttr tells which product a provider-neutral resource is, like
// "cloudflare-workers", "d1" or "supabase-edge-functions".
var platformAttr = AttrSpec{Name: "platform", Type: TypeString}

// Specs lists every item kind in display order.
var Specs = []KindSpec{
	resource(KindAccount, nil, false, []AttrSpec{
		{Name: AttrProv, Type: TypeString},
		{Name: "aws_account_id", Type: TypeString},
		{Name: "alias", Type: TypeString},
		{Name: AttrRegions, Type: TypeStringList},
	}),
	resource(KindProject, []Parent{inAccount}, false, []AttrSpec{
		platformAttr,
		{Name: "region", Type: TypeString},
		{Name: "status", Type: TypeString},
		{Name: "url", Type: TypeString},
	}),
	resource(KindVPC, []Parent{inAccount}, false, []AttrSpec{
		{Name: "cidr", Type: TypeString},
		{Name: "region", Type: TypeString},
	}),
	resource(KindSubnet, []Parent{inVPC}, true, []AttrSpec{
		{Name: "cidr", Type: TypeString},
		{Name: "az", Type: TypeString},
		{Name: "internet", Type: TypeBool},
		{Name: "nat", Type: TypeRef, RefKinds: []Kind{KindNAT}},
	}),
	resource(KindNAT, []Parent{inSubnet}, true, []AttrSpec{
		{Name: "public_ips", Type: TypeStringList},
	}),
	resource(KindSecurityGroup, []Parent{inVPC}, true, []AttrSpec{
		{Name: "description", Type: TypeString},
	}, inboundSpec),
	resource(KindLoadBalancer, []Parent{inVPC}, true, []AttrSpec{
		{Name: "scheme", Type: TypeString, Enum: LoadBalancerSchemes},
		{Name: "dns_name", Type: TypeString},
		subnetList, sgList,
	}, listenerSpec),
	resource(KindCluster, []Parent{inVPC}, true, []AttrSpec{
		{Name: "engine", Type: TypeString},
	}),
	resource(KindService, []Parent{inCluster, inProject}, true, []AttrSpec{
		platformAttr,
		{Name: "image", Type: TypeString},
		{Name: "region", Type: TypeString},
		{Name: "status", Type: TypeString},
		{Name: "routes", Type: TypeStringList},
		{Name: "desired", Type: TypeNumber},
		{Name: "task_role", Type: TypeString},
		{Name: "execution_role", Type: TypeString},
		{Name: "secrets", Type: TypeStringList},
		subnetList, sgList,
	}),
	resource(KindDatabase, []Parent{inVPC, inProject, inAccount}, true, []AttrSpec{
		platformAttr,
		{Name: "engine", Type: TypeString},
		{Name: "version", Type: TypeString},
		{Name: "class", Type: TypeString},
		{Name: "public", Type: TypeBool},
		subnetList, sgList,
	}),
	resource(KindCache, []Parent{inVPC, inProject, inAccount}, true, []AttrSpec{
		platformAttr,
		{Name: "engine", Type: TypeString},
		{Name: "version", Type: TypeString},
		{Name: "node_type", Type: TypeString},
		subnetList, sgList,
	}),
	resource(KindBucket, []Parent{inAccount, inProject}, false, []AttrSpec{
		platformAttr,
		{Name: "region", Type: TypeString},
		{Name: "public_access_blocked", Type: TypeBool},
	}),
	resource(KindDNSRecord, []Parent{inAccount}, false, []AttrSpec{
		{Name: "zone", Type: TypeString},
		{Name: "record", Type: TypeString},
		{Name: "type", Type: TypeString},
		{Name: "points_to", Type: TypeRef},
		{Name: "value", Type: TypeString},
	}),
	resource(KindRole, []Parent{inAccount}, false, []AttrSpec{
		{Name: "trusted_by", Type: TypeStringList},
	}),
	resource(KindWebsite, []Parent{inProject, inAccount}, false, []AttrSpec{
		platformAttr,
		{Name: "url", Type: TypeString},
		{Name: "routes", Type: TypeStringList},
		{Name: "endpoint_hashes", Type: TypeStringList},
		{Name: "status", Type: TypeString},
	}),
	resource(KindFunction, []Parent{inProject, inAccount, inCluster, inVPC, inSubnet}, false, []AttrSpec{
		platformAttr,
		{Name: "runtime", Type: TypeString},
		{Name: "endpoint_hashes", Type: TypeStringList},
		{Name: "status", Type: TypeString},
		{Name: "url", Type: TypeString},
		{Name: "routes", Type: TypeStringList},
		{Name: "secrets", Type: TypeStringList},
		{Name: "task_role", Type: TypeString},
		subnetList, sgList,
	}),
	resource(KindKV, []Parent{inProject, inAccount}, false, []AttrSpec{
		platformAttr,
	}),
	resource(KindQueue, []Parent{inProject, inAccount, inVPC}, false, []AttrSpec{
		platformAttr,
	}),
	resource(KindInstance, []Parent{inVPC, inProject, inAccount}, false, []AttrSpec{
		platformAttr,
		{Name: "instance_type", Type: TypeString},
		{Name: "status", Type: TypeString},
		{Name: "public", Type: TypeBool},
		{Name: "task_role", Type: TypeString},
		subnetList, sgList,
	}),
	resource(KindResource, []Parent{inAccount, inProject, inVPC, inSubnet, inCluster}, false, []AttrSpec{
		{Name: "type", Type: TypeString},
		platformAttr,
		{Name: "region", Type: TypeString},
		{Name: "status", Type: TypeString},
	}),
	resource(KindExternal, nil, false, []AttrSpec{
		{Name: AttrProv, Type: TypeString},
		{Name: "url", Type: TypeString},
	}),
	{
		Kind: KindConnection, Category: CategoryRelation,
		Attrs: []AttrSpec{
			{Name: AttrFrom, Type: TypeRef, Required: true},
			{Name: AttrTo, Type: TypeRef, Required: true},
			{Name: AttrKind, Type: TypeString, Required: true, Enum: ConnectionKinds},
			{Name: AttrVia, Type: TypeString, Enum: ConnectionVias},
			{Name: AttrNote, Type: TypeString},
			{Name: "evidence", Type: TypeString},
		},
	},
	{
		Kind: KindSystem, Category: CategoryAnnotation,
		Attrs: []AttrSpec{
			{Name: AttrTitle, Type: TypeString},
			{Name: AttrColor, Type: TypeString},
		},
	},
	{
		Kind: KindNote, Category: CategoryAnnotation,
		Attrs: []AttrSpec{
			{Name: AttrOn, Type: TypeRef, Required: true},
			{Name: AttrText, Type: TypeString, Required: true},
		},
	},
}

var specByKind = func() map[Kind]KindSpec {
	m := make(map[Kind]KindSpec, len(Specs))
	for _, s := range Specs {
		m[s.Kind] = s
	}
	return m
}()

// SpecFor returns the spec of kind and whether the kind exists.
func SpecFor(kind Kind) (KindSpec, bool) {
	s, ok := specByKind[kind]
	return s, ok
}

// IsResourceKind reports whether kind is a resource (box or node on the map).
func IsResourceKind(kind Kind) bool {
	s, ok := specByKind[kind]
	return ok && s.Category == CategoryResource
}

// ResourceKindNames lists resource kind names, used for suggestions.
func ResourceKindNames() []string {
	var out []string
	for _, s := range Specs {
		if s.Category == CategoryResource {
			out = append(out, string(s.Kind))
		}
	}
	return out
}

// Attr returns the spec of the named attribute.
func (s KindSpec) Attr(name string) (AttrSpec, bool) {
	for _, a := range s.Attrs {
		if a.Name == name {
			return a, true
		}
	}
	return AttrSpec{}, false
}

// Target block attributes.
var targetAttrs = []AttrSpec{
	{Name: AttrTitle, Type: TypeString},
	{Name: AttrRemove, Type: TypeRefList},
}

var moveAttrs = []AttrSpec{
	{Name: AttrRes, Type: TypeRef, Required: true},
	{Name: AttrTo, Type: TypeRef, Required: true},
}

// sourceAttrs: profile, regions and role_arn are for "aws"; token_env (the
// NAME of an environment variable, never a token) and config are passed to
// plugins.
var sourceAttrs = []AttrSpec{
	{Name: AttrProfile, Type: TypeString},
	{Name: AttrRegions, Type: TypeStringList},
	{Name: AttrRoleARN, Type: TypeString},
	{Name: AttrToken, Type: TypeString},
	{Name: AttrConfig, Type: TypeStringMap},
}

// SourceTypeAWS is the source type built into infrawalk.
const SourceTypeAWS = "aws"

var infrawalkAttrs = []AttrSpec{
	{Name: AttrObsDir, Type: TypeString},
	{Name: AttrTitle, Type: TypeString},
	{Name: AttrDescription, Type: TypeString},
	{Name: AttrBasedOn, Type: TypeString, Enum: []string{BasedOnCurrent}},
}

// SpacesDir is the folder of work spaces inside a map folder (docs/SPACES.md).
const SpacesDir = "spaces"

// BasedOnCurrent marks a work space copied from the current map: the viewer
// compares it with the current map (docs/SPACES.md).
const BasedOnCurrent = "current"

// MatchesObserved preserves local function references to Pages projects when
// a new collector writes a website block, including copies in work spaces.
func MatchesObserved(kind Kind, observed Item) bool {
	return kind == observed.Kind || (kind == KindFunction && observed.Kind == KindWebsite && observed.Body.Attrs["platform"].Str == "cloudflare-pages")
}
