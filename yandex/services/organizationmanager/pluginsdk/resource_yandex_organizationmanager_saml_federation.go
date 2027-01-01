package pluginsdk

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/organizationmanager/v1/saml"
	samlsdk "github.com/yandex-cloud/go-sdk/v2/services/organizationmanager/v1/saml"
	"github.com/yandex-cloud/terraform-provider-yandex/common"
	sdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sdkcommon"
	providerconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"
	"google.golang.org/genproto/protobuf/field_mask"
)

const YandexOrganizationManagerSamlFederationDefaultTimeout = 1 * time.Minute

func ResourceYandexOrganizationManagerSamlFederation() *schema.Resource {
	return &schema.Resource{
		Description: "Allows management of a single SAML Federation within an existing Yandex Cloud Organization.",

		Create: resourceYandexOrganizationManagerSamlFederationCreate,
		Read:   resourceYandexOrganizationManagerSamlFederationRead,
		Update: resourceYandexOrganizationManagerSamlFederationUpdate,
		Delete: resourceYandexOrganizationManagerSamlFederationDelete,
		Importer: &schema.ResourceImporter{
			State: schema.ImportStatePassthrough,
		},

		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(YandexOrganizationManagerSamlFederationDefaultTimeout),
			Read:   schema.DefaultTimeout(YandexOrganizationManagerSamlFederationDefaultTimeout),
			Update: schema.DefaultTimeout(YandexOrganizationManagerSamlFederationDefaultTimeout),
			Delete: schema.DefaultTimeout(YandexOrganizationManagerSamlFederationDefaultTimeout),
		},

		SchemaVersion: 0,

		Schema: map[string]*schema.Schema{
			"name": {
				Type:        schema.TypeString,
				Description: common.ResourceDescriptions["name"],
				Required:    true,
			},

			"description": {
				Type:        schema.TypeString,
				Description: common.ResourceDescriptions["description"],
				Optional:    true,
			},

			"organization_id": {
				Type:        schema.TypeString,
				Description: "The organization to attach this SAML Federation to.",
				ForceNew:    true,
				Required:    true,
			},

			"labels": {
				Type:        schema.TypeMap,
				Description: common.ResourceDescriptions["labels"],
				Optional:    true,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Set:         schema.HashString,
			},
			"issuer": {
				Type:        schema.TypeString,
				Description: "The ID of the IdP server to be used for authentication. The IdP server also responds to IAM with this ID after the user authenticates.",
				Required:    true,
			},
			"sso_binding": {
				Type:        schema.TypeString,
				Description: "Single sign-on endpoint binding type. Most Identity Providers support the `POST` binding type. SAML Binding is a mapping of a SAML protocol message onto standard messaging formats and/or communications protocols.",
				Required:    true,
			},
			"sso_url": {
				Type:        schema.TypeString,
				Description: "Single sign-on (SSO) endpoint URL. Specify the link to the IdP login page here.",
				Required:    true,
			},
			"cookie_max_age": {
				Type:             schema.TypeString,
				Description:      "The lifetime of a Browser cookie in seconds. If the cookie is still valid, the management console authenticates the user immediately and redirects them to the home page. The default value is `8h`.",
				Optional:         true,
				Computed:         true,
				ValidateFunc:     sdkcommon.ValidateParsableValue(sdkcommon.ParsePositiveDuration),
				DiffSuppressFunc: sdkcommon.ShouldSuppressDiffForTimeDuration,
			},
			"auto_create_account_on_login": {
				Type:        schema.TypeBool,
				Description: "Add new users automatically on successful authentication. The user will get the `resource-manager.clouds.member` role automatically, but you need to grant other roles to them. If the value is `false`, users who aren't added to the cloud can't log in, even if they have authenticated on your server.",
				Optional:    true,
				Computed:    true,
			},
			"case_insensitive_name_ids": {
				Type:        schema.TypeBool,
				Description: "Use case-insensitive name IDs.",
				Optional:    true,
				Computed:    true,
			},
			"security_settings": {
				Type:        schema.TypeList,
				Description: "Federation security settings.",
				Optional:    true,
				Computed:    true,
				MaxItems:    1,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"encrypted_assertions": {
							Type:        schema.TypeBool,
							Description: "Enable encrypted assertions.",
							Optional:    true,
							Computed:    true,
						},
						"force_authn": {
							Type:        schema.TypeBool,
							Description: "Force authentication on session expiration",
							Optional:    true,
							Computed:    true,
						},
					},
				},
			},
			"created_at": {
				Type:        schema.TypeString,
				Description: common.ResourceDescriptions["created_at"],
				Computed:    true,
			},
		},
	}
}

