#!/bin/bash
script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
mockgen -destination="$script_dir/../yandex/services/mdb/kafka/mocks/mock.go" -package=mocks github.com/yandex-cloud/terraform-provider-yandex/yandex/services/mdb/kafka/pluginsdk "$1"
