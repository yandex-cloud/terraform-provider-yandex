package acceptance

import (
	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"
	object_storagesweep "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/storage/sweep"

	"bytes"
	"context"
	"fmt"
	"strconv"
	"testing"
	"text/template"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/audittrails/v1"
	audittrailssdk "github.com/yandex-cloud/go-sdk/v2/services/audittrails/v1"
	statecheck "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance/statecheck"
	sdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sdkcommon"
)

// Tests for Storage with Any/Some filters trail create/update/import/delete operations
// Requires YC_STORAGE_ACCESS_KEY/YC_STORAGE_SECRET_KEY environment variables
func TestAccResourceAuditTrailsTrail_storage(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	saName := acctest.RandomWithPrefix("tf-acc-trail-storage-sa")
	bucketTestName := acctest.RandomWithPrefix("tf-acc-trail-initial-bucket")
	updatedBucketTestName := acctest.RandomWithPrefix("tf-acc-trail-updated-bucket")
	trailTestName := acctest.RandomWithPrefix("tf-acc-trail")

	// base config describes required resources for this test - we will reuse it to check only trail update logic
	tfBaseConfig := auditTrailsServiceAccountConfig(saName) + auditTrailsStorageResourceConfig(bucketTestName) + auditTrailsStorageResourceConfig(updatedBucketTestName)
	initialTrail := auditTrailsStorageConfig(trailTestName, bucketTestName, saName, "300s")

	updatedTrail := initialTrail
	updatedTrail.StorageDestination = trailStorageDestination{
		BucketName:        updatedBucketTestName,
		ObjectPrefix:      "some-prefix",
		AggregationPeriod: "1m",
	}
	updatedTrail.FilteringPolicy.DataEventFilters[1].DnsFilter.IncludeNonrecursiveQueries = false

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckYandexAuditTrailsTrailAllDestroyed, // delete is called for each resource and checked
		Steps: []resource.TestStep{
			// create base infrastructure
			{
				Config: tfBaseConfig,
			},
			// create base storage destination trail with full filter
			{
				Config: tfBaseConfig + initialTrail.toTerraformResource(),
				Check:  checkTrail(initialTrail, false),
			},
			// check that it could be correctly imported
			auditTrailsTrailImportStep(trailTestName),
			// update the trail - change destination bucket
			{
				Config: tfBaseConfig + updatedTrail.toTerraformResource(),
				Check:  checkTrail(updatedTrail, false),
			},
			// check that it could be correctly imported
			auditTrailsTrailImportStep(trailTestName),
			// delete the trail to ensure that after cleaning the bucket, we won't receive any new events
			{
				Config: tfBaseConfig,
			},
			// clean used buckets before finishing the test
			{
				PreConfig: cleanBuckets,
				Config:    tfBaseConfig,
			},
		},
	})
}

func cleanBuckets() {
	err := object_storagesweep.SweepObjects("")
	if err != nil {
		fmt.Printf("Failed to clean buckets: %s\n", err.Error())
	}
}

// Tests for Logging trail create/update/import/delete operations
func TestAccResourceAuditTrailsTrail_logging(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	saName := acctest.RandomWithPrefix("tf-acc-trail-logging-sa")
	loggingTestName := acctest.RandomWithPrefix("tf-acc-trail-initial-group")
	updatedLoggingTestName := acctest.RandomWithPrefix("tf-acc-trail-updated-group")
	trailTestName := acctest.RandomWithPrefix("tf-acc-trail")

	// base config describes required resources for this test - we will reuse it to check only trail update logic
	tfBaseConfig := auditTrailsServiceAccountConfig(saName) + auditTrailsLoggingResourceConfig(loggingTestName) + auditTrailsLoggingResourceConfig(updatedLoggingTestName)
	initialTrail := auditTrailsLoggingConfig(trailTestName, loggingTestName, saName)

	updatedTrail := initialTrail
	updatedTrail.LoggingDestination = trailLoggingDestination{
		LogGroupName: updatedLoggingTestName,
	}
	updatedTrail.FilteringPolicy.DataEventFilters[2].DnsFilter.IncludeNonrecursiveQueries = true

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckYandexAuditTrailsTrailAllDestroyed, // delete is called for each resource and checked
		Steps: []resource.TestStep{
			// create base logging infrastructure
			{
				Config: tfBaseConfig,
			},
			// create base logging destination trail with minimal filter
			{
				Config: tfBaseConfig + initialTrail.toTerraformResource(),
				Check:  checkTrail(initialTrail, false),
			},
			// check that it could be correctly imported
			auditTrailsTrailImportStep(trailTestName),
			// update the trail - change log group
			{
				Config: tfBaseConfig + updatedTrail.toTerraformResource(),
				Check:  checkTrail(updatedTrail, false),
			},
			// check that it could be correctly imported
			auditTrailsTrailImportStep(trailTestName),
		},
	})
}

