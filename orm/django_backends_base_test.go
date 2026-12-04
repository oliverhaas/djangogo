package orm_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// TODO-PORT: tests/backends/test_utils.py::TestUtils.test_truncate_name: Go has no truncate_name; it does not shorten table and sequence names to the limit of the dialect.

// Ported from Django: tests/backends/test_utils.py::TestUtils.test_split_identifier
func TestBackendsUtilsSplitIdentifier(t *testing.T) {
	for _, tt := range [][3]string{
		{"some_table", "", "some_table"},
		{`"some_table"`, "", "some_table"},
		{`namespace"."some_table`, "namespace", "some_table"},
		{`"namespace"."some_table"`, "namespace", "some_table"},
	} {
		namespace, name := orm.SplitIdentifier(tt[0])
		djangotest.AssertEqual(t, [2]string{namespace, name}, [2]string{tt[1], tt[2]})
	}
}

// No Go counterpart: tests/backends/test_utils.py::TestUtils.test_format_number: Go has no format_number; orm.Decimal formats its own digits.

// Ported from Django: tests/backends/test_utils.py::TestUtils.test_split_tzname_delta
// Go: Django's None is the empty string.
func TestBackendsUtilsSplitTZNameDelta(t *testing.T) {
	for _, tt := range []struct {
		tzname string
		want   [3]string
	}{
		{"Asia/Ust+Nera", [3]string{"Asia/Ust+Nera", "", ""}},
		{"Asia/Ust-Nera", [3]string{"Asia/Ust-Nera", "", ""}},
		{"Asia/Ust+Nera-02:00", [3]string{"Asia/Ust+Nera", "-", "02:00"}},
		{"Asia/Ust-Nera+05:00", [3]string{"Asia/Ust-Nera", "+", "05:00"}},
		{"America/Coral_Harbour-01:00", [3]string{"America/Coral_Harbour", "-", "01:00"}},
		{"America/Coral_Harbour+02:30", [3]string{"America/Coral_Harbour", "+", "02:30"}},
		{"UTC+15:00", [3]string{"UTC", "+", "15:00"}},
		{"UTC-04:43", [3]string{"UTC", "-", "04:43"}},
		{"UTC", [3]string{"UTC", "", ""}},
		{"UTC+1", [3]string{"UTC+1", "", ""}},
	} {
		name, sign, offset := orm.SplitTimeZoneName(tt.tzname)
		if got := [3]string{name, sign, offset}; got != tt.want {
			t.Errorf("SplitTimeZoneName(%q) = %q, want %q", tt.tzname, got, tt.want)
		}
	}
}

// No Go counterpart: tests/backends/test_utils.py::CursorWrapperTests.test_callproc_without_params: database/sql has no callproc; a procedure is called with CALL in SQL.
// No Go counterpart: tests/backends/test_utils.py::CursorWrapperTests.test_callproc_with_int_params: database/sql has no callproc; a procedure is called with CALL in SQL.
// No Go counterpart: tests/backends/test_utils.py::CursorWrapperTests.test_callproc_kparams: database/sql has no callproc; a procedure is called with CALL in SQL.
// No Go counterpart: tests/backends/test_utils.py::CursorWrapperTests.test_unsupported_callproc_kparams_raises_error: database/sql has no callproc; a procedure is called with CALL in SQL.

// The schema editor of Go runs each statement when it makes it and keeps no
// statement objects to rename references in, so the DDL reference tests have
// no counterpart. A subclass of Django's runs the tests that it inherits
// again; they are listed once, under the class that defines them.
//
// No Go counterpart: tests/backends/test_ddl_references.py::TableTests.test_references_table: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::TableTests.test_rename_table_references: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::TableTests.test_repr: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::TableTests.test_str: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ColumnsTests.test_references_column: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ColumnsTests.test_rename_column_references: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ColumnsTests.test_repr: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ColumnsTests.test_str: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::IndexNameTests.test_repr: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::IndexNameTests.test_str: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ForeignKeyNameTests.test_references_table: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ForeignKeyNameTests.test_references_column: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ForeignKeyNameTests.test_rename_table_references: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ForeignKeyNameTests.test_rename_column_references: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ForeignKeyNameTests.test_repr: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ForeignKeyNameTests.test_str: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::StatementTests.test_references_table: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::StatementTests.test_references_column: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::StatementTests.test_references_index: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::StatementTests.test_rename_table_references: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::StatementTests.test_rename_column_references: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::StatementTests.test_repr: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::StatementTests.test_str: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ExpressionsTests.test_references_table: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ExpressionsTests.test_references_column: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ExpressionsTests.test_rename_table_references: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ExpressionsTests.test_rename_table_references_without_alias: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ExpressionsTests.test_rename_column_references: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ExpressionsTests.test_str: Go keeps no deferred DDL statement objects.

