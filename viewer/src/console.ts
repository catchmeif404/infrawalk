// "Open in console": the provider page of a resource, built from its ID. The
// map stays read-only; this is only a link. Unknown IDs get no link rather
// than a wrong one, except AWS ARNs, which fall back to the console's own
// ARN resolver.

const AWS_GLOBAL_REGION = 'us-east-1';

/** consoleURL returns the provider page for id, or '' when there is none. */
export function consoleURL(kind: string, id: string, region = ''): string {
  if (!id || !/^[a-z0-9-]*$/i.test(region)) return '';
  if (id.startsWith('arn:')) return awsARN(id);
  if (id.startsWith('railway:')) return railway(id);
  if (id.startsWith('supabase:')) return supabase(id);
  if (id.startsWith('cloudflare:')) return cloudflare(id);
  if (/^[0-9a-f]{32}$/.test(id) && kind === 'account') return `https://dash.cloudflare.com/${id}`;
  return awsID(kind, id, region);
}

const enc = encodeURIComponent;

function awsConsole(region: string, path: string): string {
  const r = region || AWS_GLOBAL_REGION;
  return `https://${r}.console.aws.amazon.com/${path}`;
}

// awsARN maps an ARN to its console page:
// arn:partition:service:region:account:resource.
function awsARN(arn: string): string {
  const p = arn.split(':');
  if (p.length < 6) return '';
  const [, partition, service, region, account] = p;
  if (partition !== 'aws') return ''; // GovCloud and China have their own consoles
  const res = p.slice(5).join(':');
  const q = `?region=${region}`;
  switch (service) {
    case 'ecs': {
      const [type, cluster, name] = res.split('/');
      if (type === 'service' && name) return awsConsole(region, `ecs/v2/clusters/${enc(cluster)}/services/${enc(name)}/health${q}`);
      if (type === 'cluster') return awsConsole(region, `ecs/v2/clusters/${enc(cluster)}/services${q}`);
      break;
    }
    case 'rds':
      if (res.startsWith('db:')) return awsConsole(region, `rds/home${q}#database:id=${enc(res.slice(3))};is-cluster=false`);
      if (res.startsWith('cluster:')) return awsConsole(region, `rds/home${q}#database:id=${enc(res.slice(8))};is-cluster=true`);
      break;
    case 'lambda':
      if (res.startsWith('function:')) return awsConsole(region, `lambda/home${q}#/functions/${enc(res.slice(9).split(':')[0])}`);
      break;
    case 's3':
      if (res && !res.includes('/')) return `https://s3.console.aws.amazon.com/s3/buckets/${enc(res)}`;
      break;
    case 'dynamodb':
      if (res.startsWith('table/')) return awsConsole(region, `dynamodbv2/home${q}#table?name=${enc(res.slice(6).split('/')[0])}`);
      break;
    case 'sqs':
      return awsConsole(region, `sqs/v3/home${q}#/queues/${enc(`https://sqs.${region}.amazonaws.com/${account}/${res}`)}`);
    case 'ec2': {
      const [type, rid] = res.split('/');
      if (type === 'instance') return awsConsole(region, `ec2/home${q}#InstanceDetails:instanceId=${enc(rid)}`);
      if (type === 'vpc') return awsConsole(region, `vpcconsole/home${q}#VpcDetails:VpcId=${enc(rid)}`);
      if (type === 'subnet') return awsConsole(region, `vpcconsole/home${q}#SubnetDetails:subnetId=${enc(rid)}`);
      if (type === 'security-group') return awsConsole(region, `ec2/home${q}#SecurityGroup:groupId=${enc(rid)}`);
      break;
    }
    case 'elasticloadbalancing':
      if (res.startsWith('loadbalancer/')) return awsConsole(region, `ec2/home${q}#LoadBalancer:loadBalancerArn=${enc(arn)}`);
      break;
    case 'elasticache':
      if (res.startsWith('replicationgroup:')) return awsConsole(region, `elasticache/home${q}#/redis/${enc(res.slice(17))}`);
      if (res.startsWith('cluster:')) return awsConsole(region, `elasticache/home${q}#/redis/${enc(res.slice(8))}`);
      break;
    case 'cloudfront':
      if (res.startsWith('distribution/')) return awsConsole(AWS_GLOBAL_REGION, `cloudfront/v4/home#/distributions/${enc(res.slice(13))}`);
      break;
    case 'iam':
      if (res.startsWith('role/')) return awsConsole(AWS_GLOBAL_REGION, `iam/home#/roles/details/${enc(res.split('/').pop() ?? '')}`);
      break;
    case 'apigateway': {
      const m = /^\/(restapis|apis)\/([^/]+)/.exec(res);
      if (m && m[1] === 'restapis') return awsConsole(region, `apigateway/main/apis/${enc(m[2])}/resources?api=${enc(m[2])}&region=${region}`);
      if (m) return awsConsole(region, `apigateway/main/api-detail?api=${enc(m[2])}&region=${region}`);
      break;
    }
    case 'ecr':
      if (res.startsWith('repository/')) return awsConsole(region, `ecr/repositories/private/${account}/${res.slice(11)}${q}`);
      break;
    case 'secretsmanager':
      if (res.startsWith('secret:')) return awsConsole(region, `secretsmanager/secret${q}&name=${enc(res.slice(7).replace(/-[A-Za-z0-9]{6}$/, ''))}`);
      break;
  }
  // The console resolves many ARNs itself.
  return `https://console.aws.amazon.com/go/view?arn=${enc(arn)}`;
}

// awsID handles the AWS resources sync labels by ID instead of ARN.
function awsID(kind: string, id: string, region: string): string {
  const q = `?region=${region}`;
  if (/^\d{12}$/.test(id) && kind === 'account') return 'https://console.aws.amazon.com/billing/home#/account';
  if (!region) return '';
  if (id.startsWith('vpc-')) return awsConsole(region, `vpcconsole/home${q}#VpcDetails:VpcId=${enc(id)}`);
  if (id.startsWith('subnet-')) return awsConsole(region, `vpcconsole/home${q}#SubnetDetails:subnetId=${enc(id)}`);
  if (id.startsWith('sg-')) return awsConsole(region, `ec2/home${q}#SecurityGroup:groupId=${enc(id)}`);
  if (id.startsWith('nat-')) return awsConsole(region, `vpcconsole/home${q}#NatGatewayDetails:natGatewayId=${enc(id)}`);
  if (kind === 'dns_record') {
    const zone = id.split('/')[0];
    if (zone) return awsConsole(AWS_GLOBAL_REGION, `route53/v2/hostedzones#ListRecordSets/${enc(zone)}`);
  }
  return '';
}

// railway:workspace/<id>, railway:project/<id>[/service/<id>]
function railway(id: string): string {
  const m = /^railway:project\/([^/]+)(?:\/service\/([^/]+))?/.exec(id);
  if (m) return `https://railway.com/project/${enc(m[1])}${m[2] ? `/service/${enc(m[2])}` : ''}`;
  if (id.startsWith('railway:workspace/')) return 'https://railway.com/dashboard';
  return '';
}

// supabase:org/<slug>, supabase:project/<ref>[/function/<slug>|/bucket/<name>|/database]
function supabase(id: string): string {
  const org = /^supabase:org\/([^/]+)$/.exec(id);
  if (org) return `https://supabase.com/dashboard/org/${enc(org[1])}`;
  const m = /^supabase:project\/([^/]+)(?:\/(function|bucket|database)(?:\/([^/]+))?)?/.exec(id);
  if (!m) return '';
  const base = `https://supabase.com/dashboard/project/${enc(m[1])}`;
  switch (m[2]) {
    case 'function': return `${base}/functions/${enc(m[3] ?? '')}/details`;
    case 'bucket': return `${base}/storage/buckets/${enc(m[3] ?? '')}`;
    case 'database': return `${base}/database/tables`;
  }
  return base;
}

// cloudflare:<account>:<kind>/<id>, dns as dns/<zone>/<record>
function cloudflare(id: string): string {
  const m = /^cloudflare:([0-9a-f]+):([a-z0-9]+)\/(.+)$/.exec(id);
  if (!m) return '';
  const [, acct, kind, rest] = m;
  const base = `https://dash.cloudflare.com/${acct}`;
  switch (kind) {
    case 'worker': return `${base}/workers/services/view/${enc(rest)}/production`;
    case 'pages': return `${base}/pages/view/${enc(rest)}`;
    case 'd1': return `${base}/workers/d1/databases/${enc(rest)}`;
    case 'r2': return `${base}/r2/default/buckets/${enc(rest)}`;
    case 'kv': return `${base}/workers/kv/namespaces/${enc(rest)}`;
    case 'queue': return `${base}/workers/queues/view/${enc(rest)}`;
    case 'dns': return `${base}/${enc(rest.split('/')[0])}/dns/records`;
  }
  return base;
}
