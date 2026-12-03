package api

import (
	"encoding/json"
	"strings"
)

func browserFacetValues(prefix string, lists ...string) []string {
	var facets []string
	seen := make(map[string]bool)
	for _, list := range lists {
		for _, value := range strings.Split(list, ",") {
			value = strings.TrimSpace(value)
			if value != "" && !seen[value] {
				seen[value] = true
				facets = append(facets, prefix+value)
			}
		}
	}
	return facets
}

func browserDependencyFilters(projectType string, dependencies []BrowserDependencyFilter) []string {
	var filters []string
	for _, dep := range dependencies {
		if dep.ID == "" {
			continue
		}
		id, _ := json.Marshal(dep.ID)
		if projectType == "modpack" {
			filters = append(filters, "compatible_dependency_project_ids = "+string(id))
			continue
		}
		kinds := dep.Kinds
		if len(kinds) == 0 {
			kinds = []string{"required", "optional", "embedded"}
		}
		var conditions []string
		for _, kind := range kinds {
			switch kind {
			case "required", "optional", "embedded":
				conditions = append(conditions, kind+"_dependency_project_ids = "+string(id))
			}
		}
		if len(conditions) > 0 {
			filters = append(filters, "("+strings.Join(conditions, " OR ")+")")
		}
	}
	return filters
}

func browserEnvironmentOptions(client, server bool) []string {
	options := []string{"environment:client_or_server", "environment:client_or_server_prefers_both"}
	if client && server {
		return append(options, "environment:client_and_server", "environment:client_only_server_optional", "environment:server_only_client_optional")
	}
	if client {
		return append(options, "environment:client_only", "environment:client_only_server_optional")
	}
	return append(options, "environment:server_only", "environment:dedicated_server_only", "environment:server_only_client_optional")
}

func browserV3Filters(facets [][]string) []string {
	filters := make([]string, 0, len(facets))
	for _, group := range facets {
		conditions := make([]string, 0, len(group))
		for _, facet := range group {
			op := " = "
			field, value, ok := strings.Cut(facet, ":")
			if !ok {
				field, value, ok = strings.Cut(facet, "!=")
				op = " != "
			}
			if !ok {
				continue
			}
			switch field {
			case "project_type":
				field = "project_types"
			case "versions":
				field = "game_versions"
			}
			if field != "open_source" {
				raw, _ := json.Marshal(value)
				value = string(raw)
			}
			conditions = append(conditions, field+op+value)
		}
		if len(conditions) == 1 {
			filters = append(filters, conditions[0])
		} else if len(conditions) > 1 {
			filters = append(filters, "("+strings.Join(conditions, " OR ")+")")
		}
	}
	return filters
}