// No Go counterpart: tests/backends/base/test_base.py::DatabaseWrapperTests.test_repr: Go has no DatabaseWrapper object.
// No Go counterpart: tests/backends/base/test_base.py::DatabaseWrapperTests.test_initialization_class_attributes: Go has no DatabaseWrapper classes; a Dialect value holds the operations of a backend.

// Ported from Django: tests/backends/base/test_base.py::DatabaseWrapperTests.test_initialization_display_name
// Go: the zero Features has no display name, where Django's base class
// says "unknown".
func TestBackendsBaseInitializationDisplayName(t *testing.T) {
	djangotest.AssertEqual(t, orm.Features{}.DisplayName, "")
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		features, ok := db.Dialect().(orm.FeatureDialect)
		if !ok || features.Features().DisplayName == "" {
			t.Errorf("dialect %s has no display name", db.Dialect().Name())
		}
	})
}

// No Go counterpart: tests/backends/base/test_base.py::DatabaseWrapperTests.test_get_database_version: Go has no base DatabaseWrapper and keeps no server version.
// No Go counterpart: tests/backends/base/test_base.py::DatabaseWrapperTests.test_check_database_version_supported_with_none_as_database_version: Go does not check the version of the server.
// No Go counterpart: tests/backends/base/test_base.py::DatabaseWrapperTests.test_release_memory_without_garbage_collection: it checks reference cycles of Python's garbage collector.
// No Go counterpart: tests/backends/base/test_base.py::DatabaseWrapperLoggingTests.test_commit_debug_log: Go has no django.db.backends logger, and the query hooks do not see BEGIN and COMMIT.
// No Go counterpart: tests/backends/base/test_base.py::DatabaseWrapperLoggingTests.test_rollback_debug_log: Go has no django.db.backends logger, and the query hooks do not see ROLLBACK.
// No Go counterpart: tests/backends/base/test_base.py::DatabaseWrapperLoggingTests.test_no_logs_without_debug: Go has no django.db.backends logger and keeps no queries log.

// TODO-PORT: tests/backends/base/test_base.py::ExecuteWrapperTests.test_wrapper_invoked: Go has no execute_wrapper; AddQueryHook observes a statement but cannot change or block it.
// TODO-PORT: tests/backends/base/test_base.py::ExecuteWrapperTests.test_wrapper_invoked_many: Go has no execute_wrapper, and database/sql has no executemany.
// TODO-PORT: tests/backends/base/test_base.py::ExecuteWrapperTests.test_database_queried: Go has no execute_wrapper; AddQueryHook observes a statement but cannot change or block it.
// TODO-PORT: tests/backends/base/test_base.py::ExecuteWrapperTests.test_nested_wrapper_invoked: Go has no execute_wrapper; AddQueryHook observes a statement but cannot change or block it.
// TODO-PORT: tests/backends/base/test_base.py::ExecuteWrapperTests.test_outer_wrapper_blocks: Go has no execute_wrapper; AddQueryHook observes a statement but cannot change or block it.
// TODO-PORT: tests/backends/base/test_base.py::ExecuteWrapperTests.test_wrapper_gets_sql: Go has no execute_wrapper; AddQueryHook observes a statement but cannot change or block it.
// TODO-PORT: tests/backends/base/test_base.py::ExecuteWrapperTests.test_wrapper_connection_specific: Go has no execute_wrapper; AddQueryHook observes a statement but cannot change or block it.
// TODO-PORT: tests/backends/base/test_base.py::ExecuteWrapperTests.test_wrapper_debug: Go has no execute_wrapper; AddQueryHook observes a statement but cannot change or block it.

