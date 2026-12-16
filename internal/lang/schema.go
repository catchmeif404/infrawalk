// Package lang defines the infrawalk block schema on top of HCL and decodes
// *.iw.hcl files into typed, unresolved blocks. It does not invent syntax:
// parsing is hashicorp/hcl/v2, this package only says which blocks and
// attributes exist and what type each one has.
package lang

// FileSuffix is the extension of every infrawalk file.
const FileSuffix = ".iw.hcl"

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
)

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
)

// Category tells how an item takes part in the model.
type Category int

const (
	// CategoryResource items form the box-in-box map and can carry aws_id.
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
	// AWS ID string (resolved through aws_id) in any file.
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
	AttrAwsID   = "aws_id"
	AttrTitle   = "title"
	AttrSystem  = "system"
	AttrTags    = "tags"
	AttrAccount = "account"
	AttrVPC     = "vpc"
	AttrSubnet  = "subnet"
	AttrSubnets = "subnets"
	AttrCluster = "cluster"
	AttrSGs     = "security_groups"
	AttrFrom    = "from"
	AttrTo      = "to"
	AttrKind    = "kind"
	AttrVia     = "via"
	AttrNote    = "note"
	AttrOn      = "on"
	AttrText    = "text"
	AttrColor   = "color"
	AttrRemove  = "remove"
	AttrRes     = "resource"
	AttrObsDir  = "observed_dir"
	AttrProfile = "profile"
	AttrRegions = "regions"
	AttrRoleARN = "role_arn"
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

// KindSpec describes a top-level item kind.
type KindSpec struct {
	Kind     Kind
	Category Category
	// ParentAttr names the attribute that places this resource inside a
	// box. Empty for top-level kinds.
	ParentAttr  string
	ParentKinds []Kind
	// ParentRequired means the merged resource must end up with a parent.
	ParentRequired bool
	Attrs          []AttrSpec
	Nested         []NestedSpec
}

// ConnectionKind values (connection.kind).
var ConnectionKinds = []string{"http", "sql", "cache", "s3", "queue", "dns", "deploy", "network_allow", "other"}

// ConnectionVia values (connection.via): how sync inferred the connection.
var ConnectionVias = []string{"security_group", "nat_ip", "alb_rule", "dns", "manual"}

// LoadBalancerSchemes values (load_balancer.scheme).
var LoadBalancerSchemes = []string{"internet-facing", "internal"}

// SourceTypes values (first label of a source block).
var SourceTypes = []string{"aws"}

var commonResourceAttrs = []AttrSpec{
	{Name: AttrAwsID, Type: TypeString},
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

func resource(kind Kind, parentAttr string, parentKinds []Kind, parentRequired bool, attrs []AttrSpec, nested ...NestedSpec) KindSpec {
	all := append(append([]AttrSpec{}, commonResourceAttrs...), attrs...)
	if parentAttr != "" {
		all = append(all, AttrSpec{Name: parentAttr, Type: TypeRef, RefKinds: parentKinds})
	}
	return KindSpec{
		Kind: kind, Category: CategoryResource,
		ParentAttr: parentAttr, ParentKinds: parentKinds, ParentRequired: parentRequired,
		Attrs: all, Nested: nested,
	}
}

var sgList = AttrSpec{Name: AttrSGs, Type: TypeRefList, RefKinds: []Kind{KindSecurityGroup}}
var subnetList = AttrSpec{Name: AttrSubnets, Type: TypeRefList, RefKinds: []Kind{KindSubnet}}
var accountOnly = []Kind{KindAccount}

// Specs lists every item kind in display order.
var Specs = []KindSpec{
	resource(KindAccount, "", nil, false, []AttrSpec{
		{Name: "aws_account_id", Type: TypeString},
		{Name: "alias", Type: TypeString},
		{Name: AttrRegions, Type: TypeStringList},
	}),
	resource(KindVPC, AttrAccount, accountOnly, false, []AttrSpec{
		{Name: "cidr", Type: TypeString},
		{Name: "region", Type: TypeString},
	}),
	resource(KindSubnet, AttrVPC, []Kind{KindVPC}, true, []AttrSpec{
		{Name: "cidr", Type: TypeString},
		{Name: "az", Type: TypeString},
		{Name: "internet", Type: TypeBool},
		{Name: "nat", Type: TypeRef, RefKinds: []Kind{KindNAT}},
	}),
	resource(KindNAT, AttrSubnet, []Kind{KindSubnet}, true, []AttrSpec{
		{Name: "public_ips", Type: TypeStringList},
	}),
	resource(KindSecurityGroup, AttrVPC, []Kind{KindVPC}, true, []AttrSpec{
		{Name: "description", Type: TypeString},
	}, inboundSpec),
	resource(KindLoadBalancer, AttrVPC, []Kind{KindVPC}, true, []AttrSpec{
		{Name: "scheme", Type: TypeString, Enum: LoadBalancerSchemes},
		{Name: "dns_name", Type: TypeString},
		subnetList, sgList,
	}, listenerSpec),
	resource(KindCluster, AttrVPC, []Kind{KindVPC}, true, []AttrSpec{
		{Name: "engine", Type: TypeString},
	}),
	resource(KindService, AttrCluster, []Kind{KindCluster}, true, []AttrSpec{
		{Name: "image", Type: TypeString},
		{Name: "desired", Type: TypeNumber},
		{Name: "task_role", Type: TypeString},
		{Name: "execution_role", Type: TypeString},
		{Name: "secrets", Type: TypeStringList},
		subnetList, sgList,
	}),
	resource(KindDatabase, AttrVPC, []Kind{KindVPC}, true, []AttrSpec{
		{Name: "engine", Type: TypeString},
		{Name: "version", Type: TypeString},
		{Name: "class", Type: TypeString},
		{Name: "public", Type: TypeBool},
		subnetList, sgList,
	}),
	resource(KindCache, AttrVPC, []Kind{KindVPC}, true, []AttrSpec{
		{Name: "engine", Type: TypeString},
		{Name: "version", Type: TypeString},
		{Name: "node_type", Type: TypeString},
		subnetList, sgList,
	}),
	resource(KindBucket, AttrAccount, accountOnly, false, []AttrSpec{
		{Name: "region", Type: TypeString},
		{Name: "public_access_blocked", Type: TypeBool},
	}),
	resource(KindDNSRecord, AttrAccount, accountOnly, false, []AttrSpec{
		{Name: "zone", Type: TypeString},
		{Name: "record", Type: TypeString},
		{Name: "type", Type: TypeString},
		{Name: "points_to", Type: TypeRef},
		{Name: "value", Type: TypeString},
	}),
	resource(KindRole, AttrAccount, accountOnly, false, []AttrSpec{
		{Name: "trusted_by", Type: TypeStringList},
	}),
	resource(KindExternal, "", nil, false, []AttrSpec{
		{Name: "provider", Type: TypeString},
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

var sourceAttrs = []AttrSpec{
	{Name: AttrProfile, Type: TypeString},
	{Name: AttrRegions, Type: TypeStringList, Required: true},
	{Name: AttrRoleARN, Type: TypeString},
}

var infrawalkAttrs = []AttrSpec{
	{Name: AttrObsDir, Type: TypeString},
}
