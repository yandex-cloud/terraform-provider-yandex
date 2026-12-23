# Acceptance test specs

Put `sample.yaml` and its Terraform templates in `test_specs/<case>/` directly
under the target Go test package. Set `Sample.name` to `<Resource>_<scenario>`.
The Go test name is exactly `TestAcc` followed by that value. Choose a resource
prefix that matches the service's acceptance test filter. Keep names stable
across builds and checkouts. Omit dates, counters, build numbers, paths and
random suffixes. The full Go package path and function name form the test's
identity. A name can repeat in another package. Within a package it must be
unique across both handwritten and generated tests.

A package can start with just the specs. Public packages use a shared provider
factory for SDKv2 and Framework resources. Keep different target packages in
separate directories.

1. Add a Sample such as `test_specs/service_account/sample.yaml`.

   ```yaml
   samples:
     - name: IAMServiceAccount_description
       primary_resource_type: yandex_iam_service_account
       primary_resource_id: acceptance
       config_path: service_account.tf.tmpl
       resource_id_vars:
         name: iam-
       vars:
         description: Initial description
       steps:
         - name: create
           exclude_import_test: true
         - name: update
           vars:
             description: Updated description
   ```

2. Add `test_specs/service_account/service_account.tf.tmpl` next to the Sample.

   ```hcl
   resource "yandex_iam_service_account" "acceptance" {
     name        = "{{.ResourceIdVars.name}}"
     description = "{{.Vars.description}}"
   }
   ```

3. Generate and compile from the provider root using the `testaccgen` CLI.

   ```sh
   pkg=yandex/services/iam/acceptance/yandex_iam_service_account
   "$TESTACCGEN" -profile public-sdkv2 -package yandex_iam_service_account_test \
     -spec-dir "$pkg/test_specs" -out "$pkg/generated_test.go"
   go test -c -o /dev/null "./$pkg"
   ```

Commit the YAML and HCL. Once the acceptance check is enabled, it regenerates
`generated_test.go`, detects duplicate names and compiles the affected package.
Before opening the first PR for a service, verify the generated name against
that service's package roots and acceptance pattern. A name can compile and
still miss the service's filter.

For local `make testacc`, generate the file first. The default-branch acceptance
runner prepares specs in its selected service roots. Ordinary Public PR runs
in auto mode keep the existing admission rules. Generated and handwritten tests
can run together. Replay uses the service's normal selector and execution
environment for both. External plugins require the same installation sources
as for handwritten tests. Availability depends on the execution environment.

For IAM in auto mode, the default pattern is cleared and Discover selects by
service roots. A custom pattern different from that default still filters names.
The off mode keeps the regular Go name filter. Local compilation does not
execute the test.

## Sample fields

| Field | Behavior |
| --- | --- |
| `name` | Stable `<Resource>_<scenario>` identifier without the `TestAcc` prefix. |
| `primary_resource_type`, `primary_resource_id` | The Terraform block's type and local label. Together they define the address used for Update and import. |
| `config_path`, `steps` | Relative path to the template and ordered configurations. A step can override `config_path`. Every Config after the first expects an in-place Update of the primary resource. |
| `vars` | Scalar template values available as `{{.Vars.key}}`. Step values override Sample values. Quote strings as needed in YAML and at the point of interpolation in HCL. A value of `null` can set an entire HCL attribute to `null`. |
| `resource_id_vars` | Name prefixes available as `{{.ResourceIdVars.key}}`. The generator adds the test prefix and one shared runtime suffix from `acctest.RandString` per test. Use `{{.Vars.random_suffix}}` when the suffix alone is needed. |
| `test_vars_overrides` | Optional overrides for declared variables, using supported string expressions. For example, `'"iam-" + randomSuffix'` produces a custom name at runtime. |
| `external_providers` | Optional list of external provider names. The Sample format cannot set their source or version constraints. |
| `exclude_import_test` | Step option. With the default `false`, the generator follows that Config with import and state verification. In this example import follows Update only. |

Use handwritten Go for tests that need SDK or custom state assertions, custom
import or cleanup behavior, hooks, expected errors, provider upgrades or
special fixtures. A generated standard scenario can coexist with those tests
under its own name. Running acceptance tests still requires the provider's
normal environment and permissions.