func TestAccResourceAuditTrailsTrail_monium(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	saName := acctest.RandomWithPrefix("tf-acc-trail-monium-sa")
	trailTestName := acctest.RandomWithPrefix("tf-acc-trail")
	tfBaseConfig := auditTrailsServiceAccountConfig(saName)
	initialTrail := auditTrailsMoniumConfig(trailTestName, saName)

	updatedTrail := initialTrail
	updatedTrail.Description = "updated Monium trail"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckYandexAuditTrailsTrailAllDestroyed,
		Steps: []resource.TestStep{
			{
				Config: tfBaseConfig,
			},
			{
				Config: tfBaseConfig + initialTrail.toTerraformResource(),
				Check:  checkTrail(initialTrail, false),
			},
			auditTrailsTrailImportStep(trailTestName),
			{
				Config: tfBaseConfig + updatedTrail.toTerraformResource(),
				Check:  checkTrail(updatedTrail, false),
			},
			auditTrailsTrailImportStep(trailTestName),
		},
	})
}

func TestAccResourceAuditTrailsTrail_dataStream(t *testing.T) {
	suite := testSuite{t: t}
	t.Parallel()

	saName := acctest.RandomWithPrefix("tf-acc-trail-yds-sa")
	ydbTestName := acctest.RandomWithPrefix("tf-acc-trail-ydb")
	streamTestName := acctest.RandomWithPrefix("tf-acc-trail-stream")
	updatedStreamTestName := acctest.RandomWithPrefix("tf-acc-trail-updated-stream")
	trailTestName := acctest.RandomWithPrefix("tf-acc-trail")

	// base config describes required resources for this test - we will reuse it to check only trail update logic
	tfYdbConfig := auditTrailsYdbResourceConfig(ydbTestName)
	tfBaseConfig := tfYdbConfig + auditTrailsServiceAccountConfig(saName) + auditTrailsYdsResourceConfig(ydbTestName, streamTestName) + auditTrailsYdsResourceConfig(ydbTestName, updatedStreamTestName)
	initialTrail := auditTrailsYdsConfig(trailTestName, ydbTestName, streamTestName, saName)

	updatedTrail := initialTrail
	updatedTrail.YDSDestination = trailDataStreamDestination{
		YdbName:    ydbTestName,
		StreamName: updatedStreamTestName,
		Codec:      "GZIP",
	}
	updatedTrail.FilteringPolicy.DataEventFilters[0].DnsFilter.IncludeNonrecursiveQueries = false

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckYandexAuditTrailsTrailAllDestroyed, // delete is called for each resource and checked
		Steps: []resource.TestStep{
			// create YDB infrastructure
			{
				Config: tfYdbConfig,
			},
			// create base infrastructure
			{
				PreConfig: waitForYdb,
				Config:    tfBaseConfig,
			},
			// create base yds destination trail with minimal filter
			{
				Config: tfBaseConfig + initialTrail.toTerraformResource(),
				Check:  checkTrail(initialTrail, false),
			},
			// check that it could be correctly imported
			auditTrailsTrailImportStep(trailTestName),
			// update the trail - change ydb and stream name
			{
				Config: tfBaseConfig + updatedTrail.toTerraformResource(),
				Check:  checkTrail(updatedTrail, false),
			},
			// check that it could be correctly imported
			auditTrailsTrailImportStep(trailTestName),
		},
	})
}

// we will wait until YDB cluster is ready to be used
// this is needed because serverless_database resource is created when DB is transferred into PROVISIONING state
func waitForYdb() {
	time.Sleep(1 * time.Minute)
}

