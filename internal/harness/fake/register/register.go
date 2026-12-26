// Package register adds the fake harness to the registry. Tests import it, and so does a barn built with the fake
// tag, which the end-to-end tests and scripts/try.sh use. A build users get leaves it out.
package register

import (
	"github.com/Aydin-ab/barn/internal/harness/fake"
	"github.com/Aydin-ab/barn/internal/harness/registry"
)

func init() { registry.Register("fake", fake.New, fake.SettingKeys) }
