package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_02_100000_create_workspaces_table", Run: createWorkspacesTable},
	{Name: "2026_12_02_100100_create_policy_parameters_and_audit_logs_tables", Run: createPolicyParametersAndAuditLogsTables},
	{Name: "2026_12_02_100300_create_rate_buckets_table", Run: createRateBucketsTable},
	{Name: "2026_12_02_100400_create_workflow_tables", Run: createWorkflowTables},
	{Name: "2026_12_02_100500_create_aws_connections_table", Run: createAwsConnectionsTable},
	{Name: "2026_12_02_100600_create_workspace_regions_table", Run: createWorkspaceRegionsTable},
	{Name: "2026_12_02_100700_create_identities_tables", Run: createIdentitiesTables},
	{Name: "2026_12_03_100000_create_api_keys_table", Run: createApiKeysTable},
	{Name: "2026_12_03_100100_create_messages_tables", Run: createMessagesTables},
	{Name: "2026_12_03_100200_create_event_tables", Run: createEventTables},
	{Name: "2026_12_03_100300_create_webhook_tables", Run: createWebhookTables},
	{Name: "2026_12_04_100000_create_operator_acceptances_table", Run: createOperatorAcceptancesTable},
	{Name: "2026_12_04_100100_create_limit_requests_table", Run: createLimitRequestsTable},
	{Name: "2026_12_05_100000_create_audience_tables", Run: createAudienceTables},
	{Name: "2026_12_05_100100_create_contact_imports_table", Run: createContactImportsTable},
	{Name: "2026_12_05_100200_create_template_tables", Run: createTemplateTables},
	{Name: "2026_12_05_100300_create_template_assets_table", Run: createTemplateAssetsTable},
	{Name: "2026_12_05_100400_create_campaign_tables", Run: createCampaignTables},
	{Name: "2026_12_06_100000_create_personal_access_tokens_table", Run: createPersonalAccessTokensTable},
	{Name: "2026_12_06_100100_create_mcp_calls_table", Run: createMcpCallsTable},
	{Name: "2026_12_06_100200_create_oauth_clients_table", Run: createOauthClientsTable},
	{Name: "2026_12_06_100300_drop_scope_from_api_keys", Run: dropScopeFromApiKeys},
	{Name: "2026_12_07_100000_add_origin_to_suppressions", Run: addOriginToSuppressions},
	{Name: "2026_12_07_110000_turn_viewers_into_campaign_managers", Run: turnViewersIntoCampaignManagers},
	{Name: "2026_12_07_120000_create_billing_tables", Run: createBillingTables},
}