func checkTrail(trail yandexAuditTrailsTrail, dataSourceCheck bool) resource.TestCheckFunc {
	resourceName := "yandex_audit_trails_trail." + trail.Name
	if dataSourceCheck {
		resourceName = "data." + resourceName
	}

	checks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttr(resourceName, "name", trail.Name),
		resource.TestCheckResourceAttr(resourceName, "description", trail.Description),
		resolveAndCheckSaID(resourceName, trail.ServiceAccountName),
		resource.TestCheckResourceAttr(resourceName, "folder_id", trail.FolderID),
	}

	for key, value := range trail.Labels {
		checks = append(checks, resource.TestCheckResourceAttr(resourceName, "labels."+key, value))
	}

	if storageConfig := trail.StorageDestination; storageConfig != (trailStorageDestination{}) {
		checks = append(checks, resource.TestCheckResourceAttr(resourceName,
			"storage_destination.0.bucket_name", storageConfig.BucketName))
		checks = append(checks, resource.TestCheckResourceAttr(resourceName,
			"storage_destination.0.object_prefix", storageConfig.ObjectPrefix))
		if storageConfig.AggregationPeriod != "" {
			checks = append(checks, statecheck.CheckAttributeWithSuppress(sdkcommon.ShouldSuppressDiffForTimeDuration, resourceName,
				"storage_destination.0.aggregation_period", storageConfig.AggregationPeriod))
		}
	} else {
		checks = append(checks, resource.TestCheckResourceAttr(resourceName, "storage_destination.#", "0"))
	}

	if loggingConfig := trail.LoggingDestination; loggingConfig != (trailLoggingDestination{}) {
		checks = append(checks, resolveAndCheckLogGroupID(resourceName, trail.LoggingDestination.LogGroupName))
	} else {
		checks = append(checks, resource.TestCheckResourceAttr(resourceName, "logging_destination.#", "0"))
	}

	if dataStreamConfig := trail.YDSDestination; dataStreamConfig != (trailDataStreamDestination{}) {
		checks = append(checks, resolveAndCheckYdbID(resourceName, dataStreamConfig.YdbName))
		checks = append(checks, resource.TestCheckResourceAttr(resourceName,
			"data_stream_destination.0.stream_name", dataStreamConfig.StreamName))
		checks = append(checks, resource.TestCheckResourceAttr(resourceName,
			"data_stream_destination.0.codec", getCodec(dataStreamConfig)))
	} else {
		checks = append(checks, resource.TestCheckResourceAttr(resourceName, "data_stream_destination.#", "0"))
	}

	if trail.MoniumDestination {
		checks = append(checks, resource.TestCheckResourceAttr(resourceName, "monium_destination.#", "1"))
	} else {
		checks = append(checks, resource.TestCheckResourceAttr(resourceName, "monium_destination.#", "0"))
	}

	managementFilter := trail.FilteringPolicy.ManagementFilter
	managementFilterStatePrefix := "filtering_policy.0.management_events_filter.0."
	checks = append(checks, checkResourceScopes(
		resourceName,
		managementFilterStatePrefix+"resource_scope.",
		managementFilter.ResourceScope,
	)...)
	checks = append(checks, checkFieldFilterRules(
		resourceName,
		managementFilterStatePrefix+"include_rule.",
		managementFilter.IncludeRules,
	)...)
	checks = append(checks, checkFieldFilterRules(
		resourceName,
		managementFilterStatePrefix+"exclude_rule.",
		managementFilter.ExcludeRules,
	)...)

	dataEventFilters := trail.FilteringPolicy.DataEventFilters
	for i, dataEventFilter := range dataEventFilters {
		statePrefix := fmt.Sprintf("filtering_policy.0.data_events_filter.%d.", i)
		checks = append(checks, checkDataEventFilter(resourceName, statePrefix, dataEventFilter)...)
	}

	return resource.ComposeTestCheckFunc(checks...)
}

func checkDataEventFilter(resourceName string, statePrefix string, dataEventFilter trailDataEventFilter) []resource.TestCheckFunc {
	var checks []resource.TestCheckFunc

	checks = append(checks, resource.TestCheckResourceAttr(resourceName, statePrefix+"service", dataEventFilter.Service))
	checks = append(checks, checkResourceScopes(
		resourceName,
		statePrefix+"resource_scope.",
		dataEventFilter.ResourceScope,
	)...)
	checks = append(checks, checkFieldFilterRules(
		resourceName,
		statePrefix+"include_rule.",
		dataEventFilter.IncludeRules,
	)...)
	checks = append(checks, checkFieldFilterRules(
		resourceName,
		statePrefix+"exclude_rule.",
		dataEventFilter.ExcludeRules,
	)...)

	for i, includedEvent := range dataEventFilter.IncludedEvents {
		statePath := fmt.Sprintf("%sincluded_events.%d", statePrefix, i)
		checks = append(checks, resource.TestCheckResourceAttr(resourceName, statePath, includedEvent))
	}

	for i, excludedEvent := range dataEventFilter.ExcludedEvents {
		statePath := fmt.Sprintf("%sexcluded_events.%d", statePrefix, i)
		checks = append(checks, resource.TestCheckResourceAttr(resourceName, statePath, excludedEvent))
	}

	if dataEventFilter.Service == "dns" {
		checks = append(checks, resource.TestCheckResourceAttr(
			resourceName,
			statePrefix+"dns_filter.0.include_nonrecursive_queries",
			strconv.FormatBool(dataEventFilter.DnsFilter.IncludeNonrecursiveQueries),
		))
	} else {
		checks = append(checks, resource.TestCheckResourceAttr(
			resourceName,
			statePrefix+"dns_filter.#",
			"0",
		))
	}

	return checks
}

