package release

import (
	"regexp"
	"strings"
)

// Ports generators/release/terraform/hcl.ts: small HCL pieces more than one cloud's Terraform uses.

// pair: a name and its value
type pair [2]string

var nonWord = regexp.MustCompile(`\W`)

// hclName: a queue id as a Terraform block name, which takes no dashes or dots
func hclName(id string) string { return nonWord.ReplaceAllString(id, "_") }

// attributes: [name, HCL expression] pairs, one per line with their = aligned, as terraform fmt writes them
func attributes(pairs []pair, indent int) string {
	width := 0
	for _, p := range pairs {
		width = max(width, len(p[0]))
	}
	out := []string{}
	for _, p := range pairs {
		out = append(out, strings.Repeat(" ", indent)+p[0]+strings.Repeat(" ", width-len(p[0]))+" = "+p[1])
	}
	return strings.Join(out, "\n")
}

// envBlocks: [name, HCL expression] pairs as a container's env blocks (Cloud Run and Azure Container Apps)
func envBlocks(pairs []pair) string {
	out := []string{}
	for _, p := range pairs {
		out = append(out, "      env {\n        name  = \""+p[0]+"\"\n        value = "+p[1]+"\n      }")
	}
	return strings.Join(out, "\n")
}
