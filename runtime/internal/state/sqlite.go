package state

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/simulith/simulith/runtime/internal/config"

	_ "modernc.org/sqlite"
)

const schemaSQL = `
CREATE TABLE IF NOT EXISTS dynamodb_tables (
	name TEXT PRIMARY KEY,
	definition_json TEXT NOT NULL,
	created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE TABLE IF NOT EXISTS dynamodb_items (
	table_name TEXT NOT NULL,
	item_key TEXT NOT NULL,
	item_json TEXT NOT NULL,
	PRIMARY KEY (table_name, item_key)
);
CREATE TABLE IF NOT EXISTS dynamodb_streams (
	stream_arn TEXT PRIMARY KEY,
	table_name TEXT NOT NULL,
	stream_label TEXT NOT NULL,
	stream_status TEXT NOT NULL,
	stream_view_type TEXT NOT NULL,
	shard_id TEXT NOT NULL,
	starting_sequence TEXT NOT NULL,
	ending_sequence TEXT NOT NULL DEFAULT '',
	next_sequence INTEGER NOT NULL,
	key_schema_json TEXT NOT NULL,
	creation_request_date_time REAL NOT NULL,
	created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS dynamodb_streams_table ON dynamodb_streams(table_name, stream_status);
CREATE TABLE IF NOT EXISTS dynamodb_stream_records (
	stream_arn TEXT NOT NULL,
	sequence_number TEXT NOT NULL,
	record_json TEXT NOT NULL,
	PRIMARY KEY (stream_arn, sequence_number)
);
CREATE TABLE IF NOT EXISTS sqs_queues (
	name TEXT PRIMARY KEY,
	queue_url TEXT NOT NULL,
	attributes_json TEXT,
	tags_json TEXT NOT NULL DEFAULT '{}',
	created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE TABLE IF NOT EXISTS sqs_messages (
	message_id TEXT PRIMARY KEY,
	queue_name TEXT NOT NULL,
	body TEXT NOT NULL,
	attributes_json TEXT,
	md5_body TEXT NOT NULL,
	delay_seconds INTEGER NOT NULL DEFAULT 0,
	visible_after TEXT NOT NULL DEFAULT (datetime('now')),
	receive_count INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL DEFAULT (datetime('now')),
	receipt_handle TEXT,
	first_received_at TEXT,
	FOREIGN KEY (queue_name) REFERENCES sqs_queues(name)
);
CREATE INDEX IF NOT EXISTS idx_sqs_messages_queue_visible ON sqs_messages (queue_name, visible_after, created_at);
CREATE TABLE IF NOT EXISTS ssm_parameters (
	name TEXT PRIMARY KEY,
	type TEXT NOT NULL,
	value TEXT NOT NULL,
	version INTEGER NOT NULL DEFAULT 1,
	last_modified TEXT NOT NULL,
	data_type TEXT,
	tier TEXT NOT NULL DEFAULT 'Standard',
	tags_json TEXT
);
CREATE TABLE IF NOT EXISTS s3_buckets (
	name TEXT PRIMARY KEY,
	created_at TEXT NOT NULL DEFAULT (datetime('now')),
	notification_json TEXT
);
CREATE TABLE IF NOT EXISTS s3_objects (
	bucket TEXT NOT NULL,
	object_key TEXT NOT NULL,
	content_type TEXT NOT NULL DEFAULT 'application/octet-stream',
	etag TEXT NOT NULL,
	size INTEGER NOT NULL,
	updated_at TEXT NOT NULL,
	version_id TEXT NOT NULL DEFAULT 'null',
	PRIMARY KEY (bucket, object_key),
	FOREIGN KEY (bucket) REFERENCES s3_buckets(name)
);
CREATE TABLE IF NOT EXISTS s3_multipart_uploads (
	upload_id TEXT PRIMARY KEY,
	bucket TEXT NOT NULL,
	object_key TEXT NOT NULL,
	content_type TEXT NOT NULL DEFAULT 'application/octet-stream',
	created_at TEXT NOT NULL,
	FOREIGN KEY (bucket) REFERENCES s3_buckets(name)
);
CREATE TABLE IF NOT EXISTS s3_multipart_parts (
	upload_id TEXT NOT NULL,
	part_number INTEGER NOT NULL,
	etag TEXT NOT NULL,
	size INTEGER NOT NULL,
	PRIMARY KEY (upload_id, part_number),
	FOREIGN KEY (upload_id) REFERENCES s3_multipart_uploads(upload_id)
);
CREATE TABLE IF NOT EXISTS lambda_functions (
	function_name    TEXT PRIMARY KEY,
	function_arn     TEXT NOT NULL,
	runtime          TEXT NOT NULL,
	handler          TEXT NOT NULL,
	role             TEXT NOT NULL,
	description      TEXT NOT NULL DEFAULT '',
	code_size        INTEGER NOT NULL DEFAULT 0,
	code_sha256      TEXT NOT NULL DEFAULT '',
	timeout          INTEGER NOT NULL DEFAULT 3,
	memory_size      INTEGER NOT NULL DEFAULT 128,
	environment_json TEXT,
	layers_json      TEXT,
	state            TEXT NOT NULL DEFAULT 'Active',
	revision_id      TEXT NOT NULL,
	last_modified    TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE TABLE IF NOT EXISTS lambda_event_source_mappings (
	uuid             TEXT PRIMARY KEY,
	function_name    TEXT NOT NULL,
	event_source_arn TEXT NOT NULL,
	batch_size       INTEGER NOT NULL DEFAULT 10,
	enabled          INTEGER NOT NULL DEFAULT 1,
	state            TEXT NOT NULL DEFAULT 'Enabled',
	last_modified    TEXT NOT NULL DEFAULT (datetime('now')),
	last_stream_sequence TEXT NOT NULL DEFAULT '',
	FOREIGN KEY (function_name) REFERENCES lambda_functions(function_name)
);
CREATE TABLE IF NOT EXISTS lambda_function_urls (
	function_name TEXT PRIMARY KEY,
	url_id        TEXT NOT NULL,
	auth_type     TEXT NOT NULL DEFAULT 'NONE',
	created_at    TEXT NOT NULL DEFAULT (datetime('now')),
	FOREIGN KEY (function_name) REFERENCES lambda_functions(function_name)
);
CREATE TABLE IF NOT EXISTS lambda_permissions (
	function_name TEXT NOT NULL,
	statement_id  TEXT NOT NULL,
	action        TEXT NOT NULL,
	principal     TEXT NOT NULL,
	source_arn    TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (function_name, statement_id),
	FOREIGN KEY (function_name) REFERENCES lambda_functions(function_name)
);
CREATE TABLE IF NOT EXISTS lambda_layer_versions (
	layer_name               TEXT NOT NULL,
	version                  INTEGER NOT NULL,
	layer_arn                TEXT NOT NULL,
	compatible_runtimes_json TEXT,
	description              TEXT NOT NULL DEFAULT '',
	code_size                INTEGER NOT NULL DEFAULT 0,
	code_sha256              TEXT NOT NULL DEFAULT '',
	created_at               TEXT NOT NULL DEFAULT (datetime('now')),
	PRIMARY KEY (layer_name, version)
);
CREATE TABLE IF NOT EXISTS lambda_function_versions (
	function_name TEXT NOT NULL,
	version       INTEGER NOT NULL,
	version_arn   TEXT NOT NULL,
	description   TEXT NOT NULL DEFAULT '',
	runtime       TEXT NOT NULL DEFAULT '',
	handler       TEXT NOT NULL DEFAULT '',
	role          TEXT NOT NULL DEFAULT '',
	code_size     INTEGER NOT NULL DEFAULT 0,
	code_sha256   TEXT NOT NULL DEFAULT '',
	timeout       INTEGER NOT NULL DEFAULT 3,
	memory_size   INTEGER NOT NULL DEFAULT 128,
	created_at    TEXT NOT NULL DEFAULT (datetime('now')),
	PRIMARY KEY (function_name, version)
);
CREATE TABLE IF NOT EXISTS secretsmanager_secrets (
	arn            TEXT PRIMARY KEY,
	name           TEXT NOT NULL UNIQUE,
	secret_string  TEXT NOT NULL,
	description    TEXT NOT NULL DEFAULT '',
	version_id     TEXT NOT NULL,
	tags_json      TEXT NOT NULL DEFAULT '{}',
	created_at     TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS cognito_user_pools (
	id              TEXT PRIMARY KEY,
	name            TEXT NOT NULL,
	arn             TEXT NOT NULL UNIQUE,
	config_json     TEXT NOT NULL DEFAULT '{}',
	jwks_json       TEXT NOT NULL,
	private_key_pem TEXT NOT NULL,
	tags_json       TEXT NOT NULL DEFAULT '{}',
	created_at      TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS cognito_user_pool_clients (
	client_id    TEXT PRIMARY KEY,
	user_pool_id TEXT NOT NULL,
	client_name  TEXT NOT NULL,
	config_json  TEXT NOT NULL DEFAULT '{}',
	created_at   TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS cognito_user_groups (
	user_pool_id TEXT NOT NULL,
	group_name   TEXT NOT NULL,
	description  TEXT NOT NULL DEFAULT '',
	precedence   INTEGER,
	created_at   TEXT NOT NULL,
	PRIMARY KEY (user_pool_id, group_name)
);
CREATE TABLE IF NOT EXISTS cognito_user_pool_domains (
	domain       TEXT PRIMARY KEY,
	user_pool_id TEXT NOT NULL UNIQUE,
	created_at   TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS cognito_users (
	user_pool_id     TEXT NOT NULL,
	username         TEXT NOT NULL,
	sub              TEXT NOT NULL,
	enabled          INTEGER NOT NULL DEFAULT 1,
	user_status      TEXT NOT NULL,
	password         TEXT NOT NULL DEFAULT '',
	attributes_json  TEXT NOT NULL DEFAULT '[]',
	created_at       TEXT NOT NULL,
	updated_at       TEXT NOT NULL,
	PRIMARY KEY (user_pool_id, username)
);
CREATE TABLE IF NOT EXISTS ses_identities (
	identity            TEXT PRIMARY KEY,
	verification_status TEXT NOT NULL DEFAULT 'Success',
	created_at          TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS ses_templates (
	name       TEXT PRIMARY KEY,
	subject    TEXT NOT NULL DEFAULT '',
	html_part  TEXT NOT NULL DEFAULT '',
	text_part  TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS ses_outbox (
	message_id     TEXT PRIMARY KEY,
	source         TEXT NOT NULL DEFAULT '',
	destinations   TEXT NOT NULL DEFAULT '[]',
	subject        TEXT NOT NULL DEFAULT '',
	html_body      TEXT NOT NULL DEFAULT '',
	text_body      TEXT NOT NULL DEFAULT '',
	raw_data       TEXT NOT NULL DEFAULT '',
	template_name  TEXT NOT NULL DEFAULT '',
	template_data  TEXT NOT NULL DEFAULT '',
	created_at     TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS apigateway_rest_apis (
	id               TEXT PRIMARY KEY,
	name             TEXT NOT NULL,
	description      TEXT NOT NULL DEFAULT '',
	root_resource_id TEXT NOT NULL DEFAULT '',
	created_at       TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE TABLE IF NOT EXISTS apigateway_resources (
	id          TEXT PRIMARY KEY,
	rest_api_id TEXT NOT NULL,
	parent_id   TEXT NOT NULL,
	path_part   TEXT NOT NULL DEFAULT '',
	path        TEXT NOT NULL,
	UNIQUE (rest_api_id, parent_id, path_part)
);
CREATE TABLE IF NOT EXISTS apigateway_methods (
	rest_api_id         TEXT NOT NULL,
	resource_id         TEXT NOT NULL,
	http_method         TEXT NOT NULL,
	authorization_type  TEXT NOT NULL DEFAULT 'NONE',
	api_key_required    INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (rest_api_id, resource_id, http_method)
);
CREATE TABLE IF NOT EXISTS apigateway_integrations (
	rest_api_id              TEXT NOT NULL,
	resource_id              TEXT NOT NULL,
	http_method              TEXT NOT NULL,
	type                     TEXT NOT NULL,
	integration_http_method  TEXT NOT NULL DEFAULT '',
	uri                      TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (rest_api_id, resource_id, http_method)
);
CREATE TABLE IF NOT EXISTS apigateway_deployments (
	id          TEXT PRIMARY KEY,
	rest_api_id TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	created_at  TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE TABLE IF NOT EXISTS apigateway_stages (
	rest_api_id   TEXT NOT NULL,
	stage_name    TEXT NOT NULL,
	deployment_id TEXT NOT NULL,
	created_at    TEXT NOT NULL DEFAULT (datetime('now')),
	PRIMARY KEY (rest_api_id, stage_name)
);
CREATE TABLE IF NOT EXISTS apigateway_authorizers (
	id                              TEXT PRIMARY KEY,
	rest_api_id                     TEXT NOT NULL,
	name                            TEXT NOT NULL,
	type                            TEXT NOT NULL,
	authorizer_uri                  TEXT NOT NULL,
	identity_source                 TEXT NOT NULL DEFAULT '',
	authorizer_result_ttl_in_seconds INTEGER NOT NULL DEFAULT 300
);
CREATE TABLE IF NOT EXISTS apigateway_domain_names (
	domain_name                  TEXT PRIMARY KEY,
	endpoint_type                TEXT NOT NULL DEFAULT 'REGIONAL',
	certificate_arn              TEXT NOT NULL DEFAULT '',
	security_policy              TEXT NOT NULL DEFAULT 'TLS_1_2',
	regional_domain_name         TEXT NOT NULL DEFAULT '',
	regional_hosted_zone_id      TEXT NOT NULL DEFAULT '',
	distribution_domain_name     TEXT NOT NULL DEFAULT '',
	distribution_hosted_zone_id    TEXT NOT NULL DEFAULT '',
	domain_name_status           TEXT NOT NULL DEFAULT 'AVAILABLE',
	created_at                   TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS apigateway_api_mappings (
	api_mapping_id  TEXT PRIMARY KEY,
	domain_name     TEXT NOT NULL,
	api_id          TEXT NOT NULL,
	api_mapping_key TEXT NOT NULL DEFAULT '',
	stage           TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS apigateway_base_path_mappings (
	domain_name  TEXT NOT NULL,
	base_path    TEXT NOT NULL DEFAULT '(none)',
	rest_api_id  TEXT NOT NULL,
	stage        TEXT NOT NULL,
	PRIMARY KEY (domain_name, base_path)
);
CREATE TABLE IF NOT EXISTS eventbridge_buses (
	name       TEXT PRIMARY KEY,
	arn        TEXT NOT NULL UNIQUE,
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS eventbridge_rules (
	event_bus_name      TEXT NOT NULL DEFAULT 'default',
	name                TEXT NOT NULL,
	arn                 TEXT NOT NULL UNIQUE,
	schedule_expression TEXT NOT NULL DEFAULT '',
	event_pattern       TEXT NOT NULL DEFAULT '',
	state               TEXT NOT NULL DEFAULT 'ENABLED',
	description         TEXT NOT NULL DEFAULT '',
	last_invoked_at     TEXT NOT NULL DEFAULT '',
	created_at          TEXT NOT NULL,
	PRIMARY KEY (event_bus_name, name)
);
CREATE TABLE IF NOT EXISTS eventbridge_targets (
	event_bus_name TEXT NOT NULL DEFAULT 'default',
	rule_name      TEXT NOT NULL,
	target_id      TEXT NOT NULL,
	arn            TEXT NOT NULL,
	input_json     TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (event_bus_name, rule_name, target_id)
);
CREATE TABLE IF NOT EXISTS eventbridge_archives (
	name             TEXT PRIMARY KEY,
	arn              TEXT NOT NULL UNIQUE,
	event_bus_name   TEXT NOT NULL,
	event_source_arn TEXT NOT NULL,
	event_pattern    TEXT NOT NULL,
	description      TEXT NOT NULL DEFAULT '',
	state            TEXT NOT NULL DEFAULT 'ENABLED',
	retention_days   INTEGER NOT NULL DEFAULT 7,
	event_count      INTEGER NOT NULL DEFAULT 0,
	size_bytes       INTEGER NOT NULL DEFAULT 0,
	creation_time    TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS eventbridge_archive_events (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	archive_name TEXT NOT NULL,
	event_id     TEXT NOT NULL,
	event_time   TEXT NOT NULL,
	source       TEXT NOT NULL,
	detail_type  TEXT NOT NULL,
	detail       TEXT NOT NULL,
	payload_json TEXT NOT NULL,
	FOREIGN KEY (archive_name) REFERENCES eventbridge_archives(name) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_eventbridge_archive_events_time
	ON eventbridge_archive_events (archive_name, event_time);
CREATE TABLE IF NOT EXISTS eventbridge_replays (
	replay_name      TEXT PRIMARY KEY,
	replay_arn       TEXT NOT NULL UNIQUE,
	archive_name     TEXT NOT NULL,
	archive_arn      TEXT NOT NULL,
	state            TEXT NOT NULL,
	event_start_time TEXT NOT NULL,
	event_end_time   TEXT NOT NULL DEFAULT '',
	destination_bus  TEXT NOT NULL DEFAULT '',
	creation_time    TEXT NOT NULL,
	replay_start     TEXT NOT NULL DEFAULT '',
	replay_end       TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS schemas_registries (
	name        TEXT PRIMARY KEY,
	arn         TEXT NOT NULL UNIQUE,
	description TEXT NOT NULL DEFAULT '',
	created_at  TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS schemas_items (
	registry_name  TEXT NOT NULL,
	schema_name    TEXT NOT NULL,
	arn            TEXT NOT NULL UNIQUE,
	type           TEXT NOT NULL,
	description    TEXT NOT NULL DEFAULT '',
	content        TEXT NOT NULL,
	schema_version TEXT NOT NULL DEFAULT '1',
	version_count  INTEGER NOT NULL DEFAULT 1,
	last_modified  TEXT NOT NULL,
	PRIMARY KEY (registry_name, schema_name),
	FOREIGN KEY (registry_name) REFERENCES schemas_registries(name) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS schemas_discoverers (
	discoverer_id   TEXT PRIMARY KEY,
	discoverer_arn  TEXT NOT NULL UNIQUE,
	source_arn      TEXT NOT NULL,
	event_bus_name  TEXT NOT NULL,
	description     TEXT NOT NULL DEFAULT '',
	state           TEXT NOT NULL DEFAULT 'STOPPED',
	cross_account   INTEGER NOT NULL DEFAULT 1,
	created_at      TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS cloudwatch_log_groups (
	name              TEXT PRIMARY KEY,
	arn               TEXT NOT NULL,
	retention_in_days INTEGER,
	creation_time_ms  INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS cloudwatch_log_streams (
	log_group_name            TEXT NOT NULL,
	name                      TEXT NOT NULL,
	arn                       TEXT NOT NULL,
	creation_time_ms          INTEGER NOT NULL,
	first_event_timestamp_ms  INTEGER NOT NULL DEFAULT 0,
	last_event_timestamp_ms   INTEGER NOT NULL DEFAULT 0,
	last_ingestion_time_ms    INTEGER NOT NULL DEFAULT 0,
	upload_sequence_token     TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (log_group_name, name),
	FOREIGN KEY (log_group_name) REFERENCES cloudwatch_log_groups(name) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS cloudwatch_log_events (
	id                INTEGER PRIMARY KEY AUTOINCREMENT,
	log_group_name    TEXT NOT NULL,
	log_stream_name   TEXT NOT NULL,
	timestamp_ms      INTEGER NOT NULL,
	message           TEXT NOT NULL,
	ingestion_time_ms INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_cloudwatch_log_events_stream
	ON cloudwatch_log_events (log_group_name, log_stream_name, timestamp_ms);
CREATE TABLE IF NOT EXISTS cloudwatch_metric_datapoints (
	id              INTEGER PRIMARY KEY AUTOINCREMENT,
	namespace       TEXT NOT NULL,
	metric_name     TEXT NOT NULL,
	dimensions_json TEXT NOT NULL DEFAULT '[]',
	timestamp_ms    INTEGER NOT NULL,
	value           REAL NOT NULL,
	unit            TEXT NOT NULL DEFAULT 'None'
);
CREATE INDEX IF NOT EXISTS idx_cloudwatch_metric_datapoints_lookup
	ON cloudwatch_metric_datapoints (namespace, metric_name, dimensions_json, timestamp_ms);
CREATE TABLE IF NOT EXISTS sns_topics (
	topic_arn   TEXT PRIMARY KEY,
	topic_name  TEXT NOT NULL UNIQUE,
	created_at  TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS sns_messages (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	topic_arn    TEXT NOT NULL,
	message_id   TEXT NOT NULL UNIQUE,
	subject      TEXT NOT NULL DEFAULT '',
	body         TEXT NOT NULL,
	published_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_sns_messages_topic_arn ON sns_messages (topic_arn);
CREATE TABLE IF NOT EXISTS sns_subscriptions (
	subscription_arn TEXT PRIMARY KEY,
	topic_arn        TEXT NOT NULL,
	protocol         TEXT NOT NULL,
	endpoint         TEXT NOT NULL,
	owner            TEXT NOT NULL,
	created_at       TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_sns_subscriptions_topic_arn ON sns_subscriptions (topic_arn);
CREATE TABLE IF NOT EXISTS cloudwatch_alarms (
	alarm_name                      TEXT PRIMARY KEY,
	alarm_description               TEXT NOT NULL DEFAULT '',
	actions_enabled                 INTEGER NOT NULL DEFAULT 1,
	ok_actions_json                 TEXT NOT NULL DEFAULT '[]',
	alarm_actions_json              TEXT NOT NULL DEFAULT '[]',
	insufficient_data_actions_json  TEXT NOT NULL DEFAULT '[]',
	state_value                     TEXT NOT NULL DEFAULT 'INSUFFICIENT_DATA',
	state_reason                    TEXT NOT NULL DEFAULT '',
	state_updated_ms                INTEGER NOT NULL,
	metric_name                     TEXT NOT NULL,
	namespace                       TEXT NOT NULL,
	statistic                       TEXT NOT NULL,
	dimensions_json                 TEXT NOT NULL DEFAULT '[]',
	period                          INTEGER NOT NULL,
	evaluation_periods              INTEGER NOT NULL,
	datapoints_to_alarm             INTEGER NOT NULL DEFAULT 0,
	threshold                       REAL NOT NULL,
	comparison_operator             TEXT NOT NULL,
	treat_missing_data              TEXT NOT NULL DEFAULT 'missing',
	unit                            TEXT NOT NULL DEFAULT 'None'
);
CREATE TABLE IF NOT EXISTS cloudwatch_dashboards (
	dashboard_name   TEXT PRIMARY KEY,
	dashboard_body   TEXT NOT NULL,
	last_modified_ms INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS ec2_vpcs (
	vpc_id                 TEXT PRIMARY KEY,
	cidr_block             TEXT NOT NULL,
	state                  TEXT NOT NULL DEFAULT 'available',
	enable_dns_support     INTEGER NOT NULL DEFAULT 1,
	enable_dns_hostnames   INTEGER NOT NULL DEFAULT 0,
	default_route_table_id TEXT NOT NULL DEFAULT '',
	default_network_acl_id TEXT NOT NULL DEFAULT '',
	owner_id               TEXT NOT NULL DEFAULT '000000000000',
	tags_json              TEXT NOT NULL DEFAULT '{}',
	created_at             TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS ec2_subnets (
	subnet_id                   TEXT PRIMARY KEY,
	vpc_id                      TEXT NOT NULL,
	cidr_block                  TEXT NOT NULL,
	availability_zone           TEXT NOT NULL DEFAULT 'us-east-1a',
	map_public_ip_on_launch     INTEGER NOT NULL DEFAULT 0,
	state                       TEXT NOT NULL DEFAULT 'available',
	available_ip_address_count  INTEGER NOT NULL DEFAULT 251,
	tags_json                   TEXT NOT NULL DEFAULT '{}',
	created_at                  TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS ec2_security_groups (
	group_id    TEXT PRIMARY KEY,
	vpc_id      TEXT NOT NULL,
	group_name  TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	tags_json   TEXT NOT NULL DEFAULT '{}',
	created_at  TEXT NOT NULL,
	UNIQUE (vpc_id, group_name)
);
CREATE TABLE IF NOT EXISTS ec2_security_group_rules (
	rule_id         TEXT PRIMARY KEY,
	group_id        TEXT NOT NULL,
	is_egress       INTEGER NOT NULL DEFAULT 0,
	ip_protocol     TEXT NOT NULL,
	from_port       INTEGER NOT NULL DEFAULT -1,
	to_port         INTEGER NOT NULL DEFAULT -1,
	cidr_ipv4       TEXT NOT NULL DEFAULT '',
	source_group_id TEXT NOT NULL DEFAULT '',
	description     TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS ec2_internet_gateways (
	igw_id     TEXT PRIMARY KEY,
	vpc_id     TEXT NOT NULL DEFAULT '',
	state      TEXT NOT NULL DEFAULT 'available',
	tags_json  TEXT NOT NULL DEFAULT '{}',
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS ec2_route_tables (
	route_table_id TEXT PRIMARY KEY,
	vpc_id         TEXT NOT NULL,
	main           INTEGER NOT NULL DEFAULT 0,
	tags_json      TEXT NOT NULL DEFAULT '{}',
	created_at     TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS ec2_routes (
	route_table_id    TEXT NOT NULL,
	destination_cidr  TEXT NOT NULL,
	gateway_id        TEXT NOT NULL DEFAULT '',
	nat_gateway_id    TEXT NOT NULL DEFAULT '',
	state             TEXT NOT NULL DEFAULT 'active',
	PRIMARY KEY (route_table_id, destination_cidr)
);
CREATE TABLE IF NOT EXISTS ec2_route_table_associations (
	association_id  TEXT PRIMARY KEY,
	route_table_id  TEXT NOT NULL,
	subnet_id       TEXT NOT NULL DEFAULT '',
	main            INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS ec2_vpc_endpoints (
	vpc_endpoint_id              TEXT PRIMARY KEY,
	vpc_id                       TEXT NOT NULL,
	service_name                 TEXT NOT NULL,
	endpoint_type                TEXT NOT NULL DEFAULT 'Gateway',
	state                        TEXT NOT NULL DEFAULT 'available',
	route_table_ids_json         TEXT NOT NULL DEFAULT '[]',
	subnet_ids_json              TEXT NOT NULL DEFAULT '[]',
	security_group_ids_json      TEXT NOT NULL DEFAULT '[]',
	network_interface_ids_json   TEXT NOT NULL DEFAULT '[]',
	private_dns_enabled          INTEGER NOT NULL DEFAULT 0,
	tags_json                    TEXT NOT NULL DEFAULT '{}',
	created_at                   TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS ec2_addresses (
	allocation_id         TEXT PRIMARY KEY,
	public_ip             TEXT NOT NULL,
	domain                TEXT NOT NULL DEFAULT 'vpc',
	association_id        TEXT NOT NULL DEFAULT '',
	network_interface_id  TEXT NOT NULL DEFAULT '',
	private_ip            TEXT NOT NULL DEFAULT '',
	nat_gateway_id        TEXT NOT NULL DEFAULT '',
	tags_json             TEXT NOT NULL DEFAULT '{}',
	created_at            TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS ec2_nat_gateways (
	nat_gateway_id        TEXT PRIMARY KEY,
	subnet_id             TEXT NOT NULL,
	vpc_id                TEXT NOT NULL,
	state                 TEXT NOT NULL DEFAULT 'available',
	allocation_id         TEXT NOT NULL DEFAULT '',
	network_interface_id  TEXT NOT NULL DEFAULT '',
	private_ip            TEXT NOT NULL DEFAULT '',
	public_ip             TEXT NOT NULL DEFAULT '',
	connectivity_type     TEXT NOT NULL DEFAULT 'public',
	tags_json             TEXT NOT NULL DEFAULT '{}',
	created_at            TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS ec2_network_acls (
	network_acl_id TEXT PRIMARY KEY,
	vpc_id         TEXT NOT NULL,
	is_default     INTEGER NOT NULL DEFAULT 0,
	owner_id       TEXT NOT NULL DEFAULT '000000000000',
	tags_json      TEXT NOT NULL DEFAULT '{}',
	created_at     TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS ec2_network_acl_entries (
	network_acl_id  TEXT NOT NULL,
	rule_number     INTEGER NOT NULL,
	is_egress       INTEGER NOT NULL DEFAULT 0,
	protocol        TEXT NOT NULL,
	rule_action     TEXT NOT NULL,
	cidr_block      TEXT NOT NULL DEFAULT '',
	ipv6_cidr_block TEXT NOT NULL DEFAULT '',
	from_port       INTEGER NOT NULL DEFAULT 0,
	to_port         INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (network_acl_id, rule_number, is_egress)
);
CREATE TABLE IF NOT EXISTS ec2_network_acl_associations (
	association_id TEXT PRIMARY KEY,
	network_acl_id TEXT NOT NULL,
	subnet_id      TEXT NOT NULL UNIQUE
);
CREATE TABLE IF NOT EXISTS ec2_instances (
	instance_id               TEXT PRIMARY KEY,
	reservation_id            TEXT NOT NULL,
	image_id                  TEXT NOT NULL,
	instance_type             TEXT NOT NULL DEFAULT 't3.micro',
	state                     TEXT NOT NULL DEFAULT 'running',
	subnet_id                 TEXT NOT NULL DEFAULT '',
	vpc_id                    TEXT NOT NULL DEFAULT '',
	security_group_ids_json   TEXT NOT NULL DEFAULT '[]',
	private_ip_address        TEXT NOT NULL DEFAULT '',
	availability_zone         TEXT NOT NULL DEFAULT '',
	key_name                  TEXT NOT NULL DEFAULT '',
	tags_json                 TEXT NOT NULL DEFAULT '{}',
	created_at                TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS ec2_volumes (
	volume_id          TEXT PRIMARY KEY,
	size_gib           INTEGER NOT NULL,
	availability_zone  TEXT NOT NULL,
	volume_type        TEXT NOT NULL DEFAULT 'gp3',
	state              TEXT NOT NULL DEFAULT 'available',
	snapshot_id        TEXT NOT NULL DEFAULT '',
	encrypted          INTEGER NOT NULL DEFAULT 0,
	instance_id        TEXT NOT NULL DEFAULT '',
	device_name        TEXT NOT NULL DEFAULT '',
	tags_json          TEXT NOT NULL DEFAULT '{}',
	created_at         TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS rds_db_subnet_groups (
	name            TEXT PRIMARY KEY,
	description     TEXT NOT NULL DEFAULT '',
	subnet_ids_json TEXT NOT NULL DEFAULT '[]',
	arn             TEXT NOT NULL,
	created_at      TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS rds_db_parameter_groups (
	name             TEXT PRIMARY KEY,
	family           TEXT NOT NULL,
	description      TEXT NOT NULL DEFAULT '',
	arn              TEXT NOT NULL,
	created_at       TEXT NOT NULL,
	parameters_json  TEXT NOT NULL DEFAULT '[]'
);
CREATE TABLE IF NOT EXISTS rds_db_instances (
	identifier                  TEXT PRIMARY KEY,
	resource_id                 TEXT NOT NULL UNIQUE,
	arn                         TEXT NOT NULL,
	engine                      TEXT NOT NULL,
	engine_version              TEXT NOT NULL DEFAULT '',
	instance_class              TEXT NOT NULL DEFAULT 'db.t3.micro',
	allocated_storage           INTEGER NOT NULL DEFAULT 20,
	storage_type                TEXT NOT NULL DEFAULT 'gp3',
	storage_encrypted           INTEGER NOT NULL DEFAULT 0,
	db_name                     TEXT NOT NULL DEFAULT '',
	master_username             TEXT NOT NULL DEFAULT '',
	master_password             TEXT NOT NULL DEFAULT '',
	port                        INTEGER NOT NULL DEFAULT 5432,
	subnet_group_name           TEXT NOT NULL DEFAULT '',
	vpc_security_group_ids_json TEXT NOT NULL DEFAULT '[]',
	parameter_group_name        TEXT NOT NULL DEFAULT '',
	publicly_accessible         INTEGER NOT NULL DEFAULT 0,
	status                      TEXT NOT NULL DEFAULT 'available',
	endpoint_address            TEXT NOT NULL DEFAULT '',
	endpoint_port               INTEGER NOT NULL DEFAULT 5432,
	container_name              TEXT NOT NULL DEFAULT '',
	host_port                   INTEGER NOT NULL DEFAULT 0,
	skip_final_snapshot         INTEGER NOT NULL DEFAULT 1,
	created_at                  TEXT NOT NULL,
	settings_json               TEXT NOT NULL DEFAULT '{}'
);
CREATE TABLE IF NOT EXISTS rds_db_proxies (
	name                         TEXT PRIMARY KEY,
	arn                          TEXT NOT NULL,
	engine_family                TEXT NOT NULL,
	role_arn                     TEXT NOT NULL,
	vpc_subnet_ids_json          TEXT NOT NULL DEFAULT '[]',
	vpc_security_group_ids_json  TEXT NOT NULL DEFAULT '[]',
	require_tls                  INTEGER NOT NULL DEFAULT 1,
	auths_json                   TEXT NOT NULL DEFAULT '[]',
	status                       TEXT NOT NULL DEFAULT 'available',
	endpoint_address             TEXT NOT NULL DEFAULT '',
	endpoint_port                INTEGER NOT NULL DEFAULT 0,
	target_group_name            TEXT NOT NULL DEFAULT 'default',
	created_at                   TEXT NOT NULL,
	settings_json                TEXT NOT NULL DEFAULT '{}'
);
CREATE TABLE IF NOT EXISTS rds_db_proxy_targets (
	proxy_name               TEXT NOT NULL,
	target_group_name        TEXT NOT NULL,
	db_instance_identifier   TEXT NOT NULL,
	port                     INTEGER NOT NULL DEFAULT 5432,
	target_type              TEXT NOT NULL DEFAULT 'RDS_INSTANCE',
	registered_at            TEXT NOT NULL,
	PRIMARY KEY (proxy_name, target_group_name, db_instance_identifier)
);
CREATE TABLE IF NOT EXISTS iam_roles (
	name                TEXT PRIMARY KEY,
	path                TEXT NOT NULL DEFAULT '/',
	role_id             TEXT NOT NULL UNIQUE,
	arn                 TEXT NOT NULL UNIQUE,
	assume_role_policy  TEXT NOT NULL,
	description         TEXT NOT NULL DEFAULT '',
	max_session_duration INTEGER NOT NULL DEFAULT 3600,
	created_at          TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS iam_policies (
	name                TEXT PRIMARY KEY,
	path                TEXT NOT NULL DEFAULT '/',
	policy_id           TEXT NOT NULL UNIQUE,
	arn                 TEXT NOT NULL UNIQUE,
	document            TEXT NOT NULL,
	description         TEXT NOT NULL DEFAULT '',
	default_version_id  TEXT NOT NULL DEFAULT 'v1',
	created_at          TEXT NOT NULL,
	updated_at          TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS iam_role_policy_attachments (
	role_name   TEXT NOT NULL,
	policy_arn  TEXT NOT NULL,
	PRIMARY KEY (role_name, policy_arn)
);
CREATE TABLE IF NOT EXISTS iam_role_inline_policies (
	role_name   TEXT NOT NULL,
	policy_name TEXT NOT NULL,
	document    TEXT NOT NULL,
	PRIMARY KEY (role_name, policy_name)
);
CREATE TABLE IF NOT EXISTS iam_role_tags (
	role_name  TEXT NOT NULL,
	tag_key    TEXT NOT NULL,
	tag_value  TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (role_name, tag_key)
);
CREATE TABLE IF NOT EXISTS iam_policy_tags (
	policy_arn TEXT NOT NULL,
	tag_key    TEXT NOT NULL,
	tag_value  TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (policy_arn, tag_key)
);
CREATE TABLE IF NOT EXISTS cfn_stacks (
	stack_id           TEXT PRIMARY KEY,
	stack_name         TEXT NOT NULL UNIQUE,
	stack_arn          TEXT NOT NULL UNIQUE,
	template_body      TEXT NOT NULL,
	parameters_json    TEXT NOT NULL DEFAULT '[]',
	capabilities_json  TEXT NOT NULL DEFAULT '[]',
	disable_rollback   INTEGER NOT NULL DEFAULT 0,
	status             TEXT NOT NULL,
	status_reason      TEXT NOT NULL DEFAULT '',
	creation_time      TEXT NOT NULL,
	last_updated_time  TEXT NOT NULL,
	parent_stack_name  TEXT NOT NULL DEFAULT '',
	root_stack_name    TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS cfn_stack_events (
	event_id               TEXT PRIMARY KEY,
	stack_id               TEXT NOT NULL,
	stack_name             TEXT NOT NULL,
	timestamp              TEXT NOT NULL,
	resource_status        TEXT NOT NULL,
	resource_type          TEXT NOT NULL DEFAULT 'AWS::CloudFormation::Stack',
	logical_resource_id    TEXT NOT NULL DEFAULT '',
	physical_resource_id   TEXT NOT NULL DEFAULT '',
	resource_status_reason TEXT NOT NULL DEFAULT '',
	FOREIGN KEY (stack_name) REFERENCES cfn_stacks(stack_name)
);
CREATE INDEX IF NOT EXISTS idx_cfn_stack_events_stack_name ON cfn_stack_events (stack_name, timestamp DESC);
CREATE TABLE IF NOT EXISTS cfn_stack_resources (
	stack_name           TEXT NOT NULL,
	logical_resource_id  TEXT NOT NULL,
	physical_resource_id TEXT NOT NULL,
	resource_type        TEXT NOT NULL,
	status               TEXT NOT NULL,
	status_reason        TEXT NOT NULL DEFAULT '',
	properties_json      TEXT NOT NULL DEFAULT '{}',
	PRIMARY KEY (stack_name, logical_resource_id),
	FOREIGN KEY (stack_name) REFERENCES cfn_stacks(stack_name)
);
CREATE TABLE IF NOT EXISTS kms_keys (
	key_id            TEXT PRIMARY KEY,
	arn               TEXT NOT NULL UNIQUE,
	description       TEXT NOT NULL DEFAULT '',
	enabled           INTEGER NOT NULL DEFAULT 1,
	key_usage         TEXT NOT NULL DEFAULT 'ENCRYPT_DECRYPT',
	key_spec          TEXT NOT NULL DEFAULT 'SYMMETRIC_DEFAULT',
	rotation_enabled  INTEGER NOT NULL DEFAULT 0,
	tags_json         TEXT NOT NULL DEFAULT '{}',
	created_at        TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS kms_aliases (
	alias_name    TEXT PRIMARY KEY,
	target_key_id TEXT NOT NULL,
	arn           TEXT NOT NULL UNIQUE,
	created_at    TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS route53_hosted_zones (
	zone_id           TEXT PRIMARY KEY,
	name              TEXT NOT NULL,
	caller_reference  TEXT NOT NULL UNIQUE,
	private_zone      INTEGER NOT NULL DEFAULT 0,
	comment           TEXT NOT NULL DEFAULT '',
	created_at        TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS route53_resource_record_sets (
	zone_id       TEXT NOT NULL,
	name          TEXT NOT NULL,
	type          TEXT NOT NULL,
	ttl           INTEGER NOT NULL,
	records_json  TEXT NOT NULL,
	PRIMARY KEY (zone_id, name, type)
);
CREATE TABLE IF NOT EXISTS acm_certificates (
	certificate_arn                 TEXT PRIMARY KEY,
	certificate_id                  TEXT NOT NULL UNIQUE,
	domain_name                     TEXT NOT NULL,
	subject_alternative_names_json  TEXT NOT NULL DEFAULT '[]',
	validation_method               TEXT NOT NULL DEFAULT 'DNS',
	status                          TEXT NOT NULL,
	client_token                    TEXT UNIQUE,
	validation_options_json         TEXT NOT NULL DEFAULT '[]',
	created_at                      TEXT NOT NULL,
	issued_at                       TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS cloudfront_oacs (
	id                TEXT PRIMARY KEY,
	name              TEXT NOT NULL,
	description       TEXT NOT NULL DEFAULT '',
	origin_type       TEXT NOT NULL,
	signing_behavior  TEXT NOT NULL,
	signing_protocol  TEXT NOT NULL,
	created_at        TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS cloudfront_distributions (
	id                  TEXT PRIMARY KEY,
	arn                 TEXT NOT NULL UNIQUE,
	domain_name         TEXT NOT NULL UNIQUE,
	status              TEXT NOT NULL,
	caller_reference    TEXT NOT NULL,
	config_json         TEXT NOT NULL,
	etag                TEXT NOT NULL,
	created_at          TEXT NOT NULL,
	last_modified_time  TEXT NOT NULL,
	tags_json           TEXT NOT NULL DEFAULT '[]'
);
CREATE TABLE IF NOT EXISTS cost_usage_daily (
	day TEXT NOT NULL,
	aws_service TEXT NOT NULL,
	usage_type TEXT NOT NULL,
	quantity REAL NOT NULL DEFAULT 0,
	unit TEXT NOT NULL DEFAULT 'Requests',
	PRIMARY KEY (day, aws_service, usage_type)
);
`