func checkFieldFilterRules(
	resourceName string,
	statePrefix string,
	expected []trailFieldFilterRule,
) []resource.TestCheckFunc {
	checks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttr(resourceName, statePrefix+"#", fmt.Sprint(len(expected))),
	}

	for ruleIndex, rule := range expected {
		conditionStatePrefix := fmt.Sprintf("%s%d.condition.", statePrefix, ruleIndex)
		checks = append(checks, resource.TestCheckResourceAttr(
			resourceName,
			conditionStatePrefix+"#",
			fmt.Sprint(len(rule.Conditions)),
		))

		for conditionIndex, condition := range rule.Conditions {
			conditionStatePath := fmt.Sprintf("%s%d.", conditionStatePrefix, conditionIndex)
			checks = append(checks,
				resource.TestCheckResourceAttr(resourceName, conditionStatePath+"field", condition.Field),
				resource.TestCheckResourceAttr(resourceName, conditionStatePath+"operator", condition.Operator),
				resource.TestCheckResourceAttr(
					resourceName,
					conditionStatePath+"values.#",
					fmt.Sprint(len(condition.Values)),
				),
			)

			for valueIndex, value := range condition.Values {
				checks = append(checks, resource.TestCheckResourceAttr(
					resourceName,
					fmt.Sprintf("%svalues.%d", conditionStatePath, valueIndex),
					value,
				))
			}
		}
	}

	return checks
}

func checkResourceScopes(resourceName string, statePrefix string, expected []trailResourceEntry) []resource.TestCheckFunc {
	var checks []resource.TestCheckFunc

	resourceEntryLen := len(expected)
	checks = append(checks, resource.TestCheckResourceAttr(resourceName, statePrefix+"#", fmt.Sprint(resourceEntryLen)))

	for i := 0; i < resourceEntryLen; i++ {
		nestedResourceStatePrefix := fmt.Sprintf("%s%d.", statePrefix, i)
		checks = append(checks, checkResource(nestedResourceStatePrefix, resourceName, expected[i])...)
	}

	return checks
}

func checkResource(statePrefix string, resourceName string, resourceEntry trailResourceEntry) []resource.TestCheckFunc {
	var checks []resource.TestCheckFunc

	checks = append(checks, resource.TestCheckResourceAttr(resourceName, statePrefix+"resource_id", resourceEntry.ResourceId))
	checks = append(checks, resource.TestCheckResourceAttr(resourceName, statePrefix+"resource_type", resourceEntry.ResourceType))
	return checks
}

func getResourceAttr(state *terraform.State, resourceName, attrName string) (string, error) {
	resourceState, ok := state.RootModule().Resources[resourceName]
	if !ok {
		return "", fmt.Errorf("can't find %s resource", resourceName)
	}

	attrValue, ok := resourceState.Primary.Attributes[attrName]
	if !ok {
		return "", fmt.Errorf("can't find '%s' attr for %s resource", attrName, resourceName)
	}
	return attrValue, nil
}

func resolveAndCheckSaID(trailResource, serviceAccountName string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		serviceAccountID, err := getResourceAttr(state, "yandex_iam_service_account."+serviceAccountName, "id")
		if err != nil {
			return err
		}

		trailSaID, err := getResourceAttr(state, trailResource, "service_account_id")
		if err != nil {
			return err
		}

		if serviceAccountID != trailSaID {
			return fmt.Errorf("service account IDs from main state and trail state do not match: %s %s",
				serviceAccountID, trailSaID)
		}
		return nil
	}
}

func resolveAndCheckLogGroupID(trailResource, logGroupName string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		logGroupID, err := getResourceAttr(state, "yandex_logging_group."+logGroupName, "id")
		if err != nil {
			return err
		}

		trailLogGroupID, err := getResourceAttr(state, trailResource, "logging_destination.0.log_group_id")
		if err != nil {
			return err
		}

		if logGroupID != trailLogGroupID {
			return fmt.Errorf("log group IDs from main state and trail state do not match: %s %s",
				logGroupID, trailLogGroupID)
		}
		return nil
	}
}

