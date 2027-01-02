package analysis

import "regexp"

// Only activated by the grants profile. One bare amount or submission
// date does not imply a conditional eligibility or financing rule.
const grantsPlanning = ` For grant documentation distinguish standalone dates and amounts from eligibility, scoring, cumulative aid, exclusions and dependent financial ceilings. Route interacting constraints to high.`

var grantConstraint = regexp.MustCompile(`(?i)(?:punktacj|punktów za|kryteri(?:um|a) (?:ocen|wybor|dopuszcz)|wyklucz|niekwalifik|kumulacj|pomoc(?:y)? de minimis|intensywnoś|wkład własny|progi? punkt|eligibility|scoring|co-financ)`)

func complexGrantRule(text string) bool {
	return grantConstraint.MatchString(text) || sensitiveTopic.MatchString(text) &&
		len(literals(explicitDate.ReplaceAllString(text, ""))) > 1
}
