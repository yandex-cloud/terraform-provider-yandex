package pluginsdk

import (
	"context"
	"fmt"
	"log"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/yandex-cloud/go-genproto/yandex/cloud/lockbox/v1"
	lockboxsdk "github.com/yandex-cloud/go-sdk/v2/services/lockbox/v1"
	sdkcommon "github.com/yandex-cloud/terraform-provider-yandex/yandex/internal/sdkcommon"
	providerconfig "github.com/yandex-cloud/terraform-provider-yandex/yandex/providerconfig"
)

var lockboxOutputEntryKeyPrefix = "entry_for_"
var lockboxOutputAttr = "output_to_lockbox"
var lockboxOutputSecretIdAttr = lockboxOutputAttr + ".0.secret_id"
var LockboxOutputVersionIdAttr = lockboxOutputAttr + "_version_id"

// ExtendWithOutputToLockbox adds output_to_lockbox attributes, used by ManageOutputToLockbox
func ExtendWithOutputToLockbox(resourceSchema map[string]*schema.Schema, sensitiveAttrs []string) map[string]*schema.Schema {
	outputToLockboxSchema := map[string]*schema.Schema{
		"secret_id": {
			Type:        schema.TypeString,
			Required:    true,
			Description: "ID of the Lockbox secret where to store the sensible values.",
		},
	}

	for _, sensitiveAttr := range sensitiveAttrs {
		outputToLockboxSchema[outputToLockboxAttrForSensitiveAttr(sensitiveAttr)] = &schema.Schema{
			Type:        schema.TypeString,
			Required:    true,
			Description: "entry that will store the value of " + sensitiveAttr,
		}
	}

	resourceSchema[lockboxOutputAttr] = &schema.Schema{
		Type:        schema.TypeList,
		Description: "option to create a Lockbox secret version from sensitive outputs",
		Optional:    true,
		MaxItems:    1,
		Elem: &schema.Resource{
			Schema: outputToLockboxSchema,
		},
	}

	resourceSchema[LockboxOutputVersionIdAttr] = &schema.Schema{
		Type:     schema.TypeString,
		Computed: true,
		//Description: "version generated, that will contain the sensitive outputs",
		Description: "ID of the Lockbox secret version that contains the value of `secret_key`. This is only populated when `output_to_lockbox` is supplied. This version will be destroyed when the IAM key is destroyed, or when `output_to_lockbox` is removed.",
	}

	return resourceSchema
}

// ManageOutputToLockbox moves sensitive values between state and Lockbox.
// If output_to_lockbox is removed: restores the sensitive attributes from the Lockbox secret (and destroys the secret version).
// If output_to_lockbox is added: moves sensitive attributes to a Lockbox secret (adds a secret version), and removes the sensitive values from the state.
// If output_to_lockbox is modified: it's equivalent to remove it and then add it (old version will be destroyed, and a new version will be added).
//
// This method should be called at the end of the resource Create and Updated methods (e.g. just after calling Read).
// If both Create and Updated methods call Read, then we could call ManageOutputToLockbox at the end of the Read method.
func ManageOutputToLockbox(ctx context.Context, d *schema.ResourceData, config *providerconfig.Config, sensitiveAttrs []string) error {
	if !outputToLockboxChanged(d, sensitiveAttrs) {
		log.Printf("[DEBUG] output_to_lockbox didn't change")
		return nil
	}

	secretOldID, secretID := getChangeAsString(d, lockboxOutputSecretIdAttr)

	if secretOldID != "" {
		versionOldID, _ := getChangeAsString(d, LockboxOutputVersionIdAttr)
		log.Printf("[DEBUG] output_to_lockbox was modified or removed, so restoring sensitive fields %v from secret/version %s/%s", sensitiveAttrs, secretOldID, versionOldID)
		err := restoreSensitiveValuesFromLockboxVersion(ctx, d, config, sensitiveAttrs, secretOldID, versionOldID)
		if err != nil {
			return err
		}
	}

	if secretID != "" {
		log.Printf("[DEBUG] output_to_lockbox was modified or added, so move sensitive attributes %v to a new version in secret %s", sensitiveAttrs, secretID)
		err := moveSensitiveAttrsToNewLockboxVersion(ctx, d, config, sensitiveAttrs, secretID)
		if err != nil {
			return err
		}
	}

	return nil
}

