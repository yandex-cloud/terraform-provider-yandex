---
subcategory: "Cloud CDN"
---

# yandex_cdn_raw_logs (Resource)

Allows management of raw log export to Object Storage for a [Yandex Cloud CDN Resource](https://yandex.cloud/docs/cdn/concepts/resource).

## Example usage

```terraform
//
// Enable raw logs export for a CDN Resource
//
resource "yandex_cdn_raw_logs" "my_raw_logs" {
  resource_id = yandex_cdn_resource.my_resource.id
  bucket_name = "my-cdn-logs-bucket"
  file_prefix = "logs"
}
```

~> **Note:** Always reference `yandex_cdn_resource.<name>.id` instead of a literal ID string so that Terraform deactivates raw logs before destroying the CDN resource.

## Arguments & Attributes Reference

- `bucket_name` (**Required**)(String). Destination Object Storage bucket name for raw logs. The user must be the owner of the bucket.
- `bucket_region` (String). Bucket region. Currently unused by the Cloud CDN API and may be left blank; kept for API compatibility.
- `file_prefix` (String). Prefix for each log object name in the bucket (for example, `logs`). Must not end with `/`.
- `id` (String).
- `resource_id` (**Required**)(String). ID of the CDN resource to manage raw log export for.
- `status` (*Read-Only*) (String). Current status of raw logs export. Possible values: `RAW_LOGS_STATUS_UNSPECIFIED`, `RAW_LOGS_STATUS_NOT_ACTIVATED`, `RAW_LOGS_STATUS_OK`, `RAW_LOGS_STATUS_FAILED`, `RAW_LOGS_STATUS_PENDING`.
- `timeouts` [Block].
  - `create` (String).
  - `delete` (String).
  - `read` (String).
  - `update` (String).

## Import

The resource can be imported by using the CDN `resource ID`. For getting it you can use Yandex Cloud [Web Console](https://console.yandex.cloud) or Yandex Cloud [CLI](https://yandex.cloud/docs/cli/quickstart).

```shell
# terraform import yandex_cdn_raw_logs.<resource Name> <resource Id>
terraform import yandex_cdn_raw_logs.my_raw_logs ...
```