// No Go counterpart: tests/backends/base/test_base.py::ConnectionHealthChecksTests.test_health_checks_enabled: database/sql checks and replaces the connections of its pool; Go has no CONN_HEALTH_CHECKS.
// No Go counterpart: tests/backends/base/test_base.py::ConnectionHealthChecksTests.test_health_checks_enabled_errors_occurred: database/sql checks and replaces the connections of its pool; Go has no CONN_HEALTH_CHECKS.
// No Go counterpart: tests/backends/base/test_base.py::ConnectionHealthChecksTests.test_health_checks_disabled: database/sql checks and replaces the connections of its pool; Go has no CONN_HEALTH_CHECKS.
// No Go counterpart: tests/backends/base/test_base.py::ConnectionHealthChecksTests.test_set_autocommit_health_checks_enabled: database/sql checks and replaces the connections of its pool; Go has no CONN_HEALTH_CHECKS.
// No Go counterpart: tests/backends/base/test_base.py::MultiDatabaseTests.test_multi_database_init_connection_state_called_once: Go has no init_connection_state.

// No Go counterpart: tests/backends/base/test_client.py::SimpleDatabaseClientTests.test_settings_to_cmd_args_env: it checks the NotImplementedError of Django's base client class.
// No Go counterpart: tests/backends/base/test_client.py::SimpleDatabaseClientTests.test_runshell_use_environ: Go has no dbshell client classes.

// No Go counterpart: tests/backends/base/test_creation.py::TestDbSignatureTests.test_default_name: Go has no test database creation; djangotest opens its own databases.
// No Go counterpart: tests/backends/base/test_creation.py::TestDbSignatureTests.test_custom_test_name: Go has no test database creation; djangotest opens its own databases.
// No Go counterpart: tests/backends/base/test_creation.py::TestDbSignatureTests.test_custom_test_name_with_test_prefix: Go has no test database creation; djangotest opens its own databases.
// No Go counterpart: tests/backends/base/test_creation.py::TestDbCreationTests.test_migrate_test_setting_false: Go has no test database creation; djangotest creates the tables of the models.
// No Go counterpart: tests/backends/base/test_creation.py::TestDbCreationTests.test_migrate_test_setting_false_ensure_schema: Go has no test database creation; djangotest creates the tables of the models.
// No Go counterpart: tests/backends/base/test_creation.py::TestDbCreationTests.test_migrate_test_setting_true: Go has no test database creation; djangotest creates the tables of the models.
// No Go counterpart: tests/backends/base/test_creation.py::TestDbCreationTests.test_mark_expected_failures_and_skips_call: Go has no expected failures of a backend; a test skips itself.
// No Go counterpart: tests/backends/base/test_creation.py::TestDbCreationTests.test_serialize_deprecation: Go has no test database creation, so there is no serialize option.
// No Go counterpart: tests/backends/base/test_creation.py::TestDeserializeDbFromString.test_circular_reference: Go has no serialized test database to restore between tests.
// No Go counterpart: tests/backends/base/test_creation.py::TestDeserializeDbFromString.test_self_reference: Go has no serialized test database to restore between tests.
// No Go counterpart: tests/backends/base/test_creation.py::TestDeserializeDbFromString.test_circular_reference_with_natural_key: Go has no serialized test database to restore between tests.
// No Go counterpart: tests/backends/base/test_creation.py::TestDeserializeDbFromString.test_serialize_db_to_string_base_manager: Go has no serialized test database to restore between tests.
// No Go counterpart: tests/backends/base/test_creation.py::TestDeserializeDbFromString.test_serialize_db_to_string_base_manager_with_prefetch_related: Go has no serialized test database to restore between tests.
// No Go counterpart: tests/backends/base/test_creation.py::TestMarkTests.test_mark_expected_failures_and_skips: Go has no expected failures of a backend; a test skips itself.

// No Go counterpart: tests/backends/base/test_features.py::TestDatabaseFeatures.test_nonexistent_feature: Features is a struct, so the compiler rejects a field it does not have.

// No Go counterpart: tests/backends/base/test_introspection.py::SimpleDatabaseIntrospectionTests.test_get_table_list: it checks the NotImplementedError of Django's base introspection class.
// No Go counterpart: tests/backends/base/test_introspection.py::SimpleDatabaseIntrospectionTests.test_get_table_description: it checks the NotImplementedError of Django's base introspection class.
// No Go counterpart: tests/backends/base/test_introspection.py::SimpleDatabaseIntrospectionTests.test_get_sequences: it checks the NotImplementedError of Django's base introspection class.
// No Go counterpart: tests/backends/base/test_introspection.py::SimpleDatabaseIntrospectionTests.test_get_relations: it checks the NotImplementedError of Django's base introspection class.
// No Go counterpart: tests/backends/base/test_introspection.py::SimpleDatabaseIntrospectionTests.test_get_constraints: it checks the NotImplementedError of Django's base introspection class.

