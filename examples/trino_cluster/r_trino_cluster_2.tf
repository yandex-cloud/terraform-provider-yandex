//
// Create a new Trino cluster with worker autoscaling.
//
resource "yandex_trino_cluster" "trino_autoscaling" {
  name               = "trino-with-autoscaling"
  service_account_id = yandex_iam_service_account.trino.id
  subnet_ids         = [yandex_vpc_subnet.a.id]

  coordinator = {
    resource_preset_id = "c8-m32"
  }

  worker = {
    auto_scale = {
      min_count = 0
      max_count = 8

      scaling_config = {
        cpu_utilization_target          = 70
        query_memory_utilization_target = 80
        scale_down_stabilization_window = "10m"
        scale_to_zero_idle_timeout      = "30m"
        drain_timeout                   = "20m"
      }
    }
    resource_preset_id = "c4-m16"
  }
}