// SQLiteStore implements DynamoDBStore using SQLite.
type SQLiteStore struct {
	db            *sql.DB
	statePath     string
	s3DataDir     string // unique per :memory: store; empty uses S3DataDir() derivation
	lambdaDataDir string // unique per :memory: store; empty uses LambdaDataDir() derivation
	s3LayoutOnce  sync.Once
}

// OpenSQLite opens (or creates) a SQLite state database.
func OpenSQLite(cfg config.State) (*SQLiteStore, error) {
	driver := cfg.Driver
	if driver == "" {
		driver = config.DefaultStateDriver
	}
	if driver != "sqlite" {
		return nil, fmt.Errorf("unsupported state driver %q (only sqlite is supported)", driver)
	}

	path := cfg.Path
	if path == "" {
		path = config.DefaultStatePath
	}
	if path != ":memory:" {
		dir := filepath.Dir(path)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("create state directory: %w", err)
			}
		}
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite database: %w", err)
	}
	if err := applySQLitePragmas(db, path); err != nil {
		_ = db.Close()
		return nil, err
	}
	// SQLite allows one writer; a single pooled connection avoids SQLITE_BUSY under concurrent HTTP + ESM poller.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if _, err := db.Exec(schemaSQL); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate sqlite schema: %w", err)
	}
	if err := migrateSQSMessagesSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate sqs messages schema: %w", err)
	}
	if err := migrateSQSQueuesSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate sqs queues schema: %w", err)
	}
	if err := migrateLambdaFunctionsSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate lambda functions schema: %w", err)
	}
	if err := migrateLambdaESMSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate lambda esm schema: %w", err)
	}
	if err := migrateLambdaPermissionsSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate lambda permissions schema: %w", err)
	}
	if err := migrateAPIGatewayRestAPIsSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate apigateway rest apis schema: %w", err)
	}
	if err := migrateAPIGatewayAuthorizersSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate apigateway authorizers schema: %w", err)
	}
	if err := migrateAPIGatewayDomainsSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate apigateway domains schema: %w", err)
	}
	if err := migrateSSMParametersSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate ssm parameters schema: %w", err)
	}
	if err := migrateS3BucketsSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate s3 buckets schema: %w", err)
	}
	if err := migrateS3ObjectsSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate s3 objects schema: %w", err)
	}
	if err := migrateEC2VpcEndpointsSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate ec2 vpc endpoints schema: %w", err)
	}
	if err := migrateEC2NatSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate ec2 nat schema: %w", err)
	}
	if err := migrateEC2NaclSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate ec2 nacl schema: %w", err)
	}
	if err := migrateEC2InstancesSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate ec2 instances schema: %w", err)
	}
	if err := migrateEC2InstancesSidecarColumns(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate ec2 instances sidecar columns: %w", err)
	}
	if err := migrateEC2KeyPairsSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate ec2 key pairs schema: %w", err)
	}
	if err := migrateEC2VolumesSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate ec2 volumes schema: %w", err)
	}
	if err := migrateEC2LaunchTemplatesSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate ec2 launch templates schema: %w", err)
	}
	if err := migrateEC2AutoScalingSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate ec2 autoscaling schema: %w", err)
	}
	if err := migrateEventBridgeRulesSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate eventbridge rules schema: %w", err)
	}
	if err := migrateEventBridgeBusesSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate eventbridge buses schema: %w", err)
	}
	if err := migrateEventBridgeArchivesSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate eventbridge archives schema: %w", err)
	}
	if err := migrateSchemasSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate schemas schema: %w", err)
	}
	if err := migrateSecretsManagerSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate secretsmanager schema: %w", err)
	}
	if err := migrateKMSKeysSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate kms keys schema: %w", err)
	}
	if err := migrateRDSParameterGroupsSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate rds parameter groups schema: %w", err)
	}
	if err := migrateRDSInstancesSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate rds instances schema: %w", err)
	}
	if err := migrateRDSProxiesSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate rds proxies schema: %w", err)
	}
	if err := migrateCloudFrontDistributionsSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate cloudfront distributions schema: %w", err)
	}
	if err := migrateCloudWatchAlarmsSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate cloudwatch alarms schema: %w", err)
	}
	if err := migrateCognitoUserPoolsSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate cognito user pools schema: %w", err)
	}
	if err := migrateIAMPoliciesSchema(db); err != nil {
		return nil, fmt.Errorf("migrate iam policies schema: %w", err)
	}
	if err := migrateIAMRolesSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate iam roles schema: %w", err)
	}
	if err := migrateIAMRoleTagsSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate iam role tags schema: %w", err)
	}
	if err := migrateIAMPolicyTagsSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate iam policy tags schema: %w", err)
	}
	if err := migrateSNSSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate sns schema: %w", err)
	}
	if err := migrateCFNStacksSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate cfn stacks schema: %w", err)
	}

	store := &SQLiteStore{db: db, statePath: path}
	if path == ":memory:" {
		buf := make([]byte, 8)
		if _, err := rand.Read(buf); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("allocate s3 data dir id: %w", err)
		}
		id := hex.EncodeToString(buf)
		store.s3DataDir = filepath.Join(os.TempDir(), "simulith-s3-"+id)
		store.lambdaDataDir = filepath.Join(os.TempDir(), "simulith-lambda-"+id)
	}
	return store, nil
}

