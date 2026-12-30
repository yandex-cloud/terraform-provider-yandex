package acceptance

import (
	kmssdk "github.com/yandex-cloud/go-sdk/v2/services/kms/v1"
	acceptance "github.com/yandex-cloud/terraform-provider-yandex/internal/acceptance"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/acceptanceenv"

	iamfixtures "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/iam/testfixtures"

	kmsfixtures "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/kms/testfixtures"

	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/awserr"
	"github.com/yandex-cloud/terraform-provider-yandex/yandex/services/storage/sdkcommon/s3"
	object_storagesweep "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/storage/sweep"

	awsS3 "github.com/aws/aws-sdk-go/service/s3"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/kms/v1"

	testenv "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/acceptanceenv"

	providerconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"

	svc_object_storage "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/storage/pluginsdk"
)

func TestAccStorageBucket_basic(t *testing.T) {
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	tests := []struct {
		name       string
		configFunc func(int) string
	}{
		{"AWS keys", testAccStorageBucketConfig},
		{"IAM token", testAccStorageBucketWithoutAWSKeysConfig},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			suite := testSuite{t: t}
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { acceptance.PreCheck(t) },
				ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
				CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
				Steps: []resource.TestStep{
					{
						Config: tt.configFunc(rInt),
						Check: resource.ComposeTestCheckFunc(
							suite.testAccCheckStorageBucketExists(resourceName),
							resource.TestCheckResourceAttr(resourceName, "bucket", testAccBucketName(rInt)),
							resource.TestCheckResourceAttr(
								resourceName,
								"bucket_domain_name",
								testAccBucketDomainName(rInt),
							),
						),
					},
				},
			})
		})
	}
}

func TestAccStorageBucket_namePrefix(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketConfigWithNamePrefix(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					resource.TestMatchResourceAttr(resourceName, "bucket", regexp.MustCompile("^tf-test-")),
				),
			},
		},
	})
}

func TestAccStorageBucket_generatedName(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketConfigWithGeneratedName(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
				),
			},
		},
	})
}

func TestAccStorageBucket_Policy(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketConfigWithPolicy(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					suite.testAccCheckStorageBucketPolicy(resourceName, testAccStorageBucketPolicy(rInt)),
				),
			},
		},
	})
}

func TestAccStorageBucket_PolicyNone(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketBasic(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					suite.testAccCheckStorageBucketPolicy(resourceName, ""),
				),
			},
		},
	})
}

func TestAccStorageBucket_PolicyEmpty(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketConfigWithEmptyPolicy(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					suite.testAccCheckStorageBucketPolicy(resourceName, ""),
				),
			},
		},
	})
}

func TestAccStorageBucket_updateAcl(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketAclPreConfig(rInt),
				Check: resource.ComposeTestCheckFunc(
					// Add this delay because anonymous access flags
					// are not applied instantly.
					testAccDelay(time.Second*3),
					suite.testAccCheckStorageBucketExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "acl", "public-read"),
				),
			},
			{
				Config: testAccStorageBucketAclPostConfig(rInt),
				Check: resource.ComposeTestCheckFunc(
					testAccDelay(time.Second*3),
					suite.testAccCheckStorageBucketExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "acl", "private"),
				),
			},
			{
				Config: testAccStorageBucketAclEmptyConfig(rInt),
				Check: resource.ComposeTestCheckFunc(
					testAccDelay(time.Second*3),
					suite.testAccCheckStorageBucketExists(resourceName),
					// this attribute is Computed now, so it doesn't change when it's empty
					resource.TestCheckResourceAttr(resourceName, "acl", "private"),
				),
			},
		},
	})
}

func TestAccStorageBucket_Website_Simple(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketWebsiteConfig(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					wrapWithRetries(suite.testAccCheckStorageBucketWebsite(resourceName, "index.html", "", "", "")),
					resource.TestCheckResourceAttr(resourceName, "website.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "website.0.index_document", "index.html"),
					resource.TestCheckResourceAttr(resourceName, "website.0.error_document", ""),
					resource.TestCheckResourceAttr(resourceName, "website_endpoint", testAccWebsiteEndpoint(rInt)),
				),
			},
			{
				Config: testAccStorageBucketWebsiteConfigWithError(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					wrapWithRetries(suite.testAccCheckStorageBucketWebsite(resourceName, "index.html", "error.html", "", "")),
					resource.TestCheckResourceAttr(resourceName, "website.0.index_document", "index.html"),
					resource.TestCheckResourceAttr(resourceName, "website.0.error_document", "error.html"),
					resource.TestCheckResourceAttr(resourceName, "website_endpoint", testAccWebsiteEndpoint(rInt)),
				),
			},
			{
				Config: testAccStorageBucketConfig(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					wrapWithRetries(suite.testAccCheckStorageBucketWebsite(resourceName, "", "", "", "")),
					resource.TestCheckResourceAttr(resourceName, "website.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "website_endpoint", ""),
				),
			},
		},
	})
}

func TestAccStorageBucket_WebsiteRedirect(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketWebsiteConfigWithRedirect(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					suite.testAccCheckStorageBucketWebsite(resourceName, "", "", "", "hashicorp.com?my=query"),
					resource.TestCheckResourceAttr(resourceName, "website_endpoint", testAccWebsiteEndpoint(rInt)),
				),
			},
		},
	})
}

func TestAccStorageBucket_WebsiteHttpsRedirect(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketWebsiteConfigWithHttpsRedirect(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					suite.testAccCheckStorageBucketWebsite(resourceName, "", "", "https", "hashicorp.com?my=query"),
					resource.TestCheckResourceAttr(resourceName, "website_endpoint", testAccWebsiteEndpoint(rInt)),
				),
			},
		},
	})
}

func TestAccStorageBucket_WebsiteRoutingRules(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketWebsiteConfigWithRoutingRules(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					suite.testAccCheckStorageBucketWebsite(
						resourceName, "index.html", "error.html", "", ""),
					suite.testAccCheckStorageBucketWebsiteRoutingRules(
						resourceName,
						[]*awsS3.RoutingRule{
							{
								Condition: &awsS3.Condition{
									KeyPrefixEquals: aws.String("docs/"),
								},
								Redirect: &awsS3.Redirect{
									HttpRedirectCode:     aws.String("301"),
									Protocol:             aws.String("http"),
									ReplaceKeyPrefixWith: aws.String("documents/"),
								},
							},
						},
					),
					resource.TestCheckResourceAttr(resourceName, "website_endpoint", testAccWebsiteEndpoint(rInt)),
				),
			},
		},
	})
}

func TestAccStorageBucket_shouldFailNotFound(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketDestroyedConfig(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					suite.testAccCheckStorageDestroyBucket(resourceName),
					suite.ensureBucketDeleted(resourceName),
				),
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func TestAccStorageBucket_VersioningNone(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketBasic(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					suite.testAccCheckStorageBucketVersioning(resourceName, ""),
				),
			},
		},
	})
}

func TestAccStorageBucket_VersioningEnabled(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketConfigWithVersioning(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					suite.testAccCheckStorageBucketVersioning(resourceName, awsS3.BucketVersioningStatusEnabled),
				),
			},
			{
				Config: testAccStorageBucketConfigWithDisableVersioning(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					suite.testAccCheckStorageBucketVersioning(resourceName, awsS3.BucketVersioningStatusSuspended),
				),
			},
		},
	})
}

func TestAccStorageBucket_cors_update(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketConfigWithCORS(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					wrapWithRetries(suite.testAccCheckStorageBucketCors(
						resourceName,
						[]*awsS3.CORSRule{
							{
								AllowedHeaders: []*string{aws.String("*")},
								AllowedMethods: []*string{aws.String("PUT"), aws.String("POST")},
								AllowedOrigins: []*string{aws.String("https://www.example.com")},
								ExposeHeaders: []*string{
									aws.String("x-amz-server-side-encryption"),
									aws.String("ETag"),
								},
								MaxAgeSeconds: aws.Int64(3000),
							},
						},
					)),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.allowed_headers.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.allowed_headers.0", "*"),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.allowed_methods.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.allowed_methods.0", "PUT"),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.allowed_methods.1", "POST"),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.allowed_origins.#", "1"),
					resource.TestCheckResourceAttr(
						resourceName,
						"cors_rule.0.allowed_origins.0",
						"https://www.example.com",
					),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.max_age_seconds", "3000"),
				),
			},
			{
				Config: testAccStorageBucketConfigWithCORSUpdated(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					wrapWithRetries(suite.testAccCheckStorageBucketCors(
						resourceName,
						[]*awsS3.CORSRule{
							{
								AllowedHeaders: []*string{aws.String("*")},
								AllowedMethods: []*string{aws.String("GET")},
								AllowedOrigins: []*string{aws.String("https://www.example.ru")},
								ExposeHeaders: []*string{
									aws.String("x-amz-server-side-encryption"),
									aws.String("ETag"),
								},
								MaxAgeSeconds: aws.Int64(2000),
							},
						},
					)),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.allowed_headers.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.allowed_headers.0", "*"),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.allowed_methods.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.allowed_methods.0", "GET"),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.allowed_origins.#", "1"),
					resource.TestCheckResourceAttr(
						resourceName,
						"cors_rule.0.allowed_origins.0",
						"https://www.example.ru",
					),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.max_age_seconds", "2000"),
				),
			},
		},
	})
}

