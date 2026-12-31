package formatter

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFormat_BadNodes(t *testing.T) {
	input := `@startuml
class ValidA
@invalid_command
class ValidService
@enduml
`

	formatted, err := Format(input)
	require.NoError(t, err)
	require.Contains(t, formatted, "@invalid_command")
}