// applySQLitePragmas configures SQLite for concurrent HTTP handlers + background workers (ESM poller).
func applySQLitePragmas(db *sql.DB, path string) error {
	if _, err := db.Exec(`PRAGMA busy_timeout = 15000`); err != nil {
		return fmt.Errorf("sqlite busy_timeout: %w", err)
	}
	// WAL allows readers during writes; not supported for :memory: test stores.
	if path != ":memory:" {
		if _, err := db.Exec(`PRAGMA journal_mode = WAL`); err != nil {
			return fmt.Errorf("sqlite journal_mode WAL: %w", err)
		}
	}
	return nil
}

func migrateCFNStacksSchema(db *sql.DB) error {
	for _, stmt := range []string{
		`ALTER TABLE cfn_stacks ADD COLUMN parent_stack_name TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE cfn_stacks ADD COLUMN root_stack_name TEXT NOT NULL DEFAULT ''`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
				return err
			}
		}
	}
	return nil
}

func migrateSNSSchema(db *sql.DB) error {
	alters := []string{
		`ALTER TABLE sns_topics ADD COLUMN fifo INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE sns_topics ADD COLUMN content_based_dedup INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE sns_messages ADD COLUMN message_group_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE sns_messages ADD COLUMN dedup_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE sns_subscriptions ADD COLUMN filter_policy TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE sns_topics ADD COLUMN display_name TEXT NOT NULL DEFAULT ''`,
	}
	for _, stmt := range alters {
		if _, err := db.Exec(stmt); err != nil {
			if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
				return err
			}
		}
	}
	return nil
}