func getSamlFederationBindingTypes() string {
	var values []string
	for k := range saml.BindingType_value {
		values = append(values, k)
	}
	sort.Strings(values)

	return strings.Join(values, ",")
}

func getSamlFederationSSOBinding(d *schema.ResourceData) (saml.BindingType, error) {
	c, ok := d.GetOk("sso_binding")
	if ok {
		if bt, ok := saml.BindingType_value[c.(string)]; ok {
			return saml.BindingType(bt), nil
		}

		err := fmt.Errorf("invalid sso_binding field value, possible values: %v", getSamlFederationBindingTypes())
		return saml.BindingType_BINDING_TYPE_UNSPECIFIED, err
	}

	return saml.BindingType_BINDING_TYPE_UNSPECIFIED, nil
}

func getSamlFederationSecuritySettings(d *schema.ResourceData) *saml.FederationSecuritySettings {
	if _, ok := d.GetOk("security_settings"); !ok {
		return &saml.FederationSecuritySettings{}
	}
	return &saml.FederationSecuritySettings{
		EncryptedAssertions: d.Get("security_settings.0.encrypted_assertions").(bool),
		ForceAuthn:          d.Get("security_settings.0.force_authn").(bool),
	}
}

func flattenSamlFederationSecuritySettings(fss *saml.FederationSecuritySettings) []map[string]interface{} {
	return []map[string]interface{}{
		{
			"encrypted_assertions": fss.GetEncryptedAssertions(),
			"force_authn":          fss.GetForceAuthn(),
		},
	}
}

func resourceYandexOrganizationManagerSamlFederationCreate(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*providerconfig.Config)

	organizationID, err := getOrganizationID(d, config)
	if err != nil {
		return fmt.Errorf("Error getting organization ID while creating SAML Federation: %s", err)
	}

	labels, err := sdkcommon.ExpandLabels(d.Get("labels"))
	if err != nil {
		return fmt.Errorf("Error expanding labels while creating SAML Federation: %s", err)
	}

	ssoBinding, err := getSamlFederationSSOBinding(d)
	if err != nil {
		return fmt.Errorf("Error getting SAML Federation SSO binding: %s", err)
	}

	cookieMaxAge, err := sdkcommon.ParseDuration(d.Get("cookie_max_age").(string))
	if err != nil {
		return err
	}

	req := saml.CreateFederationRequest{
		OrganizationId:           organizationID,
		Name:                     d.Get("name").(string),
		Labels:                   labels,
		Description:              d.Get("description").(string),
		Issuer:                   d.Get("issuer").(string),
		SsoBinding:               ssoBinding,
		SsoUrl:                   d.Get("sso_url").(string),
		CookieMaxAge:             cookieMaxAge,
		AutoCreateAccountOnLogin: d.Get("auto_create_account_on_login").(bool),
		CaseInsensitiveNameIds:   d.Get("case_insensitive_name_ids").(bool),
		SecuritySettings:         getSamlFederationSecuritySettings(d),
	}

	ctx, cancel := context.WithTimeout(config.Context(), d.Timeout(schema.TimeoutCreate))
	defer cancel()

	client := samlsdk.NewFederationClient(config.SDK)

	op, err := client.Create(ctx, &req)
	if err != nil {
		return fmt.Errorf("Error while requesting API to create SAML Federation: %s", err)
	}

	d.SetId(op.Metadata().FederationId)

	_, err = op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("Error while waiting operation to create SAML Federation: %s", err)
	}

	return resourceYandexOrganizationManagerSamlFederationRead(d, meta)
}

func resourceYandexOrganizationManagerSamlFederationRead(d *schema.ResourceData, meta interface{}) error {
	return flattenSamlFederation(d.Id(), d, meta)
}

func flattenSamlFederation(federationID string, d *schema.ResourceData, meta interface{}) error {
	config := meta.(*providerconfig.Config)

	client := samlsdk.NewFederationClient(config.SDK)

	federation, err := client.Get(context.Background(),
		&saml.GetFederationRequest{
			FederationId: federationID,
		})

	if err != nil {
		return sdkcommon.HandleNotFoundError(err, d, fmt.Sprintf("SAML Federation %q", d.Id()))
	}

	d.Set("created_at", sdkcommon.GetTimestamp(federation.CreatedAt))
	d.Set("name", federation.Name)
	d.Set("organization_id", federation.OrganizationId)
	d.Set("description", federation.Description)
	d.Set("issuer", federation.Issuer)
	d.Set("sso_binding", federation.SsoBinding.String())
	d.Set("sso_url", federation.SsoUrl)
	d.Set("cookie_max_age", sdkcommon.FormatDuration(federation.CookieMaxAge))
	d.Set("auto_create_account_on_login", federation.AutoCreateAccountOnLogin)
	d.Set("case_insensitive_name_ids", federation.CaseInsensitiveNameIds)
	d.Set("security_settings", flattenSamlFederationSecuritySettings(federation.GetSecuritySettings()))

	return d.Set("labels", federation.Labels)
}