// No Go counterpart: tests/backends/base/test_schema.py::SchemaEditorTests.test_effective_default_callable: Go has no callable defaults that are also values; a default function is always called.

// Each SimpleDatabaseOperationTests test checks a default or the
// NotImplementedError of Django's base operations class, which Go does not
// have.
//
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_deferrable_sql: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_end_transaction_rollback: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_no_limit_value: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_quote_name: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_regex_lookup: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_set_time_zone_sql: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_sql_flush: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_pk_default_value: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_tablespace_sql: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_sequence_reset_by_name_sql: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_adapt_unknown_value_decimal: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_adapt_unknown_value_date: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_adapt_unknown_value_time: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_adapt_timefield_value_none: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_adapt_datetimefield_value_none: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_adapt_timefield_value: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_adapt_timefield_value_unaware: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_format_for_duration_arithmetic: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_date_extract_sql: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_time_extract_sql: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_date_trunc_sql: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_time_trunc_sql: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_datetime_trunc_sql: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_datetime_cast_date_sql: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_datetime_cast_time_sql: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_datetime_extract_sql: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_prepare_join_on_clause: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::DatabaseOperationTests.test_subtract_temporals: Django skips it on SQLite and PostgreSQL, which both subtract temporal values.

// No Go counterpart: tests/backends/mysql (MySQL backend, which Go does not have):
//   - test_creation.py::DatabaseCreationTests: test_create_test_db_database_exists,
//     test_create_test_db_unexpected_error, test_clone_test_db_database_exists,
//     test_clone_test_db_options_ordering, test_clone_test_db_subprocess_mysqldump_error,
//     test_clone_test_db_subprocess_mysql_error
//   - test_features.py::TestFeatures: test_supports_transactions, test_allows_auto_pk_0,
//     test_allows_group_by_selected_pks
//   - test_introspection.py: ParsingTests.test_parse_constraint_columns,
//     StorageEngineTests.test_get_storage_engine,
//     TestCrossDatabaseRelations.test_omit_cross_database_relations
//   - test_operations.py::MySQLOperationsTests: test_sql_flush, test_sql_flush_sequences
//   - test_schema.py::SchemaEditorTests: test_quote_value
//   - tests.py: IsolationLevelTests.test_auto_is_null_auto_config,
//     IsolationLevelTests.test_connect_isolation_level,
//     IsolationLevelTests.test_setting_isolation_level,
//     IsolationLevelTests.test_uppercase_isolation_level,
//     IsolationLevelTests.test_default_isolation_level,
//     IsolationLevelTests.test_isolation_level_validation,
//     Tests.test_check_database_version_supported

// No Go counterpart: tests/backends/oracle (Oracle backend, which Go does not have):
//   - test_creation.py::DatabaseCreationTests: test_create_test_db, test_create_test_user,
//     test_oracle_managed_files
//   - test_introspection.py::DatabaseSequenceTests: test_get_sequences,
//     test_get_sequences_manually_created_index,
//     test_get_table_description_view_default_collation,
//     test_get_table_description_materialized_view_non_default_collation
//   - test_operations.py::OperationsTests: test_sequence_name_truncation, test_bulk_batch_size,
//     test_sql_flush, test_sql_flush_allow_cascade, test_sql_flush_sequences,
//     test_sql_flush_sequences_allow_cascade
//   - tests.py: Tests.test_quote_name, Tests.test_quote_name_db_table, Tests.test_dbms_session,
//     Tests.test_cursor_var, Tests.test_order_of_nls_parameters, Tests.test_boolean_constraints,
//     Tests.test_check_database_version_supported, Tests.test_pool_set_to_true,
//     Tests.test_pool_reuse, Tests.test_cannot_open_new_connection_in_atomic_block,
//     Tests.test_pooling_not_support_persistent_connections,
//     TransactionalTests.test_password_with_at_sign