func migrateCloudWatchAlarmsSchema(db *sql.DB) error {
	if _, err := db.Exec(`ALTER TABLE cloudwatch_alarms ADD COLUMN datapoints_to_alarm INTEGER NOT NULL DEFAULT 0`); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return err
		}
	}
	return nil
}

func migrateLambdaFunctionsSchema(db *sql.DB) error {
	if _, err := db.Exec(`ALTER TABLE lambda_functions ADD COLUMN layers_json TEXT`); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return err
		}
	}
	if _, err := db.Exec(`ALTER TABLE lambda_functions ADD COLUMN vpc_config_json TEXT`); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return err
		}
	}
	return nil
}

func migrateLambdaESMSchema(db *sql.DB) error {
	if _, err := db.Exec(`ALTER TABLE lambda_event_source_mappings ADD COLUMN last_stream_sequence TEXT NOT NULL DEFAULT ''`); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return err
		}
	}
	return nil
}

func migrateLambdaPermissionsSchema(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS lambda_permissions (
		function_name TEXT NOT NULL,
		statement_id  TEXT NOT NULL,
		action        TEXT NOT NULL,
		principal     TEXT NOT NULL,
		source_arn    TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (function_name, statement_id),
		FOREIGN KEY (function_name) REFERENCES lambda_functions(function_name)
	)`)
	return err
}

func migrateAPIGatewayRestAPIsSchema(db *sql.DB) error {
	if _, err := db.Exec(`ALTER TABLE apigateway_rest_apis ADD COLUMN root_resource_id TEXT NOT NULL DEFAULT ''`); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return err
		}
	}
	return nil
}

func migrateAPIGatewayAuthorizersSchema(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS apigateway_authorizers (
		id                              TEXT PRIMARY KEY,
		rest_api_id                     TEXT NOT NULL,
		name                            TEXT NOT NULL,
		type                            TEXT NOT NULL,
		authorizer_uri                  TEXT NOT NULL,
		identity_source                 TEXT NOT NULL DEFAULT '',
		authorizer_result_ttl_in_seconds INTEGER NOT NULL DEFAULT 300
	)`)
	if err != nil {
		return err
	}
	if _, err := db.Exec(`ALTER TABLE apigateway_methods ADD COLUMN authorizer_id TEXT NOT NULL DEFAULT ''`); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return err
		}
	}
	return nil
}

