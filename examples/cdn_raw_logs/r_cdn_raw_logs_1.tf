//
// Enable raw logs export for a CDN Resource
//
resource "yandex_cdn_raw_logs" "my_raw_logs" {
  resource_id = yandex_cdn_resource.my_resource.id
  bucket_name = "my-cdn-logs-bucket"
  file_prefix = "logs/"
}