func outputToLockboxChanged(d *schema.ResourceData, sensitiveAttrs []string) bool {
	lockboxOutputOld, lockboxOutputNew := d.GetChange(lockboxOutputAttr)
	if lockboxOutputOld == nil && lockboxOutputNew == nil {
		return false // output_to_lockbox is not used
	}
	secretOldID, secretID := getChangeAsString(d, lockboxOutputSecretIdAttr)
	if secretOldID != secretID {
		log.Printf("[DEBUG] output_to_lockbox modified, secret_id changed from %s to %s", secretOldID, secretID)
		return true
	}
	for _, sensitiveAttr := range sensitiveAttrs {
		entryKeyOld, entryKeyNew := getEntryKeyForSensitiveAttr(d, sensitiveAttr)
		if entryKeyOld != entryKeyNew {
			log.Printf("[DEBUG] output_to_lockbox modified, entry for sensitive attribute %s changed from %s to %s", sensitiveAttr, entryKeyOld, entryKeyNew)
			return true
		}
	}
	return false
}

// DestroyOutputToLockboxVersion destroys the Lockbox version if output_to_lockbox is being used. Should be called in the resource Delete method.
func DestroyOutputToLockboxVersion(ctx context.Context, d *schema.ResourceData, config *providerconfig.Config) error {
	secretID, _ := getChangeAsString(d, lockboxOutputSecretIdAttr)
	if secretID == "" {
		return nil // output_to_lockbox is not being used
	}
	versionID, _ := getChangeAsString(d, LockboxOutputVersionIdAttr)
	if versionID == "" {
		// If secretID is available when destroying the resource, there should be a Lockbox version (created in ManageOutputToLockbox)
		return fmt.Errorf("unexpectedly, attribute %s is empty (this is probably a bug in the provider)", LockboxOutputVersionIdAttr)
	}
	return destroyLockboxVersion(ctx, config, secretID, versionID)
}

// creates a new Lockbox version with the values of the sensitive fields, and clears those sensitive values from the state
func moveSensitiveAttrsToNewLockboxVersion(ctx context.Context, d *schema.ResourceData, config *providerconfig.Config, sensitiveAttrs []string, secretID string) error {
	var entries []*lockbox.PayloadEntryChange
	for _, sensitiveAttr := range sensitiveAttrs {
		entry := new(lockbox.PayloadEntryChange)
		_, entryKey := getEntryKeyForSensitiveAttr(d, sensitiveAttr) // get new value, since output_to_lockbox was added
		log.Printf("[DEBUG] - sensitive attribute '%s' will be stored in entry key '%s'", sensitiveAttr, entryKey)
		entry.SetKey(entryKey)
		entry.SetTextValue(d.Get(sensitiveAttr).(string))
		entries = append(entries, entry)

		// clear sensitive value from state
		if err := d.Set(sensitiveAttr, nil); err != nil {
			log.Printf("[ERROR] failed to clear sensitive field '%s': %s", sensitiveAttr, err)
			return err
		}
	}

	log.Printf("[DEBUG] adding entries for sensitive attributes %v to secret %s", sensitiveAttrs, secretID)

	lockboxVersion, err := addLockboxVersion(ctx, config, secretID, entries)
	if err != nil {
		return err
	}

	log.Printf("[DEBUG] created version %s", lockboxVersion.GetId())

	if err = d.Set(LockboxOutputVersionIdAttr, lockboxVersion.GetId()); err != nil {
		log.Printf("[ERROR] lockbox version %s was created, but failed to set %s: %v", lockboxVersion.GetId(), LockboxOutputVersionIdAttr, err)
		return err
	}
	return nil
}