func migrateAPIGatewayDomainsSchema(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS apigateway_domain_names (
		domain_name                  TEXT PRIMARY KEY,
		endpoint_type                TEXT NOT NULL DEFAULT 'REGIONAL',
		certificate_arn              TEXT NOT NULL DEFAULT '',
		security_policy              TEXT NOT NULL DEFAULT 'TLS_1_2',
		regional_domain_name         TEXT NOT NULL DEFAULT '',
		regional_hosted_zone_id      TEXT NOT NULL DEFAULT '',
		distribution_domain_name     TEXT NOT NULL DEFAULT '',
		distribution_hosted_zone_id  TEXT NOT NULL DEFAULT '',
		domain_name_status           TEXT NOT NULL DEFAULT 'AVAILABLE',
		created_at                   TEXT NOT NULL
	)`)
	if err != nil {
		return err
	}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS apigateway_api_mappings (
		api_mapping_id  TEXT PRIMARY KEY,
		domain_name     TEXT NOT NULL,
		api_id          TEXT NOT NULL,
		api_mapping_key TEXT NOT NULL DEFAULT '',
		stage           TEXT NOT NULL
	)`)
	if err != nil {
		return err
	}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS apigateway_base_path_mappings (
		domain_name  TEXT NOT NULL,
		base_path    TEXT NOT NULL DEFAULT '(none)',
		rest_api_id  TEXT NOT NULL,
		stage        TEXT NOT NULL,
		PRIMARY KEY (domain_name, base_path)
	)`)
	return err
}

func migrateSSMParametersSchema(db *sql.DB) error {
	if _, err := db.Exec(`ALTER TABLE ssm_parameters ADD COLUMN tier TEXT NOT NULL DEFAULT 'Standard'`); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return err
		}
	}
	return nil
}

func migrateS3BucketsSchema(db *sql.DB) error {
	for _, stmt := range []string{
		`ALTER TABLE s3_buckets ADD COLUMN notification_json TEXT`,
		`ALTER TABLE s3_buckets ADD COLUMN policy_json TEXT`,
		`ALTER TABLE s3_buckets ADD COLUMN public_access_block_json TEXT`,
		`ALTER TABLE s3_buckets ADD COLUMN versioning_status TEXT`,
		`ALTER TABLE s3_buckets ADD COLUMN encryption_json TEXT`,
		`ALTER TABLE s3_buckets ADD COLUMN lifecycle_xml TEXT`,
		`ALTER TABLE s3_buckets ADD COLUMN tags_json TEXT`,
		`ALTER TABLE s3_buckets ADD COLUMN cors_json TEXT`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
				return err
			}
		}
	}
	return nil
}

func migrateS3ObjectsSchema(db *sql.DB) error {
	if _, err := db.Exec(`ALTER TABLE s3_objects ADD COLUMN version_id TEXT NOT NULL DEFAULT 'null'`); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return err
		}
	}
	return nil
}

func migrateEC2VpcEndpointsSchema(db *sql.DB) error {
	for _, stmt := range []string{
		`ALTER TABLE ec2_vpc_endpoints ADD COLUMN subnet_ids_json TEXT NOT NULL DEFAULT '[]'`,
		`ALTER TABLE ec2_vpc_endpoints ADD COLUMN security_group_ids_json TEXT NOT NULL DEFAULT '[]'`,
		`ALTER TABLE ec2_vpc_endpoints ADD COLUMN network_interface_ids_json TEXT NOT NULL DEFAULT '[]'`,
		`ALTER TABLE ec2_vpc_endpoints ADD COLUMN private_dns_enabled INTEGER NOT NULL DEFAULT 0`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
				return err
			}
		}
	}
	return nil
}

func migrateEC2NatSchema(db *sql.DB) error {
	if _, err := db.Exec(`ALTER TABLE ec2_routes ADD COLUMN nat_gateway_id TEXT NOT NULL DEFAULT ''`); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return err
		}
	}
	return nil
}

func migrateEC2NaclSchema(db *sql.DB) error {
	if _, err := db.Exec(`ALTER TABLE ec2_vpcs ADD COLUMN default_network_acl_id TEXT NOT NULL DEFAULT ''`); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return err
		}
	}
	for _, stmt := range []string{
		`CREATE TABLE IF NOT EXISTS ec2_network_acls (
			network_acl_id TEXT PRIMARY KEY,
			vpc_id         TEXT NOT NULL,
			is_default     INTEGER NOT NULL DEFAULT 0,
			owner_id       TEXT NOT NULL DEFAULT '000000000000',
			tags_json      TEXT NOT NULL DEFAULT '{}',
			created_at     TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS ec2_network_acl_entries (
			network_acl_id  TEXT NOT NULL,
			rule_number     INTEGER NOT NULL,
			is_egress       INTEGER NOT NULL DEFAULT 0,
			protocol        TEXT NOT NULL,
			rule_action     TEXT NOT NULL,
			cidr_block      TEXT NOT NULL DEFAULT '',
			ipv6_cidr_block TEXT NOT NULL DEFAULT '',
			from_port       INTEGER NOT NULL DEFAULT 0,
			to_port         INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (network_acl_id, rule_number, is_egress)
		)`,
		`CREATE TABLE IF NOT EXISTS ec2_network_acl_associations (
			association_id TEXT PRIMARY KEY,
			network_acl_id TEXT NOT NULL,
			subnet_id      TEXT NOT NULL UNIQUE
		)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

func migrateEC2InstancesSchema(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS ec2_instances (
		instance_id               TEXT PRIMARY KEY,
		reservation_id            TEXT NOT NULL,
		image_id                  TEXT NOT NULL,
		instance_type             TEXT NOT NULL DEFAULT 't3.micro',
		state                     TEXT NOT NULL DEFAULT 'running',
		subnet_id                 TEXT NOT NULL DEFAULT '',
		vpc_id                    TEXT NOT NULL DEFAULT '',
		security_group_ids_json   TEXT NOT NULL DEFAULT '[]',
		private_ip_address        TEXT NOT NULL DEFAULT '',
		public_ip_address         TEXT NOT NULL DEFAULT '',
		availability_zone         TEXT NOT NULL DEFAULT '',
		key_name                  TEXT NOT NULL DEFAULT '',
		sidecar_container         TEXT NOT NULL DEFAULT '',
		ssh_host_port             INTEGER NOT NULL DEFAULT 0,
		tags_json                 TEXT NOT NULL DEFAULT '{}',
		created_at                TEXT NOT NULL
	)`)
	return err
}

func migrateEC2KeyPairsSchema(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS ec2_key_pairs (
		key_name            TEXT PRIMARY KEY,
		key_pair_id         TEXT NOT NULL,
		key_fingerprint     TEXT NOT NULL,
		public_key_openssh  TEXT NOT NULL,
		created_at          TEXT NOT NULL
	)`)
	return err
}