func resolveAndCheckYdbID(trailResource, ydbName string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		databaseID, err := getResourceAttr(state, "yandex_ydb_database_serverless."+ydbName, "id")
		if err != nil {
			return err
		}

		trailDatabaseID, err := getResourceAttr(state, trailResource, "data_stream_destination.0.database_id")
		if err != nil {
			return err
		}

		if databaseID != trailDatabaseID {
			return fmt.Errorf("database IDs from main state and trail state do not match: %s %s",
				databaseID, trailDatabaseID)
		}
		return nil
	}
}

func getCodec(dataStreamDestination trailDataStreamDestination) string {
	if dataStreamDestination.Codec != "" {
		return dataStreamDestination.Codec
	} else {
		return "RAW"
	}
}

func auditTrailsYdsConfig(trailResourceName, ydbName, streamName, saName string) yandexAuditTrailsTrail {
	return yandexAuditTrailsTrail{
		Name:               trailResourceName,
		FolderID:           acceptance.FolderID(),
		Description:        "some desc",
		Labels:             map[string]string{"a": "b"},
		ServiceAccountName: saName,
		YDSDestination: trailDataStreamDestination{
			YdbName:    ydbName,
			StreamName: streamName,
		},
		FilteringPolicy: trailFilteringPolicy{
			ManagementFilter: trailManagementFilter{
				ResourceScope: []trailResourceEntry{
					{
						ResourceId:   acceptance.FolderID(),
						ResourceType: "resource-manager.folder",
					},
				},
				IncludeRules: []trailFieldFilterRule{
					{
						Conditions: []trailFieldCondition{
							{
								Field:    "$.event_type",
								Operator: "IN",
								Values: []string{
									"yandex.cloud.audit.audittrails.CreateTrail",
									"yandex.cloud.audit.audittrails.UpdateTrail",
								},
							},
						},
					},
				},
				ExcludeRules: []trailFieldFilterRule{
					{
						Conditions: []trailFieldCondition{
							{
								Field:    "$.request_metadata.remote_address",
								Operator: "IP_IN",
								Values:   []string{"10.0.0.0/8"},
							},
						},
					},
				},
			},
			DataEventFilters: []trailDataEventFilter{
				{
					Service: "dns",
					ResourceScope: []trailResourceEntry{
						{
							ResourceId:   acceptance.FolderID(),
							ResourceType: "resource-manager.folder",
						},
					},
					DnsFilter: trailDnsFilter{
						IncludeNonrecursiveQueries: false,
					},
				},
			},
		},
	}
}

func auditTrailsLoggingConfig(trailResourceName, logGroupName, saName string) yandexAuditTrailsTrail {
	return yandexAuditTrailsTrail{
		Name:               trailResourceName,
		FolderID:           acceptance.FolderID(),
		Description:        "some desc",
		Labels:             map[string]string{"a": "b"},
		ServiceAccountName: saName,
		LoggingDestination: trailLoggingDestination{
			LogGroupName: logGroupName,
		},
		FilteringPolicy: trailFilteringPolicy{
			ManagementFilter: trailManagementFilter{
				ResourceScope: []trailResourceEntry{
					{
						ResourceId:   acceptance.FolderID(),
						ResourceType: "resource-manager.folder",
					},
				},
			},
			DataEventFilters: []trailDataEventFilter{
				{
					Service: "kms",
					ResourceScope: []trailResourceEntry{
						{
							ResourceId:   acceptance.FolderID(),
							ResourceType: "resource-manager.folder",
						},
					},
					IncludedEvents: []string{
						"yandex.cloud.audit.kms.Encrypt",
						"yandex.cloud.audit.kms.Decrypt",
					},
					IncludeRules: []trailFieldFilterRule{
						{
							Conditions: []trailFieldCondition{
								{
									Field:    "$.details.key_id",
									Operator: "IN",
									Values:   []string{"key-a", "key-b"},
								},
							},
						},
					},
				},
				{
					Service: "iam",
					ResourceScope: []trailResourceEntry{
						{
							ResourceId:   acceptance.FolderID(),
							ResourceType: "resource-manager.folder",
						},
					},
					ExcludedEvents: []string{
						"yandex.cloud.audit.iam.oslogin.CheckSshPolicy",
					},
					ExcludeRules: []trailFieldFilterRule{
						{
							Conditions: []trailFieldCondition{
								{
									Field:    "$.request_metadata.remote_address",
									Operator: "IP_IN",
									Values:   []string{"192.0.2.0/24"},
								},
							},
						},
					},
				},
				{
					Service: "dns",
					ResourceScope: []trailResourceEntry{
						{
							ResourceId:   acceptance.FolderID(),
							ResourceType: "resource-manager.folder",
						},
					},
					DnsFilter: trailDnsFilter{
						IncludeNonrecursiveQueries: false,
					},
				},
			},
		},
	}
}