var updateSamlFederationFieldsMap = map[string]string{
	"name":                         "name",
	"description":                  "description",
	"issuer":                       "issuer",
	"sso_url":                      "sso_url",
	"sso_binding":                  "sso_binding",
	"cookie_max_age":               "cookie_max_age",
	"auto_create_account_on_login": "auto_create_account_on_login",
	"case_insensitive_name_ids":    "case_insensitive_name_ids",
	"security_settings.0.encrypted_assertions": "security_settings",
	"security_settings.0.force_authn":          "security_settings",
}

func resourceYandexOrganizationManagerSamlFederationUpdate(d *schema.ResourceData, meta interface{}) error {
	labelsProp, err := sdkcommon.ExpandLabels(d.Get("labels"))
	if err != nil {
		return err
	}

	ssoBinding, err := getSamlFederationSSOBinding(d)
	if err != nil {
		return fmt.Errorf("Error getting SAML Federation SSO binding: %s", err)
	}

	cookieMaxAge, err := sdkcommon.ParseDuration(d.Get("cookie_max_age").(string))
	if err != nil {
		return err
	}

	req := &saml.UpdateFederationRequest{
		FederationId:             d.Id(),
		UpdateMask:               &field_mask.FieldMask{},
		Labels:                   labelsProp,
		Name:                     d.Get("name").(string),
		Description:              d.Get("description").(string),
		Issuer:                   d.Get("issuer").(string),
		SsoBinding:               ssoBinding,
		SsoUrl:                   d.Get("sso_url").(string),
		CookieMaxAge:             cookieMaxAge,
		AutoCreateAccountOnLogin: d.Get("auto_create_account_on_login").(bool),
		CaseInsensitiveNameIds:   d.Get("case_insensitive_name_ids").(bool),
		SecuritySettings:         getSamlFederationSecuritySettings(d),
	}

	var updatePath []string
	for field, path := range updateSamlFederationFieldsMap {
		if d.HasChange(field) {
			updatePath = append(updatePath, path)
		}
	}
	sort.Strings(updatePath)

	req.UpdateMask = &field_mask.FieldMask{Paths: updatePath}
	if len(req.UpdateMask.Paths) == 0 {
		return fmt.Errorf("No fields were updated for SAML Federation %s", d.Id())
	}

	err = makeSamlFederationUpdateRequest(req, d, meta)
	if err != nil {
		return err
	}

	return resourceYandexOrganizationManagerSamlFederationRead(d, meta)
}

func resourceYandexOrganizationManagerSamlFederationDelete(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*providerconfig.Config)

	log.Printf("[DEBUG] Deleting SAML Federation %q", d.Id())

	req := &saml.DeleteFederationRequest{
		FederationId: d.Id(),
	}

	ctx, cancel := context.WithTimeout(config.Context(), d.Timeout(schema.TimeoutDelete))
	defer cancel()

	client := samlsdk.NewFederationClient(config.SDK)

	op, err := client.Delete(ctx, req)
	if err != nil {
		return sdkcommon.HandleNotFoundError(err, d, fmt.Sprintf("SAML Federation %q", d.Id()))
	}

	_, err = op.Wait(ctx)
	if err != nil {
		return err
	}

	log.Printf("[DEBUG] Finished deleting SAML Federation %q", d.Id())
	return nil
}

func makeSamlFederationUpdateRequest(req *saml.UpdateFederationRequest, d *schema.ResourceData, meta interface{}) error {
	config := meta.(*providerconfig.Config)

	ctx, cancel := context.WithTimeout(config.Context(), d.Timeout(schema.TimeoutUpdate))
	defer cancel()

	client := samlsdk.NewFederationClient(config.SDK)

	op, err := client.Update(ctx, req)
	if err != nil {
		return fmt.Errorf("Error while requesting API to update SAML Federation %q: %s", d.Id(), err)
	}

	_, err = op.Wait(ctx)
	if err != nil {
		return fmt.Errorf("Error updating SAML Federation %q: %s", d.Id(), err)
	}

	return nil
}
