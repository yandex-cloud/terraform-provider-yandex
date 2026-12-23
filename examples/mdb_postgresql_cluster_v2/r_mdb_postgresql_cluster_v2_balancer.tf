// Enable the load balancer and limit replication lag on the ALL_REPLICAS_LAG port.
resource "yandex_mdb_postgresql_cluster_v2" "balanced" {
  name        = "balanced-postgresql"
  environment = "PRODUCTION"
  network_id  = yandex_vpc_network.balancer.id

  config {
    version = 17
    resources {
      resource_preset_id = "s2.micro"
      disk_type_id       = "network-ssd"
      disk_size          = 16
    }

    balancer_config = {
      enabled = true
      port_config = [
        {
          port_type        = "ALL_REPLICAS_LAG"
          balancing_policy = "LOCALIZED_ROUND_ROBIN"
          max_lag          = 10
        }
      ]
    }
  }

  hosts = {
    "host1a" = {
      zone      = "ru-central1-a"
      subnet_id = yandex_vpc_subnet.balancer.id
    }
  }
}

resource "yandex_vpc_network" "balancer" {}

resource "yandex_vpc_subnet" "balancer" {
  zone           = "ru-central1-a"
  network_id     = yandex_vpc_network.balancer.id
  v4_cidr_blocks = ["10.10.0.0/24"]
}