func auditTrailsMoniumConfig(trailResourceName, saName string) yandexAuditTrailsTrail {
	return yandexAuditTrailsTrail{
		Name:               trailResourceName,
		FolderID:           acceptance.FolderID(),
		Description:        "some desc",
		Labels:             map[string]string{"a": "b"},
		ServiceAccountName: saName,
		MoniumDestination:  true,
		FilteringPolicy: trailFilteringPolicy{
			ManagementFilter: trailManagementFilter{
				ResourceScope: []trailResourceEntry{
					{
						ResourceId:   acceptance.FolderID(),
						ResourceType: "resource-manager.folder",
					},
				},
			},
		},
	}
}

func auditTrailsStorageConfig(trailResourceName, bucketName, saName, aggregationPeriod string) yandexAuditTrailsTrail {
	return yandexAuditTrailsTrail{
		Name:               trailResourceName,
		FolderID:           acceptance.FolderID(),
		Description:        "some desc",
		Labels:             map[string]string{"a": "b"},
		ServiceAccountName: saName,
		StorageDestination: trailStorageDestination{
			BucketName:        bucketName,
			AggregationPeriod: aggregationPeriod,
		},
		FilteringPolicy: trailFilteringPolicy{
			ManagementFilter: trailManagementFilter{
				ResourceScope: []trailResourceEntry{
					{
						ResourceId:   acceptance.FolderID(),
						ResourceType: "resource-manager.folder",
					},
				},
			},
			DataEventFilters: []trailDataEventFilter{
				{
					Service: "storage",
					ResourceScope: []trailResourceEntry{
						{
							ResourceId:   bucketName,
							ResourceType: "storage.bucket",
						},
					},
				},
				{
					Service: "dns",
					ResourceScope: []trailResourceEntry{
						{
							ResourceId:   acceptance.FolderID(),
							ResourceType: "resource-manager.folder",
						},
					},
					DnsFilter: trailDnsFilter{
						IncludeNonrecursiveQueries: true,
					},
				},
			},
		},
	}
}

func auditTrailsTrailImportStep(trailResourceName string) resource.TestStep {
	return resource.TestStep{
		ResourceName:      "yandex_audit_trails_trail." + trailResourceName,
		ImportState:       true,
		ImportStateVerify: true,
	}
}

func (suite testSuite) testAccCheckYandexAuditTrailsTrailAllDestroyed(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "yandex_audit_trails_trail" {
			continue
		}
		if err := suite.testAccCheckYandexAuditTrailsTrailDestroyed(rs.Primary.Attributes["trail_id"]); err != nil {
			return err
		}
	}
	return nil
}

func (suite testSuite) testAccCheckYandexAuditTrailsTrailDestroyed(id string) error {
	config, configErr := acceptance.PluginSDKConfig(suite.t)
	if configErr != nil {
		return configErr
	}

	client := audittrailssdk.NewTrailClient(config.SDK)

	_, err := client.Get(context.Background(), &audittrails.GetTrailRequest{
		TrailId: id,
	})
	if err == nil {
		return fmt.Errorf("AuditTrailTrail %s still exists", id)
	}
	return nil
}

func auditTrailsServiceAccountConfig(saName string) string {
	return sdkcommon.TemplateConfig(saResourceTemplate, map[string]interface{}{"SaName": saName, "FolderId": acceptance.FolderID()})
}