func TestAccStorageBucket_MaxSize(t *testing.T) {
	suite := testSuite{t: t}
	const (
		resourceName = "yandex_storage_bucket.test"
		maxSize      = 1024
	)

	rInt := acctest.RandInt()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketMaxSize(rInt, maxSize),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "max_size", strconv.Itoa(maxSize)),
				),
			},
		},
	})
}

func TestAccStorageBucket_HTTPSConfig(t *testing.T) {
	suite := testSuite{t: t}
	const resourceName = "yandex_storage_bucket.test"

	externalCertificateID := os.Getenv("STORAGE_TEST_CERTIFICATE_ID")
	if externalCertificateID == "" {
		t.Logf("STORAGE_TEST_CERTIFICATE_ID not provided for test")
		t.Skip()
	}

	bucketName := os.Getenv("STORAGE_CERTIFICATE_BUCKET_NAME")
	if bucketName == "" {
		t.Logf("STORAGE_CERTIFICATE_BUCKET_NAME not provided for test")
		t.Skip()
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketHTTPSConfig(bucketName, externalCertificateID),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "https.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "https.0.certificate_id", externalCertificateID),
				),
			}, {
				Config: testAccStorageBucketWithCustomName(bucketName),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "https.#", "0"),
				),
			},
		},
	})
}

func TestAccStorageBucket_AnonymousAccessFlags(t *testing.T) {
	suite := testSuite{t: t}
	const resourceName = "yandex_storage_bucket.test"
	rInt := acctest.RandInt()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketAnonymousAccessFlags(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "anonymous_access_flags.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "anonymous_access_flags.0.read", "true"),
					resource.TestCheckResourceAttr(resourceName, "anonymous_access_flags.0.list", "true"),
					resource.TestCheckResourceAttr(resourceName, "anonymous_access_flags.0.config_read", "true"),
				),
			},
		},
	})
}

func TestAccStorageBucket_StorageClass(t *testing.T) {
	suite := testSuite{t: t}
	const resourceName = "yandex_storage_bucket.test"

	rInt := acctest.RandInt()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketDefaultStorageClassCold(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "default_storage_class", "COLD"),
				),
			},
		},
	})
}

func TestAccStorageBucket_FolderID(t *testing.T) {
	suite := testSuite{t: t}
	const resourceName = "yandex_storage_bucket.test"

	rInt := acctest.RandInt()
	folderID := acceptanceenv.FolderID()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketWithFolderID(rInt, folderID),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "folder_id", folderID),
				),
			},
		},
	})
}

func TestAccStorageBucket_cors_delete(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketConfigWithCORS(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					wrapWithRetries(suite.testAccCheckStorageBucketCors(
						resourceName,
						[]*awsS3.CORSRule{
							{
								AllowedHeaders: []*string{aws.String("*")},
								AllowedMethods: []*string{aws.String("PUT"), aws.String("POST")},
								AllowedOrigins: []*string{aws.String("https://www.example.com")},
								ExposeHeaders: []*string{
									aws.String("x-amz-server-side-encryption"),
									aws.String("ETag"),
								},
								MaxAgeSeconds: aws.Int64(3000),
							},
						},
					)),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.allowed_headers.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.allowed_headers.0", "*"),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.allowed_methods.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.allowed_methods.0", "PUT"),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.allowed_methods.1", "POST"),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.allowed_origins.#", "1"),
					resource.TestCheckResourceAttr(
						resourceName,
						"cors_rule.0.allowed_origins.0",
						"https://www.example.com",
					),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.max_age_seconds", "3000"),
				),
			},
			{
				Config: testAccStorageBucketConfig(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					wrapWithRetries(suite.testAccCheckStorageBucketCors(resourceName, nil)),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.#", "0"),
				),
			},
		},
	})
}

func TestAccStorageBucket_cors_emptyOrigin(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketConfigWithCORSEmptyOrigin(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					suite.testAccCheckStorageBucketCors(resourceName,
						[]*awsS3.CORSRule{
							{
								AllowedHeaders: []*string{aws.String("*")},
								AllowedMethods: []*string{aws.String("PUT"), aws.String("POST")},
								AllowedOrigins: []*string{aws.String("")},
								ExposeHeaders: []*string{
									aws.String("x-amz-server-side-encryption"),
									aws.String("ETag"),
								},
								MaxAgeSeconds: aws.Int64(3000),
							},
						},
					),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.allowed_headers.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.allowed_headers.0", "*"),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.allowed_methods.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.allowed_methods.0", "PUT"),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.allowed_methods.1", "POST"),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.allowed_origins.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.allowed_origins.0", ""),
					resource.TestCheckResourceAttr(resourceName, "cors_rule.0.max_age_seconds", "3000"),
				),
			},
		},
	})
}

func TestAccStorageBucket_SSE(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	keyName := fmt.Sprintf("tf-test-%s", acctest.RandString(10))
	var symmetricKey kms.SymmetricKey

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketSSEDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketSSEDefault(keyName, rInt),
				Check: resource.ComposeTestCheckFunc(
					kmsfixtures.CheckSymmetricKeyExists(acceptance.PluginSDKConfigFunc(t),
						"yandex_kms_symmetric_key.key-a", &symmetricKey),
					suite.testAccCheckStorageBucketExists(resourceName),
					suite.testAccCheckStorageBucketSSE(resourceName,
						&awsS3.ServerSideEncryptionConfiguration{
							Rules: []*awsS3.ServerSideEncryptionRule{
								{
									ApplyServerSideEncryptionByDefault: &awsS3.ServerSideEncryptionByDefault{
										KMSMasterKeyID: &symmetricKey.Id,
										SSEAlgorithm:   aws.String(awsS3.ServerSideEncryptionAwsKms),
									},
								},
							},
						},
					),
				),
			},
		},
	})
}

func TestAccStorageBucket_ObjectLockNone(t *testing.T) {
	suite := testSuite{t: t}
	resourceName := "yandex_storage_bucket.test"

	rInt := acctest.RandInt()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketBasic(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					suite.testAccCheckStorageBucketObjectLockConfiguration(resourceName, nil),
				),
			},
		},
	})
}

func TestAccStorageBucket_ObjectLockEnabled(t *testing.T) {
	suite := testSuite{t: t}
	resourceName := "yandex_storage_bucket.test"

	rInt := acctest.RandInt()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketConfigWithObjectLock(rInt, "", 0, 0),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					suite.testAccCheckStorageBucketObjectLockConfiguration(
						resourceName,
						&awsS3.ObjectLockConfiguration{
							ObjectLockEnabled: aws.String(awsS3.ObjectLockEnabledEnabled),
						},
					),
				),
			},
		},
	})
}

func TestAccStorageBucket_ObjectLockWithDefaultRetentionDays(t *testing.T) {
	suite := testSuite{t: t}
	resourceName := "yandex_storage_bucket.test"

	rInt := acctest.RandInt()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketConfigWithObjectLock(rInt, awsS3.ObjectLockModeGovernance, 10, 0),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					suite.testAccCheckStorageBucketObjectLockConfiguration(
						resourceName,
						&awsS3.ObjectLockConfiguration{
							ObjectLockEnabled: aws.String(awsS3.ObjectLockEnabledEnabled),
							Rule: &awsS3.ObjectLockRule{
								DefaultRetention: &awsS3.DefaultRetention{
									Mode: aws.String(awsS3.ObjectLockModeGovernance),
									Days: aws.Int64(10),
								},
							},
						},
					),
				),
			},
		},
	})
}

func TestAccStorageBucket_ObjectLockWithDefaultRetentionYears(t *testing.T) {
	suite := testSuite{t: t}
	resourceName := "yandex_storage_bucket.test"

	rInt := acctest.RandInt()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketConfigWithObjectLock(rInt, awsS3.ObjectLockModeGovernance, 0, 10),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					suite.testAccCheckStorageBucketObjectLockConfiguration(
						resourceName,
						&awsS3.ObjectLockConfiguration{
							ObjectLockEnabled: aws.String(awsS3.ObjectLockEnabledEnabled),
							Rule: &awsS3.ObjectLockRule{
								DefaultRetention: &awsS3.DefaultRetention{
									Mode:  aws.String(awsS3.ObjectLockModeGovernance),
									Years: aws.Int64(10),
								},
							},
						},
					),
				),
			},
		},
	})
}

