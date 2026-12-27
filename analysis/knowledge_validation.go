package analysis

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"

	"github.com/nestai-tools/genesis/docs/GenesisSchemas"
	"github.com/nestai-tools/genesis/internal/wire"
)

// This text is attached only to repairs. Successful primary tickets stay
// reusable even if repair instructions change.
const knowledgeRepairInstructions = `Rebuild the complete batch from the input, correcting the reported validation issue. Array positions and evidence indices start at zero. Use unique local keys and reference only those keys or supplied known IDs. Give each new artifact a mention whose name occurs literally in its quote. Copy a unique, exact substring of the cited block within the assigned rows, including whitespace and punctuation. Follow the profile's field formats and relation types. Preserve all supported facts. Never invent evidence or return empty arrays just to pass validation.
`

// Only fixed field names, messages and numeric positions can leave validation.
// Unknown keys, model text and source content must never enter diagnostics.
var knowledgeField = regexp.MustCompile(`^(artifacts|mentions|evidence|assertions|relations)(\.[0-9]+(\.(key|type|label|aliases|description|block|quote|name|artifact|evidence|predicate|subject|target|value))?)?$`)

func knowledgeSchemaIssue(raw []byte, err error) validationIssue {
	if !wire.IsFrame(raw) && !json.Valid(raw) {
		return "invalid JSON"
	}
	var v *schemas.Violation
	if !errors.As(err, &v) {
		return "invalid knowledge response schema"
	}
	if knowledgeField.MatchString(v.Field) {
		return validationIssue("schema " + v.Rule + " at " + v.Field)
	}
	return validationIssue("schema " + v.Rule)
}

func knowledgeIssue(collection string, index int, format string, args ...any) validationIssue {
	return validationIssue(fmt.Sprintf("%s[%d] %s", collection, index, fmt.Sprintf(format, args...)))
}

func fieldFormat(kind string) string {
	switch kind {
	case "integer":
		return "an integer"
	case "count":
		return "a nonnegative integer"
	case "number":
		return "a finite number"
	case "date":
		return "a valid YYYY-MM-DD date"
	case "boolean":
		return "true or false"
	case "enum":
		return "one of the allowed values"
	case "duration":
		return "a number followed by a space and days, weeks, months, years or hours"
	default:
		return "nonempty text"
	}
}