// for_each not allowed https://github.com/hashicorp/terraform-plugin-sdk/issues/536
const saResourceTemplate = `
resource "yandex_iam_service_account" "{{.SaName}}" {
  name = "{{.SaName}}"
  description = "trail acceptance tests SA"
}

resource "yandex_resourcemanager_folder_iam_member" "role-1-{{.SaName}}" {
  folder_id = "{{.FolderId}}"
  role      = "audit-trails.viewer"
  member    = "serviceAccount:${yandex_iam_service_account.{{.SaName}}.id}"
}

resource "yandex_resourcemanager_folder_iam_member" "role-2-{{.SaName}}" {
  folder_id = "{{.FolderId}}"
  role      =  "storage.uploader"
  member    = "serviceAccount:${yandex_iam_service_account.{{.SaName}}.id}"
}

resource "yandex_resourcemanager_folder_iam_member" "role-3-{{.SaName}}" {
  folder_id = "{{.FolderId}}"
  role      = "logging.writer"
  member    = "serviceAccount:${yandex_iam_service_account.{{.SaName}}.id}"
}

resource "yandex_resourcemanager_folder_iam_member" "role-4-{{.SaName}}" {
  folder_id = "{{.FolderId}}"
  role      = "yds.writer"
  member    = "serviceAccount:${yandex_iam_service_account.{{.SaName}}.id}"
}

resource "yandex_resourcemanager_folder_iam_member" "role-5-{{.SaName}}" {
  folder_id = "{{.FolderId}}"
  role      = "ydb.viewer"
  member    = "serviceAccount:${yandex_iam_service_account.{{.SaName}}.id}"
}

resource "yandex_resourcemanager_folder_iam_member" "role-6-{{.SaName}}" {
  folder_id = "{{.FolderId}}"
  role      = "logging.viewer"
  member    = "serviceAccount:${yandex_iam_service_account.{{.SaName}}.id}"
}
`

func auditTrailsStorageResourceConfig(bucketName string) string {
	return sdkcommon.TemplateConfig(storageResourcesTemplate, map[string]interface{}{"BucketName": bucketName, "FolderId": acceptance.FolderID()})
}

const storageResourcesTemplate = `
resource "yandex_storage_bucket" "{{.BucketName}}" {
  bucket = "{{.BucketName}}"
  folder_id = "{{.FolderId}}"
}
`

func auditTrailsLoggingResourceConfig(logGroupName string) string {
	return sdkcommon.TemplateConfig(loggingResourcesTemplate, map[string]interface{}{"LogGroupName": logGroupName})
}

const loggingResourcesTemplate = `
resource "yandex_logging_group" "{{.LogGroupName}}" {
  name      = "{{.LogGroupName}}"
}
`

func auditTrailsYdbResourceConfig(ydbName string) string {
	return sdkcommon.TemplateConfig(ydbResourceTemplate, map[string]interface{}{"YdbName": ydbName})
}

func auditTrailsYdsResourceConfig(ydbName, topicName string) string {
	return sdkcommon.TemplateConfig(ydsResourcesTemplate, map[string]interface{}{"YdbName": ydbName, "TopicName": topicName})
}

const ydbResourceTemplate = `
resource "yandex_ydb_database_serverless" "{{.YdbName}}" {
  name = "{{.YdbName}}"
  location_id = "global"
}
`

const ydsResourcesTemplate = `
resource "yandex_ydb_topic" "{{.TopicName}}" {
  database_endpoint = yandex_ydb_database_serverless.{{.YdbName}}.ydb_full_endpoint
  name = "{{.TopicName}}"

  supported_codecs = ["raw", "gzip"]
  partitions_count = 1
}
`

