package pluginsdk

import (
	"fmt"
	"log"
	"time"

	"google.golang.org/protobuf/types/known/fieldmaskpb"

	"github.com/golang/protobuf/ptypes/wrappers"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/mdb/postgresql/v1"
	operationpb "github.com/yandex-cloud/go-genproto/yandex/cloud/operation"
	postgresqlsdk "github.com/yandex-cloud/go-sdk/v2/services/mdb/postgresql/v1"
	"github.com/yandex-cloud/terraform-provider-yandex/common"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/operationcompat"
	"github.com/yandex-cloud/terraform-provider-yandex/pkg/retry"
	sdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sdkcommon"
	providerconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"
	mdbsdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/sdkcommon"
)

const (
	yandexMDBPostgreSQLDatabaseCreateTimeout = 10 * time.Minute
	yandexMDBPostgreSQLDatabaseReadTimeout   = 1 * time.Minute
	yandexMDBPostgreSQLDatabaseUpdateTimeout = 10 * time.Minute
	yandexMDBPostgreSQLDatabaseDeleteTimeout = 10 * time.Minute
)

func ResourceYandexMDBPostgreSQLDatabase() *schema.Resource {
	return &schema.Resource{
		Description: "Manages a PostgreSQL database within the Yandex Cloud. For more information, see [the official documentation](https://yandex.cloud/docs/managed-postgresql/).",

		Create: resourceYandexMDBPostgreSQLDatabaseCreate,
		Read:   resourceYandexMDBPostgreSQLDatabaseRead,
		Update: resourceYandexMDBPostgreSQLDatabaseUpdate,
		Delete: resourceYandexMDBPostgreSQLDatabaseDelete,
		Importer: &schema.ResourceImporter{
			State: schema.ImportStatePassthrough,
		},

		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(yandexMDBPostgreSQLDatabaseCreateTimeout),
			Read:   schema.DefaultTimeout(yandexMDBPostgreSQLDatabaseReadTimeout),
			Update: schema.DefaultTimeout(yandexMDBPostgreSQLDatabaseUpdateTimeout),
			Delete: schema.DefaultTimeout(yandexMDBPostgreSQLDatabaseDeleteTimeout),
		},

		SchemaVersion: 0,

		Schema: map[string]*schema.Schema{
			"cluster_id": {
				Type:        schema.TypeString,
				Description: "The ID of the PostgreSQL cluster.",
				Required:    true,
			},
			"name": {
				Type:        schema.TypeString,
				Description: "The name of the PostgreSQL database.",
				Required:    true,
			},
			"owner": {
				Type:        schema.TypeString,
				Description: "Name of the user assigned as the owner of the database. Changing this value transfers ownership of the database to another user.",
				Required:    true,
			},
			"lc_collate": {
				Type:        schema.TypeString,
				Description: "POSIX locale for string sorting order. Forbidden to change in an existing database.",
				Optional:    true,
				ForceNew:    true,
				Default:     "C",
			},
			"lc_type": {
				Type:        schema.TypeString,
				Description: "POSIX locale for character classification. Forbidden to change in an existing database.",
				ForceNew:    true,
				Optional:    true,
				Default:     "C",
			},
			"template_db": {
				Type:        schema.TypeString,
				Description: "Name of the template database.",
				ForceNew:    true,
				Optional:    true,
			},
			"extension": {
				Type:        schema.TypeSet,
				Description: "Set of database extensions.",
				Set:         pgExtensionHash,
				Optional:    true,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"name": {
							Type:        schema.TypeString,
							Description: "Name of the database extension. For more information on available extensions see [the official documentation](https://yandex.cloud/docs/managed-postgresql/operations/cluster-extensions).",
							Required:    true,
						},
					},
				},
			},
			"deletion_protection": {
				Type:         schema.TypeString,
				Description:  common.ResourceDescriptions["deletion_protection"],
				Optional:     true,
				Default:      "unspecified",
				ValidateFunc: validation.StringInSlice([]string{"unspecified", "true", "false"}, false),
			},
		},
	}
}

func resourceYandexMDBPostgreSQLDatabaseCreate(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*providerconfig.Config)

	ctx, cancel := config.ContextWithTimeout(d.Timeout(schema.TimeoutUpdate))
	defer cancel()

	clusterID := d.Get("cluster_id").(string)
	databaseSpec, err := expandPgDatabaseSpec(d)
	if err != nil {
		return err
	}
	request := &postgresql.CreateDatabaseRequest{
		ClusterId:    clusterID,
		DatabaseSpec: databaseSpec,
	}

	op, err := sdkcommon.RetryConflictingOperationV2(ctx, config, func() (sdkcommon.SdkV2Operation, error) {
		log.Printf("[DEBUG] Sending PostgreSQL database create request: %+v", request)
		return postgresqlsdk.NewDatabaseClient(config.SDK).Create(ctx, request)
	})

	databaseID := mdbsdkcommon.ConstructResourceId(request.ClusterId, request.DatabaseSpec.Name)
	d.SetId(databaseID)

	if err != nil {
		return fmt.Errorf("error while requesting API to create database in PostgreSQL Cluster %q: %s", clusterID, err)
	}

	if _, err := op.Wait(ctx); err != nil {
		return fmt.Errorf("error while adding database to PostgreSQL Cluster %q: %s", clusterID, err)
	}

	if err := op.Error(); err != nil {
		return fmt.Errorf("creating database for PostgreSQL Cluster %q failed: %s", clusterID, err)
	}

	return resourceYandexMDBPostgreSQLDatabaseRead(d, meta)
}