func TestAccStorageBucket_Tagging(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	expectedTags := []*awsS3.Tag{{
		Key:   aws.String("some"),
		Value: aws.String("value"),
	}}
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		ErrorCheck:               checkErrorSkipNotImplemented(t),
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketWithTags(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					suite.testAccCheckStorageBucketTagsConfiguration(resourceName, expectedTags),
					resource.TestCheckResourceAttr(resourceName, "tags.%", "1"),
				),
			},
			{
				Config: testAccStorageBucketConfig(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					suite.testAccCheckStorageBucketTagsConfiguration(resourceName, nil),
					resource.TestCheckResourceAttr(resourceName, "tags.%", "0"),
				),
			},
		},
	})
}

func TestStorageBucketName(t *testing.T) {
	validNames := []string{
		"foobar",
		"127.0.0.1",
		"foo..bar",
		"foo.bar.baz",
		"Foo.Bar",
		strings.Repeat("x", 63),
	}

	for _, v := range validNames {
		if err := svc_object_storage.ValidateS3BucketName(v); err != nil {
			t.Fatalf("%q should be a valid storage bucket name", v)
		}
	}

	invalidNames := []string{
		"foo_bar",
		"foo_bar_baz",
		"foo;bar",
		strings.Repeat("x", 64),
	}

	for _, v := range invalidNames {
		if err := svc_object_storage.ValidateS3BucketName(v); err == nil {
			t.Fatalf("%q should not be a valid storage bucket name", v)
		}
	}
}

func TestStorageBucketValidGrantUsesLeastPrivilege(t *testing.T) {
	config := testAccStorageBucketConfigWithValidGrant(1)
	authenticatedUsersGrant := `grant {
		type        = "Group"
		permissions = ["READ"]
		uri         = "http://acs.amazonaws.com/groups/global/AuthenticatedUsers"
	}`
	authenticatedUsersFullControlGrant := strings.Replace(
		authenticatedUsersGrant,
		`permissions = ["READ"]`,
		`permissions = ["FULL_CONTROL"]`,
		1,
	)

	if !strings.Contains(config, authenticatedUsersGrant) {
		t.Fatalf("AuthenticatedUsers grant is not read-only:\n%s", config)
	}
	if strings.Contains(config, authenticatedUsersFullControlGrant) {
		t.Fatalf("AuthenticatedUsers grant contains FULL_CONTROL:\n%s", config)
	}
}

func TestStorageBucketConfigsEnableForceDestroy(t *testing.T) {
	tests := map[string]string{
		"builder":        newBucketConfigBuilder(1).render(),
		"name prefix":    testAccStorageBucketConfigWithNamePrefix(1),
		"generated name": testAccStorageBucketConfigWithGeneratedName(1),
		"logging":        testAccStorageBucketConfigWithLogging(1),
	}

	for name, config := range tests {
		t.Run(name, func(t *testing.T) {
			bucketCount := strings.Count(config, `resource "yandex_storage_bucket"`)
			forceDestroyCount := strings.Count(config, "force_destroy = true")
			if forceDestroyCount != bucketCount {
				t.Fatalf(
					"expected force_destroy for all %d bucket resources, got %d:\n%s",
					bucketCount,
					forceDestroyCount,
					config,
				)
			}
		})
	}
}

func TestSweepStorageBucketsForceDeletes(t *testing.T) {
	const bucketName = "tf-test-bucket"
	deleteCalls := 0

	err := object_storagesweep.SweepStorageBuckets(
		context.Background(),
		[]*awsS3.Bucket{
			{Name: aws.String(bucketName)},
			{Name: aws.String("unrelated-bucket")},
		},
		func(_ context.Context, gotBucketName string, force bool) error {
			deleteCalls++
			if gotBucketName != bucketName {
				t.Errorf("expected bucket %q, got %q", bucketName, gotBucketName)
			}
			if !force {
				t.Error("expected force deletion")
			}
			return nil
		},
	)
	if err != nil {
		t.Fatalf("unexpected sweep error: %v", err)
	}
	if deleteCalls != 1 {
		t.Fatalf("expected exactly one test bucket deletion, got %d", deleteCalls)
	}
}

func (suite testSuite) testAccCheckStorageBucketDestroy(s *terraform.State) error {
	return testAccCheckStorageBucketDestroyWithProvider(s, acceptance.PluginSDKProvider(suite.t))
}

func (suite testSuite) testAccCheckStorageBucketSSEDestroy(s *terraform.State) error {
	err := testAccCheckStorageBucketDestroyWithProvider(s, acceptance.PluginSDKProvider(suite.t))
	if err != nil {
		return err
	}
	return kmsfixtures.CheckSymmetricKeysDestroy(func() (kmsfixtures.SymmetricKeyGetter, error) {
		config, err := acceptance.PluginSDKConfig(suite.t)
		if err != nil {
			return nil, err
		}
		return kmssdk.NewSymmetricKeyClient(config.SDK), nil
	})(s)
}

func testAccCheckStorageBucketDestroyWithProvider(s *terraform.State, provider *schema.Provider) error {
	config := provider.Meta().(*providerconfig.Config)

	check := func(rs *terraform.ResourceState) error {
		s3Client, err := svc_object_storage.GetS3ClientByKeys(context.TODO(), "", "", config)
		if err != nil {
			return err
		}
		conn := s3Client.S3()

		_, err = conn.DeleteBucket(&awsS3.DeleteBucketInput{
			Bucket: aws.String(rs.Primary.ID),
		})
		if err != nil {
			if s3.IsErr(err, s3.NoSuchBucket) {
				return nil
			}
			return err
		}

		return nil
	}

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "yandex_storage_bucket" {
			continue
		}

		err := check(rs)
		if err != nil {
			return err
		}
	}
	return nil
}

func testAccDelay(delay time.Duration) resource.TestCheckFunc {
	return func(*terraform.State) error {
		time.Sleep(delay)
		return nil
	}
}

func (suite testSuite) testAccCheckStorageBucketExists(n string) resource.TestCheckFunc {
	return testAccCheckStorageBucketExistsWithProvider(n, func() *schema.Provider { return acceptance.PluginSDKProvider(suite.t) })
}

func testAccCheckStorageBucketExistsWithProvider(n string, providerF func() *schema.Provider) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}

		provider := providerF()

		s3Client, err := svc_object_storage.GetS3ClientByKeys(
			context.TODO(),
			rs.Primary.Attributes["access_key"],
			rs.Primary.Attributes["secret_key"],
			provider.Meta().(*providerconfig.Config),
		)
		if err != nil {
			return err
		}
		conn := s3Client.S3()

		_, err = conn.HeadBucket(&awsS3.HeadBucketInput{
			Bucket: aws.String(rs.Primary.ID),
		})
		if err != nil {
			if s3.IsErr(err, s3.NoSuchBucket) {
				return fmt.Errorf("bucket not found")
			}
			return err
		}

		return nil
	}
}

func (suite testSuite) testAccCheckStorageDestroyBucket(n string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no storage bucket ID is set")
		}

		providerConfig, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}
		s3Client, err := svc_object_storage.GetS3ClientByKeys(
			context.TODO(),
			rs.Primary.Attributes["access_key"],
			rs.Primary.Attributes["secret_key"],
			providerConfig,
		)
		if err != nil {
			return err
		}
		conn := s3Client.S3()

		_, err = conn.DeleteBucket(&awsS3.DeleteBucketInput{
			Bucket: aws.String(rs.Primary.ID),
		})
		if err != nil {
			return fmt.Errorf(
				"error destroying bucket (%s) in testAccCheckStorageDestroyBucket: %s",
				rs.Primary.ID,
				err,
			)
		}

		return nil
	}
}

func (suite testSuite) testAccCheckStorageBucketPolicy(n string, policy string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs := s.RootModule().Resources[n]
		providerConfig, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}
		s3Client, err := svc_object_storage.GetS3ClientByKeys(
			context.TODO(),
			rs.Primary.Attributes["access_key"],
			rs.Primary.Attributes["secret_key"],
			providerConfig,
		)
		if err != nil {
			return err
		}
		conn := s3Client.S3()

		out, err := conn.GetBucketPolicy(&awsS3.GetBucketPolicyInput{
			Bucket: aws.String(rs.Primary.ID),
		})

		if policy == "" {
			if awsErr, ok := err.(awserr.Error); ok && awsErr.Code() == "NoSuchBucketPolicy" {
				// expected
				return nil
			}
			if err == nil {
				return fmt.Errorf("Expected no policy, got: %#v", *out.Policy)
			} else {
				return fmt.Errorf("GetBucketPolicy error: %v, expected %s", err, policy)
			}
		}
		if err != nil {
			return fmt.Errorf("GetBucketPolicy error: %v, expected %s", err, policy)
		}

		if v := out.Policy; v == nil {
			if policy != "" {
				return fmt.Errorf("bad policy, found nil, expected: %s", policy)
			}
		} else {
			expected := make(map[string]interface{})
			if err := json.Unmarshal([]byte(policy), &expected); err != nil {
				return err
			}
			actual := make(map[string]interface{})
			if err := json.Unmarshal([]byte(*v), &actual); err != nil {
				return err
			}

			if !reflect.DeepEqual(expected, actual) {
				return fmt.Errorf("bad policy, expected: %#v, got %#v", expected, actual)
			}
		}

		return nil
	}
}