const trailResourceTemplate = `
resource "yandex_audit_trails_trail" "{{.Name}}" {
 name = "{{.Name}}"
 folder_id = "{{.FolderID}}"
 description = "{{.Description}}"
  
 labels = {
    {{range $key, $value := .Labels}}
    {{$key}} = "{{$value}}"
    {{end}}
 }
  
 service_account_id = yandex_iam_service_account.{{.ServiceAccountName}}.id
  
 {{if .LoggingDestination.LogGroupName}}
 {{with .LoggingDestination}}
 logging_destination {
    log_group_id = yandex_logging_group.{{.LogGroupName}}.id
 }
 {{end}}
 {{end}}
 
 {{if .YDSDestination.StreamName}}
 {{with .YDSDestination}}
 data_stream_destination {
    database_id = yandex_ydb_database_serverless.{{.YdbName}}.id
    stream_name = "{{.StreamName}}"
	{{if .Codec}}
	{{with .Codec}}
	codec = "{{.}}"
	{{end}}
	{{end}}
 }
 {{end}}
 {{end}}

 {{if .StorageDestination.BucketName}}
 {{with .StorageDestination}}
 storage_destination {
    bucket_name = "{{.BucketName}}"
    {{if .AggregationPeriod}}
    aggregation_period = "{{.AggregationPeriod}}"
    {{end}}
    {{if .ObjectPrefix}}
    {{with .ObjectPrefix}}
    object_prefix = "{{.}}"
    {{end}}
    {{end}}
 }
 {{end}}
 {{end}}

 {{if .MoniumDestination}}
 monium_destination {}
 {{end}}

 filtering_policy {
    {{if .FilteringPolicy.ManagementFilter}}
	management_events_filter {
	  {{range .FilteringPolicy.ManagementFilter.ResourceScope}}
	  resource_scope {
	    resource_id = "{{.ResourceId}}"
		resource_type = "{{.ResourceType}}"
	  }
	  {{end}}

	  {{range .FilteringPolicy.ManagementFilter.IncludeRules}}
	  include_rule {
	    {{range .Conditions}}
	    condition {
	      field = "{{.Field}}"
	      operator = "{{.Operator}}"
	      values = [
	        {{range .Values}}
	        "{{.}}",
	        {{end}}
	      ]
	    }
	    {{end}}
	  }
	  {{end}}

	  {{range .FilteringPolicy.ManagementFilter.ExcludeRules}}
	  exclude_rule {
	    {{range .Conditions}}
	    condition {
	      field = "{{.Field}}"
	      operator = "{{.Operator}}"
	      values = [
	        {{range .Values}}
	        "{{.}}",
	        {{end}}
	      ]
	    }
	    {{end}}
	  }
	  {{end}}
	}
	{{end}}
    {{range .FilteringPolicy.DataEventFilters}}
	data_events_filter {
	  service = "{{.Service}}"

	  {{range .ResourceScope}}
	  resource_scope {
	    resource_id = "{{.ResourceId}}"
		resource_type = "{{.ResourceType}}"
	  }
	  {{end}}

	  {{if .IncludedEvents}}
	  included_events = [
	  {{range .IncludedEvents}}
	    "{{.}}",
	  {{end}}
	  ]
	  {{end}}

	  {{if .ExcludedEvents}}
	  excluded_events = [
	  {{range .ExcludedEvents}}
	    "{{.}}",
	  {{end}}
	  ]
	  {{end}}

	  {{range .IncludeRules}}
	  include_rule {
	    {{range .Conditions}}
	    condition {
	      field = "{{.Field}}"
	      operator = "{{.Operator}}"
	      values = [
	        {{range .Values}}
	        "{{.}}",
	        {{end}}
	      ]
	    }
	    {{end}}
	  }
	  {{end}}

	  {{range .ExcludeRules}}
	  exclude_rule {
	    {{range .Conditions}}
	    condition {
	      field = "{{.Field}}"
	      operator = "{{.Operator}}"
	      values = [
	        {{range .Values}}
	        "{{.}}",
	        {{end}}
	      ]
	    }
	    {{end}}
	  }
	  {{end}}

	  {{if eq .Service "dns"}}
	  dns_filter {
	 	include_nonrecursive_queries = {{.DnsFilter.IncludeNonrecursiveQueries}}
	  }
	  {{end}}
	}
	{{end}}
 }
}
`

type trailLoggingDestination struct {
	LogGroupName string
}

type trailDataStreamDestination struct {
	YdbName    string
	StreamName string
	Codec      string
}

type trailStorageDestination struct {
	BucketName        string
	ObjectPrefix      string
	AggregationPeriod string
}

type trailManagementFilter struct {
	ResourceScope []trailResourceEntry
	IncludeRules  []trailFieldFilterRule
	ExcludeRules  []trailFieldFilterRule
}

type trailDataEventFilter struct {
	Service        string
	ResourceScope  []trailResourceEntry
	IncludedEvents []string
	ExcludedEvents []string
	IncludeRules   []trailFieldFilterRule
	ExcludeRules   []trailFieldFilterRule
	DnsFilter      trailDnsFilter
}

type trailFieldFilterRule struct {
	Conditions []trailFieldCondition
}

type trailFieldCondition struct {
	Field    string
	Operator string
	Values   []string
}

type trailDnsFilter struct {
	IncludeNonrecursiveQueries bool
}

type trailResourceEntry struct {
	ResourceId   string
	ResourceType string
}

type trailFilteringPolicy struct {
	ManagementFilter trailManagementFilter
	DataEventFilters []trailDataEventFilter
}

type yandexAuditTrailsTrail struct {
	Name               string
	FolderID           string
	Description        string
	Labels             map[string]string
	ServiceAccountName string
	LoggingDestination trailLoggingDestination
	YDSDestination     trailDataStreamDestination
	StorageDestination trailStorageDestination
	MoniumDestination  bool
	FilteringPolicy    trailFilteringPolicy
}

func (t yandexAuditTrailsTrail) toTerraformResource() string {
	tmpl := template.Must(template.New("auditTrailsTrail").Parse(trailResourceTemplate))
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, t); err != nil {
		panic(err)
	}
	fmt.Println(buf.String())
	return buf.String()
}