func expandPgDatabaseSpec(d *schema.ResourceData) (*postgresql.DatabaseSpec, error) {
	out := &postgresql.DatabaseSpec{}

	if v, ok := d.GetOk("name"); ok {
		out.Name = v.(string)
	}

	if v, ok := d.GetOk("owner"); ok {
		out.Owner = v.(string)
	}

	if v, ok := d.GetOk("lc_collate"); ok {
		out.LcCollate = v.(string)
	}

	if v, ok := d.GetOk("template_db"); ok {
		out.TemplateDb = v.(string)
	}

	if v, ok := d.GetOk("lc_type"); ok {
		out.LcCtype = v.(string)
	}

	if v, ok := d.GetOk("extension"); ok {
		es := v.(*schema.Set).List()
		out.Extensions = expandPGExtensions(es)
	}

	if v, ok := d.GetOk("deletion_protection"); ok {
		out.DeletionProtection = mdbPGTristateBooleanName[v.(string)]
	}

	return out, nil
}

func resourceYandexMDBPostgreSQLDatabaseRead(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*providerconfig.Config)

	ctx, cancel := config.ContextWithTimeout(d.Timeout(schema.TimeoutRead))
	defer cancel()

	clusterID, dbname, err := mdbsdkcommon.DeconstructResourceId(d.Id())
	if err != nil {
		return err
	}

	db, err := postgresqlsdk.NewDatabaseClient(config.SDK).Get(ctx, &postgresql.GetDatabaseRequest{
		ClusterId:    clusterID,
		DatabaseName: dbname,
	})
	if err != nil {
		return sdkcommon.HandleNotFoundError(err, d, fmt.Sprintf("Database %q", dbname))
	}

	d.Set("cluster_id", clusterID)
	d.Set("name", db.Name)
	d.Set("owner", db.Owner)
	d.Set("lc_collate", db.LcCollate)
	d.Set("lc_type", db.LcCtype)
	d.Set("template_db", db.TemplateDb)
	d.Set("extension", flattenPGExtensions(db.Extensions))
	d.Set("deletion_protection", mdbPGResolveTristateBoolean(db.DeletionProtection))

	return nil
}

func resourceYandexMDBPostgreSQLDatabaseUpdate(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*providerconfig.Config)
	ctx, cancel := config.ContextWithTimeout(d.Timeout(schema.TimeoutDelete))
	defer cancel()

	clusterID := d.Get("cluster_id").(string)
	extensions := []*postgresql.Extension{}
	if v, ok := d.GetOk("extension"); ok {
		es := v.(*schema.Set).List()
		extensions = expandPGExtensions(es)
	}

	var deletionProtection *wrappers.BoolValue
	if v, ok := d.GetOk("deletion_protection"); ok {
		deletionProtection = mdbPGTristateBooleanName[v.(string)]
	}

	updateMask := &fieldmaskpb.FieldMask{Paths: []string{"cluster_id", "database_name", "new_database_name", "extensions"}}
	if deletionProtection != nil {
		updateMask.Paths = append(updateMask.Paths, "deletion_protection")
	}
	if d.HasChange("owner") {
		updateMask.Paths = append(updateMask.Paths, "owner")
	}

	oldName, newName := d.GetChange("name")
	request := &postgresql.UpdateDatabaseRequest{
		ClusterId:          clusterID,
		DatabaseName:       oldName.(string),
		Owner:              d.Get("owner").(string),
		Extensions:         extensions,
		DeletionProtection: deletionProtection,
		UpdateMask:         updateMask,
	}

	if newName != nil && oldName != newName {
		request.NewDatabaseName = newName.(string)
	}

	op, err := retry.ConflictingOperationV2(ctx, config.SDK, func() (*operationpb.Operation, error) {
		log.Printf("[DEBUG] Sending PostgreSQL database update request: %+v", request)
		return requestPostgreSQLDatabaseUpdate(ctx, config.SDK, request)
	})

	if err != nil {
		return fmt.Errorf("error while requesting API to update database in PostgreSQL Cluster %q: %s", clusterID, err)
	}

	if err := operationcompat.Wait(ctx, config.SDK, op.GetId()); err != nil {
		return fmt.Errorf("error while updating database in PostgreSQL Cluster %q: %s", clusterID, err)
	}

	databaseID := mdbsdkcommon.ConstructResourceId(clusterID, newName.(string))
	d.SetId(databaseID)
	return resourceYandexMDBPostgreSQLDatabaseRead(d, meta)
}

func resourceYandexMDBPostgreSQLDatabaseDelete(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*providerconfig.Config)

	ctx, cancel := config.ContextWithTimeout(d.Timeout(schema.TimeoutDelete))
	defer cancel()

	dbName := d.Get("name").(string)
	clusterID := d.Get("cluster_id").(string)

	request := &postgresql.DeleteDatabaseRequest{
		ClusterId:    clusterID,
		DatabaseName: dbName,
	}
	op, err := sdkcommon.RetryConflictingOperationV2(ctx, config, func() (sdkcommon.SdkV2Operation, error) {
		log.Printf("[DEBUG] Sending PostgreSQL database delete request: %+v", request)
		return postgresqlsdk.NewDatabaseClient(config.SDK).Delete(ctx, request)
	})

	if err != nil {
		return fmt.Errorf("error while requesting API to delete database from PostgreSQL Cluster %q: %s", clusterID, err)
	}

	if _, err := op.Wait(ctx); err != nil {
		return fmt.Errorf("error while deleting database from PostgreSQL Cluster %q: %s", clusterID, err)
	}

	if err := op.Error(); err != nil {
		return fmt.Errorf("deleting database from PostgreSQL Cluster %q failed: %s", clusterID, err)
	}

	return nil
}