func (suite testSuite) testAccCheckStorageBucketWebsite(
	n string,
	indexDoc string,
	errorDoc string,
	redirectProtocol string,
	redirectTo string,
) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs := s.RootModule().Resources[n]
		providerConfig, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}
		s3Client, err := svc_object_storage.GetS3ClientByKeys(
			context.TODO(),
			rs.Primary.Attributes["access_key"],
			rs.Primary.Attributes["secret_key"],
			providerConfig,
		)
		if err != nil {
			return err
		}
		conn := s3Client.S3()

		out, err := conn.GetBucketWebsite(&awsS3.GetBucketWebsiteInput{
			Bucket: aws.String(rs.Primary.ID),
		})
		if err != nil {
			if indexDoc == "" {
				// If we want to assert that the website is not there, than
				// this error is expected
				return nil
			}

			return fmt.Errorf("S3BucketWebsite error: %v", err)
		}

		if v := out.IndexDocument; v == nil {
			if indexDoc != "" {
				return fmt.Errorf("bad index doc, found nil, expected: %s", indexDoc)
			}
		} else {
			if *v.Suffix != indexDoc {
				return fmt.Errorf("bad index doc, expected: %s, got %#v", indexDoc, out.IndexDocument)
			}
		}

		if v := out.ErrorDocument; v == nil {
			if errorDoc != "" {
				return fmt.Errorf("bad error doc, found nil, expected: %s", errorDoc)
			}
		} else {
			if *v.Key != errorDoc {
				return fmt.Errorf("bad error doc, expected: %s, got %#v", errorDoc, out.ErrorDocument)
			}
		}

		if v := out.RedirectAllRequestsTo; v == nil {
			if redirectTo != "" {
				return fmt.Errorf("bad redirect to, found nil, expected: %s", redirectTo)
			}
		} else {
			if *v.HostName != redirectTo {
				return fmt.Errorf("bad redirect to, expected: %s, got %#v", redirectTo, out.RedirectAllRequestsTo)
			}
			if redirectProtocol != "" && v.Protocol != nil && *v.Protocol != redirectProtocol {
				return fmt.Errorf("bad redirect protocol to, expected: %s, got %#v", redirectProtocol, out.RedirectAllRequestsTo)
			}
		}

		return nil
	}
}

func (suite testSuite) testAccCheckStorageBucketWebsiteRoutingRules(n string, routingRules []*awsS3.RoutingRule) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs := s.RootModule().Resources[n]
		providerConfig, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}
		s3Client, err := svc_object_storage.GetS3ClientByKeys(
			context.TODO(),
			rs.Primary.Attributes["access_key"],
			rs.Primary.Attributes["secret_key"],
			providerConfig,
		)
		if err != nil {
			return err
		}
		conn := s3Client.S3()

		out, err := conn.GetBucketWebsite(&awsS3.GetBucketWebsiteInput{
			Bucket: aws.String(rs.Primary.ID),
		})

		if err != nil {
			if routingRules == nil {
				return nil
			}
			return fmt.Errorf("GetBucketWebsite error: %v", err)
		}

		if !reflect.DeepEqual(out.RoutingRules, routingRules) {
			return fmt.Errorf("bad routing rule, expected: %v, got %v", routingRules, out.RoutingRules)
		}

		return nil
	}
}

func (suite testSuite) testAccCheckStorageBucketVersioning(n string, versioningStatus string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs := s.RootModule().Resources[n]
		providerConfig, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}
		s3Client, err := svc_object_storage.GetS3ClientByKeys(
			context.TODO(),
			rs.Primary.Attributes["access_key"],
			rs.Primary.Attributes["secret_key"],
			providerConfig,
		)
		if err != nil {
			return err
		}
		conn := s3Client.S3()

		out, err := conn.GetBucketVersioning(&awsS3.GetBucketVersioningInput{
			Bucket: aws.String(rs.Primary.ID),
		})

		if err != nil {
			return fmt.Errorf("GetBucketVersioning error: %v", err)
		}

		if v := out.Status; v == nil {
			if versioningStatus != "" {
				return fmt.Errorf("bad error versioning status, found nil, expected: %s", versioningStatus)
			}
		} else {
			if *v != versioningStatus {
				return fmt.Errorf("bad error versioning status, expected: %s, got %s", versioningStatus, *v)
			}
		}

		return nil
	}
}

func (suite testSuite) testAccCheckStorageBucketCors(n string, corsRules []*awsS3.CORSRule) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs := s.RootModule().Resources[n]
		providerConfig, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}
		s3Client, err := svc_object_storage.GetS3ClientByKeys(
			context.TODO(),
			rs.Primary.Attributes["access_key"],
			rs.Primary.Attributes["secret_key"],
			providerConfig,
		)
		if err != nil {
			return err
		}
		conn := s3Client.S3()

		out, err := conn.GetBucketCors(&awsS3.GetBucketCorsInput{
			Bucket: aws.String(rs.Primary.ID),
		})
		if err != nil && !s3.IsErr(err, s3.NoSuchCORSConfiguration) {
			return fmt.Errorf("func GetBucketCors error: %v", err)
		}

		if !reflect.DeepEqual(out.CORSRules, corsRules) {
			return fmt.Errorf("bad error cors rule, expected: %v, got %v", corsRules, out.CORSRules)
		}

		return nil
	}
}

func (suite testSuite) testAccCheckStorageBucketLogging(n, b, p string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs := s.RootModule().Resources[n]
		providerConfig, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}
		s3Client, err := svc_object_storage.GetS3ClientByKeys(
			context.TODO(),
			rs.Primary.Attributes["access_key"],
			rs.Primary.Attributes["secret_key"],
			providerConfig,
		)
		if err != nil {
			return err
		}
		conn := s3Client.S3()

		out, err := conn.GetBucketLogging(&awsS3.GetBucketLoggingInput{
			Bucket: aws.String(rs.Primary.ID),
		})

		if err != nil {
			return fmt.Errorf("GetBucketLogging error: %v", err)
		}

		if out.LoggingEnabled == nil {
			return fmt.Errorf("logging not enabled for bucket: %s", rs.Primary.ID)
		}

		tb := s.RootModule().Resources[b]

		if v := out.LoggingEnabled.TargetBucket; v == nil {
			if tb.Primary.ID != "" {
				return fmt.Errorf("bad target bucket, found nil, expected: %s", tb.Primary.ID)
			}
		} else {
			if *v != tb.Primary.ID {
				return fmt.Errorf("bad target bucket, expected: %s, got %s", tb.Primary.ID, *v)
			}
		}

		if v := out.LoggingEnabled.TargetPrefix; v == nil {
			if p != "" {
				return fmt.Errorf("bad target prefix, found nil, expected: %s", p)
			}
		} else {
			if *v != p {
				return fmt.Errorf("bad target prefix, expected: %s, got %s", p, *v)
			}
		}

		return nil
	}
}

func (suite testSuite) testAccCheckStorageBucketSSE(n string, config *awsS3.ServerSideEncryptionConfiguration) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs := s.RootModule().Resources[n]
		providerConfig, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}
		s3Client, err := svc_object_storage.GetS3ClientByKeys(
			context.TODO(),
			rs.Primary.Attributes["access_key"],
			rs.Primary.Attributes["secret_key"],
			providerConfig,
		)
		if err != nil {
			return err
		}
		conn := s3Client.S3()

		out, err := conn.GetBucketEncryption(&awsS3.GetBucketEncryptionInput{
			Bucket: aws.String(rs.Primary.ID),
		})
		if err != nil && !s3.IsErr(err, s3.NoSuchEncryptionConfiguration) {
			return fmt.Errorf("func GetBucketCors error: %v", err)
		}

		if !reflect.DeepEqual(out.ServerSideEncryptionConfiguration, config) {
			return fmt.Errorf(
				"bad error cors rule, expected: %v, got %v",
				config,
				out.ServerSideEncryptionConfiguration,
			)
		}

		return nil
	}
}

func (suite testSuite) testAccCheckStorageBucketTagsConfiguration(n string, config []*awsS3.Tag) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs := s.RootModule().Resources[n]
		providerConfig, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}
		s3Client, err := svc_object_storage.GetS3ClientByKeys(
			context.TODO(),
			rs.Primary.Attributes["access_key"],
			rs.Primary.Attributes["secret_key"],
			providerConfig,
		)
		if err != nil {
			return err
		}
		conn := s3Client.S3()

		out, err := conn.GetBucketTagging(&awsS3.GetBucketTaggingInput{
			Bucket: aws.String(rs.Primary.ID),
		})
		if err != nil {
			return fmt.Errorf("GetBucketTagging error: %v", err)
		}

		if !reflect.DeepEqual(out.TagSet, config) {
			return fmt.Errorf("comparing tags failed: expected: %v, got %v", config, out.TagSet)
		}
		return nil
	}
}

