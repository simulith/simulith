#!/usr/bin/env python3
"""Check service guides: can/cannot headings and can-do ops ⊆ compatibility matrix."""
from __future__ import annotations

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
DOCS = ROOT / "runtime" / "docs"
MATRIX = DOCS / "compatibility-matrix.md"

GUIDES = {
    "DynamoDB": "dynamodb.md",
    "SQS": "sqs.md",
    "SSM Parameter Store": "ssm.md",
    "S3": "s3.md",
    "Lambda": "lambda.md",
    "API Gateway": "apigateway.md",
    "Secrets Manager": "secretsmanager.md",
    "Cognito (Identity Provider)": "cognito.md",
    "SES (Simple Email Service)": "ses.md",
    "EventBridge (CloudWatch Events)": "eventbridge.md",
    "VPC (EC2 networking)": "vpc.md",
    "EBS (EC2 API)": "ebs.md",
    "Auto Scaling (EC2 capacity)": "ec2.md",
    "RDS (Postgres sidecar)": "rds.md",
    "IAM": "iam.md",
    "KMS": "kms.md",
    "Route 53": "route53.md",
    "ACM": "acm.md",
    "CloudFront": "cloudfront.md",
    "CloudFormation": "cloudformation.md",
    "CloudWatch Logs": "cloudwatch.md",
}

# Shipped in the guide / runtime but not a matrix row yet (do not fail CI).
GUIDE_EXTRAS: dict[str, set[str]] = {
    "S3": {
        "HeadBucket",
        "GetBucketLocation",
        "GetBucketACL",
        "GetBucketAccelerate",
        "RequestPayment",
        "GetBucketLifecycleConfiguration",
        "GetBucketEncryption",
        "PutBucketEncryption",
        "DeleteBucketEncryption",
        "GetBucketLifecycleConfiguration",
        "PutBucketLifecycleConfiguration",
        "DeleteBucketLifecycle",
        "GetBucketTagging",
        "PutBucketTagging",
        "GetBucketVersioning",
        "PutBucketVersioning",
        "GetBucketNotificationConfiguration",
        "PutBucketNotificationConfiguration",
        "CreateMultipartUpload",
        "UploadPart",
        "CompleteMultipartUpload",
        "AbortMultipartUpload",
        "CopyObject",
        "DeleteObjects",
        "ListObjectVersions",
        "HeadObject",
    },
    "API Gateway": {
        "CreateAuthorizer",
        "GetAuthorizer",
        "DeleteAuthorizer",
        "CreateDomainName",
        "GetDomainName",
        "GetDomainNames",
        "DeleteDomainName",
        "GetApiMappings",
        "CreateApiMapping",
        "UpdateApiMapping",
        "DeleteApiMapping",
        "CreateBasePathMapping",
        "GetBasePathMappings",
    },
    "Secrets Manager": {
        "DescribeSecret",
        "PutSecretValue",
        "GetResourcePolicy",
    },
    "DynamoDB": {
        "DescribeContinuousBackups",
        "UpdateContinuousBackups",
    },
    "RDS (Postgres sidecar)": {
        "AddTagsToResource",
        "RemoveTagsFromResource",
        "ListTagsForResource",
        "DeleteDBSubnetGroup",
        "DescribeDBSubnetGroups",
        "DeleteDBParameterGroup",
        "DescribeDBParameterGroups",
        "DeleteDBInstance",
        "DescribeDBInstances",
        "DeleteDBProxy",
        "DescribeDBProxies",
    },
    "IAM": {
        "GetPolicyVersion",
        "ListRolePolicies",
        "ListInstanceProfilesForRole",
        "ListPolicyVersions",
    },
    "CloudFormation": {
        "DescribeStackResource",
        "GetTemplate",
        "ValidateTemplate",
    },
    "VPC (EC2 networking)": {
        "ModifyVpcAttribute",
        "DescribeVpcAttribute",
        "DeleteSecurityGroup",
        "CreateInternetGateway",
        "DeleteInternetGateway",
        "DetachInternetGateway",
        "DescribeInternetGateways",
        "AllocateAddress",
        "DescribeAddresses",
        "DisassociateAddress",
        "ReleaseAddress",
        "CreateNatGateway",
        "DescribeNatGateways",
        "DeleteNatGateway",
        "CreateNetworkAcl",
        "DescribeNetworkAcls",
        "DeleteNetworkAcl",
        "CreateNetworkAclEntry",
        "DeleteNetworkAclEntry",
        "ReplaceNetworkAclAssociation",
        "CreateRouteTable",
        "DeleteRouteTable",
        "DescribeRouteTables",
        "CreateRoute",
        "DeleteRoute",
        "DisassociateRouteTable",
        "CreateVpcEndpoint",
        "DescribeVpcEndpoints",
        "ModifyVpcEndpoint",
        "DeleteVpcEndpoints",
        "CreateTags",
        "DescribeTags",
        "DescribeNetworkInterfaces",
        "AuthorizeSecurityGroupIngress",
        "RevokeSecurityGroupIngress",
        "AuthorizeSecurityGroupEgress",
        "RevokeSecurityGroupEgress",
        "AttachInternetGateway",
        "AssociateRouteTable",
        "CreateSecurityGroup",
        "DescribeSecurityGroups",
    },
}