func migrateEC2InstancesSidecarColumns(db *sql.DB) error {
	for _, stmt := range []string{
		`ALTER TABLE ec2_instances ADD COLUMN public_ip_address TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE ec2_instances ADD COLUMN sidecar_container TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE ec2_instances ADD COLUMN ssh_host_port INTEGER NOT NULL DEFAULT 0`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
				return err
			}
		}
	}
	return nil
}

func migrateEC2LaunchTemplatesSchema(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS ec2_launch_templates (
		launch_template_id        TEXT PRIMARY KEY,
		launch_template_name      TEXT NOT NULL UNIQUE,
		default_version           INTEGER NOT NULL DEFAULT 1,
		latest_version            INTEGER NOT NULL DEFAULT 1,
		image_id                  TEXT NOT NULL,
		instance_type             TEXT NOT NULL DEFAULT 't3.micro',
		key_name                  TEXT NOT NULL DEFAULT '',
		security_group_ids_json   TEXT NOT NULL DEFAULT '[]',
		user_data                 TEXT NOT NULL DEFAULT '',
		tags_json                 TEXT NOT NULL DEFAULT '{}',
		created_at                TEXT NOT NULL
	)`)
	return err
}

func migrateEC2AutoScalingSchema(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS ec2_autoscaling_groups (
		auto_scaling_group_name   TEXT PRIMARY KEY,
		min_size                  INTEGER NOT NULL,
		max_size                  INTEGER NOT NULL,
		desired_capacity          INTEGER NOT NULL,
		launch_template_id        TEXT NOT NULL DEFAULT '',
		launch_template_name      TEXT NOT NULL DEFAULT '',
		launch_template_version   TEXT NOT NULL DEFAULT '',
		vpc_zone_identifier       TEXT NOT NULL DEFAULT '',
		subnet_ids_json           TEXT NOT NULL DEFAULT '[]',
		availability_zones_json   TEXT NOT NULL DEFAULT '[]',
		instance_ids_json         TEXT NOT NULL DEFAULT '[]',
		health_check_type         TEXT NOT NULL DEFAULT 'EC2',
		health_check_grace_period INTEGER NOT NULL DEFAULT 0,
		default_cooldown          INTEGER NOT NULL DEFAULT 300,
		enabled_metrics_json      TEXT NOT NULL DEFAULT '[]',
		tags_json                 TEXT NOT NULL DEFAULT '{}',
		created_at                TEXT NOT NULL
	)`)
	return err
}

