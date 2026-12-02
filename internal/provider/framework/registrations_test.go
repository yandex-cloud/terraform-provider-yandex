package framework

import (
	"context"
	"reflect"
	"slices"
	"testing"

	cictesthelpers "github.com/yandex-cloud/terraform-provider-yandex/yandex/services/cic/testhelpers"
)

func TestCICResourceRegistration(t *testing.T) {
	checkGeneratedFactories(t, generatedResources, (&Provider{}).Resources, cictesthelpers.ResourceRegistrationReplacements())
}

func TestCICDataSourceRegistration(t *testing.T) {
	checkGeneratedFactories(t, generatedDataSources, (&Provider{}).DataSources, cictesthelpers.DataSourceRegistrationReplacements())
}

// checkGeneratedFactories preserves the original CIC tests' checks of the complete
// generated registry; service-specific schema and interface checks live with CIC.
func checkGeneratedFactories[T any](
	t *testing.T,
	generated func() []func() T,
	registered func(context.Context) []func() T,
	replacements map[uintptr]func() T,
) {
	t.Helper()
	original := slices.Clone(generated())
	actual := registered(context.Background())[:len(original)]
	for i, factory := range original {
		pointer := reflect.ValueOf(factory).Pointer()
		if pointer != reflect.ValueOf(generated()[i]).Pointer() {
			t.Fatal("generated registry was modified")
		}
		expected := factory
		if replacement, ok := replacements[pointer]; ok {
			expected = replacement
		}
		if reflect.ValueOf(actual[i]).Pointer() != reflect.ValueOf(expected).Pointer() {
			t.Errorf("factory %d changed or moved", i)
		}
	}
}