SKIP_HEADINGS = {
    "Summary",
    "Legend",
    "Verify scenario index",
    "Maintenance",
    "Related",
}

# Prose / HTTP / product words that look like CamelCase but are not matrix ops.
SKIP_TOKENS = {
    "Available",
    "Terraform",
    "Docker",
    "Console",
    "Standard",
    "SecureString",
    "FunctionUrl",
    "ContentType",
    "ZipFile",
    "MasterUsername",
    "ConnectionPoolConfig",
    "RequireTLS",
    "PerformanceInsights",
    "SecretString",
    "SecretBinary",
    "ForceDeleteWithoutRecovery",
    "ParameterFilters",
    "KeyConditionExpression",
    "FilterExpression",
    "ProjectionExpression",
    "UpdateExpression",
    "ConditionExpression",
    "ReturnValues",
    "ReturnConsumedCapacity",
    "ExclusiveStartKey",
    "LastEvaluatedKey",
    "ScanIndexForward",
    "TotalSegments",
    "RequestItems",
    "PutRequest",
    "DeleteRequest",
    "UnprocessedItems",
    "ExpressionAttributeNames",
    "ExpressionAttributeValues",
}

OP_TOKEN = re.compile(r"\b([A-Z][a-zA-Z0-9]*(?:[A-Z][a-zA-Z0-9]+)+)\b")

# Longest-first so Untag/Disassociate win over Tag/Associate.
_VERBS = tuple(
    sorted(
        (
            "Disassociate",
            "Associate",
            "Authorize",
            "Revoke",
            "Describe",
            "Delete",
            "Create",
            "Update",
            "Modify",
            "Attach",
            "Detach",
            "Allocate",
            "Release",
            "Replace",
            "Enable",
            "Disable",
            "Register",
            "Deregister",
            "Untag",
            "Tag",
            "List",
            "Get",
            "Put",
            "Set",
            "Start",
            "Stop",
            "Invoke",
            "Send",
            "Publish",
            "Subscribe",
            "Confirm",
            "Admin",
            "Initiate",
            "Respond",
            "Forgot",
            "Change",
            "Verify",
            "Add",
            "Remove",
            "Head",
            "Copy",
            "Restore",
            "Query",
            "Scan",
            "Complete",
            "Abort",
            "Upload",
            "Receive",
            "Purge",
            "Request",
            "Accept",
            "Reject",
            "Import",
            "Export",
            "Apply",
            "Validate",
            "Generate",
            "Decrypt",
            "Encrypt",
            "Schedule",
            "Cancel",
            "Assume",
            "Execute",
            "Batch",
            "Transact",
            "Global",
        ),
        key=len,
        reverse=True,
    )
)
_VERB_SET = set(_VERBS)


def _verb_and_rest(name: str) -> tuple[str, str] | None:
    for verb in _VERBS:
        if name.startswith(verb) and len(name) > len(verb) and name[len(verb)].isupper():
            return verb, name[len(verb):]
    return None


def tokens_from_op_cell(cell: str) -> set[str]:
    """Extract AWS-style op names, including CreateFoo / Describe / Delete."""
    cell = re.sub(r"`+", "", cell)
    cell = re.sub(r"\(.*?\)", " ", cell)
    found: set[str] = set()
    for group in re.split(r"\s*,\s*", cell):
        group = group.strip()
        if not group:
            continue
        composed = re.fullmatch(
            r"((?:[A-Z][a-z]+)(?:/[A-Z][a-z]+)+)\s+((?:[A-Z][a-zA-Z0-9]+)(?:/[A-Z][a-zA-Z0-9]+)+)",
            group,
        )
        if composed:
            verbs = composed.group(1).split("/")
            suffixes = composed.group(2).split("/")
            if all(v in _VERB_SET for v in verbs):
                expanded: list[str] = []
                stem = ""
                for i, suffix in enumerate(suffixes):
                    parts = re.findall(r"[A-Z][a-z0-9]*", suffix)
                    if i == 0 and len(parts) >= 2:
                        stem = "".join(parts[:-1])
                        expanded.append(suffix)
                    elif stem and len(parts) == 1:
                        expanded.append(stem + suffix)
                    else:
                        expanded.append(suffix)
                for verb in verbs:
                    for suffix in expanded:
                        found.add(verb + suffix)
                continue
        parts = [p.strip() for p in re.split(r"\s*/\s*", group) if p.strip()]
        group_ops: set[str] = set()
        first_suffix: str | None = None
        for part in parts:
            token_match = OP_TOKEN.search(part)
            if not token_match:
                continue
            token = token_match.group(1)
            split = _verb_and_rest(token)
            if split:
                if first_suffix is None:
                    first_suffix = split[1]
                group_ops.add(token)
        if first_suffix:
            for part in parts:
                word = re.sub(r"[^A-Za-z0-9].*$", "", part)
                if word in _VERB_SET:
                    group_ops.add(word + first_suffix)
        if not group_ops:
            for part in parts:
                for match in OP_TOKEN.finditer(part):
                    token = match.group(1)
                    if token in SKIP_TOKENS or _verb_and_rest(token) is None:
                        continue
                    group_ops.add(token)
        found |= group_ops
    return {tok for tok in found if tok not in SKIP_TOKENS}