func migrateEC2VolumesSchema(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS ec2_volumes (
		volume_id          TEXT PRIMARY KEY,
		size_gib           INTEGER NOT NULL,
		availability_zone  TEXT NOT NULL,
		volume_type        TEXT NOT NULL DEFAULT 'gp3',
		state              TEXT NOT NULL DEFAULT 'available',
		snapshot_id        TEXT NOT NULL DEFAULT '',
		encrypted          INTEGER NOT NULL DEFAULT 0,
		instance_id        TEXT NOT NULL DEFAULT '',
		device_name        TEXT NOT NULL DEFAULT '',
		tags_json          TEXT NOT NULL DEFAULT '{}',
		created_at         TEXT NOT NULL
	)`)
	return err
}

func migrateEventBridgeRulesSchema(db *sql.DB) error {
	if _, err := db.Exec(`ALTER TABLE eventbridge_rules ADD COLUMN event_pattern TEXT NOT NULL DEFAULT ''`); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return err
		}
	}
	return nil
}

func migrateEventBridgeBusesSchema(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS eventbridge_buses (
		name       TEXT PRIMARY KEY,
		arn        TEXT NOT NULL UNIQUE,
		created_at TEXT NOT NULL
	)`); err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := db.Exec(`INSERT INTO eventbridge_buses (name, arn, created_at) VALUES (?, ?, ?)
ON CONFLICT(name) DO NOTHING`,
		DefaultEventBridgeBusName, "arn:aws:events:us-east-1:000000000000:event-bus/default", now); err != nil {
		return err
	}

	hasTargetBusCol, err := sqliteColumnExists(db, "eventbridge_targets", "event_bus_name")
	if err != nil {
		return err
	}
	if !hasTargetBusCol {
		if _, err := db.Exec(`CREATE TABLE eventbridge_targets_new (
			event_bus_name TEXT NOT NULL DEFAULT 'default',
			rule_name      TEXT NOT NULL,
			target_id      TEXT NOT NULL,
			arn            TEXT NOT NULL,
			input_json     TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (event_bus_name, rule_name, target_id)
		)`); err != nil {
			return err
		}
		if _, err := db.Exec(`INSERT INTO eventbridge_targets_new (event_bus_name, rule_name, target_id, arn, input_json)
SELECT 'default', rule_name, target_id, arn, input_json FROM eventbridge_targets`); err != nil {
			return err
		}
		if _, err := db.Exec(`DROP TABLE eventbridge_targets`); err != nil {
			return err
		}
		if _, err := db.Exec(`ALTER TABLE eventbridge_targets_new RENAME TO eventbridge_targets`); err != nil {
			return err
		}
	}

	hasRuleBusPK, err := sqliteTableHasColumn(db, "eventbridge_rules", "event_bus_name")
	if err != nil {
		return err
	}
	if !hasRuleBusPK {
		return nil
	}
	isCompositePK, err := sqlitePrimaryKeyIncludes(db, "eventbridge_rules", "event_bus_name")
	if err != nil {
		return err
	}
	if isCompositePK {
		return nil
	}

	if _, err := db.Exec(`CREATE TABLE eventbridge_rules_new (
		event_bus_name      TEXT NOT NULL DEFAULT 'default',
		name                TEXT NOT NULL,
		arn                 TEXT NOT NULL UNIQUE,
		schedule_expression TEXT NOT NULL DEFAULT '',
		event_pattern       TEXT NOT NULL DEFAULT '',
		state               TEXT NOT NULL DEFAULT 'ENABLED',
		description         TEXT NOT NULL DEFAULT '',
		last_invoked_at     TEXT NOT NULL DEFAULT '',
		created_at          TEXT NOT NULL,
		PRIMARY KEY (event_bus_name, name)
	)`); err != nil {
		return err
	}
	if _, err := db.Exec(`INSERT INTO eventbridge_rules_new (
		event_bus_name, name, arn, schedule_expression, event_pattern, state, description, last_invoked_at, created_at
	)
SELECT COALESCE(NULLIF(event_bus_name, ''), 'default'), name, arn, schedule_expression, event_pattern, state, description, last_invoked_at, created_at
FROM eventbridge_rules`); err != nil {
		return err
	}
	if _, err := db.Exec(`DROP TABLE eventbridge_rules`); err != nil {
		return err
	}
	if _, err := db.Exec(`ALTER TABLE eventbridge_rules_new RENAME TO eventbridge_rules`); err != nil {
		return err
	}
	return nil
}

func migrateSchemasSchema(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schemas_registries (
		name        TEXT PRIMARY KEY,
		arn         TEXT NOT NULL UNIQUE,
		description TEXT NOT NULL DEFAULT '',
		created_at  TEXT NOT NULL
	)`); err != nil {
		return err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schemas_items (
		registry_name  TEXT NOT NULL,
		schema_name    TEXT NOT NULL,
		arn            TEXT NOT NULL UNIQUE,
		type           TEXT NOT NULL,
		description    TEXT NOT NULL DEFAULT '',
		content        TEXT NOT NULL,
		schema_version TEXT NOT NULL DEFAULT '1',
		version_count  INTEGER NOT NULL DEFAULT 1,
		last_modified  TEXT NOT NULL,
		PRIMARY KEY (registry_name, schema_name)
	)`); err != nil {
		return err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schemas_discoverers (
		discoverer_id   TEXT PRIMARY KEY,
		discoverer_arn  TEXT NOT NULL UNIQUE,
		source_arn      TEXT NOT NULL,
		event_bus_name  TEXT NOT NULL,
		description     TEXT NOT NULL DEFAULT '',
		state           TEXT NOT NULL DEFAULT 'STOPPED',
		cross_account   INTEGER NOT NULL DEFAULT 1,
		created_at      TEXT NOT NULL
	)`); err != nil {
		return err
	}
	return nil
}

func migrateEventBridgeArchivesSchema(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS eventbridge_archives (
		name             TEXT PRIMARY KEY,
		arn              TEXT NOT NULL UNIQUE,
		event_bus_name   TEXT NOT NULL,
		event_source_arn TEXT NOT NULL,
		event_pattern    TEXT NOT NULL,
		description      TEXT NOT NULL DEFAULT '',
		state            TEXT NOT NULL DEFAULT 'ENABLED',
		retention_days   INTEGER NOT NULL DEFAULT 7,
		event_count      INTEGER NOT NULL DEFAULT 0,
		size_bytes       INTEGER NOT NULL DEFAULT 0,
		creation_time    TEXT NOT NULL
	)`); err != nil {
		return err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS eventbridge_archive_events (
		id           INTEGER PRIMARY KEY AUTOINCREMENT,
		archive_name TEXT NOT NULL,
		event_id     TEXT NOT NULL,
		event_time   TEXT NOT NULL,
		source       TEXT NOT NULL,
		detail_type  TEXT NOT NULL,
		detail       TEXT NOT NULL,
		payload_json TEXT NOT NULL
	)`); err != nil {
		return err
	}
	if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_eventbridge_archive_events_time
		ON eventbridge_archive_events (archive_name, event_time)`); err != nil {
		return err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS eventbridge_replays (
		replay_name      TEXT PRIMARY KEY,
		replay_arn       TEXT NOT NULL UNIQUE,
		archive_name     TEXT NOT NULL,
		archive_arn      TEXT NOT NULL,
		state            TEXT NOT NULL,
		event_start_time TEXT NOT NULL,
		event_end_time   TEXT NOT NULL DEFAULT '',
		destination_bus  TEXT NOT NULL DEFAULT '',
		creation_time    TEXT NOT NULL,
		replay_start     TEXT NOT NULL DEFAULT '',
		replay_end       TEXT NOT NULL DEFAULT ''
	)`); err != nil {
		return err
	}
	return nil
}

func sqliteColumnExists(db *sql.DB, table, column string) (bool, error) {
	return sqliteTableHasColumn(db, table, column)
}

func sqliteTableHasColumn(db *sql.DB, table, column string) (bool, error) {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dfltValue sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dfltValue, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

func sqlitePrimaryKeyIncludes(db *sql.DB, table, column string) (bool, error) {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dfltValue sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dfltValue, &pk); err != nil {
			return false, err
		}
		if name == column && pk > 0 {
			return true, nil
		}
	}
	return false, rows.Err()
}

func migrateSecretsManagerSchema(db *sql.DB) error {
	if _, err := db.Exec(`ALTER TABLE secretsmanager_secrets ADD COLUMN kms_key_id TEXT NOT NULL DEFAULT ''`); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return err
		}
	}
	if _, err := db.Exec(`ALTER TABLE secretsmanager_secrets ADD COLUMN tags_json TEXT NOT NULL DEFAULT '{}'`); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return err
		}
	}
	return nil
}

func migrateKMSKeysSchema(db *sql.DB) error {
	if _, err := db.Exec(`ALTER TABLE kms_keys ADD COLUMN rotation_enabled INTEGER NOT NULL DEFAULT 0`); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return err
		}
	}
	if _, err := db.Exec(`ALTER TABLE kms_keys ADD COLUMN tags_json TEXT NOT NULL DEFAULT '{}'`); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return err
		}
	}
	return nil
}

func migrateRDSParameterGroupsSchema(db *sql.DB) error {
	if _, err := db.Exec(`ALTER TABLE rds_db_parameter_groups ADD COLUMN parameters_json TEXT NOT NULL DEFAULT '[]'`); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return err
		}
	}
	return nil
}

func migrateRDSInstancesSchema(db *sql.DB) error {
	if _, err := db.Exec(`ALTER TABLE rds_db_instances ADD COLUMN settings_json TEXT NOT NULL DEFAULT '{}'`); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return err
		}
	}
	return nil
}

func migrateRDSProxiesSchema(db *sql.DB) error {
	if _, err := db.Exec(`ALTER TABLE rds_db_proxies ADD COLUMN settings_json TEXT NOT NULL DEFAULT '{}'`); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return err
		}
	}
	return nil
}

func migrateCloudFrontDistributionsSchema(db *sql.DB) error {
	if _, err := db.Exec(`ALTER TABLE cloudfront_distributions ADD COLUMN tags_json TEXT NOT NULL DEFAULT '[]'`); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return err
		}
	}
	return nil
}

func migrateCognitoUserPoolsSchema(db *sql.DB) error {
	if _, err := db.Exec(`ALTER TABLE cognito_user_pools ADD COLUMN tags_json TEXT NOT NULL DEFAULT '{}'`); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return err
		}
	}
	return nil
}

func migrateSQSQueuesSchema(db *sql.DB) error {
	for _, stmt := range []string{
		`ALTER TABLE sqs_queues ADD COLUMN updated_at TEXT`,
		`ALTER TABLE sqs_queues ADD COLUMN deleted_at TEXT`,
		`ALTER TABLE sqs_queues ADD COLUMN last_purged_at TEXT`,
		`ALTER TABLE sqs_queues ADD COLUMN tags_json TEXT NOT NULL DEFAULT '{}'`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
				continue
			}
			return err
		}
	}
	return nil
}

func migrateSQSMessagesSchema(db *sql.DB) error {
	for _, stmt := range []string{
		`ALTER TABLE sqs_messages ADD COLUMN receipt_handle TEXT`,
		`ALTER TABLE sqs_messages ADD COLUMN first_received_at TEXT`,
		`ALTER TABLE sqs_messages ADD COLUMN message_group_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE sqs_messages ADD COLUMN sequence_number TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE sqs_messages ADD COLUMN deduplication_id TEXT NOT NULL DEFAULT ''`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
				continue
			}
			return err
		}
	}
	if err := migrateSQSFIFOSchema(db); err != nil {
		return err
	}
	return nil
}

func migrateSQSFIFOSchema(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS sqs_fifo_sequences (
			queue_name TEXT NOT NULL,
			message_group_id TEXT NOT NULL,
			next_seq INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (queue_name, message_group_id)
		)`,
		`CREATE TABLE IF NOT EXISTS sqs_fifo_dedup (
			queue_name TEXT NOT NULL,
			deduplication_id TEXT NOT NULL,
			message_id TEXT NOT NULL,
			sequence_number TEXT NOT NULL,
			expires_at TEXT NOT NULL,
			PRIMARY KEY (queue_name, deduplication_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_sqs_fifo_dedup_expires ON sqs_fifo_dedup (expires_at)`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

func migrateIAMPoliciesSchema(db *sql.DB) error {
	if _, err := db.Exec(`ALTER TABLE iam_policies ADD COLUMN description TEXT NOT NULL DEFAULT ''`); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return err
		}
	}
	return nil
}