// retrieves sensitive values from Lockbox version, and puts them into the state
func restoreSensitiveValuesFromLockboxVersion(ctx context.Context, d *schema.ResourceData, config *providerconfig.Config, sensitiveAttrs []string, secretID string, versionID string) error {
	lockboxVersion, err := getLockboxVersion(ctx, config, secretID, versionID)
	if err != nil {
		return err
	}

	for _, sensitiveAttr := range sensitiveAttrs {
		entryKey, _ := getEntryKeyForSensitiveAttr(d, sensitiveAttr) // get old value, since output_to_lockbox was removed
		entry := findEntryForKey(entryKey, lockboxVersion)
		if entry != nil {
			sensitiveValue := entry.GetTextValue()
			if err = d.Set(sensitiveAttr, sensitiveValue); err != nil {
				log.Printf("[ERROR] failed to restore sensitive field '%s': %s", sensitiveAttr, err)
				return err
			}
		} else {
			return fmt.Errorf("couldn't restore value for sensitive attribute '%s' because entry key '%s' doesn't exist in secret/version: %s/%s", sensitiveAttr, entryKey, secretID, versionID)
		}
	}

	return destroyLockboxVersion(ctx, config, secretID, versionID)
}

// entry key that stores the value for sensitiveAttr (old/new value)
func getEntryKeyForSensitiveAttr(d *schema.ResourceData, sensitiveAttr string) (string, string) {
	outputAttr := outputToLockboxAttrForSensitiveAttr(sensitiveAttr)
	return getChangeAsString(d, lockboxOutputAttr+".0."+outputAttr)
}

// name of the attribute (inside output_to_lockbox) that indicates the entry key for sensitiveAttr
func outputToLockboxAttrForSensitiveAttr(sensitiveAttr string) string {
	return lockboxOutputEntryKeyPrefix + sensitiveAttr
}

func getLockboxVersion(ctx context.Context, config *providerconfig.Config, secretID, versionID string) (*lockbox.Payload, error) {
	req := &lockbox.GetPayloadRequest{
		SecretId:  secretID,
		VersionId: versionID,
	}
	log.Printf("[DEBUG] GetPayloadRequest: %s", sdkcommon.ProtoDump(req))

	client := lockboxsdk.NewPayloadClient(config.SDK)

	return client.Get(ctx, req)
}

func findEntryForKey(key string, payload *lockbox.Payload) *lockbox.Payload_Entry {
	for _, entry := range payload.Entries {
		if entry.GetKey() == key {
			return entry
		}
	}
	return nil
}

func addLockboxVersion(ctx context.Context, config *providerconfig.Config, secretID string, entries []*lockbox.PayloadEntryChange) (*lockbox.Version, error) {
	req := &lockbox.AddVersionRequest{
		SecretId:       secretID,
		PayloadEntries: entries,
	}
	log.Printf("[DEBUG] AddVersionRequest on secret %s", secretID)
	client := lockboxsdk.NewSecretClient(config.SDK)

	op, err := client.AddVersion(ctx, req)
	if err != nil {
		return nil, err
	}
	return op.Wait(ctx)
}

func destroyLockboxVersion(ctx context.Context, config *providerconfig.Config, secretID string, versionID string) error {
	req := &lockbox.ScheduleVersionDestructionRequest{
		SecretId:  secretID,
		VersionId: versionID,
	}
	log.Printf("[DEBUG] ScheduleVersionDestructionRequest: %s", sdkcommon.ProtoDump(req))
	client := lockboxsdk.NewSecretClient(config.SDK)

	op, err := client.ScheduleVersionDestruction(ctx, req)
	if err != nil {
		return err
	}
	_, err = op.Wait(ctx)
	return err
}

func getChangeAsString(d *schema.ResourceData, key string) (string, string) {
	oldValue, newValue := d.GetChange(key)
	return castToStringOrEmpty(oldValue), castToStringOrEmpty(newValue)
}

func castToStringOrEmpty(v interface{}) string {
	if v == nil {
		return ""
	}
	return v.(string)
}