func (suite testSuite) testAccCheckStorageBucketObjectLockConfiguration(
	n string,
	config *awsS3.ObjectLockConfiguration,
) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs := s.RootModule().Resources[n]
		providerConfig, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}
		s3Client, err := svc_object_storage.GetS3ClientByKeys(
			context.TODO(),
			rs.Primary.Attributes["access_key"],
			rs.Primary.Attributes["secret_key"],
			providerConfig,
		)
		if err != nil {
			return err
		}
		conn := s3Client.S3()

		out, err := conn.GetObjectLockConfiguration(&awsS3.GetObjectLockConfigurationInput{
			Bucket: aws.String(rs.Primary.ID),
		})

		awsErr, ok := err.(awserr.Error)

		switch {
		case !ok && err != nil:
			return fmt.Errorf("GetObjectLockConfiguration error: %v", err)

		case ok && awsErr.Code() == "ObjectLockConfigurationNotFoundError":
			if config != nil {
				return fmt.Errorf("bad error object lock config, expected: %v, got <nil>", config)
			}

		default:
			if !reflect.DeepEqual(out.ObjectLockConfiguration, config) {
				return fmt.Errorf(
					"bad error object lock config, expected: %v, got %v",
					config,
					out.ObjectLockConfiguration,
				)
			}
		}

		return nil
	}
}

// These need a bit of randomness as the name can only be used once globally
func testAccBucketName(randInt int) string {
	return fmt.Sprintf("tf-test-bucket-%d", randInt)
}

var testStorageEndpoint = sync.OnceValue(func() string {
	acceptanceenv.Load()
	if os.Getenv("TF_ACC") == "" {
		return "no.storage.endpoint"
	}
	return os.Getenv("YC_STORAGE_ENDPOINT_URL")
})

func testAccBucketDomainName(randInt int) string {
	name, _ := bucketDomainName(fmt.Sprintf("tf-test-bucket-%d", randInt), testStorageEndpoint())
	return name
}

func bucketDomainName(bucket string, endpointURL string) (string, error) {
	// Without a scheme the url will not be parsed as we expect
	// See https://github.com/golang/go/issues/19779
	if !strings.Contains(endpointURL, "//") {
		endpointURL = "//" + endpointURL
	}

	parse, err := url.Parse(endpointURL)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("%s.%s", bucket, parse.Hostname()), nil
}

func testAccWebsiteEndpoint(randInt int) string {
	return fmt.Sprintf("tf-test-bucket-%d.%s", randInt, "website.yandexcloud.net")
}

func newBucketConfigBuilder(randInt int) testAccStorageBucketConfigBuilder {
	const (
		defaultStorageClass  = "STANDARD"
		defaultAnonymousRead = false
		defaultAnonymousList = false
	)
	return testAccStorageBucketConfigBuilder{
		bucketRandomNumber: randInt,
		storageClass:       defaultStorageClass,
		anonymousRead:      defaultAnonymousRead,
		anonymousList:      defaultAnonymousList,
	}
}

const (
	testAccStorageBucketConfigBuilderRoleEditor = "storage.editor"
	testAccStorageBucketConfigBuilderRoleAdmin  = "storage.admin"
)

type testAccStorageBucketConfigBuilder struct {
	bucketRandomNumber int
	customBucketName   string

	beforeBucket     []string
	bucketStatements []string
	afterBucket      []string
	role             string

	storageClass string

	folderID string

	anonymousRead       bool
	anonymousList       bool
	anonymousConfigRead bool

	disableAwsKeys bool
}

func (b testAccStorageBucketConfigBuilder) withCustomName(name string) testAccStorageBucketConfigBuilder {
	b.customBucketName = name
	return b
}

func (b testAccStorageBucketConfigBuilder) withStorageClass(class string) testAccStorageBucketConfigBuilder {
	b.storageClass = class
	return b
}

func (b testAccStorageBucketConfigBuilder) withAnonymousAccessFlags(
	read, list, configRead bool,
) testAccStorageBucketConfigBuilder {
	b.anonymousRead = read
	b.anonymousList = list
	b.anonymousConfigRead = configRead
	return b
}

func (b testAccStorageBucketConfigBuilder) addStatement(statement string) testAccStorageBucketConfigBuilder {
	b.bucketStatements = append(b.bucketStatements, "\t"+statement)
	return b
}

func (b testAccStorageBucketConfigBuilder) before(statement string) testAccStorageBucketConfigBuilder {
	b.beforeBucket = append(b.beforeBucket, statement)
	return b
}

func (b testAccStorageBucketConfigBuilder) asEditor() testAccStorageBucketConfigBuilder {
	b.role = testAccStorageBucketConfigBuilderRoleEditor
	return b
}

func (b testAccStorageBucketConfigBuilder) asAdmin() testAccStorageBucketConfigBuilder {
	b.role = testAccStorageBucketConfigBuilderRoleAdmin
	return b
}

func (b testAccStorageBucketConfigBuilder) withDisabledAccessKeys() testAccStorageBucketConfigBuilder {
	b.disableAwsKeys = true
	return b
}

func (b testAccStorageBucketConfigBuilder) withFolderID(id string) testAccStorageBucketConfigBuilder {
	b.folderID = id
	return b
}

/*
render creates new bucket config. For visual representation, note the following
example of how it might look after calling this method:

	resource "yandex_storage_bucket" "test" {
		bucket = "tf-test-bucket-%d"

		access_key = yandex_iam_service_account_static_access_key.sa-key.access_key
		secret_key = yandex_iam_service_account_static_access_key.sa-key.secret_key

		default_storage_class = "STANDARD"

		anonymous_access_flags {
			list = false
			read = false
		}

		{ bucket statements on each line }
	}

{ after bucket statements on each line }

{ editor / admin IAM config if set }
*/
func (b testAccStorageBucketConfigBuilder) render() string {
	const (
		bucketNameTemplate = "tf-test-bucket-%d"

		baseTemplate = `resource "yandex_storage_bucket" "test" {
	bucket        = "%s"
	force_destroy = true`

		awsKeysTemplate = `
	access_key = yandex_iam_service_account_static_access_key.sa-key.access_key
	secret_key = yandex_iam_service_account_static_access_key.sa-key.secret_key`

		extendedTemplate = `
	default_storage_class = %s

	anonymous_access_flags {
		list = %t
		read = %t
		config_read = %t
	}`

		folderIDTemplate = `folder_id = "%s"`
	)

	var bucketName string
	if b.customBucketName != "" {
		bucketName = b.customBucketName
	} else {
		bucketName = fmt.Sprintf(bucketNameTemplate, b.bucketRandomNumber)
	}

	var out strings.Builder
	if len(b.beforeBucket) > 0 {
		out.WriteString(strings.Join(b.beforeBucket, "\n"))
		out.WriteString("\n")
	}

	out.WriteString(fmt.Sprintf(baseTemplate, bucketName))
	out.WriteString("\n")

	if !b.disableAwsKeys {
		out.WriteString(awsKeysTemplate)
		out.WriteString("\n")
	}

	if len(b.folderID) > 0 {
		out.WriteString(fmt.Sprintf(folderIDTemplate, b.folderID))
		out.WriteString("\n")
	}

	out.WriteString(fmt.Sprintf(
		extendedTemplate,
		strconv.Quote(b.storageClass),
		b.anonymousList,
		b.anonymousRead,
		b.anonymousConfigRead,
	))
	out.WriteString("\n")

	if len(b.bucketStatements) > 0 {
		out.WriteString(strings.Join(b.bucketStatements, "\n"))
		out.WriteString("\n")
	}

	out.WriteString("}\n")

	if len(b.afterBucket) > 0 {
		out.WriteString(strings.Join(b.afterBucket, "\n"))
		out.WriteString("\n")
	}

	switch b.role {
	case testAccStorageBucketConfigBuilderRoleEditor, testAccStorageBucketConfigBuilderRoleAdmin:
		out.WriteString(iamfixtures.ServiceAccountWithRole(b.bucketRandomNumber, b.role))
	}

	return out.String()
}

func testAccStorageBucketConfig(randInt int) string {
	return newBucketConfigBuilder(randInt).
		asEditor().
		render()
}

func testAccStorageBucketWithoutAWSKeysConfig(randInt int) string {
	return newBucketConfigBuilder(randInt).
		withDisabledAccessKeys().
		withFolderID(acceptanceenv.FolderID()).
		asEditor().
		render()
}

func testAccStorageBucketAclPreConfig(randInt int) string {
	const acl = `acl = "public-read"`

	return newBucketConfigBuilder(randInt).
		withAnonymousAccessFlags(true, true, true).
		addStatement(acl).
		asAdmin().
		render()
}

func testAccStorageBucketAclPostConfig(randInt int) string {
	const acl = `acl = "private"`

	return newBucketConfigBuilder(randInt).
		addStatement(acl).
		asAdmin().
		render()
}