func migrateIAMRolesSchema(db *sql.DB) error {
	if _, err := db.Exec(`ALTER TABLE iam_roles ADD COLUMN max_session_duration INTEGER NOT NULL DEFAULT 3600`); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return err
		}
	}
	return nil
}

func migrateIAMRoleTagsSchema(db *sql.DB) error {
	_, err := db.Exec(`
CREATE TABLE IF NOT EXISTS iam_role_tags (
	role_name  TEXT NOT NULL,
	tag_key    TEXT NOT NULL,
	tag_value  TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (role_name, tag_key)
)`)
	return err
}

func migrateIAMPolicyTagsSchema(db *sql.DB) error {
	_, err := db.Exec(`
CREATE TABLE IF NOT EXISTS iam_policy_tags (
	policy_arn TEXT NOT NULL,
	tag_key    TEXT NOT NULL,
	tag_value  TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (policy_arn, tag_key)
)`)
	return err
}

// PutTable stores table metadata JSON keyed by table name.
func (s *SQLiteStore) PutTable(ctx context.Context, name string, definitionJSON []byte) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO dynamodb_tables (name, definition_json) VALUES (?, ?)`,
		name, string(definitionJSON),
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrTableExists
		}
		return err
	}
	return nil
}

// GetTable loads table metadata JSON by name.
func (s *SQLiteStore) GetTable(ctx context.Context, name string) ([]byte, error) {
	var raw string
	err := s.db.QueryRowContext(ctx,
		`SELECT definition_json FROM dynamodb_tables WHERE name = ?`, name,
	).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrTableNotFound
	}
	if err != nil {
		return nil, err
	}
	return []byte(raw), nil
}

// UpdateTable replaces table metadata JSON for an existing table.
func (s *SQLiteStore) UpdateTable(ctx context.Context, name string, definitionJSON []byte) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE dynamodb_tables SET definition_json = ? WHERE name = ?`,
		string(definitionJSON), name,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrTableNotFound
	}
	return nil
}

// PutItem stores or replaces an item JSON blob keyed by table name and canonical item key.
func (s *SQLiteStore) PutItem(ctx context.Context, tableName, itemKey string, itemJSON []byte) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO dynamodb_items (table_name, item_key, item_json) VALUES (?, ?, ?)
		 ON CONFLICT(table_name, item_key) DO UPDATE SET item_json = excluded.item_json`,
		tableName, itemKey, string(itemJSON),
	)
	return err
}

// GetItem loads an item JSON blob by table name and canonical item key.
func (s *SQLiteStore) GetItem(ctx context.Context, tableName, itemKey string) ([]byte, error) {
	var raw string
	err := s.db.QueryRowContext(ctx,
		`SELECT item_json FROM dynamodb_items WHERE table_name = ? AND item_key = ?`,
		tableName, itemKey,
	).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrItemNotFound
	}
	if err != nil {
		return nil, err
	}
	return []byte(raw), nil
}

// DeleteItem removes an item row. Missing items are not an error.
func (s *SQLiteStore) DeleteItem(ctx context.Context, tableName, itemKey string) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM dynamodb_items WHERE table_name = ? AND item_key = ?`,
		tableName, itemKey,
	)
	return err
}

// ListItemsForTable returns all item rows for a table.
func (s *SQLiteStore) ListItemsForTable(ctx context.Context, tableName string) ([]StoredItem, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT item_key, item_json FROM dynamodb_items WHERE table_name = ? ORDER BY item_key`,
		tableName,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []StoredItem
	for rows.Next() {
		var key, raw string
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, err
		}
		items = append(items, StoredItem{Key: key, JSON: []byte(raw)})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

// ResetDynamoDB removes all table metadata and items.
func (s *SQLiteStore) ResetDynamoDB(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM dynamodb_stream_records`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM dynamodb_streams`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM dynamodb_items`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM dynamodb_tables`); err != nil {
		return err
	}
	return tx.Commit()
}

// ResetLocalState clears DynamoDB, SQS, SSM, S3, Lambda, API Gateway, Secrets Manager, Cognito, SES, EC2, RDS, IAM, KMS, Route 53, CloudWatch Logs, and EventBridge persisted state.
func (s *SQLiteStore) ResetLocalState(ctx context.Context) error {
	if err := s.ResetDynamoDB(ctx); err != nil {
		return err
	}
	if err := s.ClearSQS(ctx); err != nil {
		return err
	}
	if err := s.ClearSSM(ctx); err != nil {
		return err
	}
	if err := s.ClearS3(ctx); err != nil {
		return err
	}
	if err := s.ClearLambda(ctx); err != nil {
		return err
	}
	if err := s.ClearAPIGateway(ctx); err != nil {
		return err
	}
	if err := s.ClearSecretsManager(ctx); err != nil {
		return err
	}
	if err := s.ClearCognito(ctx); err != nil {
		return err
	}
	if err := s.ClearSES(ctx); err != nil {
		return err
	}
	if err := s.ClearEC2(ctx); err != nil {
		return err
	}
	if err := s.ClearRDS(ctx); err != nil {
		return err
	}
	if err := s.ClearIAM(ctx); err != nil {
		return err
	}
	if err := s.ClearKMS(ctx); err != nil {
		return err
	}
	if err := s.ClearRoute53(ctx); err != nil {
		return err
	}
	if err := s.ClearACM(ctx); err != nil {
		return err
	}
	if err := s.ClearCloudFront(ctx); err != nil {
		return err
	}
	if err := s.ClearCloudFormation(ctx); err != nil {
		return err
	}
	if err := s.ClearCloudWatchLogs(ctx); err != nil {
		return err
	}
	if err := s.ClearCloudWatchMetrics(ctx); err != nil {
		return err
	}
	if err := s.ClearCloudWatchAlarms(ctx); err != nil {
		return err
	}
	if err := s.ClearCloudWatchDashboards(ctx); err != nil {
		return err
	}
	if err := s.ClearSNS(ctx); err != nil {
		return err
	}
	if err := s.ClearEventBridge(ctx); err != nil {
		return err
	}
	return s.ClearCostUsage(ctx)
}

// ClearSQS removes all SQS queue and message rows.
func (s *SQLiteStore) ClearSQS(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM sqs_messages`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sqs_queues`); err != nil {
		return err
	}
	if err := clearAllFIFOState(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// Close closes the database handle.
func (s *SQLiteStore) Close() error {
	if s.db == nil {
		return nil
	}
	err := s.db.Close()
	for _, dir := range []string{s.s3DataDir, s.lambdaDataDir} {
		if dir != "" {
			if rmErr := os.RemoveAll(dir); rmErr != nil && !os.IsNotExist(rmErr) {
				if err == nil {
					err = rmErr
				}
			}
		}
	}
	return err
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed") || strings.Contains(msg, "constraint failed")
}