def first_table(section: str) -> str | None:
    lines = section.splitlines()
    start = None
    for i, line in enumerate(lines):
        if line.startswith("|") and i + 1 < len(lines) and re.match(r"^\|\s*-+", lines[i + 1]):
            start = i
            break
    if start is None:
        return None
    rows = []
    for line in lines[start:]:
        if not line.startswith("|"):
            break
        rows.append(line)
    return "\n".join(rows)


def tokens_from_table(table: str) -> set[str]:
    lines = [ln for ln in table.splitlines() if ln.startswith("|")]
    if len(lines) < 2:
        return set()
    header = [c.strip() for c in lines[0].strip("|").split("|")]
    op_col = 0
    if header and header[0] in {"Area", "Need"}:
        op_col = 1 if len(header) > 1 else 0
    found: set[str] = set()
    for line in lines[2:]:
        cells = [c.strip() for c in line.strip("|").split("|")]
        if op_col >= len(cells):
            continue
        cell = cells[op_col]
        if re.search(r"(?i)terraform|simulith verify", cell):
            continue
        found |= tokens_from_op_cell(cell)
    return found


def parse_matrix_ops(text: str) -> dict[str, set[str]]:
    out: dict[str, set[str]] = {}
    for block in re.split(r"^## ", text, flags=re.M)[1:]:
        title = block.split("\n", 1)[0].strip()
        if title in SKIP_HEADINGS or "| Operation |" not in block:
            continue
        ops: set[str] = set()
        for line in block.splitlines():
            if not line.startswith("|"):
                continue
            cells = [c.strip() for c in line.strip("|").split("|")]
            if not cells or cells[0] in {"Operation", "---"}:
                continue
            if "available" not in line.lower():
                continue
            ops |= tokens_from_op_cell(cells[0])
        if ops:
            out[title] = ops
    return out


def guide_section(text: str, heading: str) -> str | None:
    pat = re.compile(
        rf"^## {re.escape(heading)}\s*\n(.*?)(?=^## |\Z)",
        re.M | re.S,
    )
    m = pat.search(text)
    return m.group(1) if m else None


def main() -> int:
    matrix_text = MATRIX.read_text(encoding="utf-8")
    matrix_ops = parse_matrix_ops(matrix_text)
    errors: list[str] = []

    for title, filename in GUIDES.items():
        path = DOCS / filename
        if not path.is_file():
            errors.append(f"missing guide: {filename}")
            continue
        text = path.read_text(encoding="utf-8")
        can = guide_section(text, "What you can do")
        cannot = guide_section(text, "What Simulith does not do")
        if can is None:
            errors.append(f"{filename}: missing ## What you can do")
        if cannot is None:
            errors.append(f"{filename}: missing ## What Simulith does not do")
        if can is None:
            continue
        table = first_table(can)
        if table is None:
            errors.append(f"{filename}: What you can do has no table")
            continue
        known = matrix_ops.get(title, set()) | GUIDE_EXTRAS.get(title, set())
        if not known:
            errors.append(f"{filename}: no matrix ops for {title!r}")
            continue
        claimed = tokens_from_table(table)
        extra = sorted(tok for tok in claimed if tok not in known)
        if extra:
            errors.append(
                f"{filename}: can-do ops not in matrix: {', '.join(extra)}"
            )

    if errors:
        print("FAIL: service scope vs matrix", file=sys.stderr)
        for e in errors:
            print(f"  - {e}", file=sys.stderr)
        return 1

    print(f"OK: {len(GUIDES)} service guides can/cannot match compatibility-matrix.md")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