func testAccStorageBucketAclEmptyConfig(randInt int) string {
	return newBucketConfigBuilder(randInt).
		asAdmin().
		render()
}

func testAccStorageBucketWebsiteConfig(randInt int) string {
	const website = `website {
		index_document = "index.html"
	}`

	return newBucketConfigBuilder(randInt).
		addStatement(website).
		asEditor().
		render()
}

func testAccStorageBucketWebsiteConfigWithError(randInt int) string {
	const website = `website {
		index_document = "index.html"
		error_document = "error.html"
	}`

	return newBucketConfigBuilder(randInt).
		addStatement(website).
		asEditor().
		render()
}

func testAccStorageBucketWithTags(randInt int) string {
	const tagging = `tags = {
		some = "value"
	}`

	return newBucketConfigBuilder(randInt).
		addStatement(tagging).
		asEditor().
		render()
}

func testAccStorageBucketWebsiteConfigWithRedirect(randInt int) string {
	const website = `website {
		redirect_all_requests_to = "http://hashicorp.com?my=query"
	}`

	return newBucketConfigBuilder(randInt).
		addStatement(website).
		asEditor().
		render()
}

func testAccStorageBucketWebsiteConfigWithHttpsRedirect(randInt int) string {
	const website = `website {
		redirect_all_requests_to = "https://hashicorp.com?my=query"
	}`

	return newBucketConfigBuilder(randInt).
		addStatement(website).
		asEditor().
		render()
}

func testAccStorageBucketWebsiteConfigWithRoutingRules(randInt int) string {
	const website = `website {
		index_document = "index.html"
		error_document = "error.html"

		routing_rules = <<EOF
		[
			{
				"Condition": {
					"KeyPrefixEquals": "docs/"
				},
				"Redirect": {
					"Protocol": "http",
					"HttpRedirectCode": "301",
					"ReplaceKeyPrefixWith": "documents/"
				}
			}
		]
		EOF
	}`

	return newBucketConfigBuilder(randInt).
		addStatement(website).
		asEditor().
		render()
}

func testAccStorageBucketDestroyedConfig(randInt int) string {
	return newBucketConfigBuilder(randInt).
		asEditor().
		render()
}

func testAccStorageBucketConfigWithVersioning(randInt int) string {
	const versioning = `versioning {
		enabled = true
	}`
	return newBucketConfigBuilder(randInt).
		addStatement(versioning).
		asAdmin().
		render()
}

func testAccStorageBucketConfigWithDisableVersioning(randInt int) string {
	const versioning = `versioning {
		enabled = false
	}`

	return newBucketConfigBuilder(randInt).
		addStatement(versioning).
		asAdmin().
		render()
}

func testAccStorageBucketConfigWithObjectLock(randInt int, mode string, days int, years int) string {
	var modeConfig, daysConfig, yearsConfig string
	if days > 0 {
		daysConfig = fmt.Sprintf("days = %d", days)
	}
	if years > 0 {
		yearsConfig = fmt.Sprintf("years = %d", years)
	}
	if len(mode) > 0 {
		modeConfig = fmt.Sprintf(`mode = "%s"`, mode)
	}

	var rule string
	if len(modeConfig)+len(daysConfig)+len(yearsConfig) > 0 {
		rule = fmt.Sprintf(`rule{
				default_retention {
					%[1]s
					%[2]s
					%[3]s
				}
			}`, modeConfig, daysConfig, yearsConfig)
	}

	versioningConfig := `versioning {
		enabled = true
	}`

	objectLockConfig := fmt.Sprintf(`object_lock_configuration {
		object_lock_enabled = "Enabled"
		%s
	}`, rule)

	return newBucketConfigBuilder(randInt).
		addStatement(versioningConfig).
		addStatement(objectLockConfig).
		asAdmin().
		render()
}

func testAccStorageBucketConfigWithCORS(randInt int) string {
	const cors = `cors_rule {
		allowed_headers = ["*"]
		allowed_methods = ["PUT","POST"]
		allowed_origins = ["https://www.example.com"]
		expose_headers  = ["x-amz-server-side-encryption","ETag"]
		max_age_seconds = 3000
	}`

	return newBucketConfigBuilder(randInt).
		addStatement(cors).
		asEditor().
		render()
}

func testAccStorageBucketConfigWithCORSUpdated(randInt int) string {
	const cors = `cors_rule {
		allowed_headers = ["*"]
		allowed_methods = ["GET"]
		allowed_origins = ["https://www.example.ru"]
		expose_headers  = ["x-amz-server-side-encryption","ETag"]
		max_age_seconds = 2000
	}`

	return newBucketConfigBuilder(randInt).
		addStatement(cors).
		asEditor().
		render()
}

func testAccStorageBucketConfigWithCORSEmptyOrigin(randInt int) string {
	const cors = `cors_rule {
		allowed_headers = ["*"]
		allowed_methods = ["PUT","POST"]
		allowed_origins = [""]
		expose_headers = ["x-amz-server-side-encryption","ETag"]
		max_age_seconds = 3000
	}`

	return newBucketConfigBuilder(randInt).
		addStatement(cors).
		asEditor().
		render()
}

func testAccStorageBucketConfigWithNamePrefix(randInt int) string {
	// do not use render here because it use prefix here.
	return `resource "yandex_storage_bucket" "test" {
	bucket_prefix = "tf-test-"
	force_destroy = true

	access_key = yandex_iam_service_account_static_access_key.sa-key.access_key
	secret_key = yandex_iam_service_account_static_access_key.sa-key.secret_key

	default_storage_class = "STANDARD"

	anonymous_access_flags {
		list = false
		read = false
	}
}
` + iamfixtures.ServiceAccountWithEditor(randInt)
}

func testAccStorageBucketConfigWithGeneratedName(randInt int) string {
	// do not use render here because name will be generated.
	return `resource "yandex_storage_bucket" "test" {
	force_destroy = true

	access_key = yandex_iam_service_account_static_access_key.sa-key.access_key
	secret_key = yandex_iam_service_account_static_access_key.sa-key.secret_key

	default_storage_class = "STANDARD"

	anonymous_access_flags {
		list = false
		read = false
	}
}
` + iamfixtures.ServiceAccountWithEditor(randInt)
}

func testAccStorageBucketConfigWithLogging(randInt int) string {
	const stmt = `logging {
    		target_bucket = yandex_storage_bucket.log_bucket.id
		target_prefix = "log/"
  	}`

	before := fmt.Sprintf(`resource "yandex_storage_bucket" "log_bucket" {
	  	bucket        = "tf-test-bucket-%[1]d-log"
	force_destroy = true

	access_key = yandex_iam_service_account_static_access_key.sa-key.access_key
	secret_key = yandex_iam_service_account_static_access_key.sa-key.secret_key

	default_storage_class = "STANDARD"

	anonymous_access_flags {
		list = false
		read = false
	}
}`, randInt)

	return newBucketConfigBuilder(randInt).
		before(before).
		addStatement(stmt).
		asAdmin().
		render()
}

func testAccStorageBucketConfigWithLifecycle(randInt int) string {
	const acl = `acl = "private"`
	const stmt = `lifecycle_rule {
		id      = "id1"
		prefix  = "path1/"
		enabled = true

		expiration {
			days = 365
		}
	}`

	return newBucketConfigBuilder(randInt).
		addStatement(acl).
		addStatement(stmt).
		asAdmin().
		render()
}

func testAccStorageBucketConfigWithVersioningLifecycle(randInt int) string {
	const acl = `acl = "private"`
	const lifecycle = `lifecycle_rule {
		id      = "id1"
		prefix  = "path1/"
		enabled = true

		noncurrent_version_expiration {
			days = 365
		}
	}

	lifecycle_rule {
		id      = "id2"
		prefix  = "path2/"
		enabled = false

		noncurrent_version_expiration {
			days = 365
		}
	}`

	return newBucketConfigBuilder(randInt).
		addStatement(acl).
		addStatement(lifecycle).
		asAdmin().
		render()
}

func testAccStorageBucketConfigLifecycleRuleExpirationEmptyConfigurationBlock(randInt int) string {
	const stmt = `lifecycle_rule {
	enabled = true
	id      = "id1"

	expiration {}
}`

	return newBucketConfigBuilder(randInt).
		addStatement(stmt).
		asAdmin().
		render()
}

func testAccStorageBucketConfigLifecycleRuleAbortIncompleteMultipartUploadDays(randInt int) string {
	const stmt = `lifecycle_rule {
	abort_incomplete_multipart_upload_days = 7
	enabled                                = true
	id                                     = "id1"
}`

	return newBucketConfigBuilder(randInt).
		addStatement(stmt).
		asAdmin().
		render()
}

func testAccStorageBucketConfigWithTransitionToIceStorage(randInt int) string {
	const lifecycle = `lifecycle_rule {
	enabled = true
	id      = "id1"

	transition {
      days          = 30
      storage_class = "ICE"
    }
}`
	return newBucketConfigBuilder(randInt).
		addStatement(lifecycle).
		asAdmin().
		render()
}

func testAccStorageBucketConfigWithNonCurrentVersionTransitionToIceStorage(randInt int) string {
	const lifecycle = `lifecycle_rule {
	enabled = true
	id      = "id1"

	noncurrent_version_transition {
      days          = 30
      storage_class = "ICE"
    }
}`
	return newBucketConfigBuilder(randInt).
		addStatement(lifecycle).
		asAdmin().
		render()
}

func testAccStorageBucketConfigWithNewerNoncurrentVersions(randInt int) string {
	const acl = `acl = "private"`
	const lifecycle = `lifecycle_rule {
	id      = "id1"
	prefix  = "path1/"
	enabled = true

	noncurrent_version_expiration {
		days                     = 90
		newer_noncurrent_versions = 3
	}
}

lifecycle_rule {
	id      = "id2"
	prefix  = "path2/"
	enabled = true

	noncurrent_version_transition {
		days                      = 30
		storage_class             = "ICE"
		newer_noncurrent_versions = 2
	}
}`

	return newBucketConfigBuilder(randInt).
		addStatement(acl).
		addStatement(lifecycle).
		asAdmin().
		render()
}

func testAccStorageBucketConfigWithValidGrant(randInt int) string {
	const grants = `grant {
		id          = yandex_iam_service_account.sa.id
		type        = "CanonicalUser"
		permissions = ["READ", "WRITE"]
  	}

	grant {
		type        = "Group"
		permissions = ["READ"]
		uri         = "http://acs.amazonaws.com/groups/global/AuthenticatedUsers"
	}`

	return newBucketConfigBuilder(randInt).
		addStatement(grants).
		asAdmin().
		render()
}

func testAccStorageBucketConfigWithLifecycleFilter(randInt int) string {
	const lifecycle = `lifecycle_rule {
		id      = "id1"
		enabled = true

		prefix  = "path1/"
		expiration {
			days = 365
		}
	}

	lifecycle_rule {
		id      = "id2"
		enabled = true

		filter {
			prefix  = "path2/"
		}
		expiration {}
	}

	lifecycle_rule {
		id      = "id3"
		enabled = true

		filter {
			tag {
				key = "key1"
				value = "value1"
			}
		}
		expiration {}
	}

	lifecycle_rule {
		id      = "id4"
		enabled = true

		filter {
			object_size_greater_than = 1000
		}
		expiration {}
	}

	lifecycle_rule {
		id      = "id5"
		enabled = true

		filter {
			object_size_less_than = 10000
		}
		expiration {}
	}

	lifecycle_rule {
		id      = "id6"
		enabled = true

		filter {
			and {
				object_size_greater_than = 1000
				object_size_less_than = 30000
				prefix  = "path4/"
				tags = {
					key2 = "value2"
					key3 = "value3"
				}
			}
		}
		expiration {}
	}`

	return newBucketConfigBuilder(randInt).
		addStatement(lifecycle).
		asAdmin().
		render()
}

func testAccStorageBucketSSEDefault(keyName string, randInt int) string {
	const sse = `server_side_encryption_configuration {
		rule {
			apply_server_side_encryption_by_default {
				kms_master_key_id = yandex_kms_symmetric_key.key-a.id
				sse_algorithm     = "aws:kms"
			}
		}
	}`

	before := fmt.Sprintf(`resource "yandex_kms_symmetric_key" "key-a" {
	name              = "%s"
	description       = "description for key-a"
	default_algorithm = "AES_128"
	rotation_period   = "24h"

	labels = {
		tf-label    = "tf-label-value-a"
		empty-label = ""
	}
}`, keyName)

	return newBucketConfigBuilder(randInt).
		before(before).
		addStatement(sse).
		asAdmin().
		render()
}

func testAccStorageBucketBasic(randInt int) string {
	return newBucketConfigBuilder(randInt).
		asAdmin().
		render()
}

func testAccStorageBucketPolicy(randInt int) string {
	return fmt.Sprintf(`{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Sid": "TestPolicySid",
      "Effect": "Allow",
      "Principal": "*",
      "Action": "s3:*",
      "Resource": [
        "arn:aws:s3:::tf-test-bucket-%[1]d/*",
        "arn:aws:s3:::tf-test-bucket-%[1]d"
      ]
    },
    {
      "Sid": "TestPolicySid",
      "Effect": "Deny",
      "Principal": "*",
      "Action": "s3:PutObject",
      "Resource": [
        "arn:aws:s3:::tf-test-bucket-%[1]d/*",
        "arn:aws:s3:::tf-test-bucket-%[1]d"
      ]
    }
  ]
}`, randInt)
}

func testAccStorageBucketConfigWithPolicy(randInt int) string {
	const acl = `acl = "public-read"`
	policy := "policy = " + strconv.Quote(testAccStorageBucketPolicy(randInt))
	return newBucketConfigBuilder(randInt).
		withAnonymousAccessFlags(true, true, true).
		addStatement(policy).
		addStatement(acl).
		asAdmin().
		render()
}

func testAccStorageBucketConfigWithEmptyPolicy(randInt int) string {
	const acl = `acl = "public-read"`

	return newBucketConfigBuilder(randInt).
		addStatement(acl).
		asAdmin().
		render()
}

func testAccStorageBucketMaxSize(randInt int, maxSize int) string {
	maxSizeStmt := fmt.Sprintf(`max_size = %d`, maxSize)

	return newBucketConfigBuilder(randInt).
		asEditor().
		addStatement(maxSizeStmt).
		render()
}

func testAccStorageBucketWithCustomName(name string) string {
	return newBucketConfigBuilder(0).
		withCustomName(name).
		asEditor().
		render()
}

func testAccStorageBucketHTTPSConfig(bucketName, certID string) string {
	httpsStmt := fmt.Sprintf(`https {
		certificate_id = "%s"
	}`, certID)

	return newBucketConfigBuilder(0).
		withCustomName(bucketName).
		asEditor().
		addStatement(httpsStmt).
		render()
}

func testAccStorageBucketDefaultStorageClassCold(randInt int) string {
	return newBucketConfigBuilder(randInt).
		asEditor().
		withStorageClass("COLD").
		render()
}

func testAccStorageBucketWithFolderID(randInt int, folderID string) string {
	folderStmt := fmt.Sprintf("folder_id = %q", folderID)

	return newBucketConfigBuilder(randInt).
		asEditor().
		addStatement(folderStmt).
		render()
}

func testAccStorageBucketAnonymousAccessFlags(randInt int) string {
	return newBucketConfigBuilder(randInt).
		asEditor().
		withAnonymousAccessFlags(true, true, true).
		render()
}

func testAccStorageBucketDisabledStaticKeyAuth(randInt int, disabled bool) string {
	disabledStaticKeyAuthStmt := fmt.Sprintf(`disabled_statickey_auth = %t`, disabled)

	return newBucketConfigBuilder(randInt).
		asEditor().
		withFolderID(acceptanceenv.FolderID()).
		withDisabledAccessKeys().
		addStatement(disabledStaticKeyAuthStmt).
		render()
}

func TestAccStorageBucket_DisabledStaticKeyAuth(t *testing.T) {
	suite := testSuite{t: t}
	const resourceName = "yandex_storage_bucket.test"
	rInt := acctest.RandInt()

	// save OS env vars
	envVars := []string{"YC_STORAGE_ACCESS_KEY", "YC_STORAGE_SECRET_KEY"}
	saveEnvVariable := testenv.SaveAndUnset(envVars)
	defer func() {
		// restore OS env vars
		if err := testenv.Restore(saveEnvVariable); err != nil {
			t.Fatal("failed to restore OS env vars:", envVars, "after test", t.Name(), " - error:", err)
		}
	}()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketDisabledStaticKeyAuth(rInt, false),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "disabled_statickey_auth", "false"),
				),
			},
			{
				Config: testAccStorageBucketDisabledStaticKeyAuth(rInt, true),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "disabled_statickey_auth", "true"),
				),
			},
		},
	})
}

func TestAccStorageBucket_Logging(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketConfigWithLogging(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					suite.testAccCheckStorageBucketLogging(resourceName, "yandex_storage_bucket.log_bucket", "log/"),
				),
			},
		},
	})
}

func TestAccStorageBucket_LifecycleBasic(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketConfigWithLifecycle(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.0.id", "id1"),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.0.filter.0.prefix", "path1/"),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.0.expiration.0.days", "365"),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.0.expiration.0.date", ""),
					resource.TestCheckResourceAttr(
						resourceName,
						"lifecycle_rule.0.expiration.0.expired_object_delete_marker",
						"false",
					),
				),
			},
		},
	})
}

func TestAccStorageBucket_LifecycleVersioning(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketConfigWithVersioningLifecycle(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.0.id", "id1"),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.0.filter.0.prefix", "path1/"),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.0.enabled", "true"),
					resource.TestCheckResourceAttr(
						resourceName,
						"lifecycle_rule.0.noncurrent_version_expiration.0.days",
						"365",
					),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.1.id", "id2"),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.1.filter.0.prefix", "path2/"),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.1.enabled", "false"),
					resource.TestCheckResourceAttr(
						resourceName,
						"lifecycle_rule.1.noncurrent_version_expiration.0.days",
						"365",
					),
				),
			},
		},
	})
}

// Reference: https://github.com/hashicorp/terraform-provider-aws/issues/11420
func TestAccStorageBucket_LifecycleRule_Expiration_EmptyConfigurationBlock(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketConfigLifecycleRuleExpirationEmptyConfigurationBlock(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
				),
			},
		},
	})
}

// Reference: https://github.com/hashicorp/terraform-provider-aws/issues/15138
func TestAccStorageBucket_LifecycleRule_AbortIncompleteMultipartUploadDays_NoExpiration(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketConfigLifecycleRuleAbortIncompleteMultipartUploadDays(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
				),
			},
		},
	})
}

func TestAccStorageBucket_LifecycleRule_TransitionToIceStorage(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketConfigWithTransitionToIceStorage(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.0.transition.0.storage_class", "ICE"),
				),
			},
		},
	})
}

func TestAccStorageBucket_LifecycleRule_NonCurrentVersionTransitionToIceStorage(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketConfigWithNonCurrentVersionTransitionToIceStorage(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					resource.TestCheckResourceAttr(
						resourceName,
						"lifecycle_rule.0.noncurrent_version_transition.0.storage_class",
						"ICE",
					),
				),
			},
		},
	})
}

func TestAccStorageBucketLifecycleNewerNoncurrentVersions(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketConfigWithNewerNoncurrentVersions(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.0.id", "id1"),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.0.enabled", "true"),
					resource.TestCheckResourceAttr(
						resourceName,
						"lifecycle_rule.0.noncurrent_version_expiration.0.days",
						"90",
					),
					resource.TestCheckResourceAttr(
						resourceName,
						"lifecycle_rule.0.noncurrent_version_expiration.0.newer_noncurrent_versions",
						"3",
					),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.1.id", "id2"),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.1.enabled", "true"),
					resource.TestCheckResourceAttr(
						resourceName,
						"lifecycle_rule.1.noncurrent_version_transition.0.days",
						"30",
					),
					resource.TestCheckResourceAttr(
						resourceName,
						"lifecycle_rule.1.noncurrent_version_transition.0.storage_class",
						"ICE",
					),
					resource.TestCheckResourceAttr(
						resourceName,
						"lifecycle_rule.1.noncurrent_version_transition.0.newer_noncurrent_versions",
						"2",
					),
				),
			},
		},
	})
}

func TestAccStorageBucket_Grants(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketConfigWithValidGrant(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "grant.#", "2"),
					resource.TestCheckTypeSetElemNestedAttrs(
						resourceName,
						"grant.*",
						map[string]string{
							"uri":           "http://acs.amazonaws.com/groups/global/AuthenticatedUsers",
							"type":          "Group",
							"permissions.#": "1",
						},
					),
					resource.TestCheckTypeSetElemNestedAttrs(
						resourceName,
						"grant.*",
						map[string]string{
							"type":          "CanonicalUser",
							"permissions.#": "2",
						},
					),
					resource.TestCheckTypeSetElemAttr(resourceName, "grant.*.permissions.*", "READ"),
					resource.TestCheckTypeSetElemAttr(resourceName, "grant.*.permissions.*", "WRITE"),
				),
			},
		},
	})
}

func TestAccStorageBucket_LifecycleFilter(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketConfigWithLifecycleFilter(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.0.id", "id1"),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.0.enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.0.expiration.0.days", "365"),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.0.expiration.0.date", ""),
					resource.TestCheckResourceAttr(
						resourceName,
						"lifecycle_rule.0.expiration.0.expired_object_delete_marker",
						"false",
					),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.0.filter.0.prefix", "path1/"),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.1.id", "id2"),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.1.enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.1.filter.0.prefix", "path2/"),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.2.id", "id3"),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.2.enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.2.filter.0.tag.0.key", "key1"),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.2.filter.0.tag.0.value", "value1"),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.3.id", "id4"),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.3.enabled", "true"),
					resource.TestCheckResourceAttr(
						resourceName,
						"lifecycle_rule.3.filter.0.object_size_greater_than",
						"1000",
					),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.4.id", "id5"),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.4.enabled", "true"),
					resource.TestCheckResourceAttr(
						resourceName,
						"lifecycle_rule.4.filter.0.object_size_less_than",
						"10000",
					),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.5.id", "id6"),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.5.enabled", "true"),
					resource.TestCheckResourceAttr(
						resourceName,
						"lifecycle_rule.5.filter.0.and.0.object_size_greater_than",
						"1000",
					),
					resource.TestCheckResourceAttr(
						resourceName,
						"lifecycle_rule.5.filter.0.and.0.object_size_less_than",
						"30000",
					),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.5.filter.0.and.0.prefix", "path4/"),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.5.filter.0.and.0.tags.key2", "value2"),
					resource.TestCheckResourceAttr(resourceName, "lifecycle_rule.5.filter.0.and.0.tags.key3", "value3"),
				),
			},
		},
	})
}

// Test yandex_storage_bucket import with policy operation
func TestAccStorageBucket_ImportBasic(t *testing.T) {
	suite := testSuite{t: t}
	rInt := acctest.RandInt()
	resourceName := "yandex_storage_bucket.test"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(t),
		CheckDestroy:             suite.testAccCheckStorageBucketDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccStorageBucketConfigWithPolicy(rInt),
				Check: resource.ComposeTestCheckFunc(
					suite.testAccCheckStorageBucketExists(resourceName),
					suite.testAccCheckStorageBucketPolicy(resourceName, testAccStorageBucketPolicy(rInt)),
				),
			},
		},
	})
}

func wrapWithRetries(f resource.TestCheckFunc) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		err := f(s)
		for i := 0; err != nil && i < 6; i++ {
			time.Sleep(time.Second * 20)
			err = f(s)
		}
		return err
	}
}

func (suite testSuite) ensureBucketDeleted(n string) resource.TestCheckFunc {
	return wrapWithRetries(func(s *terraform.State) error {
		rs := s.RootModule().Resources[n]
		providerConfig, configErr := acceptance.PluginSDKConfig(suite.t)
		if configErr != nil {
			return configErr
		}
		s3Client, err := svc_object_storage.GetS3ClientByKeys(
			context.TODO(),
			rs.Primary.Attributes["access_key"],
			rs.Primary.Attributes["secret_key"],
			providerConfig,
		)
		if err != nil {
			return err
		}
		return checkBucketDeleted(rs.Primary.ID, s3Client.S3())
	})
}

func checkBucketDeleted(ID string, conn *awsS3.S3) error {
	_, err := conn.HeadBucket(&awsS3.HeadBucketInput{
		Bucket: aws.String(ID),
	})

	if err == nil {
		return fmt.Errorf("expected NoSuchBucket error, got none")
	}

	awsErr, ok := err.(awserr.RequestFailure)

	if !ok {
		return fmt.Errorf("got unexpected error type: %v", err)
	}

	if awsErr.StatusCode() != 404 {
		return fmt.Errorf("expected NotFound error, got: %v", err)
	}

	return nil
}

func TestResourceExampleInstanceStateUpgradeV0(t *testing.T) {

	cases := map[string]struct {
		V0 map[string]any
		V1 map[string]any
	}{
		"empty_lc": {
			V0: map[string]any{
				"bucket":         "test",
				"lifecycle_rule": []interface{}{},
			},
			V1: map[string]any{
				"bucket":         "test",
				"lifecycle_rule": []interface{}{},
			},
		},
		"filled_lc": {
			V0: map[string]any{
				"bucket": "test",
				"lifecycle_rule": []map[string]any{
					{
						"id": "1",
						"tags": map[string]string{
							"key1": "value1",
							"key2": "value2",
						},
					},
					{
						"id": "2",
						"tags": map[string]string{
							"key11": "value11",
							"key22": "value22",
						},
					},
				},
			},
			V1: map[string]any{
				"bucket": "test",
				"lifecycle_rule": []map[string]interface{}{
					{"id": "1"},
					{"id": "2"},
				},
			},
		},
	}

	for tn, tc := range cases {
		t.Run(tn, func(t *testing.T) {
			actualV1, err := svc_object_storage.ResourceYandexStorageBucketStateUpgradeV0(context.TODO(), tc.V0, nil)
			if err != nil {
				t.Fatalf("error migrating state: %s", err)
			}

			if !reflect.DeepEqual(tc.V1, actualV1) {
				t.Fatalf("\n\nexpected:\n\n%#v\n\ngot:\n\n%#v\n\n", tc.V1, actualV1)
			}
		})
	}
}
